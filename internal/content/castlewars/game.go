package castlewars

// Worker B: match lifecycle (Game.CastleWars.js + the game-area
// rules of Areas.CastleWars.js). Flags live in flags.go.
//
// Named gaps: bracelet charge spend at start (slice 2), bots /
// practice (slice 3, so the 15s bot countdown never applies),
// reward plaudits emit (reward shop, slice 2), waiting-room
// god-form teleport/trade blocks (slice 2), ground-item sweep
// and barricade/object-swap reset at match end (slice 2 castle
// mechanics own those objects; flag stands/drops are reset
// here). Multi-combat is the game area's IsMultiHook (worker
// A's registerAreas); friendly fire / teleport / trade are
// enforced here by plugin hooks keyed on inGame membership.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// itemCastleWarsTicket is CASTLE_WARS_TICKET (4067); worker A's
// data.go does not carry it yet.
const itemCastleWarsTicket = 4067

const (
	cwDyingAttr    = "castlewars:dying"
	cwHintAttr     = "castlewars:hint-key"
	cwFlagHeldAttr = "castlewars:flag-held-since"
)

// Typed custom-event payloads (upstream object shapes;
// consumers unported, emits fire fail-closed for parity).
type CastleWarsPlayerResultEvent struct {
	Player *game.Player
	Result string // "win" / "loss" / "tie"
}
type CastleWarsMinigamePointsEvent struct {
	Player   *game.Player
	Minigame string
	Points   int
}
type CastleWarsGameWonEvent struct {
	Team string // "saradomin" / "zamorak"
}
type CastleWarsStartedPlayerEvent struct {
	Player *game.Player
}
type CastleWarsResetEvent struct{}

func init() {
	shared.registerGame = shared.cwRegisterGame
	shared.registerFlags = shared.cwRegisterFlags
	shared.onCountdownCheck = shared.countdownCheck
	shared.onDropCarriedFlag = shared.dropCarriedFlag
	shared.onCheckTeams = shared.checkTeamsRemain
	shared.onLeaveGame = shared.leaveGame
}

// cwPacketSender is the raw-packet seam (hint arrows); worker
// A's sender interface does not carry SendPacket.
type cwPacketSender interface {
	SendPacket(packet []byte)
}

func cwSendPacket(p *game.Player, packet []byte) {
	if p == nil || p.Session == nil {
		return
	}
	if snd, ok := p.Session.(cwPacketSender); ok {
		snd.SendPacket(packet)
	}
}

func cwSendOptions(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.SendPlayerOption(attackOptionSlot, "Attack", true)
		snd.SendPlayerOption(takeFromOptionSlot, "Take-from", false)
	}
}

func cwClearOptions(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.SendPlayerOption(attackOptionSlot, "", false)
		snd.SendPlayerOption(takeFromOptionSlot, "", false)
	}
}

func cwClearHint(p *game.Player) {
	if p == nil {
		return
	}
	if p.GetAttribute(cwHintAttr) != nil {
		p.SetAttribute(cwHintAttr, nil)
		cwSendPacket(p, protocol.EncodeHintArrow(0, 0, 0, 0, 0))
	}
}

// cwTickets is the ticket award by result (OSRS Wiki,
// non-dedicated worlds): shut-out win 3, win 2, loss 1,
// 0-0 draw 1, scoring draw 2.
func cwTickets(own, other int) int {
	switch {
	case own == other && own == 0:
		return 1
	case own == other:
		return 2
	case own < other:
		return 1
	case other == 0:
		return 3
	default:
		return 2
	}
}

func cwResult(own, other int) (result, message string) {
	switch {
	case own == other:
		return "tie", "Tie game!"
	case own > other:
		return "win", "You won the game."
	default:
		return "loss", "You lost the game."
	}
}

func (s *state) participantOf(p *game.Player) *participant {
	if p == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inGame[p]
}

func (s *state) isPlaying(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.phase == phasePlaying && s.inGame[p] != nil
}

// countdownCheck begins the start countdown when both teams
// are queued and cancels it when a side empties (upstream
// beginStartCountdown / checkStartCountdown). Worker A calls
// it on waiting-room join/leave; the tick also drives it.
func (s *state) countdownCheck() {
	counts := s.queueCounts()
	botsQueued := s.queuedBots()
	s.mu.Lock()
	changed := false
	switch {
	case s.phase == phaseIdle && counts[teamSaradomin] > 0 && counts[teamZamorak] > 0:
		s.phase = phaseCountdown
		// Bots queued: the short bot countdown (Game
		// beginStartCountdown).
		s.ticksLeft = startCountdownTicks
		if botsQueued {
			s.ticksLeft = botStartCountdownSeconds * 5 / 3
		}
		changed = true
	case s.phase == phaseCountdown && (counts[teamSaradomin] == 0 || counts[teamZamorak] == 0):
		s.phase = phaseIdle
		s.ticksLeft = 0
		changed = true
	}
	s.mu.Unlock()
	if changed {
		s.updateOverlays()
	}
}

// startMatch moves every waiting player into the game
// (upstream startGame; bracelet charge is slice 2).
func (s *state) startMatch() {
	cycle := s.cycle()
	type entry struct {
		p *game.Player
		t team
	}
	s.mu.Lock()
	if s.phase == phasePlaying {
		s.mu.Unlock()
		return
	}
	var entries []entry
	counts := [3]int{}
	for p, t := range s.waiting {
		entries = append(entries, entry{p, t})
		counts[t]++
	}
	// A bot that missed the waiting room would squat the
	// lobby for the whole match; bring it in (Game startGame).
	for p, st := range s.bots {
		if st == nil || st.team == teamNone {
			continue
		}
		if _, queued := s.waiting[p]; queued {
			continue
		}
		if s.inGame[p] != nil {
			continue
		}
		entries = append(entries, entry{p, st.team})
		counts[st.team]++
	}
	if counts[teamSaradomin] == 0 || counts[teamZamorak] == 0 {
		s.phase = phaseIdle
		s.ticksLeft = 0
		s.mu.Unlock()
		s.updateOverlays()
		return
	}
	s.waiting = map[*game.Player]team{}
	s.phase = phasePlaying
	s.ticksLeft = gameTicks
	s.scores = [3]int{}
	s.matchStarted = cycle
	for _, e := range entries {
		s.inGame[e.p] = &participant{team: e.t, joinedTick: cycle, idleTicks: spawnIdleTicks}
		s.startedAt[e.p] = cycle
	}
	s.mu.Unlock()

	s.cwResetFlags()
	s.mu.Lock()
	s.resetTeamVars()
	s.mu.Unlock()
	s.emitEvent("castlewars:reset", &CastleWarsResetEvent{})
	for _, e := range entries {
		s.markTransition(e.p)
		s.applyTeamColour(e.p, e.t)
		s.emitEvent("castlewars:started-player", &CastleWarsStartedPlayerEvent{Player: e.p})
		closeOverlay(e.p)
		game.MovePlayerTo(e.p, teams[e.t].startRoom)
		cwSendOptions(e.p)
	}
	s.updateOverlays()
}

// endMatch rewards every participant, returns them to the
// lobby and resets the match (upstream endGame / rewardPlayer
// / recordWinner).
func (s *state) endMatch() {
	cycle := s.cycle()
	type entry struct {
		p       *game.Player
		part    *participant
		elapsed int64
	}
	s.mu.Lock()
	if s.phase != phasePlaying {
		s.mu.Unlock()
		return
	}
	// Claim the ending first so tick/leave hooks cannot re-enter.
	s.phase = phaseIdle
	s.ticksLeft = 0
	scores := s.scores
	var entries []entry
	teamMembers := [3]int{}
	for p, part := range s.inGame {
		joined := part.joinedTick
		if joined == 0 {
			joined = s.startedAt[p]
		}
		if joined == 0 {
			joined = s.matchStarted
		}
		entries = append(entries, entry{p, part, cycle - joined})
		teamMembers[part.team]++
	}
	s.mu.Unlock()

	if scores[teamSaradomin] != scores[teamZamorak] {
		winner := teamSaradomin
		if scores[teamZamorak] > scores[teamSaradomin] {
			winner = teamZamorak
		}
		if teamMembers[winner] > 0 {
			s.emitEvent("castlewars:game-won", &CastleWarsGameWonEvent{Team: cwTeamKey(winner)})
		}
	}
	for _, e := range entries {
		s.rewardPlayer(e.p, e.part, scores, e.elapsed)
		cwClearOptions(e.p)
		cwClearHint(e.p)
		s.cleanupPlayer(e.p, true)
	}
	// Bots log out at match end, including any that missed
	// the start and sat in a waiting room (Game endGame).
	s.removeAllBots()
	s.cwResetFlags()
	s.mu.Lock()
	s.scores = [3]int{}
	s.resetTeamVars()
	s.mu.Unlock()
	s.emitEvent("castlewars:reset", &CastleWarsResetEvent{})
	s.updateOverlays()
}

func cwTeamKey(t team) string {
	switch t {
	case teamSaradomin:
		return "saradomin"
	case teamZamorak:
		return "zamorak"
	}
	return ""
}

func (s *state) rewardPlayer(p *game.Player, part *participant, scores [3]int, elapsedTicks int64) {
	if p == nil || part == nil || part.team == teamNone {
		return
	}
	own, other := scores[part.team], scores[part.team.opposing()]
	result, message := cwResult(own, other)
	if !p.IsPlayerBot() {
		s.emitEvent("castlewars:player-result", &CastleWarsPlayerResultEvent{Player: p, Result: result})
	}
	if elapsedTicks < rewardMinimumTicks {
		p.SendMessage("You must play at least 15 minutes to receive Castle Wars rewards.")
		return
	}
	award := &CastleWarsMinigamePointsEvent{Player: p, Minigame: "castle-wars", Points: cwTickets(own, other)}
	s.emitEvent("minigame:points", award)
	tickets := award.Points
	inv := p.Inventory()
	if tickets <= 0 || inv.GetFreeSlots() == 0 ||
		inv.GetAddableAmount(game.NewItem(itemCastleWarsTicket, tickets)) < tickets {
		p.SendMessage("You don't have enough inventory space for your Castle Wars rewards.")
		return
	}
	plaudits := &castleWarsRewardPlauditsEvent{Player: p, Amount: tickets, Allow: true}
	if !p.IsPlayerBot() {
		s.emitEvent("castlewars:reward-plaudits", plaudits)
	}
	if !plaudits.Allow {
		p.SendMessage("You cannot hold any more Castle Wars plaudits.")
		return
	}
	before := inv.GetAmount(itemCastleWarsTicket)
	inv.Adds(itemCastleWarsTicket, tickets)
	delivered := inv.GetAmount(itemCastleWarsTicket) - before
	if delivered <= 0 {
		return
	}
	noteTickets240(p, delivered)
	if plaudits.Commit != nil {
		plaudits.Commit(delivered)
	}
	plural := "s"
	if delivered == 1 {
		plural = ""
	}
	p.SendMessage(fmt.Sprintf("%s You received %d Castle Wars ticket%s.", message, delivered, plural))
}

// checkTeamsRemain ends the game once a side has nobody left
// in it (upstream checkTeamsRemain).
func (s *state) checkTeamsRemain() {
	s.mu.Lock()
	playing := s.phase == phasePlaying
	counts := [3]int{}
	for _, part := range s.inGame {
		counts[part.team]++
	}
	s.mu.Unlock()
	if playing && (counts[teamSaradomin] == 0 || counts[teamZamorak] == 0) {
		s.endMatch()
	}
}

// leaveGame is the game exit portal path (upstream
// returnToLobby): the flag drops where the carrier stands,
// before the move.
func (s *state) leaveGame(p *game.Player, msg string) {
	if p == nil || s.participantOf(p) == nil {
		return
	}
	if msg != "" {
		p.SendMessage(msg)
	}
	s.dropCarriedFlag(p)
	cwClearOptions(p)
	cwClearHint(p)
	s.cleanupPlayer(p, true)
	s.checkTeamsRemain()
}

// tick is the per-tick match driver: countdown, game timer,
// spawn idle eject, own-flag castle return, flag hints and
// the timer varp.
func (s *state) tick(cycle int64) {
	// Bots first: waiting prep / role tick, and the
	// no-humans release (which may end a bot-only match).
	s.tickBots()
	s.mu.Lock()
	phase := s.phase
	s.mu.Unlock()
	switch phase {
	case phaseIdle:
		s.countdownCheck()
	case phaseCountdown:
		counts := s.queueCounts()
		if counts[teamSaradomin] == 0 || counts[teamZamorak] == 0 {
			s.countdownCheck() // cancels
			return
		}
		s.mu.Lock()
		s.ticksLeft--
		left := s.ticksLeft
		s.mu.Unlock()
		if left <= 0 {
			s.startMatch()
		}
		// Waiting timer varp is the waiting area's process hook.
	case phasePlaying:
		s.mu.Lock()
		s.ticksLeft--
		left := s.ticksLeft
		type entry struct {
			p    *game.Player
			part *participant
		}
		entries := make([]entry, 0, len(s.inGame))
		for p, part := range s.inGame {
			entries = append(entries, entry{p, part})
		}
		s.mu.Unlock()
		if left <= 0 {
			s.endMatch()
			return
		}
		// Spawn idle ejection and the status/timer overlay are
		// the game area's process hook (worker A).
		for _, e := range entries {
			s.cwReturnOwnFlagInCastle(e.p)
		}
		s.cwUpdateFlagHints()
		s.checkTeamsRemain()
	}
}

// Tick-task plumbing: the task manager may not be installed
// when register runs (hub installs it after plugin load), so
// the player-process hook retries and drives the tick itself
// until the task exists. Package vars assume one live state
// (shared), as in the other minigames.
var (
	cwTickTaskFor       *state
	cwFallbackTickCycle int64 = -1
)

func (s *state) cwEnsureTickTask() bool {
	if cwTickTaskFor == s {
		return true
	}
	if s.api == nil {
		return false
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return false
	}
	task := game.NewTask(1, func(cycle int64) bool {
		s.tick(cycle)
		return false
	})
	task.Name = "castle-wars:tick"
	tm.Schedule(task)
	cwTickTaskFor = s
	return true
}

// cwRegisterGame wires the match lifecycle hooks. Worker A's
// register.go calls it through the state.registerGame field
// (assigned in init above).
func (s *state) cwRegisterGame(api *plugins.Api) {
	s.api = api
	s.cwEnsureTickTask()
	api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
		if s.cwEnsureTickTask() {
			return
		}
		if cycle := s.cycle(); cycle != cwFallbackTickCycle {
			cwFallbackTickCycle = cycle
			s.tick(cycle)
		}
	})
	api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { s.cwLoginInside(e.Player) })
	logout := func(p *game.Player) { s.cwLogout(p) }
	api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) { logout(e.Player) })
	api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) { logout(e.Player) })
	api.OnPlayerBeforeDeath(func(e *plugins.PlayerBeforeDeathEvent) {
		if s.participantOf(e.Player) != nil {
			e.Player.SetAttribute(cwDyingAttr, true)
		} else if e.Player != nil {
			e.Player.SetAttribute(cwDyingAttr, nil)
		}
	})
	api.OnPlayerDeath(func(e *plugins.PlayerDeathEvent) { s.cwPlayerDeath(e) })
	api.OnShouldDropItemsOnDeath(func(e *plugins.ShouldDropItemsOnDeathEvent) {
		if s.participantOf(e.Player) != nil || cwDying(e.Player) {
			e.ShouldDrop = plugins.BoolPtr(false)
		}
	})
	api.OnCustomEvent("player:death-bones", func(payload any) {
		if e, ok := payload.(*game.DeathBonesEvent); ok && e != nil &&
			(s.participantOf(e.Player) != nil || cwDying(e.Player)) {
			e.Allow = false
		}
	})
	api.OnCanAttack(func(e *plugins.CanAttackEvent) { s.cwCanAttack(e) })
	api.OnCanTeleport(func(e *plugins.CanTeleportEvent) { s.cwCanTeleport(e) })
	api.OnCanTrade(func(e *plugins.CanTradeEvent) {
		a, b := s.participantOf(e.Player), s.participantOf(e.Target)
		if a != nil && b != nil && a.team != b.team {
			e.Player.SendMessage("You can't trade with the opposing team in Castle Wars.")
			e.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanEquip(func(e *plugins.CanEquipEvent) { s.cwCanEquip(e) })
	api.OnCanUnequip(func(e *plugins.CanUnequipEvent) { s.cwCanUnequip(e) })
}

func cwDying(p *game.Player) bool {
	return p != nil && p.GetAttribute(cwDyingAttr) == true
}

// cwLoginInside returns anyone logging in inside the arena or
// a waiting room to the lobby, stripped of game items
// (Areas restoreLoginInsideCastleWars). Worker A's login hook
// runs first and already cleans/moves the player; this pass
// additionally unsticks a flag whose carrier was cleaned up
// without a drop, and re-checks the match.
func (s *state) cwLoginInside(p *game.Player) {
	if p == nil {
		return
	}
	if t := s.cwCarrierTeamOf(p); t != teamNone && s.participantOf(p) == nil {
		s.cwRestoreFlagToBase(t)
	}
	loc := p.Location()
	if !inGameBounds(loc) && waitingTeamAt(loc) == teamNone {
		s.countdownCheck()
		s.checkTeamsRemain()
		return
	}
	s.dropCarriedFlag(p)
	cwClearOptions(p)
	cwClearHint(p)
	s.cleanupPlayer(p, true)
	if inGameBounds(p.Location()) || waitingTeamAt(p.Location()) != teamNone {
		game.MovePlayerTo(p, lobbyTeleport)
	}
	s.countdownCheck()
	s.checkTeamsRemain()
}

// cwLogout drops a carried flag and removes the player from
// the match/queue on logout or disconnect; the area leave
// hook's own cleanup is idempotent with this.
func (s *state) cwLogout(p *game.Player) {
	if p == nil {
		return
	}
	s.forgetBot(p)
	if s.teamOf(p) == teamNone {
		s.releaseBotsIfNoHumans()
		return
	}
	s.dropCarriedFlag(p)
	cwClearOptions(p)
	cwClearHint(p)
	s.cleanupPlayer(p, true)
	s.countdownCheck()
	s.checkTeamsRemain()
	s.releaseBotsIfNoHumans()
}

// cwPlayerDeath is the safe death: flag drops, banner is
// stripped, respawn in the team's start room (Areas
// respawnInStartRoom). A death that began in the game but
// lands after it ended stays in the lobby.
func (s *state) cwPlayerDeath(e *plugins.PlayerDeathEvent) {
	p := e.Player
	if p == nil {
		return
	}
	dying := cwDying(p)
	p.SetAttribute(cwDyingAttr, nil)
	part := s.participantOf(p)
	if part == nil {
		if dying {
			e.Handled = true
		}
		return
	}
	part.deaths++
	if e.Killer != nil && e.Killer != p {
		if killer := s.participantOf(e.Killer); killer != nil && killer.team != part.team {
			killer.kills++
		}
	}
	s.dropCarriedFlag(p)
	s.clearCastleWarsItems(p, deathRemoveItemIDs)
	part.idleTicks = spawnIdleTicks
	game.MovePlayerTo(p, cwRespawnTile(part.team, s.cycle()))
	e.Handled = true
}

// cwRespawnTile picks a tile inside the team's respawn bounds
// (upstream smartMoves into the bounds).
func cwRespawnTile(t team, cycle int64) game.Location {
	b := teams[t].respawnBounds
	w := int64(b.X2() - b.X() + 1)
	h := int64(b.Y2() - b.Y() + 1)
	if w <= 0 || h <= 0 {
		return teams[t].startRoom
	}
	n := cycle
	if n < 0 {
		n = -n
	}
	return game.Location{
		X: b.X() + int(n%w),
		Y: b.Y() + int((n/w)%h),
		Z: b.Height(),
	}
}

// cwCanTeleport blocks teleporting out of the game (Areas
// canTeleport).
func (s *state) cwCanTeleport(e *plugins.CanTeleportEvent) {
	if s.participantOf(e.Player) != nil {
		e.Player.SendMessage("You can't leave just like that!")
		e.Allow = plugins.BoolPtr(false)
	}
}

// cwCanAttack is the friendly-fire rule (Areas
// friendlyFireVerdict): inside the game only the other team
// is fair game.
func (s *state) cwCanAttack(e *plugins.CanAttackEvent) {
	if e.Attacker == nil || e.Target == nil {
		return
	}
	attacker, target := e.Attacker.AsPlayer(), e.Target.AsPlayer()
	if attacker == nil || target == nil {
		return
	}
	a, b := s.participantOf(attacker), s.participantOf(target)
	if a == nil || b == nil {
		return
	}
	if a.team == b.team {
		attacker.SendMessage("You can't attack your own team in Castle Wars.")
		e.Allow = plugins.BoolPtr(false)
		return
	}
	e.Allow = plugins.BoolPtr(true)
}

// cwCanEquip protects team colours and drops a carried
// standard when a weapon/shield is equipped over it (Areas
// protectTeamColours; Flags dropFlagForWeapon).
func (s *state) cwCanEquip(e *plugins.CanEquipEvent) {
	if e.Player == nil {
		return
	}
	if e.Slot == game.CapeSlot && s.teamOf(e.Player) != teamNone {
		e.Player.SendMessage("You can't remove your team's colours.")
		e.Allow = plugins.BoolPtr(false)
		return
	}
	s.cwDropFlagForWeapon(e.Player, e.Slot)
}

func (s *state) cwCanUnequip(e *plugins.CanUnequipEvent) {
	if e.Player == nil {
		return
	}
	if e.Slot == game.CapeSlot && s.teamOf(e.Player) != teamNone {
		e.Player.SendMessage("You can't remove your team's colours.")
		e.Allow = plugins.BoolPtr(false)
		return
	}
	if s.cwDropFlagForWeapon(e.Player, e.Slot) {
		e.Allow = plugins.BoolPtr(false)
	}
}
