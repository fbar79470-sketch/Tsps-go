package quests

import (
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Sheep Herder (SheepHerder.Quest.js, 627 lines,
// members). The words come from the "Sheep Herder",
// "Councillor Halgrive", "Doctor Orbon" and "Farmer
// Brumty" transcript pages; all four speakers are
// indexed. This plugin selects the variant by stage,
// answers the prose conditions, runs the start hook,
// grants the poisoned sheep feed, sells the protective
// suit through the buy-branch choice, and drives the
// herding loop: prod each coloured sheep into the pen,
// feed it, then burn its bones in the incinerator.
//
// The reward is 3,100 coins and 1,000 Hunter experience
// (the wiki's 3 November 2026 changelog added the
// experience).
//
// Stages (varp 60): 1 needs protective clothing, 2
// disposing the sheep, 3 complete. The per-sheep
// progress (0 loose / 1 penned / 2 bones / 6 burnt) is
// kept in the persisted "quest.sheep_herder.disposal"
// attribute (varp 61 is bit-packed in the reference).
// The coloured sheep are spawned owner-only when the
// player enters the farm zone.
//
// Gaps (no dump/index support, as upstream): the
// enclosure gate/door objects are handled by id
// (166/167); the mourner-outfit and Song of the Elves
// dialogue branches are not selected (Song of the Elves
// is unported, so its started/complete queries stay
// unanswered and the standard branches play).

const (
	shPage           = "Sheep Herder"
	shHalgrivePage   = "Councillor Halgrive"
	shOrbonPage      = "Doctor Orbon"
	shBrumtyPage     = "Farmer Brumty"
	shVarp           = 60
	shStageStarted   = 1
	shStageDisposing = 2
	shStageComplete  = 3
	shFeedItemID     = 279 // ItemIdentifiers.SHEEP_FEED
	shProdItemID     = 278 // ItemIdentifiers.CATTLEPROD
	shJacketItemID   = 284 // ItemIdentifiers.PLAGUE_JACKET
	shTrousersItemID = 285 // ItemIdentifiers.PLAGUE_TROUSERS
	shSuitCost       = 100
	// The wiki's 3 November 2026 changelog added 1,000
	// Hunter experience to the reward.
	shHunterXP          = 1000
	shOrbonNPCID        = 3984 // NpcIdentifiers.DOCTOR_ORBON
	shBrumtyNPCID       = 3985 // NpcIdentifiers.FARMER_BRUMTY
	shIncineratorID     = 165  // ObjectIdentifiers.INCINERATOR
	shSheepDeathAnim    = 5336 // cache sequence: the sheep's collapse
	shHumanFurnaceAnim  = 899  // cache sequence: the player's furnace gesture
	shDisposalAttr      = "quest.sheep_herder.disposal"
	shStartHook         = "quest:sheep-herder:start"
	shLostFeedStepID    = "RZpIEQ"
	shCompleteActionID  = "CTPMIp"
	shDoctorBuyStepID   = "GU1VZY"
	shBonesDespawnTicks = 1_000_000
)

// NpcIdentifiers.COUNCILLOR_HALGRIVE{,_2,_3,_4}.
var shHalgriveNPCIDs = map[int]bool{8765: true, 4578: true, 8802: true, 8803: true}

// Councillor Halgrive and the Sheep Herder page both
// carry the start hand-out.
var shStartFeedStepIDs = map[string]bool{"4mmYvE": true, "7B3NJr": true}

// ObjectIdentifiers.GATE_14/GATE_15.
var shGateObjectIDs = map[int]bool{166: true, 167: true}

type shSheep struct {
	npcID int
	name  string
	bones int
	start game.Location
	pen   game.Location
}

var shSheepList = []shSheep{
	{npcID: 3986, name: "Red Sheep", bones: 280,
		start: game.Location{X: 2605, Y: 3343, Z: 0},
		pen:   game.Location{X: 2596, Y: 3362, Z: 0}},
	{npcID: 3987, name: "Green Sheep", bones: 281,
		start: game.Location{X: 2616, Y: 3348, Z: 0},
		pen:   game.Location{X: 2597, Y: 3363, Z: 0}},
	{npcID: 3988, name: "Blue Sheep", bones: 282,
		start: game.Location{X: 2612, Y: 3371, Z: 0},
		pen:   game.Location{X: 2597, Y: 3360, Z: 0}},
	{npcID: 3989, name: "Yellow Sheep", bones: 283,
		start: game.Location{X: 2583, Y: 3374, Z: 0},
		pen:   game.Location{X: 2596, Y: 3359, Z: 0}},
}

// The sheep standing in the world: the cache's
// multi-NPCs (PLAGUESHEEP_1-4), showing as the Prod
// forms above until Mourning's End Part I's varbits
// 800-803 re-dye them. Shared by every player, so they
// stay put.
var shWorldSheepIDs = map[int]bool{6179: true, 6180: true, 6181: true, 6182: true}

// The four pen tiles, just east of the west gate at
// 2594,3361/3362.
const (
	shPenMinX = 2595
	shPenMaxX = 2598
	shPenMinY = 3358
	shPenMaxY = 3364
)

// The west gate's tiles: a sheep prodded east through
// one goes into the pen.
var shGateTiles = map[game.Location]bool{
	{X: 2594, Y: 3361, Z: 0}: true,
	{X: 2594, Y: 3362, Z: 0}: true,
}

var shFarmZone = plugins.Zone{
	MinX: 2576, MaxX: 2624, MinY: 3336, MaxY: 3380,
	Levels: []int{0},
}

type sheepHerder struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	mu    sync.Mutex
	// sheepByPlayer tracks each player's owner-only
	// sheep by colour index (never persisted).
	sheepByPlayer map[*game.Player]map[int]*game.NPC
}

func shSheepIndexByNPC(npcID int) int {
	for i, sheep := range shSheepList {
		if sheep.npcID == npcID {
			return i
		}
	}
	return -1
}

func shSheepIndexByBones(itemID int) int {
	for i, sheep := range shSheepList {
		if sheep.bones == itemID {
			return i
		}
	}
	return -1
}

func (s *sheepHerder) progress(p *game.Player, index int) int {
	return (p81Attr(p, shDisposalAttr) >> (index * 3)) & 0x7
}

func (s *sheepHerder) setProgress(p *game.Player, index, value int) {
	shift := index * 3
	current := p81Attr(p, shDisposalAttr)
	next := (current &^ (0x7 << shift)) | ((value & 0x7) << shift)
	p.SetAttribute(shDisposalAttr, next)
}

func (s *sheepHerder) allSheepDisposed(p *game.Player) bool {
	for index := range shSheepList {
		if s.progress(p, index) != 6 {
			return false
		}
	}
	return true
}

func shHasSuit(p *game.Player) bool {
	return p81Has(p, shJacketItemID, 1) && p81Has(p, shTrousersItemID, 1)
}

func shWearingSuit(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	return p.Equipment().ItemAt(game.BodySlot).ID() == shJacketItemID &&
		p.Equipment().ItemAt(game.LegSlot).ID() == shTrousersItemID
}

func (s *sheepHerder) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Councillor Halgrive</col>",
			"outside the church near the East Ardougne zoo.",
		}
	}
	lines := []string{
		"<str>Councillor Halgrive asked me to dispose of four diseased sheep.</str>",
		"<str>He gave me poisoned sheep feed.</str>",
		"",
	}
	if stage == shStageStarted {
		lines = append(lines, "I need to buy protective clothing from <col=800000>Doctor Orbon</col> for 100 coins.")
		return lines
	}
	lines = append(lines, "I must equip the plague suit and cattleprod, herd each sheep into the pen, poison it, and burn its bones.")
	for index, sheep := range shSheepList {
		switch s.progress(p, index) {
		case 6:
			lines = append(lines, "<str>"+sheep.name+"'s remains have been incinerated.</str>")
		case 2:
			lines = append(lines, sheep.name+"'s bones must be burned in the <col=800000>incinerator</col>.")
		case 1:
			lines = append(lines, sheep.name+" is in the pen and must be given <col=800000>sheep feed</col>.")
		default:
			lines = append(lines, sheep.name+" must be herded into the enclosure.")
		}
	}
	if stage >= shStageComplete {
		lines = append(lines, "", "<str>I disposed of all four sheep and claimed Halgrive's reward.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>")
	}
	return lines
}

func shReward(p *game.Player, q *Quest, opts CompleteOptions) {
	// The generic 1-coin reward item completes the
	// 3,100 total. forceAdd drops the coins at the
	// reward tile when a full bag has no coin stack,
	// like other quests.
	giveReward(p, coinsItemID, 3099)
	p.Skills().AddExperiences(game.SkillHunter, shHunterXP)
}

// Asks the neighbouring quest whether it owns this
// shared NPC's conversation now.
func (s *sheepHerder) songOfTheElvesStarted(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "song_of_the_elves"}
	s.api.EmitCustomEvent("quest:is-started", request)
	return request.Answered && request.Started
}

func (s *sheepHerder) songOfTheElvesComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "song_of_the_elves"}
	s.api.EmitCustomEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

func (s *sheepHerder) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := s.quest.GetStage(p)
	if shHalgriveNPCIDs[ctx.NpcID] {
		if stage >= shStageComplete {
			// Song of the Elves has its own Halgrive
			// conversation; let it answer first.
			if s.songOfTheElvesStarted(p) {
				return nil
			}
			return p81Variant(shHalgrivePage, "standard-dialogue-after-sheep-herder")
		}
		if stage >= shStageDisposing {
			if s.allSheepDisposed(p) {
				return p81Variant(shPage, "finishing-up-talking-to-councillor-halgrive-after-burning-all-bones")
			}
			// The again branch is the only transcript
			// that restocks lost sheep feed.
			if !p81Has(p, shFeedItemID, 1) {
				return p81Variant(shPage, "starting-out-talking-to-councillor-halgrive-talking-to-councillor-halgrive-again")
			}
			return p81Variant(shPage, "starting-out-talking-to-councillor-halgrive-after-getting-the-gear")
		}
		if stage >= shStageStarted {
			return p81Variant(shPage, "starting-out-talking-to-councillor-halgrive-talking-to-councillor-halgrive-again")
		}
		return p81Variant(shPage, "starting-out-talking-to-councillor-halgrive")
	}
	if ctx.NpcID == shOrbonNPCID {
		if stage >= shStageComplete {
			if s.songOfTheElvesComplete(p) {
				return p81Variant(shOrbonPage, "standard-dialogue-after-song-of-the-elves")
			}
			if s.songOfTheElvesStarted(p) {
				return nil
			}
			return p81Variant(shOrbonPage, "standard-dialogue-before-song-of-the-elves")
		}
		if stage >= shStageDisposing {
			return p81Variant(shPage, "starting-out-talking-to-doctor-orbon-talking-to-doctor-orbon-again")
		}
		if stage >= shStageStarted {
			return p81Variant(shPage, "starting-out-talking-to-doctor-orbon")
		}
		return p81Variant(shOrbonPage, "standard-dialogue-before-song-of-the-elves")
	}
	if ctx.NpcID == shBrumtyNPCID {
		if stage >= shStageComplete {
			return p81Variant(shBrumtyPage, "after-the-completion-of-sheep-herder")
		}
		if stage >= shStageStarted {
			return p81Variant(shPage, "herding-the-sheep-talking-to-farmer-brumty")
		}
		return p81Variant(shPage, "starting-out-talking-to-farmer-brunty")
	}
	return nil
}

func (s *sheepHerder) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	coins := 0
	if p.Inventory() != nil {
		coins = p.Inventory().GetAmount(coinsItemID)
	}
	switch {
	case strings.Contains(value, "lost the sheep feed"):
		return p81Answer(!p81Has(p, shFeedItemID, 1))
	case strings.Contains(value, "still has the sheep feed"):
		return p81Answer(p81Has(p, shFeedItemID, 1))
	case strings.Contains(value, "not 2 free inventory spaces"):
		return p81Answer(coins >= shSuitCost && p81FreeSlots(p) < 2)
	case strings.Contains(value, "2 free inventory spaces"):
		return p81Answer(coins >= shSuitCost && p81FreeSlots(p) >= 2)
	case strings.Contains(value, "doesn't have 100 coins") ||
		strings.Contains(value, "does not have the 100 coins") ||
		strings.Contains(value, "does not have 100 coins"):
		return p81Answer(coins < shSuitCost)
	case strings.Contains(value, "has 100 coins"):
		return p81Answer(coins >= shSuitCost)
	case strings.Contains(value, "does not have the gear"):
		return p81Answer(!shHasSuit(p))
	case strings.Contains(value, "has the gear in their inventory"):
		return p81Answer(shHasSuit(p))
	}
	return nil
}

func (s *sheepHerder) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !shHalgriveNPCIDs[event.NPCID] || event.Hook != shStartHook {
		return
	}
	if s.quest.GetStage(event.Player) < shStageStarted {
		s.quest.SetStage(event.Player, shStageStarted)
	}
}

// Buying the plague suit happens when the "100 coins +
// 2 slots" branch runs.
func (s *sheepHerder) handleDoctorPurchase(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != shOrbonNPCID || event.StepID != shDoctorBuyStepID {
		return
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	if stage < shStageStarted || s.quest.IsComplete(p) {
		return
	}
	if shHasSuit(p) {
		if stage == shStageStarted {
			s.quest.SetStage(p, shStageDisposing)
		}
		return
	}
	var missing []int
	for _, itemID := range []int{shJacketItemID, shTrousersItemID} {
		if !p81Has(p, itemID, 1) {
			missing = append(missing, itemID)
		}
	}
	if p.Inventory() == nil || p.Inventory().GetAmount(coinsItemID) < shSuitCost ||
		p81FreeSlots(p) < len(missing) {
		return
	}
	p81Delete(p, coinsItemID, shSuitCost)
	for _, itemID := range missing {
		p81Give(p, itemID, 1)
	}
	if stage == shStageStarted {
		s.quest.SetStage(p, shStageDisposing)
	}
}

// The start branch's poisoned-feed message and the
// lost-feed top-up; the completion hand-in.
func (s *sheepHerder) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == shCompleteActionID {
		if s.quest.IsComplete(p) || !s.allSheepDisposed(p) {
			return
		}
		if feed := p.Inventory().GetAmount(shFeedItemID); feed > 0 {
			p81Delete(p, shFeedItemID, feed)
		}
		s.clearSheep(p)
		s.quest.Complete(p, CompleteOptions{})
		event.Handled = true
		event.End = true
		return
	}
	if shStartFeedStepIDs[event.StepID] || event.StepID == shLostFeedStepID {
		if !shHalgriveNPCIDs[event.NPCID] {
			return
		}
		if !p81Has(p, shFeedItemID, 1) {
			p81Give(p, shFeedItemID, 1)
		}
	}
}

func (s *sheepHerder) trackedFor(p *game.Player, index int) *game.NPC {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sheepByPlayer[p][index]
}

func (s *sheepHerder) setTracked(p *game.Player, index int, npc *game.NPC) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tracked := s.sheepByPlayer[p]
	if tracked == nil {
		tracked = map[int]*game.NPC{}
		s.sheepByPlayer[p] = tracked
	}
	if npc != nil {
		tracked[index] = npc
	} else {
		delete(tracked, index)
	}
	if len(tracked) == 0 {
		delete(s.sheepByPlayer, p)
	}
}

func (s *sheepHerder) spawnSheep(p *game.Player, index int, inPen bool) {
	sheep := shSheepList[index]
	if existing := s.trackedFor(p, index); existing != nil {
		s.api.RemoveNpc(existing)
	}
	tile := sheep.start
	if inPen {
		tile = sheep.pen
	}
	// The quest's owner-only sheep stand still until
	// prodded. Wandering let a loose colour drift into
	// the pen (or its neighbour's patch) before the
	// player arrived.
	if npc := p81SpawnOwner(s.api, sheep.npcID, tile, p); npc != nil {
		s.setTracked(p, index, npc)
	}
}

// Re-drop a disposed sheep's bones if the ground item
// was lost (logout or the old 300-tick life).
func (s *sheepHerder) ensureBones(p *game.Player, index int) {
	bones := shSheepList[index].bones
	if p81Has(p, bones, 1) {
		return
	}
	manager := s.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	tile := shSheepList[index].pen
	if manager.GetGroundItem(p.Username, bones, tile) != nil {
		return
	}
	// The bones are a quest item; the default 300-tick
	// ground-item life can strand progress.
	ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username,
		tile, bones, 1, nil, false, -1, false, nil)
	ground.SetDespawnDelay(shBonesDespawnTicks)
	manager.Register(ground)
}

func (s *sheepHerder) ensureSheep(p *game.Player) {
	if s.quest.GetStage(p) != shStageDisposing {
		return
	}
	for index := range shSheepList {
		value := s.progress(p, index)
		if value == 2 || value == 6 {
			if existing := s.trackedFor(p, index); existing != nil {
				s.api.RemoveNpc(existing)
				s.setTracked(p, index, nil)
			}
			if value == 2 {
				s.ensureBones(p, index)
			}
			continue
		}
		if s.trackedFor(p, index) == nil {
			s.spawnSheep(p, index, value == 1)
		}
	}
}

func (s *sheepHerder) clearSheep(p *game.Player) {
	s.mu.Lock()
	tracked := s.sheepByPlayer[p]
	delete(s.sheepByPlayer, p)
	s.mu.Unlock()
	for _, npc := range tracked {
		s.api.RemoveNpc(npc)
	}
}

func (s *sheepHerder) isPlayersSheep(p *game.Player, index int, npc *game.NPC) bool {
	tracked := s.trackedFor(p, index)
	return tracked != nil && npc != nil && tracked == npc
}

func shIsWorldSheep(npc *game.NPC) bool {
	// The spawned id, not the transform-resolved
	// content id (upstream npc.getId()).
	return npc != nil && shWorldSheepIDs[npc.ID]
}

func shInPen(location game.Location) bool {
	return location.X >= shPenMinX && location.X <= shPenMaxX &&
		location.Y >= shPenMinY && location.Y <= shPenMaxY
}

func shInFarm(location game.Location) bool {
	return location.X >= shFarmZone.MinX && location.X <= shFarmZone.MaxX &&
		location.Y >= shFarmZone.MinY && location.Y <= shFarmZone.MaxY
}

type shProdStep struct {
	dx, dy   int
	target   game.Location
	entering bool
}

func shSign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// One collision-checked tile for a prod: the way the
// player faces, else a nearby open tile.
func (s *sheepHerder) prodStep(p *game.Player, npc *game.NPC, sheep shSheep) *shProdStep {
	at := npc.Location()
	faceX, faceY := p.Facing.Dx(), p.Facing.Dy()
	// A scripted or stale heading still herds towards
	// the pen.
	if faceX == 0 && faceY == 0 {
		faceX = shSign(sheep.pen.X - at.X)
		faceY = shSign(sheep.pen.Y - at.Y)
	}
	if faceX == 0 && faceY == 0 {
		return nil
	}
	stepTo := func(dx, dy int) *shProdStep {
		target := game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z}
		if !shInFarm(target) {
			return nil
		}
		// The west gate is the pen's only opening: only
		// a step through a gate tile enters the pen. A
		// sheep beside the fence cannot be penned
		// through it.
		fromGate := shGateTiles[game.Location{X: at.X, Y: at.Y, Z: 0}]
		toGate := shGateTiles[game.Location{X: target.X, Y: target.Y, Z: 0}]
		entering := dx > 0 && (fromGate || toGate)
		if !entering {
			if queue := npc.MovementQueue(); queue != nil && !queue.CanWalkTo(target, at) {
				return nil
			}
		}
		return &shProdStep{dx: dx, dy: dy, target: target, entering: entering}
	}
	if primary := stepTo(faceX, faceY); primary != nil {
		return primary
	}
	// Since the 10 September 2025 update, a prod against
	// a corner or wall nudges the sheep to a nearby
	// open tile instead of leaving it immobile (Wiki).
	gateDistance := func(location game.Location) int {
		d1 := shAbsInt(location.X-2594) + shAbsInt(location.Y-3361)
		d2 := shAbsInt(location.X-2594) + shAbsInt(location.Y-3362)
		if d1 < d2 {
			return d1
		}
		return d2
	}
	var candidates []*shProdStep
	for _, delta := range [][2]int{{0, 1}, {1, 1}, {1, 0}, {1, -1}, {0, -1}, {-1, -1}, {-1, 0}, {-1, 1}} {
		if delta[0] == faceX && delta[1] == faceY {
			continue
		}
		if step := stepTo(delta[0], delta[1]); step != nil {
			candidates = append(candidates, step)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return gateDistance(candidates[i].target) < gateDistance(candidates[j].target)
	})
	if len(candidates) == 0 {
		return nil
	}
	return candidates[0]
}

func shAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (s *sheepHerder) penSheep(p *game.Player, index int, npc *game.NPC) {
	s.setProgress(p, index, 1)
	if shIsWorldSheep(npc) {
		// The shared sheep is other players' to herd
		// too: send it back to its start, so one
		// player's penning neither blocks the gate nor
		// pens it for everyone.
		if queue := npc.MovementQueue(); queue != nil {
			queue.Reset(true)
		}
		p81MoveNPC(npc, shSheepList[index].start)
	} else {
		s.api.RemoveNpc(npc)
		s.setTracked(p, index, nil)
	}
	s.spawnSheep(p, index, true)
	p.SendMessage("The sheep obligingly jumps over the gate and into the enclosure!")
}

// Poison a penned sheep: play its collapse, then leave
// the bones where it fell.
func (s *sheepHerder) killSheep(p *game.Player, index int, npc *game.NPC) {
	s.setProgress(p, index, 2)
	s.setTracked(p, index, nil)
	if queue := npc.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	npc.PerformAnimation(shSheepDeathAnim, 0)
	p.SendMessage("The sheep eats the poisoned feed and collapses.")
	// The bones stay where the sheep fell, owner-only
	// like the quest's own sheep. Keep them far longer
	// than the default ground-item life so the colour
	// stays burnable.
	if manager := s.api.GetItemOnGroundManager(); manager != nil {
		ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username,
			npc.Location(), shSheepList[index].bones, 1, nil, false, -1, false, nil)
		ground.SetDespawnDelay(shBonesDespawnTicks)
		manager.Register(ground)
	}
	ticks := 2
	if definition := npc.Definition(); definition != nil {
		if withTicks, ok := definition.(interface{ DeathTicks() int }); ok {
			ticks = withTicks.DeathTicks()
		}
	}
	if ticks < 1 {
		ticks = 1
	}
	scheduleLater(s.rt, ticks, func() {
		if npc.IsRegistered() {
			s.api.RemoveNpc(npc)
		}
	})
}

// Prod a sheep with the cattleprod while wearing the
// suit.
func (s *sheepHerder) handleProd(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	index := shSheepIndexByNPC(event.NpcID)
	if index < 0 {
		return false
	}
	if !strings.EqualFold(p81NpcOptionOf(event), "prod") {
		return false
	}
	p := event.Player
	if !s.isPlayersSheep(p, index, event.NPC) && !shIsWorldSheep(event.NPC) {
		return false
	}
	event.Handled = true
	if s.quest.GetStage(p) != shStageDisposing {
		p.SendMessage("You have no reason to interfere with this sheep.")
		return true
	}
	if !shWearingSuit(p) {
		p.SendMessage("You need to wear the full protective plague suit.")
		return true
	}
	if p.Equipment() == nil || p.Equipment().ItemAt(game.WeaponSlot).ID() != shProdItemID {
		p.SendMessage("You need to equip the cattleprod first.")
		return true
	}
	if s.progress(p, index) != 0 {
		p.SendMessage("This sheep is already in the enclosure.")
		return true
	}
	// A sheep that is already inside the pen (a player
	// or another sheep pushed it through) is penned by
	// the next prod, as reaching the gate is what
	// counts.
	if shInPen(event.NPC.Location()) {
		s.penSheep(p, index, event.NPC)
		return true
	}
	step := s.prodStep(p, event.NPC, shSheepList[index])
	if step == nil {
		p.SendMessage("The sheep has nowhere to go.")
		return true
	}
	if step.entering {
		s.penSheep(p, index, event.NPC)
		return true
	}
	if queue := event.NPC.MovementQueue(); queue != nil {
		queue.AddSteps(step.target)
	}
	return true
}

// Poison the penned sheep and collect its bones.
func (s *sheepHerder) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != shFeedItemID {
		return
	}
	index := shSheepIndexByNPC(event.NpcID)
	if index < 0 || event.Target == nil {
		return
	}
	p := event.Player
	worldSheep := shIsWorldSheep(event.Target)
	if !worldSheep && !s.isPlayersSheep(p, index, event.Target) {
		return
	}
	event.Handled = true
	if worldSheep || s.progress(p, index) != 1 {
		p.SendMessage("The sheep must be safely inside the enclosure first.")
		return
	}
	s.killSheep(p, index, event.Target)
}

// Burn the collected bones in the incinerator.
func (s *sheepHerder) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ObjectID != shIncineratorID {
		return
	}
	index := shSheepIndexByBones(event.ItemID)
	if index < 0 {
		return
	}
	p := event.Player
	event.Handled = true
	if s.progress(p, index) != 2 {
		return
	}
	p81Delete(p, event.ItemID, 1)
	s.setProgress(p, index, 6)
	p.PerformAnimation(shHumanFurnaceAnim, 0)
	p.SendMessage("You put the remains into the furnace.")
	p.SendMessage("The remains burn to dust.")
}

// The enclosure gate refuses entry without the suit.
func (s *sheepHerder) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !shGateObjectIDs[event.ObjectID] {
		return
	}
	p, location := event.Player, event.Location
	entering := p.Location().X <= location.X
	if entering && !shWearingSuit(p) {
		event.Handled = true
		p.SendMessage("You cannot enter without protective clothing.")
		return
	}
	event.Handled = true
	x := location.X - 1
	if entering {
		x = location.X + 1
	}
	p81Move(p, game.Location{X: x, Y: location.Y, Z: location.Z})
}

func (s *sheepHerder) handleZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	s.ensureSheep(event.Player)
}

func (s *sheepHerder) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		s.clearSheep(event.Player)
	}
}

func (s *sheepHerder) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.ensureSheep(event.Player)
	s.rt.refreshQuestList(event.Player, false)
}

func registerSheepHerder(rt *runtime, api *plugins.Api) *sheepHerder {
	s := &sheepHerder{
		rt: rt, api: api,
		sheepByPlayer: map[*game.Player]map[int]*game.NPC{},
	}
	api.PersistAttribute(shDisposalAttr)
	s.quest = rt.registerQuest(api, QuestDef{
		Key:             "sheep_herder",
		Name:            shPage,
		VarpID:          shVarp,
		HasVarp:         true,
		StartedValue:    intPtr(shStageStarted),
		CompletionValue: intPtr(shStageComplete),
		QuestPoints:     4,
		// The completion scroll lists only what
		// xpRewards names, so the experience paid in
		// the reward has to be declared here too.
		XPRewards: []XPReward{
			{SkillID: game.SkillHunter, Amount: shHunterXP, Label: "Hunter"},
		},
		RewardItemID:    intPtr(coinsItemID),
		RewardItemLabel: "3,100 Coins",
		BuildJournal:    s.journal,
		OnReward:        shReward,
	})
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", s.handleDoctorPurchase)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Prod": s.handleProd,
	})
	api.OnItemOnNpc(s.handleItemOnNpc, nil)
	noted := false
	api.OnItemOnObject(s.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(s.handleObject)
	zone := shFarmZone
	api.OnZoneEnter(&zone, s.handleZoneEnter)
	api.OnPlayerLogout(s.handleLogout)
	api.OnPlayerLogin(s.handleLogin)
	return s
}
