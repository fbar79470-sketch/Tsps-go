package quests

import (
	"math/rand/v2"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// A Soul's Bane (upstream SoulsBane.Quest.js).
//
// soulbane_prog (varbit 2011 of varp 709): 1 started, 2
// rage, 3 rage done, 4 fear, 5 fear done, 6 confusion, 7
// confusion done, 8 hopeless, 9 hopeless done, 10 Tolna,
// 11 body dead, 12 saved, 13 complete. The sibling
// varbits carry each room's doors, tallies and presence
// flags; the tallies themselves live in attributes.
//
// Named Go approximations: upstream's combatNpcIds list
// has no Go QuestDef field, so the room monsters are
// ordinary owner-only spawns; the flat "finding-tolna"
// talks play through a step filter (player/npc/action
// steps only), as upstream's startDialogue deferred the
// rest.

const (
	sbnPage = "A Soul's Bane"

	sbnVarp        = 709
	sbnVarbitStage = 2011

	sbnStageStarted   = 1
	sbnStageRage      = 2
	sbnStageRageDone  = 3
	sbnStageFear      = 4
	sbnStageFearDone  = 5
	sbnStageConfusion = 6
	sbnStageConfDone  = 7
	sbnStageHopeless  = 8
	sbnStageHopeDone  = 9
	sbnStageTolna     = 10
	sbnStageBodyDead  = 11
	sbnStageSaved     = 12
	sbnStageComplete  = 13

	sbnVarbitFearDoor     = 2012
	sbnVarbitConfDoorBase = 2014 // +0..4
	sbnVarbitFearTally    = 2019
	sbnVarbitHopeBridge   = 2020
	sbnVarbitHopeTally    = 2021
	sbnVarbitTolDeadBase  = 2022 // +0..2
	sbnVarbitTolnaPres    = 2025
	sbnVarbitLaunaPres    = 2026
	sbnVarbitAngerFlame   = 2028
	sbnVarbitWeaponMulti  = 2029
	sbnVarbitFearExitLit  = 2030
	sbnVarbitConfDoor6    = 2031
	sbnVarbitRiftRope     = 2032
	sbnVarbitFearMonsPres = 2035
	sbnVarbitAngerDamage  = 2036
	sbnVarbitConfHitBase  = 2037 // +0..3, base only sent
	sbnVarbitHopeMonMes   = 2041
	sbnVarbitAngerSpecial = 2042

	sbnLaunaNPC    = 1054
	sbnLaunaAltNPC = 1055
	sbnBranaNPC    = 1056
	sbnTolnaNPC    = 1058
	sbnVoiceNPC    = 1059
	sbnReaperNPC   = 1066
	sbnBearNPC     = 1060
	sbnUnicornNPC  = 1061
	sbnRatNPC      = 1062
	sbnGoblinNPC   = 1065

	sbnRopeItem      = 954
	sbnSwordItem     = 7806
	sbnBattleaxeItem = 7807
	sbnMaceItem      = 7808
	sbnSpearItem     = 7809
	sbnCoinsItem     = 995

	sbnRiftObj      = 13967
	sbnRiftBaseObj  = 13968
	sbnRackBaseObj  = 13993
	sbnAngerExitObj = 13882
	sbnRageLeaveObj = 13878
	sbnFearExitBase = 13898
	sbnFearLeaveObj = 13901
	sbnConfLeaveObj = 13904
	sbnHopeLeaveObj = 13932
	sbnFinalExitObj = 13933
	sbnRiftRopeObj  = 13999

	sbnWeaponBitsAttr = "souls-bane:weapon-bits"
	sbnRageKillsAttr  = "souls-bane:rage-kills"
	sbnFearTallyAttr  = "souls-bane:fear-tally"
	sbnFearHoleAttr   = "souls-bane:fear-hole"
	sbnRopeAttr       = "souls-bane:rope-attached"
	sbnConfTallyAttr  = "souls-bane:confusion-tally"
	sbnHopeTallyAttr  = "souls-bane:hopeless-tally"
	sbnHeadsAttr      = "souls-bane:tolna-heads"

	sbnStartHook = "quest:a-soul-s-bane:start"

	sbnRageKillsRequired      = 8
	sbnFearKillsRequired      = 5
	sbnConfusionKillsRequired = 5
	sbnHopelessKillsRequired  = 5
	sbnIllusionHitsToVanish   = 8
	sbnHopelessPhaseHP        = 25
)

var (
	sbnRiftChildObjs = map[int]bool{
		13969: true, 13970: true, 13971: true, 13972: true, 13973: true, 13974: true,
		13975: true, 13976: true, 13977: true, 13978: true, 13979: true, 13980: true,
	}
	sbnRackChildObjs = map[int]bool{
		13994: true, 13995: true, 13996: true, 13997: true, 13998: true,
	}
	sbnDarkHoleObjs = map[int]bool{
		13891: true, 13892: true, 13893: true, 13894: true, 13895: true, 13896: true,
	}
	sbnFearExitObjs  = map[int]bool{13898: true, 13899: true, 13900: true}
	sbnConfDoorBases = map[int]bool{
		13907: true, 13908: true, 13909: true, 13910: true, 13911: true, 13912: true,
	}
	sbnConfDoorChildren = map[int]bool{
		13913: true, 13914: true, 13915: true, 13916: true, 13917: true, 13918: true,
		13919: true, 13920: true, 13921: true, 13922: true, 13923: true, 13924: true,
	}
	sbnConfusionBeasts    = []int{1067, 1068, 1069, 1070, 1071}
	sbnHopelessPhases     = []int{1072, 1073, 1074}
	sbnTolnaHeads         = []int{1075, 1076, 1077}
	sbnHandledOnlyActions = map[string]bool{
		"A8xOC8": true, "S7W_C7": true, "tu3BVs": true, "7plMsC": true,
		"YfCAkM": true, "qg2OEC": true, "cX-dFd": true, "p9LxXG": true,
		"aVOAK9": true, "b-rzL6": true,
	}
)

// sbnWeapon pairs a rack weapon with its bit and the
// monster it hurts.
type sbnWeapon struct {
	item    int
	bit     int
	monster int
}

var sbnWeapons = []sbnWeapon{
	{sbnSwordItem, 1, sbnUnicornNPC},
	{sbnSpearItem, 2, sbnBearNPC},
	{sbnMaceItem, 4, sbnRatNPC},
	{sbnBattleaxeItem, 8, sbnGoblinNPC},
}

var sbnWeaponActions = map[string]int{ // step id -> item
	"XKAe5W": sbnSwordItem,
	"8rLjvM": sbnSpearItem,
	"Xld8iR": sbnMaceItem,
	"ezxOLM": sbnBattleaxeItem,
}

type sbnNpcMeta struct {
	kind      string // anger, reaper, confusion, hopeless, brana, tolna, head
	monsterID int
	illusion  bool
	hits      int
	vanished  bool
	phase     int
	headIndex int
}

type soulsBane struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	random func() float64

	owned map[*game.Player]map[*game.NPC]*sbnNpcMeta
	meta  map[*game.NPC]*sbnNpcMeta
	owner map[*game.NPC]*game.Player
}

func (b *soulsBane) stage(p *game.Player) int { return b.quest.GetStage(p) }

func sbnSendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func (b *soulsBane) spawn(p *game.Player, id int, tile game.Location, radius int, meta *sbnNpcMeta) *game.NPC {
	npc := b.api.SpawnNpc(id, tile, p)
	if npc == nil {
		return nil
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(radius)
	}
	if b.owned[p] == nil {
		b.owned[p] = map[*game.NPC]*sbnNpcMeta{}
	}
	b.owned[p][npc] = meta
	b.meta[npc] = meta
	b.owner[npc] = p
	return npc
}

func (b *soulsBane) removeNpc(p *game.Player, npc *game.NPC) {
	if npc == nil {
		return
	}
	if b.owned[p] != nil {
		delete(b.owned[p], npc)
	}
	delete(b.meta, npc)
	delete(b.owner, npc)
	if npc.IsRegistered() {
		b.api.RemoveNpc(npc)
	}
}

func (b *soulsBane) removeKind(p *game.Player, kinds ...string) {
	wanted := map[string]bool{}
	for _, kind := range kinds {
		wanted[kind] = true
	}
	for npc, meta := range b.owned[p] {
		if wanted[meta.kind] {
			b.removeNpc(p, npc)
		}
	}
}

func (b *soulsBane) clearOwned(p *game.Player) {
	for npc := range b.owned[p] {
		b.removeNpc(p, npc)
	}
	delete(b.owned, p)
}

func (b *soulsBane) hasKind(p *game.Player, kind string) bool {
	for _, meta := range b.owned[p] {
		if meta.kind == kind && !meta.vanished {
			return true
		}
	}
	return false
}

// flatVariant plays a variant's player/npc/action steps
// only (upstream startDialogue).
func (b *soulsBane) flatVariant(p *game.Player, npcID int, variant string, npc *game.NPC) bool {
	return b.rt.startTranscriptSelect(p, npcID, sbnPage, variant, npc,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var kept []definition.DialogueStep
			for _, step := range steps {
				switch {
				case step.HasPlayer || step.HasNPC:
					kept = append(kept, step)
				case step.Type == "action" && step.ID == "yRpBoz":
					kept = append(kept, step)
				case step.Speaker != "" && step.Text != "":
					kept = append(kept, step)
				}
			}
			return kept
		})
}

func (b *soulsBane) voice(p *game.Player, variant string) {
	b.rt.startTranscript(p, sbnVoiceNPC, sbnPage, variant, nil)
}

// ---- variant selection ----

func (b *soulsBane) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	stage := b.stage(p)
	var variant string
	switch ctx.NpcID {
	case sbnLaunaNPC, sbnLaunaAltNPC:
		switch {
		case stage >= sbnStageComplete:
			return nil
		case stage >= sbnStageBodyDead:
			variant = "finding-tolna-talking-to-launa-after-defeating-tolna-s-body"
		case stage >= sbnStageTolna:
			variant = "finding-tolna-talking-to-launa"
		case stage >= sbnStageHopeDone:
			variant = "room-of-hopelessness-launa-after-the-hopelessness-room"
		case stage >= sbnStageHopeless:
			variant = "room-of-hopelessness-talking-to-launa-after-entering-the-room-of-hopelessness"
		case stage >= sbnStageConfDone:
			variant = "room-of-confusion-talking-to-launa-after-completing-the-confusion-room"
		case stage >= sbnStageConfusion:
			variant = "room-of-confusion-talking-to-launa-after-entering-the-room-of-confusion"
		case stage >= sbnStageFearDone:
			variant = "room-of-fear-talking-to-launa-after-completing-the-room-of-fear"
		case stage >= sbnStageFear:
			variant = "room-of-fear-talking-to-launa-after-entering-the-room-of-fear"
		case stage >= sbnStageRageDone:
			variant = "room-of-rage-talking-to-launa-after-watching-the-cutscene-of-tolna-leaving"
		case stage >= sbnStageRage:
			variant = "room-of-rage-talking-to-launa-after-entering-the-room-of-fear"
		case stage >= sbnStageStarted:
			variant = "talking-with-launa-to-start-talking-with-launa-before-going-down"
		default:
			variant = "talking-with-launa-to-start"
		}
	case sbnBranaNPC:
		switch {
		case stage >= sbnStageBodyDead:
			variant = "finding-tolna-talking-to-brana-after-defeating-tolna-s-body"
		case stage >= sbnStageHopeDone:
			variant = "finding-tolna-talking-to-brana"
		default:
			return nil
		}
	default:
		return nil
	}
	return p81Variant(sbnPage, variant)
}

func (b *soulsBane) talkTolna(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := b.stage(p)
	if event.NPC != nil && b.owner[event.NPC] == p && stage == sbnStageBodyDead {
		return b.flatVariant(p, sbnTolnaNPC, "finding-tolna-talking-to-human-tolna", event.NPC)
	}
	if stage == sbnStageSaved && stage < sbnStageComplete {
		return b.rt.startTranscript(p, sbnTolnaNPC, sbnPage,
			"talking-to-tolna-on-the-surface", event.NPC)
	}
	return false
}

func (b *soulsBane) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != sbnStartHook {
		return
	}
	if event.NPCID != sbnLaunaNPC && event.NPCID != sbnLaunaAltNPC {
		return
	}
	if b.stage(event.Player) < sbnStageStarted {
		b.quest.SetStage(event.Player, sbnStageStarted)
	}
}

func (b *soulsBane) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p, stepID := event.Player, event.StepID
	if sbnHandledOnlyActions[stepID] {
		event.Handled = true
		return
	}
	if item, ok := sbnWeaponActions[stepID]; ok {
		event.Handled = true
		b.takeWeapon(p, item)
		return
	}
	switch stepID {
	case "eR_gdp": // return the weapon
		event.Handled = true
		b.returnWeapons(p)
	case "L5OhWd":
		event.Handled = true
		b.removeKind(p, "anger")
	case "ROYjyj":
		event.Handled = true
		event.End = true
	case "dTo8zi":
		event.Handled = true
		b.leaveToSurface(p)
	case "8Wy3kE":
		event.Handled = true
		p.SendMessage("Tolna's human body appears on the narrow path.")
	case "yRpBoz":
		event.Handled = true
		event.End = true
		b.rescueTolna(p)
	case "xHblVY":
		event.Handled = true
		event.End = true
		if b.stage(p) < sbnStageComplete {
			b.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- the room of rage ----

var sbnAngerSpawns = []struct {
	id   int
	tile game.Location
}{
	{sbnBearNPC, game.Location{X: 3014, Y: 5230, Z: 0}},
	{sbnBearNPC, game.Location{X: 3020, Y: 5230, Z: 0}},
	{sbnUnicornNPC, game.Location{X: 3026, Y: 5230, Z: 0}},
	{sbnUnicornNPC, game.Location{X: 3032, Y: 5230, Z: 0}},
	{sbnRatNPC, game.Location{X: 3014, Y: 5237, Z: 0}},
	{sbnRatNPC, game.Location{X: 3020, Y: 5237, Z: 0}},
	{sbnGoblinNPC, game.Location{X: 3026, Y: 5237, Z: 0}},
	{sbnGoblinNPC, game.Location{X: 3032, Y: 5237, Z: 0}},
}

func (b *soulsBane) resetRageRoom(p *game.Player) {
	b.removeKind(p, "anger")
	p.SetAttribute(sbnRageKillsAttr, 0)
	sbnSendVarbit(p, sbnVarbitAngerDamage, 0)
	for _, spawn := range sbnAngerSpawns {
		b.spawn(p, spawn.id, spawn.tile, 2, &sbnNpcMeta{kind: "anger", monsterID: spawn.id})
	}
}

func (b *soulsBane) weaponBits(p *game.Player) int { return p81Attr(p, sbnWeaponBitsAttr) }

func (b *soulsBane) syncWeaponVarbit(p *game.Player) {
	bits := b.weaponBits(p)
	count := 0
	for _, weapon := range sbnWeapons {
		if bits&weapon.bit != 0 {
			count++
		}
	}
	sbnSendVarbit(p, sbnVarbitWeaponMulti, count)
}

func (b *soulsBane) returnWeapons(p *game.Player) {
	bits := b.weaponBits(p)
	for _, weapon := range sbnWeapons {
		if bits&weapon.bit != 0 {
			p81Delete(p, weapon.item, 1)
		}
	}
	p.SetAttribute(sbnWeaponBitsAttr, 0)
	b.syncWeaponVarbit(p)
}

func (b *soulsBane) takeWeapon(p *game.Player, itemID int) {
	if b.stage(p) != sbnStageRage {
		return
	}
	var weapon *sbnWeapon
	for i := range sbnWeapons {
		if sbnWeapons[i].item == itemID {
			weapon = &sbnWeapons[i]
		}
	}
	if weapon == nil {
		return
	}
	if b.weaponBits(p)&weapon.bit != 0 {
		p.SendMessage("You already took that weapon from the rack.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	b.returnWeapons(p)
	p81Give(p, itemID, 1)
	p.SetAttribute(sbnWeaponBitsAttr, b.weaponBits(p)|weapon.bit)
	b.syncWeaponVarbit(p)
}

func (b *soulsBane) wieldedWeapon(p *game.Player) int {
	if equipment := p.Equipment(); equipment != nil {
		return equipment.ItemAt(game.WeaponSlot).ID()
	}
	return 0
}

// handleHitDamage: anger monsters only take the matching
// rack weapon, at ten times; confusion illusions take
// nothing and vanish after eight hits.
func (b *soulsBane) handleHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	meta := b.meta[npc]
	if meta == nil {
		return
	}
	damage, _ := event.Damage.(*game.HitDamage)
	attacker := event.Attacker.AsPlayer()
	switch meta.kind {
	case "anger":
		matched := false
		if attacker != nil && b.owner[npc] == attacker {
			for _, weapon := range sbnWeapons {
				if weapon.monster == meta.monsterID &&
					b.wieldedWeapon(attacker) == weapon.item {
					matched = true
				}
			}
		}
		if damage == nil {
			return
		}
		if !matched {
			damage.SetDamage(0)
		} else {
			damage.SetDamage(damage.Damage() * 10)
		}
	case "confusion":
		if !meta.illusion || meta.vanished {
			return
		}
		if damage != nil {
			damage.SetDamage(0)
		}
		meta.hits++
		if meta.hits >= sbnIllusionHitsToVanish {
			meta.vanished = true
			owner := b.owner[npc]
			b.removeNpc(owner, npc)
			if owner != nil {
				hits := meta.hits
				if hits > 15 {
					hits = 15
				}
				sbnSendVarbit(owner, sbnVarbitConfHitBase, hits)
				b.rt.startTranscript(owner, sbnConfusionBeasts[0], sbnPage,
					"room-of-confusion-killing-a-confusion-beast", nil)
			}
		}
	}
}

func (b *soulsBane) angerKilled(p *game.Player) {
	kills := p81Attr(p, sbnRageKillsAttr) + 1
	p.SetAttribute(sbnRageKillsAttr, kills)
	damage := kills * 500
	if damage > 4095 {
		damage = 4095
	}
	sbnSendVarbit(p, sbnVarbitAngerDamage, damage)
	if kills >= sbnRageKillsRequired && b.stage(p) == sbnStageRage {
		b.quest.SetStage(p, sbnStageRageDone)
		b.removeKind(p, "anger")
		sbnSendVarbit(p, sbnVarbitAngerFlame, 1)
		sbnSendVarbit(p, sbnVarbitAngerSpecial, 1)
		p.Skills().AddExperiences(game.SkillAttack, 40)
		b.voice(p, "room-of-rage-after-filling-the-rage-level")
	}
}

// ---- the room of fear ----

var sbnFearHoles = []struct{ x, y, frontX, frontY int }{
	{3046, 5229, 3048, 5229},
	{3046, 5239, 3048, 5239},
	{3052, 5219, 3052, 5220},
	{3063, 5219, 3063, 5220},
	{3065, 5245, 3065, 5244},
	{3068, 5227, 3066, 5227},
}

func (b *soulsBane) rerollFearHole(p *game.Player) {
	current := p81Attr(p, sbnFearHoleAttr)
	next := current
	for next == current {
		next = int(b.random() * float64(len(sbnFearHoles)))
	}
	p.SetAttribute(sbnFearHoleAttr, next)
	sbnSendVarbit(p, sbnVarbitFearDoor, next)
}

func (b *soulsBane) resetFearRoom(p *game.Player) {
	b.removeKind(p, "reaper")
	p.SetAttribute(sbnFearTallyAttr, 0)
	sbnSendVarbit(p, sbnVarbitFearTally, 0)
	sbnSendVarbit(p, sbnVarbitFearMonsPres, 0)
	sbnSendVarbit(p, sbnVarbitFearExitLit, boolInt(b.stage(p) >= sbnStageFearDone))
	b.rerollFearHole(p)
}

func (b *soulsBane) lookInHole(p *game.Player, location game.Location) {
	if b.stage(p) != sbnStageFear {
		p.SendMessage("There is nothing of interest in there.")
		return
	}
	if b.hasKind(p, "reaper") {
		p.SendMessage("Something is already lurking in one of these holes.")
		return
	}
	index := -1
	for i, hole := range sbnFearHoles {
		if hole.x == location.X && hole.y == location.Y {
			index = i
		}
	}
	if index >= 0 && index == p81Attr(p, sbnFearHoleAttr) {
		hole := sbnFearHoles[index]
		b.spawn(p, sbnReaperNPC, game.Location{X: hole.frontX, Y: hole.frontY, Z: 0}, 1,
			&sbnNpcMeta{kind: "reaper", monsterID: sbnReaperNPC})
		sbnSendVarbit(p, sbnVarbitFearMonsPres, 1)
		b.rerollFearHole(p)
	}
	b.rt.startTranscript(p, sbnReaperNPC, sbnPage,
		"room-of-fear-look-inside-dark-holes", nil)
}

var sbnFearKillVariants = []string{
	"room-of-fear-after-killing-the-first-reaper",
	"room-of-fear-after-killing-the-second-reaper",
	"room-of-fear-after-killing-the-third-reaper",
	"room-of-fear-after-killing-the-forth-reaper",
	"room-of-fear-after-killing-the-last-reaper",
}

func (b *soulsBane) reaperKilled(p *game.Player) {
	tally := p81Attr(p, sbnFearTallyAttr) + 1
	p.SetAttribute(sbnFearTallyAttr, tally)
	sbnSendVarbit(p, sbnVarbitFearTally, tally)
	sbnSendVarbit(p, sbnVarbitFearMonsPres, 0)
	if tally >= sbnFearKillsRequired {
		sbnSendVarbit(p, sbnVarbitFearExitLit, 1)
		if b.stage(p) == sbnStageFear {
			b.quest.SetStage(p, sbnStageFearDone)
		}
		b.voice(p, sbnFearKillVariants[len(sbnFearKillVariants)-1])
		return
	}
	if tally >= 1 && tally <= len(sbnFearKillVariants) {
		b.voice(p, sbnFearKillVariants[tally-1])
	}
}

// ---- the room of confusion ----

var sbnConfusionSpawns = []game.Location{
	{X: 3050, Y: 5192, Z: 0},
	{X: 3060, Y: 5192, Z: 0},
	{X: 3048, Y: 5198, Z: 0},
	{X: 3058, Y: 5198, Z: 0},
	{X: 3055, Y: 5204, Z: 0},
}

func (b *soulsBane) syncConfusionDoors(p *game.Player) {
	tally := p81Attr(p, sbnConfTallyAttr)
	for i := 0; i < 5; i++ {
		sbnSendVarbit(p, sbnVarbitConfDoorBase+i, boolInt(tally >= i+1))
	}
	sbnSendVarbit(p, sbnVarbitConfDoor6, boolInt(b.stage(p) >= sbnStageConfDone))
}

func (b *soulsBane) confusionRound(p *game.Player) {
	b.removeKind(p, "confusion")
	real := int(b.random() * float64(len(sbnConfusionSpawns)))
	if real >= len(sbnConfusionSpawns) {
		real = len(sbnConfusionSpawns) - 1
	}
	for i, tile := range sbnConfusionSpawns {
		b.spawn(p, sbnConfusionBeasts[i], tile, 3, &sbnNpcMeta{
			kind: "confusion", monsterID: sbnConfusionBeasts[i], illusion: i != real,
		})
	}
}

func (b *soulsBane) resetConfusionRoom(p *game.Player) {
	p.SetAttribute(sbnConfTallyAttr, 0)
	b.syncConfusionDoors(p)
	b.confusionRound(p)
}

func (b *soulsBane) confusionKilled(p *game.Player) {
	tally := p81Attr(p, sbnConfTallyAttr) + 1
	p.SetAttribute(sbnConfTallyAttr, tally)
	b.removeKind(p, "confusion")
	if tally >= sbnConfusionKillsRequired {
		if b.stage(p) == sbnStageConfusion {
			b.quest.SetStage(p, sbnStageConfDone)
		}
		b.syncConfusionDoors(p)
		b.voice(p, "room-of-confusion-after-revealing-the-final-door")
		return
	}
	b.syncConfusionDoors(p)
	b.voice(p, "room-of-confusion-killing-the-last-confusion-beast-each-time")
	b.confusionRound(p)
}

// ---- the room of hopelessness ----

var sbnHopelessSpawns = []game.Location{
	{X: 3014, Y: 5198, Z: 0},
	{X: 3020, Y: 5198, Z: 0},
	{X: 3026, Y: 5198, Z: 0},
	{X: 3032, Y: 5198, Z: 0},
	{X: 3020, Y: 5210, Z: 0},
}

func (b *soulsBane) resetHopelessRoom(p *game.Player) {
	b.removeKind(p, "hopeless")
	p.SetAttribute(sbnHopeTallyAttr, 0)
	sbnSendVarbit(p, sbnVarbitHopeTally, 0)
	sbnSendVarbit(p, sbnVarbitHopeMonMes, 0)
	sbnSendVarbit(p, sbnVarbitHopeBridge, boolInt(b.stage(p) >= sbnStageHopeDone))
	for _, tile := range sbnHopelessSpawns {
		b.spawn(p, sbnHopelessPhases[0], tile, 2, &sbnNpcMeta{
			kind: "hopeless", monsterID: sbnHopelessPhases[0], phase: 1,
		})
	}
}

var sbnHopelessKillVariants = []string{
	"room-of-hopelessness-after-killing-the-first-creature",
	"room-of-hopelessness-after-killing-the-second-creature",
	"room-of-hopelessness-after-killing-the-third-creature",
	"room-of-hopelessness-after-killing-the-fourth-creature",
	"room-of-hopelessness-after-killing-the-last-creature",
}

func (b *soulsBane) hopelessKilled(p *game.Player) {
	tally := p81Attr(p, sbnHopeTallyAttr) + 1
	p.SetAttribute(sbnHopeTallyAttr, tally)
	sbnSendVarbit(p, sbnVarbitHopeTally, tally)
	if tally >= sbnHopelessKillsRequired {
		sbnSendVarbit(p, sbnVarbitHopeBridge, 1)
		if b.stage(p) == sbnStageHopeless {
			b.quest.SetStage(p, sbnStageHopeDone)
		}
		b.voice(p, sbnHopelessKillVariants[len(sbnHopelessKillVariants)-1])
		return
	}
	if tally >= 1 && tally <= len(sbnHopelessKillVariants) {
		b.voice(p, sbnHopelessKillVariants[tally-1])
	}
}

func (b *soulsBane) handleNpcBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	meta := b.meta[event.NPC]
	if meta == nil || meta.kind != "hopeless" || meta.phase >= 3 {
		return
	}
	event.PreventDeath = true
	meta.phase++
	meta.monsterID = sbnHopelessPhases[meta.phase-1]
	event.NPC.SetNpcTransformationID(meta.monsterID)
	event.NPC.SetHitpoints(sbnHopelessPhaseHP)
	if combat := event.NPC.GetCombat(); combat != nil {
		combat.Reset()
		combat.HitQueue().Clear()
	}
}

func (b *soulsBane) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	meta := b.meta[event.NPC]
	owner := b.owner[event.NPC]
	if meta == nil || owner == nil {
		return
	}
	kind, headIndex := meta.kind, meta.headIndex
	b.removeNpc(owner, event.NPC)
	switch kind {
	case "anger":
		b.angerKilled(owner)
	case "reaper":
		b.reaperKilled(owner)
	case "confusion":
		if !meta.illusion {
			b.confusionKilled(owner)
		}
	case "hopeless":
		b.hopelessKilled(owner)
	case "head":
		b.headKilled(owner, headIndex)
	}
}

// ---- Tolna ----

var (
	sbnRageTile      = game.Location{X: 3024, Y: 5237, Z: 0}
	sbnFearTile      = game.Location{X: 3050, Y: 5235, Z: 0}
	sbnConfusionTile = game.Location{X: 3057, Y: 5207, Z: 0}
	sbnHopelessTile  = game.Location{X: 3020, Y: 5200, Z: 0}
	sbnPushbackTile  = game.Location{X: 3021, Y: 5198, Z: 0}
	sbnFinalTile     = game.Location{X: 3086, Y: 5302, Z: 0}
	sbnSurfaceTile   = game.Location{X: 3310, Y: 3455, Z: 0}
	sbnBranaTile     = game.Location{X: 3094, Y: 5304, Z: 0}
	sbnTolnaTile     = game.Location{X: 3082, Y: 5299, Z: 0}
	sbnHeadTiles     = []game.Location{
		{X: 3080, Y: 5295, Z: 0},
		{X: 3086, Y: 5295, Z: 0},
		{X: 3092, Y: 5295, Z: 0},
	}
)

func (b *soulsBane) syncHeads(p *game.Player) {
	heads := p81Attr(p, sbnHeadsAttr)
	for i := 0; i < 3; i++ {
		sbnSendVarbit(p, sbnVarbitTolDeadBase+i, boolInt(heads&(1<<i) != 0))
	}
}

func (b *soulsBane) spawnBrana(p *game.Player) {
	if !b.hasKind(p, "brana") {
		b.spawn(p, sbnBranaNPC, sbnBranaTile, 0, &sbnNpcMeta{kind: "brana", monsterID: sbnBranaNPC})
	}
}

func (b *soulsBane) ensureFinalNpcs(p *game.Player) {
	stage := b.stage(p)
	switch {
	case stage == sbnStageTolna:
		b.spawnBrana(p)
		if !b.hasKind(p, "head") {
			for i, id := range sbnTolnaHeads {
				b.spawn(p, id, sbnHeadTiles[i], 0,
					&sbnNpcMeta{kind: "head", monsterID: id, headIndex: i})
			}
		}
	case stage == sbnStageBodyDead || stage == sbnStageSaved:
		b.spawnBrana(p)
		if !b.hasKind(p, "tolna") {
			b.spawn(p, sbnTolnaNPC, sbnTolnaTile, 0,
				&sbnNpcMeta{kind: "tolna", monsterID: sbnTolnaNPC})
		}
	}
}

func (b *soulsBane) startFinalEncounter(p *game.Player) {
	b.quest.SetStage(p, sbnStageTolna)
	p.SetAttribute(sbnHeadsAttr, 0)
	b.syncHeads(p)
	p81Move(p, sbnFinalTile)
	b.ensureFinalNpcs(p)
	var brana *game.NPC
	for npc, meta := range b.owned[p] {
		if meta.kind == "brana" {
			brana = npc
		}
	}
	b.flatVariant(p, sbnBranaNPC, "finding-tolna", brana)
}

func (b *soulsBane) headKilled(p *game.Player, index int) {
	heads := p81Attr(p, sbnHeadsAttr) | (1 << index)
	p.SetAttribute(sbnHeadsAttr, heads)
	b.syncHeads(p)
	if heads&7 != 7 {
		return
	}
	b.removeKind(p, "head")
	if b.stage(p) == sbnStageTolna {
		b.quest.SetStage(p, sbnStageBodyDead)
	}
	b.ensureFinalNpcs(p)
	var tolna *game.NPC
	for npc, meta := range b.owned[p] {
		if meta.kind == "tolna" {
			tolna = npc
		}
	}
	b.rt.startTranscript(p, sbnTolnaNPC, sbnPage,
		"finding-tolna-after-defeating-tolna-s-body", tolna)
}

func (b *soulsBane) rescueTolna(p *game.Player) {
	b.clearOwned(p)
	sbnSendVarbit(p, sbnVarbitTolnaPres, 1)
	sbnSendVarbit(p, sbnVarbitLaunaPres, 1)
	if b.stage(p) < sbnStageSaved {
		b.quest.SetStage(p, sbnStageSaved)
	}
	p81Move(p, sbnSurfaceTile)
}

func (b *soulsBane) leaveToSurface(p *game.Player) {
	b.clearOwned(p)
	p81Move(p, sbnSurfaceTile)
}

// ---- moving between rooms ----

func (b *soulsBane) enterRoom(p *game.Player) {
	switch stage := b.stage(p); {
	case stage <= sbnStageRage:
		if stage == sbnStageRage {
			b.resetRageRoom(p)
		}
		p81Move(p, sbnRageTile)
	case stage == sbnStageRageDone:
		b.quest.SetStage(p, sbnStageFear)
		b.resetFearRoom(p)
		p81Move(p, sbnFearTile)
		b.voice(p, "room-of-fear")
	case stage == sbnStageFear:
		b.resetFearRoom(p)
		p81Move(p, sbnFearTile)
	case stage == sbnStageFearDone:
		b.quest.SetStage(p, sbnStageConfusion)
		b.resetConfusionRoom(p)
		p81Move(p, sbnConfusionTile)
		b.voice(p, "room-of-confusion")
	case stage == sbnStageConfusion:
		b.resetConfusionRoom(p)
		p81Move(p, sbnConfusionTile)
	case stage == sbnStageConfDone:
		b.quest.SetStage(p, sbnStageHopeless)
		b.resetHopelessRoom(p)
		p81Move(p, sbnHopelessTile)
		b.voice(p, "room-of-hopelessness")
	case stage == sbnStageHopeless:
		b.resetHopelessRoom(p)
		p81Move(p, sbnHopelessTile)
	case stage == sbnStageHopeDone:
		p81Move(p, sbnHopelessTile)
	case stage <= sbnStageSaved:
		b.ensureFinalNpcs(p)
		p81Move(p, sbnFinalTile)
	default:
		p81Move(p, sbnRageTile)
	}
}

func (b *soulsBane) descendRift(p *game.Player) {
	stage := b.stage(p)
	if stage < sbnStageStarted {
		p.SendMessage("You should speak to Launa first.")
		return
	}
	if stage >= sbnStageComplete {
		p81Move(p, sbnRageTile)
		b.api.EmitCustomEvent("diary:task", map[string]any{
			"player": p, "diary": "varrock",
			"task": "enter-the-tolna-dungeon-after-completing-a-soul",
		})
		return
	}
	if p81Attr(p, sbnRopeAttr) == 0 {
		if !p81Has(p, sbnRopeItem, 1) {
			p.SendMessage("You need a rope to climb down the rift.")
			return
		}
		p81Delete(p, sbnRopeItem, 1)
		p.SetAttribute(sbnRopeAttr, 1)
		sbnSendVarbit(p, sbnVarbitRiftRope, 1)
	}
	if stage == sbnStageStarted {
		b.quest.SetStage(p, sbnStageRage)
		b.voice(p, "room-of-rage")
	} else if stage == sbnStageFear {
		b.voice(p, "room-of-fear-re-entering-the-room-of-fear")
	}
	b.enterRoom(p)
}

func (b *soulsBane) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ItemID == sbnRopeItem &&
		(event.ObjectID == sbnRiftObj || event.ObjectID == sbnRiftBaseObj || sbnRiftChildObjs[event.ObjectID]) {
		event.Handled = true
		b.descendRift(event.Player)
	}
}

func sbnResolvedID(event *plugins.ObjectInteractionEvent) int {
	if event.Definition != nil && event.Definition.ID() != 0 {
		return event.Definition.ID()
	}
	return event.ObjectID
}

func (b *soulsBane) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	raw := event.ObjectID
	resolved := sbnResolvedID(event)
	stage := b.stage(p)
	switch {
	case raw == sbnRiftObj || raw == sbnRiftBaseObj || sbnRiftChildObjs[raw]:
		event.Handled = true
		b.descendRift(p)
	case raw == sbnRackBaseObj || sbnRackChildObjs[raw] || sbnRackChildObjs[resolved]:
		event.Handled = true
		if stage != sbnStageRage {
			p.SendMessage("You have no reason to take a weapon from the rack.")
			return
		}
		b.rt.startTranscript(p, sbnVoiceNPC, sbnPage, "room-of-rage-weapon-rack", nil)
	case sbnDarkHoleObjs[raw]:
		event.Handled = true
		b.lookInHole(p, event.Location)
	case raw == sbnAngerExitObj:
		event.Handled = true
		if stage < sbnStageRageDone {
			p.SendMessage("The tunnel is sealed by the anger of this place.")
			return
		}
		if stage == sbnStageRageDone {
			b.quest.SetStage(p, sbnStageFear)
			b.resetFearRoom(p)
			b.voice(p, "room-of-fear")
		} else if stage == sbnStageFear {
			b.resetFearRoom(p)
		}
		p81Move(p, sbnFearTile)
	case sbnFearExitObjs[raw]:
		event.Handled = true
		if stage < sbnStageFearDone {
			p.SendMessage("It is far too dark to go in there.")
			return
		}
		if stage == sbnStageFearDone {
			b.quest.SetStage(p, sbnStageConfusion)
			b.resetConfusionRoom(p)
			b.voice(p, "room-of-confusion")
		} else if stage == sbnStageConfusion {
			b.resetConfusionRoom(p)
		}
		p81Move(p, sbnConfusionTile)
	case sbnConfDoorBases[raw] || sbnConfDoorChildren[raw] || sbnConfDoorChildren[resolved]:
		event.Handled = true
		final := raw == 13912 || resolved == 13923 || resolved == 13924
		switch {
		case stage < sbnStageConfusion || !final:
			p.SendMessage("The door leads nowhere. How confusing.")
		case stage < sbnStageConfDone:
			p.SendMessage("The door is sealed tight.")
		default:
			if stage == sbnStageConfDone {
				b.quest.SetStage(p, sbnStageHopeless)
				b.resetHopelessRoom(p)
				b.voice(p, "room-of-hopelessness")
			} else if stage == sbnStageHopeless {
				b.resetHopelessRoom(p)
			}
			p81Move(p, sbnHopelessTile)
		}
	case raw == sbnRageLeaveObj:
		event.Handled = true
		b.voice(p, "room-of-rage-leaving-the-room")
	case raw == sbnFinalExitObj && stage == sbnStageHopeDone:
		event.Handled = true
		b.startFinalEncounter(p)
	case raw == sbnFearLeaveObj || raw == sbnConfLeaveObj || raw == sbnHopeLeaveObj ||
		raw == sbnFinalExitObj || raw == sbnRiftRopeObj:
		event.Handled = true
		b.leaveToSurface(p)
	}
}

func (b *soulsBane) handleFinalZone(event *plugins.ZoneEvent) {
	p := event.Player
	if p == nil {
		return
	}
	stage := b.stage(p)
	if stage < sbnStageHopeDone {
		p81Move(p, sbnPushbackTile)
		p.SendMessage("The bridge of hope has not appeared yet.")
		return
	}
	if stage > sbnStageHopeDone {
		b.ensureFinalNpcs(p)
	}
}

// ---- journal ----

func (b *soulsBane) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	head := []string{
		"<str>Launa asked me to find her husband Brana and her son Tolna in the</str>",
		"<str>rift east of Varrock.</str>",
	}
	switch {
	case stage >= sbnStageComplete:
		return append(head,
			"<str>I defeated the monsters of rage, fear, confusion and hopelessness,</str>",
			"<str>and Tolna was restored to his human form.</str>",
			"",
			"I may now train in <col=800000>Tolna's rift</col>.",
			"<col=ff0000>QUEST COMPLETE!</col>")
	case stage >= sbnStageSaved:
		return append(head,
			"<str>I saved Tolna and he returned to the surface.</str>",
			"",
			"I should talk to <col=800000>Tolna</col> by the rift to finish up.")
	case stage >= sbnStageBodyDead:
		return append(head,
			"<str>I defeated Tolna's monstrous body and he became human again.</str>",
			"",
			"I should talk to <col=800000>Tolna</col>.")
	case stage >= sbnStageTolna:
		return append(head,
			"<str>I crossed the bridge of hope and found Brana with Tolna's body.</str>",
			"",
			"I must defeat the three heads of <col=800000>Tolna</col>.")
	case stage >= sbnStageHopeDone:
		return append(head,
			"<str>I overcame hopelessness and a bridge of hope appeared.</str>",
			"",
			"I should cross the <col=800000>bridge of hope</col> and face Tolna.")
	case stage >= sbnStageHopeless:
		return append(head,
			"",
			"I am in the room of hopelessness.",
			"Hopeless creatures defeated: "+itoa(p81Attr(p, sbnHopeTallyAttr))+"/5.",
			"Each must be killed three times to fully die.")
	case stage >= sbnStageConfDone:
		return append(head,
			"",
			"I overcame confusion and only one door remains.",
			"I should go through the <col=800000>final door</col>.")
	case stage >= sbnStageConfusion:
		return append(head,
			"",
			"I am in the room of confusion.",
			"Real confusion beasts defeated: "+itoa(p81Attr(p, sbnConfTallyAttr))+"/5.",
			"Only one beast is real; illusions vanish after a few hits.")
	case stage >= sbnStageFearDone:
		return append(head,
			"",
			"I overcame fear and an exit has been illuminated.",
			"I should enter the <col=800000>lit hole</col>.")
	case stage >= sbnStageFear:
		return append(head,
			"",
			"I am in the room of fear.",
			"Fear reapers defeated: "+itoa(p81Attr(p, sbnFearTallyAttr))+"/5.",
			"I should search the <col=800000>dark holes</col>.")
	case stage >= sbnStageRageDone:
		return append(head,
			"<str>I overcame the room of anger.</str>",
			"",
			"I should head through the tunnel to the east.")
	case stage >= sbnStageRage:
		return append(head,
			"",
			"I am in the room of anger.",
			"Rage level: "+itoa(p81Attr(p, sbnRageKillsAttr))+"/8 defeats.",
			"I should take a weapon from the <col=800000>weapon rack</col> and slay the monsters.")
	case stage >= sbnStageStarted:
		return []string{
			"I agreed to help <col=800000>Launa</col> find her husband Brana and her",
			"son Tolna in the rift east of Varrock.",
			"",
			"I need a <col=800000>rope</col> to climb down into the rift.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Launa</col>",
		"at the rift east of <col=800000>Varrock</col>, south of the Earth Altar.",
		"",
		"I will need a <col=800000>rope</col> and a weapon.",
		"",
		"There are no requirements for this quest.",
	}
}

// ---- login / state ----

func (b *soulsBane) syncVarbits(p *game.Player) {
	stage := b.stage(p)
	sbnSendVarbit(p, sbnVarbitStage, stage)
	sbnSendVarbit(p, sbnVarbitFearDoor, p81Attr(p, sbnFearHoleAttr))
	b.syncConfusionDoors(p)
	sbnSendVarbit(p, sbnVarbitFearTally, p81Attr(p, sbnFearTallyAttr))
	sbnSendVarbit(p, sbnVarbitHopeBridge, boolInt(stage >= sbnStageHopeDone))
	sbnSendVarbit(p, sbnVarbitHopeTally, p81Attr(p, sbnHopeTallyAttr))
	sbnSendVarbit(p, sbnVarbitHopeMonMes, p81Attr(p, sbnHopeTallyAttr))
	b.syncHeads(p)
	sbnSendVarbit(p, sbnVarbitTolnaPres, boolInt(stage >= sbnStageSaved))
	sbnSendVarbit(p, sbnVarbitLaunaPres, boolInt(stage >= sbnStageSaved))
	sbnSendVarbit(p, sbnVarbitAngerFlame, boolInt(stage >= sbnStageRageDone))
	b.syncWeaponVarbit(p)
	sbnSendVarbit(p, sbnVarbitFearExitLit, boolInt(stage >= sbnStageFearDone))
	sbnSendVarbit(p, sbnVarbitRiftRope, p81Attr(p, sbnRopeAttr))
	sbnSendVarbit(p, sbnVarbitFearMonsPres, 0)
	damage := p81Attr(p, sbnRageKillsAttr) * 500
	if damage > 4095 {
		damage = 4095
	}
	sbnSendVarbit(p, sbnVarbitAngerDamage, damage)
	sbnSendVarbit(p, sbnVarbitAngerSpecial, boolInt(stage >= sbnStageRageDone))
}

func (b *soulsBane) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p == nil {
		return
	}
	b.rt.refreshQuestList(p, false)
	b.syncVarbits(p)
	at := p.Location()
	inCave := at.X >= 3000 && at.X <= 3140 && at.Y >= 5170 && at.Y <= 5310
	stage := b.stage(p)
	if inCave && stage >= sbnStageStarted && stage < sbnStageComplete {
		if stage == sbnStageTolna {
			b.quest.SetStage(p, sbnStageHopeDone)
		}
		p81Move(p, sbnSurfaceTile)
	}
}

func (b *soulsBane) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event.Player != nil {
		b.clearOwned(event.Player)
	}
}

func (b *soulsBane) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if b.stage(p) == sbnStageTolna {
		b.quest.SetStage(p, sbnStageHopeDone)
	}
	b.clearOwned(p)
}

func registerSoulsBane(rt *runtime, api *plugins.Api) *soulsBane {
	b := &soulsBane{
		rt: rt, api: api,
		random: rand.Float64,
		owned:  map[*game.Player]map[*game.NPC]*sbnNpcMeta{},
		meta:   map[*game.NPC]*sbnNpcMeta{},
		owner:  map[*game.NPC]*game.Player{},
	}
	api.PersistAttribute(sbnWeaponBitsAttr, nil)
	api.PersistAttribute(sbnRageKillsAttr, nil)
	api.PersistAttribute(sbnFearTallyAttr, nil)
	api.PersistAttribute(sbnFearHoleAttr, nil)
	api.PersistAttribute(sbnRopeAttr, nil)
	api.PersistAttribute(sbnConfTallyAttr, nil)
	api.PersistAttribute(sbnHopeTallyAttr, nil)
	api.PersistAttribute(sbnHeadsAttr, nil)
	b.quest = rt.registerQuest(api, QuestDef{
		Key:             "a_souls_bane",
		Name:            sbnPage,
		VarpID:          sbnVarp,
		HasVarp:         true,
		VarbitID:        sbnVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(sbnStageStarted),
		CompletionValue: intPtr(sbnStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillDefence, Amount: 500, Label: "Defence"},
			{SkillID: game.SkillHitpoints, Amount: 500, Label: "Hitpoints"},
		},
		RewardItemID:    intPtr(sbnCoinsItem),
		RewardItemLabel: "500 Coins",
		OtherRewards:    []string{"Access to Tolna's rift for combat training"},
		BuildJournal:    b.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			giveReward(p, sbnCoinsItem, 499)
			p.Skills().AddExperiences(game.SkillDefence, 500)
			p.Skills().AddExperiences(game.SkillHitpoints, 500)
		},
	})

	api.OnNpcDialogueVariant(b.selectVariant)
	api.OnCustomEvent("npc-dialogue:hook", b.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", b.handleDialogueAction)
	api.OnNpcInteraction("Tolna", map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.talkTolna,
	})
	api.OnObjectInteraction(b.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(b.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcDeath(b.handleNpcDeath)
	api.OnNpcBeforeDeath(b.handleNpcBeforeDeath)
	api.OnCombatHitDamage(b.handleHitDamage)
	api.OnZoneEnter(&plugins.Zone{MinX: 3013, MaxX: 3039, MinY: 5185, MaxY: 5190, Levels: []int{0}}, b.handleFinalZone)
	api.OnPlayerLogin(b.handleLogin)
	api.OnPlayerLogout(b.handleLogout)
	api.OnPlayerDeath(b.handlePlayerDeath)
	return b
}
