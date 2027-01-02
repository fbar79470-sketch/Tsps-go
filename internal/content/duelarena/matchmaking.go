package duelarena

import (
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Ranked 1v1 matchmaking (Matchmaking.DuelArena.js):
// sign-up, pairing, the invitation, the staging area,
// readying, and settlement.

const (
	groupingGroup  = 76
	groupingChild  = 2
	sidePanel      = "pvp_arena_sidepanel"
	sideOptions    = "pvp_arena_sideoptions"
	stagingHUD     = "pvp_arena_stagingarea_hud"
	overlayHUD     = "toplevel_osrs_stretch:overlay_hud"
	overlayAtmos   = "toplevel_osrs_stretch:overlay_atmosphere"
	affinityNone   = 1
	affinitySigned = 3
)

type match struct {
	state    *state
	players  [2]*game.Player
	build    int
	elapsed  int
	arrived  map[*game.Player]bool
	ready    map[*game.Player]bool
	stakes   map[*game.Player]int
	taken    map[*game.Player]int
	gains    map[*game.Player]int
	swapped  bool
	timeLeft *int
	area     *game.TemplatedInstanceArea
	origin   [2]int
	phase    string // invited | fighting | over
	leaving  map[*game.Player]bool
	lossLine *lossLine
}

type lossLine struct {
	player *game.Player
	text   string
}

func (s *state) newMatch(players [2]*game.Player) *match {
	return &match{
		state: s, players: players,
		build:   weeklyBuild(s.nowMs()),
		arrived: map[*game.Player]bool{},
		ready:   map[*game.Player]bool{},
		stakes:  map[*game.Player]int{},
		taken:   map[*game.Player]int{},
		gains:   map[*game.Player]int{},
		phase:   "invited",
		leaving: map[*game.Player]bool{},
		origin:  [2]int{stagingChunk[0] * 8, stagingChunk[1] * 8},
	}
}

func (m *match) other(player *game.Player) *game.Player {
	if m.players[0] == player {
		return m.players[1]
	}
	return m.players[0]
}

func (s *state) popup(player *game.Player, key string) {
	s.emitEvent("notification:show", map[string]any{
		"player": player,
		"title":  message("popupTitle", nil),
		"text":   message(key, nil),
	})
}

func (m *match) invite() {
	s := m.state
	for _, player := range m.players {
		s.matchOf[player] = m
		delete(s.signedUp, player)
		before := s.rankOf(player)
		s.addRank(player, -rankedData.upfront)
		m.taken[player] = before - s.rankOf(player)
		s.varbit(player, "pvpa_upfront_paid", 1)
		s.varbit(player, "pvpa_invitation_fightworld", rankedData.world)
		s.groupInvited(player)
		player.SendMessage(message("rankedInvited", nil))
		s.popup(player, "rankedInvitedPopup")
	}
	s.every(m.tick)
}

func (m *match) tick() bool {
	s := m.state
	if m.phase == "over" || m.phase == "fighting" {
		return false
	}
	m.elapsed++
	for _, player := range m.players {
		if m.arrived[player] {
			continue
		}
		if !s.inZone(player) {
			s.unsuitable(player)
			return false
		}
		if m.elapsed%rankedData.remindEvery == 0 {
			player.SendMessage(message("rankedWaiting", nil))
		}
		if m.elapsed%rankedData.popupEvery == 0 {
			s.popup(player, "rankedWaitingPopup")
		}
	}
	if m.timeLeft != nil {
		*m.timeLeft--
		if *m.timeLeft < 0 {
			*m.timeLeft = 0
		}
		if *m.timeLeft%rankedData.timerEvery == 0 {
			for player := range m.arrived {
				m.sendTime(player)
			}
		}
		if *m.timeLeft == 0 {
			if len(m.arrived) == len(m.players) {
				m.fight()
			} else {
				m.lapse()
			}
			return false
		}
	}
	if m.elapsed >= rankedData.inviteTicks && len(m.arrived) < len(m.players) {
		m.lapse()
		return false
	}
	return true
}

func (m *match) sendTime(player *game.Player) {
	left := 0
	if m.timeLeft != nil {
		left = *m.timeLeft
	}
	m.state.varbit(player, "pvpa_stagingarea_timeremaining", left)
}

func (m *match) stagingArea() *game.TemplatedInstanceArea {
	if m.area != nil {
		return m.area
	}
	area := game.NewTemplatedInstanceArea(stagingSize[0], stagingSize[1])
	for z := 0; z < stagingPlanes; z++ {
		for x := 0; x < stagingSize[0]; x++ {
			for y := 0; y < stagingSize[1]; y++ {
				area.SetChunk(z, x, y, &game.TemplateChunk{
					SourceChunkX: stagingChunk[0] + x,
					SourceChunkY: stagingChunk[1] + y,
					SourcePlane:  z,
				})
			}
		}
	}
	hooks := area.Area
	hooks.CanAttackHook = func(game.AreaActor, game.AreaActor, any) *bool {
		return plugins.BoolPtr(false)
	}
	hooks.CanTeleportHook = func(*game.Player, int, any) *bool {
		return plugins.BoolPtr(false)
	}
	hooks.CanTradeHook = func(*game.Player, *game.Player) *bool {
		return plugins.BoolPtr(false)
	}
	superPostLeave := hooks.PostLeaveHook
	hooks.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if player := actor.AsPlayer(); player != nil {
			m.leftStaging(player, logout)
			if logout {
				player.SetLocation(game.Location{
					X: stagingOut[0], Y: stagingOut[1], Z: stagingOut[2],
				})
			}
		}
		if superPostLeave != nil {
			superPostLeave(actor, logout)
		}
	}
	m.area = area
	return area
}

func (m *match) at(tile [3]int) game.Location {
	return m.stagingArea().Tile(tile[0]-m.origin[0], tile[1]-m.origin[1], tile[2])
}

func (m *match) arrive(player *game.Player, landing [3]int) {
	s := m.state
	if m.arrived[player] || m.phase != "invited" {
		return
	}
	area := m.stagingArea()
	m.arrived[player] = true
	s.groupLeave(player)
	s.varbit(player, "pvpa_owed_join_refund", 1)
	s.varbit(player, "pvpa_stagingarea_iamready", 0)
	s.varbit(player, "pvpa_affinitystatus", affinityNone)
	s.varbit(player, "pvpa_invitation_fightworld", 0)
	area.Enter(player)
	game.MovePlayerTo(player, m.at(landing))
	player.SendMessage(message("readyHint", nil))
	if snd := senderOf(player); snd != nil {
		snd.SendSubInterface(s.component(overlayHUD),
			s.interfaceID(stagingHUD), 1)
		snd.SendPlayerOption(duelOption, "", false)
	}
	if m.timeLeft == nil {
		left := rankedData.stagingTicks
		m.timeLeft = &left
	}
	m.sendTime(player)
	if len(m.arrived) == len(m.players) {
		m.swap()
	}
}

func (m *match) swap() {
	s := m.state
	if m.swapped {
		return
	}
	m.swapped = true
	ranks := map[*game.Player]int{}
	for _, player := range m.players {
		taken, ok := m.taken[player]
		if !ok {
			taken = rankedData.upfront
		}
		ranks[player] = s.rankOf(player) + taken
	}
	for _, player := range m.players {
		other := m.other(player)
		stake := stakeAgainst(ranks[player], ranks[other])
		m.stakes[player] = stake
		m.gains[player] = gainAgainst(ranks[player], ranks[other])
		before := s.rankOf(player)
		s.addRank(player, m.taken[player]-stake)
		m.taken[player] -= s.rankOf(player) - before
		s.varbit(player, "pvpa_owed_join_refund", 0)
		s.varbit(player, "pvpa_upfront_paid", 0)
	}
}

func (m *match) toggleReady(player *game.Player) {
	if !m.arrived[player] || m.phase != "invited" {
		return
	}
	if m.ready[player] {
		delete(m.ready, player)
	} else {
		m.ready[player] = true
	}
	ready := 0
	if m.ready[player] {
		ready = 1
	}
	m.state.varbit(player, "pvpa_stagingarea_iamready", ready)
	if len(m.ready) == len(m.players) && len(m.arrived) == len(m.players) {
		m.fight()
	}
}

func (m *match) fight() {
	s := m.state
	if m.phase != "invited" {
		return
	}
	m.phase = "fighting"
	for _, player := range m.players {
		s.lockBuild(player, nil)
		if snd := senderOf(player); snd != nil {
			snd.SendInterfaceRemoval()
			snd.CloseSubInterface(s.component(overlayHUD))
		}
		s.varbit(player, "pvpa_stagingarea_iamready", 0)
	}
	if s.startFight(m.players, m.build, m.mode()) == nil {
		m.phase = "invited"
		m.refundAll()
		arrived := []*game.Player{}
		for player := range m.arrived {
			arrived = append(arrived, player)
		}
		for _, player := range arrived {
			m.sendOut(player)
		}
		m.end()
	}
}

func (m *match) mode() fightMode {
	return fightMode{
		label:         "Ranked",
		participation: rankedParticipationAttr,
		wins:          rankedWinsAttr,
		won: func(f *fight, winner, loser *game.Player) {
			m.won(winner, loser)
		},
		drawn: func(f *fight) { m.refundAll() },
		left: func(f *fight, player *game.Player, logout bool) {
			m.leftFight(player)
		},
	}
}

func (m *match) won(winner, loser *game.Player) {
	s := m.state
	gain := m.gains[winner]
	s.addRank(winner, m.taken[winner]+gain)
	points := s.winPoints(winner)
	s.grantMatchPoints241(winner, points)
	winner.SendMessage(message("rankedWon", map[string]string{
		"rank": itoa(gain), "points": itoa(points),
	}))
	if loser != nil {
		s.grantMatchPoints241(loser, rankedData.lossPoints)
		s.endStreak(loser)
		m.lossLine = &lossLine{player: loser, text: message("rankedLost",
			map[string]string{
				"rank":   itoa(m.stakes[loser]),
				"points": itoa(rankedData.lossPoints),
			})}
	}
}

func (m *match) leftFight(player *game.Player) {
	if m.lossLine != nil && m.lossLine.player == player {
		player.SendMessage(m.lossLine.text)
		m.lossLine = nil
	}
	m.leaving[player] = true
	if m.leaving[m.players[0]] && m.leaving[m.players[1]] {
		m.end()
	}
}

func (m *match) refundAll() {
	for _, player := range m.players {
		if taken := m.taken[player]; taken != 0 {
			m.state.addRank(player, taken)
		}
	}
	m.stakes = map[*game.Player]int{}
	m.taken = map[*game.Player]int{}
}

func (m *match) lapse() {
	for _, player := range m.players {
		if m.arrived[player] {
			m.cancelFor(player, "opponentLate")
		} else {
			m.noShow(player)
		}
	}
	m.end()
}

func (m *match) noShow(player *game.Player) {
	s := m.state
	s.groupLeave(player)
	s.varbit(player, "pvpa_affinitystatus", affinityNone)
	s.varbit(player, "pvpa_invitation_fightworld", 0)
	s.later(4, func() { s.varbit(player, "pvpa_upfront_paid", 0) })
}

func (m *match) cancelFor(player *game.Player, reason string) {
	s := m.state
	s.addRank(player, m.taken[player])
	delete(m.taken, player)
	delete(m.stakes, player)
	s.groupLeave(player)
	s.varbit(player, "pvpa_owed_join_refund", 0)
	s.varbit(player, "pvpa_upfront_paid", 0)
	s.varbit(player, "pvpa_affinitystatus", affinityNone)
	s.varbit(player, "pvpa_invitation_fightworld", 0)
	player.SendMessage(message(reason, nil))
	if m.arrived[player] {
		m.forget(player)
		s.fadeThen(player, func() { m.sendOut(player) })
	}
}

func (m *match) abandon(player *game.Player, logout bool) {
	s := m.state
	if m.phase != "invited" || !m.arrived[player] {
		return
	}
	other := m.other(player)
	if m.swapped {
		s.endStreak(player)
		player.SendMessage(message("rankedAbandoned",
			map[string]string{"rank": itoa(m.stakes[player])}))
		delete(m.stakes, player)
	}
	if !logout {
		m.sendOut(player)
	} else {
		m.forget(player)
		player.SetLocation(game.Location{
			X: stagingOut[0], Y: stagingOut[1], Z: stagingOut[2],
		})
	}
	if other != nil {
		m.cancelFor(other, "opponentLeft")
	}
	m.end()
}

func (m *match) withdraw(player *game.Player) {
	if m.phase != "invited" || m.arrived[player] {
		return
	}
	m.noShow(player)
	if other := m.other(player); other != nil {
		m.cancelFor(other, "opponentLate")
	}
	m.end()
}

func (m *match) sendOut(player *game.Player) {
	m.forget(player)
	game.MovePlayerTo(player, game.Location{
		X: stagingOut[0], Y: stagingOut[1], Z: stagingOut[2],
	})
	if m.area != nil && player.Area() == m.area.Area {
		m.area.Leave(player, false)
	}
}

func (m *match) forget(player *game.Player) {
	s := m.state
	m.leaving[player] = true
	delete(m.arrived, player)
	delete(m.ready, player)
	s.lockBuild(player, nil)
	s.varbit(player, "pvpa_stagingarea_iamready", 0)
	if snd := senderOf(player); snd != nil {
		snd.CloseSubInterface(s.component(overlayHUD))
	}
}

func (m *match) leftStaging(player *game.Player, logout bool) {
	if m.phase == "fighting" || m.leaving[player] {
		return
	}
	m.abandon(player, logout)
}

func (m *match) end() {
	s := m.state
	if m.phase == "over" {
		return
	}
	m.phase = "over"
	for _, player := range m.players {
		if s.matchOf[player] == m {
			delete(s.matchOf, player)
		}
		s.lockBuild(player, nil)
	}
}

func (s *state) fadeThen(player *game.Player, move func()) {
	snd := senderOf(player)
	if snd != nil {
		s.mountWithOptions(player, s.component(overlayAtmos),
			s.interfaceID("fade_overlay"), 1,
			protocol.WidgetOpenSubOptions{
				PostScripts: []protocol.WidgetScript{{
					ScriptID: 948,
					Args:     scriptInts(0, 255, 0, 0, 15),
				}},
			})
	}
	s.later(1, func() {
		if !player.IsRegistered() {
			return
		}
		move()
		s.later(1, func() {
			if snd != nil {
				snd.CloseSubInterface(s.component(overlayAtmos))
			}
		})
	})
}

// --- signing up and pairing ---

func (s *state) matchBusy(player *game.Player) bool {
	return s.fightOf[player] != nil || hitpoints(player) <= 0 ||
		player.IsDying() || player.Dueling().InDuel() ||
		s.matchOf[player] != nil
}

func (s *state) signUp(player *game.Player) {
	if !s.membersWorld || s.matchOf[player] != nil {
		return
	}
	if _, signed := s.signedUp[player]; signed {
		return
	}
	s.groupJoin(player, func() {
		s.signedUp[player] = s.cycle()
		s.varbit(player, "pvpa_affinitystatus", affinitySigned)
		s.ensurePairing()
	})
}

func (s *state) unsuitable(player *game.Player) {
	player.SendMessage(message("leftArena", nil))
	s.leaveGroup(player)
}

func (s *state) leaveGroup(player *game.Player) {
	if m := s.matchOf[player]; m != nil {
		m.withdraw(player)
	}
	delete(s.signedUp, player)
	s.groupLeave(player)
	s.varbit(player, "pvpa_affinitystatus", affinityNone)
}

func (s *state) pairUp() bool {
	waiting := []*game.Player{}
	for player := range s.signedUp {
		if player.IsRegistered() && !s.matchBusy(player) {
			waiting = append(waiting, player)
		}
	}
	sort.SliceStable(waiting, func(i, j int) bool {
		return s.signedUp[waiting[i]] < s.signedUp[waiting[j]]
	})
	used := map[*game.Player]bool{}
	for _, player := range waiting {
		if used[player] {
			continue
		}
		var best *game.Player
		for _, other := range waiting {
			if other == player || used[other] {
				continue
			}
			if best == nil ||
				abs(s.rankOf(other)-s.rankOf(player)) <
					abs(s.rankOf(best)-s.rankOf(player)) {
				best = other
			}
		}
		if best == nil {
			continue
		}
		used[player] = true
		used[best] = true
		s.newMatch([2]*game.Player{player, best}).invite()
	}
	if len(s.signedUp) == 0 {
		s.pairing = false
	}
	return s.pairing
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *state) ensurePairing() {
	if s.pairing {
		return
	}
	s.pairing = true
	ticks := 0
	s.every(func() bool {
		signed := []*game.Player{}
		for player := range s.signedUp {
			signed = append(signed, player)
		}
		for _, player := range signed {
			if !s.inZone(player) {
				s.unsuitable(player)
			}
		}
		if len(s.signedUp) == 0 {
			s.pairing = false
		}
		ticks++
		if ticks%rankedData.pairEvery == 0 {
			return s.pairUp()
		}
		return s.pairing
	})
}

// --- the side panel ---

func (s *state) mountPanel(player *game.Player) {
	affinity := affinityNone
	if _, signed := s.signedUp[player]; signed || s.matchOf[player] != nil {
		affinity = affinitySigned
	}
	s.varbit(player, "pvpa_affinitystatus", affinity)
}

func (s *state) openPvpArena(event *plugins.InterfaceActionClickEvent) {
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	if !event.HasGroupID || event.GroupID != groupingGroup ||
		!event.HasChildID || event.ChildID != groupingChild || op != 1 {
		return
	}
	if !s.membersWorld {
		return
	}
	event.Handled = true
	player := event.Player
	s.emitEvent("side-channels:replace-grouping", map[string]any{
		"player":  player,
		"group":   s.interfaceID(sidePanel),
		"onMount": func() { s.mountPanel(player) },
	})
}

func (s *state) upstairs(player *game.Player) bool {
	m := s.matchOf[player]
	return m != nil && m.arrived[player]
}

func (s *state) findGroup(player *game.Player) {
	s.multiPrompt(player, message("findTitle", nil),
		message("groupTournaments", nil),
		func() { player.SendMessage(message("noTournaments", nil)) },
		message("groupDuels", nil), func() { s.groupView(player) },
		message("groupUnofficial", nil),
		func() { player.SendMessage(message("noTournaments", nil)) },
		"Cancel", func() {})
}

func (s *state) sidePanelButton(event *plugins.InterfaceActionClickEvent) {
	player := event.Player
	clicked := func(name string) bool {
		return event.ButtonID == s.component(name)
	}
	switch {
	case clicked(sidePanel + ":close"):
		s.emitEvent("side-channels:replace-grouping", map[string]any{
			"player": player, "group": nil,
		})
	case clicked(sidePanel + ":right"):
		_, signed := s.signedUp[player]
		if signed || (s.matchOf[player] != nil && !s.upstairs(player)) {
			s.leaveGroup(player)
		} else if s.upstairs(player) || !s.inZone(player) {
			player.SendMessage(message("noRecruiting", nil))
		} else {
			s.findGroup(player)
		}
	case clicked(sidePanel + ":left"):
		_, signed := s.signedUp[player]
		canSignUp := !signed && s.matchOf[player] == nil && s.viewers[player]
		if canSignUp && !s.inZone(player) {
			player.SendMessage(message("noRecruiting", nil))
		} else if canSignUp {
			s.signUp(player)
		} else if snd := senderOf(player); snd != nil {
			snd.SendInterface(s.interfaceID(sideOptions))
		}
	case clicked(sidePanel + ":worldhop"):
		m := s.matchOf[player]
		if m == nil || m.arrived[player] {
			return
		}
		event.Handled = true
		s.fadeThen(player, func() {
			m.arrive(player, stagingLandings["pvpa_stagingarea_entry"])
		})
		return
	case clicked(sideOptions + ":com_3"):
		if snd := senderOf(player); snd != nil {
			snd.SendInterfaceRemoval()
		}
	default:
		return
	}
	event.Handled = true
}

// --- steps, chest, ready ---

func (s *state) stepsUp(landingName string) func(*plugins.ObjectInteractionEvent) bool {
	return func(event *plugins.ObjectInteractionEvent) bool {
		player := event.Player
		m := s.matchOf[player]
		if m == nil || m.phase != "invited" || m.arrived[player] {
			player.SendMessage(message("noInvitation", nil))
			return true
		}
		m.arrive(player, stagingLandings[landingName])
		return true
	}
}

func (s *state) stepsDown(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	m := s.matchOf[player]
	if m == nil || !m.arrived[player] {
		return false
	}
	s.multiPrompt(player, message("abandonTitle", nil),
		"Abandon the fight", func() { m.abandon(player, false) },
		"Cancel", func() {})
	return true
}

func (s *state) stagingChest(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	m := s.matchOf[player]
	if m == nil || !m.arrived[player] {
		return false
	}
	build := m.build
	s.lockBuild(player, &build)
	s.openChest(player, rankedBattle)
	return true
}

func (s *state) readyButton(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	m := s.matchOf[player]
	if m == nil || !m.arrived[player] {
		return false
	}
	m.toggleReady(player)
	return true
}

func (s *state) matchGone(player *game.Player) {
	delete(s.signedUp, player)
	s.groupForget(player)
	m := s.matchOf[player]
	if m == nil || m.phase != "invited" {
		return
	}
	if m.arrived[player] {
		m.abandon(player, true)
	} else {
		m.withdraw(player)
	}
}

func (s *state) matchShutdown() {
	matches := map[*match]bool{}
	for _, m := range s.matchOf {
		matches[m] = true
	}
	for m := range matches {
		if m.phase != "invited" {
			continue
		}
		for _, player := range m.players {
			upstairs := m.arrived[player]
			m.cancelFor(player, "opponentLate")
			if upstairs {
				m.sendOut(player)
			}
		}
		m.end()
	}
}
