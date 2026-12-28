package castlewars

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lobby: team portals (Guthix balances), entry refusals,
// waiting rooms and exit portals (Lobby.CastleWars.js +
// Areas.CastleWars.js waiting/game area rules). Bots/practice/
// god-form transformation are slice 2/3: slice 1 joins
// directly, player-only.

// chooseTeam returns the team a joiner lands on, or false when
// the requested team is already the bigger one (Lobby
// chooseTeam). teamNone is the Guthix portal: the smaller
// side, Zamorak on a tie.
func chooseTeam(counts [3]int, requested team) (team, bool) {
	if requested == teamNone {
		if counts[teamZamorak] > counts[teamSaradomin] {
			return teamSaradomin, true
		}
		return teamZamorak, true
	}
	if counts[requested] > counts[requested.opposing()] {
		return teamNone, false
	}
	return requested, true
}

// entryRefusal returns the chat reason entry is refused, or
// "" (Lobby joinWaitingRoom checks, cape before food).
func (s *state) entryRefusal(p *game.Player) string {
	if p.Equipment().ItemAt(game.CapeSlot).ID() > 0 {
		return "You can't wear capes in the arena."
	}
	if s.isFood != nil {
		for _, item := range p.Inventory().Items() {
			if item.ID() > 0 && s.isFood(p, item.ID()) {
				// RSPS-only wording; the capture only shows the
				// cape and non-combat item refusals.
				return "You may not bring your own consumables inside Castle Wars."
			}
		}
	}
	return ""
}

// refuseEntry sends the reason in chat, then the message box
// pointing at it (Lobby refuseEntry).
func refuseEntry(p *game.Player, reason string) {
	p.SendMessage(reason)
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewStatementDialogue(0, entryRefusedMessage)))
	}
}

// joinWaitingRoom queues p for requested (teamNone = Guthix
// balance) and moves them into that team's waiting room.
// Returns false when refused/full/already running.
func (s *state) joinWaitingRoom(p *game.Player, requested team) bool {
	return s.joinWaitingRoomSeed(p, requested, true)
}

// joinWaitingRoomSeed is joinWaitingRoom; seed=false is the
// practice join, which populates its own bots instead of
// the dev seed.
func (s *state) joinWaitingRoomSeed(p *game.Player, requested team, seed bool) bool {
	if p == nil {
		return false
	}
	s.mu.Lock()
	phase := s.phase
	already := s.waiting[p] != teamNone || s.inGame[p] != nil
	s.mu.Unlock()
	if phase == phasePlaying {
		p.SendMessage("There's already a Castle Wars game running. Please wait.")
		return false
	}
	if already {
		return false
	}
	if reason := s.entryRefusal(p); reason != "" {
		refuseEntry(p, reason)
		return false
	}
	chosen, ok := chooseTeam(s.queueCounts(), requested)
	if !ok {
		p.SendMessage(fmt.Sprintf("The %s team is full, try %s.",
			teams[requested].name, teams[requested.opposing()].name))
		return false
	}
	s.mu.Lock()
	s.waiting[p] = chosen
	s.mu.Unlock()
	p.SendMessage(fmt.Sprintf("You have been added to the %s team.", teams[chosen].name))
	// Upstream smartMove walks the last tiles; Go has no
	// smartMove, so this teleports (the godwars precedent).
	game.MovePlayerTo(p, teams[chosen].waitingRoom)
	s.enterArea(p, s.waitingAreas[chosen])
	if seed {
		s.maybeSeedBots(p, chosen)
	}
	return true
}

// leaveWaitingRoom returns a queued player to the lobby
// (waiting-room exit portal).
func (s *state) leaveWaitingRoom(p *game.Player) {
	s.cleanupPlayer(p, true)
	s.triggerCountdownCheck()
	s.releaseBotsIfNoHumans()
}

// triggerCountdownCheck asks worker B to begin/cancel the start
// countdown after a queue change.
func (s *state) triggerCountdownCheck() {
	if s.onCountdownCheck != nil {
		s.onCountdownCheck()
	}
}

// enterArea moves p's area membership to area, firing leave/
// enter hooks (the pestcontrol moveBetweenAreas precedent:
// Area.Enter alone does not record the actor's area).
func (s *state) enterArea(p *game.Player, area *game.Area) {
	if area == nil {
		return
	}
	if current := p.Area(); current != nil && current != area {
		current.Leave(p, false)
		if p.Area() == current {
			p.SetArea(nil)
		}
	}
	if p.Area() != area {
		area.Enter(p)
		if p.Area() != area {
			p.SetArea(area)
		}
	}
}

// onObject routes lobby/waiting/game object clicks (Lobby
// useCastleWarsPortal): lobby bank chest and team portals,
// waiting-room exit portals, game exit portals.
func (s *state) onObject(e *plugins.ObjectInteractionEvent) {
	if e.Player == nil {
		return
	}
	loc := e.Location
	switch {
	case inLobbyBounds(loc):
		if e.ObjectID == objBankChest {
			if e.ClickType == 1 {
				game.BankOpen(e.Player)
			} else {
				e.Player.SendMessage("The Grand Exchange is not available here.")
			}
			e.Handled = true
			return
		}
		if requested, ok := lobbyPortals[e.ObjectID]; ok {
			s.joinWaitingRoom(e.Player, requested)
			e.Handled = true
		}
	case waitingTeamAt(loc) != teamNone && waitingExitIDs[e.ObjectID]:
		s.leaveWaitingRoom(e.Player)
		e.Handled = true
	case inGameBounds(loc) && gameExitIDs[e.ObjectID]:
		s.exitGamePortal(e.Player, "The Castle Wars game has ended for you.")
		e.Handled = true
	}
}

// exitGamePortal exits an in-game player to the lobby via worker
// B's hook (flag drop, teams-remain check); the fallback
// cleans up directly so exit portals work before B lands.
func (s *state) exitGamePortal(p *game.Player, msg string) {
	if s.onLeaveGame != nil {
		s.onLeaveGame(p, msg)
		return
	}
	if s.onDropCarriedFlag != nil {
		s.onDropCarriedFlag(p)
	}
	if msg != "" {
		p.SendMessage(msg)
	}
	s.cleanupPlayer(p, true)
	if s.onCheckTeams != nil {
		s.onCheckTeams()
	}
}

// toggleCombatExperience is Lanthus' Disable-XP option (Lobby
// toggleCombatExperience). The Trade option is the reward
// shop, slice 2.
func (s *state) toggleCombatExperience(e *plugins.NpcInteractionEvent) bool {
	p := e.Player
	disabled := p.GetAttribute(combatXPDisabledAttr) == true
	verb := "Disable"
	if disabled {
		verb = "Enable"
	}
	if s.api == nil {
		return true
	}
	s.api.SendMultiChatboxPrompt(p, verb+" combat XP during Castle Wars?",
		"Yes", plugins.PromptCallback(func(*game.Player, int, string) {
			if (p.GetAttribute(combatXPDisabledAttr) == true) != disabled {
				return
			}
			p.SetAttribute(combatXPDisabledAttr, !disabled)
			state := "disabled"
			if disabled {
				state = "enabled"
			}
			p.SendMessage("Combat XP is now " + state + " during Castle Wars.")
		}),
		"Cancel", plugins.PromptCallback(func(*game.Player, int, string) {}))
	return true
}

// --- Areas (Areas.CastleWars.js) --------------------------------

// registerAreas builds and registers the lobby, both waiting
// rooms and the game area. Registration order is priority
// order; waiting rooms sit inside the game box bounds, so
// they register before the game area.
func (s *state) registerAreas(api *plugins.Api) {
	s.lobbyArea = game.NewArea("Castle Wars Lobby", lobbyBounds)
	api.RegisterArea(s.lobbyArea)
	for _, t := range []team{teamSaradomin, teamZamorak} {
		area := game.NewArea(teams[t].name+" waiting room", teams[t].waitingBounds)
		area.PostEnterHook = func(actor game.AreaActor) {
			if p := actor.AsPlayer(); p != nil {
				s.waitingEnter(p, t)
			}
		}
		area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
			if p := actor.AsPlayer(); p != nil {
				s.waitingLeave(p, logout)
			}
		}
		area.ProcessHook = func(actor game.AreaActor) {
			if p := actor.AsPlayer(); p != nil {
				p.SendVarp(timerVarp, s.countdownSecondsLeft())
			}
		}
		s.waitingAreas[t] = area
		api.RegisterArea(area)
	}
	// Surface polygon approximated by its bounding box on each
	// castle plane (see gamePolygon); inGameBounds stays exact
	// for portal/login checks.
	gameBounds := append([]game.Boundary{}, gameBoxBounds...)
	for z := 0; z <= 3; z++ {
		gameBounds = append(gameBounds, game.NewBoundary(2368, 2432, 3072, 3136, z))
	}
	s.gameArea = game.NewArea("Castle Wars", gameBounds)
	s.gameArea.IsMultiHook = func() bool { return true }
	s.gameArea.PostEnterHook = func(actor game.AreaActor) {
		if p := actor.AsPlayer(); p != nil {
			s.gameEnter(p)
		}
	}
	s.gameArea.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if p := actor.AsPlayer(); p != nil {
			s.gameLeave(p, logout)
		}
	}
	s.gameArea.ProcessHook = func(actor game.AreaActor) {
		if p := actor.AsPlayer(); p != nil {
			s.gameProcess(p)
		}
	}
	// Friendly-fire / trade / teleport rules are worker B's
	// plugin hooks keyed on inGame membership (game.go);
	// registering them here too would double the messages.
	api.RegisterArea(s.gameArea)
}

// waitingEnter is the waiting-area postEnter: record team,
// equip colours, show the waiting overlay, trigger the
// countdown check and report the wait. God-form
// transformation is slice 2.
func (s *state) waitingEnter(p *game.Player, t team) {
	s.mu.Lock()
	if s.inGame[p] == nil {
		s.waiting[p] = t
	}
	s.mu.Unlock()
	s.applyTeamColour(p, t)
	s.waitingOverlay(p)
	s.triggerCountdownCheck()
	if seconds := s.countdownSecondsLeft(); seconds > 0 {
		p.SendMessage(fmt.Sprintf("Next game begins in %d seconds.", seconds))
	} else {
		p.SendMessage("Waiting for players to join the other team.")
	}
}

// waitingLeave is the waiting-area postLeave: leaving takes
// back game items/team and restores stats, unless B is moving
// the player into the game (transition mark).
func (s *state) waitingLeave(p *game.Player, logout bool) {
	if s.takeTransition(p) {
		return
	}
	s.mu.Lock()
	_, queued := s.waiting[p]
	s.mu.Unlock()
	if !queued {
		return
	}
	s.cleanupPlayer(p, logout)
	s.triggerCountdownCheck()
}

// gameEnter is the game-area postEnter: only participants of
// a running game stay; anyone else returns to the lobby.
func (s *state) gameEnter(p *game.Player) {
	s.mu.Lock()
	playing := s.phase == phasePlaying
	t := teamNone
	if part := s.inGame[p]; part != nil {
		t = part.team
	} else if queued := s.waiting[p]; queued != teamNone && playing {
		// B normally creates participants in startMatch; cover
		// a direct waiting->game move here.
		t = queued
		s.inGame[p] = &participant{team: t, joinedTick: s.cycle(), idleTicks: spawnIdleTicks}
		s.startedAt[p] = s.cycle()
		delete(s.waiting, p)
	}
	s.mu.Unlock()
	if !playing || t == teamNone {
		s.cleanupPlayer(p, true)
		return
	}
	s.applyTeamColour(p, t)
	if snd := senderOf(p); snd != nil {
		snd.SendPlayerOption(attackOptionSlot, "Attack", true)
		snd.SendPlayerOption(takeFromOptionSlot, "Take-from", false)
	}
	s.statusOverlay(p)
}

// gameLeave is the game-area postLeave: clear options/
// overlay, drop a carried flag before stripping items, clean
// up, and let B check whether a side emptied.
func (s *state) gameLeave(p *game.Player, logout bool) {
	if snd := senderOf(p); snd != nil {
		snd.SendPlayerOption(attackOptionSlot, "", false)
		snd.SendPlayerOption(takeFromOptionSlot, "", false)
	}
	if s.onDropCarriedFlag != nil {
		s.onDropCarriedFlag(p)
	}
	s.mu.Lock()
	_, wasInGame := s.inGame[p]
	s.mu.Unlock()
	s.cleanupPlayer(p, logout)
	if wasInGame && s.onCheckTeams != nil {
		s.onCheckTeams()
	}
}

// gameProcess is the game-area per-tick process: status vars
// and spawn idle ejection (Areas ejectIdlersFromSpawn).
func (s *state) gameProcess(p *game.Player) {
	s.mu.Lock()
	part := s.inGame[p]
	s.mu.Unlock()
	if part == nil {
		return
	}
	s.statusOverlay(p)
	inSpawn := teams[part.team].respawnBounds.Inside(p.Location())
	if snd := senderOf(p); snd != nil {
		text := ""
		if inSpawn {
			text = fmt.Sprintf("You have %s to leave the respawn room.", formatTicks(part.idleTicks))
		}
		snd.SendString(text, ejectTextUID[part.team])
	}
	if !inSpawn {
		part.idleTicks = spawnIdleTicks
		return
	}
	if p.IsPlayerBot() {
		return
	}
	if part.idleTicks > 0 {
		part.idleTicks--
	}
	if part.idleTicks <= 0 {
		p.SendMessage("You idled too long in the respawn room.")
		s.exitGamePortal(p, "")
	}
}

// formatTicks renders ticks as mm:ss (Areas formatTicks).
func formatTicks(ticks int) string {
	totalSeconds := ticks * 3 / 5
	if totalSeconds < 0 {
		totalSeconds = 0
	}
	return fmt.Sprintf("%02d:%02d", totalSeconds/60, totalSeconds%60)
}

// friendlyFireVerdict: inside the game only the other team
// is fair game; nil leaves anyone else to other rules.
func (s *state) friendlyFireVerdict(attacker, target *game.Player) *bool {
	if attacker == nil || target == nil {
		return nil
	}
	attackerTeam, targetTeam := s.teamOf(attacker), s.teamOf(target)
	if attackerTeam == teamNone || targetTeam == teamNone {
		return nil
	}
	allow := attackerTeam != targetTeam
	if !allow {
		attacker.SendMessage("You can't attack your own team in Castle Wars.")
	}
	return &allow
}

// restoreLoginInside returns anyone logging in inside a
// waiting room or the arena to the lobby, stripped of game
// items (Areas restoreLoginInsideCastleWars).
func (s *state) restoreLoginInside(p *game.Player) {
	if p == nil {
		return
	}
	loc := p.Location()
	if waitingTeamAt(loc) == teamNone && !inGameBounds(loc) {
		return
	}
	s.cleanupPlayer(p, true)
}

// protectTeamColours refuses cape equip/unequip while queued
// or in game (Areas protectTeamColours).
func (s *state) protectTeamColours(p *game.Player, slot int) *bool {
	if slot != game.CapeSlot || s.teamOf(p) == teamNone {
		return nil
	}
	p.SendMessage("You can't remove your team's colours.")
	no := false
	return &no
}

// playerGone cleans up on logout/disconnect (area leave also
// fires; cleanup is idempotent, flag drop runs once because
// B clears the carrier).
func (s *state) playerGone(p *game.Player) {
	if p == nil || s.teamOf(p) == teamNone {
		return
	}
	s.mu.Lock()
	_, wasInGame := s.inGame[p]
	s.mu.Unlock()
	if wasInGame && s.onDropCarriedFlag != nil {
		s.onDropCarriedFlag(p)
	}
	s.cleanupPlayer(p, true)
	if wasInGame {
		if s.onCheckTeams != nil {
			s.onCheckTeams()
		}
	} else {
		s.triggerCountdownCheck()
	}
	s.releaseBotsIfNoHumans()
}
