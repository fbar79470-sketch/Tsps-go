package duelarena

import (
	"strings"

	"osrs-go-server/internal/content/prayerunlocks"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The battle arena fight (Battle.DuelArena.js): an
// unranked or ranked duel in a templated copy of the
// battle arena.

type fightMode struct {
	label         string
	participation string
	wins          string
	won           func(f *fight, winner, loser *game.Player)
	drawn         func(f *fight)
	left          func(f *fight, player *game.Player, logout bool)
}

var unrankedMode = fightMode{
	label: "Unranked", participation: participationAttr, wins: winsAttr,
}

type fight struct {
	state        *state
	players      [2]*game.Player
	build        int
	mode         fightMode
	area         *game.TemplatedInstanceArea
	origin       [2]int
	sides        map[*game.Player]int
	exits        map[*game.Player]game.Location
	elapsed      int
	begun        bool
	over         bool
	winner       *game.Player
	timeLeft     int
	toldNotBegun map[*game.Player]int
}

func (s *state) newFight(players [2]*game.Player, build int, mode fightMode) *fight {
	f := &fight{
		state: s, players: players, build: build, mode: mode,
		sides:        map[*game.Player]int{},
		exits:        map[*game.Player]game.Location{},
		timeLeft:     fightTimeLimit,
		toldNotBegun: map[*game.Player]int{},
		origin:       [2]int{arenaChunk[0] * 8, arenaChunk[1] * 8},
	}
	for i, player := range players {
		f.sides[player] = i
		exits := arenaSides[i].exits
		pick := exits[s.randInt(len(exits))]
		f.exits[player] = game.Location{X: pick[0], Y: pick[1], Z: 0}
	}
	f.area = game.NewTemplatedInstanceArea(arenaSize[0], arenaSize[1])
	for z := 0; z < arenaPlanes; z++ {
		for x := 0; x < arenaSize[0]; x++ {
			for y := 0; y < arenaSize[1]; y++ {
				f.area.SetChunk(z, x, y, &game.TemplateChunk{
					SourceChunkX: arenaChunk[0] + x,
					SourceChunkY: arenaChunk[1] + y,
					SourcePlane:  z,
				})
			}
		}
	}
	area := f.area.Area
	area.IsMultiHook = func() bool { return false }
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return f.canAttack(attacker.AsPlayer(), target.AsPlayer())
	}
	area.CanTeleportHook = func(*game.Player, int, any) *bool {
		return plugins.BoolPtr(false)
	}
	area.CanTradeHook = func(*game.Player, *game.Player) *bool {
		return plugins.BoolPtr(false)
	}
	superPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if player := actor.AsPlayer(); player != nil {
			f.left(player, logout)
		}
		if superPostLeave != nil {
			superPostLeave(actor, logout)
		}
	}
	return f
}

func (f *fight) opponentOf(player *game.Player) *game.Player {
	if f.players[0] == player {
		return f.players[1]
	}
	return f.players[0]
}

func (f *fight) side(player *game.Player) arenaSide {
	return arenaSides[f.sides[player]]
}

func (f *fight) at(tile [2]int) game.Location {
	return f.area.Tile(tile[0]-f.origin[0], tile[1]-f.origin[1], 0)
}

func (f *fight) begin() {
	s := f.state
	s.fights[f] = true
	for _, player := range f.players {
		f.arrive(player)
	}
	s.every(f.tick)
}

func clearFightCombat(player *game.Player) {
	combat := player.GetCombat()
	combat.Reset()
	combat.HitQueue().Clear()
	player.SetPoisonDamage(0)
	player.SetVenomed(false)
	if timers := player.GetTimers(); timers != nil {
		timers.Cancel(game.TimerKeyFreeze)
		timers.Cancel(game.TimerKeyFreezeImmunity)
	}
}

func (f *fight) arrive(player *game.Player) {
	s := f.state
	s.fightOf[player] = f
	aff := afflictionOf(player)
	clearFightCombat(player)
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	game.DeactivatePrayers(&player.Mobile)
	s.stashSave(player, f.exits[player], aff)
	count := attrAdd(player, f.mode.participation, 1)
	player.SendMessage(message("participation", map[string]string{
		"label": f.mode.label, "count": itoa(count),
	}))
	s.equip(player, f.build)
	s.varbit(player, "pvp_area_client", 1)
	s.varbit(player, "pvpa_battlearea_longbattle", 1)
	s.varbit(player, "pvpa_battlearea_status", 1)
	s.emitEvent("prayer:sync-unlocks", &prayerunlocks.SyncUnlocksEvent{Player: player})
	snd := senderOf(player)
	if snd != nil {
		snd.SendInterfaceRemoval()
	}
	f.area.Enter(player)
	game.MovePlayerTo(player, f.at(f.side(player).spawn))
	if snd != nil {
		snd.SendSubInterface(
			s.component("toplevel_osrs_stretch:overlay_atmosphere"),
			s.interfaceID("pvp_arena_hud"), 1)
		snd.SendPlayerOption(duelOption, "Fight", true)
		snd.SendPlayerOption(loadoutsOption, "", false)
	}
}

func (f *fight) inArena() []*game.Player {
	players := []*game.Player{}
	for _, player := range f.players {
		if f.state.fightOf[player] == f {
			players = append(players, player)
		}
	}
	return players
}

func (f *fight) tick() bool {
	s := f.state
	if !s.fights[f] {
		return false
	}
	f.elapsed++
	if !f.begun {
		step := f.elapsed - 1
		if step%fightCountEvery != 0 {
			return true
		}
		count := fightCountFrom - step/fightCountEvery
		for _, player := range f.inArena() {
			if count > 0 {
				player.ForceChat(itoa(count))
			} else {
				player.ForceChat("FIGHT!")
			}
		}
		if count <= 0 {
			f.begun = true
			for _, player := range f.inArena() {
				player.SendMessage(message("begun", nil))
				f.sendTime(player)
			}
		}
		return true
	}
	if f.over {
		return true
	}
	f.timeLeft--
	if f.timeLeft < 0 {
		f.timeLeft = 0
	}
	if f.timeLeft%fightTimerEvery == 0 {
		for _, player := range f.inArena() {
			f.sendTime(player)
		}
	}
	if f.timeLeft == 0 {
		f.timeUp()
	}
	return true
}

func (f *fight) sendTime(player *game.Player) {
	f.state.varbit(player, "pvpa_stagingarea_timeremaining", f.timeLeft)
	f.state.varbit(player, "pvpa_battlearea_timeremaining", f.timeLeft)
}

func (f *fight) canAttack(attacker, target *game.Player) *bool {
	if attacker == nil || target == nil {
		return nil
	}
	s := f.state
	if s.fightOf[attacker] != f || s.fightOf[target] != f ||
		f.opponentOf(attacker) != target || f.over {
		return plugins.BoolPtr(false)
	}
	if !f.begun {
		if f.toldNotBegun[attacker] != f.elapsed {
			f.toldNotBegun[attacker] = f.elapsed
			attacker.SendMessage(message("notBegun", nil))
		}
		return plugins.BoolPtr(false)
	}
	return plugins.BoolPtr(true)
}

func (f *fight) decide(winner *game.Player, byDeath bool) {
	if f.over {
		return
	}
	f.over = true
	f.winner = winner
	for _, player := range f.inArena() {
		player.SendMessage(message("won",
			map[string]string{"name": winner.GetDisplayName()}))
	}
	loser := f.opponentOf(winner)
	if f.mode.won != nil {
		f.mode.won(f, winner, loser)
	}
	wins := attrAdd(winner, f.mode.wins, 1)
	count := attrNumber(winner, f.mode.participation)
	winner.SendMessage(message("wins", map[string]string{
		"label": f.mode.label, "wins": itoa(wins), "count": itoa(count),
	}))
	if byDeath {
		winner.SendMessage(message("over", nil))
	}
	if snd := senderOf(winner); snd != nil {
		snd.SendPacket(protocol.EncodePlaySong(silenceSong, protocol.SongFadeDefaults))
		snd.SendJingle(winJingle, 0)
	}
	clearFightCombat(winner)
	if loser != nil {
		clearFightCombat(loser)
	}
}

func (f *fight) draw() {
	if f.over {
		return
	}
	f.over = true
	if f.mode.drawn != nil {
		f.mode.drawn(f)
	}
}

func (f *fight) timeUp() {
	if f.over {
		return
	}
	f.draw()
	for _, player := range f.inArena() {
		player.SendMessage(message("over", nil))
		f.exit(player)
	}
}

func (f *fight) dyingStarts(player *game.Player) {
	f.state.dying[player] = f
	winner := f.opponentOf(player)
	if winner != nil && f.state.fightOf[winner] == f {
		f.decide(winner, true)
	}
}

func (f *fight) died(player *game.Player) {
	if f.state.fightOf[player] != f {
		return
	}
	clearContainers(player)
	f.state.varbit(player, "pvpa_battlearea_status", 2)
	if snd := senderOf(player); snd != nil {
		snd.SendPlayerOption(duelOption, "", false)
	}
	game.MovePlayerTo(player, f.at(f.side(player).dead))
}

func (f *fight) trapdoor(player *game.Player) {
	s := f.state
	if f.over {
		if f.winner == player {
			f.exit(player)
		} else {
			player.SendMessage(message("cantReach", nil))
		}
		return
	}
	s.multiPrompt(player, "Select an option",
		"Stay for the fight", func() {},
		"Exit the Duel", func() {
			s.multiPrompt(player, message("quitTitle", nil),
				"Yes", func() { f.forfeit(player) },
				"No", func() {})
		})
}

func (f *fight) portal(player *game.Player) {
	if !f.over {
		f.trapdoor(player)
		return
	}
	f.exit(player)
}

func (f *fight) forfeit(player *game.Player) {
	if f.state.fightOf[player] != f {
		return
	}
	winner := f.opponentOf(player)
	if !f.over && winner != nil && f.state.fightOf[winner] == f {
		f.decide(winner, false)
	}
	f.exit(player)
}

func (f *fight) exit(player *game.Player) {
	if f.state.fightOf[player] != f {
		return
	}
	game.MovePlayerTo(player, f.exits[player])
	if player.Area() == f.area.Area {
		f.area.Leave(player, false)
	}
}

func (f *fight) left(player *game.Player, logout bool) {
	s := f.state
	if s.fightOf[player] != f {
		return
	}
	if !f.over {
		winner := f.opponentOf(player)
		if winner != nil && s.fightOf[winner] == f {
			f.decide(winner, false)
		}
	}
	delete(s.fightOf, player)
	if !player.IsDying() && hitpoints(player) > 0 {
		delete(s.dying, player)
	}
	delete(f.toldNotBegun, player)
	clearFightCombat(player)
	for _, name := range []string{
		"pvp_area_client", "pvpa_battlearea_status",
		"pvpa_battlearea_longbattle",
	} {
		s.varbit(player, name, 0)
	}
	if snd := senderOf(player); snd != nil {
		snd.SendPlayerOption(duelOption, "", false)
		snd.CloseSubInterface(
			s.component("toplevel_osrs_stretch:overlay_atmosphere"))
	}
	game.DeactivatePrayers(&player.Mobile)
	s.stashRestore(player)
	if logout {
		player.SetLocation(f.exits[player])
	} else {
		s.emitEvent("prayer:sync-unlocks",
			&prayerunlocks.SyncUnlocksEvent{Player: player})
	}
	if f.mode.left != nil {
		f.mode.left(f, player, logout)
	}
	if len(f.inArena()) == 0 {
		delete(s.fights, f)
		area := f.area
		s.later(2, func() {
			if !area.Destroyed() {
				area.Destroy()
			}
		})
	}
	s.refreshMenu(player)
}

// startFight is Battle.start: nil when either player is
// stashed or already fighting.
func (s *state) startFight(players [2]*game.Player, build int,
	mode fightMode) *fight {
	for _, player := range players {
		if s.stashes[player] != nil || s.fightOf[player] != nil {
			return nil
		}
	}
	f := s.newFight(players, build, mode)
	f.begin()
	return f
}

// rune pouch spell source.
type runePouch struct{ s *state }

func (r runePouch) Check(player *game.Player, missing []game.Item) bool {
	s := r.s
	if s.fightOf[player] == nil {
		return false
	}
	pouchID := s.tables.objID("pvpa_rune_replacement")
	if pouchID < 0 || !player.Inventory().ContainsNumber(pouchID) {
		return false
	}
	for _, item := range missing {
		if !strings.HasSuffix(s.tables.itemName(item.ID()), " rune") {
			return false
		}
	}
	return true
}

func (r runePouch) Consume(*game.Player, []game.Item) {}

func (s *state) battleShutdown() {
	fights := []*fight{}
	for f := range s.fights {
		fights = append(fights, f)
	}
	for _, f := range fights {
		f.draw()
		for _, player := range f.inArena() {
			f.exit(player)
		}
	}
}
