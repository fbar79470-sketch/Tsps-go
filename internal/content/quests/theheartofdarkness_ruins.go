package quests

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tapoyauik's route, the icon puzzle and the quest
// Amoxliatl (hod/Ruins.TheHeartOfDarkness.js). State
// persists packed in "the-heart-of-darkness:ruins"
// (statue order, intact statue, repaired/lever bits,
// touches, shortcut/stepping/met-Itzla flags). The
// Amoxliatl fight itself is the amoxliatl:quest-fight
// event; unanswered, it fails closed at the door.

const (
	hodRuinsStateAttr = "the-heart-of-darkness:ruins"

	hodRuinsPickaxeItem = 1265
	hodRuinsBarrelLoc   = 54517
	hodRuinsRocksLoc    = 54501
	hodRuinsDoorLoc     = 55355
	hodRuinsChainLoc    = 55375
	hodRuinsChainTopLoc = 54527
	hodRuinsTrapUrnLoc  = 55360

	hodVulcanNPC         = 13726
	hodVulcanActorNPC    = 13727
	hodFrostNaguaActor   = 13728
	hodFrostNaguaNPC     = 13788
	hodFrostCrabNPC      = 13791
	hodAmoxliatlActorNPC = 13686

	hodRVEnter = "initiation-entering-tapoyauik"
	hodRVulcan = "initiation-talking-to-forebearer-vulcan"
	hodRRocks  = "initiation-after-clearing-the-rocks"
	hodRItzla  = "initiation-talking-to-prince-itzla-by-the-frozen-door"
	hodRAgain  = "initiation-talking-to-prince-itzla-again"
	hodROpen   = "initiation-after-opening-the-door"
	hodRBoss   = "heart-of-the-ruins"
	hodRBanish = "heart-of-the-ruins-after-defeating-amoxliatl"
)

var (
	hodRuinsLevers       = []int{55365, 55366, 55367, 55368}
	hodRuinsMurals       = []int{55361, 55362, 55363, 55364}
	hodRuinsUrns         = []int{55356, 55357, 55358, 55359}
	hodRuinsIcons        = []int{29885, 29888, 29887, 29886}
	hodRuinsStatues      = []int{54459, 54465, 54471, 54477}
	hodRuinsElements     = []string{"fire", "water", "air", "earth"}
	hodRuinsStatueVarbit = []int{11124, 11127, 11125, 11126}
	hodRuinsStatueTiles  = [4][3]int{{1605, 9627, 2}, {1608, 9624, 3}, {1608, 9638, 2}, {1605, 9635, 3}}
	hodRuinsPlatform     = [6][2]int{{1698, 9655}, {1696, 9655}, {1694, 9655}, {1694, 9657}, {1694, 9659}, {1692, 9659}}
	hodRuinsNumbers      = []string{"Zema", "Oma", "Yeya", "Naui"}
	hodRuinsCrabTiles    = [6][2]int{{1718, 9607}, {1708, 9610}, {1709, 9604}, {1722, 9611}, {1707, 9604}, {1716, 9616}}
	hodRuinsNaguas       = []int{13787, hodFrostNaguaNPC}
)

// Trap locs: [id, x, y, z, face]. Spears then floor traps.
var hodRuinsTraps = func() [][5]int {
	var traps [][5]int
	for _, x := range []int{1682, 1684, 1686, 1688, 1690} {
		for _, y := range []int{9602, 9604} {
			traps = append(traps, [5]int{54503, x, y, 2, 1})
		}
	}
	for _, trap := range [][4]int{
		{1714, 9615, 1, 0}, {1712, 9615, 1, 1}, {1713, 9615, 1, 0}, {1714, 9614, 1, 2},
		{1712, 9614, 1, 1}, {1713, 9614, 1, 0}, {1714, 9616, 1, 3}, {1712, 9616, 1, 3},
		{1713, 9616, 1, 0}, {1720, 9615, 1, 0}, {1721, 9615, 1, 1}, {1720, 9616, 1, 0},
		{1721, 9616, 1, 1}, {1711, 9656, 1, 1}, {1711, 9657, 1, 3}, {1712, 9656, 1, 3},
		{1712, 9657, 1, 0}, {1669, 9654, 0, 0}, {1670, 9654, 0, 0}, {1669, 9655, 0, 3},
		{1670, 9655, 0, 1},
	} {
		traps = append(traps, [5]int{54504, trap[0], trap[1], trap[2], trap[3]})
	}
	return traps
}()

type hodRuinsState struct {
	order    [4]int
	intact   int
	repaired int
	levers   int
	touches  []int
	shortcut int
	stepping int
	metItzla int
}

type hodRuinsCast struct {
	itzla    *game.NPC
	vulcan   *game.NPC
	acolytes []*game.NPC
	naguas   []*game.NPC
	cultists []*game.NPC
	traps    []*game.GameObject
	tick     int
}

type hodRuins struct {
	h        *heartOfDarkness
	casts    map[*game.Player]*hodRuinsCast
	hostiles map[*game.Player][]*game.NPC
	mining   map[*game.Player]bool
}

func newHodRuins(h *heartOfDarkness) *hodRuins {
	return &hodRuins{h: h, casts: map[*game.Player]*hodRuinsCast{},
		hostiles: map[*game.Player][]*game.NPC{}, mining: map[*game.Player]bool{}}
}

func (r *hodRuins) reset(p *game.Player) { p.SetAttribute(hodRuinsStateAttr, "") }

func (r *hodRuins) state(p *game.Player) hodRuinsState {
	raw, _ := p.GetAttribute(hodRuinsStateAttr).(string)
	parts := strings.Split(raw, ",")
	if len(parts) >= 10 {
		values := make([]int, 0, len(parts))
		ok := true
		for _, part := range parts {
			v, err := strconv.Atoi(part)
			if err != nil {
				ok = false
				break
			}
			values = append(values, v)
		}
		if ok {
			return hodRuinsState{
				order: [4]int{values[0], values[1], values[2], values[3]}, intact: values[4],
				repaired: values[5], levers: values[6], shortcut: values[7], stepping: values[8],
				metItzla: values[9], touches: values[10:],
			}
		}
	}
	order := hodShuffle([]int{0, 1, 2, 3})
	state := hodRuinsState{
		order: [4]int{order[0], order[1], order[2], order[3]}, intact: p81RandInt(4),
	}
	r.save(p, state)
	return state
}

func (r *hodRuins) save(p *game.Player, s hodRuinsState) {
	values := []int{s.order[0], s.order[1], s.order[2], s.order[3], s.intact, s.repaired,
		s.levers, s.shortcut, s.stepping, s.metItzla}
	values = append(values, s.touches...)
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.Itoa(v)
	}
	p.SetAttribute(hodRuinsStateAttr, strings.Join(parts, ","))
}

func (r *hodRuins) change(p *game.Player, mutate func(*hodRuinsState)) {
	state := r.state(p)
	mutate(&state)
	r.save(p, state)
	r.syncVarbits(p)
}

func (r *hodRuins) allRepaired(p *game.Player) bool {
	data := r.state(p)
	return data.repaired|(1<<data.intact) == 15
}

func (r *hodRuins) syncVarbits(p *game.Player) {
	if r.h.stage(p) < hodStageRuins {
		return
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	data := r.state(p)
	for i := range hodRuinsLevers {
		sender.SendVarbit(11136+i, (data.levers>>i)&1)
	}
	for i := range hodRuinsStatues {
		value := 0
		switch {
		case r.h.stage(p) >= hodStageDoorOpen:
			value = 3
		case r.allRepaired(p):
			value = 2
		case data.repaired&(1<<i) != 0 || data.intact == i:
			value = 1
		}
		sender.SendVarbit(hodRuinsStatueVarbit[i], value)
	}
	sender.SendVarbit(11174, data.shortcut)
	sender.SendVarbit(11181, data.stepping)
}

func (r *hodRuins) box(p *game.Player, text string, items []int) {
	r.h.playSelect(p, hodItzlaNPC, hodRAgain, nil,
		func([]definition.DialogueStep) []definition.DialogueStep {
			return []definition.DialogueStep{
				{Type: "message", Text: text, HasText: true, ID: "hod-ruins-box"},
			}
		})
	p.SetAttribute("the-heart-of-darkness:ruins-box", items)
}

func (r *hodRuins) enter(p *game.Player) {
	if r.h.stage(p) < hodStageBelow || r.h.stage(p) >= hodStageBanished {
		return
	}
	p81Move(p, game.Location{X: 1693, Y: 9633, Z: 2})
	r.openRuins(p)
	if r.h.stage(p) == hodStageBelow {
		r.h.advance(p, hodStageRuins)
		r.h.play(p, hodItzlaNPC, hodRVEnter, nil)
	}
}

func (r *hodRuins) openRuins(p *game.Player) *Scene {
	cast := &hodRuinsCast{}
	r.casts[p] = cast
	var bounds []SceneBounds
	for z := 0; z <= 2; z++ {
		bounds = append(bounds, SceneBounds{MinX: 1595, MaxX: 1730, MinY: 9595, MaxY: 9670, Z: z})
	}
	scene := r.h.scenes.Open(p, "ruins", bounds, SceneRules{
		Multi:       true,
		CanTeleport: func() bool { return true },
		NpcAggression: func(player *game.Player, npc *game.NPC) bool {
			if npc == nil {
				return false
			}
			for _, id := range append(append([]int{}, hodRuinsNaguas...), hodFrostCrabNPC) {
				if npc.ContentID() == id {
					return true
				}
			}
			return false
		},
		Process: func(actor game.AreaActor) { r.processTraps(p, cast, actor) },
	}, OpenOptions{})
	if r.h.stage(p) < hodStageMined {
		r.h.scenes.Loc(scene, SceneLoc{ID: hodRuinsRocksLoc, Tile: hodTile(1689, 9633, 2)}, nil)
		r.h.scenes.Actor(scene, hodVulcanNPC, hodTile(1690, 9633, 2), nil)
		r.h.scenes.Actor(scene, hodItzlaRobedNPC, hodTile(1694, 9633, 2), nil)
		return scene
	}
	for i, tile := range hodRuinsStatueTiles {
		r.h.scenes.Loc(scene, SceneLoc{ID: hodRuinsStatues[i],
			Tile: hodTile(tile[0], tile[1], 0), Type: 11, Face: tile[2]}, nil)
	}
	for _, trap := range hodRuinsTraps {
		cast.traps = append(cast.traps, r.h.scenes.Loc(scene, SceneLoc{
			ID: trap[0], Tile: hodTile(trap[1], trap[2], trap[3]), Face: trap[4]}, nil))
	}
	r.h.scenes.Actor(scene, hodItzlaRobedNPC, hodTile(1606, 9631, 0), nil)
	for _, y := range []int{9614, 9619} {
		r.h.scenes.Actor(scene, hodFrostNaguaNPC, hodTile(1671, y, 2), nil)
	}
	for _, tile := range hodRuinsCrabTiles {
		r.h.scenes.Actor(scene, hodFrostCrabNPC, hodTile(tile[0], tile[1], 1), nil)
	}
	// Copies of the world's unowned naguas near the route.
	if r.h.rt.npcsFunc != nil {
		for _, npc := range r.h.rt.npcsFunc() {
			if npc == nil || npc.Owner() != nil {
				continue
			}
			known := false
			for _, id := range hodRuinsNaguas {
				known = known || npc.ContentID() == id
			}
			loc := npc.Location()
			if known && loc.X >= 1580 && loc.X <= 1740 && loc.Y >= 9553 && loc.Y <= 9713 {
				r.h.scenes.Actor(scene, hodFrostNaguaNPC, hodTile(loc.X, loc.Y, loc.Z), nil)
			}
		}
	}
	return scene
}

func (r *hodRuins) processTraps(p *game.Player, cast *hodRuinsCast, actor game.AreaActor) {
	if actor == nil || r.h.stage(p) < hodStageChasm || len(cast.traps) == 0 {
		return
	}
	player, ok := actor.(*game.Player)
	if !ok || player != p {
		return
	}
	phase := cast.tick % 5
	cast.tick++
	if phase == 0 {
		if sender := p81SenderOf(p); sender != nil {
			here := p.Location()
			for _, trap := range cast.traps {
				if trap == nil {
					continue
				}
				loc := trap.Location()
				if loc.Z == here.Z && absInt(loc.X-here.X) <= 15 && absInt(loc.Y-here.Y) <= 15 {
					sender.SendObjectAnimation(trap.ID(), loc.X, loc.Y, loc.Z,
						trap.Type(), trap.Face(), 11562)
				}
			}
		}
	}
	if phase != 2 {
		return
	}
	here := p.Location()
	for _, trap := range cast.traps {
		if trap != nil && trap.Location() == here {
			if p.GetCombat() != nil {
				p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{
					game.NewHitDamage(6+p81RandInt(7), game.HitMaskRed)})
			}
			game.StunTicks(&p.Mobile, 2, false, false)
			return
		}
	}
}

func (r *hodRuins) resume(p *game.Player) {
	at := p.Location()
	if r.h.stage(p) < hodStageRuins || r.h.stage(p) >= hodStageBanished ||
		at.X < 1595 || at.X > 1730 || at.Y < 9595 || at.Y > 9670 ||
		r.h.scenes.Get(p) != nil {
		return
	}
	if r.h.stage(p) == hodStageMined {
		r.naguaScene(p)
		return
	}
	r.openRuins(p)
}

func (r *hodRuins) selectVariant(p *game.Player, npcID int) string {
	if npcID == hodVulcanNPC && r.h.stage(p) == hodStageRuins {
		return hodRVulcan
	}
	if npcID == hodItzlaNPC && r.h.stage(p) >= hodStageChasm && r.h.stage(p) < hodStageAmoxliatl {
		if r.state(p).metItzla != 0 {
			return hodRAgain
		}
		return hodRItzla
	}
	return ""
}

func (r *hodRuins) answerCondition(p *game.Player, stepID string) *bool { return nil }

func (r *hodRuins) barrel(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != hodRuinsBarrelLoc || r.h.stage(p) < hodStageRuins {
		return false
	}
	event.Handled = true
	switch {
	case p81Has(p, hodRuinsPickaxeItem, 1):
		r.box(p, "You search the barrel, but find nothing of interest.", nil)
	case p81FreeSlots(p) < 1:
		p.SendMessage("You need some free inventory space.")
	default:
		p81Give(p, hodRuinsPickaxeItem, 1)
		r.box(p, "You take a pickaxe from the barrel.", []int{hodRuinsPickaxeItem})
	}
	return true
}

func (r *hodRuins) rocks(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != hodRuinsRocksLoc || r.h.stage(p) != hodStageRuins {
		return false
	}
	event.Handled = true
	if r.mining[p] {
		return true
	}
	request := &mining.BestPickaxeRequest{Player: p}
	r.h.api.EmitCustomEvent("mining:best-pickaxe", request)
	if request.Pickaxe == nil {
		p.SendMessage("You need a pickaxe to mine these rocks.")
		return true
	}
	if p.Skills().MaxLevel(game.SkillMining) < 55 {
		return true
	}
	r.mining[p] = true
	p.PerformAnimation(625, 0)
	r.h.scenes.Later(p, 3, func() {
		delete(r.mining, p)
		if r.h.stage(p) != hodStageRuins || !p.IsRegistered() {
			return
		}
		r.h.advance(p, hodStageMined)
		r.h.stopFollowing(p)
		r.naguaScene(p)
	})
	return true
}

func (r *hodRuins) naguaScene(p *game.Player) {
	r.h.scenes.Fade(p, true)
	r.h.scenes.Hold(p)
	r.h.scenes.Controls(p, true, true)
	r.h.scenes.Later(p, 2, func() {
		scene := r.h.scenes.Open(p, "nagua",
			[]SceneBounds{{MinX: 1660, MaxX: 1710, MinY: 9600, MaxY: 9660, Z: 2}},
			SceneRules{}, OpenOptions{})
		r.h.scenes.Controls(p, true, true)
		p81Move(p, game.Location{X: 1686, Y: 9634, Z: 2})
		cast := &hodRuinsCast{}
		cast.itzla = r.h.scenes.Actor(scene, hodItzlaCultistNPC, hodTile(1686, 9635, 2), nil)
		cast.vulcan = r.h.scenes.Actor(scene, hodVulcanActorNPC, hodTile(1682, 9634, 2), nil)
		cast.acolytes = []*game.NPC{
			r.h.scenes.Actor(scene, 13724, hodTile(1680, 9633, 2), nil),
			r.h.scenes.Actor(scene, 13725, hodTile(1680, 9635, 2), nil),
		}
		r.casts[p] = cast
		r.h.scenes.Camera(p, CameraTile{X: 1687, Y: 9630, Height: 800},
			CameraTile{X: 1681, Y: 9635, Height: 500}, DefaultCameraRates)
		r.h.scenes.Fade(p, false)
		r.h.scenes.Later(scene, 4, func() { r.h.play(p, hodVulcanNPC, hodRRocks, nil) })
	})
}

func (r *hodRuins) handleAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if event.StepID == "hod-ruins-box" {
		event.Handled = true
		items, _ := p.GetAttribute("the-heart-of-darkness:ruins-box").([]int)
		if len(items) > 0 {
			event.Box = &game.NpcDialogueBox{Items: items}
		} else {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
		return
	}
	scene := r.h.scenes.Get(p)
	cast := r.casts[p]
	if scene == nil || cast == nil {
		return
	}
	switch scene.Name {
	case "nagua":
		switch event.StepID {
		case "viWDPg":
			// Camera shake has no Go seam yet.
			event.Handled = true
		case "ncfvjP":
			event.Handled = true
			cast.naguas = []*game.NPC{
				r.h.scenes.Actor(scene, hodFrostNaguaActor, hodTile(1676, 9634, 2), nil),
				r.h.scenes.Actor(scene, hodFrostNaguaActor, hodTile(1680, 9636, 2), nil),
			}
		case "NekRFe":
			event.Handled, event.End = true, true
			r.h.scenes.Hold(p)
			if cast.vulcan != nil {
				cast.vulcan.PerformAnimation(836, 0)
			}
			if cast.itzla != nil {
				cast.itzla.SetLocation(game.Location{X: 1672, Y: 9635, Z: 2})
			}
			for _, npc := range cast.acolytes {
				if npc != nil {
					r.h.scenes.Walk(npc, hodTile(1692, 9633, 2))
				}
			}
			r.h.scenes.Camera(p, CameraTile{X: 1680, Y: 9636, Height: 1000},
				CameraTile{X: 1685, Y: 9640, Height: 1000}, DefaultCameraRates)
			r.h.scenes.Later(scene, 9, func() {
				r.h.advance(p, hodStageChasm)
				r.h.playSelect(p, hodItzlaNPC, hodRRocks, nil, hodAfter("NekRFe"))
			})
		}
	case "amoxliatl-intro":
		switch event.StepID {
		case "3CMDwz":
			event.Handled = true
		case "rWqmdD":
			event.Handled, event.End = true, true
			if cast.itzla != nil {
				cast.itzla.PerformGraphic(111, 0, 0)
				r.h.scenes.RemoveActor(scene, cast.itzla)
			}
			cast.cultists = []*game.NPC{
				r.h.scenes.Actor(scene, hodMetzliActorNPC, hodTile(1368, 4510, 0), nil),
				r.h.scenes.Actor(scene, hodEnniusActorNPC, hodTile(1368, 4512, 0), nil),
				r.h.scenes.Actor(scene, hodFuriaActorNPC, hodTile(1368, 4508, 0), nil),
			}
			r.h.scenes.Camera(p, CameraTile{X: 1363, Y: 4499, Height: 1105},
				CameraTile{X: 1368, Y: 4510, Height: 820}, DefaultCameraRates)
			r.h.scenes.Later(scene, 9, func() {
				r.h.playSelect(p, hodAmoxliatlActorNPC, hodRBoss, nil, hodAfter("rWqmdD"))
			})
		case "66Qnu2":
			event.Handled, event.End = true, true
			for _, npc := range cast.cultists {
				if npc != nil {
					npc.PerformGraphic(111, 0, 0)
					r.h.scenes.RemoveActor(scene, npc)
				}
			}
			r.h.scenes.Later(scene, 6, func() {
				r.h.playSelect(p, hodAmoxliatlActorNPC, hodRBoss, nil, hodAfter("66Qnu2"))
			})
		}
	}
}

func (r *hodRuins) handleLine(event *game.NpcDialogueLineEvent, text string) {
	p := event.Player
	switch text {
	case "Than I shall meet you up ahead. Good luck!", "Then I shall meet you up ahead. Good luck!":
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			if scene := r.h.scenes.Get(p); scene != nil && scene.Name == "nagua" {
				r.h.scenes.End(p, false)
				p81Move(p, game.Location{X: 1686, Y: 9634, Z: 2})
				r.openRuins(p)
			}
		}
	case "There you are! I was starting to worry you'd got lost.":
		previous := event.Before
		event.Before = func() {
			if previous != nil {
				previous()
			}
			r.change(p, func(s *hodRuinsState) { s.metItzla = 1 })
		}
	case "After them? No. You will not be going anywhere...":
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			r.beginFight(p)
		}
	}
}

func hodIndexOf(ids []int, id int) int {
	for i, candidate := range ids {
		if candidate == id {
			return i
		}
	}
	return -1
}

func (r *hodRuins) lever(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	index := hodIndexOf(hodRuinsLevers, event.ObjectID)
	if index < 0 || r.h.stage(p) < hodStageChasm || r.h.stage(p) >= hodStageBanished {
		return false
	}
	event.Handled = true
	p.PerformAnimation(798, 0)
	bits := r.state(p).levers | (1 << index)
	r.change(p, func(s *hodRuinsState) { s.levers = bits })
	if bits == 15 {
		r.h.advance(p, hodStageLevers)
		r.box(p, "You pull the lever and a rumbling sound echoes through the cavern...", nil)
	} else {
		r.box(p, "You pull the lever.", nil)
	}
	return true
}

func (r *hodRuins) mural(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	index := hodIndexOf(hodRuinsMurals, event.ObjectID)
	if index < 0 || r.h.stage(p) < hodStageChasm {
		return false
	}
	event.Handled = true
	position := 0
	for i, element := range r.state(p).order {
		if element == index {
			position = i
		}
	}
	r.box(p, "The mural depicts "+hodRuinsElements[index]+". The word '"+
		hodRuinsNumbers[position]+"' is carved into it.", nil)
	return true
}

func (r *hodRuins) urn(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	index := hodIndexOf(hodRuinsUrns, event.ObjectID)
	if (index < 0 && event.ObjectID != hodRuinsTrapUrnLoc) ||
		r.h.stage(p) < hodStageLevers || r.h.stage(p) >= hodStageAmoxliatl {
		return false
	}
	event.Handled = true
	if index < 0 || index == r.state(p).intact {
		if scene := r.h.scenes.Get(p); scene != nil {
			at := p.Location()
			npc := r.h.scenes.Actor(scene, hodFrostNaguaNPC, hodTile(at.X+1, at.Y, at.Z), nil)
			if npc != nil {
				npc.SetSkipDefaultRespawn(true)
				r.hostiles[p] = append(r.hostiles[p], npc)
				if npc.GetCombat() != nil {
					npc.GetCombat().Attack(&p.Mobile)
				}
			}
		}
		return true
	}
	switch {
	case p81Has(p, hodRuinsIcons[index], 1) || r.state(p).repaired&(1<<index) != 0:
		r.box(p, "You search the urn, but find nothing of interest.", nil)
	case p81FreeSlots(p) < 1:
		p.SendMessage("You need some free inventory space.")
	default:
		p81Give(p, hodRuinsIcons[index], 1)
		r.box(p, "You search the urn and find an icon.", []int{hodRuinsIcons[index]})
	}
	return true
}

func hodStatueIndex(id int) int {
	for i, base := range hodRuinsStatues {
		if id >= base && id <= base+5 {
			return i
		}
	}
	return -1
}

func (r *hodRuins) placeIcon(p *game.Player, index, itemID int) bool {
	if index < 0 || hodRuinsIcons[index] != itemID || r.h.stage(p) != hodStageLevers ||
		!p81Has(p, itemID, 1) {
		return false
	}
	if r.state(p).intact == index || r.state(p).repaired&(1<<index) != 0 {
		return false
	}
	p81Delete(p, itemID, 1)
	r.change(p, func(s *hodRuinsState) { s.repaired |= 1 << index })
	r.box(p, "You place the icon on the statue.", []int{itemID})
	return true
}

func (r *hodRuins) itemOnStatue(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if r.placeIcon(event.Player, hodStatueIndex(event.ObjectID), event.ItemID) {
		event.Handled = true
	}
}

func (r *hodRuins) statue(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	index := hodStatueIndex(event.ObjectID)
	if index < 0 || r.h.stage(p) < hodStageLevers || r.h.stage(p) >= hodStageAmoxliatl {
		return false
	}
	event.Handled = true
	data := r.state(p)
	if !r.allRepaired(p) {
		if data.repaired&(1<<index) == 0 && data.intact != index && p81Has(p, hodRuinsIcons[index], 1) {
			r.h.api.SendMultiChatboxPrompt(p, "Place an icon on the statue?",
				"Yes.", plugins.PromptCallback(func(player *game.Player, _ int, _ string) {
					r.placeIcon(player, index, hodRuinsIcons[index])
				}),
				"No.", plugins.PromptCallback(func(player *game.Player, _ int, _ string) {
					if sender := p81SenderOf(player); sender != nil {
						sender.SendInterfaceRemoval()
					}
				}))
		} else {
			article := "a " + hodRuinsElements[index]
			if index == 1 {
				article = "a water"
			}
			holding := "It looks like it's meant to be holding something."
			if data.intact == index || data.repaired&(1<<index) != 0 {
				holding = "It's holding some sort of icon."
			}
			r.box(p, "The statue has "+article+" symbol at the base. "+holding, nil)
		}
		return true
	}
	if r.h.stage(p) >= hodStageDoorOpen {
		return true
	}
	touches := append(append([]int{}, data.touches...), index)
	r.change(p, func(s *hodRuinsState) { s.touches = touches })
	if len(touches) < 4 {
		return true
	}
	r.change(p, func(s *hodRuinsState) { s.touches = nil })
	for i, touch := range touches {
		if touch != data.order[i] {
			if p.GetCombat() != nil {
				p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{
					game.NewHitDamage(10, game.HitMaskRed)})
			}
			return true
		}
	}
	r.h.advance(p, 66)
	r.h.advance(p, hodStageDoorOpen)
	r.cleanupHostiles(p)
	r.h.play(p, hodItzlaNPC, hodROpen, nil)
	return true
}

func (r *hodRuins) platformRoute(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil ||
		(event.ObjectID != 54538 && event.ObjectID != 54539) ||
		r.h.stage(event.Player) < hodStageChasm {
		return
	}
	if scene := r.h.scenes.Get(event.Player); scene == nil || scene.Name != "ruins" {
		return
	}
	if event.Object == nil {
		return
	}
	at := event.Object.Location()
	index := -1
	for i, tile := range hodRuinsPlatform {
		if tile[0] == at.X && tile[1] == at.Y {
			index = i
		}
	}
	if index < 0 || at.Z != 1 {
		return
	}
	var best *[2]int
	bestDistance := 1 << 30
	for _, neighbour := range []int{index - 1, index + 1} {
		if neighbour < 0 || neighbour >= len(hodRuinsPlatform) {
			continue
		}
		tile := hodRuinsPlatform[neighbour]
		distance := absInt(tile[0]-event.SourceLocation.X) + absInt(tile[1]-event.SourceLocation.Y)
		if distance < bestDistance {
			bestDistance = distance
			copy := tile
			best = &copy
		}
	}
	if best != nil {
		destination := game.Location{X: best[0], Y: best[1], Z: 1}
		event.Destination = &destination
	}
}

// Obstacles approximate ObstacleRunner with an animation
// and a delayed move; there is no Go runner for quests.
func (r *hodRuins) obstacle(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if r.h.stage(p) < hodStageChasm || event.Object == nil {
		return false
	}
	at := event.Object.Location()
	anim, delay := 827, 1
	var destination *game.Location
	switch event.ObjectID {
	case 54531: // high ledge
		destination = &game.Location{X: 1704, Y: 9607, Z: 1}
	case 54541: // low ledge
		destination = &game.Location{X: 1683, Y: 9659, Z: 0}
	case 54533, 54534: // icy ledges
		anim, delay = 753, 10
		y := 9632
		if p.Location().Y < 9636 {
			y = 9642
		}
		destination = &game.Location{X: 1714, Y: y, Z: 1}
	case 54538, 54539: // platform ledge / platform
		anim, delay = 741, 2
		stepping := 0
		if event.ObjectID == 54539 {
			stepping = 1
		}
		r.change(p, func(s *hodRuinsState) { s.stepping = stepping })
		destination = &game.Location{X: at.X, Y: at.Y, Z: 1}
	case hodRuinsChainLoc, hodRuinsChainTopLoc:
		anim = 828
		pull := event.ObjectID == hodRuinsChainLoc && r.state(p).shortcut == 0
		r.change(p, func(s *hodRuinsState) { s.shortcut = 1 })
		if !pull {
			delay = 2
			z := 0
			if p.Location().Z == 0 {
				z = 2
			}
			destination = &game.Location{X: 1670, Y: 9632, Z: z}
		}
	default:
		return false
	}
	event.Handled = true
	p.PerformAnimation(anim, 0)
	if destination != nil {
		dest := *destination
		r.h.scenes.Later(p, delay, func() { p81Move(p, dest) })
	}
	return true
}

func (r *hodRuins) frozenDoor(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != hodRuinsDoorLoc || r.h.stage(p) < hodStageLevers ||
		r.h.stage(p) >= hodStageBanished {
		return false
	}
	event.Handled = true
	switch {
	case r.h.stage(p) < hodStageDoorOpen:
		r.box(p, "The door seems to be frozen shut. There must be some way to open it.", nil)
	case r.h.stage(p) >= hodStageFight:
		r.beginFight(p)
	default:
		r.h.scenes.Fade(p, true)
		r.h.scenes.Controls(p, true, true)
		r.h.scenes.Hold(p)
		r.h.scenes.Later(p, 2, func() {
			r.h.advance(p, hodStageAmoxliatl)
			scene := r.h.scenes.Open(p, "amoxliatl-intro",
				[]SceneBounds{{MinX: 1344, MaxX: 1407, MinY: 4480, MaxY: 4543, Z: 0}},
				SceneRules{}, OpenOptions{})
			r.h.scenes.Controls(p, true, true)
			p81Move(p, game.Location{X: 1375, Y: 4510, Z: 0})
			cast := &hodRuinsCast{}
			r.h.scenes.Actor(scene, hodAmoxliatlActorNPC, hodTile(1362, 4510, 0), nil)
			cast.itzla = r.h.scenes.Actor(scene, hodItzlaCultistNPC, hodTile(1374, 4511, 0), nil)
			r.casts[p] = cast
			r.h.scenes.Camera(p, CameraTile{X: 1363, Y: 4499, Height: 1105},
				CameraTile{X: 1366, Y: 4513, Height: 820}, DefaultCameraRates)
			r.h.scenes.Fade(p, false)
			r.h.scenes.Later(scene, 10, func() { r.h.play(p, hodAmoxliatlActorNPC, hodRBoss, nil) })
		})
	}
	return true
}

func (r *hodRuins) beginFight(p *game.Player) {
	if r.h.stage(p) != hodStageAmoxliatl && r.h.stage(p) != hodStageFight {
		return
	}
	request := map[string]any{"player": p, "handled": false}
	r.h.scenes.End(p, false)
	r.h.advance(p, hodStageFight)
	r.h.api.EmitCustomEvent("amoxliatl:quest-fight", request)
	if handled, _ := request["handled"].(bool); !handled {
		p81Move(p, game.Location{X: 1602, Y: 9631, Z: 0})
		p.SendMessage("The guardian is unavailable. Please try again.")
	}
}

func hodEventPlayer(payload any) *game.Player {
	switch event := payload.(type) {
	case map[string]any:
		player, _ := event["player"].(*game.Player)
		return player
	case *game.Player:
		return event
	}
	return nil
}

func (r *hodRuins) won(payload any) {
	if p := hodEventPlayer(payload); p != nil && r.h.stage(p) == hodStageFight {
		r.h.advance(p, hodStageBanished)
	}
}

func (r *hodRuins) defeated(payload any) {
	p := hodEventPlayer(payload)
	if p == nil {
		return
	}
	r.won(payload)
	if r.h.stage(p) != hodStageBanished {
		return
	}
	p81Move(p, game.Location{X: 1615, Y: 3211, Z: 0})
	r.h.scenes.Later(p, 1, func() {
		r.h.playSelect(p, hodAmoxliatlActorNPC, hodRBanish, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				var out []definition.DialogueStep
				for _, step := range steps {
					if step.Type != "action" && step.Presentation != "overhead" {
						out = append(out, step)
					}
				}
				return out
			})
	})
}

func (r *hodRuins) cleanupHostiles(p *game.Player) {
	for _, npc := range r.hostiles[p] {
		if npc != nil && npc.IsRegistered() {
			r.h.api.RemoveNpc(npc)
		}
	}
	delete(r.hostiles, p)
}

func (r *hodRuins) logout(p *game.Player) {
	delete(r.mining, p)
	r.cleanupHostiles(p)
	at := p.Location()
	if r.h.stage(p) < hodStageBanished && at.X >= 1344 && at.X <= 1407 &&
		at.Y >= 4480 && at.Y <= 4543 {
		p81Move(p, game.Location{X: 1602, Y: 9631, Z: 0})
	}
}

func (r *hodRuins) register() {
	api := r.h.api
	api.PersistAttribute(hodRuinsStateAttr)
	api.OnObjectInteractionNamed("Barrel", map[string]plugins.ObjectInteractionHandler{
		"Take-pickaxe": r.barrel,
	})
	api.OnObjectInteractionNamed("Rocks", map[string]plugins.ObjectInteractionHandler{
		"Mine": r.rocks,
	})
	api.OnObjectInteractionNamed("Lever", map[string]plugins.ObjectInteractionHandler{
		"Pull": r.lever,
	})
	api.OnObjectInteractionNamed("Markings", map[string]plugins.ObjectInteractionHandler{
		"Inspect": r.mural,
	})
	api.OnObjectInteractionNamed("Urn", map[string]plugins.ObjectInteractionHandler{
		"Search": r.urn,
	})
	api.OnObjectInteractionNamed("Statue", map[string]plugins.ObjectInteractionHandler{
		"Inspect": r.statue, "Touch": r.statue,
	})
	api.OnObjectInteractionNamed("Broken statue", map[string]plugins.ObjectInteractionHandler{
		"Inspect": r.statue,
	})
	api.OnItemOnObject(r.itemOnStatue, nil)
	api.OnObjectInteractionNamed("Ledge", map[string]plugins.ObjectInteractionHandler{
		"Climb-down": r.obstacle, "Jump-to": r.obstacle,
	})
	api.OnObjectInteractionNamed("Icy ledge", map[string]plugins.ObjectInteractionHandler{
		"Slide-along": r.obstacle,
	})
	api.OnObjectRoute(r.platformRoute)
	api.OnObjectInteractionNamed("Frozen platform", map[string]plugins.ObjectInteractionHandler{
		"Jump-to": r.obstacle,
	})
	api.OnObjectInteractionNamed("Chain", map[string]plugins.ObjectInteractionHandler{
		"Pull": r.obstacle, "Climb-up": r.obstacle, "Climb-down": r.obstacle,
	})
	api.OnObjectInteractionNamed("Frozen door", map[string]plugins.ObjectInteractionHandler{
		"Inspect": r.frozenDoor,
	})
	api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
		"Pass-through": r.frozenDoor,
	})
	api.OnCustomEvent("amoxliatl:quest-won", r.won)
	api.OnCustomEvent("amoxliatl:quest-defeated", r.defeated)
}
