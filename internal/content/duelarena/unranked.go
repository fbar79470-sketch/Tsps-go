package duelarena

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Unranked duels (UnrankedDuel.DuelArena.js): the
// challenge and the duel screen.

type invite struct {
	target  *game.Player
	expires int64 // ms
}

type duelScreen struct {
	players         [2]*game.Player
	build           int
	stage           string // build | loadout
	acceptedBuild   map[*game.Player]bool
	acceptedLoadout map[*game.Player]bool
}

func (screen *duelScreen) other(player *game.Player) *game.Player {
	if screen.players[0] == player {
		return screen.players[1]
	}
	return screen.players[0]
}

func (s *state) onPvpArenaWorld() bool {
	if s.api == nil {
		return false
	}
	value, _ := s.api.GetPluginConfig("DuelArena:pvpArenaWorld", false).(bool)
	return value
}

func (s *state) unrankedBusy(player *game.Player) bool {
	return s.duelScreens[player] != nil || s.fightOf[player] != nil ||
		s.sessions[player] != nil || s.matchOf[player] != nil ||
		hitpoints(player) <= 0 || player.IsDying()
}

func (s *state) invitedBy(player, target *game.Player) bool {
	inv := s.invites[target]
	return inv != nil && inv.target == player && inv.expires > s.nowMs()
}

func (s *state) challenge(player, target *game.Player) {
	if s.unrankedBusy(player) || s.unrankedBusy(target) ||
		!nearby(player, target) {
		return
	}
	if s.invitedBy(player, target) {
		s.acceptInvite(player, target)
		return
	}
	if s.onPvpArenaWorld() {
		s.invite(player, target)
		return
	}
	if s.legacyPending(player, target) {
		s.legacyChallenge(player, target)
		return
	}
	s.multiPrompt(player, message("duelType", nil),
		"Unranked Duel", func() { s.invite(player, target) },
		"Legacy Duel", func() { s.legacyChallenge(player, target) })
}

func (s *state) invite(player, target *game.Player) {
	if s.unrankedBusy(player) || s.unrankedBusy(target) ||
		!nearby(player, target) {
		return
	}
	if s.invitedBy(player, target) {
		s.acceptInvite(player, target)
		return
	}
	s.invites[player] = &invite{
		target: target, expires: s.nowMs() + inviteTicks*600,
	}
	s.chat(player, chatTrade, message("challenging",
		map[string]string{"name": target.GetDisplayName()}), nil)
	s.chat(target, chatChalreqTrade, message("invited",
		map[string]string{"name": player.GetDisplayName()}), player)
}

func (s *state) acceptInvite(player, challenger *game.Player) {
	delete(s.invites, challenger)
	delete(s.invites, player)
	screen := &duelScreen{
		players:         [2]*game.Player{challenger, player},
		build:           s.preferredBuild(challenger),
		stage:           "build",
		acceptedBuild:   map[*game.Player]bool{},
		acceptedLoadout: map[*game.Player]bool{},
	}
	for _, p := range screen.players {
		s.duelScreens[p] = screen
	}
	for _, p := range screen.players {
		s.openDuelScreen(p, screen)
	}
	s.every(func() bool { return s.watchScreen(screen) })
}

func (s *state) watchScreen(screen *duelScreen) bool {
	player := screen.players[0]
	if s.duelScreens[player] != screen {
		return false
	}
	if nearby(screen.players[0], screen.players[1]) {
		return true
	}
	s.cancelScreen(player)
	return false
}

func (s *state) screenUID(name string) int {
	return s.component(unrankedInterface + ":" + name)
}

func (s *state) openDuelScreen(player *game.Player, screen *duelScreen) {
	other := screen.other(player)
	snd := senderOf(player)
	player.SendMessage(message("unofficial", nil))
	s.varbit(player, "pvpa_transmit_build", screen.build)
	s.varbit(player, "pvpa_unrankedduel_transmit_progress", 1)
	s.varbit(player, "pvpa_transmit_caneditbuild", 1)
	s.varbit(player, "pvpa_transmit_battletype", unrankedBattle)
	s.resetAccepts(player)
	s.sendLoadouts(player)
	if snd != nil {
		snd.SendClientScript(209, game.ClientScriptString(other.GetDisplayName()))
	}
	s.openModal(player, unrankedInterface)
	if snd == nil {
		return
	}
	snd.SendInterfaceFlagsRange(s.screenUID("buildtypes"), 0, 2, eventOp1)
	snd.SendString("Unranked Duel: "+other.GetDisplayName(), s.screenUID("title"))
	s.sendColumnEvents(player, unrankedInterface)
	snd.SendInterfaceFlagsRange(s.screenUID("opponentinventory"),
		0, 27, eventOp1|eventOp10)
	for _, slot := range wornSlots {
		snd.SendInterfaceFlagsRange(
			s.screenUID(fmt.Sprintf("opponentslot%d", slot.index)),
			1, 1, eventOp10)
	}
}

func (s *state) resetAccepts(player *game.Player) {
	for _, name := range []string{
		"pvpa_unrankedduel_transmit_iacceptbuild",
		"pvpa_legacyduel_transmit_iacceptoptions",
		"pvpa_unrankedduel_transmit_iacceptloadout",
		"pvpa_legacyduel_transmit_iacceptconfirm",
	} {
		s.varbit(player, name, 0)
	}
}

func (s *state) sessionOn(player *game.Player) *duelScreen {
	screen := s.duelScreens[player]
	if screen != nil && player.GetInterfaceId() == s.interfaceID(unrankedInterface) {
		return screen
	}
	return nil
}

func (s *state) chooseBuild(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	screen := s.sessionOn(player)
	if screen == nil || screen.stage != "build" || !event.HasSlot ||
		event.Slot < 0 || event.Slot > 2 || event.Slot == screen.build {
		return true
	}
	screen.build = event.Slot
	screen.acceptedBuild = map[*game.Player]bool{}
	for _, p := range screen.players {
		s.varbit(p, "pvpa_transmit_build", event.Slot)
		s.varbit(p, "pvpa_unrankedduel_transmit_iacceptbuild", 0)
		s.varbit(p, "pvpa_legacyduel_transmit_iacceptoptions", 0)
	}
	if snd := senderOf(screen.other(player)); snd != nil {
		snd.SendClientScript(6213,
			game.ClientScriptInt(5),
			game.ClientScriptInt(s.screenUID("build_warning")),
			game.ClientScriptInt(s.screenUID("build_confirm")))
	}
	return true
}

func (s *state) acceptBuild(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	screen := s.sessionOn(player)
	if screen == nil || screen.stage != "build" {
		return true
	}
	screen.acceptedBuild[player] = true
	s.varbit(player, "pvpa_unrankedduel_transmit_iacceptbuild", 1)
	s.varbit(player, "pvpa_legacyduel_transmit_iacceptoptions", 1)
	if len(screen.acceptedBuild) < 2 {
		return true
	}
	screen.stage = "loadout"
	for _, p := range screen.players {
		s.varbit(p, "pvpa_transmit_caneditbuild", 0)
		s.varbit(p, "pvpa_unrankedduel_transmit_progress", 2)
		s.sendView(p, screen.other(p), screen.build, 6200)
	}
	return true
}

func (s *state) loadoutChanged(player *game.Player) {
	screen := s.duelScreens[player]
	if screen == nil || screen.stage != "loadout" {
		return
	}
	screen.acceptedLoadout = map[*game.Player]bool{}
	for _, p := range screen.players {
		s.varbit(p, "pvpa_unrankedduel_transmit_iacceptloadout", 0)
		s.varbit(p, "pvpa_legacyduel_transmit_iacceptconfirm", 0)
	}
	s.sendView(screen.other(player), player, screen.build, -1)
}

func (s *state) copyOpponent(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	screen := s.sessionOn(player)
	if screen == nil || screen.stage != "loadout" {
		return true
	}
	s.askCopy(player, screen.other(player), screen.build,
		unrankedInterface+":popup", func() { s.loadoutChanged(player) })
	return true
}

func (s *state) acceptLoadout(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	screen := s.sessionOn(player)
	if screen == nil || screen.stage != "loadout" {
		return true
	}
	screen.acceptedLoadout[player] = true
	s.varbit(player, "pvpa_unrankedduel_transmit_iacceptloadout", 1)
	s.varbit(player, "pvpa_legacyduel_transmit_iacceptconfirm", 1)
	if len(screen.acceptedLoadout) < 2 {
		return true
	}
	ready := nearby(screen.players[0], screen.players[1])
	for _, p := range screen.players {
		if s.fightOf[p] != nil || s.sessions[p] != nil ||
			hitpoints(p) <= 0 || p.IsDying() {
			ready = false
		}
	}
	for _, p := range screen.players {
		delete(s.duelScreens, p)
	}
	if !ready || s.startFight(screen.players, screen.build, unrankedMode) == nil {
		for _, p := range screen.players {
			if snd := senderOf(p); snd != nil {
				snd.SendInterfaceRemoval()
			}
		}
	}
	return true
}

func (s *state) duelScreenClosed(player *game.Player, interfaceID int) {
	if interfaceID != s.interfaceID(unrankedInterface) {
		return
	}
	s.cancelScreen(player)
}

func (s *state) cancelScreen(player *game.Player) {
	screen := s.duelScreens[player]
	if screen == nil {
		return
	}
	for _, p := range screen.players {
		delete(s.duelScreens, p)
	}
	other := screen.other(player)
	s.chat(player, chatTrade, message("cancelling", nil), nil)
	s.chat(other, chatTrade, message("cancelled",
		map[string]string{"name": player.GetDisplayName()}), nil)
	if snd := senderOf(other); snd != nil {
		snd.SendInterfaceRemoval()
	}
	if player.GetInterfaceId() == s.interfaceID(unrankedInterface) {
		if snd := senderOf(player); snd != nil {
			snd.SendInterfaceRemoval()
		}
	}
}

func (s *state) unrankedGone(player *game.Player) {
	delete(s.invites, player)
	for from, inv := range s.invites {
		if inv.target == player {
			delete(s.invites, from)
		}
	}
	s.cancelScreen(player)
}
