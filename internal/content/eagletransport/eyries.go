package eagletransport

import (
	"encoding/json"
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Getting into the three far eyries on foot: each has a
// cave in and a cave out; Feldip's entrance is up a vine
// a garden cane, thatching spar or teasing stick stuck in
// by the young vine guides, climbable after about 40
// minutes ("Those vines should be worth checking on
// now."); Uzer's eagles are behind a boulder 45 Strength
// (boosts count) pushes past, either way. The vine grows
// while the player is logged in, counted in game ticks
// and banked every so often (and at logout), so a server
// restart loses little of it.

const (
	vineBankEveryTicks = 50
	vineGrowingTicks   = 200
	vineTallTicks      = 4000
	vineStageGuided    = 1
	vineStageGrowing   = 2
	vineStageTall      = 3

	boulderStrength = 45
)

var (
	boulderSouth = game.Location{X: 3420, Y: 9563, Z: 0}
	boulderNorth = game.Location{X: 3420, Y: 9567, Z: 0}
	// The boulder's tiles block the passage (NPCs don't
	// block players here), so Push is the way past.
	boulderTiles = [][2]int{{3419, 9564}, {3420, 9564}, {3419, 9565}, {3420, 9565}}
)

const (
	vineGuidedText   = "You stick the %s into the ground beside the young vine."
	vineGrownText    = "Those vines should be worth checking on now."
	vineNotReadyText = "The vine isn't strong enough to climb yet."
	vineAlreadyText  = "The vine is already being guided."
	boulderWeakText  = "You need a Strength level of 45 to push this boulder."
	boulderPushText  = "You push the boulder aside and squeeze past."
)

// --- Caves

func (s *state) caveFor(objectID int, enter bool) *eyrie {
	ids := s.resolveIDs()
	for i := range eyries {
		id := ids.exit[eyries[i].key]
		if enter {
			id = ids.enter[eyries[i].key]
		}
		if id >= 0 && id == objectID {
			return &eyries[i]
		}
	}
	return nil
}

func (s *state) enterCave(event *plugins.ObjectInteractionEvent) bool {
	e := s.caveFor(event.ObjectID, true)
	if e == nil {
		return false
	}
	s.travel(event.Player, e.inside, caveTicks, nil)
	return true
}

func (s *state) exitCave(event *plugins.ObjectInteractionEvent) bool {
	e := s.caveFor(event.ObjectID, false)
	if e == nil {
		return false
	}
	s.travel(event.Player, e.outside, caveTicks, nil)
	return true
}

// --- The Feldip vine
//
// The persisted state is upstream's object: {grown,
// since, notified} — ticks grown before `since` (the
// cycle it was last counted from, null while logged out)
// — plus the in-session sentStage. Numbers read back
// tolerantly (JSON saves return float64).

func attrNumber(value any) (int64, bool) {
	switch n := value.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case json.Number:
		parsed, err := n.Int64()
		return parsed, err == nil
	}
	return 0, false
}

func vineState(p *game.Player) (map[string]any, bool) {
	state, ok := p.GetAttribute(vineAttribute).(map[string]any)
	if !ok {
		return nil, false
	}
	if _, ok := attrNumber(state["grown"]); !ok {
		return nil, false
	}
	return state, true
}

func (s *state) vineTicks(p *game.Player) int64 {
	state, ok := vineState(p)
	if !ok {
		return -1
	}
	grown, _ := attrNumber(state["grown"])
	since, hasSince := attrNumber(state["since"])
	if !hasSince || since == 0 {
		since = s.cycle()
	}
	elapsed := s.cycle() - since
	if elapsed < 0 {
		elapsed = 0
	}
	return grown + elapsed
}

func (s *state) vineStage(p *game.Player) int {
	ticks := s.vineTicks(p)
	switch {
	case ticks < 0:
		return 0
	case ticks >= vineTallTicks:
		return vineStageTall
	case ticks >= vineGrowingTicks:
		return vineStageGrowing
	default:
		return vineStageGuided
	}
}

func (s *state) sendVine(p *game.Player) {
	if id := s.resolveIDs().vineVB; id >= 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(id, s.vineStage(p))
		}
	}
}

// guideVine is an item used on the young vine: stuck in
// to guide its growth (used up). Claimed even before the
// quest is complete, but nothing is consumed then.
func (s *state) guideVine(event *plugins.ItemOnObjectEvent) {
	ids := s.resolveIDs()
	if ids.vine < 0 || event.ObjectID != ids.vine {
		return
	}
	guide := false
	for _, id := range ids.guides {
		if id == event.ItemID {
			guide = true
			break
		}
	}
	if !guide {
		return
	}
	event.Handled = true
	p := event.Player
	if !s.questComplete(p) {
		return
	}
	if _, ok := vineState(p); ok {
		p.SendMessage(vineAlreadyText)
		return
	}
	p.Inventory().DeleteNumber(event.ItemID, 1)
	p.SetAttribute(vineAttribute, map[string]any{
		"grown": int64(0), "since": s.cycle(), "notified": false,
	})
	s.sendVine(p)
	name := p.ItemName(event.ItemID)
	if name == "" {
		name = "stick"
	}
	p.SendMessage(fmt.Sprintf(vineGuidedText, strings.ToLower(name)))
}

func (s *state) climbVine(event *plugins.ObjectInteractionEvent) bool {
	ids := s.resolveIDs()
	if ids.vine < 0 || event.ObjectID != ids.vine {
		return false
	}
	p := event.Player
	if s.vineStage(p) != vineStageTall {
		p.SendMessage(vineNotReadyText)
		return true
	}
	s.travel(p, eyrieByKey("jungle").inside, caveTicks, nil)
	return true
}

// tendVine is the vine's stage on the player's tick: the
// varbit as it changes, and the line once it's tall.
func (s *state) tendVine(p *game.Player) {
	state, ok := vineState(p)
	if !ok || state["notified"] == true {
		return
	}
	if since, hasSince := attrNumber(state["since"]); hasSince &&
		s.cycle()-since >= vineBankEveryTicks {
		banked := map[string]any{
			"grown":    s.vineTicks(p),
			"since":    s.cycle(),
			"notified": state["notified"] == true,
		}
		if sent, ok := state["sentStage"]; ok {
			banked["sentStage"] = sent
		}
		p.SetAttribute(vineAttribute, banked)
		s.tendVine(p)
		return
	}
	stage := s.vineStage(p)
	if sent, ok := attrNumber(state["sentStage"]); ok && int(sent) == stage {
		return
	}
	state["sentStage"] = stage
	p.SetAttribute(vineAttribute, state)
	s.sendVine(p)
	if stage == vineStageTall {
		state["notified"] = true
		p.SetAttribute(vineAttribute, state)
		p.SendMessage(vineGrownText)
	}
}

// vineLogout banks the growth so far; vineLogin counts
// on from now and sends the vine/desert varbits.
func (s *state) vineLogout(p *game.Player) {
	state, ok := vineState(p)
	if !ok {
		return
	}
	p.SetAttribute(vineAttribute, map[string]any{
		"grown":    s.vineTicks(p),
		"since":    nil,
		"notified": state["notified"] == true,
	})
}

func (s *state) vineLogin(p *game.Player) {
	if state, ok := vineState(p); ok {
		grown, _ := attrNumber(state["grown"])
		p.SetAttribute(vineAttribute, map[string]any{
			"grown":    grown,
			"since":    s.cycle(),
			"notified": state["notified"] == true,
		})
	}
	s.sendVine(p)
	if id := s.resolveIDs().desertVB; id >= 0 {
		value := 0
		if p.GetAttribute(desertAttribute) == true {
			value = 1
		}
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(id, value)
		}
	}
}

// --- The Uzer boulder

// pushBoulder: 45 Strength (boosts count) takes the
// player past it, whichever side they're on.
func (s *state) pushBoulder(event *plugins.NpcInteractionEvent) bool {
	ids := s.resolveIDs()
	if ids.boulder < 0 || event.NpcID != ids.boulder {
		return false
	}
	p := event.Player
	if p.Skills().CurrentLevel(game.SkillStrength) < boulderStrength {
		p.SendMessage(boulderWeakText)
		return true
	}
	north := p.Location().Y >= boulderNorth.Y-1
	p.SetAttribute(desertAttribute, true)
	if ids.desertVB >= 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(ids.desertVB, 1)
		}
	}
	p.SendMessage(boulderPushText)
	to := boulderNorth
	if north {
		to = boulderSouth
	}
	s.travel(p, to, 1, nil)
	return true
}

// clipBoulder clips the boulder's tiles at startup.
func (s *state) clipBoulder() {
	if s.regions == nil {
		return
	}
	for _, tile := range boulderTiles {
		s.regions.AddClipping(tile[0], tile[1], 0, game.ClipBlockedTile)
	}
}
