// Package duelarena is the Go port of the Duel Arena
// plugin (minigames/DuelArena.plugin.js + the duelarena/
// units Battle, Common, Group, Hospital, Loadouts,
// Matchmaking, Rank, Scoreboard, Stash, UnrankedDuel)
// and the DuelStaking interface plugin
// (interface/DuelStaking.plugin.js), Phase 115,
// PHASE115_PLAN.md carries the census: the Emir's Arena
// Legacy Duel (rules + optional item stakes), unranked
// duels with builds/load-outs in a templated battle
// arena, ranked 1v1 matchmaking with Elo rank and Arena
// Reward Points, the supplies chest and load-out
// sharing, hospital healers, and the scoreboard.
//
// Residuals (fail-closed, PHASE115_PLAN.md): PlayerBots
// duel emits and the phoenix-necklace:eligible and
// pvp:count-stats answerers have no Go consumer yet, so
// those emits fire unheard exactly as upstream without
// those plugins (Ironman duelarena:can-stake and
// clans:release-guest landed Phase 207);
// persistence:snapshot
// has no producer in the persist layer yet, so the
// stash snapshot handler is registered but a mid-fight
// save still writes arena state until it lands; pet
// summoning has no area seam (pets unported).
package duelarena

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Saved attributes (Common.DuelArena.js).
const (
	loadoutsAttr            = "pvp-arena:loadouts"
	buildAttr               = "pvp-arena:build"
	participationAttr       = "pvp-arena:unranked-participation"
	winsAttr                = "pvp-arena:unranked-wins"
	rankedParticipationAttr = "pvp-arena:ranked-participation"
	rankedWinsAttr          = "pvp-arena:ranked-wins"
	rankAttr                = "pvp-arena:rank"
	rewardPointsAttr        = "pvp-arena:reward-points"
	winStreakAttr           = "pvp-arena:win-streak"
	legacyWinsAttr          = "duel-arena:legacy-wins"
	legacyLossesAttr        = "duel-arena:legacy-losses"
)

const (
	magicTab                    = 6
	toplevelMainmodalOpenScript = 2524
	chatTradereq                = 101
	chatTrade                   = 102
	chatChalreqTrade            = 103
)

// if_setevents bits (Common EVENTS).
const (
	eventOp1        = 1 << 1
	eventOp2        = 1 << 2
	eventOp10       = 1 << 10
	eventDepth2     = 2 << 17
	eventDepth3     = 3 << 17
	eventDragTarget = 1 << 20
)

// sender is the session seam every send goes through.
type sender interface {
	SendPacket(packet []byte)
	SendVarbit(id, value int)
	SendString(text string, uid int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	CloseInterface(groupID int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInterfaceDisplayState(uid int, hide bool)
	SendPlayerOption(slot int, option string, priority bool)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendEnterAmountPrompt(title string)
	SendSound(soundID, volume, delay int)
	SendJingle(id, delay int)
	SendTabInterface(tabID, interfaceID int)
	SendConfiguredInterface(reference any) (*definition.InterfaceLayoutDefinition, error)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

func (s *state) mountWithOptions(p *game.Player, targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) {
	if snd := senderOf(p); snd != nil {
		snd.MountSubInterfaceWithOptions(targetUID, groupID, typ, options)
	}
}

type state struct {
	api          *plugins.Api
	tables       *Tables
	membersWorld bool
	duelZone     []game.Boundary
	regions      *game.RegionManager
	staking      bool

	emit      func(name string, payload any)
	tasks     *game.TaskManager
	cycleFn   func() int64
	nowMs     func() int64
	randInt   func(n int) int
	prompt    func(player *game.Player, title string, pairs ...any) bool
	groundAdd func(player *game.Player, item game.Item) bool

	// Legacy duel sessions.
	sessions      map[*game.Player]*LegacySession
	requests      map[*game.Player]*game.Player
	requestDelay  map[*game.Player]int64
	menuState     map[*game.Player]string
	presets       map[*game.Player]int
	lastRules     map[*game.Player]int
	pendingSafe   map[*game.Player]bool
	duelIcon      map[*game.Player]bool
	legacyTaskSeq int

	// Unranked.
	invites     map[*game.Player]*invite
	duelScreens map[*game.Player]*duelScreen

	// Loadouts sharing.
	shareOffers  map[*game.Player]*game.Player
	shareViewing map[*game.Player]*game.Player
	shareShown   map[*game.Player]int
	lockedBuilds map[*game.Player]int

	// Battle + stash.
	fights  map[*fight]bool
	fightOf map[*game.Player]*fight
	dying   map[*game.Player]*fight
	stashes map[*game.Player]*stash

	// Ranked.
	signedUp map[*game.Player]int64
	matchOf  map[*game.Player]*match
	pairing  bool
	viewers  map[*game.Player]bool
	members  map[*game.Player]string
	groupSeq int
}

func newState() *state {
	return &state{
		membersWorld: true,
		nowMs:        func() int64 { return time.Now().UnixMilli() },
		randInt:      func(n int) int { return rand.IntN(n) },
		sessions:     map[*game.Player]*LegacySession{},
		requests:     map[*game.Player]*game.Player{},
		requestDelay: map[*game.Player]int64{},
		menuState:    map[*game.Player]string{},
		presets:      map[*game.Player]int{},
		lastRules:    map[*game.Player]int{},
		pendingSafe:  map[*game.Player]bool{},
		duelIcon:     map[*game.Player]bool{},
		invites:      map[*game.Player]*invite{},
		duelScreens:  map[*game.Player]*duelScreen{},
		shareOffers:  map[*game.Player]*game.Player{},
		shareViewing: map[*game.Player]*game.Player{},
		shareShown:   map[*game.Player]int{},
		lockedBuilds: map[*game.Player]int{},
		fights:       map[*fight]bool{},
		fightOf:      map[*game.Player]*fight{},
		dying:        map[*game.Player]*fight{},
		stashes:      map[*game.Player]*stash{},
		signedUp:     map[*game.Player]int64{},
		matchOf:      map[*game.Player]*match{},
		viewers:      map[*game.Player]bool{},
		members:      map[*game.Player]string{},
	}
}

var shared = newState()

func init() {
	plugins.Register(Plugin)
	plugins.Register(StakingPlugin)
}

// Plugin is the DuelArena plugin value.
var Plugin = shared.plugin()

// StakingPlugin is the DuelStaking plugin value: it
// enables the staking interface on the Duel Arena.
var StakingPlugin = plugins.Plugin{
	Name:        "DuelStaking",
	Description: "Adds the staking interface and item stakes to duels. The Duel Arena itself is a separate plugin.",
	DependsOn:   []string{"DuelArena"},
	Register: func(api *plugins.Api) {
		shared.staking = true
	},
}

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "DuelArena",
		Description: "Adds the Emir's Arena duel challenges and load-outs, including the rules and staking interfaces for unranked and legacy duels.",
		DependsOn:   []string{"Shopkeepers"},
		Config: map[string]plugins.ConfigDeclaration{
			"DuelArena:pvpArenaWorld": {
				Type: "boolean", Label: "PvP Arena world",
				Default: false, HasDefault: true,
				Help: "Makes this a PvP Arena world: Challenge in the Emir's Arena always starts an unranked duel, with no Legacy Duel choice.",
			},
		},
		Register: s.register,
	}
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	} else if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func (s *state) cycle() int64 {
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

func (s *state) taskManager() *game.TaskManager {
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return s.tasks
}

// later is Common.later: run action after ticks.
func (s *state) later(ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil || action == nil {
		return
	}
	if ticks < 1 {
		ticks = 1
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	task.Name = "duel-arena:later"
	tm.Schedule(task)
}

// every is Common.every: run action each tick until it
// returns false.
func (s *state) every(action func() bool) {
	tm := s.taskManager()
	if tm == nil || action == nil {
		return
	}
	task := game.NewTask(1, func(int64) bool { return !action() })
	task.Name = "duel-arena:every"
	tm.Schedule(task)
}

func (s *state) multiPrompt(player *game.Player, title string, pairs ...any) {
	if s.prompt != nil {
		s.prompt(player, title, pairs...)
	} else if s.api != nil {
		s.api.SendMultiChatboxPrompt(player, title, pairs...)
	}
}

// --- attribute helpers (Common number/add) ---

func attrInt(value any) (int, bool) {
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
	return 0, false
}

func attrNumber(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	n, _ := attrInt(p.GetAttribute(key))
	return n
}

func attrAdd(p *game.Player, key string, amount int) int {
	value := attrNumber(p, key) + amount
	p.SetAttribute(key, value)
	return value
}

// message is Common.message: {field} substitution.
func message(name string, values map[string]string) string {
	text := messages[name]
	for field, value := range values {
		text = strings.ReplaceAll(text, "{"+field+"}", value)
	}
	// Unfilled fields read as empty (Common.message).
	for {
		open := strings.Index(text, "{")
		if open < 0 {
			break
		}
		close := strings.Index(text[open:], "}")
		if close < 0 {
			break
		}
		text = text[:open] + text[open+close+1:]
	}
	return text
}

func itoa(n int) string { return strconv.Itoa(n) }

// chat is Common.chat: a typed line, or a request line
// from another player.
func (s *state) chat(player *game.Player, chatType int, text string, from *game.Player) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	if from == nil {
		player.SendTypedMessage(chatType, text, "")
		return
	}
	snd.SendPacket(protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindTrade, Text: text,
		From: from.GetDisplayName(), PlayerID: from.GetIndex(),
		ChatType: chatType, HasChatType: true,
	}))
}

// varbit is Common.varbit: send by gameval name.
func (s *state) varbit(player *game.Player, name string, value int) {
	id := s.tables.varbitID(name)
	if id < 0 {
		return
	}
	if snd := senderOf(player); snd != nil {
		snd.SendVarbit(id, value)
	}
}

func (s *state) component(name string) int { return s.tables.component(name) }
func (s *state) interfaceID(name string) int {
	return s.tables.interfaceID(name)
}

// openModal is Common.openModal.
func (s *state) openModal(player *game.Player, name string) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	snd.SendClientScript(toplevelMainmodalOpenScript,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	if id := s.interfaceID(name); id >= 0 {
		snd.SendInterface(id)
	}
}

// interfaceScript is PacketSender.sendInterfaceScript.
func (s *state) interfaceScript(player *game.Player, scriptID int,
	args []protocol.ScriptArg, varps map[int]int,
	inventories map[int]protocol.ScriptInventorySnapshot) {
	if snd := senderOf(player); snd != nil {
		snd.SendPacket(protocol.EncodeWidgetRunScript(
			scriptID, args, varps, nil, inventories))
	}
}

func scriptInts(values ...int) []protocol.ScriptArg {
	args := make([]protocol.ScriptArg, len(values))
	for i, v := range values {
		args[i] = protocol.ScriptArgInt(v)
	}
	return args
}

func nearby(a, b *game.Player) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Location().Z == b.Location().Z &&
		a.PrivateArea() == b.PrivateArea() &&
		a.Location().Distance(b.Location()) <= 16 &&
		a.Location().Distance(b.Location()) >= 0
}

func hitpoints(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints)
}

// resetAttributes is Player.resetAttributes, the
// Go-applicable subset (the playerdeath.go precedent).
func resetAttributes(player *game.Player) {
	if player == nil {
		return
	}
	combat := player.GetCombat()
	if combat != nil {
		combat.SetSpecialActivated(false)
		player.SendVarp(game.SpecialAttackOrbVarp, combat.SpecialPercentage()*10)
		player.SendVarp(game.SpecialAttackStateVarp, 0)
		combat.SetVengeance(false)
		clock := combat.PoisonClock()
		clock.Stop()
		clock.ResetPhase()
	}
	game.CurePoison(&player.Mobile)
	game.TeleBlockRemove(player)
	if timers := player.GetTimers(); timers != nil {
		timers.Cancel(game.TimerKeyFreeze)
		timers.Cancel(game.TimerKeyFreezeImmunity)
	}
	if combat != nil {
		combat.SetCastSpell(nil)
		combat.SetPreviousCast(nil)
	}
	player.SetAttribute(game.RecoilDamageAttribute, 0)
	player.ClearSkull()
	game.AssignWeaponInterface(player)
	game.DeactivatePrayers(&player.Mobile)
	if eq := player.Equipment(); eq != nil {
		eq.RefreshItems()
	}
	if inv := player.Inventory(); inv != nil {
		inv.RefreshItems()
	}
	if skills := player.Skills(); skills != nil {
		for skill := 0; skill < game.SkillCount; skill++ {
			skills.SetCurrentLevels(skill, skills.RestingLevel(skill))
		}
	}
	player.SetRunEnergy(100)
	player.SendRunEnergy(player.GetRunEnergyUnits(), player.IsRunning(), player.GetWeightKg(), 0)
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
		queue.Reset(true)
	}
	if combat != nil {
		combat.SetUntargetable(false)
	}
	player.Flags = player.Flags.Set(game.FlagAppearance)
}
