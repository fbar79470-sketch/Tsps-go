package godwars

// dungeon.go is Dungeon.GodWars.js: the dungeon itself as one
// multi-combat Area — the essence overlay while inside, the
// way in and out, essence from the gods' followers and the
// generals' kill counts.

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	trollStrongholdStageAttribute = "quest.troll_stronghold.stage"
	overlayAtmosphereUID          = (161 << 16) | 1
	fadeOverlay                   = 174
	fadeMessageUID                = (fadeOverlay << 16) | 4
	fadeScript                    = 948
)

var (
	boulderPassedTile = game.Location{X: 2898, Y: 3718, Z: 0}
	fadeOutArgs       = []int{0, 255, 0, 0, 50}
)

// crackSteps are the Little crack's ticks after the op.
const (
	crackFade  = 1
	crackCrawl = 3
	crackMove  = 6
	crackClose = 7
)

// KillEvent is the "godwars:kill" payload.
type KillEvent struct {
	Player   *game.Player
	NpcID    int
	Faction  string
	GodItems int
}

// GodItemsRequest is the "godwars:god-items" query: how many
// worn items are the god's.
type GodItemsRequest struct {
	Player *game.Player
	God    string
	Count  int
}

// RivalriesRequest is the "npc-rivalries:add" payload.
type RivalriesRequest struct {
	Name  string
	Sides [][]int
}

// BossHudHideEvent is the "boss-hud:hide" payload.
type BossHudHideEvent struct {
	Player     *game.Player
	Fade       bool
	AfterTicks int
}

func (s *state) openOverlay(p *game.Player) {
	if sender := senderOf(p); sender != nil {
		sender.SendSubInterface(overlayAtmosphereUID, overlayGroup, 1)
	}
	syncEssence(p)
}

func (s *state) closeOverlay(p *game.Player) {
	if sender := senderOf(p); sender != nil {
		sender.CloseSubInterface(overlayAtmosphereUID)
	}
}

// inGodWars is Dungeon.inGodWars: in the dungeon proper, one
// of its chamber instances, or an area that counts as part of
// it (the Ancient Prison, when Nex lands).
func (s *state) inGodWars(p *game.Player) bool {
	if p == nil {
		return false
	}
	if inDungeon(p.Location()) {
		return true
	}
	if inst := s.instances[p]; inst != nil && inst.tia != nil && inst.tia.HasMember(p) {
		return true
	}
	return false
}

// resetChamber heals and resets the general and bodyguards of
// an empty shared chamber.
func (s *state) resetChamber(f *faction) {
	if s.npcsFn == nil {
		return
	}
	ids := map[int]bool{f.general: true}
	for _, id := range f.bodyguards {
		ids[id] = true
	}
	stats := []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillRanged, game.SkillMagic}
	for _, npc := range s.npcsFn() {
		if npc == nil || !ids[npc.ID] || npc.PrivateArea() != nil || npc.CurrentHitpoints() <= 0 {
			continue
		}
		if !f.room.contains(npc.Location()) {
			continue
		}
		npc.GetCombat().Reset()
		npc.SetHitpoints(npc.Definition().Hitpoints())
		for _, skill := range stats {
			npc.SetCurrentLevels(skill, npc.MaxLevel(skill))
		}
	}
}

func (s *state) leaveChambers(p *game.Player, except string) {
	for key, players := range s.occupants {
		if key == except || !players[p] {
			continue
		}
		delete(players, p)
		if len(players) == 0 {
			s.resetChamber(factionByKey(key))
		}
	}
}

// chamberOccupants is players in a god's shared chamber, for
// Peek and the Ironman rule.
func (s *state) chamberOccupants(f *faction) int {
	return len(s.occupants[f.key])
}

// dungeonArea builds the GodWarsDungeon area.
func (s *state) dungeonArea() *game.Area {
	boundaries := make([]game.Boundary, 0, len(dungeonPlanes))
	for _, z := range dungeonPlanes {
		boundaries = append(boundaries, game.NewBoundary(dungeonMinX, dungeonMaxX, dungeonMinY, dungeonMaxY, z))
	}
	area := game.NewArea("God Wars Dungeon", boundaries)
	area.IsMultiHook = func() bool { return true }
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			s.openOverlay(actor.AsPlayer())
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor == nil || !actor.IsPlayer() {
			return
		}
		player := actor.AsPlayer()
		s.leaveChambers(player, "")
		// An instance claims the player before moving them:
		// judge by where they end up.
		if !logout {
			s.later(player, 1, func() {
				if player.IsRegistered() && !s.inGodWars(player) {
					s.closeOverlay(player)
				}
			})
		}
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor == nil || !actor.IsPlayer() {
			return
		}
		player := actor.AsPlayer()
		f := factionForRoom(player.Location())
		except := ""
		if f != nil {
			except = f.key
		}
		s.leaveChambers(player, except)
		if f == nil {
			return
		}
		if s.occupants[f.key] == nil {
			s.occupants[f.key] = map[*game.Player]bool{}
		}
		s.occupants[f.key][player] = true
		s.engage(player, f, player.LocalNPCs())
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return s.deniesMelee(attacker, target, method)
	}
	area.NpcAggressionHook = func(player *game.Player, npc *game.NPC) *bool {
		f := factionForNpc(npc.ID)
		if f == nil {
			return nil
		}
		aggressive := true
		if npc.ID == f.general {
			return &aggressive
		}
		for _, id := range f.bodyguards {
			if npc.ID == id {
				return &aggressive
			}
		}
		aggressive = godItemCount(player, f) == 0
		return &aggressive
	}
	return area
}

func trollStrongholdStage(p *game.Player) int {
	return attrNumber(p.GetAttribute(trollStrongholdStageAttribute))
}

func skillLevel(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(skill)
}

func (s *state) moveBoulder(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	result := canMoveBoulder(trollStrongholdStage(player),
		skillLevel(player, game.SkillStrength), skillLevel(player, game.SkillAgility))
	if !result.ok {
		player.SendMessage(result.reason)
		return true
	}
	player.SendMessage("You roll the boulder aside and slip past.")
	// TS smartMove walks the last tiles; Go has no smartMove,
	// so the passed tile is reached instantly (named in plan).
	game.MovePlayerTo(player, boulderPassedTile)
	return true
}

// crackRouteFor is Dungeon.crackRoute: the route whose crack
// sits on the clicked tile, else the nearer one.
func crackRouteFor(event *plugins.ObjectInteractionEvent) crackRoute {
	x, y := event.Player.Location().X, event.Player.Location().Y
	if event.Location.X != 0 || event.Location.Y != 0 {
		x, y = event.Location.X, event.Location.Y
	}
	distance := func(route crackRoute) int {
		return max(abs(route.crack.X-x), abs(route.crack.Y-y))
	}
	best := crackRoutes[0]
	for _, route := range crackRoutes[1:] {
		if distance(route) < distance(best) {
			best = route
		}
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// besideCrack is Dungeon.besideCrack.
func besideCrack(p *game.Player, route crackRoute) bool {
	at := p.Location()
	return at.Z == route.crack.Z &&
		max(abs(at.X-route.crack.X), abs(at.Y-route.crack.Y)) <= 1
}

// crawlThroughCrack is Dungeon.crawlThroughCrack, as captured
// from the south side; the north side mirrors it.
func (s *state) crawlThroughCrack(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	if trollStrongholdStage(player) < trollStrongholdDadStage {
		player.SendMessage("You need to have helped the Troll Stronghold before venturing further.")
		return true
	}
	if skillLevel(player, game.SkillAgility) < crackAgility {
		player.SendMessage("You need an Agility level of " + strconv.Itoa(crackAgility) + " to do that.")
		return true
	}
	route := crackRouteFor(event)
	sender := senderOf(player)
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	agility.HoldAgilityCrossing(player, s.cycle()+crackClose)
	alive := func() bool { return player.IsRegistered() }
	// Dead mid-crawl: the death task owns the animation and
	// the movement block until the respawn.
	living := func() bool {
		return alive() && skillLevel(player, game.SkillHitpoints) > 0
	}
	s.later(player, crackFade, func() {
		if !alive() || sender == nil {
			return
		}
		s.emitEvent("boss-hud:hide", &BossHudHideEvent{Player: player, Fade: false, AfterTicks: 0})
		sender.SendString("", fadeMessageUID)
		args := make([]protocol.ScriptArg, len(fadeOutArgs))
		for i, arg := range fadeOutArgs {
			args[i] = protocol.ScriptArgInt(arg)
		}
		sender.MountSubInterfaceWithOptions(overlayAtmosphereUID, fadeOverlay, 1, protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{{ScriptID: fadeScript, Args: args}},
		})
	})
	s.later(player, crackCrawl, func() {
		if living() {
			player.PerformAnimation(crawlAnim, 0)
		}
	})
	s.later(player, crackMove, func() {
		if !living() {
			return
		}
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if !besideCrack(player, route) {
			return
		}
		game.MovePlayerTo(player, route.to)
	})
	s.later(player, crackClose, func() {
		if alive() && sender != nil {
			sender.CloseSubInterface(overlayAtmosphereUID)
		}
	})
	return true
}

// climbDown is Dungeon.climbDown: the hole above the dungeon.
func (s *state) climbDown(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	roped := player.GetAttribute(entranceRopeAttribute) == true
	hasRope := player.Inventory() != nil && player.Inventory().Contains(ropeItem)
	result := canClimbEntrance(trollStrongholdStage(player), hasRope, roped)
	if !result.ok {
		player.SendMessage(result.reason)
		return true
	}
	if result.tiesRope {
		player.Inventory().Delete(ropeItem, 1)
		player.SetAttribute(entranceRopeAttribute, true)
		sendVarbit(player, entranceRopeVarbit, 1)
		player.PerformAnimation(climbAnim, 0)
		player.SendMessage("You tie your rope to the hole.")
		return true
	}
	resetEssence(player)
	player.SendTypedMessage(spamChatType, "You climb down the rope.", "")
	player.PerformAnimation(climbAnim, 0)
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	s.later(player, 1, func() {
		if player.IsRegistered() {
			game.MovePlayerTo(player, entranceLanding)
		}
	})
	return true
}

func (s *state) climbUp(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	player.PerformAnimation(climbAnim, 0)
	s.later(player, 1, func() {
		if player.IsRegistered() {
			game.MovePlayerTo(player, entranceSurface)
		}
	})
	return true
}

// creditKill is Dungeon.creditKill: essence for the killer;
// the general's kill count too.
func (s *state) creditKill(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	player := event.Killer
	if !s.inGodWars(player) {
		return
	}
	f := factionForNpc(event.NPC.ID)
	if f == nil {
		return
	}
	setEssence(player, f, getEssence(player, f)+1)
	noteEssence239(player)
	s.emitEvent("godwars:kill", &KillEvent{
		Player: player, NpcID: event.NPC.ID, Faction: f.key,
		GodItems: godItemCount(player, f),
	})
	if event.NPC.ID == f.general {
		addGeneralKill(player, f, npcName(event.NPC))
	}
}

// npcName is the NPC's current definition name.
func npcName(npc *game.NPC) string {
	if named, ok := npc.Definition().(interface{ Name() string }); ok {
		if name := named.Name(); name != "" {
			return name
		}
	}
	return ""
}

func (s *state) syncOnLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	sendVarbit(player, privateDoorVarbit, 1)
	if player.GetAttribute(entranceRopeAttribute) == true {
		sendVarbit(player, entranceRopeVarbit, 1)
	}
	for _, rope := range saradominRopes {
		if player.GetAttribute(ropeAttribute(rope.varbit)) == true {
			sendVarbit(player, rope.varbit, 1)
		}
	}
	syncKills(player)
	if s.inGodWars(player) {
		s.openOverlay(player)
	}
}

// essenceCommand is ::essence [amount] [god].
func (s *state) essenceCommand(event *game.CommandEvent) bool {
	player := event.Player
	amount := essenceRequired
	if len(event.Parts) > 1 {
		parsed, err := strconv.Atoi(event.Parts[1])
		if err != nil {
			player.SendMessage("Usage: ::essence [amount] [bandos|armadyl|saradomin|zamorak|ancient]")
			return true
		}
		amount = parsed
	}
	var f *faction
	if len(event.Parts) > 2 {
		f = factionByKey(strings.ToLower(event.Parts[2]))
		if f == nil {
			player.SendMessage("Usage: ::essence [amount] [bandos|armadyl|saradomin|zamorak|ancient]")
			return true
		}
	}
	gods := essenceGods
	name := "All gods'"
	if f != nil {
		gods = []*faction{f}
		name = f.name
	}
	for _, each := range gods {
		setEssence(player, each, amount)
	}
	player.SendMessage(name + " essence set to " + strconv.Itoa(max(0, min(essenceMax, amount))) + ".")
	return true
}

// setRespawns is Dungeon.setRespawns: generals and bodyguards
// come back 150 ticks after they die.
func (s *state) setRespawns() {
	for _, f := range factions {
		game.SetNpcRespawnTicks(f.general, respawnTicks)
		for _, id := range f.bodyguards {
			game.SetNpcRespawnTicks(id, respawnTicks)
		}
	}
}

// declareRivalries is Dungeon.declareRivalries.
func (s *state) declareRivalries() {
	sides := make([][]int, 0, len(factions))
	for _, f := range factions {
		var side []int
		for _, span := range f.followers {
			for id := span[0]; id <= span[1]; id++ {
				if id == f.general {
					continue
				}
				guard := false
				for _, guardID := range f.bodyguards {
					if id == guardID {
						guard = true
					}
				}
				if !guard {
					side = append(side, id)
				}
			}
		}
		sides = append(sides, side)
	}
	s.emitEvent("npc-rivalries:add", &RivalriesRequest{Name: "God Wars Dungeon armies", Sides: sides})
}

// godItemsQuery answers "godwars:god-items".
func (s *state) godItemsQuery(payload any) {
	request, ok := payload.(*GodItemsRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if f := factionByKey(request.God); f != nil {
		request.Count = godItemCount(request.Player, f)
	}
}

func (s *state) attachDungeon(api *plugins.Api) {
	for _, f := range factions {
		api.PersistAttribute(killsAttribute(f.key), 0)
	}
	for _, god := range essenceGods {
		api.PersistAttribute(essenceAttribute(god.key), 0)
	}
	api.PersistAttribute(entranceRopeAttribute)
	api.RegisterArea(s.dungeonArea())
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.setRespawns() })
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.declareRivalries() })
	api.OnObjectFirstClick([]int{entranceBoulder}, s.moveBoulder)
	api.OnObjectFirstClick([]int{entranceCrack}, s.crawlThroughCrack)
	api.OnObjectFirstClick([]int{entranceHole}, s.climbDown)
	api.OnObjectFirstClick([]int{entranceRope}, s.climbUp)
	api.OnNpcDeath(s.creditKill)
	api.OnPlayerLogin(s.syncOnLogin)
	api.OnCustomEvent("godwars:god-items", s.godItemsQuery)
	api.RegisterCommand("essence", s.essenceCommand, game.RightsAdministrator,
		"Set God Wars essence: ::essence [amount] [god]")
}
