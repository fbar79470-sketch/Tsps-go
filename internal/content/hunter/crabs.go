package hunter

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Crabs.Hunter.js — crab traps (built with Construction, bait,
// auto-rebait, empty, meat/paste cutting). Citations are line
// numbers in Crabs.Hunter.js.
//
// Construction seam: none is needed. The traps are built with
// Construction 10 and pay Construction XP, but both are plain
// skill checks / AddExperience calls — the Construction skill
// content itself (Phase 60) is not invoked.

// crabSpecies is one Crabs.Hunter.js species row (species,
// :31-36).
type crabSpecies struct {
	level int
	xp    float64
	ticks int
	bait  int
	npc   int
	items []int
}

// crabRun is one baited trap's active run (active, :7): the
// player, the object, the species, the due tick, and the
// trap's state map (so process/cleanup can reset it).
type crabRun struct {
	player *game.Player
	object *game.GameObject
	def    *crabSpecies
	due    int64
	state  map[string]any
}

// ensureCrabState allocates the Crabs slice state.
func (s *shared) ensureCrabState() {
	if s.crabState == nil {
		s.crabState = &crabState{}
	}
	if s.crabState.active == nil {
		s.crabState.active = map[int]*crabRun{}
	}
	if s.crabState.rendered == nil {
		s.crabState.rendered = map[*game.Player]map[int]int{}
	}
}

// ensureCrabBases scans the cache for the crab-trap bases
// (Crabs.Hunter.js initialize, :9-15): objects whose
// transforms include CRAB_TRAP_EMPTY_. Lazy, like the
// birdhouse bases.
func (s *shared) ensureCrabBases() {
	s.ensureCrabState()
	if s.crabState.bases != nil {
		return
	}
	s.crabState.bases = map[int]*cache.LocType{}
	if !s.tablesOK() || s.tables.defs == nil {
		return
	}
	emptyID := s.resolveLocIDD("CRAB_TRAP_EMPTY_")
	if emptyID <= 0 {
		return
	}
	for id := 0; id < s.tables.defs.GetCounts().Objects; id++ {
		def := s.tables.defs.GetObject(id)
		if def == nil {
			continue
		}
		for _, tr := range def.Transforms {
			if tr == emptyID {
				s.crabState.bases[id] = def
				break
			}
		}
	}
}

// crabStates is Crabs.Hunter.js states (:17-21).
func (s *shared) crabStates(p *game.Player) map[string]any {
	return attrMap(p, crabAttribute)
}

// crabStateOf reads one trap's state map, or nil.
func crabStateOf(states map[string]any, objectID int) map[string]any {
	if states == nil {
		return nil
	}
	state, _ := states[itoa(objectID)].(map[string]any)
	return state
}

// crabSpeciesOf is Crabs.Hunter.js species (:24-36): the
// species follows the trap's full transform.
func (s *shared) crabSpeciesOf(obj *game.GameObject) *crabSpecies {
	if obj == nil {
		return nil
	}
	s.ensureCrabBases()
	def, ok := s.crabState.bases[obj.ID()]
	if !ok || def == nil {
		return nil
	}
	has := func(key string) bool {
		id := s.resolveLocIDD(key)
		if id <= 0 {
			return false
		}
		for _, tr := range def.Transforms {
			if tr == id {
				return true
			}
		}
		return false
	}
	offcuts := s.resolveItemIDD("FISH_OFFCUTS")
	fineOffcuts := s.resolveItemIDD("FINE_FISH_OFFCUTS")
	switch {
	case has("CRAB_TRAP_FULL_"):
		return &crabSpecies{level: 21, xp: 64, ticks: 15, bait: offcuts,
			npc:   s.resolveNPCIDD("RED_CRAB"),
			items: []int{s.resolveItemIDD("RED_CRAB_2")}}
	case has("CRAB_TRAP_FULL__2"):
		return &crabSpecies{level: 48, xp: 136, ticks: 15, bait: offcuts,
			npc:   s.resolveNPCIDD("BLUE_CRAB"),
			items: []int{s.resolveItemIDD("BLUE_CRAB")}}
	case has("CRAB_TRAP_FULL__3"):
		return &crabSpecies{level: 77, xp: 216, ticks: 25, bait: fineOffcuts,
			npc: s.resolveNPCIDD("RAINBOW_CRAB"),
			items: []int{
				s.resolveItemIDD("RAINBOW_CRAB"),
				s.resolveItemIDD("RAINBOW_CRAB_4"),
				s.resolveItemIDD("RAINBOW_CRAB_7"),
			}}
	default:
		return nil
	}
}

// crabAllowed is Crabs.Hunter.js allowed (:39-40): the trap
// limit, 1 + level/20 capped at 5.
func crabAllowed(p *game.Player) int {
	n := 1 + level(p, game.SkillHunter)/20
	if n > 5 {
		n = 5
	}
	return n
}

// crabBuilt is Crabs.Hunter.js built (:42-44): whether the
// player already has the maximum baited.
func (s *shared) crabBuilt(p *game.Player) bool {
	count := 0
	for _, raw := range s.crabStates(p) {
		if state, ok := raw.(map[string]any); ok && attrInt(state["value"]) >= 2 {
			count++
		}
	}
	return count >= crabAllowed(p)
}

// crabSync is Crabs.Hunter.js sync (:23-28).
func (s *shared) crabSync(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureCrabBases()
	s.ensureCrabState()
	states := s.crabStates(p)
	previous := s.crabState.rendered[p]
	if previous == nil {
		previous = map[int]int{}
		s.crabState.rendered[p] = previous
	}
	for id, def := range s.crabState.bases {
		value := 0
		if state := crabStateOf(states, id); state != nil {
			value = attrInt(state["value"])
		}
		if previous[id] != value {
			hunterSendVarbit(p, def.TransformVarbit, value)
			previous[id] = value
		}
	}
}

// crabBuild is Crabs.Hunter.js build (:46-67).
func (s *shared) crabBuild(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureCrabBases()
	if _, ok := s.crabState.bases[event.ObjectID]; !ok {
		return false
	}
	p := event.Player
	if crabStateOf(s.crabStates(p), event.ObjectID) != nil {
		if attrInt(crabStateOf(s.crabStates(p), event.ObjectID)["value"]) > 0 {
			return true
		}
	}
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(p, obj) || !requireLevel(p, 10, game.SkillConstruction) {
		return true
	}
	hammerID := 0
	if s.tablesOK() && len(s.tables.HammerIDs) > 0 {
		hammerID = s.tables.HammerIDs[0]
	}
	sawID := s.resolveItemIDD("SAW")
	nails := -1
	for _, key := range []string{"BRONZE_NAILS", "IRON_NAILS", "STEEL_NAILS", "BLACK_NAILS", "MITHRIL_NAILS", "ADAMANTITE_NAILS", "RUNE_NAILS"} {
		if id := s.resolveItemIDD(key); id > 0 && p.Inventory().GetAmount(id) >= 2 {
			nails = id
			break
		}
	}
	if nails <= 0 || !s.hasTool(p, sawID) || !s.hasTool(p, hammerID) {
		p.SendMessage("You need a saw, hammer, plank, bucket and two nails.")
		return true
	}
	id := event.ObjectID
	s.begin(p, 4, animSmall, func() {
		states := s.crabStates(p)
		if state := crabStateOf(states, id); state != nil && attrInt(state["value"]) > 0 {
			return
		}
		if !requireLevel(p, 10, game.SkillConstruction) || !s.hasTool(p, sawID) || !s.hasTool(p, hammerID) {
			return
		}
		if !s.exchange(p, []itemAmount{
			{ID: s.resolveItemIDD("PLANK"), Amount: 1},
			{ID: s.resolveItemIDD("BUCKET"), Amount: 1},
			{ID: nails, Amount: 2},
		}, nil, true) {
			return
		}
		states[itoa(id)] = map[string]any{"value": 1}
		s.crabSync(p)
		p.Skills().AddExperience(game.SkillConstruction, 30)
	}, nil)
	return true
}

// crabBait is Crabs.Hunter.js bait (:69-82).
func (s *shared) crabBait(p *game.Player, obj *game.GameObject) bool {
	def := s.crabSpeciesOf(obj)
	if def == nil {
		return false
	}
	if p == nil || obj == nil {
		return true
	}
	states := s.crabStates(p)
	state := crabStateOf(states, obj.ID())
	if state == nil || attrInt(state["value"]) != 1 || !s.nearbyObject(p, obj) || !requireLevel(p, def.level, game.SkillHunter) {
		return true
	}
	if s.crabBuilt(p) {
		p.SendMessage("You have already baited your maximum number of crab traps.")
		return true
	}
	s.begin(p, 1, animSmall, func() {
		if attrInt(state["value"]) != 1 || s.crabBuilt(p) || !requireLevel(p, def.level, game.SkillHunter) ||
			!s.exchange(p, []itemAmount{{ID: def.bait, Amount: 1}}, nil, true) {
			return
		}
		state["value"] = 2
		s.ensureCrabState()
		s.crabState.active[obj.ID()] = &crabRun{player: p, object: obj, def: def, due: s.tick + int64(def.ticks), state: state}
		s.players[p] = true
		s.crabSync(p)
	}, nil)
	return true
}

// crabBaitHandler adapts bait to the object handler shape.
func (s *shared) crabBaitHandler(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.crabBait(event.Player, asGameObject(event.Object))
}

// crabEmpty is Crabs.Hunter.js empty (:84-101).
func (s *shared) crabEmpty(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	def := s.crabSpeciesOf(asGameObject(event.Object))
	if def == nil {
		return false
	}
	p := event.Player
	obj := asGameObject(event.Object)
	states := s.crabStates(p)
	state := crabStateOf(states, event.ObjectID)
	if state == nil || obj == nil || !s.nearbyObject(p, obj) {
		return true
	}
	value := attrInt(state["value"])
	if value == 2 {
		state["value"] = 1
		s.ensureCrabState()
		delete(s.crabState.active, event.ObjectID)
		s.crabSync(p)
		return true
	}
	if value < 3 {
		return true
	}
	caughtID := def.items[0]
	if value-3 < len(def.items) {
		caughtID = def.items[value-3]
	}
	s.begin(p, 1, animTake, func() {
		if attrInt(state["value"]) < 3 || !requireLevel(p, def.level, game.SkillHunter) ||
			!s.exchange(p, nil, []itemAmount{{ID: caughtID, Amount: 1}}, true) {
			return
		}
		state["value"] = 1
		s.ensureCrabState()
		delete(s.crabState.active, event.ObjectID)
		s.crabSync(p)
		s.xp(p, def.xp, "crab", def.npc, nil)
		s.begin(p, 2, animSmall, func() { s.crabBait(p, obj) }, nil)
	}, nil)
	return true
}

// crabUse is Crabs.Hunter.js use (:103-107), the item-on-
// object step of the runtime objectUse dispatch: bait on the
// trap.
func (s *shared) crabUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	obj := asGameObject(event.Object)
	def := s.crabSpeciesOf(obj)
	if def == nil {
		return false
	}
	if event.ItemID != def.bait {
		return false
	}
	s.crabBait(event.Player, obj)
	return true
}

// crabCut is Crabs.Hunter.js cut (:109-121), the item-on-item
// step of the runtime itemUse dispatch: crabs into meat or
// paste.
func (s *shared) crabCut(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	pair := []int{event.UsedItemID, event.UsedWithItemID}
	redID := s.resolveItemIDD("RED_CRAB_2")
	blueID := s.resolveItemIDD("BLUE_CRAB")
	var rainbowID int
	for _, key := range []string{"RAINBOW_CRAB", "RAINBOW_CRAB_4", "RAINBOW_CRAB_7"} {
		if id := s.resolveItemIDD(key); id > 0 && (pair[0] == id || pair[1] == id) {
			rainbowID = id
		}
	}
	red := pair[0] == redID || pair[1] == redID
	blue := pair[0] == blueID || pair[1] == blueID
	if !red && !blue && rainbowID <= 0 {
		return false
	}
	knifeID := 0
	if s.tablesOK() && len(s.tables.KnifeIDs) > 0 {
		knifeID = s.tables.KnifeIDs[0]
	}
	knife := pair[0] == knifeID || pair[1] == knifeID
	pestle := pair[0] == s.resolveItemIDD("PESTLE_AND_MORTAR") || pair[1] == s.resolveItemIDD("PESTLE_AND_MORTAR")
	if !knife && !pestle {
		return false
	}
	var input, output int
	switch {
	case red:
		input = redID
		if knife {
			output = s.resolveItemIDD("RAW_RED_CRAB_MEAT")
		} else {
			output = s.resolveItemIDD("CRAB_PASTE")
		}
	case blue:
		input = blueID
		if knife {
			output = s.resolveItemIDD("RAW_BLUE_CRAB_MEAT")
		} else {
			output = s.resolveItemIDD("CRAB_PASTE")
		}
	default:
		input = rainbowID
		if knife {
			output = s.resolveItemIDD("RAW_RAINBOW_CRAB_MEAT")
		} else {
			output = s.resolveItemIDD("RAINBOW_CRAB_PASTE")
		}
	}
	s.exchange(event.Player, []itemAmount{{ID: input, Amount: 1}}, []itemAmount{{ID: output, Amount: 1}}, true)
	return true
}

// cleanupCrabs is Crabs.Hunter.js cleanup (:123-127).
func (s *shared) cleanupCrabs(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureCrabState()
	for id, run := range s.crabState.active {
		if run.player == p {
			run.state["value"] = 1
			delete(s.crabState.active, id)
		}
	}
	for _, raw := range s.crabStates(p) {
		if state, ok := raw.(map[string]any); ok && attrInt(state["value"]) >= 2 {
			state["value"] = 1
		}
	}
	s.crabSync(p)
}

// processCrabs is Crabs.Hunter.js process (:129-139).
func (s *shared) processCrabs() {
	s.ensureCrabState()
	for id, run := range s.crabState.active {
		if !active(run.player) || !s.nearbyObject(run.player, run.object, 48) {
			run.state["value"] = 1
			delete(s.crabState.active, id)
			s.crabSync(run.player)
		} else if attrInt(run.state["value"]) == 2 && s.tick >= run.due {
			run.state["value"] = 3 + roll(0, len(run.def.items)-1)
			s.crabSync(run.player)
		}
	}
}

// crabLogin is Crabs.Hunter.js login (:30): a forced sync.
func (s *shared) crabLogin(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureCrabBases()
	s.ensureCrabState()
	s.crabState.rendered[p] = map[int]int{}
	s.crabSync(p)
}

// registerCrabs wires the Crabs hooks (Hunter.plugin.js:94-96):
// Build-trap on "Hole", Bait on "Crab trap (empty)", Empty on
// the baited/full traps. use/cut ride the runtime dispatch
// (crabUse / crabCut).
func (s *shared) registerCrabs(api *plugins.Api) {
	s.ensureCrabState()
	s.ensureCrabBases()
	api.OnObjectInteractionNamed("Hole", map[string]plugins.ObjectInteractionHandler{
		"Build-trap": s.crabBuild,
	})
	api.OnObjectInteractionNamed("Crab trap (empty)", map[string]plugins.ObjectInteractionHandler{
		"Bait": s.crabBaitHandler,
	})
	for _, name := range []string{"Crab trap (baited)", "Crab trap (full)"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Empty": s.crabEmpty,
		})
	}
}
