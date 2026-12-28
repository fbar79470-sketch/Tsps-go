package construction

import (
	"math/rand"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Ranging games — the games-room ranging pedestal
// (RangingGames.Construction.js, 236 lines).
//
// Each click is one shot. Hoop and stick plays
// human_throw_hoop1 then human_throw_hoop2 the next tick
// (synth 2708 on the throw, 976 when it lands); the dartboard
// plays snakeboss_blowpipe_attack and needs a thrown weapon
// wielded ("You must wield a thrown weapon."); the archery
// target plays human_bow and takes an arrow from the quiver
// ("There is no ammo left in your quiver."). The poh_ranging
// overlay lists up to four players' shots and scores and marks
// the "Winner!" once everyone has had ten shots ("You've had
// your ten shots. You should wait for the other players to
// finish."). The scoring itself (a hit chance and score per
// shot from Ranged level) is this server's
// (RangingGames.Construction.js:1-25).
//
// GAP: the throw projectile has no Go seam for content
// (sendProjectile is packet-level), so shots play the
// animation and sounds but no visible projectile flies.

// rangingShots is the shots per game
// (RangingGames.Construction.js:20, SHOTS = 10).
const rangingShots = 10

// rangingMaxPlayers is the overlay's player cap
// (RangingGames.Construction.js:21, MAX_PLAYERS = 4).
const rangingMaxPlayers = 4

// rangingShotTicks is the ticks per shot
// (RangingGames.Construction.js:22, SHOT_TICKS = 3).
const rangingShotTicks = 3

// rangingThrowSound / rangingHitSound are the hoop sounds
// (RangingGames.Construction.js:12, 2708 / 976); the dart and
// archery hit sound is 944.
const (
	rangingThrowSound = 2708
	rangingHoopHit    = 976
	rangingHitSound   = 944
)

// rangingGame is one pedestal's game kind.
type rangingGame struct {
	kind       string // "hoop", "darts", "archery"
	throwAnims []int
	projectile int
	throwSound int
	hitSound   int
	landTicks  int
	hitLoc     int
	requires   func(p *game.Player) bool
	score      func(level int, hitRoll, scoreRoll float64) int
}

// rangingKinds resolves the three games from the ids. A game
// whose ids are unresolvable is dropped (fail closed).
func rangingKinds(ids *c2IDs) map[string]*rangingGame {
	if ids == nil {
		return nil
	}
	kinds := map[string]*rangingGame{}
	if ids.hoopThrow1 >= 0 && ids.hoopThrow2 >= 0 {
		kinds["HOOP_AND_STICK"] = &rangingGame{
			kind: "hoop", throwAnims: []int{ids.hoopThrow1, ids.hoopThrow2},
			projectile: ids.hoopProj, throwSound: rangingThrowSound,
			hitSound: rangingHoopHit, landTicks: 2, hitLoc: ids.hoopHitLoc,
			score: hoopScore,
		}
	}
	if ids.dartThrow >= 0 {
		kinds["DARTBOARD"] = &rangingGame{
			kind: "darts", throwAnims: []int{ids.dartThrow},
			projectile: ids.dartProj, hitSound: rangingHitSound,
			landTicks: 2, hitLoc: ids.dartHitLoc,
			requires: thrownWeaponOK, score: ringScore,
		}
	}
	if ids.bowThrow >= 0 {
		kinds["ARCHERY_TARGET"] = &rangingGame{
			kind: "archery", throwAnims: []int{ids.bowThrow},
			projectile: ids.arrowProj, hitSound: rangingHitSound,
			landTicks: 3, hitLoc: ids.archeryHitLoc,
			requires: bowAndArrowOK, score: ringScore,
		}
	}
	return kinds
}

// hoopScore is the hoop-and-stick score
// (RangingGames.Construction.js:24: a hit chance of
// min(0.95, 0.4 + level/165), 1 point on a hit).
func hoopScore(level int, hitRoll, _ float64) int {
	if hitRoll < minFloat(0.95, 0.4+float64(level)/165) {
		return 1
	}
	return 0
}

// ringScore is the darts/archery score
// (RangingGames.Construction.js:62-66: a miss scores nothing;
// a hit lands nearer the middle with more Ranged —
// min(0.95, 0.5 + level/200) to hit, then 1 + a roll up to
// min(10, 2 + level/12)).
func ringScore(level int, hitRoll, scoreRoll float64) int {
	if hitRoll >= minFloat(0.95, 0.5+float64(level)/200) {
		return 0
	}
	reach := 2 + level/12
	if reach > 10 {
		reach = 10
	}
	return 1 + int(scoreRoll*float64(reach))
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// thrownWeaponOK is the dartboard requirement
// (RangingGames.Construction.js:42-47): a dart, knife,
// thrownaxe or javelin wielded.
func thrownWeaponOK(p *game.Player) bool {
	if thrownWeaponName(weaponName(p)) {
		return true
	}
	p.SendMessage("You must wield a thrown weapon.")
	return false
}

// thrownWeaponName reports whether a weapon display name is a
// thrown weapon (RangingGames.Construction.js:43).
func thrownWeaponName(name string) bool {
	name = strings.ToLower(name)
	for _, word := range []string{"dart", "knife", "thrownaxe", "javelin"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

// weaponName returns the wielded weapon's display name.
func weaponName(p *game.Player) string {
	if p == nil {
		return ""
	}
	return p.ItemName(p.Equipment().ItemAt(game.WeaponSlot).ID())
}

// bowAndArrowOK is the archery requirement
// (RangingGames.Construction.js:49-59): a bow (not a
// crossbow) wielded and an arrow in the quiver.
func bowAndArrowOK(p *game.Player) bool {
	bow := strings.ToLower(weaponName(p))
	if !strings.Contains(bow, "bow") || strings.Contains(bow, "crossbow") {
		p.SendMessage("You need to wield a bow to shoot at the target.")
		return false
	}
	ammo := strings.ToLower(p.ItemName(p.Equipment().ItemAt(game.AmmunitionSlot).ID()))
	if !strings.Contains(ammo, "arrow") {
		p.SendMessage("There is no ammo left in your quiver.")
		return false
	}
	return true
}

// rangingEntry is one player's shots and score.
type rangingEntry struct {
	shots, score int
}

// rangingState is one pedestal's running game.
type rangingState struct {
	players map[*game.Player]*rangingEntry
	done    bool
	winners []*game.Player
}

var (
	rangingMu       sync.Mutex
	rangingGames    = map[rangingBoard]*rangingState{}
	rangingBusyTill = map[*game.Player]int64{}
	rangingPending  = map[*game.Player]bool{}
)

// rangingBoard identifies a pedestal: its house and tile.
type rangingBoard struct {
	house *House
	x, y  int
	z     int
}

// rangingGameAt returns the running game on a board, if any.
func rangingGameAt(board rangingBoard) *rangingState {
	rangingMu.Lock()
	defer rangingMu.Unlock()
	return rangingGames[board]
}

// shootRanging is RangingGames.shoot
// (RangingGames.Construction.js:68-114): one click is one
// shot, starting the game (through the prize offer) when the
// pedestal is idle.
func shootRanging(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	kinds := rangingKinds(c2ids())
	kind, ok := kinds[key]
	if !ok {
		return false
	}
	if h.BuildingMode {
		p.SendMessage("You can't play games in building mode.")
		return true
	}
	if plugin.cycle() < rangingBusyUntil(p) {
		return true
	}
	board := rangingBoard{house: h, x: ev.Location.X, y: ev.Location.Y, z: ev.Location.Z}
	rangingMu.Lock()
	st := rangingGames[board]
	if st != nil && st.done {
		delete(rangingGames, board)
		st = nil
	}
	rangingMu.Unlock()
	start := func() { fireRanging(p, h, board, kind, ev.Location) }
	if st == nil {
		if kind.requires != nil && !kind.requires(p) {
			return true
		}
		rangingMu.Lock()
		rangingPending[p] = true
		rangingMu.Unlock()
		valid := func() bool {
			rangingMu.Lock()
			defer rangingMu.Unlock()
			return rangingPending[p] && houseFor(p) == h && !h.BuildingMode &&
				rangingGames[board] == nil && buildableKeyForObjectID(ev.ObjectID) == key &&
				(kind.requires == nil || kind.requires(p))
		}
		offerPrize(p, h, kind.kind, func() {
			rangingMu.Lock()
			delete(rangingPending, p)
			rangingGames[board] = &rangingState{players: map[*game.Player]*rangingEntry{}}
			rangingBoardKind[board] = kind
			rangingMu.Unlock()
			start()
		}, valid, board)
		return true
	}
	start()
	return true
}

// rangingBusyUntil returns the cycle a player may shoot again
// (RangingGames.Construction.js busyUntil).
func rangingBusyUntil(p *game.Player) int64 {
	rangingMu.Lock()
	defer rangingMu.Unlock()
	return rangingBusyTill[p]
}

// fireRanging is RangingGames.fire
// (RangingGames.Construction.js:116-158): one shot — the
// throw animation, then the landing score a couple of ticks
// later, on a task.
func fireRanging(p *game.Player, h *House, board rangingBoard, kind *rangingGame, target game.Location) {
	rangingMu.Lock()
	st := rangingGames[board]
	rangingMu.Unlock()
	if st == nil || st.done || houseFor(p) != h {
		return
	}
	if kind.requires != nil && !kind.requires(p) {
		return
	}
	rangingMu.Lock()
	entry, ok := st.players[p]
	if !ok {
		if len(st.players) >= rangingMaxPlayers {
			rangingMu.Unlock()
			p.SendMessage("There are already four players in this game.")
			return
		}
		entry = &rangingEntry{}
		st.players[p] = entry
	}
	if entry.shots >= rangingShots {
		rangingMu.Unlock()
		p.SendMessage("You've had your ten shots. You should wait for the other players to finish.")
		return
	}
	if kind.kind == "archery" {
		p.Equipment().Delete(p.Equipment().ItemAt(game.AmmunitionSlot).ID(), 1)
	}
	rangingMu.Unlock()
	p.PerformAnimation(kind.throwAnims[0], 0)
	if kind.throwSound != 0 {
		sendC2SoundEffect(p, kind.throwSound)
	}
	rangingMu.Lock()
	rangingBusyTill[p] = plugin.cycle() + rangingShotTicks
	entry.shots++
	rangingMu.Unlock()
	tick := 0
	repeatC2(1, "construction:ranging", func(cycle int64) bool {
		rangingMu.Lock()
		cur := rangingGames[board]
		same := cur == st && cur.players[p] == entry
		rangingMu.Unlock()
		if !same || houseFor(p) != h || h.BuildingMode {
			return true
		}
		tick++
		if tick == 1 && len(kind.throwAnims) > 1 {
			p.PerformAnimation(kind.throwAnims[1], 0)
		}
		if tick == kind.landTicks {
			score := kind.score(p.Skills().CurrentLevel(game.SkillRanged), rand.Float64(), rand.Float64())
			rangingMu.Lock()
			entry.score += score
			rangingMu.Unlock()
			if score > 0 {
				sendC2SoundEffect(p, kind.hitSound)
			}
			finishRangingIfDone(h, board, kind, st)
			sendRangingOverlay(st)
		}
		return tick >= rangingShotTicks
	})
}

// finishRangingIfDone is RangingGames.finishIfDone
// (RangingGames.Construction.js:160-171): once everyone has
// had ten shots, the best score wins (a tie wins nobody).
func finishRangingIfDone(h *House, board rangingBoard, kind *rangingGame, st *rangingState) {
	rangingMu.Lock()
	for p := range st.players {
		if houseFor(p) != h {
			delete(st.players, p)
		}
	}
	if len(st.players) == 0 {
		rangingMu.Unlock()
		return
	}
	for _, entry := range st.players {
		if entry.shots < rangingShots {
			rangingMu.Unlock()
			return
		}
	}
	st.done = true
	best := 0
	for _, entry := range st.players {
		if entry.score > best {
			best = entry.score
		}
	}
	var winners []*game.Player
	for p, entry := range st.players {
		if entry.score == best {
			winners = append(winners, p)
		}
	}
	st.winners = winners
	rangingMu.Unlock()
	var winner *game.Player
	if len(winners) == 1 {
		winner = winners[0]
	}
	awardPrize(h, kind.kind, winner, board)
	if len(winners) != 1 {
		withdrawPrize(h, kind.kind, board)
	}
}

// sendRangingOverlay is RangingGames.sendOverlay
// (RangingGames.Construction.js:173-189): the poh_ranging
// overlay lists up to four players' shots and scores and
// marks the winner.
func sendRangingOverlay(st *rangingState) {
	ids := c2ids()
	if ids == nil || ids.rangingIface < 0 || ids.rangingHUDUID < 0 {
		return
	}
	rangingMu.Lock()
	rows := make([]*game.Player, 0, len(st.players))
	for p := range st.players {
		rows = append(rows, p)
	}
	winners := map[*game.Player]bool{}
	for _, w := range st.winners {
		winners[w] = true
	}
	rangingMu.Unlock()
	playerText := []int{9, 10, 11, 12}
	shotsText := []int{13, 14, 15, 16}
	scoreText := []int{17, 18, 19, 20}
	winnerText := []int{21, 22, 23, 24}
	for _, viewer := range rows {
		for row := 0; row < rangingMaxPlayers; row++ {
			var name, shots, score, winner string
			if row < len(rows) {
				rangingMu.Lock()
				entry := st.players[rows[row]]
				rangingMu.Unlock()
				name = rows[row].GetDisplayName()
				if entry != nil {
					shots = itoa(entry.shots)
					score = itoa(entry.score)
				}
				if winners[rows[row]] {
					winner = "Winner!"
				}
			}
			uid := (ids.rangingIface << 16)
			sendC2String(viewer, name, uid|playerText[row])
			sendC2String(viewer, shots, uid|shotsText[row])
			sendC2String(viewer, score, uid|scoreText[row])
			sendC2String(viewer, winner, uid|winnerText[row])
		}
		if s, ok := c2Session(viewer); ok {
			s.SendSubInterface(ids.rangingHUDUID, ids.rangingIface, 1)
		}
	}
}

// leftRangingGames is RangingGames.leftGames
// (RangingGames.Construction.js:192-210): the overlay goes,
// and the game carries on without the leaver.
func leftRangingGames(p *game.Player, h *House) {
	rangingMu.Lock()
	delete(rangingPending, p)
	delete(rangingBusyTill, p)
	for board, st := range rangingGames {
		if board.house != h {
			continue
		}
		if _, ok := st.players[p]; !ok {
			continue
		}
		delete(st.players, p)
		kind := rangingGameForBoard(board)
		if s, ok := c2Session(p); ok {
			if ids := c2ids(); ids != nil {
				s.CloseSubInterface(ids.rangingHUDUID)
			}
		}
		if !st.done {
			rangingMu.Unlock()
			finishRangingIfDone(h, board, kind, st)
			rangingMu.Lock()
		}
		if len(st.players) > 0 {
			rangingMu.Unlock()
			sendRangingOverlay(st)
			rangingMu.Lock()
		} else {
			delete(rangingGames, board)
			delete(rangingBoardKind, board)
			if !st.done {
				rangingMu.Unlock()
				withdrawPrize(h, kind.kind, board)
				rangingMu.Lock()
			}
		}
	}
	rangingMu.Unlock()
}

// rangingGameForBoard returns a board's game kind, recorded
// when the game started (the save grid has no tile index, so
// the kind cannot be recovered from the board alone).
func rangingGameForBoard(board rangingBoard) *rangingGame {
	if k, ok := rangingBoardKind[board]; ok {
		return k
	}
	return &rangingGame{kind: "hoop"}
}

var rangingBoardKind = map[rangingBoard]*rangingGame{}

// resetRangingGames packs active games away in building mode
// (RangingGames.Construction.js resetGames:213-226).
func resetRangingGames(h *House) {
	rangingMu.Lock()
	for board, st := range rangingGames {
		if board.house != h {
			continue
		}
		for p := range st.players {
			delete(rangingBusyTill, p)
			if s, ok := c2Session(p); ok {
				if ids := c2ids(); ids != nil {
					s.CloseSubInterface(ids.rangingHUDUID)
				}
			}
		}
		withdrawPrize(h, rangingGameForBoard(board).kind, board)
		delete(rangingGames, board)
		delete(rangingBoardKind, board)
	}
	rangingMu.Unlock()
}

// registerRangingGames wires the ranging pedestals
// (RangingGames.Construction.js attachRangingGames:228-233).
func (s *shared) registerRangingGames(api *plugins.Api) {
	api.OnObjectInteractionNamed("Stick", map[string]plugins.ObjectInteractionHandler{"Hoop": shootRanging})
	api.OnObjectInteractionNamed("Stick and hoop", map[string]plugins.ObjectInteractionHandler{"Hoop": shootRanging})
	api.OnObjectInteractionNamed("Dartboard", map[string]plugins.ObjectInteractionHandler{"Throw-at": shootRanging})
	api.OnObjectInteractionNamed("Archery target", map[string]plugins.ObjectInteractionHandler{"Shoot-at": shootRanging})
}
