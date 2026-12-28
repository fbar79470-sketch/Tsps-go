package castlewars

// Slice 3 worker A: Castle Wars bots core (Bots.CastleWars.js
// controller/loadout/waiting prep + Lobby.CastleWars.js
// seeding/populate + Game.CastleWars.js bot countdown and
// no-humans release). Routes are worker B (bots_routes.go),
// role behaviour worker C (bots_roles.go: processBotRole);
// this file owns the contract types, spawn/despawn seams,
// seeding/populate, loadouts, the per-tick driver, waiting
// preparation and cleanup.
//
// Loadout parity gap (named in PHASE151_PLAN.md): upstream
// generates a PvP preset per bot (applyGeneratedPvpLoadout,
// tier-pinned archetypes); Go's playerbots gear generator is
// not exported for reuse, so roles wear transcribed fixed
// gear sets and tier/maxed is honoured as a combat-stat
// band. The practice scorer/defender sets are exact
// (preparePracticeLoadout).

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// botRole is a bot's job (Bots ROLES).
type botRole string

const (
	roleAttacker    botRole = "attacker"
	roleFlag        botRole = "flag"
	roleGuard       botRole = "guard"
	roleDoorman     botRole = "doorman"
	roleSideDoorman botRole = "side-doorman"
	roleArcher      botRole = "archer"
	roleMage        botRole = "mage"
	roleCatapult    botRole = "catapult"
	roleScorer      botRole = "scorer"
	roleDefender    botRole = "defender"
)

// botState is one bot's behaviour state (Bots controllerFor
// state, cycles instead of milliseconds). Workers B/C read
// and write the route/practice fields; A owns the rest.
type botState struct {
	role                 botRole
	team                 team
	equipped             bool
	colours              bool
	nextLoadoutCycle     int64
	route                []routeStep
	cursor               int
	routeActive          bool
	flagMode             string // "out" / "home" / "back" (FLAG_MODE)
	nextWalkCycle        int64
	nextClickCycle       int64
	lastTile             game.Location
	lastMovedCycle       int64
	practice             *practiceState
	defenderPost         *game.Location
	defenderPostIndex    int
	practiceCombatUntil  int64
	nextPracticeCombatAt int64
	nextWanderCycle      int64
	inSpawn              bool
	outDone              bool
	raidDone             bool
	variant              int
}

// routeStep is one leg of a bot route (Bots walk/climb/
// barrier/stones/door steps). kind names the step type
// ("walk", "climb", "barrier", "stones", "door"); to is the
// destination, stand the tile to click from, objectID the
// clicked object, stones the stepping-stone chain.
type routeStep struct {
	kind     string
	to       game.Location
	stand    game.Location
	objectID int
	stones   []game.Location
}

// Bot player attributes (Lobby BOT_ROLE_ATTRIBUTE /
// BOT_TIER_ATTRIBUTE / PRACTICE_MAXED_ATTRIBUTE, the
// skip-persistence attribute and the BOT_KEY marker).
const (
	botMarkerAttr       = "castlewars:bot"
	botRoleAttr         = "castlewars:bot-role"
	botTierAttr         = "castlewars:bot-tier"
	practiceMaxedAttr   = "castlewars:practice-maxed"
	skipPersistenceAttr = "bot-skip-persistence"
)

// botRoleMix is one entry per bot slot (Lobby BOT_ROLE_MIX):
// 12 attackers, 6 flag runners, 5 guards, both doormen, 2
// archers, 2 mages, 1 catapult crew, per team.
var botRoleMix = func() []botRole {
	mix := make([]botRole, 0, 30)
	add := func(role botRole, n int) {
		for i := 0; i < n; i++ {
			mix = append(mix, role)
		}
	}
	add(roleAttacker, 12)
	add(roleFlag, 6)
	add(roleGuard, 5)
	add(roleDoorman, 1)
	add(roleSideDoorman, 1)
	add(roleArcher, 2)
	add(roleMage, 2)
	add(roleCatapult, 1)
	return mix
}()

const (
	botLoadoutRetryTicks = 8 // LOADOUT_RETRY_MS 5000
	scorerAmmo           = 10000
)

func init() { shared.registerBots = shared.cwRegisterBots }

// cwRegisterBots wires the bot hooks: state reset, logout
// forget and the owner endcw command (Bots attach).
func (s *state) cwRegisterBots(api *plugins.Api) {
	api.OnCustomEvent("castlewars:reset", func(any) { s.clearBotStates() })
	forget := func(p *game.Player) { s.forgetBot(p) }
	api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) { forget(e.Player) })
	api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) { forget(e.Player) })
	api.RegisterCommand("endcw", func(e *game.CommandEvent) bool {
		s.endMatch()
		return true
	}, game.RightsOwner, "End the current Castle Wars game.")
}

// botNumber is the username's numeric suffix (CWBotZ42 ->
// 42), a stable per-slot seed (Bots botNumber).
func botNumber(p *game.Player) int {
	if p == nil {
		return 0
	}
	var digits strings.Builder
	for _, r := range p.Username {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	n, _ := strconv.Atoi(digits.String())
	return n
}

// variantIndex is this bot's slot across length options
// (routes, posts); the pool spreads by username.
func variantIndex(p *game.Player, length int) int {
	if length < 1 {
		length = 1
	}
	return botNumber(p) % length
}

// isCastleWarsBot reports whether p is one of this plugin's
// bots (the BOT_KEY marker; other player bots do not count).
func (s *state) isCastleWarsBot(p *game.Player) bool {
	if p == nil {
		return false
	}
	if p.GetAttribute(botMarkerAttr) == true {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.bots[p]
	return ok
}

// botUsername is the stable per-team-slot name, so a
// repeated populate skips bots already in (Lobby
// castleWarsBotUsername).
func botUsername(t team, index int) string {
	letter := "Z"
	if t == teamSaradomin {
		letter = "S"
	}
	return "CWBot" + letter + strconv.Itoa(index)
}

// usernameTaken reports whether a live player already uses
// username (populate dedupe; the players seam is the world
// list, the bots/queue maps cover seam-less tests).
func (s *state) usernameTaken(username string) bool {
	if s.botPlayers != nil {
		for _, p := range s.botPlayers() {
			if p != nil && p.Username == username {
				return true
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.bots {
		if p.Username == username {
			return true
		}
	}
	for p := range s.waiting {
		if p.Username == username {
			return true
		}
	}
	for p := range s.inGame {
		if p.Username == username {
			return true
		}
	}
	return false
}

// spawnBot creates one bot and moves it straight into the
// team's waiting room (Lobby createCastleWarsBot +
// spawnCastleWarsBot; straight in, or a bot still walking
// when the countdown ends misses the start). Nil spawn seam
// is fail-closed: no bots. A taken username is skipped.
func (s *state) spawnBot(t team, role botRole, username, tier string, maxed bool) *game.Player {
	if s.botSpawn == nil || t == teamNone || username == "" {
		return nil
	}
	if s.usernameTaken(username) {
		return nil
	}
	bot := s.botSpawn(username, lobbyTeleport)
	if bot == nil {
		return nil
	}
	bot.IsBot = true
	bot.SetAttribute(skipPersistenceAttr, true)
	bot.SetAttribute(botMarkerAttr, true)
	bot.SetAttribute(botRoleAttr, string(role))
	if tier != "" {
		bot.SetAttribute(botTierAttr, tier)
	}
	if maxed {
		bot.SetAttribute(practiceMaxedAttr, true)
	}
	st := &botState{
		role: role, team: t,
		// Spread first loadout generation over a couple of
		// ticks so a full populate does not gear on one tick.
		nextLoadoutCycle: s.cycle() + int64(botNumber(bot)%3),
		variant:          variantIndex(bot, 4),
		lastTile:         teams[t].waitingRoom,
	}
	if role == roleScorer || role == roleDefender {
		st.practice = &practiceState{role: string(role)}
	}
	s.mu.Lock()
	if s.bots == nil {
		s.bots = map[*game.Player]*botState{}
	}
	s.bots[bot] = st
	s.waiting[bot] = t
	s.mu.Unlock()
	bot.SendMessage("You have been added to the " + teams[t].name + " team.")
	game.MovePlayerTo(bot, teams[t].waitingRoom)
	s.enterArea(bot, s.waitingAreas[t])
	return bot
}

// seedsBotsEnabled is the dev-only seedBots config (Lobby
// seedsBots; off unless world.json turns it on).
func (s *state) seedsBotsEnabled() bool {
	return s.api != nil && s.api.GetPluginConfig(seedBotsConfigKey, false) == true
}

// seedBots fills around a human joiner (Lobby
// seedCastleWarsBots): one own attacker, an enemy guard and
// an enemy flag runner.
func (s *state) seedBots(t team) int {
	spawned := 0
	for _, spec := range []struct {
		team team
		role botRole
	}{{t, roleAttacker}, {t.opposing(), roleGuard}, {t.opposing(), roleFlag}} {
		s.mu.Lock()
		s.botSerial++
		serial := s.botSerial
		s.mu.Unlock()
		if s.spawnBot(spec.team, spec.role, "CWBot"+strconv.Itoa(serial), "", false) != nil {
			spawned++
		}
	}
	return spawned
}

// maybeSeedBots seeds around a human portal join when the
// dev config is on.
func (s *state) maybeSeedBots(p *game.Player, t team) {
	if p == nil || p.IsBot || s.isCastleWarsBot(p) || !s.seedsBotsEnabled() {
		return
	}
	s.seedBots(t)
}

// populateBots fills both teams for a practice join (Lobby
// populateCastleWarsBots): teamSize slots per side from the
// role mix, the human occupying own slot 0; scorer/defender
// opponent modes mirror (own defenders vs enemy scorers and
// vice versa), "none" spawns nobody. Tier/maxed come from
// the practice bot-combat setting (Settings join: maxed is
// the veteran band plus 99s).
func (s *state) populateBots(t team, settings cwSettings) int {
	if t == teamNone || settings.opponent == "none" {
		return 0
	}
	teamSize := settings.teamSize
	if teamSize <= 0 {
		teamSize = 30
	}
	tier, maxed := settings.botTier, false
	if tier == "maxed" {
		tier, maxed = "veteran", true
	}
	var ownRole botRole
	switch settings.opponent {
	case "scorer":
		ownRole = roleDefender
	case "defender":
		ownRole = roleScorer
	}
	spawned := 0
	for index := 0; index < teamSize; index++ {
		role := botRoleMix[index%len(botRoleMix)]
		if index > 0 {
			own := role
			if ownRole != "" {
				own = ownRole
			}
			if s.spawnBot(t, own, botUsername(t, index), tier, maxed) != nil {
				spawned++
			}
		}
		enemy := role
		if settings.opponent == "scorer" {
			enemy = roleScorer
		} else if settings.opponent == "defender" {
			enemy = roleDefender
		}
		if s.spawnBot(t.opposing(), enemy, botUsername(t.opposing(), index), tier, maxed) != nil {
			spawned++
		}
	}
	return spawned
}

// botStateFor returns p's bot state, rebuilding it from the
// role attribute after a reset cleared the map (Bots
// controllerFor). Nil for non-bots or teamless bots.
func (s *state) botStateFor(p *game.Player) *botState {
	if p == nil || !s.isCastleWarsBot(p) {
		return nil
	}
	s.mu.Lock()
	st := s.bots[p]
	s.mu.Unlock()
	if st != nil {
		return st
	}
	t := s.teamOf(p)
	if t == teamNone {
		return nil
	}
	role := roleAttacker
	if raw, ok := p.GetAttribute(botRoleAttr).(string); ok && raw != "" {
		role = botRole(raw)
	}
	st = &botState{
		role: role, team: t,
		nextLoadoutCycle: s.cycle() + int64(botNumber(p)%3),
		variant:          variantIndex(p, 4),
		lastTile:         p.Location(),
	}
	if role == roleScorer || role == roleDefender {
		st.practice = &practiceState{role: string(role)}
	}
	s.mu.Lock()
	if s.bots == nil {
		s.bots = map[*game.Player]*botState{}
	}
	if existing := s.bots[p]; existing != nil {
		st = existing
	} else {
		s.bots[p] = st
	}
	s.mu.Unlock()
	return st
}

// clearBotStates forgets every bot state (castlewars:reset);
// states rebuild lazily from role attributes, bots stay.
func (s *state) clearBotStates() {
	s.mu.Lock()
	s.bots = map[*game.Player]*botState{}
	s.mu.Unlock()
}

// forgetBot drops one bot's state on logout/disconnect.
func (s *state) forgetBot(p *game.Player) {
	if p == nil {
		return
	}
	s.mu.Lock()
	delete(s.bots, p)
	s.mu.Unlock()
}

// removeBot takes a bot out of the match/queue and despawns
// it (Game returnToLobby for bots: logout, not the lobby).
func (s *state) removeBot(p *game.Player) {
	if p == nil {
		return
	}
	s.mu.Lock()
	_, wasInGame := s.inGame[p]
	delete(s.bots, p)
	s.mu.Unlock()
	if wasInGame && s.onDropCarriedFlag != nil {
		s.onDropCarriedFlag(p)
	}
	cwClearOptions(p)
	cwClearHint(p)
	s.cleanupPlayer(p, false)
	if s.botDespawn != nil {
		s.botDespawn(p)
	}
}

// removeAllBots despawns every Castle Wars bot (match end,
// no humans left). Bots known only by attribute (state
// cleared by a reset) are swept through the queue/game maps
// and the players seam too.
func (s *state) removeAllBots() int {
	seen := map[*game.Player]bool{}
	var bots []*game.Player
	add := func(p *game.Player) { // caller holds s.mu
		if p != nil && !seen[p] && s.isCastleWarsBotLocked(p) {
			seen[p] = true
			bots = append(bots, p)
		}
	}
	s.mu.Lock()
	for p := range s.bots {
		add(p)
	}
	for p := range s.waiting {
		add(p)
	}
	for p := range s.inGame {
		add(p)
	}
	s.mu.Unlock()
	if s.botPlayers != nil {
		for _, p := range s.botPlayers() {
			if p != nil && !seen[p] && s.isCastleWarsBot(p) &&
				(inLobbyBounds(p.Location()) ||
					waitingTeamAt(p.Location()) != teamNone || inGameBounds(p.Location())) {
				seen[p] = true
				bots = append(bots, p)
			}
		}
	}
	for _, p := range bots {
		s.removeBot(p)
	}
	return len(bots)
}

// hasHumans reports whether any non-bot player is in the
// lobby, a waiting room or the game (Game releaseSeededBots
// area scan; the players seam is the world list, without it
// only queued/in-game humans count).
func (s *state) hasHumans() bool {
	if s.botPlayers != nil {
		for _, p := range s.botPlayers() {
			if p == nil || s.isCastleWarsBot(p) {
				continue
			}
			loc := p.Location()
			if inLobbyBounds(loc) || waitingTeamAt(loc) != teamNone || inGameBounds(loc) {
				return true
			}
		}
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.waiting {
		if !s.isCastleWarsBotLocked(p) {
			return true
		}
	}
	for p := range s.inGame {
		if !s.isCastleWarsBotLocked(p) {
			return true
		}
	}
	return false
}

// isCastleWarsBotLocked is isCastleWarsBot for callers
// already holding s.mu (attribute check only, no map read
// beyond the held lock).
func (s *state) isCastleWarsBotLocked(p *game.Player) bool {
	if p.GetAttribute(botMarkerAttr) == true {
		return true
	}
	_, ok := s.bots[p]
	return ok
}

// hasBots reports whether any Castle Wars bot is queued or
// in game.
func (s *state) hasBots() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.bots) > 0 {
		return true
	}
	for p := range s.waiting {
		if s.isCastleWarsBotLocked(p) {
			return true
		}
	}
	for p := range s.inGame {
		if s.isCastleWarsBotLocked(p) {
			return true
		}
	}
	return false
}

// queuedBots reports whether any queued player is a bot
// (the 15s bot countdown check).
func (s *state) queuedBots() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.waiting {
		if s.isCastleWarsBotLocked(p) {
			return true
		}
	}
	return false
}

// releaseBotsIfNoHumans removes the bots once no human is
// left; an active bot-only match ends instead of running
// out the clock (Game releaseSeededBots). Reports whether
// it acted.
func (s *state) releaseBotsIfNoHumans() bool {
	if !s.hasBots() || s.hasHumans() {
		return false
	}
	s.mu.Lock()
	playing := s.phase == phasePlaying
	s.mu.Unlock()
	if playing {
		s.endMatch() // removes the bots itself
		return true
	}
	s.removeAllBots()
	s.countdownCheck()
	return true
}

// resetBotRoute forgets any in-flight route, keeping the
// applied loadout (Bots resetRouteState).
func resetBotRoute(st *botState) {
	st.route = nil
	st.cursor = 0
	st.routeActive = false
	st.flagMode = ""
	st.nextWalkCycle = 0
	st.nextClickCycle = 0
	st.defenderPost = nil
	st.outDone = false
	st.raidDone = false
	st.practiceCombatUntil = 0
	st.nextPracticeCombatAt = 0
	if st.practice != nil {
		role := st.practice.role
		st.practice = &practiceState{role: role}
	}
}

// tickBots is the per-tick bot driver (Bots task): waiting
// bots gear up and wander, in-game bots run their role;
// bots with no human left are released first.
func (s *state) tickBots() {
	if !s.hasBots() {
		return
	}
	if s.releaseBotsIfNoHumans() {
		return
	}
	s.mu.Lock()
	phase := s.phase
	var waiting, inGame []*game.Player
	for p := range s.waiting {
		if s.isCastleWarsBotLocked(p) {
			waiting = append(waiting, p)
		}
	}
	for p := range s.inGame {
		if s.isCastleWarsBotLocked(p) {
			inGame = append(inGame, p)
		}
	}
	s.mu.Unlock()
	if phase != phasePlaying {
		for _, p := range waiting {
			s.prepareWaitingBot(p)
		}
		return
	}
	for _, p := range inGame {
		s.processBot(p)
	}
}

// prepareWaitingBot gears a waiting bot and lets it drift
// around the room now and then (Bots prepareWaitingRoomBots).
func (s *state) prepareWaitingBot(p *game.Player) {
	st := s.botStateFor(p)
	if st == nil {
		return
	}
	s.ensureBotLoadout(p, st)
	cycle := s.cycle()
	if cycle < st.nextWanderCycle || p.MovementQueue().Size() != 0 {
		return
	}
	// 8-20s between drifts, spread by slot number.
	st.nextWanderCycle = cycle + 13 + int64((botNumber(p)+int(cycle))%20)
	bounds := teams[st.team].waitingBounds[0]
	w := bounds.X2() - bounds.X() + 1
	h := bounds.Y2() - bounds.Y() + 1
	if w <= 0 || h <= 0 {
		return
	}
	seed := botNumber(p)*31 + int(cycle)
	x := bounds.X() + ((seed%w)+w)%w
	y := bounds.Y() + (((seed/7)%h)+h)%h
	p.MovementQueue().RequestWalk(game.Location{X: x, Y: y, Z: bounds.Height()}, nil)
}

// processBot runs one in-game bot for a tick (Bots
// processBot): death/spawn route reset, loadout, then the
// role behaviour (worker C).
func (s *state) processBot(p *game.Player) {
	st := s.botStateFor(p)
	if st == nil || !s.isPlaying(p) {
		return
	}
	if p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		resetBotRoute(st)
		// Death strips the gear; refill on respawn or the
		// bot walks out of spawn naked and hoodless.
		st.equipped = false
		st.colours = false
		return
	}
	inSpawn := teams[st.team].respawnBounds.Inside(p.Location())
	if inSpawn && !st.inSpawn {
		resetBotRoute(st)
	}
	st.inSpawn = inSpawn
	s.ensureBotLoadout(p, st)
	processBotRole(s, p, st)
}

// --- Loadout -------------------------------------------------

// botStatBand is the combat-stat level a tier pins bots to
// (PvpTierLoadouts TIER_BANDS combat levels: novice 3-80,
// intermediate 81-100, veteran 101-126; maxed is 99s, an
// untiered seed bot draws a mid preset).
func botStatBand(tier string, maxed bool) int {
	switch {
	case maxed:
		return 99
	case tier == "novice":
		return 60
	case tier == "intermediate":
		return 75
	case tier == "veteran":
		return 90
	default:
		return 90
	}
}

type botEquip struct {
	slot, id, amount int
}

// Role gear sets (transcribed simplified presets; ids from
// ItemIdentifiers). The cape slot stays free for team
// colours. Flag runners keep the weapon slot clear for the
// banner; archers/mages keep their post's style.
var (
	botMeleeGear = []botEquip{
		{game.HeadSlot, 10828, 1},   // HELM_OF_NEITIZNOT
		{game.AmuletSlot, 6585, 1},  // AMULET_OF_FURY
		{game.WeaponSlot, 4151, 1},  // ABYSSAL_WHIP
		{game.BodySlot, 10551, 1},   // FIGHTER_TORSO
		{game.ShieldSlot, 12954, 1}, // DRAGON_DEFENDER
		{game.LegSlot, 4087, 1},     // DRAGON_PLATELEGS
		{game.HandsSlot, 7462, 1},   // BARROWS_GLOVES
		{game.FeetSlot, 11840, 1},   // DRAGON_BOOTS
		{game.RingSlot, 2550, 1},    // RING_OF_RECOIL
	}
	botArcherGear = []botEquip{
		{game.HeadSlot, 4732, 1},          // KARILS_COIF
		{game.AmuletSlot, 6585, 1},        // AMULET_OF_FURY
		{game.WeaponSlot, 4734, 1},        // KARILS_CROSSBOW
		{game.AmmunitionSlot, 4740, 1000}, // BOLT_RACK
		{game.BodySlot, 4736, 1},          // KARILS_LEATHERTOP
		{game.LegSlot, 4738, 1},           // KARILS_LEATHERSKIRT
		{game.HandsSlot, 7462, 1},         // BARROWS_GLOVES
		{game.FeetSlot, 11840, 1},         // DRAGON_BOOTS
		{game.RingSlot, 2550, 1},          // RING_OF_RECOIL
	}
	botMageGear = []botEquip{
		{game.HeadSlot, 4708, 1},    // AHRIMS_HOOD
		{game.AmuletSlot, 6585, 1},  // AMULET_OF_FURY
		{game.WeaponSlot, 11791, 1}, // STAFF_OF_THE_DEAD
		{game.BodySlot, 4712, 1},    // AHRIMS_ROBETOP
		{game.ShieldSlot, 3842, 1},  // UNHOLY_BOOK
		{game.LegSlot, 4714, 1},     // AHRIMS_ROBESKIRT
		{game.HandsSlot, 7462, 1},   // BARROWS_GLOVES
		{game.FeetSlot, 11840, 1},   // DRAGON_BOOTS
		{game.RingSlot, 2550, 1},    // RING_OF_RECOIL
	}
	// Practice exact sets (preparePracticeLoadout).
	botScorerGear = []botEquip{
		{game.HeadSlot, 27235, 1},               // MASORI_MASK_F_
		{game.WeaponSlot, 26374, 1},             // ZARYTE_CROSSBOW
		{game.AmmunitionSlot, 9245, scorerAmmo}, // ONYX_BOLTS_E_
		{game.BodySlot, 27238, 1},               // MASORI_BODY_F_
		{game.LegSlot, 27241, 1},                // MASORI_CHAPS_F_
		{game.ShieldSlot, 12821, 1},             // SPECTRAL_SPIRIT_SHIELD
		{game.AmuletSlot, 6585, 1},              // AMULET_OF_FURY
		{game.HandsSlot, 26235, 1},              // ZARYTE_VAMBRACES
		{game.FeetSlot, 13237, 1},               // PEGASIAN_BOOTS
		{game.RingSlot, 19710, 1},               // RING_OF_SUFFERING_I_
	}
	botDefenderGear = []botEquip{
		{game.HeadSlot, 21018, 1},   // ANCESTRAL_HAT
		{game.WeaponSlot, 21006, 1}, // KODAI_WAND
		{game.AmmunitionSlot, -1, 0},
		{game.BodySlot, 21021, 1},   // ANCESTRAL_ROBE_TOP
		{game.LegSlot, 21024, 1},    // ANCESTRAL_ROBE_BOTTOM
		{game.ShieldSlot, 27251, 1}, // ELIDINIS_WARD_F_
		{game.AmuletSlot, 12002, 1}, // OCCULT_NECKLACE
		{game.HandsSlot, 19544, 1},  // TORMENTED_BRACELET
		{game.FeetSlot, 13235, 1},   // ETERNAL_BOOTS
		{game.RingSlot, 28313, 1},   // MAGUS_RING_2
	}
)

func botGearFor(role botRole) []botEquip {
	switch role {
	case roleArcher, roleCatapult:
		return botArcherGear
	case roleMage:
		return botMageGear
	case roleScorer:
		return botScorerGear
	case roleDefender:
		return botDefenderGear
	case roleFlag:
		// Melee set minus the weapon: the banner sits there.
		gear := make([]botEquip, 0, len(botMeleeGear))
		for _, e := range botMeleeGear {
			if e.slot != game.WeaponSlot {
				gear = append(gear, e)
			}
		}
		return gear
	default:
		return botMeleeGear
	}
}

// stripBotFood clears ordinary food so the bot can carry
// bandages; potions and runes stay (Bots stripFood).
func (s *state) stripBotFood(p *game.Player) {
	inv := p.Inventory()
	changed := false
	for slot, item := range inv.Items() {
		id := item.ID()
		if id <= 0 {
			continue
		}
		food := id == 385 || id == 3144 // SHARK, COOKED_KARAMBWAN
		if s.isFood != nil && s.isFood(p, id) {
			food = true
		}
		if food {
			inv.SetItem(slot, game.NewItem(-1, 0))
			changed = true
		}
	}
	if changed {
		inv.RefreshItems()
	}
}

// carryingFlag reports whether p carries either standard.
func (s *state) carryingFlag(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flagCarrier[teamSaradomin] == p || s.flagCarrier[teamZamorak] == p
}

// ensureBotLoadout gears the bot once (Bots ensureLoadout):
// role gear + tier stat band, food stripped, team colours
// on even while the loadout is deferred, flag weapon slot
// kept ready. Practice roles get their exact set/supplies.
func (s *state) ensureBotLoadout(p *game.Player, st *botState) {
	if p == nil || st == nil {
		return
	}
	if st.equipped || s.cycle() < st.nextLoadoutCycle {
		if !st.colours {
			st.colours = true
			s.applyBotColours(p, st)
		}
		return
	}
	st.nextLoadoutCycle = s.cycle() + botLoadoutRetryTicks
	maxed := p.GetAttribute(practiceMaxedAttr) == true
	tier, _ := p.GetAttribute(botTierAttr).(string)
	stat := botStatBand(tier, maxed)
	skills := p.Skills()
	for _, skill := range []int{
		game.SkillAttack, game.SkillDefence, game.SkillStrength,
		game.SkillHitpoints, game.SkillRanged, game.SkillPrayer,
		game.SkillMagic,
	} {
		skills.SetLevel(skill, stat)
	}
	if maxed {
		skills.SetLevel(game.SkillThieving, 99)
	}
	eq := p.Equipment()
	for _, e := range botGearFor(st.role) {
		eq.Set(e.slot, game.NewItem(e.id, e.amount))
	}
	eq.RefreshItems()
	game.AssignWeaponInterface(p)
	s.stripBotFood(p)
	if st.role == roleScorer || st.role == roleDefender {
		s.preparePracticeLoadout(p, st)
	} else if p.Inventory().GetFreeSlots() > 0 {
		// One combat potion, as a preset would carry.
		potion := 12695 // SUPER_COMBAT_POTION_4_
		if st.role == roleArcher || st.role == roleCatapult {
			potion = 2444 // RANGING_POTION_4_
		}
		if p.Inventory().GetAmount(potion) == 0 {
			p.Inventory().Adds(potion, 1)
		}
	}
	st.equipped = true
	st.colours = true
	s.applyBotColours(p, st)
	s.ensureBotFlagWeapon(p, st)
}

// applyBotColours puts the team cloak on, clearing a foreign
// cape first so a preset helmet/cape cannot cover the hood.
func (s *state) applyBotColours(p *game.Player, st *botState) {
	eq := p.Equipment()
	if id := eq.ItemAt(game.CapeSlot).ID(); id > 0 && id != teams[st.team].cloakID {
		eq.Set(game.CapeSlot, game.NewItem(-1, 0))
	}
	s.applyTeamColour(p, st.team)
}

// ensureBotFlagWeapon keeps a flag runner's weapon slot
// clear for the banner and a scorer's crossbow/shield/ammo
// equipped, unless the standard is already in hand (Bots
// ensureFlagWeapon).
func (s *state) ensureBotFlagWeapon(p *game.Player, st *botState) {
	if s.carryingFlag(p) {
		return
	}
	eq := p.Equipment()
	switch st.role {
	case roleFlag:
		if eq.ItemAt(game.WeaponSlot).ID() > 0 {
			eq.Set(game.WeaponSlot, game.NewItem(-1, 0))
			eq.RefreshItems()
		}
	case roleScorer:
		changed := false
		for _, e := range []botEquip{
			{game.WeaponSlot, 26374, 1},             // ZARYTE_CROSSBOW
			{game.ShieldSlot, 12821, 1},             // SPECTRAL_SPIRIT_SHIELD
			{game.AmmunitionSlot, 9245, scorerAmmo}, // ONYX_BOLTS_E_
		} {
			if eq.ItemAt(e.slot).ID() != e.id {
				eq.Set(e.slot, game.NewItem(e.id, e.amount))
				changed = true
			}
		}
		if changed {
			eq.RefreshItems()
			game.AssignWeaponInterface(p)
		}
	}
}

// preparePracticeLoadout finishes a scorer/defender: exact
// gear already worn, inventory cut to arena supplies (plus
// defender runes), supplies topped up, spellbook/autocast
// set, Thieving 99 (Bots preparePracticeLoadout).
func (s *state) preparePracticeLoadout(p *game.Player, st *botState) {
	scorer := st.role == roleScorer
	p.Skills().SetLevel(game.SkillThieving, 99)
	keep := map[int]bool{
		itemBandages: true, itemExplosivePotion: true,
		itemBucketOfWater: true, itemTinderbox: true, itemBarricade: true,
	}
	if !scorer {
		keep[555] = true // WATER_RUNE
		keep[565] = true // BLOOD_RUNE
		keep[560] = true // DEATH_RUNE
	}
	inv := p.Inventory()
	changed := false
	for slot, item := range inv.Items() {
		if item.ID() > 0 && !keep[item.ID()] {
			inv.SetItem(slot, game.NewItem(-1, 0))
			changed = true
		}
	}
	if changed {
		inv.RefreshItems()
	}
	if scorer {
		// A ranged loadout must not keep an old autocast.
		p.GetCombat().SetCastSpell(nil)
		game.SetAutocast(p, nil)
	} else {
		p.SetSpellbook(game.SpellbookAncient)
		botSupply(p, 555, 10000)
		botSupply(p, 565, 10000)
		botSupply(p, 560, 10000)
	}
	botSupply(p, itemBandages, 8)
	botSupply(p, itemExplosivePotion, 4)
	botSupply(p, itemBucketOfWater, 2)
	botSupply(p, itemTinderbox, 1)
	botSupply(p, itemBarricade, 3)
	st.equipped = true
	st.colours = true
	s.applyBotColours(p, st)
}

// botSupply tops an inventory stack up to amount in one
// slot. Sessionless bots may carry no item definitions, so
// Inventory.Adds would treat runes/bandages as unstackable
// and fill the inventory; a direct slot set stacks anyway.
func botSupply(p *game.Player, id, amount int) {
	inv := p.Inventory()
	empty := -1
	for slot, item := range inv.Items() {
		if item.ID() == id {
			if item.Amount() < amount {
				inv.SetItem(slot, game.NewItem(id, amount))
				inv.RefreshItems()
			}
			return
		}
		if item.ID() <= 0 && empty < 0 {
			empty = slot
		}
	}
	if empty >= 0 {
		inv.SetItem(empty, game.NewItem(id, amount))
		inv.RefreshItems()
	}
}
