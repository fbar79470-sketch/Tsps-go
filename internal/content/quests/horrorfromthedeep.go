package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Horror from the Deep (HorrorFromTheDeep.Quest.js, 910
// lines, members). Words come from the "Horror from the Deep"
// transcript page; this plugin supplies the variant selector
// for Larrissa (4425/4426), Jossik (4423/4424) and Gunnjorn
// (2153), the prose-condition answers (bookcase space), the
// start hook, the bridge plank hand-in, the lighthouse
// door/key, the strange-wall rune/sword/arrow offerings, the
// lighting-mechanism repairs, and the dagannoth -> dagannoth
// mother boss progression that completes the quest.
//
// Stages (varbit 34, bits 0-10 of varp 351): 1 started, 2
// entered the lighthouse, 4 lighthouse repaired, 5 dagannoth
// defeated, 10 complete. Progress beyond the stage (bridge
// halves, key, door, tar/glass/light, wall offerings) lives
// in the persisted "quest.horror_from_the_deep.flags"
// bitmask.
//
// Travel is explicit: the ground-floor iron ladder drops into
// the basement, the basement's foyer ladders (4485/4413) drop
// into the dagannoth dungeon at 2515,4632 where Jossik (4424)
// sits, and each ladder climbs back the way it came.
//
// The mother cycles through its six documented weaknesses
// every 30 game ticks. Upstream gates damage in
// onNpcHitModify, which Go has not ported; the same gate runs
// on OnCombatHitDamage (combat type + PendingHit spell),
// zeroing the rolled damage unless the weakness matches.
// Gaps (upstream's own): the basalt-rock and broken-bridge
// jumps, the lighthouse shop, god-book reclaim and the
// post-quest bookcase are not simulated; sword/arrow wall
// offerings are matched by item name.

const (
	horrorPage              = "Horror from the Deep"
	horrorVarbit            = 34
	horrorStageStarted      = 1
	horrorStageEntered      = 2
	horrorStageRepaired     = 4
	horrorStageDefeated     = 5
	horrorStageComplete     = 10
	horrorStartHook         = "quest:horror-from-the-deep:start"
	horrorSpawnJrActionID   = "fhKQH9"
	horrorSpawnMotherAction = "yh8sGI"
	horrorCompleteActionID  = "a0mVSp"
	horrorMotherKilledVar   = "upon-killing-the-dagannoth-mother"
	horrorFlagsAttr         = "quest.horror_from_the_deep.flags"
	horrorBridgeNails       = 30
	horrorMotherPhaseTicks  = 30
)

const (
	larrissaNPCID       = 4425
	larrissa2NPCID      = 4426
	jossikNPCID         = 4423
	jossikDungeonNPCID  = 4424
	gunnjornNPCID       = 2153
	dagannothJrNPCID    = 979
	dagannothMotherID   = 988
	lighthouseDoorID    = 4577
	horrorBookcaseID    = 4617
	brokenBridgeID      = 4615
	brokenBridge2ID     = 4616
	caveLadderID        = 4485
	ironLadderID        = 4380
	ironLadder2ID       = 4383
	ironLadder3ID       = 4412
	ironLadder4ID       = 4413
	lighthouseKeyItemID = 3848
	rustyCasketItemID   = 3849
	swampTarItemID      = 1939
	moltenGlassItemID   = 1775
	horrorManualItemID  = 3847
	horrorDiaryItemID   = 3846
	horrorJournalItemID = 3845
)

var (
	lightingMechanismIDs = map[int]bool{4587: true, 4588: true, 4589: true, 4590: true}
	strangeWallMidIDs    = map[int]bool{4543: true, 4544: true}
	strangeWallFarIDs    = map[int]bool{4545: true, 4546: true}
	horrorBridgeIDs      = map[int]bool{brokenBridgeID: true, brokenBridge2ID: true}
	groundLadderIDs      = map[int]bool{ironLadderID: true, ironLadder2ID: true}
	foyerLadderIDs       = map[int]bool{caveLadderID: true, ironLadder4ID: true}
)

var (
	horrorBasementLanding   = game.Location{X: 2519, Y: 9995, Z: 0}
	horrorLighthouseLanding = game.Location{X: 2508, Y: 3645, Z: 0}
	horrorFoyerLanding      = game.Location{X: 2515, Y: 10005, Z: 0}
	horrorDungeonLanding    = game.Location{X: 2515, Y: 4632, Z: 0}
	horrorDoorTile          = game.Location{X: 2509, Y: 3636, Z: 0}
)

const (
	horrorFlagBridgeLeft  = 1 << 0
	horrorFlagBridgeRight = 1 << 1
	horrorFlagKeyGiven    = 1 << 2
	horrorFlagDoorUnlock  = 1 << 3
	horrorFlagTar         = 1 << 4
	horrorFlagGlass       = 1 << 5
	horrorFlagLight       = 1 << 6
	horrorFlagWallAir     = 1 << 7
	horrorFlagWallWater   = 1 << 8
	horrorFlagWallEarth   = 1 << 9
	horrorFlagWallFire    = 1 << 10
	horrorFlagWallSword   = 1 << 11
	horrorFlagWallArrow   = 1 << 12
	horrorFlagBookClaimed = 1 << 13
)

// horrorCompletedFlags is every step's flag; the post-quest
// god-book claim is not a step.
const horrorCompletedFlags = horrorFlagBridgeLeft | horrorFlagBridgeRight |
	horrorFlagKeyGiven | horrorFlagDoorUnlock | horrorFlagTar | horrorFlagGlass |
	horrorFlagLight | horrorFlagWallAir | horrorFlagWallWater | horrorFlagWallEarth |
	horrorFlagWallFire | horrorFlagWallSword | horrorFlagWallArrow

var horrorWallBits = []int{
	horrorFlagWallAir, horrorFlagWallWater, horrorFlagWallEarth,
	horrorFlagWallFire, horrorFlagWallSword, horrorFlagWallArrow,
}

type horrorWallRune struct {
	itemID  int
	bit     int
	place   string
	already string
}

var horrorWallRunes = []horrorWallRune{
	{556, horrorFlagWallAir, "You place an air rune into the slot in the wall.", "There is no space to put an air rune into the wall."},
	{555, horrorFlagWallWater, "You place a water rune into the slot in the wall.", "There is no space to put a water rune into the wall."},
	{557, horrorFlagWallEarth, "You place an earth rune into the slot in the wall.", "There is no space to put an earth rune into the wall."},
	{554, horrorFlagWallFire, "You place a fire rune into the slot in the wall.", "There is no space to put a fire rune into the wall."},
}

var horrorSwordNamePattern = regexp.MustCompile(`(sword|scimitar|dagger|claws?|whip|halberd|spear|mace|battleaxe|\baxe\b|scythe|excalibur|silverlight)`)

var horrorBookActions = map[string]int{
	"v-MHfA": horrorManualItemID,
	"LZ1XXE": horrorDiaryItemID,
	"awYSNR": horrorJournalItemID,
}

var horrorGodBookActions = map[string]int{
	"wZLOyL": 3839,
	"UDtF8K": 3841,
	"frpSFr": 3843,
}

type horrorMotherPhase struct {
	colour   string
	weakness string
	npcID    int
	overhead string
}

// horrorMotherPhases transcribes MOTHER_PHASES: the cached
// recolour forms 983-988 are white, blue, orange, brown, red
// and green in cycle order.
var horrorMotherPhases = []horrorMotherPhase{
	{"white", "air", 983, "Tktktktktktkt"},
	{"blue", "water", 984, "Krrrrrrk"},
	{"orange", "melee", 986, "Chkhkhkhkhk"},
	{"brown", "earth", 988, "Krrrrrrssssssss"},
	{"red", "fire", 985, "Sssssrrrkkkkk"},
	{"green", "ranged", 987, "Krkrkrkrkrkrkrkr"},
}

var horrorElementalSpells = map[int]string{
	1152: "air", 1160: "air", 1172: "air", 1183: "air", 21876: "air",
	1154: "water", 1163: "water", 1175: "water", 1185: "water", 21877: "water",
	1156: "earth", 1166: "earth", 1177: "earth", 1188: "earth", 21878: "earth",
	1158: "fire", 1169: "fire", 1181: "fire", 1189: "fire", 21879: "fire",
}

type horrorMotherState struct {
	npc   *game.NPC
	ticks int
	phase int
}

type horror struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	bosses  map[*game.Player]*game.NPC
	mothers map[*game.Player]*horrorMotherState
}

// flags reads the persisted flags; a completed account has
// every step's flag, however the quest was completed.
func (h *horror) flags(p *game.Player) int {
	flags := p81Attr(p, horrorFlagsAttr)
	if h.quest != nil && h.quest.IsComplete(p) {
		flags |= horrorCompletedFlags
	}
	return flags
}

func (h *horror) hasFlag(p *game.Player, bit int) bool {
	return h.flags(p)&bit != 0
}

func (h *horror) bridgesFixed(p *game.Player) bool {
	return h.hasFlag(p, horrorFlagBridgeLeft) && h.hasFlag(p, horrorFlagBridgeRight)
}

func (h *horror) wallComplete(p *game.Player) bool {
	for _, bit := range horrorWallBits {
		if !h.hasFlag(p, bit) {
			return false
		}
	}
	return true
}

var horrorAuxFlags = []struct{ varbit, flag int }{
	{36, horrorFlagBridgeLeft}, {37, horrorFlagBridgeRight},
	{38, horrorFlagKeyGiven}, {39, horrorFlagDoorUnlock},
	{46, horrorFlagTar}, {47, horrorFlagGlass}, {48, horrorFlagLight},
	{43, horrorFlagWallAir}, {41, horrorFlagWallWater},
	{42, horrorFlagWallEarth}, {40, horrorFlagWallFire},
	{44, horrorFlagWallSword}, {45, horrorFlagWallArrow},
}

func (h *horror) syncAux(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	for _, aux := range horrorAuxFlags {
		value := 0
		if h.hasFlag(p, aux.flag) {
			value = 1
		}
		sender.SendVarbit(aux.varbit, value)
	}
	door := 0
	if h.wallComplete(p) {
		door = 1
	}
	sender.SendVarbit(35, door)
}

func (h *horror) setFlag(p *game.Player, bit int) {
	// The saved flags only: the completed flags flags()
	// derives are never written back.
	p.SetAttribute(horrorFlagsAttr, p81Attr(p, horrorFlagsAttr)|bit)
	h.syncAux(p)
}

func horrorJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	// The journal reads flags through a throwaway view: the
	// BuildJournal shape carries no quest instance.
	h := &horror{quest: q}
	if stage >= horrorStageComplete {
		return []string{
			"<str>I travelled to the isolated lighthouse north of the</str>",
			"<str>Barbarian Outpost and helped Larrissa find Jossik.</str>",
			"<str>I repaired the lighthouse light and slew the sea</str>",
			"<str>monsters beneath it.</str>",
			"",
			"<str>I can now buy god books from Jossik.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Larrissa</col>",
			"at the <col=800000>Lighthouse</col> north of the",
			"<col=800000>Barbarian Outpost</col>.",
			"",
			"I need 35 <col=800000>Agility</col> and Alfred Grimhand's Barcrawl.",
		}
	}
	lines := []string{"Larrissa is very worried about her boyfriend Jossik."}
	if h.bridgesFixed(p) {
		lines = append(lines, "<str>I have repaired the broken bridge to Rellekka.</str>")
	} else {
		lines = append(lines, "I need to repair the bridge with two planks, a hammer and steel nails.")
	}
	if p81Has(p, lighthouseKeyItemID, 1) || h.hasFlag(p, horrorFlagDoorUnlock) {
		lines = append(lines, "<str>I have the lighthouse key from Gunnjorn.</str>")
	} else {
		lines = append(lines, "I need to get the lighthouse key from <col=800000>Gunnjorn</col>.")
	}
	if stage >= horrorStageEntered {
		lines = append(lines, "I must repair the lighthouse light:")
		if h.hasFlag(p, horrorFlagTar) {
			lines = append(lines, "<str>The torch has been re-tarred.</str>")
		} else {
			lines = append(lines, "Use swamp tar on the lighting mechanism.")
		}
		if h.hasFlag(p, horrorFlagGlass) {
			lines = append(lines, "<str>The lens has been repaired.</str>")
		} else {
			lines = append(lines, "Use molten glass on the lighting mechanism.")
		}
		if h.hasFlag(p, horrorFlagLight) {
			lines = append(lines, "<str>The torch has been lit.</str>")
		} else {
			lines = append(lines, "Light the torch with a tinderbox.")
		}
	}
	if stage >= horrorStageRepaired {
		if h.wallComplete(p) {
			lines = append(lines, "<str>The strange wall is open.</str>")
		} else {
			lines = append(lines, "I must put the four elemental runes, a sword and an arrow into the strange wall.")
		}
	}
	if stage >= horrorStageDefeated {
		lines = append(lines, "I must defeat the dagannoth mother to save Jossik!")
	}
	return lines
}

func horrorReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	p.Skills().AddExperiences(game.SkillMagic, 4662)
	p.Skills().AddExperiences(game.SkillStrength, 4662)
	p.Skills().AddExperiences(game.SkillRanged, 4662)
}

func (h *horror) larrissaVariant(p *game.Player) string {
	stage := h.quest.GetStage(p)
	switch {
	case stage >= horrorStageComplete:
		return "after-horror-from-the-deep"
	case stage >= horrorStageDefeated:
		return "upon-killing-the-dagannoth-or-talking-to-jossik-talking-to-larrissa-after-killing-the-dagannoth"
	case stage >= horrorStageRepaired:
		return "returning-to-larrissa-talking-to-larrissa-outside"
	case stage >= horrorStageEntered:
		return "talking-to-larrissa-inside-the-lighthouse"
	case stage >= horrorStageStarted:
		unlocked := h.hasFlag(p, horrorFlagDoorUnlock)
		if h.bridgesFixed(p) && (p81Has(p, lighthouseKeyItemID, 1) || unlocked) {
			return "returning-with-the-key-or-door-unlocked-and-the-bridge-repaired"
		}
		if h.bridgesFixed(p) {
			return "getting-the-key-returning-to-larrissa-after-repairing-the-bridge-but-without-the-key"
		}
		if p81Has(p, lighthouseKeyItemID, 1) {
			return "getting-the-key-returning-the-key-to-larrissa-before-repairing-the-bridge"
		}
		return "starting-off-talking-to-her-again"
	default:
		return "starting-off"
	}
}

func (h *horror) jossikVariant(p *game.Player, npcID int) string {
	stage := h.quest.GetStage(p)
	if stage >= horrorStageComplete {
		if h.hasFlag(p, horrorFlagBookClaimed) {
			return ""
		}
		return "initial-dialogue-after-horror-from-the-deep"
	}
	if npcID != jossikDungeonNPCID {
		return ""
	}
	if stage >= horrorStageDefeated {
		return "upon-killing-the-dagannoth-or-talking-to-jossik"
	}
	if stage >= horrorStageRepaired {
		return "talking-to-jossik-in-the-basement"
	}
	return ""
}

func (h *horror) gunnjornVariant(p *game.Player) string {
	if h.quest.GetStage(p) != horrorStageStarted {
		return ""
	}
	if p81Has(p, lighthouseKeyItemID, 1) {
		return ""
	}
	if h.hasFlag(p, horrorFlagKeyGiven) {
		return "getting-the-key-after-obtaining-the-key"
	}
	return "getting-the-key"
}

func (h *horror) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	var variant string
	switch {
	case ctx.NpcID == larrissaNPCID || ctx.NpcID == larrissa2NPCID:
		variant = h.larrissaVariant(ctx.Player)
	case ctx.NpcID == jossikNPCID || ctx.NpcID == jossikDungeonNPCID:
		variant = h.jossikVariant(ctx.Player, ctx.NpcID)
	case ctx.NpcID == gunnjornNPCID:
		variant = h.gunnjornVariant(ctx.Player)
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(horrorPage, variant)
}

// talkToGunnjorn plays the key variant with the inapplicable
// inventory branch dropped (the transcript carries both prose
// branches as plain action steps).
func (h *horror) talkToGunnjorn(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	variant := h.gunnjornVariant(p)
	if variant == "" {
		return false
	}
	roomy := p81FreeSlots(p) >= 1
	h.rt.startTranscriptSelect(p, gunnjornNPCID, horrorPage, variant, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			out := steps[:0]
			for _, step := range steps {
				if roomy && (step.ID == "RSeXNc" || step.ID == "zQMARq") {
					continue
				}
				if !roomy && (step.ID == "Wh6Z8x" || step.ID == "fpqzrz") {
					continue
				}
				out = append(out, step)
			}
			return out
		})
	return true
}

func horrorLadderMove(objectID int, loc game.Location) (game.Location, bool, bool) {
	if groundLadderIDs[objectID] && loc.X >= 2500 && loc.X <= 2520 && loc.Y >= 3635 && loc.Y <= 3655 {
		return horrorBasementLanding, false, true
	}
	if objectID == ironLadder3ID {
		if loc.Y > 9000 {
			return horrorLighthouseLanding, true, true
		}
		return horrorFoyerLanding, true, true
	}
	if foyerLadderIDs[objectID] {
		if loc.Y > 9000 {
			return horrorDungeonLanding, false, true
		}
		return horrorFoyerLanding, true, true
	}
	return game.Location{}, false, false
}

func (h *horror) handleLadderClaim(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled || request.Object == nil {
		return
	}
	destination, up, isLadder := horrorLadderMove(request.ObjectID, request.Object.Location())
	if !isLadder {
		return
	}
	request.Handled = true
	if h.quest.GetStage(request.Player) < horrorStageRepaired {
		request.Player.SendMessage("You must fix the lighthouse before any ships crash!")
		return
	}
	name := "ladders:climbDown"
	if up {
		name = "ladders:climbUp"
	}
	h.rt.emitEvent(name, &ladders.ClimbEvent{
		Player:      request.Player,
		Object:      request.Object,
		ObjectID:    request.ObjectID,
		Destination: &destination,
	})
}

func (h *horror) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if event.NpcID != jossikNPCID && event.NpcID != jossikDungeonNPCID {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	if strings.Contains(value, "rusty casket") {
		hasCasket := p81Has(p, rustyCasketItemID, 1)
		if strings.Contains(value, "does not have") {
			return p81Answer(!hasCasket)
		}
		if strings.Contains(value, "stored somewhere") {
			return p81Answer(false)
		}
		return p81Answer(hasCasket)
	}
	if strings.Contains(value, "dropped it after obtaining it") {
		return p81Answer(!p81Has(p, rustyCasketItemID, 1))
	}
	if strings.Contains(value, "full inventory") {
		return p81Answer(p81FreeSlots(p) == 0)
	}
	if !strings.Contains(value, "inventory space") {
		return nil
	}
	slots := p81FreeSlots(p)
	switch {
	case strings.Contains(value, "three open inventory spaces"):
		return p81Answer(slots < 3)
	case strings.Contains(value, "space for all three"):
		return p81Answer(slots >= 3)
	case strings.Contains(value, "does not have an open inventory space"):
		return p81Answer(slots < 1)
	case strings.Contains(value, "does have inventory space"):
		return p81Answer(slots >= 1)
	}
	return nil
}

func (h *horror) barcrawlComplete(p *game.Player) bool {
	quest := h.rt.questByKey("alfred-grimhands-barcrawl")
	return quest != nil && quest.IsComplete(p)
}

func (h *horror) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != larrissaNPCID && event.NPCID != larrissa2NPCID {
		return
	}
	if event.Hook != horrorStartHook {
		return
	}
	p := event.Player
	if h.quest.GetStage(p) >= horrorStageStarted {
		return
	}
	if p.Skills().MaxLevel(game.SkillAgility) < 35 {
		event.End = true
		p.SendMessage("You need an Agility level of at least 35 to start this quest.")
		return
	}
	if !h.barcrawlComplete(p) {
		event.End = true
		p.SendMessage("You need to complete Alfred Grimhand's Barcrawl to start this quest.")
		return
	}
	h.quest.SetStage(p, horrorStageStarted)
}

func (h *horror) spawnAtPlayer(p *game.Player, npcID int) {
	h.clearBoss(p)
	loc := p.Location()
	npc := p81SpawnOwner(h.api, npcID, game.Location{X: loc.X + 1, Y: loc.Y, Z: loc.Z}, p)
	if npc == nil {
		return
	}
	npc.SetOwner(p)
	if h.bosses == nil {
		h.bosses = map[*game.Player]*game.NPC{}
	}
	h.bosses[p] = npc
	if npcID == dagannothMotherID {
		state := &horrorMotherState{npc: npc}
		if h.mothers == nil {
			h.mothers = map[*game.Player]*horrorMotherState{}
		}
		h.mothers[p] = state
		npc.SetNpcTransformationID(horrorMotherPhases[state.phase].npcID)
		h.startMotherPhaseTask(p, state)
	}
}

func (h *horror) clearBoss(p *game.Player) {
	if p == nil {
		return
	}
	if tracked := h.bosses[p]; tracked != nil && h.api != nil {
		h.api.RemoveNpc(tracked)
	}
	delete(h.bosses, p)
	delete(h.mothers, p)
	if h.quest == nil || h.quest.GetStage(p) < horrorStageRepaired {
		return
	}
	if h.rt == nil || h.rt.npcsFunc == nil {
		return
	}
	for _, npc := range h.rt.npcsFunc() {
		if npc == nil || npc.Owner() != p {
			continue
		}
		if npc.ID != dagannothJrNPCID && npc.ID != dagannothMotherID {
			continue
		}
		if npc.Location().IsWithinDistance(p.Location(), 32) && h.api != nil {
			h.api.RemoveNpc(npc)
		}
	}
}

func (h *horror) motherPhaseFor(npc *game.NPC) *horrorMotherState {
	if npc == nil {
		return nil
	}
	owner := npc.Owner()
	if owner == nil {
		return nil
	}
	if state := h.mothers[owner]; state != nil && state.npc == npc {
		return state
	}
	return nil
}

func (h *horror) startMotherPhaseTask(p *game.Player, state *horrorMotherState) {
	h.rt.p81Every(state, func() bool {
		if h.mothers[p] != state || h.quest.GetStage(p) >= horrorStageComplete ||
			state.npc.Owner() != p || !state.npc.IsRegistered() {
			return false
		}
		state.ticks++
		if state.ticks < horrorMotherPhaseTicks {
			return true
		}
		state.ticks = 0
		state.phase = (state.phase + 1) % len(horrorMotherPhases)
		phase := horrorMotherPhases[state.phase]
		state.npc.SetNpcTransformationID(phase.npcID)
		state.npc.ForceChat(phase.overhead)
		p.SendMessage("The Dagannoth changes to " + phase.colour + "...")
		return true
	})
}

// motherHit is the weakness gate (upstream onNpcHitModify,
// unported in Go; OnCombatHitDamage carries the same facts).
func (h *horror) motherHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	state := h.motherPhaseFor(npc)
	if state == nil {
		return
	}
	if event.Attacker.AsPlayer() != npc.Owner() {
		return
	}
	phase := horrorMotherPhases[state.phase]
	weakness := ""
	switch event.CombatType {
	case plugins.CombatTypeMelee:
		weakness = "melee"
	case plugins.CombatTypeRanged:
		weakness = "ranged"
	case plugins.CombatTypeMagic:
		if hit, ok := event.Hit.(*game.PendingHit); ok && hit != nil && hit.Spell() != nil {
			weakness = horrorElementalSpells[hit.Spell().SpellID()]
		}
	}
	if weakness != phase.weakness {
		if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
			damage.SetDamage(0)
		}
	}
}

func (h *horror) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	if npcID == gunnjornNPCID && (stepID == "Wh6Z8x" || stepID == "fpqzrz") {
		if !p81Has(p, lighthouseKeyItemID, 1) {
			p81Give(p, lighthouseKeyItemID, 1)
			if p81Has(p, lighthouseKeyItemID, 1) {
				h.setFlag(p, horrorFlagKeyGiven)
			}
		}
		return
	}
	if npcID == jossikDungeonNPCID && stepID == horrorSpawnJrActionID {
		if h.quest.GetStage(p) < horrorStageRepaired || h.quest.GetStage(p) >= horrorStageDefeated {
			return
		}
		h.spawnAtPlayer(p, dagannothJrNPCID)
		return
	}
	if npcID == jossikDungeonNPCID && stepID == horrorSpawnMotherAction {
		if h.quest.GetStage(p) < horrorStageDefeated || h.quest.IsComplete(p) {
			return
		}
		h.spawnAtPlayer(p, dagannothMotherID)
		return
	}
	if stepID == horrorCompleteActionID {
		if !h.quest.IsComplete(p) {
			h.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	if godBook, ok := horrorGodBookActions[stepID]; ok {
		event.Handled = true
		if h.hasFlag(p, horrorFlagBookClaimed) {
			return
		}
		if p81Has(p, rustyCasketItemID, 1) {
			p81Delete(p, rustyCasketItemID, 1)
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need an open inventory space to take the book.")
			return
		}
		p81Give(p, godBook, 1)
		h.setFlag(p, horrorFlagBookClaimed)
		return
	}
	if book, ok := horrorBookActions[stepID]; ok {
		if p81FreeSlots(p) >= 1 {
			p81Give(p, book, 1)
		}
		return
	}
	if stepID == "yT1TRy" {
		if p81FreeSlots(p) < 3 {
			return
		}
		p81Give(p, horrorManualItemID, 1)
		p81Give(p, horrorDiaryItemID, 1)
		p81Give(p, horrorJournalItemID, 1)
	}
}

func (h *horror) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	if mother := h.motherPhaseFor(event.NPC); mother != nil {
		owner := event.NPC.Owner()
		if p != owner || h.mothers[owner] != mother {
			return
		}
		delete(h.mothers, owner)
		if h.bosses[owner] == event.NPC {
			delete(h.bosses, owner)
		}
		if h.quest.GetStage(owner) >= horrorStageDefeated && !h.quest.IsComplete(owner) {
			h.quest.Complete(owner, CompleteOptions{})
			p81Move(owner, game.Location{X: 2514, Y: 3627, Z: 0})
			h.rt.startTranscriptSelect(owner, jossikDungeonNPCID, horrorPage, horrorMotherKilledVar, nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					out := steps[:0]
					for _, step := range steps {
						if step.Type != "action" {
							out = append(out, step)
						}
					}
					return out
				})
		}
		return
	}
	if h.bosses[p] != event.NPC || event.NPC.Owner() != p {
		return
	}
	delete(h.bosses, p)
	if state := h.mothers[p]; state != nil && state.npc == event.NPC {
		delete(h.mothers, p)
	}
	if event.NpcID == dagannothJrNPCID && h.quest.GetStage(p) == horrorStageRepaired {
		h.quest.SetStage(p, horrorStageDefeated)
	}
}

func (h *horror) handleLighthouseDoor(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	from := p.Location()
	tile := horrorDoorTile
	loc := event.Location
	if loc.X != tile.X || loc.Y != tile.Y || loc.Z != tile.Z ||
		from.X != tile.X || from.Z != tile.Z ||
		(from.Y != tile.Y-1 && from.Y != tile.Y) {
		return
	}
	event.Handled = true
	if h.quest.GetStage(p) < horrorStageEntered {
		if !h.hasFlag(p, horrorFlagDoorUnlock) {
			if p81Has(p, lighthouseKeyItemID, 1) {
				p81Delete(p, lighthouseKeyItemID, 1)
				h.setFlag(p, horrorFlagDoorUnlock)
				p.SendMessage("You unlock the Lighthouse front door.")
			} else {
				p.SendMessage("This door is locked securely shut.")
			}
			return
		}
		if !h.bridgesFixed(p) {
			p.SendMessage("Please adventurer... We are both curious as to what has happened in that lighthouse, but you need to fix the bridge for me!")
			return
		}
		h.quest.SetStage(p, horrorStageEntered)
	}
	landingY := tile.Y - 1
	if from.Y < tile.Y {
		landingY = tile.Y
	}
	p81Move(p, game.Location{X: tile.X, Y: landingY, Z: tile.Z})
}

func (h *horror) handleBookcase(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	var books []int
	for _, book := range []int{horrorManualItemID, horrorDiaryItemID, horrorJournalItemID} {
		if !p81Has(p, book, 1) {
			books = append(books, book)
		}
	}
	if len(books) == 0 {
		p.SendMessage("There is nothing else of interest here.")
		return
	}
	if p81FreeSlots(p) < len(books) {
		p.SendMessage("You do not have enough room to take all three.")
		return
	}
	for _, book := range books {
		p81Give(p, book, 1)
	}
	p.SendMessage("You take the books from the bookcase.")
}

func horrorSign(n int) int {
	if n > 0 {
		return 1
	}
	if n < 0 {
		return -1
	}
	return 0
}

func (h *horror) handleFarStrangeDoor(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if !h.wallComplete(p) {
		event.Handled = true
		p.SendMessage("You cannot see any way to move this part of the wall...")
		return
	}
	from := p.Location()
	wall := event.Location
	event.Handled = true
	p81Move(p, game.Location{
		X: wall.X + horrorSign(wall.X-from.X),
		Y: wall.Y + horrorSign(wall.Y-from.Y),
		Z: from.Z,
	})
	p.SendMessage("You pass through the opening in the strange wall.")
}

func (h *horror) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch {
	case event.ObjectID == lighthouseDoorID:
		h.handleLighthouseDoor(event)
	case event.ObjectID == horrorBookcaseID:
		h.handleBookcase(event)
	case strangeWallFarIDs[event.ObjectID]:
		h.handleFarStrangeDoor(event)
	default:
		return
	}
}

func (h *horror) handleBridgePlank(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	event.Handled = true
	if h.quest.GetStage(p) <= 0 {
		p.SendMessage("You have no reason to do that.")
		return
	}
	if event.ItemID != plankItemID {
		p.SendMessage("That won't help fix the bridge.")
		return
	}
	side := horrorFlagBridgeRight
	if event.ObjectID == brokenBridgeID {
		side = horrorFlagBridgeLeft
	}
	if h.hasFlag(p, side) {
		p.SendMessage("You have already fixed this half of the bridge.")
		return
	}
	if !p81Has(p, dsSteelNailsItemID, horrorBridgeNails) {
		p.SendMessage("You need 30 steel nails to attach the plank with.")
		return
	}
	if !p81Has(p, hammerItemID, 1) {
		p.SendMessage("You need a hammer to hammer the nails in with.")
		return
	}
	p81Delete(p, plankItemID, 1)
	p81Delete(p, dsSteelNailsItemID, horrorBridgeNails)
	h.setFlag(p, side)
	other := horrorFlagBridgeLeft
	if side == horrorFlagBridgeLeft {
		other = horrorFlagBridgeRight
	}
	if h.hasFlag(p, other) {
		p.SendMessage("You have now made a makeshift walkway over the bridge.")
	} else {
		p.SendMessage("You create half a makeshift walkway out of the plank.")
	}
}

func (h *horror) checkLighthouseRepaired(p *game.Player) {
	if !h.hasFlag(p, horrorFlagTar) || !h.hasFlag(p, horrorFlagGlass) || !h.hasFlag(p, horrorFlagLight) {
		return
	}
	if h.quest.GetStage(p) < horrorStageRepaired {
		h.quest.SetStage(p, horrorStageRepaired)
	}
	p.SendMessage("You have managed to repair the lighthouse torch!")
}

func (h *horror) handleLightingMechanism(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	switch event.ItemID {
	case swampTarItemID:
		event.Handled = true
		if h.hasFlag(p, horrorFlagTar) {
			p.SendMessage("You have already put tar on the torch.")
			return
		}
		h.setFlag(p, horrorFlagTar)
		p81Delete(p, swampTarItemID, 1)
		p.SendMessage("You use the swamp tar to make the torch flammable again.")
	case tinderboxItemID:
		event.Handled = true
		if h.hasFlag(p, horrorFlagLight) {
			p.SendMessage("You have already lit the torch.")
			return
		}
		if !h.hasFlag(p, horrorFlagTar) {
			p.SendMessage("The torch does not seem to be flammable...")
			return
		}
		h.setFlag(p, horrorFlagLight)
		p.SendMessage("You light the torch with your tinderbox")
		h.checkLighthouseRepaired(p)
	case moltenGlassItemID:
		event.Handled = true
		if h.hasFlag(p, horrorFlagGlass) {
			p.SendMessage("You have already repaired the lens.")
			return
		}
		h.setFlag(p, horrorFlagGlass)
		p81Delete(p, moltenGlassItemID, 1)
		p.SendMessage("You use the molten glass to repair the lens")
		h.checkLighthouseRepaired(p)
	}
}

func (h *horror) wallPieceFor(p *game.Player, itemID int) (bit int, place, already string, ok bool) {
	for _, rune := range horrorWallRunes {
		if rune.itemID == itemID {
			return rune.bit, rune.place, rune.already, true
		}
	}
	name := strings.ToLower(p.ItemName(itemID))
	if strings.HasSuffix(name, "arrow") && !strings.Contains(name, "ogre") && !strings.Contains(name, "training") {
		return horrorFlagWallArrow,
			"You place an arrow into the slot in the wall.",
			"There is no space to put an arrow into the wall.", true
	}
	if horrorSwordNamePattern.MatchString(name) && !strings.Contains(name, "rusty") && !strings.Contains(name, "prop") {
		return horrorFlagWallSword,
			"You place a sword into the slot in the wall.",
			"There is no space to put a weapon into the wall.", true
	}
	return 0, "", "", false
}

func (h *horror) handleStrangeWall(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	bit, place, already, ok := h.wallPieceFor(p, event.ItemID)
	if !ok {
		return
	}
	event.Handled = true
	if h.quest.GetStage(p) < horrorStageRepaired {
		p.SendMessage("You cannot see any way to move this part of the wall...")
		return
	}
	if h.hasFlag(p, bit) {
		p.SendMessage(already)
		return
	}
	p81Delete(p, event.ItemID, 1)
	h.setFlag(p, bit)
	p.SendMessage(place)
	if h.wallComplete(p) {
		p.SendMessage("You hear the sound of something moving within the wall.")
	}
}

func (h *horror) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch {
	case horrorBridgeIDs[event.ObjectID]:
		h.handleBridgePlank(event)
	case lightingMechanismIDs[event.ObjectID]:
		h.handleLightingMechanism(event)
	case strangeWallMidIDs[event.ObjectID]:
		h.handleStrangeWall(event)
	}
}

func registerHorrorFromTheDeep(rt *runtime, api *plugins.Api) *horror {
	h := &horror{
		rt: rt, api: api,
		bosses:  map[*game.Player]*game.NPC{},
		mothers: map[*game.Player]*horrorMotherState{},
	}
	h.quest = rt.registerQuest(api, QuestDef{
		Key:             "horror_from_the_deep",
		Name:            "Horror from the Deep",
		VarbitID:        horrorVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(horrorStageStarted),
		CompletionValue: intPtr(horrorStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillMagic, Amount: 4662, Label: "Magic"},
			{SkillID: game.SkillStrength, Amount: 4662, Label: "Strength"},
			{SkillID: game.SkillRanged, Amount: 4662, Label: "Ranged"},
		},
		RewardItemID:    intPtr(rustyCasketItemID),
		RewardItemLabel: "A rusty casket",
		OtherRewards: []string{
			"The ability to buy god books from Jossik",
			"Access to the Dagannoth caves",
		},
		BuildJournal: horrorJournal,
		OnReward:     horrorReward,
	})
	api.PersistAttribute(horrorFlagsAttr, 0)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			h.syncAux(p)
		}
	})
	api.OnCustomEvent("quest:stage-changed", func(payload any) {
		if event, ok := payload.(*game.QuestStageChangedEvent); ok && event != nil &&
			event.Key == "horror_from_the_deep" && event.Player != nil {
			h.syncAux(event.Player)
		}
	})
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnNpcInteraction("Gunnjorn", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.talkToGunnjorn,
	})
	api.OnCustomEvent("npc-dialogue:hook", h.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", h.handleAction)
	api.OnCustomEvent("ladders:climb", h.handleLadderClaim)
	api.OnNpcDeath(h.handleNpcDeath)
	api.OnCombatHitDamage(h.motherHit)
	api.OnObjectInteraction(h.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(h.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			h.clearBoss(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			h.clearBoss(event.Player)
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			h.syncAux(event.Player)
			rt.refreshQuestList(event.Player, false)
		}
	})
	return h
}
