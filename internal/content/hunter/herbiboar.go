package hunter

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/farming"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Herbiboar.Hunter.js — the herbiboar (5 starts, cache trail
// graph, fossil/numulite inspections, tunnel flush, herb
// harvest (Herblore-gated), Herbi pet). Citations are line
// numbers in Herbiboar.Hunter.js.
//
// Farming touch: exactly one function,
// Guild.splitForOpenSack (Herbiboar.Hunter.js:129). The Go
// farming package exposes it as the exported accessor
// farming.SplitForOpenHerbSack (decision (a) in the Worker D
// report) plus farming.StoreInOpenHerbSack for the store step;
// no Farming file is re-ported.

// herbiboarSearchAnimation / herbiboarSearchTicks are
// SEARCH_ANIMATION / SEARCH_TICKS (:11-12).
const (
	herbiboarSearchAnimation = 5216
	herbiboarSearchTicks     = 2
)

// herbiboarKickSound / herbiboarStunSound /
// herbiboarHarvestSound are KICK_SOUND / STUN_SOUND /
// HARVEST_SOUND (:19-22).
const (
	herbiboarKickSound    = 2566
	herbiboarStunSound    = 1644
	herbiboarHarvestSound = 1641
)

// herbiboarHarvestAnimation / herbiboarWakeAnimation are
// HARVEST_ANIMATION / WAKE_ANIMATION (:20-21).
const (
	herbiboarHarvestAnimation = 2277
	herbiboarWakeAnimation    = 7689
)

// herbiboarTrailVarbits are the trail-progress varbits
// (clear/search, :31-33, :60-61): 5766 is the end index+1,
// 5767 the steps taken.
const (
	herbiboarEndVarbit   = 5766
	herbiboarStepsVarbit = 5767
)

// herbiboarTrailLines are TRAIL_LINES (:13-18), keyed by the
// inspected object's name.
var herbiboarTrailLines = map[string]string{
	"Smelly mushroom": "This mushroom is oozing where it has recently been bitten. Something has passed this way.",
	"Mushroom":        "This mushroom cap looks freshly eaten. Something has passed this way.",
	"Muddy patch":     "You find a partial footprint in the disturbed earth. Something has passed this way.",
	"Seaweed":         "Something has disturbed this seaweed recently, it smells.",
}

// herbiboarStartNodes are the trail start node names
// (search, :66).
var herbiboarStartNodes = []string{"start0", "start1", "K", "start3", "start4"}

// herbiboarStartEndIndexes maps a start node back to its end
// (search, :75).
var herbiboarStartEndIndexes = []int{7, 2, 1, 0, 6}

// herbHunt is one player's herbiboar hunt (Herbiboar.Hunter.js
// hunts, :5 + search, :66-78).
type herbHunt struct {
	node      string
	point     game.Location
	used      []int
	visited   []string
	area      *game.PrivateArea
	due       int64
	nextName  string
	nextLoc   game.Location
	hasNext   bool
	direction int
	end       *game.Location
	npc       *game.NPC
	stun      int64
	leaving   bool
	rewards   []itemAmount
	hasReward bool
}

// ensureHerbiboarState allocates the Herbiboar slice state.
func (s *shared) ensureHerbiboarState() {
	if s.herbiboarState == nil {
		s.herbiboarState = &herbiboarState{}
	}
	if s.herbiboarState.hunts == nil {
		s.herbiboarState.hunts = map[*game.Player]*herbHunt{}
	}
}

// herbNear is Herbiboar.Hunter.js near (:25): same plane,
// Chebyshev within range.
func herbNear(point game.Location, loc game.Location, rng int) bool {
	return loc.Z == 0 && maxInt(absInt(point.X-loc.X), absInt(point.Y-loc.Y)) <= rng
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// clearHerbiboar is Herbiboar.Hunter.js clear (:27-36).
func (s *shared) clearHerbiboar(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureHerbiboarState()
	hunt, ok := s.herbiboarState.hunts[p]
	if !ok {
		return
	}
	delete(s.herbiboarState.hunts, p)
	for _, varbit := range hunt.used {
		hunterSendVarbit(p, varbit, 0)
	}
	hunterSendVarbit(p, herbiboarEndVarbit, 0)
	hunterSendVarbit(p, herbiboarStepsVarbit, 0)
	if hunt.npc != nil && s.removeNPC != nil {
		s.removeNPC(hunt.npc)
	}
}

// herbiboarNext is Herbiboar.Hunter.js next (:39-50).
func (s *shared) herbiboarNext(p *game.Player, hunt *herbHunt) {
	if !s.tablesOK() {
		return
	}
	type candidate struct {
		varbit    int
		target    HerbiboarNode
		direction int
	}
	var candidates []candidate
	used := map[int]bool{}
	for _, v := range hunt.used {
		used[v] = true
	}
	visited := map[string]bool{}
	for _, n := range hunt.visited {
		visited[n] = true
	}
	for _, e := range s.tables.HerbiboarEdges {
		if e.From.Name == hunt.node && !used[e.Varbit] && !visited[e.To.Name] {
			candidates = append(candidates, candidate{e.Varbit, e.To, 2})
		}
		if e.To.Name == hunt.node && !used[e.Varbit] && !visited[e.From.Name] {
			candidates = append(candidates, candidate{e.Varbit, e.From, 1})
		}
	}
	if len(candidates) == 0 || len(hunt.used) >= 5 {
		// No onward trail: the end is the nearest end tile.
		best := s.tables.HerbiboarEnds[0]
		bestDist := -1.0
		for _, end := range s.tables.HerbiboarEnds {
			d := distance(game.Location{X: end.X, Y: end.Y, Z: 0}, hunt.point)
			if bestDist < 0 || d < bestDist {
				best, bestDist = end, d
			}
		}
		hunt.end = &best
		index := 0
		for i, end := range s.tables.HerbiboarEnds {
			if end == best {
				index = i
			}
		}
		hunterSendVarbit(p, herbiboarEndVarbit, index+1)
		return
	}
	pick := candidates[roll(0, len(candidates)-1)]
	hunt.used = append(hunt.used, pick.varbit)
	hunt.nextName = pick.target.Name
	hunt.nextLoc = pick.target.At
	hunt.hasNext = true
	hunt.direction = pick.direction
	hunterSendVarbit(p, pick.varbit, pick.direction+2)
}

// herbiboarInspect is Herbiboar.Hunter.js inspect (:52-63),
// the inspect step of the runtime inspect dispatch.
func (s *shared) herbiboarInspect(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	loc := event.Location
	if loc.X < 3650 || loc.X > 3770 || loc.Y < 3780 || loc.Y > 3905 || loc.Z != 0 {
		return false
	}
	if !s.tablesOK() {
		return false
	}
	p := event.Player
	obj := asGameObject(event.Object)
	start := -1
	for i, point := range s.tables.HerbiboarStarts {
		if herbNear(point, loc, 0) {
			start = i
			break
		}
	}
	s.ensureHerbiboarState()
	hunt := s.herbiboarState.hunts[p]
	if start < 0 && hunt == nil {
		return false
	}
	if obj == nil || !s.nearbyObject(p, obj) {
		return true
	}
	if start >= 0 && (hunt == nil || hunt.end != nil || !hunt.hasNext || !herbNear(hunt.nextLoc, loc, 0)) {
		if !requireLevel(p, 80, game.SkillHunter) || !s.questComplete(p, "bone_voyage") {
			return true
		}
	}
	s.begin(p, herbiboarSearchTicks, herbiboarSearchAnimation, func() {
		s.herbiboarSearch(p, obj, start)
	}, nil)
	return true
}

// herbiboarSearch is Herbiboar.Hunter.js search (:65-100).
func (s *shared) herbiboarSearch(p *game.Player, obj *game.GameObject, start int) {
	loc := obj.Location()
	s.ensureHerbiboarState()
	hunt := s.herbiboarState.hunts[p]
	if start >= 0 && (hunt == nil || hunt.end != nil || !hunt.hasNext || !herbNear(hunt.nextLoc, loc, 0)) {
		s.clearHerbiboar(p)
		node := herbiboarStartNodes[start]
		state := &herbHunt{
			node: node, point: s.tables.HerbiboarStarts[start],
			used: []int{}, visited: []string{node},
			area: p.PrivateArea(), due: s.tick + 1000,
		}
		s.herbiboarState.hunts[p] = state
		s.players[p] = true
		p.SendMessage("Closer inspection reveals tracks leading away from you.")
		s.herbiboarNext(p, state)
		return
	}
	if hunt != nil && hunt.end == nil && hunt.hasNext && herbNear(hunt.nextLoc, loc, 0) {
		if len(hunt.used) > 0 {
			hunterSendVarbit(p, hunt.used[len(hunt.used)-1], hunt.direction)
		}
		hunterSendVarbit(p, herbiboarStepsVarbit, len(hunt.used))
		hunt.node = hunt.nextName
		hunt.visited = append(hunt.visited, hunt.node)
		hunt.point = hunt.nextLoc
		hunt.due = s.tick + 1000
		if strings.HasPrefix(hunt.node, "end") || strings.HasPrefix(hunt.node, "start") {
			var end game.Location
			if strings.HasPrefix(hunt.node, "end") {
				n, _ := strconv.Atoi(strings.TrimPrefix(hunt.node, "end"))
				end = s.tables.HerbiboarEnds[n]
			} else {
				n, _ := strconv.Atoi(strings.TrimPrefix(hunt.node, "start"))
				end = s.tables.HerbiboarEnds[herbiboarStartEndIndexes[n]]
			}
			hunt.end = &end
			index := 0
			for i, e := range s.tables.HerbiboarEnds {
				if e == end {
					index = i
				}
			}
			hunterSendVarbit(p, herbiboarEndVarbit, index+1)
			return
		}
		if roll(1, 100) == 1 {
			s.clearHerbiboar(p)
			p.SendMessage("The creature has confused you with its tracks. Start again.")
			return
		}
		if s.tablesOK() && s.tables.defs != nil {
			name := ""
			if def := s.tables.defs.GetObject(obj.ID()); def != nil {
				name = def.Name
			}
			if line, ok := herbiboarTrailLines[name]; ok {
				p.SendTypedMessage(protocol.ChatTypeSpam, line, "")
			}
		}
		s.xp(p, 50, "herbiboar-tracking", 0, nil)
		if fossil := s.driftNetFossil(7, 24, 1); fossil != nil {
			if !s.exchange(p, nil, fossil, true) {
				s.drop(p, fossil, p.Location(), nil)
			}
		}
		s.herbiboarNext(p, hunt)
		return
	}
	p.SendMessage("Nothing seems to be out of place here.")
}

// herbiboarExperience is Herbiboar.Hunter.js experience
// (:102): the flush XP for the player's max Hunter level.
func herbiboarExperience(base int) float64 {
	if base <= 94 {
		return float64(1950 + (base-80)*30)
	}
	return float64(2385 + (base-95)*19)
}

// herbiboarAttack is Herbiboar.Hunter.js attack (:104-123),
// the attack step of the runtime attack dispatch: kick the
// tunnel to flush the herbiboar out.
func (s *shared) herbiboarAttack(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != s.resolveLocIDD("TUNNEL_47") {
		return false
	}
	p := event.Player
	s.ensureHerbiboarState()
	hunt := s.herbiboarState.hunts[p]
	if hunt == nil || hunt.end == nil || !herbNear(*hunt.end, event.Location, 0) || hunt.npc != nil {
		return true
	}
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(p, obj) {
		return true
	}
	if !s.begin(p, 2, animKick, func() {
		if s.herbiboarState.hunts[p] != hunt || hunt.npc != nil {
			return
		}
		hunterSound(p, herbiboarStunSound, 0)
		p.SendMessage("You stun the creature.")
		if s.api == nil {
			return
		}
		npc := s.api.SpawnNpc(s.resolveNPCIDD("HERBIBOAR"), *hunt.end, p)
		if npc == nil {
			return
		}
		if area := p.PrivateArea(); area != nil {
			npc.SetArea(area.Area)
		}
		hunt.npc = npc
		hunt.due = s.tick + 100
		hunt.stun = s.tick + 1
		npc.PerformAnimation(animHerbiAppear, 0)
		npc.MovementQueue().SetBlockMovement(true)
		if combat := npc.GetCombat(); combat != nil {
			combat.SetUntargetable(true)
		}
		hunterSendVarbit(p, herbiboarStepsVarbit, 1)
		s.xp(p, herbiboarExperience(p.Skills().MaxLevel(game.SkillHunter)), "herbiboar-tracking", 0, nil)
	}, nil) {
		return true
	}
	hunterSound(p, herbiboarKickSound, 0)
	return true
}

// herbiboarHerb is Herbiboar.Hunter.js herb (:125-133): the
// grimy herb roll for the player's Herblore level.
func (s *shared) herbiboarHerb(p *game.Player) int {
	l := level(p, game.SkillHerblore)
	for _, entry := range []struct {
		key       string
		low, high int
	}{
		{"GRIMY_RANARR_WEED", -10, 20}, {"GRIMY_TORSTOL", -70, 20},
		{"GRIMY_SNAPDRAGON", -60, 20}, {"GRIMY_DWARF_WEED", -50, 30},
		{"GRIMY_LANTADYME", -30, 40}, {"GRIMY_CADANTINE", -10, 50},
		{"GRIMY_KWUARM", 10, 60}, {"GRIMY_AVANTOE", 20, 60},
		{"GRIMY_IRIT_LEAF", 30, 70}, {"GRIMY_TARROMIN", 70, -20},
		{"GRIMY_HARRALANDER", 100, -30}, {"GRIMY_MARRENTILL", 170, -40},
	} {
		if mathRandFloat64() < probability(entry.low, entry.high, l) {
			return s.resolveItemIDD(entry.key)
		}
	}
	return s.resolveItemIDD("GRIMY_GUAM_LEAF")
}

// herbiboarHarvestInto is Herbiboar.Hunter.js harvestInto
// (:136-141): an open herb sack stores what it has room for,
// the rest goes to the inventory.
func (s *shared) herbiboarHarvestInto(p *game.Player, rewards []itemAmount) bool {
	pairs := make([][2]int, 0, len(rewards))
	for _, r := range rewards {
		pairs = append(pairs, [2]int{r.ID, r.Amount})
	}
	stored, rest := farming.SplitForOpenHerbSack(p, pairs)
	if !s.exchange(p, nil, toItemAmounts(rest), true) {
		return false
	}
	for _, pair := range stored {
		farming.StoreInOpenHerbSack(p, pair[0], pair[1])
	}
	if len(stored) > 0 {
		p.Inventory().RefreshItems()
	}
	return true
}

// toItemAmounts converts [id, amount] pairs to itemAmounts.
func toItemAmounts(pairs [][2]int) []itemAmount {
	out := make([]itemAmount, 0, len(pairs))
	for _, pair := range pairs {
		out = append(out, itemAmount{ID: pair[0], Amount: pair[1]})
	}
	return out
}

// herbiboarHarvest is Herbiboar.Hunter.js harvest (:143-163).
func (s *shared) herbiboarHarvest(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	npc := event.NPC
	s.ensureHerbiboarState()
	hunt := s.herbiboarState.hunts[p]
	if hunt == nil || hunt.npc != npc {
		return false
	}
	if hunt.leaving || !s.nearbyNPC(p, npc) || !requireLevel(p, 31, game.SkillHerblore) {
		return true
	}
	if !hunt.hasReward {
		count := roll(1, 3)
		if s.hasTool(p, s.resolveItemIDD("MAGIC_SECATEURS")) {
			count++
		}
		hunt.rewards = make([]itemAmount, 0, count)
		for i := 0; i < count; i++ {
			hunt.rewards = append(hunt.rewards, itemAmount{ID: s.herbiboarHerb(p), Amount: 1})
		}
		hunt.hasReward = true
	}
	if !s.begin(p, 2, herbiboarHarvestAnimation, func() {
		hunt.leaving = false
		if s.herbiboarState.hunts[p] != hunt || !requireLevel(p, 31, game.SkillHerblore) ||
			!s.herbiboarHarvestInto(p, hunt.rewards) {
			return
		}
		p.Skills().AddExperience(game.SkillHerblore, (len(hunt.rewards)-1)*25)
		s.emitEvent("hunter:success", map[string]any{
			"player": p, "skill": game.SkillHunter, "method": "herbiboar",
			"npcId": s.resolveNPCIDD("HERBIBOAR"), "petChance": 6500, "xp": 0,
		})
		count := attrInt(p.GetAttribute(herbiboarCountAttribute)) + 1
		p.SetAttribute(herbiboarCountAttribute, count)
		hunterSound(p, herbiboarHarvestSound, 0)
		p.SendMessage("You harvest herbs from the herbiboar, whereupon it escapes.")
		p.SendMessage("Your herbiboar harvest count is: <col=ff0000>" + strconv.Itoa(count) + "</col>.")
		s.clearHerbiboar(p)
	}, func() { hunt.leaving = false }) {
		return true
	}
	hunt.leaving = true
	npc.PerformAnimation(herbiboarWakeAnimation, 0)
	return true
}

// processHerbiboar is Herbiboar.Hunter.js process (:164-172).
func (s *shared) processHerbiboar() {
	s.ensureHerbiboarState()
	for p, hunt := range s.herbiboarState.hunts {
		if s.tick >= hunt.due || hunt.area != p.PrivateArea() || !active(p) {
			s.clearHerbiboar(p)
		} else if hunt.npc != nil && !hunt.leaving && s.tick >= hunt.stun {
			hunt.npc.PerformAnimation(animHerbiStun, 0)
			hunt.stun = s.tick + 4
		}
	}
}

// registerHerbiboar wires the Herbiboar hooks
// (Hunter.plugin.js:68): Harvest on the Herbiboar NPC. The
// inspect/attack steps ride the runtime dispatch
// (herbiboarInspect / herbiboarAttack).
func (s *shared) registerHerbiboar(api *plugins.Api) {
	s.ensureHerbiboarState()
	api.OnNpcInteraction("Herbiboar", map[string]plugins.NpcInteractionHandler{
		"Harvest": s.herbiboarHarvest,
	})
}
