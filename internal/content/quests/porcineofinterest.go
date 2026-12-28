package quests

// A Porcine of Interest. Capture 1693 and remaining limits upstream:
// docs/p2p-skilling-parity.md.
//
// Stages 1 started .. 9 complete; the stage varbit 10582 shows the live
// values 5/10/15/20/25/30/30/35/40, and side bits (footcut, inspected
// cart, need rope, stop warning, task offered/accepted) live beside it in
// varp 2748, persisted in "quest.a_porcine_of_interest.bits".
//
// Gaps/deviations from upstream: the Sourhog cave is not a private area
// here (cutscene actors and the boss are owner-only, but the cave tiles
// and the registered dead-Sourhog corpse loc are shared); the sharp-weapon
// check for cutting the foot is name-based (knife/kitchen knife or a
// slash-weapon name, minus the wiki exclusions) because no per-item slash
// bonus accessor reaches quest code; dialogue reset before cutscene beats
// is left to the transcript player.

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	poiPage      = "A Porcine of Interest"
	poiStartHook = "quest:a-porcine-of-interest:start"

	poiSarahNPC       = 501 // South Falador Farm
	poiSpriaNPC       = 10432
	poiSpria2NPC      = 10433
	poiQuestSourhogID = 10436
	poiPigThingNPC    = 10437 // cutscene speaker

	poiNoticeBoardObject   = 40307
	poiStrangeHoleObject   = 40308
	poiStrangeHoleRopeObj  = 40309
	poiCabbageObject       = 40310
	poiPotatoesObject      = 40311
	poiCarrotObject        = 40312
	poiBrokenTreeObject    = 40313
	poiDamagedCartObject   = 40314
	poiDeadSourhogObject   = 40316
	poiSkeletonObject      = 40320
	poiPileOfRopeObject    = 40324
	poiCaveRopeObject      = 40330
	poiBlockageObject      = 40331
	poiDeadSourhogMultiloc = 40349

	poiRopeItem           = 954
	poiReinforcedGoggles  = 24942
	poiSourhogFootItem    = 24944
	poiCoinsItem          = 995
	poiBronzeScimitarItem = 1321
	poiKatanaItem         = 12357
	poiSlayerPointsReward = 30
	poiSlayerXPReward     = 1000
	poiBlockageY          = 9704
	poiSkeletonVariant    = "inside-the-cave-investigating-the-skeleton"
	poiNoteGroup          = 222

	poiVarp             = 2748
	poiVarbitStage      = 10582
	poiVarbitFootcut    = 10583
	poiVarbitCart       = 10584
	poiVarbitNeedRope   = 10585
	poiVarbitStopWarn   = 10587
	poiVarbitTaskOffer  = 10589
	poiVarbitTaskAccept = 10590

	poiStageStarted         = 1
	poiStageTalkedSarah     = 2
	poiStageFoundCave       = 3
	poiStageAttacked        = 4
	poiStageHasGoggles      = 5
	poiStageSourhogDead     = 6
	poiStageHasFoot         = 7
	poiStageBountyCollected = 8
	poiStageComplete        = 9

	poiCorpseAttr   = "a-porcine-of-interest:corpse"
	poiBitsAttr     = "quest.a_porcine_of_interest.bits"
	poiRopeTiedAttr = "quest.porcine.rope-tied"

	poiBitFootcut       = 1
	poiBitInspectedCart = 2
	poiBitNeedRope      = 4
	poiBitStopWarning   = 8
	poiBitTaskOffered   = 16
	poiBitTaskAccepted  = 32
)

var (
	poiSpriaNPCs    = map[int]bool{10432: true, 10433: true, 10434: true}
	poiGnomeGoggles = map[int]bool{9472: true, 18704: true}
	poiQuestObjects = map[int]bool{
		poiNoticeBoardObject: true, poiStrangeHoleObject: true, poiStrangeHoleRopeObj: true,
		poiCabbageObject: true, poiPotatoesObject: true, poiCarrotObject: true,
		poiBrokenTreeObject: true, poiDamagedCartObject: true, poiDeadSourhogObject: true,
		poiSkeletonObject: true, poiPileOfRopeObject: true, poiCaveRopeObject: true,
		poiBlockageObject: true,
	}
	poiMultilocIDs = map[int]int{
		40317: poiDeadSourhogObject, 40318: poiDeadSourhogObject, 40319: poiDeadSourhogObject,
		40348: poiDeadSourhogObject, 40349: poiDeadSourhogObject,
		40341: poiStrangeHoleObject, 40342: poiCabbageObject, 40343: poiPotatoesObject,
		40344: poiCarrotObject, 40345: poiBrokenTreeObject, 40346: poiDamagedCartObject,
		40350: poiSkeletonObject, 40352: poiPileOfRopeObject,
	}
	poiVarbitByBit = map[int]int{
		poiBitFootcut: poiVarbitFootcut, poiBitInspectedCart: poiVarbitCart,
		poiBitNeedRope: poiVarbitNeedRope, poiBitStopWarning: poiVarbitStopWarn,
		poiBitTaskOffered: poiVarbitTaskOffer, poiBitTaskAccepted: poiVarbitTaskAccept,
	}
	poiLiveStage = []int{0, 5, 10, 15, 20, 25, 30, 30, 35, 40}
	poiNoteLines = []string{"", "", "This is what I get for exploring uncharted caves.",
		"Looks like I'm trapped down here - My entry", "rope slipped off and now there's nowhere to go",
		"but deeper. I think I'd be safer just waiting and", "praying for rescue. If anyone finds this, get out",
		"while you can.", "", "", ""}
	poiUnconsciousRender = []int{6280, 6280, -1, -1, -1, -1, -1}
	// Wiki exclusions: these look like slash weapons but do not cut the foot.
	poiExcludedSlashNames = []string{"abyssal whip", "abyssal tentacle", "noxious halberd", "dragon claws"}
	poiSlashNameParts     = []string{"scimitar", "sword", "dagger", "halberd", "spear", "claws", "axe", "katana", "rapier", "hasta", "hastae"}
)

type poiCave struct {
	scene          bool
	pig            *game.NPC
	spria          *game.NPC
	previousRender []int
	hasRender      bool
}

type porcineOfInterestQuest struct {
	rt        *runtime
	api       *plugins.Api
	quest     *Quest
	scenes    *QuestScenes
	boss      map[*game.Player]*game.NPC
	corpse    map[*game.Player]*game.GameObject
	caves     map[*game.Player]*poiCave
	notes     map[*game.Player]bool
	footAct   map[*game.Player]any // "cut" or an item id
	blockDest map[*game.Player]game.Location
}

func (q *porcineOfInterestQuest) bits(p *game.Player) int { return p81Attr(p, poiBitsAttr) }

func (q *porcineOfInterestQuest) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&bit != 0
}

func (q *porcineOfInterestQuest) setBit(p *game.Player, bit int) {
	if q.hasBit(p, bit) {
		return
	}
	p.SetAttribute(poiBitsAttr, q.bits(p)|bit)
	if varbit, ok := poiVarbitByBit[bit]; ok {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(varbit, 1)
		}
	}
}

/** The side bits live in varp 2748 beside the stage varbit; login must resend them. */
func (q *porcineOfInterestQuest) syncBits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for bit, varbit := range poiVarbitByBit {
		value := 0
		if q.hasBit(p, bit) {
			value = 1
		}
		sender.SendVarbit(varbit, value)
	}
}

func (q *porcineOfInterestQuest) advanceStage(p *game.Player, target int) {
	if q.quest.GetStage(p) < target {
		q.quest.SetStage(p, target)
	}
}

func poiWearing(p *game.Player, itemIDs map[int]bool) bool {
	return itemIDs[p.Equipment().ItemAt(game.HeadSlot).ID()]
}

func poiWearingGoggles(p *game.Player) bool {
	return p.Equipment().ItemAt(game.HeadSlot).ID() == poiReinforcedGoggles
}

func poiIsKnife(p *game.Player, itemID int) bool {
	name := strings.ToLower(p.ItemName(itemID))
	return name == "knife" || name == "kitchen knife"
}

func poiIsSlashWeapon(p *game.Player, itemID int) bool {
	name := strings.ToLower(p.ItemName(itemID))
	if name == "" {
		return false
	}
	for _, excluded := range poiExcludedSlashNames {
		if strings.Contains(name, excluded) {
			return false
		}
	}
	for _, part := range poiSlashNameParts {
		if strings.Contains(name, part) {
			return true
		}
	}
	return false
}

func poiIsSharp(p *game.Player, itemID int) bool {
	return poiIsKnife(p, itemID) || poiIsSlashWeapon(p, itemID)
}

func poiHasSharp(p *game.Player) bool {
	for slot := 0; slot < 28; slot++ {
		if id := p.Inventory().ItemAt(slot).ID(); id > 0 && poiIsSharp(p, id) {
			return true
		}
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot).ID()
	return weapon > 0 && poiIsSlashWeapon(p, weapon)
}

func (q *porcineOfInterestQuest) hasSlayerTask(p *game.Player) bool {
	request := &game.SlayerTaskTipEvent{Player: p}
	q.api.EmitCustomEvent("slayer:task-tip", request)
	return request.Line != ""
}

func (q *porcineOfInterestQuest) hasSlayerUnlock(p *game.Player, name string) bool {
	request := &slayer.SlayerUnlockEvent{Player: p, Name: name}
	q.api.EmitCustomEvent("slayer:has-unlock", request)
	return request.Unlocked
}

func poiInCaveZone(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 3130 && loc.X <= 3200 && loc.Y >= 9650 && loc.Y <= 9740
}

func (q *porcineOfInterestQuest) controls(p *game.Player, active bool) {
	p.MovementQueue().SetBlockMovement(active)
	p.GetCombat().SetUntargetable(active)
	if sender := p81SenderOf(p); sender != nil {
		minimap, cutscene := 0, 0
		if active {
			minimap, cutscene = 2, 1
		}
		sender.SendVarbit(6719, minimap)
		sender.SendVarbit(12393, cutscene)
	}
}

func (q *porcineOfInterestQuest) cave(p *game.Player) *poiCave {
	cave := q.caves[p]
	if cave == nil {
		cave = &poiCave{}
		q.caves[p] = cave
	}
	return cave
}

func (q *porcineOfInterestQuest) leaveCave(p *game.Player) {
	cave := q.caves[p]
	delete(q.caves, p)
	delete(q.notes, p)
	if cave != nil {
		q.rt.p81Cancel(cave)
		if cave.pig != nil {
			q.api.RemoveNpc(cave.pig)
		}
		if cave.spria != nil {
			q.api.RemoveNpc(cave.spria)
		}
	}
	q.removeSourhog(p)
	delete(q.corpse, p)
	q.controls(p, false)
	q.scenes.CloseFade(p)
	if cave != nil && cave.hasRender {
		p.SetRenderAnimations(cave.previousRender)
	}
	p.PerformAnimation(-1, 0)
}

func (q *porcineOfInterestQuest) actor(p *game.Player, id, x, y int) *game.NPC {
	return p81SpawnOwner(q.api, id, game.Location{X: x, Y: y, Z: 0}, p)
}

func (q *porcineOfInterestQuest) camera(p *game.Player, move, look *[5]int) {
	if move != nil {
		q.scenes.Camera(p,
			CameraTile{X: move[0], Y: move[1], Height: move[2]},
			CameraTile{X: move[0], Y: move[1], Height: move[2]},
			CameraRates{Rate: move[3], Rate2: move[4]})
	}
	if look != nil {
		// Camera() sends move+look together; a look-only beat reuses the
		// current move tile upstream, approximated by the look tile.
		q.scenes.Camera(p,
			CameraTile{X: look[0], Y: look[1], Height: look[2]},
			CameraTile{X: look[0], Y: look[1], Height: look[2]},
			CameraRates{Rate: look[3], Rate2: look[4]})
	}
}

func (q *porcineOfInterestQuest) continueSkeleton(p *game.Player, after string) {
	q.rt.startTranscriptSelect(p, poiPigThingNPC, poiPage, poiSkeletonVariant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i, step := range steps {
				if step.ID == after {
					return steps[i+1:]
				}
			}
			return steps
		})
}

func (q *porcineOfInterestQuest) showSkeletonNote(p *game.Player) {
	q.notes[p] = true
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterface(poiNoteGroup)
	for index, line := range poiNoteLines {
		sender.SendString(line, (poiNoteGroup<<16)|(index+1))
	}
}

func (q *porcineOfInterestQuest) noteClosed(event *game.InterfaceClosedEvent) {
	p := event.Player
	if event.InterfaceID != poiNoteGroup || !q.notes[p] {
		return
	}
	delete(q.notes, p)
	cave := q.cave(p)
	cave.scene = true
	q.controls(p, true)
	p81Move(p, game.Location{X: 3165, Y: 9676, Z: 0})
	q.camera(p, &[5]int{3168, 9672, 500, 10, 10}, &[5]int{3165, 9676, 50, 232, 232})
	q.rt.p81Later(cave, 1, func() { q.continueSkeleton(p, "K_pMcL") })
}

func (q *porcineOfInterestQuest) pigAppears(p *game.Player) {
	cave := q.cave(p)
	cave.pig = q.actor(p, poiPigThingNPC, 3171, 9676)
	if cave.pig != nil {
		face := game.Location{X: 3165, Y: 9676, Z: 0}
		cave.pig.SetPositionToFace(&face)
	}
	q.rt.p81Later(cave, 1, func() {
		q.camera(p, &[5]int{3162, 9676, 200, 232, 232}, nil)
		q.camera(p, &[5]int{3162, 9676, 400, 1, 2}, nil)
	})
	q.rt.p81Later(cave, 2, func() {
		if cave.pig != nil {
			cave.pig.MovementQueue().AddSteps(game.Location{X: 3167, Y: 9676, Z: 0})
		}
	})
	q.rt.p81Later(cave, 6, func() { q.camera(p, nil, &[5]int{3167, 9676, 100, 1, 1}) })
	q.rt.p81Later(cave, 13, func() {
		p.PerformAnimation(857, 0)
		q.continueSkeleton(p, "eShaqt")
	})
}

func (q *porcineOfInterestQuest) pigAttack(p *game.Player) {
	cave := q.cave(p)
	face := game.Location{X: 3167, Y: 9676, Z: 0}
	p.SetPositionToFace(&face)
	q.camera(p, &[5]int{3166, 9681, 500, 10, 10}, &[5]int{3166, 9676, 100, 10, 10})
	q.rt.p81Later(cave, 1, func() {
		if cave.pig != nil {
			cave.pig.PerformAnimation(8770, 20)
		}
		p.PerformAnimation(4177, 66)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendGraphic(1818, 20, 86, p.Location().X, p.Location().Y, 0)
			sender.SendProjectile(game.Location{X: 3167, Y: 9676, Z: 0},
				game.Location{X: 3165, Y: 9676, Z: 0}, 0, 86, 1817, 43, 45, -1, 77, 16, 64, -1)
			sender.SendSound(2313, 1, 77)
			sender.SendSound(3308, 1, 86)
		}
	})
	q.rt.p81Later(cave, 5, func() { p.PerformAnimation(836, 0) })
	q.rt.p81Later(cave, 7, func() { q.scenes.Fade(p, true) })
	q.rt.p81Later(cave, 15, func() {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendString("Some time passes...", (229<<16)|1)
		}
	})
	q.rt.p81Later(cave, 20, func() {
		if cave.pig != nil {
			q.api.RemoveNpc(cave.pig)
			cave.pig = nil
		}
		p81Move(p, game.Location{X: 3163, Y: 9699, Z: 0})
		p.PerformAnimation(-1, 0)
		cave.previousRender = p.RenderAnimations()
		cave.hasRender = true
		p.SetRenderAnimations(poiUnconsciousRender)
	})
	q.rt.p81Later(cave, 21, func() {
		q.camera(p, &[5]int{3162, 9698, 300, 232, 232}, &[5]int{3163, 9699, 0, 232, 232})
		q.scenes.Fade(p, false)
		q.camera(p, &[5]int{3162, 9698, 700, 1, 1}, nil)
	})
	q.rt.p81Later(cave, 29, func() { q.scenes.Fade(p, true) })
	q.rt.p81Later(cave, 31, func() {
		cave.pig = q.actor(p, poiPigThingNPC, 3169, 9702)
		q.camera(p, &[5]int{3158, 9705, 800, 232, 232}, &[5]int{3166, 9700, 50, 232, 232})
		q.scenes.Fade(p, false)
	})
	q.rt.p81Later(cave, 36, func() {
		if cave.pig != nil {
			cave.pig.MovementQueue().AddSteps(game.Location{X: 3164, Y: 9701, Z: 0})
		}
	})
	q.rt.p81Later(cave, 45, func() {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(694, 1, 0)
		}
	})
	for _, step := range [][3]int{{47, 3165, 9700}, {48, 3165, 9699}, {49, 3165, 9698}, {50, 3165, 9697},
		{51, 3165, 9696}, {52, 3165, 9695}, {54, 3166, 9694}, {55, 3167, 9693}, {56, 3168, 9692},
		{57, 3169, 9691}, {58, 3170, 9690}, {59, 3171, 9689}, {60, 3172, 9689}} {
		step := step
		q.rt.p81Later(cave, step[0], func() {
			if cave.pig != nil {
				cave.pig.MovementQueue().AddSteps(game.Location{X: step[1], Y: step[2], Z: 0})
			}
		})
	}
	q.rt.p81Later(cave, 53, func() {
		q.camera(p, &[5]int{3167, 9693, 375, 232, 232}, &[5]int{3163, 9699, 200, 232, 232})
		q.camera(p, &[5]int{3167, 9693, 900, 5, 10}, &[5]int{3163, 9699, 1, 5, 1})
	})
	q.rt.p81Later(cave, 56, func() { q.continueSkeleton(p, "OnSUD-") })
}

func (q *porcineOfInterestQuest) spriaArrives(p *game.Player) {
	cave := q.cave(p)
	q.rt.p81Later(cave, 2, func() {
		cave.spria = q.actor(p, poiSpria2NPC, 3158, 9710)
		if cave.spria != nil {
			cave.spria.MovementQueue().AddSteps(game.Location{X: 3157, Y: 9705, Z: 0})
		}
	})
	q.rt.p81Later(cave, 3, func() {
		q.camera(p, &[5]int{3159, 9714, 600, 232, 232}, &[5]int{3157, 9705, 50, 232, 232})
	})
	q.rt.p81Later(cave, 8, func() {
		if cave.spria != nil {
			p81MoveNPC(cave.spria, game.Location{X: 3157, Y: 9703, Z: 0})
			cave.spria.PerformAnimation(840, 30)
		}
		q.camera(p, &[5]int{3156, 9694, 800, 232, 232}, &[5]int{3158, 9701, 50, 232, 232})
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2453, 1, 40)
		}
	})
	q.rt.p81Later(cave, 12, func() {
		if cave.spria != nil {
			cave.spria.MovementQueue().AddSteps(game.Location{X: 3158, Y: 9701, Z: 0})
		}
	})
	q.rt.p81Later(cave, 16, func() { q.continueSkeleton(p, "32r40G") })
}

func (q *porcineOfInterestQuest) spriaApproaches(p *game.Player) {
	cave := q.cave(p)
	q.rt.p81Later(cave, 1, func() { q.camera(p, nil, &[5]int{3162, 9699, 50, 2, 1}) })
	q.rt.p81Later(cave, 2, func() {
		if cave.spria != nil {
			cave.spria.MovementQueue().AddSteps(game.Location{X: 3162, Y: 9699, Z: 0})
		}
	})
	q.rt.p81Later(cave, 6, func() { q.continueSkeleton(p, "Rb2zDN") })
}

func (q *porcineOfInterestQuest) wakeInHouse(p *game.Player) {
	cave := q.cave(p)
	q.rt.p81Later(cave, 1, func() {
		if cave.spria != nil {
			cave.spria.PerformAnimation(827, 0)
		}
		q.scenes.Fade(p, true)
	})
	q.rt.p81Later(cave, 4, func() {
		q.advanceStage(p, poiStageAttacked)
		q.leaveCave(p)
		p81Move(p, game.Location{X: 3095, Y: 3267, Z: 0})
		q.scenes.Fade(p, false)
		q.continueSkeleton(p, "EaeUfj")
	})
}

func (q *porcineOfInterestQuest) restoreCorpse(p *game.Player) {
	stage := q.quest.GetStage(p)
	if (stage != poiStageSourhogDead && stage != poiStageHasFoot) || q.corpse[p] != nil {
		return
	}
	loc := game.Location{X: 3162, Y: 9699, Z: 0}
	if saved, ok := p.GetAttribute(poiCorpseAttr).([]any); ok && len(saved) >= 2 {
		loc.X = attrInt(saved[0])
		loc.Y = attrInt(saved[1])
	}
	q.registerDeadSourhog(p, loc)
}

func (q *porcineOfInterestQuest) isRopeTied(p *game.Player) bool {
	return q.quest.GetStage(p) >= poiStageFoundCave
}

func (q *porcineOfInterestQuest) tieRope(p *game.Player) {
	if q.isRopeTied(p) || !p81Has(p, poiRopeItem, 1) {
		return
	}
	p81Delete(p, poiRopeItem, 1)
	p.PerformAnimation(832, 0)
	q.advanceStage(p, poiStageFoundCave)
	p.SetAttribute(poiRopeTiedAttr, true)
}

/** The bronze scimitar near the skeleton (re-placed per player). */
func (q *porcineOfInterestQuest) ensureScimitar(p *game.Player) {
	tile := game.Location{X: 3163, Y: 9675, Z: 0}
	if p81Has(p, poiBronzeScimitarItem, 1) {
		return
	}
	if p.Equipment().ItemAt(game.WeaponSlot).ID() == poiBronzeScimitarItem {
		return
	}
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, poiBronzeScimitarItem, tile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username, tile,
		poiBronzeScimitarItem, 1, nil, false, -1, false, nil))
}

// poiSourhogCombat is the quest Sourhog's spit/melee method.
type poiSourhogCombat struct {
	game.BaseCombatMethod
	spit    bool
	flight  int
	landing int
}

func (m *poiSourhogCombat) Type() game.CombatType {
	if m.spit {
		return game.CombatTypeRanged
	}
	return game.CombatTypeMelee
}

func (m *poiSourhogCombat) AttackSpeed(attacker *game.Mobile) int    { return 5 }
func (m *poiSourhogCombat) AttackDistance(attacker *game.Mobile) int { return 7 }

func (m *poiSourhogCombat) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	player := target.AsPlayer()
	if npc == nil || player == nil {
		return
	}
	distance := absInt(npc.Location().X - player.Location().X)
	if dy := absInt(npc.Location().Y - player.Location().Y); dy > distance {
		distance = dy
	}
	// Four captured attacks do not establish the random style weight.
	m.spit = distance > 1 || rand.IntN(2) == 0
	if m.spit {
		npc.PerformAnimation(8770, 0)
	} else {
		npc.PerformAnimation(8769, 0)
	}
	sender := p81SenderOf(player)
	if sender == nil {
		return
	}
	if !m.spit {
		sender.SendSound(2314, 1, 0)
		return
	}
	// 58-cycle adjacent and 86-cycle four-tile flights; intermediate
	// distances use the same linear travel rate until captured.
	m.flight = 46 + distance*10
	if m.flight < 58 {
		m.flight = 58
	}
	if m.flight > 58 {
		m.landing = m.flight
	} else {
		m.landing = 62 + 5*distance
	}
	sender.SendProjectile(npc.Location(), player.Location(), 0, m.flight, 1817, 43, 45, -1, 57, 16, 128, -1)
	sender.SendSound(2313, 1, 57)
}

func (m *poiSourhogCombat) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	delay := 0
	if m.spit {
		delay = (m.landing + 29) / 30
	}
	hit := game.NewPendingHit(attacker, target, m, delay)
	if m.spit && hit.IsAccurate() {
		if player := target.AsPlayer(); player != nil {
			if sender := p81SenderOf(player); sender != nil {
				sender.SendGraphic(1818, 20, m.flight, player.Location().X, player.Location().Y, 0)
				sender.SendSound(3308, 1, m.flight)
			}
		}
	}
	return []*game.PendingHit{hit}
}

func (q *porcineOfInterestQuest) ensureSourhog(p *game.Player) {
	if q.quest.GetStage(p) != poiStageHasGoggles || q.boss[p] != nil {
		return
	}
	if npc := p81SpawnOwner(q.api, poiQuestSourhogID, game.Location{X: 3162, Y: 9699, Z: 0}, p); npc != nil {
		q.boss[p] = npc
	}
}

func (q *porcineOfInterestQuest) removeSourhog(p *game.Player) {
	if npc := q.boss[p]; npc != nil {
		delete(q.boss, p)
		q.api.RemoveNpc(npc)
	}
}

func (q *porcineOfInterestQuest) registerDeadSourhog(p *game.Player, loc game.Location) {
	if previous := q.corpse[p]; previous != nil {
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(previous, true)
		}
		delete(q.corpse, p)
	}
	corpse := game.NewGameObject(poiDeadSourhogMultiloc, loc, 10, 1, nil)
	p.SetAttribute(poiCorpseAttr, []any{loc.X, loc.Y, 0})
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Register(corpse, true)
	}
	q.corpse[p] = corpse
}

func (q *porcineOfInterestQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NpcID != poiQuestSourhogID {
		return
	}
	owner := event.Killer
	if owner == nil || q.boss[owner] != event.NPC {
		// Fall back to whoever the boss was spawned for.
		for p, npc := range q.boss {
			if npc == event.NPC {
				owner = p
				break
			}
		}
	}
	if owner == nil {
		return
	}
	delete(q.boss, owner)
	q.registerDeadSourhog(owner, event.Location)
	if q.quest.GetStage(owner) != poiStageHasGoggles {
		return
	}
	q.quest.SetStage(owner, poiStageSourhogDead)
	if owner.Equipment().ItemAt(game.WeaponSlot).ID() == poiKatanaItem {
		q.rt.startTranscript(owner, poiSpriaNPC, poiPage, "the-sourhog-killing-the-sourhog-with-a-katana", nil)
	}
}

/** Which transcript variant Sarah or Spria plays, by quest stage. */
func (q *porcineOfInterestQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	stage := q.quest.GetStage(ctx.Player)
	if ctx.NpcID == poiSarahNPC {
		switch {
		case stage >= poiStageComplete:
			return p81Variant(poiPage, "standard-dialogue")
		case stage >= poiStageBountyCollected:
			return p81Variant(poiPage, "finishing-up-talking-to-sarah-before-telling-spria-about-the-bounty-completion")
		case stage >= poiStageHasFoot:
			return p81Variant(poiPage, "collecting-the-bounty-talking-to-sarah")
		case stage >= poiStageFoundCave:
			return p81Variant(poiPage, "inside-the-cave-talking-to-sarah-after-finding-the-cave")
		case stage >= poiStageTalkedSarah:
			return p81Variant(poiPage, "starting-out-talking-to-sarah-subsequent-conversation")
		case stage >= poiStageStarted:
			return p81Variant(poiPage, "starting-out-talking-to-sarah-initial-conversation")
		default:
			return p81Variant(poiPage, "standard-dialogue")
		}
	}
	if poiSpriaNPCs[ctx.NpcID] {
		switch {
		case stage >= poiStageComplete:
			return p81Variant(poiPage, "standard-dialogue-after-a-porcine-of-interest")
		case stage >= poiStageBountyCollected:
			return p81Variant(poiPage, "finishing-up-talking-to-spria")
		case stage >= poiStageSourhogDead:
			return p81Variant(poiPage, "collecting-the-bounty-talking-to-spria")
		case stage >= poiStageHasGoggles:
			return p81Variant(poiPage, "the-sourhog-talking-to-spria-after-acquiring-the-reinforced-goggles")
		case stage >= poiStageAttacked:
			return p81Variant(poiPage, "the-sourhog-talking-to-spria-initial-conversation")
		default:
			return p81Variant(poiPage, "standard-dialogue-before-a-porcine-of-interest")
		}
	}
	return nil
}

func (q *porcineOfInterestQuest) answerFootCondition(p *game.Player, stepID string) *bool {
	action := q.footAct[p]
	hasFoot := p81Has(p, poiSourhogFootItem, 1)
	switch stepID {
	case "lfiWkg":
		return p81Answer(!hasFoot && action == "cut" && !poiHasSharp(p))
	case "heMQPV":
		itemID, isItem := action.(int)
		return p81Answer(!hasFoot && isItem && !poiIsSharp(p, itemID))
	case "zc6fD9":
		if hasFoot {
			return p81Answer(false)
		}
		if action == "cut" {
			return p81Answer(poiHasSharp(p))
		}
		itemID, isItem := action.(int)
		return p81Answer(isItem && poiIsSharp(p, itemID))
	case "g2XJlL":
		return p81Answer(hasFoot)
	}
	return nil
}

func (q *porcineOfInterestQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	if event.NpcID == poiSarahNPC && event.StepID != "" {
		switch event.StepID {
		case "eqR84-":
			return p81Answer(!p81Has(p, poiRopeItem, 1))
		case "k3vDUa":
			return p81Answer(p81Has(p, poiRopeItem, 1))
		case "sQqAwg":
			return p81Answer(!p81Has(p, poiSourhogFootItem, 1))
		case "bHsloM":
			return p81Answer(p81Has(p, poiSourhogFootItem, 1))
		default:
			return q.answerFootCondition(p, event.StepID)
		}
	}
	if (poiSpriaNPCs[event.NpcID] || event.NpcID == poiPigThingNPC) && event.StepID != "" {
		switch event.StepID {
		case "gVaQ9T":
			return p81Answer(!poiWearing(p, poiGnomeGoggles))
		case "nanlAJ":
			return p81Answer(poiWearing(p, poiGnomeGoggles))
		case "fEocnZ":
			return p81Answer(p81FreeSlots(p) == 0)
		case "-iFZGD":
			return p81Answer(p81FreeSlots(p) > 0)
		case "aX4lXB":
			return p81Answer(poiWearingGoggles(p))
		case "kQpEu6":
			return p81Answer(p81Has(p, poiReinforcedGoggles, 1))
		case "aIPCCD":
			return p81Answer(p83InBank(p, poiReinforcedGoggles))
		case "EsWbC8":
			return p81Answer(!poiWearingGoggles(p) && !p81Has(p, poiReinforcedGoggles, 1) &&
				!p83InBank(p, poiReinforcedGoggles))
		case "cuEtvC":
			return p81Answer(q.hasSlayerUnlock(p, "Malevolent Masquerade"))
		case "RGQc9A":
			return p81Answer(!q.hasSlayerTask(p))
		case "B49An4":
			return p81Answer(q.hasSlayerTask(p))
		}
		// The remaining Spria conditions belong to the Slayer plugin's own
		// standard dialogue; nil lets that owner answer.
		return nil
	}
	return nil
}

/**
 * ::quest reset only clears the stage, so a fresh start (stage 0 -> 1)
 * must drop everything a previous run left behind.
 */
func (q *porcineOfInterestQuest) resetQuestProgress(p *game.Player) {
	p.SetAttribute(poiBitsAttr, 0)
	if sender := p81SenderOf(p); sender != nil {
		for _, varbit := range poiVarbitByBit {
			sender.SendVarbit(varbit, 0)
		}
	}
	p.SetAttribute(poiRopeTiedAttr, nil)
	p.SetAttribute(poiCorpseAttr, nil)
	q.removeSourhog(p)
	if corpse := q.corpse[p]; corpse != nil {
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(corpse, true)
		}
		delete(q.corpse, p)
	}
}

func (q *porcineOfInterestQuest) handleStartHook(event *game.NpcDialogueHookEvent) {
	if event.Hook != poiStartHook || event.Quest != "A Porcine of Interest" {
		return
	}
	if q.quest.GetStage(event.Player) != 0 {
		return
	}
	q.resetQuestProgress(event.Player)
	q.quest.SetStage(event.Player, poiStageStarted)
}

func (q *porcineOfInterestQuest) handleChoice(event *game.NpcDialogueChoiceEvent) {
	if event.NPCID != poiSarahNPC || event.Option != "Talk about the bounty." {
		return
	}
	if q.quest.GetStage(event.Player) == poiStageStarted {
		q.quest.SetStage(event.Player, poiStageTalkedSarah)
	}
}

/** Spria's "still hunting" line carries wiki [task monster]/[amount] blanks. */
func (q *porcineOfInterestQuest) handleDialogueLine(event *game.NpcDialogueLineEvent) {
	if !poiSpriaNPCs[event.NPCID] && event.NPCID != poiPigThingNPC {
		return
	}
	p := event.Player
	if cave := q.caves[p]; cave != nil && cave.scene && event.Step.Speaker == "Spria" {
		speaker := poiSpria2NPC
		event.SpeakerID = &speaker
	}
	if strings.HasPrefix(event.Text, "Sure, I have another going spare.") && p81FreeSlots(p) == 0 {
		event.Text = "You'll need to free up some inventory space before I can give you another pair."
		return
	}
	if !strings.Contains(event.Text, "[task monster]") && !strings.Contains(event.Text, "[amount]") {
		return
	}
	if !q.hasSlayerTask(p) {
		return
	}
	if line := q.claimSlayerTask(p, event.NPCID, event.DefinitionID); line != "" {
		event.Text = line
	}
}

/** The chosen prose condition, for the rope tie and the task-offer state bits. */
func (q *porcineOfInterestQuest) handleConditionStep(event *game.NpcDialogueConditionEvent) {
	p := event.Player
	if event.NPCID == poiSarahNPC && event.StepID == "eqR84-" {
		q.setBit(p, poiBitNeedRope)
		return
	}
	if event.NPCID == poiSarahNPC && event.StepID == "k3vDUa" {
		q.tieRope(p)
		return
	}
	if event.StepID == "RGQc9A" {
		q.setBit(p, poiBitTaskOffered)
	}
}

func (q *porcineOfInterestQuest) giveGoggles(p *game.Player) bool {
	if p81Has(p, poiReinforcedGoggles, 1) {
		return true
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You need some free inventory space to take the goggles.")
		return false
	}
	p81Give(p, poiReinforcedGoggles, 1)
	return true
}

func (q *porcineOfInterestQuest) claimSlayerTask(p *game.Player, npcID, definitionID int) string {
	if definitionID == 0 {
		definitionID = npcID
	}
	request := &game.SlayerAssignmentEvent{
		Player: p, Master: "Spria", NPCID: npcID,
		DefinitionID: definitionID, NPCName: "Spria",
	}
	q.api.EmitCustomEvent("slayer:assignment", request)
	return request.Line
}

func (q *porcineOfInterestQuest) collectBounty(p *game.Player) {
	if q.quest.GetStage(p) != poiStageHasFoot || !p81Has(p, poiSourhogFootItem, 1) {
		return
	}
	p81Delete(p, poiSourhogFootItem, 1)
	p81Give(p, poiCoinsItem, 5000)
	q.quest.SetStage(p, poiStageBountyCollected)
}

func (q *porcineOfInterestQuest) takeFoot(p *game.Player) bool {
	stage := q.quest.GetStage(p)
	if stage < poiStageSourhogDead || stage >= poiStageBountyCollected || p81Has(p, poiSourhogFootItem, 1) {
		return false
	}
	if p81FreeSlots(p) == 0 {
		return false
	}
	p81Give(p, poiSourhogFootItem, 1)
	q.setBit(p, poiBitFootcut)
	q.quest.SetStage(p, poiStageHasFoot)
	return true
}

func (q *porcineOfInterestQuest) climbBlockage(p *game.Player, destination game.Location) {
	p81Move(p, destination)
	q.ensureSourhog(p)
}

func (q *porcineOfInterestQuest) handleAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if event.NPCID != poiSarahNPC && !poiSpriaNPCs[event.NPCID] && event.NPCID != poiPigThingNPC {
		return
	}
	if event.Kind == "message" {
		if event.StepID == "Um0TAs" {
			// The generated success line/box must not render when the foot
			// was refused.
			if q.takeFoot(p) {
				event.Box = &game.NpcDialogueBox{Items: []int{poiSourhogFootItem}}
			} else {
				event.Text = "You need some free inventory space for the foot."
				event.Box = &game.NpcDialogueBox{Statement: true}
			}
			return
		}
		event.Box = &game.NpcDialogueBox{Statement: true}
		switch event.StepID {
		case "JEd5bn":
			q.setBit(p, poiBitInspectedCart)
		case "fvC8GN":
			q.collectBounty(p)
		}
		return
	}
	switch event.StepID {
	case "K_pMcL":
		event.Handled = true
		q.showSkeletonNote(p)
	case "eShaqt":
		event.Handled = true
		q.pigAppears(p)
	case "GiFHeZ":
		event.Handled = true
		q.pigAttack(p)
	case "32r40G":
		event.Handled = true
		q.spriaArrives(p)
	case "Rb2zDN":
		event.Handled = true
		q.spriaApproaches(p)
	case "EaeUfj":
		event.Handled = true
		q.wakeInHouse(p)
	case "f8rW5G":
		event.Handled = true
		if destination, ok := q.blockDest[p]; ok {
			delete(q.blockDest, p)
			q.climbBlockage(p, destination)
		}
	case "LFxcPW":
		event.Handled = true
		q.giveGoggles(p)
		if p81Has(p, poiReinforcedGoggles, 1) {
			q.advanceStage(p, poiStageHasGoggles)
		}
	case "nT99T5":
		event.Handled = true
		if !q.giveGoggles(p) {
			event.End = true
		}
	case "w1i1Mg":
		event.Handled = true
		if q.quest.GetStage(p) >= poiStageBountyCollected && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	case "PGmPeJ":
		event.Handled = true
		q.setBit(p, poiBitTaskAccepted)
		if line := q.claimSlayerTask(p, event.NPCID, event.DefinitionID); line != "" {
			event.Steps = []definition.DialogueStep{
				{Type: "line", Speaker: "Spria", HasSpeaker: true, Text: line, HasText: true},
			}
		}
	}
}

func (q *porcineOfInterestQuest) handleNoticeBoard(p *game.Player) {
	variant := "starting-out-searching-the-notice-board"
	if q.quest.GetStage(p) >= poiStageStarted {
		variant = "starting-out-searching-the-notice-board-searching-the-notice-board-again"
	}
	q.rt.startTranscript(p, poiSarahNPC, poiPage, variant, nil)
}

func (q *porcineOfInterestQuest) investigateTrail(p *game.Player, variant string) {
	if q.quest.GetStage(p) < poiStageStarted || q.quest.IsComplete(p) {
		return
	}
	q.rt.startTranscript(p, poiSarahNPC, poiPage, variant, nil)
}

func (q *porcineOfInterestQuest) startHoleTranscript(p *game.Player) {
	q.rt.startTranscript(p, poiSarahNPC, poiPage, "investigating-the-crossroads-strange-hole", nil)
}

func (q *porcineOfInterestQuest) climbDownHole(p *game.Player) {
	stage := q.quest.GetStage(p)
	if stage == poiStageAttacked {
		q.rt.startTranscript(p, poiSpriaNPC, poiPage,
			"inside-the-cave-attempting-to-enter-the-sourhog-cave-after-being-attacked-by-the-sourhog", nil)
		return
	}
	if stage >= poiStageHasGoggles && stage < poiStageBountyCollected && !poiWearingGoggles(p) {
		q.rt.startTranscript(p, poiSpriaNPC, poiPage,
			"the-sourhog-attempting-to-enter-the-hole-without-reinforced-goggles-equipped", nil)
		return
	}
	if stage == poiStageHasFoot && p81Has(p, poiSourhogFootItem, 1) {
		q.rt.startTranscript(p, poiSpriaNPC, poiPage,
			"the-sourhog-attempting-to-re-enter-the-sourhog-cave-with-a-sourhog-foot-in-the-player-s-inventory", nil)
		return
	}
	if stage < poiStageComplete {
		q.cave(p)
	}
	p.SendMessage("You climb down the rope.")
	p81Move(p, game.Location{X: 3158, Y: 9713, Z: 0})
	q.ensureScimitar(p)
	q.ensureSourhog(p)
	q.restoreCorpse(p)
}

func (q *porcineOfInterestQuest) climbOut(p *game.Player) {
	if q.quest.GetStage(p) == poiStageSourhogDead {
		q.rt.startTranscript(p, poiSpriaNPC, poiPage,
			"the-sourhog-attempting-to-climb-the-rope-after-killing-the-sourhog-but-before-severing-its-foot", nil)
		return
	}
	q.leaveCave(p)
	p81Move(p, game.Location{X: 3149, Y: 3347, Z: 0})
}

func (q *porcineOfInterestQuest) climbOverBlockage(p *game.Player) {
	loc := p.Location()
	north := loc.Y > poiBlockageY
	x := loc.X
	if x < 3156 {
		x = 3156
	}
	if x > 3157 {
		x = 3157
	}
	y := poiBlockageY + 1
	if north {
		y = poiBlockageY - 1
	}
	destination := game.Location{X: x, Y: y, Z: 0}
	if q.quest.GetStage(p) == poiStageHasGoggles && !q.hasBit(p, poiBitStopWarning) {
		// Warned (once, goggles on): 10587 marks the warning as shown. The
		// pre-goggles crossing below never sets it.
		q.setBit(p, poiBitStopWarning)
		q.blockDest[p] = destination
		q.rt.startTranscript(p, poiSpriaNPC, poiPage, "the-sourhog-climbing-the-blockage", nil)
		return
	}
	q.climbBlockage(p, destination)
}

func (q *porcineOfInterestQuest) startFootTranscript(p *game.Player, action any) {
	stage := q.quest.GetStage(p)
	if stage < poiStageSourhogDead || stage >= poiStageBountyCollected {
		return
	}
	q.footAct[p] = action
	q.rt.startTranscript(p, poiSarahNPC, poiPage, "the-sourhog-taking-the-sourhog-s-foot", nil)
	delete(q.footAct, p)
}

func (q *porcineOfInterestQuest) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	objectID := event.ObjectID
	if mapped, ok := poiMultilocIDs[objectID]; ok {
		objectID = mapped
	}
	if objectID == poiStrangeHoleObject && q.isRopeTied(p) {
		objectID = poiStrangeHoleRopeObj
	}
	if (event.ClickType != 1 && !(event.ClickType == 2 && objectID == poiStrangeHoleObject)) ||
		!poiQuestObjects[objectID] {
		return
	}
	switch objectID {
	case poiNoticeBoardObject:
		event.Handled = true
		q.handleNoticeBoard(p)
	case poiDamagedCartObject:
		event.Handled = true
		q.investigateTrail(p, "investigating-the-crossroads-damaged-cart")
	case poiCabbageObject:
		event.Handled = true
		q.investigateTrail(p, "investigating-the-crossroads-cabbages")
	case poiPotatoesObject:
		event.Handled = true
		q.investigateTrail(p, "investigating-the-crossroads-potatoes")
	case poiCarrotObject:
		event.Handled = true
		q.investigateTrail(p, "investigating-the-crossroads-carrots")
	case poiBrokenTreeObject:
		event.Handled = true
		q.investigateTrail(p, "investigating-the-crossroads-broken-dead-tree")
	case poiStrangeHoleObject:
		event.Handled = true
		if q.quest.GetStage(p) < poiStageStarted || q.quest.IsComplete(p) {
			return
		}
		if event.ClickType == 2 && q.isRopeTied(p) {
			q.climbDownHole(p)
			return
		}
		q.startHoleTranscript(p)
	case poiStrangeHoleRopeObj:
		event.Handled = true
		if q.quest.GetStage(p) < poiStageStarted {
			return
		}
		if !q.isRopeTied(p) && !q.quest.IsComplete(p) {
			q.startHoleTranscript(p)
			return
		}
		q.climbDownHole(p)
	case poiPileOfRopeObject:
		event.Handled = true
		if q.quest.GetStage(p) < poiStageStarted || q.quest.IsComplete(p) {
			return
		}
		q.rt.startTranscript(p, poiSpriaNPC, poiPage, "inside-the-cave-investigating-pile-of-rope", nil)
	case poiSkeletonObject:
		event.Handled = true
		if q.quest.GetStage(p) != poiStageFoundCave {
			return
		}
		q.cave(p)
		q.rt.startTranscript(p, poiPigThingNPC, poiPage, poiSkeletonVariant, nil)
	case poiCaveRopeObject:
		event.Handled = true
		q.climbOut(p)
	case poiBlockageObject:
		event.Handled = true
		q.climbOverBlockage(p)
	case poiDeadSourhogObject:
		event.Handled = true
		q.startFootTranscript(p, "cut")
	}
}

/**
 * LocTeleports plays the captured climb for the cave rope and answers
 * before this plugin's own hook; only the Sourhog-dead, foot-uncut
 * warning has to come first.
 */
func (q *porcineOfInterestQuest) gateCaveRope(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID != poiCaveRopeObject || event.ClickType != 1 {
		return
	}
	if q.quest.GetStage(event.Player) != poiStageSourhogDead {
		return
	}
	q.handleObjectInteraction(event)
}

/** Rope on either hole form, or any item on the dead sourhog. */
func (q *porcineOfInterestQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	objectID := event.ObjectID
	if mapped, ok := poiMultilocIDs[objectID]; ok {
		objectID = mapped
	}
	if (objectID == poiStrangeHoleObject || objectID == poiStrangeHoleRopeObj) &&
		event.ItemID == poiRopeItem {
		event.Handled = true
		if q.quest.GetStage(p) < poiStageStarted || q.quest.IsComplete(p) {
			return
		}
		if q.isRopeTied(p) {
			return
		}
		q.startHoleTranscript(p)
		return
	}
	if objectID != poiDeadSourhogObject {
		return
	}
	event.Handled = true
	q.startFootTranscript(p, event.ItemID)
}

func (q *porcineOfInterestQuest) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage >= poiStageComplete {
		return []string{
			"<str>I read a bounty notice in Draynor Village and agreed to help</str>",
			"<str>Sarah with the monster that attacked her.</str>",
			"<str>I tracked the Sourhog to its lair, killed it wearing Spria's</str>",
			"<str>reinforced goggles and collected Sarah's bounty.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= poiStageStarted {
		lines := []string{
			"<str>I read a bounty notice in Draynor Village offering a reward</str>",
			"<str>for dealing with a monster that attacked Sarah.</str>",
			"",
		}
		switch {
		case stage < poiStageTalkedSarah:
			lines = append(lines, "I should speak to <col=800000>Sarah</col> at the <col=800000>South Falador Farm</col>.")
		case stage < poiStageFoundCave:
			lines = append(lines, "I should investigate the <col=800000>damaged cart</col> north-east of",
				"<col=800000>Draynor Village</col> and follow the trail it left behind.")
		case stage < poiStageAttacked:
			lines = append(lines, "I found a <col=800000>strange hole</col>; I should climb into the",
				"cave and search for the monster.")
		case stage < poiStageHasGoggles:
			lines = append(lines, "I should speak to <col=800000>Spria</col> in her house in Draynor Village.")
		case stage < poiStageSourhogDead:
			lines = append(lines, "Wearing the <col=800000>reinforced goggles</col>, I should return to",
				"the cave and kill the <col=800000>Sourhog</col>.")
		case stage < poiStageHasFoot:
			lines = append(lines, "I should cut a foot from the dead <col=800000>Sourhog</col> as proof.")
		case stage < poiStageBountyCollected:
			lines = append(lines, "I should show the <col=800000>sourhog foot</col> to <col=800000>Sarah</col>.")
		default:
			lines = append(lines, "I should tell <col=800000>Spria</col> that the monster has been dealt with.")
		}
		return lines
	}
	return []string{
		"I can start this quest by checking the <col=800000>notice board</col>",
		"in <col=800000>Draynor Village</col>, behind the wine shop.",
		"",
		"There aren't any requirements for this quest.",
	}
}

func (q *porcineOfInterestQuest) grantRewards(p *game.Player, quest *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillSlayer, poiSlayerXPReward)
	q.api.EmitCustomEvent("slayer:grant-points",
		&slayer.SlayerGrantPointsEvent{Player: p, Points: poiSlayerPointsReward})
}

func (q *porcineOfInterestQuest) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	q.rt.refreshQuestList(p, false)
	q.syncBits(p)
	if poiInCaveZone(p) && q.quest.GetStage(p) >= poiStageFoundCave && !q.quest.IsComplete(p) {
		q.cave(p)
		q.ensureScimitar(p)
		q.ensureSourhog(p)
		q.restoreCorpse(p)
	}
}

func (q *porcineOfInterestQuest) handleZoneEnter(event *plugins.ZoneEvent) {
	p := event.Player
	if poiInCaveZone(p) && q.quest.GetStage(p) >= poiStageFoundCave && !q.quest.IsComplete(p) {
		q.cave(p)
		q.ensureScimitar(p)
		q.ensureSourhog(p)
		q.restoreCorpse(p)
	}
}

func (q *porcineOfInterestQuest) keepGogglesEquipped(event *plugins.CanUnequipEvent) {
	if event.Item.ID() != poiReinforcedGoggles || q.quest.GetStage(event.Player) != poiStageHasGoggles ||
		!poiInCaveZone(event.Player) {
		return
	}
	allow := false
	event.Allow = &allow
	event.Player.SendMessage("You should leave your eye protection on while you're down here with that Sourhog.")
}

func registerPorcineOfInterest(rt *runtime, api *plugins.Api) *porcineOfInterestQuest {
	q := &porcineOfInterestQuest{
		rt: rt, api: api,
		boss:      map[*game.Player]*game.NPC{},
		corpse:    map[*game.Player]*game.GameObject{},
		caves:     map[*game.Player]*poiCave{},
		notes:     map[*game.Player]bool{},
		footAct:   map[*game.Player]any{},
		blockDest: map[*game.Player]game.Location{},
	}
	q.scenes = NewQuestScenes(api, SceneOptions{})

	api.PersistAttribute(poiCorpseAttr)
	api.PersistAttribute(poiBitsAttr)
	api.PersistAttribute(poiRopeTiedAttr)

	q.quest = rt.registerQuest(api, QuestDef{
		Key:       "a_porcine_of_interest",
		Name:      "A Porcine of Interest",
		VarpID:    poiVarp,
		HasVarp:   true,
		VarbitID:  poiVarbitStage,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if stage < 0 || stage >= len(poiLiveStage) {
				return 0
			}
			return poiLiveStage[stage]
		},
		StartedValue:    intPtr(poiStageStarted),
		CompletionValue: intPtr(poiStageComplete),
		QuestPoints:     1,
		XPRewards:       []XPReward{{SkillID: game.SkillSlayer, Amount: poiSlayerXPReward, Label: "Slayer"}},
		ScrollItemID:    intPtr(poiCoinsItem),
		RewardItemLabel: "5,000 Coins",
		OtherRewards:    []string{"30 Slayer reward points"},
		BuildJournal:    q.buildJournal,
		OnReward:        q.grantRewards,
	})

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			q.handleStartHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueLineEvent); ok {
			q.handleDialogueLine(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueChoiceEvent); ok {
			q.handleChoice(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:condition", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueConditionEvent); ok {
			q.handleConditionStep(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			q.handleAction(event)
		}
	})
	api.OnCustomEvent("interface:closed", func(payload any) {
		if event, ok := payload.(*game.InterfaceClosedEvent); ok {
			q.noteClosed(event)
		}
	})
	api.OnBeforeObjectInteraction(q.gateCaveRope)
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnItemOnObject(q.handleItemOnObject, nil)
	api.RegisterNpcCombatMethodProvider([]int{poiQuestSourhogID},
		func(npc *game.NPC) any { return &poiSourhogCombat{} }, false)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnCanUnequip(q.keepGogglesEquipped)
	api.OnZoneEnter((&k132aZone{minX: 3075, maxX: 3170, minY: 3235, maxY: 3360, levels: []int{0}}).pluginZone(), q.handleZoneEnter)
	api.OnZoneEnter((&k132aZone{minX: 3130, maxX: 3200, minY: 9650, maxY: 9740, levels: []int{0}}).pluginZone(), q.handleZoneEnter)
	api.OnPlayerLogin(q.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncBits(p)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		q.leaveCave(event.Player)
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event.Player != nil {
			q.leaveCave(event.Player)
		}
	})
	return q
}
