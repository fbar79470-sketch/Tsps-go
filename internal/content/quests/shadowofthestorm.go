package quests

// Shadow of the Storm (members), Phase 169 worker B.
//
// Port of upstream ShadowOfTheStorm.Quest.js (3,368 lines),
// itself capture-based. Words are the "Shadow of the Storm"
// transcript page; this file supplies the variant selector,
// prose-condition answers, Evil Dave's escort, the two
// incantation rituals (per-player word order), helper
// recruiting, the Uzer sandstorm, and Agrith-Naar's fight.
//
// Stages (varbit 1372 agrith_quest, varp 602): 0 not
// started, 10 started (Reen), 20 told to infiltrate, 30 in
// the group, 40 Denath explained, 50 Matthew told, 60 golem
// told, 70 book shown, 80 the ritual called, 90 Denath sent
// back, 100 Tanya killed, 110 ready, 120 Agrith-Naar
// summoned, 124 killed, 130 complete (125 on the wire: the
// varbit is 7 bits). Sibling varbits hold the incantation
// (1373-1377), the kiln (1378), the golem (1379), Dave
// (1380), Badden (1381) and Reen (1382); The Golem's clay
// varbit 348 shows the golem walking/arrived/back.
//
// Requirements: The Golem and Demon Slayer complete (30
// Crafting is boostable for the sigil, not required to
// start). Rewards: 1 Quest point, Darklight (Silverlight
// converted on the kill), 10,000 XP in a chosen combat
// skill (default Strength).
//
// Registration-order note for the coordinator: upstream
// registers this quest before The Golem (alphabetical), and
// its golem Talk-to claim must win over The Golem's during
// Shadow stages. If this registers after The Golem, the
// golem talk is shadowed (stage 50->60 and the recruit /
// reprogram talks soft-lock). Register before The Golem.
//
// Named gaps / fail-closed seams:
//   - The demonic tome's pages are NOT imported from
//     upstream data/shadow-of-the-storm-tome.json (no
//     verbatim data imports): Read opens a summary book
//     written here with the player's incantation words
//     inserted (the Cabin Fever book-summary precedent).
//   - Cutscene choreography is compressed: escort walk,
//     closing/summoning camera beats and cast scatter keep
//     their stage/transcript/end conditions, not every
//     captured tick. Sigil-holding forms use the NPC
//     transformation seam.
//   - Agrith-Naar melee reach is a footprint-adjacency
//     check (no exported CombatRange.canReach in Go);
//     telegrab lands the player on the nearest ring tile
//     without a scenery-blocked check.
//   - Dyeing clothing swaps whole items; per-copy meta
//     (preset/untradeable) has no Go seam, so the preset
//     refusal is not ported. The desert warning box is a
//     plain item statement plus the objectbox buttons.
//   - Throne-room cast are owner-only spawns at source
//     coordinates inside the scene's private area, as
//     upstream; walk routes are movement-queue checkpoints
//     where the seam exists, else placement.

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

const (
	sotsPage      = "Shadow of the Storm"
	sotsGolemPage = "Clay golem"
	sotsStartHook = "quest:shadow-of-the-storm:start"

	sotsVarpID       = 602
	sotsStageVarbit  = 1372
	sotsKilnVarbit   = 1378
	sotsGolemVarbit  = 1379
	sotsDaveVarbit   = 1380
	sotsBaddenVarbit = 1381
	sotsReenVarbit   = 1382
	sotsClayVarbit   = 348

	sotsStageNotStarted = 0
	sotsStageStarted    = 10
	sotsStageInfiltrate = 20
	sotsStageInGroup    = 30
	sotsStageDenathTold = 40
	sotsStageMatthew    = 50
	sotsStageGolemTold  = 60
	sotsStageBookShown  = 70
	sotsStageRitual     = 80
	sotsStageRitualDone = 90
	sotsStagePrepare    = 100
	sotsStageReady      = 110
	sotsStageSummoned   = 120
	sotsStageKilled     = 124
	sotsStageComplete   = 130
	sotsVarbitFinished  = 125

	sotsCombatXP    = 10000
	sotsDemonRegen  = 12
	sotsAgrithNPCID = 911

	// NPC ids.
	sotsReenAlkharid  = 1984
	sotsReenUzer      = 1985
	sotsBaddenUzer    = 1986
	sotsDavePortal    = 1987
	sotsDavePassage   = 913
	sotsGolemPlace    = 6277
	sotsDaveWalking   = 914
	sotsBaddenWalking = 915
	sotsReenWalking   = 916
	sotsGolemWalking  = 6183

	// Item ids.
	sotsSilverlightItem = 2402
	sotsDyedItem        = 6745
	sotsDarklightItem   = 6746
	sotsMouldItem       = 6747
	sotsSigilItem       = 6748
	sotsTomeItem        = 6749
	sotsImplementItem   = 4619
	sotsMushroomItem    = 4620
	sotsInkItem         = 4622
	sotsVialItem        = 229
	sotsBonesItem       = 526

	// Object ids.
	sotsMushroomObject  = 6311
	sotsPortalEnterObj  = 6310
	sotsPortalExitObj   = 6282
	sotsPortalCloseObj  = 10251
	sotsCircleObject    = 10252
	sotsStandardObject  = 10253
	sotsStairsUpObject  = 6372
	sotsStairsDownObj   = 6373
	sotsStormInterface  = 296
	sotsObjectboxGroup  = 193
	sotsAtmosphericVb   = 16110
	sotsFirstRitualVar  = "performing-the-ritual-getting-in-place"
	sotsSecondRitualVar = "summoning-agrith-naar-in-position"

	sotsHelpersAttr = "quest.shadow_of_the_storm.helpers"
	sotsKilnAttr    = "quest.shadow_of_the_storm.kiln"
	sotsIncantAttr  = "quest.shadow_of_the_storm.incantation"
	sotsRewardAttr  = "quest.shadow_of_the_storm.reward"
	sotsGemsAttr    = "quest.the_golem.throne_gems"

	sotsBitDave        = 1 << 0
	sotsBitBadden      = 1 << 1
	sotsBitReen        = 1 << 2
	sotsBitGolem       = 1 << 3
	sotsBitReprogram   = 1 << 4
	sotsBitTanya       = 1 << 5
	sotsBitMatthew     = 1 << 6
	sotsBitDenath      = 1 << 7
	sotsBitDaveArr     = 1 << 8
	sotsBitBaddenArr   = 1 << 9
	sotsBitReenArr     = 1 << 10
	sotsBitGolemArr    = 1 << 11
	sotsBitGolemRefuse = 1 << 12
	sotsBitRocksFell   = 1 << 13
	sotsAllArrived     = sotsBitDaveArr | sotsBitBaddenArr |
		sotsBitReenArr | sotsBitGolemArr
)

var sotsIncantationVarbits = []int{1373, 1374, 1375, 1376, 1377}
var sotsKilnObjects = []int{10242, 10243, 10244, 10245}
var sotsWords = []string{"Caldar", "Nahudu", "Agrith-Naar", "Camerinthum", "Tarren"}

var (
	sotsReenIDs     = map[int]bool{893: true, 894: true, 1984: true, 1985: true}
	sotsBaddenIDs   = map[int]bool{895: true, 896: true, 1986: true}
	sotsDaveIDs     = map[int]bool{901: true, 902: true, 1987: true, 913: true}
	sotsDenathIDs   = map[int]bool{897: true, 898: true}
	sotsEricIDs     = map[int]bool{899: true, 900: true}
	sotsMatthewIDs  = map[int]bool{903: true, 904: true}
	sotsJenniferIDs = map[int]bool{905: true, 906: true}
	sotsTanyaIDs    = map[int]bool{907: true, 908: true}
	sotsPatrickIDs  = map[int]bool{909: true, 910: true}
	sotsGolemIDs    = map[int]bool{
		917: true, 918: true, 5134: true, 5135: true,
		5136: true, 6277: true,
	}
	sotsLegacyHead = map[int]int{
		1984: 893, 1985: 893, 1986: 895, 1987: 902, 913: 902,
	}
	sotsSigilForm = map[int]int{
		897: 898, 899: 900, 902: 901, 903: 904, 905: 906,
		907: 908, 909: 910, 893: 894, 895: 896, 917: 918,
	}
	sotsArrivalTicks = map[int]int{
		sotsBitDave: 15, sotsBitBadden: 32,
		sotsBitReen: 22, sotsBitGolem: 20,
	}
	sotsArrivedBit = map[int]int{
		sotsBitDave: sotsBitDaveArr, sotsBitBadden: sotsBitBaddenArr,
		sotsBitReen: sotsBitReenArr, sotsBitGolem: sotsBitGolemArr,
	}
	sotsSkillByOption = map[string]int{
		"* Strength *":  game.SkillStrength,
		"* Attack *":    game.SkillAttack,
		"* Defence *":   game.SkillDefence,
		"* Hitpoints *": game.SkillHitpoints,
		"* Magic *":     game.SkillMagic,
		"* Ranged *":    game.SkillRanged,
	}
	sotsSkillLabel = map[int]string{
		game.SkillStrength: "Strength", game.SkillAttack: "Attack",
		game.SkillDefence: "Defence", game.SkillHitpoints: "Hitpoints",
		game.SkillMagic: "Magic", game.SkillRanged: "Ranged",
	}
)

func sotsOwnNPC(id int) bool {
	return sotsReenIDs[id] || sotsBaddenIDs[id] || sotsDaveIDs[id] ||
		sotsDenathIDs[id] || sotsEricIDs[id] || sotsMatthewIDs[id] ||
		sotsJenniferIDs[id] || sotsTanyaIDs[id] || sotsPatrickIDs[id] ||
		sotsGolemIDs[id]
}

type sotsCastSpawn struct {
	key    string
	id     int
	x, y   int
	wander int
}

var sotsRoomCast = []sotsCastSpawn{
	{"denath", 897, 2720, 4912, 2},
	{"eric", 899, 2717, 4890, 5},
	{"tanya", 907, 2713, 4900, 5},
	{"matthew", 903, 2722, 4900, 5},
	{"jennifer", 905, 2723, 4898, 5},
	{"patrick", 909, 2718, 4893, 5},
}

var sotsRitualCast = []sotsCastSpawn{
	{"denath", 897, 2720, 4903, 0},
	{"eric", 899, 2722, 4898, 0},
	{"tanya", 907, 2718, 4898, 0},
	{"matthew", 903, 2722, 4902, 0},
	{"jennifer", 905, 2723, 4900, 0},
	{"patrick", 909, 2717, 4900, 0},
	{"dave", 902, 2720, 4897, 0},
}

var sotsSecondCast = []sotsCastSpawn{
	{"reen", 893, 2722, 4898, 0},
	{"badden", 895, 2722, 4902, 0},
	{"dave", 902, 2720, 4897, 0},
	{"matthew", 903, 2718, 4902, 0},
	{"jennifer", 905, 2717, 4900, 0},
	{"patrick", 909, 2718, 4898, 0},
	{"golem", 917, 2723, 4900, 0},
}

var sotsHelperArrived = map[string]int{
	"dave": sotsBitDaveArr, "badden": sotsBitBaddenArr,
	"reen": sotsBitReenArr, "golem": sotsBitGolemArr,
}

var sotsScatter = map[string][2]int{
	"reen": {2721, 4891}, "badden": {2722, 4896},
	"dave": {2713, 4894}, "jennifer": {2716, 4898},
	"patrick": {2712, 4894}, "golem": {2726, 4896},
}

var sotsDressing = []struct{ id, x, y, face, shape int }{
	{724, 2725, 4883, 0, 10}, {724, 2722, 4881, 0, 10},
	{724, 2728, 4894, 1, 10}, {724, 2722, 4895, 1, 10},
	{724, 2718, 4895, 0, 10}, {724, 2712, 4893, 0, 10},
	{724, 2716, 4883, 0, 10}, {724, 2718, 4881, 0, 10},
	{724, 2729, 4905, 3, 10}, {724, 2722, 4905, 3, 10},
	{724, 2718, 4905, 2, 10}, {724, 2712, 4905, 2, 10},
	{714, 2728, 4905, 0, 10},
	{2379, 2728, 4903, 2, 10}, {2379, 2729, 4906, 1, 10},
	{2379, 2730, 4907, 0, 10}, {2379, 2726, 4907, 3, 10},
	{724, 2723, 4913, 1, 10}, {724, 2717, 4913, 0, 10},
	{sotsStandardObject, 2723, 4912, 0, 11},
	{sotsStandardObject, 2717, 4912, 3, 11},
}

var (
	sotsRitualTile   = game.Location{X: 2720, Y: 4903, Z: 2}
	sotsRitualCenter = game.Location{X: 2720, Y: 4900, Z: 2}
	sotsDemonTile    = game.Location{X: 2719, Y: 4899, Z: 2}
	sotsFirstSpot    = game.Location{X: 2718, Y: 4902, Z: 2}
	sotsSecondSpot   = game.Location{X: 2720, Y: 4903, Z: 2}
)

type sotsSender interface {
	p81Sender
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	GetVarbit(id int) int
	SendJingle(id, delay int)
	SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterfaceMount(mount *session.SubInterfaceMount) bool
}

func sotsSenderOf(p *game.Player) sotsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(sotsSender)
	return sender
}

type sotsDyeQuestion struct {
	clothingID int
	slots      []int
}

type shadowOfTheStorm struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	phase       map[*game.Player]string
	wizards     map[*game.Player]map[string]*game.NPC
	demon       map[*game.Player]*game.NPC
	picks       map[*game.Player][]int
	walkers     map[*game.Player]map[*game.NPC]bool
	leaving     map[*game.NPC]bool
	closedLoc   map[*game.Player]*game.GameObject
	dyeQuestion map[*game.Player]*sotsDyeQuestion
	stormMount  map[*game.Player]*session.SubInterfaceMount
	baddenTopic map[*game.Player]string
}

func (q *shadowOfTheStorm) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *shadowOfTheStorm) setStage(p *game.Player, stage int) {
	q.quest.SetStage(p, stage)
	q.syncVarbits(p)
	q.ensureWizardNpcs(p)
}

func sotsHas(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func sotsOwns(p *game.Player, itemID int) bool {
	if sotsHas(p, itemID) {
		return true
	}
	if p.Equipment() != nil {
		for _, item := range p.Equipment().Items() {
			if item.ID() == itemID {
				return true
			}
		}
	}
	return false
}

func sotsBanked(p *game.Player, itemID int) bool {
	for i := 0; i < p.BankCount(); i++ {
		if bank := p.Bank(i); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func sotsHasSilverlight(p *game.Player) bool {
	return sotsOwns(p, sotsSilverlightItem) || sotsOwns(p, sotsDyedItem)
}

func sotsOwnsSilverlight(p *game.Player) bool {
	for _, id := range []int{sotsSilverlightItem, sotsDyedItem, sotsDarklightItem} {
		if sotsOwns(p, id) || sotsBanked(p, id) {
			return true
		}
	}
	return false
}

func sotsSilverlightEquipped(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	for _, item := range p.Equipment().Items() {
		if item.ID() == sotsDyedItem || item.ID() == sotsSilverlightItem {
			return true
		}
	}
	return false
}

func (q *shadowOfTheStorm) bits(p *game.Player) int { return p81Attr(p, sotsHelpersAttr) }

func (q *shadowOfTheStorm) setBits(p *game.Player, bits int) {
	p.SetAttribute(sotsHelpersAttr, bits)
}

func (q *shadowOfTheStorm) hiddenKiln(p *game.Player) int {
	return p81Attr(p, sotsKilnAttr)
}

func (q *shadowOfTheStorm) packedIncantation(p *game.Player) int {
	return p81Attr(p, sotsIncantAttr)
}

func (q *shadowOfTheStorm) wordAt(p *game.Player, index int) int {
	return (q.packedIncantation(p) >> (index * 3)) & 7
}

func (q *shadowOfTheStorm) chosenSkill(p *game.Player) (int, bool) {
	skill := p81Attr(p, sotsRewardAttr)
	_, ok := sotsSkillLabel[skill]
	return skill, ok
}

func sotsGive(p *game.Player, itemID int) bool {
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("You don't have enough inventory space for that.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func sotsInThroneRoom(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 2 && loc.X >= 2706 && loc.X <= 2738 &&
		loc.Y >= 4879 && loc.Y <= 4918
}

func sotsInUnderground(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 2700 && loc.X <= 2745 &&
		loc.Y >= 4875 && loc.Y <= 4925
}

func (q *shadowOfTheStorm) afterDialogue(p *game.Player, fn func()) {
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		if q.scenes.ChatOpen(p) {
			q.afterDialogue(p, fn)
			return
		}
		fn()
	})
}

func (q *shadowOfTheStorm) play(p *game.Player, npcID int, variant string, npc *game.NPC) bool {
	return q.rt.startTranscript(p, npcID, sotsPage, variant, npc)
}

func sotsSpam(p *game.Player, text string) {
	if sender := sotsSenderOf(p); sender != nil {
		sender.SendTypedGameMessage(protocol.ChatTypeSpam, text, "")
	}
}

func (q *shadowOfTheStorm) playTrack(p *game.Player, trackID int) {
	q.rt.emitEvent("music:unlock-track", map[string]any{
		"player": p, "trackId": trackID,
	})
	if sender := sotsSenderOf(p); sender != nil {
		sender.SendPacket(protocol.EncodePlaySong(trackID, protocol.SongFadeDefaults))
	}
}

func sotsShake(p *game.Player, random int) {
	sender := sotsSenderOf(p)
	if sender == nil {
		return
	}
	if random == 0 || sender.GetVarbit(sotsAtmosphericVb) != 1 {
		sender.SendCameraShake(1, random, 0, 0)
	}
}

// ---- varbits ----

func (q *shadowOfTheStorm) helperState(p *game.Player, recruited, arrived int, waiting bool) int {
	bits := q.bits(p)
	if bits&arrived != 0 {
		return 3
	}
	if bits&recruited != 0 {
		return 2
	}
	if waiting {
		return 1
	}
	return 0
}

func (q *shadowOfTheStorm) syncVarbits(p *game.Player) {
	sender := sotsSenderOf(p)
	if sender == nil {
		return
	}
	stage := q.stage(p)
	bits := q.bits(p)
	sender.SendVarbit(sotsBaddenVarbit,
		q.helperState(p, sotsBitBadden, sotsBitBaddenArr, stage >= sotsStageStarted))
	sender.SendVarbit(sotsReenVarbit,
		q.helperState(p, sotsBitReen, sotsBitReenArr, stage >= sotsStageInGroup))
	sender.SendVarbit(sotsDaveVarbit,
		q.helperState(p, sotsBitDave, sotsBitDaveArr, stage >= sotsStageRitualDone))
	golem := 0
	switch {
	case bits&sotsBitGolem != 0:
		golem = 3
	case bits&sotsBitReprogram != 0:
		golem = 2
	case bits&sotsBitGolemRefuse != 0:
		golem = 1
	}
	sender.SendVarbit(sotsGolemVarbit, golem)
	if bits&sotsBitGolem != 0 {
		clay := 5
		if stage >= sotsStageKilled {
			clay = 4
		} else if bits&sotsBitGolemArr != 0 {
			clay = 6
		}
		sender.SendVarbit(sotsClayVarbit, clay)
	}
	sender.SendVarbit(sotsKilnVarbit, q.hiddenKiln(p))
	for i, varbit := range sotsIncantationVarbits {
		sender.SendVarbit(varbit, q.wordAt(p, i))
	}
}

// ---- throne-room cast + scene ----

func (q *shadowOfTheStorm) castFor(p *game.Player) ([]sotsCastSpawn, bool) {
	stage := q.stage(p)
	bits := q.bits(p)
	if stage < sotsStageInGroup {
		return nil, false
	}
	if stage < sotsStageRitual {
		return sotsRoomCast, false
	}
	if stage == sotsStageRitual {
		return sotsRitualCast, true
	}
	arrived := func(spawn sotsCastSpawn) bool {
		bit, isHelper := sotsHelperArrived[spawn.key]
		return !isHelper || bits&bit != 0
	}
	if stage < sotsStageReady {
		gone := map[string]bool{
			"denath": true, "dave": true, "eric": true, "tanya": true,
		}
		var cast []sotsCastSpawn
		for _, spawn := range sotsRitualCast {
			if !gone[spawn.key] {
				spawn.wander = 5
				cast = append(cast, spawn)
			}
		}
		if stage == sotsStageRitualDone && bits&sotsBitDenath == 0 {
			for _, spawn := range sotsRitualCast {
				if spawn.key == "denath" {
					spawn.wander = 5
					cast = append(cast, spawn)
				}
			}
		}
		for _, spawn := range sotsSecondCast {
			if _, isHelper := sotsHelperArrived[spawn.key]; isHelper && arrived(spawn) {
				spawn.wander = 5
				cast = append(cast, spawn)
			}
		}
		return cast, false
	}
	killed := stage >= sotsStageKilled ||
		(stage >= sotsStageSummoned && bits&sotsBitMatthew != 0)
	var cast []sotsCastSpawn
	for _, spawn := range sotsSecondCast {
		if arrived(spawn) && !(spawn.key == "matthew" && killed) {
			cast = append(cast, spawn)
		}
	}
	return cast, stage == sotsStageReady
}

func (q *shadowOfTheStorm) wizard(p *game.Player, key string) *game.NPC {
	if tracked := q.wizards[p]; tracked != nil {
		return tracked[key]
	}
	return nil
}

func (q *shadowOfTheStorm) removeWizard(p *game.Player, key string) {
	tracked := q.wizards[p]
	if tracked == nil {
		return
	}
	if npc := tracked[key]; npc != nil {
		q.api.RemoveNpc(npc)
		delete(q.leaving, npc)
	}
	delete(tracked, key)
}

func (q *shadowOfTheStorm) removeAllWizards(p *game.Player) {
	for key := range q.wizards[p] {
		q.removeWizard(p, key)
	}
}

func (q *shadowOfTheStorm) ensureWizardNpcs(p *game.Player) {
	stage := q.stage(p)
	if stage >= sotsStageKilled {
		if !sotsInThroneRoom(p) {
			q.removeAllWizards(p)
		}
		return
	}
	if stage < sotsStageInGroup || !sotsInThroneRoom(p) {
		q.removeAllWizards(p)
		return
	}
	cast, place := q.castFor(p)
	tracked := q.wizards[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		q.wizards[p] = tracked
	}
	wanted := map[string]bool{}
	for _, spawn := range cast {
		wanted[spawn.key] = true
	}
	for key, npc := range tracked {
		if !wanted[key] && !q.leaving[npc] {
			q.removeWizard(p, key)
		}
	}
	for _, spawn := range cast {
		existing := tracked[spawn.key]
		if existing != nil && existing.IsRegistered() {
			if place && !q.leaving[existing] {
				if coordinator := existing.MovementCoordinator(); coordinator != nil {
					coordinator.SetRadius(0)
				}
				p81MoveNPC(existing, game.Location{X: spawn.x, Y: spawn.y, Z: 2})
				center := sotsRitualCenter
				existing.SetPositionToFace(&center)
			}
			continue
		}
		if existing != nil {
			q.api.RemoveNpc(existing)
		}
		npc := q.api.SpawnNpc(spawn.id,
			game.Location{X: spawn.x, Y: spawn.y, Z: 2}, p)
		if npc == nil {
			continue
		}
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			if place {
				coordinator.SetRadius(0)
			} else {
				coordinator.SetRadius(spawn.wander)
			}
		}
		if place {
			center := sotsRitualCenter
			npc.SetPositionToFace(&center)
		}
		tracked[spawn.key] = npc
	}
}

// roomScene opens (or reuses) the throne-room scene, dressed
// as captured, with the closing portal at stages 90-119.
func (q *shadowOfTheStorm) roomScene(p *game.Player, phase string) *Scene {
	scene := q.scenes.Get(p)
	if scene == nil || scene.Name != "shadow-throne" {
		scene = q.scenes.Open(p, "shadow-throne",
			[]SceneBounds{{MinX: 2706, MaxX: 2738, MinY: 4879, MaxY: 4918, Z: 2}},
			SceneRules{}, OpenOptions{})
		for _, loc := range sotsDressing {
			q.scenes.LocShape(scene, SceneLoc{
				ID:   loc.id,
				Tile: SourceTile{X: loc.x, Y: loc.y, Z: 2},
				Type: loc.shape, Face: loc.face,
			}, nil)
		}
		stage := q.stage(p)
		if stage >= sotsStageRitualDone && stage < sotsStageSummoned {
			q.closedLoc[p] = q.scenes.Loc(scene, SceneLoc{
				ID:   sotsPortalCloseObj,
				Tile: SourceTile{X: 2719, Y: 4883, Z: 2}, Face: 0,
			}, nil)
		}
	}
	if phase != "" {
		q.phase[p] = phase
	}
	return scene
}

func (q *shadowOfTheStorm) removeSceneLoc(p *game.Player, object *game.GameObject) {
	if object == nil {
		return
	}
	if scene := q.scenes.Get(p); scene != nil {
		for i, loc := range scene.Locs {
			if loc == object {
				scene.Locs = append(scene.Locs[:i], scene.Locs[i+1:]...)
				break
			}
		}
	}
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Deregister(object, true)
	}
}

func (q *shadowOfTheStorm) phaseLoc(p *game.Player, scene *Scene, id, x, y, face int) *game.GameObject {
	return q.scenes.Loc(scene, SceneLoc{
		ID: id, Tile: SourceTile{X: x, Y: y, Z: 2}, Face: face,
	}, nil)
}

func (q *shadowOfTheStorm) beginCutscene(p *game.Player) {
	q.scenes.Controls(p, true, true)
	q.scenes.HideTabs(p)
}

func (q *shadowOfTheStorm) endCutscene(p *game.Player) {
	q.scenes.Controls(p, false, false)
	q.scenes.RestoreTabs(p)
	if sender := sotsSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

func (q *shadowOfTheStorm) guardCutscene(p *game.Player, scene *Scene, phase string, finish func()) {
	shut := 0
	var watch func()
	watch = func() {
		if !p.IsRegistered() || q.scenes.Get(p) != scene || q.phase[p] != phase {
			return
		}
		if q.scenes.ChatOpen(p) {
			shut = 0
		} else {
			shut++
		}
		if shut >= 3 {
			finish()
			return
		}
		q.scenes.Later(scene, 1, watch)
	}
	q.scenes.Later(scene, 1, watch)
}

func (q *shadowOfTheStorm) holdSigils(p *game.Player, holding bool) {
	for _, npc := range q.wizards[p] {
		if npc == nil || !npc.IsRegistered() {
			continue
		}
		if form, ok := sotsSigilForm[npc.ID]; ok {
			if holding {
				npc.SetNpcTransformationID(form)
			} else {
				npc.SetNpcTransformationID(-1)
			}
		}
	}
}

func (q *shadowOfTheStorm) animateRitualCast(p *game.Player, completion, worked bool) {
	for key, npc := range q.wizards[p] {
		if npc == nil || !npc.IsRegistered() {
			continue
		}
		golem := key == "golem"
		sequence := 2879
		delay := 0
		switch {
		case golem && completion:
			sequence, delay = 2885, 2
		case golem:
			sequence = 2884
		case completion:
			sequence = 2880
		}
		npc.PerformAnimation(sequence, delay)
		if completion && worked {
			npc.PerformGraphic(480, 0, 0)
			if sender := sotsSenderOf(p); sender != nil {
				at := npc.Location()
				sender.SendAreaSound(1315, at.X, at.Y, at.Z, 1, 0, 5, 0)
			}
		}
	}
	if completion {
		p.PerformAnimation(2880, 0)
	}
}

func (q *shadowOfTheStorm) dropFor(p *game.Player, itemID int, tile game.Location) {
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, itemID, tile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, tile,
		itemID, 1, nil, false, -1, false, nil))
}

// ---- requirements, start ----

func (q *shadowOfTheStorm) requirementsMet(p *game.Player) bool {
	return k132aQuestComplete(q.rt, p, "the_golem") &&
		k132aQuestComplete(q.rt, p, "demon_slayer")
}

func (q *shadowOfTheStorm) startHook(payload any) {
	player := bootstrapPlayer(payload)
	if player == nil {
		return
	}
	stage := q.stage(player)
	if stage == sotsStageNotStarted && !q.requirementsMet(player) {
		player.SendMessage("You need to have completed The Golem and Demon Slayer to start Shadow of the Storm.")
		return
	}
	if stage == sotsStageNotStarted {
		player.SetAttribute(sotsHelpersAttr, 0)
		player.SetAttribute(sotsKilnAttr, 0)
		player.SetAttribute(sotsIncantAttr, 0)
		player.SetAttribute(sotsRewardAttr, 0)
	}
	variant := q.variantFor(player, sotsReenAlkharid)
	if variant == "" {
		return
	}
	q.syncVarbits(player)
	q.play(player, 893, variant, nil)
}

func (q *shadowOfTheStorm) startQuest(p *game.Player) {
	if q.stage(p) != sotsStageNotStarted {
		return
	}
	q.setStage(p, sotsStageStarted)
	p.SendMessage("You've started a new quest: <col=081190>Shadow of the Storm</col>")
}

// assignIncantation shuffles the word order once (Fisher-Yates).
func (q *shadowOfTheStorm) assignIncantation(p *game.Player) {
	if q.packedIncantation(p) != 0 {
		return
	}
	order := []int{0, 1, 2, 3, 4}
	for i := len(order) - 1; i > 0; i-- {
		j := p81RandInt(i + 1)
		order[i], order[j] = order[j], order[i]
	}
	packed := 0
	for i, word := range order {
		packed |= (word + 1) << (i * 3)
	}
	p.SetAttribute(sotsIncantAttr, packed)
	q.syncVarbits(p)
}

// ---- variant selection ----

func (q *shadowOfTheStorm) roomVariant(p *game.Player, inside, ritual, fight, after string) string {
	stage := q.stage(p)
	switch {
	case stage >= sotsStageKilled:
		return after
	case stage >= sotsStageSummoned:
		return fight
	case stage >= sotsStageReady:
		return ritual
	case stage >= sotsStageRitualDone:
		return inside
	}
	return ""
}

func (q *shadowOfTheStorm) variantFor(p *game.Player, npcID int) string {
	stage := q.stage(p)
	bits := q.bits(p)
	room := sotsInThroneRoom(p)
	switch {
	case sotsReenIDs[npcID]:
		if npcID == sotsReenAlkharid || (!room && stage < sotsStageInGroup) {
			if stage == sotsStageNotStarted {
				if !q.requirementsMet(p) {
					return ""
				}
				return "starting-off"
			}
			return "starting-off-talking-to-father-reen-again"
		}
		if room && stage >= sotsStageRitualDone {
			return q.roomVariant(p,
				"performing-the-ritual-talking-to-father-reen-inside-the-throne-room",
				"summoning-agrith-naar-talking-to-everyone-in-the-ritual-father-reen",
				"summoning-agrith-naar-after-summoning-agrith-naar-father-reen",
				"after-killing-agrith-naar-father-reen")
		}
		switch {
		case stage >= sotsStageComplete:
			return "after-killing-agrith-naar-father-reen"
		case stage >= sotsStageRitualDone:
			return "performing-the-ritual-talking-to-father-reen"
		case stage >= sotsStageInGroup:
			return "infiltrating-the-wizards-talking-to-father-reen-at-uzer"
		}
		return ""
	case sotsBaddenIDs[npcID]:
		if room && stage >= sotsStageRitualDone {
			return q.roomVariant(p,
				"performing-the-ritual-talking-to-father-badden-inside-the-throne-room",
				"summoning-agrith-naar-talking-to-everyone-in-the-ritual-father-badden",
				"summoning-agrith-naar-after-summoning-agrith-naar-father-badden",
				"after-killing-agrith-naar-father-badden")
		}
		switch {
		case stage >= sotsStageComplete:
			return "after-killing-agrith-naar-father-badden"
		case stage >= sotsStageRitualDone:
			return "performing-the-ritual-talking-to-father-badden"
		case stage >= sotsStageDenathTold:
			return "infiltrating-the-wizards-talking-to-father-badden"
		case stage >= sotsStageInGroup:
			if stage >= sotsStageMatthew {
				return "infiltrating-the-wizards-asking-around-about-last-night-father-badden"
			}
			return "infiltrating-the-wizards-reporting-back-to-father-badden"
		case stage >= sotsStageInfiltrate:
			return "to-uzer-talking-to-father-badden-again"
		case stage >= sotsStageStarted:
			return "to-uzer-talking-to-father-badden"
		}
		return ""
	case sotsDaveIDs[npcID]:
		if room && stage >= sotsStageRitualDone {
			return q.roomVariant(p,
				"performing-the-ritual-talking-to-evil-dave-inside-the-throne-room",
				"summoning-agrith-naar-talking-to-everyone-in-the-ritual-evil-dave",
				"summoning-agrith-naar-after-summoning-agrith-naar-evil-dave",
				"after-killing-agrith-naar-evil-dave")
		}
		switch {
		case stage >= sotsStageComplete:
			return "after-killing-agrith-naar-evil-dave"
		case stage >= sotsStageRitualDone:
			return "performing-the-ritual-talking-to-evil-dave-2"
		case room && stage >= sotsStageRitual:
			return "performing-the-ritual-talking-to-evil-dave"
		case stage >= sotsStageInGroup:
			return "infiltrating-the-wizards-talking-to-the-dark-wizards-evil-dave"
		case stage >= sotsStageInfiltrate:
			return "infiltrating-the-wizards"
		}
		return "to-uzer-talking-to-evil-dave"
	case sotsDenathIDs[npcID]:
		if stage >= sotsStageInGroup && stage <= sotsStageRitual {
			return "infiltrating-the-wizards-talking-to-the-dark-wizards-denath"
		}
		return ""
	case sotsMatthewIDs[npcID]:
		switch {
		case stage >= sotsStageSummoned:
			return ""
		case stage >= sotsStageReady:
			return "summoning-agrith-naar-talking-to-everyone-in-the-ritual-matthew"
		case stage >= sotsStagePrepare && q.peopleLeft(p) == 0:
			return "summoning-agrith-naar"
		case stage >= sotsStageRitualDone:
			return "performing-the-ritual-talking-to-matthew-again"
		case stage >= sotsStageRitual:
			return "performing-the-ritual-talking-to-matthew"
		case stage >= sotsStageBookShown:
			return "infiltrating-the-wizards-talking-to-matthew-again-after-showing-him-the-book"
		case stage >= sotsStageMatthew:
			return "infiltrating-the-wizards-returning-to-matthew"
		case stage >= sotsStageInGroup:
			return "infiltrating-the-wizards-talking-to-the-dark-wizards-matthew"
		}
		return ""
	case sotsJenniferIDs[npcID]:
		return q.castVariant(p, "jennifer")
	case sotsPatrickIDs[npcID]:
		return q.castVariant(p, "patrick")
	case sotsTanyaIDs[npcID]:
		if stage >= sotsStageRitual {
			return "performing-the-ritual-talking-to-tanya"
		}
		if stage >= sotsStageInGroup {
			return "infiltrating-the-wizards-talking-to-the-dark-wizards-tanya"
		}
		return ""
	case sotsEricIDs[npcID]:
		if stage >= sotsStageRitual {
			return "performing-the-ritual-talking-to-eric"
		}
		if stage >= sotsStageInGroup {
			return "infiltrating-the-wizards-talking-to-the-dark-wizards-eric"
		}
		return ""
	case sotsGolemIDs[npcID]:
		if room && stage >= sotsStageRitualDone {
			return q.roomVariant(p,
				"performing-the-ritual-talking-to-the-golem-inside-the-throne-room",
				"summoning-agrith-naar-talking-to-everyone-in-the-ritual-clay-golem",
				"summoning-agrith-naar-after-summoning-agrith-naar-clay-golem",
				"after-killing-agrith-naar-clay-golem")
		}
		switch {
		case stage >= sotsStageRitualDone:
			if bits&sotsBitReprogram != 0 {
				return "performing-the-ritual-talking-to-the-golem-after-reprogramming"
			}
			return "performing-the-ritual-talking-to-the-clay-golem"
		case stage >= sotsStageGolemTold:
			return "to-uzer-talking-to-the-clay-golem"
		case stage >= sotsStageMatthew:
			return "infiltrating-the-wizards-asking-around-about-last-night-clay-golem"
		case stage >= sotsStageStarted:
			return "to-uzer-talking-to-the-clay-golem"
		}
		return ""
	}
	return ""
}

func (q *shadowOfTheStorm) castVariant(p *game.Player, who string) string {
	stage := q.stage(p)
	switch {
	case stage >= sotsStageKilled:
		return "after-killing-agrith-naar-" + who
	case stage >= sotsStageSummoned:
		return "summoning-agrith-naar-after-summoning-agrith-naar-" + who
	case stage >= sotsStageReady:
		return "summoning-agrith-naar-talking-to-everyone-in-the-ritual-" + who
	case stage >= sotsStageRitualDone:
		return "performing-the-ritual-talking-to-" + who + "-2"
	case stage >= sotsStageRitual:
		return "performing-the-ritual-talking-to-" + who
	case stage >= sotsStageInGroup:
		return "infiltrating-the-wizards-talking-to-the-dark-wizards-" + who
	}
	return ""
}

func (q *shadowOfTheStorm) variantSelector(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	onPage := false
	for _, page := range ctx.Pages {
		if page.Page == sotsPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	p := ctx.Player
	if sotsGolemIDs[ctx.NpcID] && q.stage(p) >= sotsStageComplete {
		// The post-quest golem talk is the "Clay golem" page;
		// the any-NPC handler claims it, so the selector for
		// this page stays silent.
		return nil
	}
	variant := q.variantFor(p, ctx.NpcID)
	if variant == "" {
		return nil
	}
	return p81Variant(sotsPage, variant)
}

func (q *shadowOfTheStorm) npcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	npcID := event.NpcID
	if !sotsOwnNPC(npcID) {
		return false
	}
	action := p81NpcOptionOf(event)
	if action != "" && !strings.EqualFold(action, "Talk-to") {
		return false
	}
	stage := q.stage(p)
	if sotsReenIDs[npcID] && stage == sotsStageNotStarted {
		if !q.requirementsMet(p) {
			p.SendMessage("You need to have completed The Golem and Demon Slayer to start Shadow of the Storm.")
			return true
		}
		q.syncVarbits(p)
		q.play(p, 893, "starting-off", event.NPC)
		return true
	}
	if sotsGolemIDs[npcID] {
		if stage >= sotsStageComplete {
			q.rt.startTranscript(p, 5136, sotsGolemPage,
				"standard-dialogue-after-completion-of-shadow-of-the-storm",
				event.NPC)
			return true
		}
		if q.variantFor(p, npcID) == "" {
			return false
		}
	}
	if head, ok := sotsLegacyHead[npcID]; ok {
		q.syncVarbits(p)
		variant := q.variantFor(p, npcID)
		if variant == "" {
			return false
		}
		q.play(p, head, variant, event.NPC)
		return true
	}
	return false
}

// ---- conditions ----

func (q *shadowOfTheStorm) peopleLeft(p *game.Player) int {
	arrived := q.bits(p) & sotsAllArrived
	left := 4
	for arrived != 0 {
		left -= arrived & 1
		arrived >>= 1
	}
	return left
}

func sotsBlackClothingName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "darklight" {
		return true
	}
	if strings.Contains(name, "priest gown") || strings.Contains(name, "priest robe") {
		return true
	}
	if strings.HasPrefix(name, "ghostly ") || strings.HasPrefix(name, "shade robe") {
		return true
	}
	if strings.Contains(name, "mystic") && strings.Contains(name, "(dark)") {
		return true
	}
	if strings.Contains(name, "graceful") && strings.Contains(name, "hallowed") {
		return true
	}
	if !strings.HasPrefix(name, "black ") {
		return false
	}
	if strings.HasPrefix(name, "black naval") ||
		strings.HasPrefix(name, "black elegant") ||
		strings.HasPrefix(name, "black mask") {
		return false
	}
	switch name {
	case "black beret", "black boater", "black cavalier",
		"black defender", "black headband", "black knife",
		"black leprechaun hat", "black mask", "black satchel",
		"black spiky vambraces":
		return false
	}
	return true
}

func (q *shadowOfTheStorm) blackClothingCount(p *game.Player) int {
	count := 0
	if p.Equipment() != nil {
		for _, item := range p.Equipment().Items() {
			if item.ID() > 0 && sotsBlackClothingName(p.ItemName(item.ID())) {
				count++
			}
		}
	}
	return count
}

func (q *shadowOfTheStorm) condition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == sotsPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	p := event.Player
	stage := q.stage(p)
	bits := q.bits(p)
	owns := sotsOwnsSilverlight(p)
	carried := sotsHasSilverlight(p)
	banked := sotsBanked(p, sotsSilverlightItem) ||
		sotsBanked(p, sotsDyedItem) || sotsBanked(p, sotsDarklightItem)
	dyed := sotsOwns(p, sotsDyedItem) || sotsOwns(p, sotsDarklightItem)
	black := q.blackClothingCount(p)
	sigil := sotsHas(p, sotsSigilItem)
	mould := sotsHas(p, sotsMouldItem)
	full := p.Inventory() != nil && p.Inventory().IsFull()
	gems := p81Attr(p, sotsGemsAttr) != 0
	answer := func(value bool) *bool { return &value }
	switch event.StepID {
	case "svZZrt", "_Q8pfm", "A17tY2", "sotsUH", "sotsTH":
		return answer(owns)
	case "fllvV0", "X3Ql5k", "sotsUL", "sotsTL", "JkC4Vq":
		return answer(!owns)
	case "sotsSC":
		return answer(carried)
	case "sotsSB":
		return answer(!carried && banked)
	case "sotsDR":
		return answer(stage == sotsStageRitual)
	case "sotsDB":
		return answer(stage != sotsStageRitual)
	case "JikimW":
		return answer(black < 3)
	case "4k0GUd":
		return answer(black >= 3 && !dyed)
	case "4Y24pa":
		return answer(black >= 3 && dyed)
	case "7wLvM8":
		return answer(gems)
	case "rioSQu":
		return answer(!gems)
	case "lfudoK":
		return answer(!mould && !full)
	case "FCmkX6":
		return answer(!mould && full)
	case "k9kfs8":
		return answer(mould)
	case "VYAAJ_":
		return answer(false)
	case "UiRe9o":
		return answer(!sotsHas(p, sotsTomeItem))
	case "6Gz0Kx":
		return answer(sotsHas(p, sotsTomeItem))
	case "Gf2Mqg":
		return answer(!dyed)
	case "ayHNXA":
		return answer(dyed)
	case "PEnb-0":
		return answer(q.peopleLeft(p) == 4)
	case "t5gSPE":
		return answer(q.peopleLeft(p) == 3)
	case "piK4Mv":
		return answer(q.peopleLeft(p) == 2)
	case "NHy6EJ":
		return answer(q.peopleLeft(p) == 1)
	case "3fuR91":
		return answer(bits&sotsBitBadden == 0 && !sigil)
	case "qv5YFB":
		return answer(bits&sotsBitBadden != 0 || sigil)
	case "9PtqFf":
		return answer(bits&sotsBitReen == 0 && !sigil)
	case "Aw3U2E":
		return answer(bits&sotsBitReen != 0 || sigil)
	case "gI6c58":
		return answer(bits&sotsBitGolem == 0 && !sigil)
	case "AWNaLn":
		return answer(bits&sotsBitGolem != 0 || sigil)
	case "no5_C7":
		return answer(!sigil)
	case "az5CGG":
		return answer(sigil && !carried)
	case "pblmt4":
		return answer(sigil && carried)
	}
	return nil
}

// restoreSilverlight returns the sword when lost (Reen).
func (q *shadowOfTheStorm) restoreSilverlight(p *game.Player, dyed bool) {
	if sotsOwnsSilverlight(p) {
		return
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		return
	}
	if dyed {
		p81Give(p, sotsDyedItem, 1)
	} else {
		p81Give(p, sotsSilverlightItem, 1)
	}
}

func (q *shadowOfTheStorm) conditionChosen(event *game.NpcDialogueConditionEvent) {
	if event == nil || event.Player == nil || !sotsOwnNPC(event.NPCID) {
		return
	}
	p := event.Player
	switch event.StepID {
	case "fllvV0", "X3Ql5k", "sotsUL":
		q.restoreSilverlight(p, false)
	case "sotsTL":
		q.restoreSilverlight(p, true)
	case "lfudoK":
		if !sotsHas(p, sotsMouldItem) &&
			!(p.Inventory() != nil && p.Inventory().IsFull()) {
			p81Give(p, sotsMouldItem, 1)
		}
	}
}

// ---- dialogue actions / messages ----

var sotsBoxedAction = regexp.MustCompile(
	`^A magic circle appears in the floor|^You open the golem's head and search through the dusty scrolls inside|^You find one that says`)

func (q *shadowOfTheStorm) dialogueAction(event *game.NpcDialogueActionEvent) {
	if event == nil || event.Player == nil || !sotsOwnNPC(event.NPCID) {
		return
	}
	p := event.Player
	switch event.StepID {
	case "Kh2EP0":
		q.restoreSilverlight(p, false)
		return
	case "E-w57a":
		event.Handled = true
		return
	case "iGN0Yu":
		event.Box = &game.NpcDialogueBox{Items: []int{sotsDyedItem}}
		return
	case "N_4dSS":
		event.Box = &game.NpcDialogueBox{Items: []int{sotsTomeItem}}
		return
	case "SzrKim":
		event.Handled = true
		event.End = true
		q.startEscort(p)
		return
	case "vzuhlL":
		event.Handled = true
		q.recruitEvilDave(p)
		return
	case "JChGC-":
		event.Box = &game.NpcDialogueBox{Items: []int{sotsDarklightItem}}
		return
	case "nTkAkp":
		event.Box = &game.NpcDialogueBox{Statement: true}
		return
	case "iWR7Wz":
		event.Handled = true
		if q.tanyaKilled(p) {
			p.SendMessage("You see Tanya killed by ghosts!")
		}
		return
	case "FK8qAZ":
		event.Handled = true
		q.assembleRitual(p)
		return
	case "X9FA-a":
		event.Handled = true
		q.demonFireBlastMatthew(p)
		return
	case "YKZEof":
		event.Handled = true
		q.demonAttacks(p)
		return
	case "Aha_-j":
		q.setBits(p, q.bits(p)|sotsBitReprogram)
		q.syncVarbits(p)
		return
	case "EDRKBv":
		event.Handled = true
		event.End = true
		q.completeQuest(p)
		return
	case "shadow-boom":
		event.Box = &game.NpcDialogueBox{Statement: true}
		if sender := sotsSenderOf(p); sender != nil {
			sender.SendSoundEffect(1487, 0, 0, 0)
		}
		sotsShake(p, 15)
		q.scenes.Camera(p, CameraTile{X: 2717, Y: 4905, Height: 300},
			CameraTile{X: 2719, Y: 4900, Height: 150}, DefaultCameraRates)
		return
	}
	if event.Kind == "message" && sotsBoxedAction.MatchString(event.Text) {
		event.Box = &game.NpcDialogueBox{Statement: true}
		if strings.HasPrefix(event.Text, "You find one that says") {
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendSoundEffect(1849, 0, 0, 0)
			}
		}
	}
}

// ---- line fills + triggers ----

var (
	sotsWordPlaceholder = regexp.MustCompile(`\[Word (\d)(!)?\]`)
	sotsDenathWords     = regexp.MustCompile(
		`(?i)\b(Caldar|Nahudu|Agrith-Naar|Camerinthum|Tarren)\b(?:[ ,]+(?:Caldar|Nahudu|Agrith-Naar|Camerinthum|Tarren)\b){4}`)
	sotsSpeakerNames = map[string]string{
		"Father Reen": "reen", "Father Badden": "badden",
		"Evil Dave": "dave", "Denath": "denath", "Eric": "eric",
		"Matthew": "matthew", "Jennifer": "jennifer",
		"Tanya": "tanya", "Patrick": "patrick", "Clay golem": "golem",
	}
	sotsFamilyIDs = map[string]map[int]bool{
		"reen": sotsReenIDs, "badden": sotsBaddenIDs,
		"dave": sotsDaveIDs, "denath": sotsDenathIDs,
		"eric": sotsEricIDs, "matthew": sotsMatthewIDs,
		"jennifer": sotsJenniferIDs, "tanya": sotsTanyaIDs,
		"patrick": sotsPatrickIDs, "golem": sotsGolemIDs,
	}
	sotsFamilyHead = map[string]int{
		"reen": 893, "badden": 895, "dave": 902, "denath": 897,
		"eric": 899, "matthew": 903, "jennifer": 905,
		"tanya": 907, "patrick": 909, "golem": 5136,
	}
)

func sotsFamilyOf(id int) string {
	for family, ids := range sotsFamilyIDs {
		if ids[id] {
			return family
		}
	}
	return ""
}

func (q *shadowOfTheStorm) dialogueLine(event *game.NpcDialogueLineEvent) {
	if event == nil || event.Player == nil || !sotsOwnNPC(event.NPCID) {
		return
	}
	p := event.Player
	step := event.Step
	isPlayer := step.HasPlayer
	speaker := step.Speaker
	family := sotsFamilyOf(event.NPCID)
	if !isPlayer {
		if named, ok := sotsSpeakerNames[speaker]; ok {
			family = named
		}
	}
	// Chathead: legacy clicked id, Jennifer default, sigil form.
	if !isPlayer {
		head := 0
		if legacy, ok := sotsLegacyHead[event.NPCID]; ok &&
			sotsFamilyOf(event.NPCID) == family {
			head = legacy
		} else if family == "jennifer" && !sotsJenniferIDs[event.NPCID] {
			head = 905
		} else if q.phase[p] == "chant" {
			if form, ok := sotsSigilForm[sotsFamilyHead[family]]; ok {
				head = form
			}
		}
		if head != 0 {
			event.SpeakerID = &head
		}
	}
	text := event.Text
	name := p.GetDisplayName()
	text = strings.ReplaceAll(text, "[player name]", name)
	if family == "denath" && q.packedIncantation(p) != 0 {
		var reverse []string
		for i := 4; i >= 0; i-- {
			reverse = append(reverse, sotsWords[q.wordAt(p, i)-1])
		}
		text = sotsDenathWords.ReplaceAllString(text, strings.Join(reverse, " "))
		text = strings.Replace(text, "Player, ", name+", ", 1)
	}
	male := p.Appearance() == nil || p.Appearance().IsMale()
	if male {
		text = strings.ReplaceAll(text, "[him/her]", "him")
		text = strings.ReplaceAll(text, "[his/her]", "his")
		text = strings.ReplaceAll(text, "[He/She]", "He")
	} else {
		text = strings.ReplaceAll(text, "[him/her]", "her")
		text = strings.ReplaceAll(text, "[his/her]", "her")
		text = strings.ReplaceAll(text, "[He/She]", "She")
	}
	if family == "matthew" {
		text = strings.Replace(text, "*gulp* ", "*gulp*<br><br>", 1)
	}
	// [Word N] placeholders fill from the player's picks.
	if match := sotsWordPlaceholder.FindStringSubmatch(text); match != nil {
		index := int(match[1][0]-'1') + 1
		if picks := q.picks[p]; index >= 1 && index <= len(picks) {
			word := sotsWords[picks[index-1]]
			if match[2] == "!" {
				word += "!"
			}
			text = sotsWordPlaceholder.ReplaceAllString(text, word)
			if isPlayer {
				spoken := word
				event.Before = func() {
					p.ForceChat(spoken)
					p.PerformAnimation(2879, 0)
				}
			}
		}
	}
	if strings.Contains(text, "[Everyone]") {
		stage := q.stage(p)
		if stage == sotsStageRitual || stage == sotsStageReady {
			var actors []game.DialogueActor
			for _, npc := range q.wizards[p] {
				if npc != nil && npc.IsRegistered() {
					actors = append(actors, npc)
				}
			}
			event.Actors = actors
		}
		text = strings.ReplaceAll(text, "[Everyone]", "")
	}
	event.Text = text
	q.lineTriggers(event, p, family, isPlayer, text)
}

func sotsLineMatch(pattern, text string) bool {
	matched, _ := regexp.MatchString(pattern, text)
	return matched
}

func (q *shadowOfTheStorm) lineTriggers(event *game.NpcDialogueLineEvent, p *game.Player, family string, isPlayer bool, text string) {
	stage := q.stage(p)
	before := event.Before
	after := event.After
	chain := func(fn func(), at string) {
		if at == "before" {
			event.Before = func() {
				if before != nil {
					before()
				}
				fn()
			}
		} else {
			event.After = func() {
				if after != nil {
					after()
				}
				fn()
			}
		}
	}
	switch {
	case family == "reen" && sotsLineMatch(`^You should go to Uzer and find Badden at once`, text):
		chain(func() { q.startQuest(p) }, "before")
	case family == "badden" && sotsLineMatch(`^I don't know\. You'll have to find some way to convince them`, text):
		chain(func() {
			if q.stage(p) == sotsStageStarted {
				q.setStage(p, sotsStageInfiltrate)
			}
		}, "before")
	case family == "denath" && (sotsLineMatch(`^You must memori[sz]e the incantation carefully`, text) ||
		sotsLineMatch(`^Ignoramus! Are you incapable`, text)):
		chain(func() {
			q.assignIncantation(p)
			if q.stage(p) == sotsStageInGroup {
				q.setStage(p, sotsStageDenathTold)
			}
		}, "before")
	case family == "matthew" && sotsLineMatch(`^Josef must have hidden the book somewhere`, text):
		chain(func() {
			if q.stage(p) == sotsStageDenathTold {
				q.setStage(p, sotsStageMatthew)
			}
		}, "before")
	case family == "golem" && sotsLineMatch(`^He was carrying a large book`, text):
		chain(func() {
			if q.stage(p) == sotsStageMatthew {
				kiln := p81RandInt(4)
				p.SetAttribute(sotsKilnAttr, kiln)
				q.syncVarbits(p)
			}
			if q.stage(p) < sotsStageGolemTold {
				q.setStage(p, sotsStageGolemTold)
			}
		}, "before")
	case isPlayer && family == "matthew" &&
		sotsLineMatch(`^Don't worry\. I'm here to kill the demon!`, text):
		chain(func() {
			if q.stage(p) == sotsStageGolemTold {
				q.setStage(p, sotsStageBookShown)
			}
		}, "before")
	case family == "matthew" && sotsLineMatch(`^Are you prepared for the ritual\?`, text):
		chain(func() { q.scheduleRitualCall(p) }, "after")
	case family == "golem" && sotsLineMatch(`^I cannot do that\. It is forbidden for a golem to enter the portal`, text):
		chain(func() {
			if q.stage(p) >= sotsStageRitualDone {
				q.setBits(p, q.bits(p)|sotsBitGolemRefuse)
				q.syncVarbits(p)
			}
		}, "after")
	case isPlayer && family == "badden" &&
		sotsLineMatch(`^You'll need to hold this sigil for the ritual`, text):
		chain(func() { q.recruitHelper(p, sotsBitBadden, event.NPC) }, "after")
	case isPlayer && family == "reen" &&
		sotsLineMatch(`^Now take this demonic sigil, and hurry inside`, text):
		chain(func() { q.recruitHelper(p, sotsBitReen, event.NPC) }, "after")
	case isPlayer && family == "golem" &&
		sotsLineMatch(`^Take this demonic sigil and go through the portal`, text):
		chain(func() { q.recruitHelper(p, sotsBitGolem, event.NPC) }, "after")
	case family == "matthew" && sotsLineMatch(`^\*gulp\*`, text):
		chain(func() {
			if q.stage(p) == sotsStagePrepare &&
				q.bits(p)&sotsAllArrived == sotsAllArrived {
				q.setStage(p, sotsStageReady)
			}
		}, "after")
	}
	// Emotes.
	emote := func(who string, sequence int) {
		if npc := q.wizard(p, who); npc != nil && npc.IsRegistered() {
			npc.PerformAnimation(sequence, 0)
		}
	}
	switch {
	case family == "badden" && sotsLineMatch(`^As that foul construct over there proves`, text):
		chain(func() { emote("badden", 2891) }, "before")
	case family == "badden" && sotsLineMatch(`^The golem, yes! An abomination`, text):
		chain(func() { emote("badden", 859) }, "before")
	case family == "denath" && sotsLineMatch(`^You shall have every wish granted`, text):
		chain(func() {
			emote("denath", 861)
			q.removeWizard(p, "dave")
		}, "before")
	case family == "patrick" && sotsLineMatch(`^Where'd he go\?`, text):
		chain(func() { emote("patrick", 857) }, "before")
	case family == "tanya" && sotsLineMatch(`(?i)ha ha|he he|tee hee`, text):
		chain(func() {
			if npc := q.wizard(p, "tanya"); npc != nil && npc.IsRegistered() {
				npc.ForceChat("Ha ha ha!")
			}
		}, "before")
	case family == "denath" && sotsLineMatch(`^It is time for the ritual to commence!`, text):
		chain(func() {
			if npc := q.wizard(p, "denath"); npc != nil && npc.IsRegistered() {
				npc.ForceChat(text)
			}
		}, "before")
	case family == "matthew" && stage == sotsStageSummoned &&
		sotsLineMatch(`^Aaaargh!$`, text):
		chain(func() { q.killMatthew(p) }, "before")
	}
	// Escort beats.
	if q.phase[p] == "escort" {
		switch {
		case sotsLineMatch(`^Indeed\? Well we are one wizard short`, text):
			chain(func() { q.escortWallsDown(p) }, "after")
		case sotsLineMatch(`^So you wish to join us\?`, text):
			chain(func() {
				q.phase[p] = ""
				q.endCutscene(p)
			}, "after")
		}
	}
	// First-ritual closing beats.
	if q.phase[p] == "first-ritual-close" {
		switch {
		case sotsLineMatch(`^I'm getting out of here!`, text):
			chain(func() { q.runAway(p) }, "before")
		case sotsLineMatch(`^Quick, `, text):
			chain(func() { q.endClosing(p) }, "before")
		case sotsLineMatch(`^What was that\?!`, text):
			chain(func() {
				scene := q.roomScene(p, "first-ritual-close")
				q.closedLoc[p] = q.phaseLoc(p, scene, sotsPortalCloseObj, 2719, 4883, 0)
				sotsShake(p, 10)
			}, "before")
		case sotsLineMatch(`^Look! The portal's closing!`, text):
			chain(func() {
				if sender := sotsSenderOf(p); sender != nil {
					sender.SendSoundEffect(1311, 0, 0, 0)
				}
			}, "before")
		}
	}
}

// ---- menu shaping + choice ----

func sotsIsWordOption(text string) bool {
	for _, word := range sotsWords {
		if strings.EqualFold(strings.TrimSpace(text), word) {
			return true
		}
	}
	return false
}

func (q *shadowOfTheStorm) dialogueMenu(event *game.NpcDialogueMenuEvent) {
	if event == nil || event.Player == nil || !sotsOwnNPC(event.NPCID) {
		return
	}
	p := event.Player
	// Badden topics: reopened menu swaps to the topic list
	// minus the last chosen of the first two topics.
	if sotsBaddenIDs[event.NPCID] && event.Chosen == "Reen sent me." {
		topics := []string{
			"Tell me more about Agrith-Naar.",
			"Tell me more about Denath.",
			"So what do you want me to do?",
		}
		for _, history := range event.History {
			var texts []string
			for _, option := range history.Step.Options {
				texts = append(texts, option.Text)
			}
			if len(texts) == 3 && texts[0] == topics[0] && texts[1] == topics[1] {
				var kept []definition.DialogueOptionStep
				for _, option := range history.Step.Options {
					if option.Text == q.baddenTopic[p] &&
						option.Text != topics[2] {
						continue
					}
					kept = append(kept, option)
				}
				if len(kept) > 0 {
					event.Options = kept
				}
				return
			}
		}
	}
	// Drop the just-chosen option on reopened menus (never
	// ritual word menus).
	if len(event.Options) >= 3 && event.Chosen != "" {
		for _, option := range event.Options {
			if sotsIsWordOption(option.Text) {
				return
			}
		}
		var kept []definition.DialogueOptionStep
		for _, option := range event.Options {
			if option.Text != event.Chosen {
				kept = append(kept, option)
			}
		}
		if len(kept) >= 1 && len(kept) < len(event.Options) {
			event.Options = kept
		}
	}
}

func (q *shadowOfTheStorm) dialogueChoice(event *game.NpcDialogueChoiceEvent) {
	if event == nil || event.Player == nil || !sotsOwnNPC(event.NPCID) {
		return
	}
	p := event.Player
	option := strings.TrimSpace(event.Option)
	if sotsIsWordOption(option) &&
		(sotsDenathIDs[event.NPCID] || sotsMatthewIDs[event.NPCID]) {
		for i, word := range sotsWords {
			if strings.EqualFold(option, word) {
				picks := q.picks[p]
				if len(picks) >= 5 {
					picks = nil
				}
				q.picks[p] = append(picks, i)
			}
		}
		q.ritualWord(p)
		return
	}
	if q.stage(p) == sotsStageKilled {
		if skill, ok := sotsSkillByOption[option]; ok {
			p.SetAttribute(sotsRewardAttr, skill)
			return
		}
	}
	if (sotsDenathIDs[event.NPCID] || sotsDaveIDs[event.NPCID]) &&
		(option == "What do I have to do?" || option == "I forgot the incantation.") {
		stage := q.stage(p)
		if stage >= sotsStageInfiltrate && stage <= sotsStageInGroup {
			q.assignIncantation(p)
		}
	}
	if sotsBaddenIDs[event.NPCID] {
		q.baddenTopic[p] = option
	}
}

// ---- escort ----

func (q *shadowOfTheStorm) startEscort(p *game.Player) {
	if q.stage(p) != sotsStageInfiltrate {
		return
	}
	q.setStage(p, sotsStageInGroup)
	p.SendMessage("Evil Dave escorts you into the demonic throne room.")
	q.scenes.Fade(p, true)
	q.rt.p81Later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		p81Move(p, game.Location{X: 2720, Y: 4883, Z: 2})
		scene := q.roomScene(p, "escort")
		q.beginCutscene(p)
		// Invisible walls pen the escort route.
		for y := 4890; y <= 4906; y++ {
			q.scenes.LocShape(scene, SceneLoc{
				ID: 3550, Tile: SourceTile{X: 2721, Y: y, Z: 2},
				Type: 0, Face: 0,
			}, nil)
			q.scenes.LocShape(scene, SceneLoc{
				ID: 3550, Tile: SourceTile{X: 2719, Y: y, Z: 2},
				Type: 0, Face: 2,
			}, nil)
		}
		q.ensureWizardNpcs(p)
		if sender := sotsSenderOf(p); sender != nil {
			sender.SendJingle(91, 0)
		}
		q.scenes.Fade(p, false)
		q.scenes.Camera(p, CameraTile{X: 2720, Y: 4883, Height: 400},
			CameraTile{X: 2720, Y: 4900, Height: 100}, DefaultCameraRates)
		// Walk Dave and the player up the hall, then play the
		// escort transcript continuation.
		if dave := q.wizard(p, "dave"); dave == nil {
			npc := q.api.SpawnNpc(902, game.Location{X: 2720, Y: 4884, Z: 2}, p)
			if npc != nil {
				npc.SetOwnerOnly(true)
				if q.wizards[p] == nil {
					q.wizards[p] = map[string]*game.NPC{}
				}
				q.wizards[p]["dave"] = npc
			}
		}
		q.rt.p81Later(p, 4, func() {
			if !p.IsRegistered() || q.phase[p] != "escort" {
				return
			}
			if dave := q.wizard(p, "dave"); dave != nil {
				if queue := dave.MovementQueue(); queue != nil {
					queue.WalkToTile(game.Location{X: 2720, Y: 4896, Z: 2}, nil, nil, false, 0)
				}
			}
			p81WalkTo(p, game.Location{X: 2720, Y: 4895, Z: 2}, nil)
		})
		q.rt.p81Later(p, 12, func() {
			if !p.IsRegistered() || q.phase[p] != "escort" {
				return
			}
			q.play(p, 897, "infiltrating-the-wizards", q.wizard(p, "denath"))
			q.guardCutscene(p, scene, "escort", func() {
				q.phase[p] = ""
				q.endCutscene(p)
			})
		})
	})
}

func (q *shadowOfTheStorm) escortWallsDown(p *game.Player) {
	scene := q.scenes.Get(p)
	if scene == nil {
		return
	}
	var kept []*game.GameObject
	for _, loc := range scene.Locs {
		if loc.ID() == 3550 {
			if manager := q.api.GetObjectManager(); manager != nil {
				manager.Deregister(loc, true)
			}
			continue
		}
		kept = append(kept, loc)
	}
	scene.Locs = kept
	q.scenes.Camera(p, CameraTile{X: 2720, Y: 4890, Height: 350},
		CameraTile{X: 2720, Y: 4900, Height: 100}, DefaultCameraRates)
}

// ---- ritual call + assembly ----

func (q *shadowOfTheStorm) scheduleRitualCall(p *game.Player) {
	if q.stage(p) != sotsStageBookShown || !sotsInThroneRoom(p) {
		return
	}
	q.rt.p81Later(p, 9, func() {
		if !p.IsRegistered() || q.stage(p) != sotsStageBookShown ||
			!sotsInThroneRoom(p) {
			return
		}
		q.setStage(p, sotsStageRitual)
		q.playTrack(p, 519)
		q.play(p, 897, "performing-the-ritual", q.wizard(p, "denath"))
	})
}

func (q *shadowOfTheStorm) assembleRitual(p *game.Player) {
	stage := q.stage(p)
	if stage == sotsStageRitual {
		p81Move(p, sotsFirstSpot)
		q.roomScene(p, "")
		q.ensureWizardNpcs(p)
		q.play(p, 897, sotsFirstRitualVar, q.wizard(p, "denath"))
	} else if stage == sotsStageReady {
		p81Move(p, sotsSecondSpot)
		q.roomScene(p, "")
		q.ensureWizardNpcs(p)
		q.play(p, 903, sotsSecondRitualVar, q.wizard(p, "matthew"))
	}
}

// ritualWord plays the chant beat for one picked word.
func (q *shadowOfTheStorm) ritualWord(p *game.Player) {
	q.phase[p] = "chant"
	q.holdSigils(p, true)
	p.PerformAnimation(2879, 0)
	q.scenes.Camera(p, CameraTile{X: 2717, Y: 4895, Height: 350},
		CameraTile{X: 2720, Y: 4900, Height: 100}, DefaultCameraRates)
}

// chantAlone: sigil Chant outside the ritual spots.
func (q *shadowOfTheStorm) chantAlone(p *game.Player) {
	var ask func(n int, words []string)
	ask = func(n int, words []string) {
		if n == 5 {
			p.PerformAnimation(-1, 0)
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
			game.SendStatementDialogue(p, "Nothing interesting happens.", false)
			return
		}
		pairs := []any{}
		for _, word := range sotsWords {
			word := word
			pairs = append(pairs, word, func() {
				p.ForceChat(word)
				p.PerformAnimation(2879, 0)
				ask(n+1, append(words, word))
			})
		}
		q.api.SendMultiChatboxPrompt(p, "Select a word.", pairs...)
	}
	ask(0, nil)
}

// sigilChant routes the sigil's Chant option.
func (q *shadowOfTheStorm) sigilChant(p *game.Player) {
	stage := q.stage(p)
	loc := p.Location()
	switch {
	case stage == sotsStageRitual && loc == sotsFirstSpot:
		q.beginChant(p, true)
	case stage == sotsStageReady && loc == sotsSecondSpot:
		q.beginChant(p, false)
	default:
		q.chantAlone(p)
	}
}

var sotsOutcomeIDs = map[string]bool{
	"U6mX5q": true, "q1RJ9d": true, "bAuvv8": true, "P8GKUN": true,
}

// outcomeSteps returns the body of the outcome condition step
// in a ritual variant, with unavailable steps replaced by the
// BOOM message step.
func (q *shadowOfTheStorm) outcomeSteps(variant, conditionID string) []definition.DialogueStep {
	record := q.rt.transcriptRecord(sotsPage)
	if record == nil {
		return nil
	}
	var find func(steps []definition.DialogueStep) []definition.DialogueStep
	find = func(steps []definition.DialogueStep) []definition.DialogueStep {
		for _, step := range steps {
			if step.ID == conditionID {
				return step.Steps
			}
			if found := find(step.Steps); found != nil {
				return found
			}
			for _, option := range step.Options {
				if found := find(option.Steps); found != nil {
					return found
				}
			}
		}
		return nil
	}
	body := find(record.Variants[variant])
	var out []definition.DialogueStep
	for _, step := range body {
		if step.Type == "unavailable" {
			out = append(out, definition.DialogueStep{
				Type: "message", Text: "<col=800000>BOOM!",
				HasText: true, ID: "shadow-boom",
			})
			continue
		}
		out = append(out, step)
	}
	return out
}

// beginChant expands the ritual transcript: outcome conditions
// dropped, the single word choice repeated five times with
// [Word N] echo lines interleaved.
func (q *shadowOfTheStorm) beginChant(p *game.Player, first bool) {
	q.picks[p] = nil
	q.phase[p] = "chant"
	q.holdSigils(p, true)
	variant := sotsSecondRitualVar
	npcID := 903
	if first {
		variant = sotsFirstRitualVar
		npcID = 897
	}
	q.rt.startTranscriptSelect(p, npcID, sotsPage, variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var out []definition.DialogueStep
			expanded := false
			for _, step := range steps {
				if step.Type == "condition" && sotsOutcomeIDs[step.ID] {
					continue
				}
				if step.Type == "choice" && !expanded {
					expanded = true
					for i := 1; i <= 5; i++ {
						out = append(out, step)
						echo := "[Word " + itoa(i) + "]"
						if i == 5 {
							echo = "[Word 5!]"
						}
						out = append(out, definition.DialogueStep{
							Type: "line", PlayerText: echo, HasPlayer: true,
						})
						out = append(out, definition.DialogueStep{
							Type: "line", NPCText: "[Everyone] " + echo,
							HasNPC: true, Speaker: "Everyone", HasSpeaker: true,
							Presentation: "overhead",
						})
					}
					continue
				}
				out = append(out, step)
			}
			return out
		})
	scene := q.scenes.Get(p)
	if scene == nil {
		scene = q.roomScene(p, "chant")
	}
	shut := 0
	var watch func()
	watch = func() {
		if !p.IsRegistered() || q.phase[p] != "chant" {
			return
		}
		if q.scenes.ChatOpen(p) {
			shut = 0
		} else {
			shut++
			if len(q.picks[p]) >= 5 {
				if first {
					q.resolveFirstRitual(p)
				} else {
					q.resolveSecondRitual(p)
				}
				return
			}
			if shut >= 3 {
				q.abandonChant(p)
				return
			}
		}
		q.scenes.Later(scene, 1, watch)
	}
	q.scenes.Later(scene, 1, watch)
}

func (q *shadowOfTheStorm) abandonChant(p *game.Player) {
	q.phase[p] = ""
	q.picks[p] = nil
	q.holdSigils(p, false)
	p.PerformAnimation(-1, 0)
	if sender := sotsSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

func (q *shadowOfTheStorm) picksCorrect(p *game.Player, first bool) bool {
	picks := q.picks[p]
	if len(picks) != 5 {
		return false
	}
	for i := 0; i < 5; i++ {
		want := q.wordAt(p, i) - 1
		if first {
			want = q.wordAt(p, 4-i) - 1
		}
		if picks[i] != want {
			return false
		}
	}
	return true
}

func (q *shadowOfTheStorm) resolveFirstRitual(p *game.Player) {
	correct := q.picksCorrect(p, true)
	q.animateRitualCast(p, true, correct)
	if !correct {
		q.rt.p81Later(p, 3, func() {
			if !p.IsRegistered() {
				return
			}
			if denath := q.wizard(p, "denath"); denath != nil && denath.IsRegistered() {
				denath.ForceChat("You fool! Do it again, and get it right!")
			}
			q.playOutcome(p, 897, sotsFirstRitualVar, "U6mX5q")
		})
		q.rt.p81Later(p, 5, func() {
			if !p.IsRegistered() {
				return
			}
			p.PerformAnimation(-1, 0)
			q.holdSigils(p, false)
			q.phase[p] = ""
			if denath := q.wizard(p, "denath"); denath != nil && denath.IsRegistered() {
				denath.ForceChat(p.GetDisplayName() + " will lead us in the incantation.")
			}
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
		})
		return
	}
	q.setStage(p, sotsStageRitualDone)
	q.rt.p81Later(p, 3, func() {
		if !p.IsRegistered() {
			return
		}
		scene := q.roomScene(p, "first-ritual-close")
		q.beginCutscene(p)
		p.SendMessage("")
		circle := q.phaseLoc(p, scene, sotsCircleObject, 2719, 4899, 0)
		if sender := sotsSenderOf(p); sender != nil {
			sender.SendSoundEffect(1313, 0, 0, 0)
		}
		q.scenes.Camera(p, CameraTile{X: 2717, Y: 4895, Height: 350},
			CameraTile{X: 2719, Y: 4899, Height: 100}, DefaultCameraRates)
		q.playOutcome(p, 897, sotsFirstRitualVar, "q1RJ9d")
		q.guardCutscene(p, scene, "first-ritual-close", func() {
			q.endClosing(p)
		})
		q.scenes.Later(scene, 6, func() {
			if denath := q.wizard(p, "denath"); denath != nil && denath.IsRegistered() {
				denath.PerformGraphic(482, 0, 0)
			}
		})
		q.scenes.Later(scene, 9, func() {
			if denath := q.wizard(p, "denath"); denath != nil && denath.IsRegistered() {
				denath.PerformAnimation(2888, 0)
			}
		})
		q.scenes.Later(scene, 12, func() {
			q.setBits(p, q.bits(p)|sotsBitDenath)
			q.removeWizard(p, "denath")
			q.removeSceneLoc(p, circle)
			q.dropFor(p, sotsSigilItem, sotsRitualCenter)
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendAreaSound(201, 2720, 4900, 2, 1, 0, 5, 0)
			}
			q.syncVarbits(p)
		})
		q.scenes.Later(scene, 14, func() { q.holdSigils(p, false) })
	})
}

func (q *shadowOfTheStorm) playOutcome(p *game.Player, npcID int, variant, conditionID string) {
	steps := q.outcomeSteps(variant, conditionID)
	if len(steps) == 0 {
		return
	}
	q.rt.startTranscriptSelect(p, npcID, sotsPage, variant, nil,
		func([]definition.DialogueStep) []definition.DialogueStep {
			return steps
		})
}

func (q *shadowOfTheStorm) runAway(p *game.Player) {
	for _, key := range []string{"eric", "tanya"} {
		if npc := q.wizard(p, key); npc != nil && npc.IsRegistered() {
			q.leaving[npc] = true
			if queue := npc.MovementQueue(); queue != nil {
				queue.WalkToTile(game.Location{X: 2720, Y: 4884, Z: 2}, nil, nil, false, 0)
			}
			npcCopy := npc
			keyCopy := key
			q.rt.p81Later(p, 8, func() {
				if q.wizard(p, keyCopy) == npcCopy {
					q.removeWizard(p, keyCopy)
				}
			})
		}
	}
}

func (q *shadowOfTheStorm) endClosing(p *game.Player) {
	if q.phase[p] != "first-ritual-close" {
		return
	}
	q.phase[p] = ""
	q.endCutscene(p)
	q.ensureWizardNpcs(p)
}

// ---- portal closing / Tanya ----

func (q *shadowOfTheStorm) tanyaKilled(p *game.Player) bool {
	if q.bits(p)&sotsBitTanya != 0 {
		return false
	}
	q.setBits(p, q.bits(p)|sotsBitTanya)
	if q.stage(p) < sotsStagePrepare {
		q.setStage(p, sotsStagePrepare)
	}
	q.syncVarbits(p)
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		tile := game.Location{X: 2722, Y: 4905, Z: 0}
		q.dropFor(p, sotsSigilItem, tile)
		q.dropFor(p, sotsBonesItem, tile)
	})
	return true
}

func (q *shadowOfTheStorm) beginPortalClosing(p *game.Player) {
	q.scenes.End(p, false)
	q.removeAllWizards(p)
	p81Move(p, game.Location{X: 2721, Y: 4911, Z: 0})
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		scene := q.scenes.Open(p, "shadow-portal",
			[]SceneBounds{{MinX: 2706, MaxX: 2738, MinY: 4879, MaxY: 4918, Z: 0}},
			SceneRules{}, OpenOptions{})
		q.phase[p] = "portal-closing"
		q.beginCutscene(p)
		face := SourceTile{X: 2722, Y: 4904, Z: 0}
		tanya := q.scenes.Actor(scene, 919,
			SourceTile{X: 2722, Y: 4905, Z: 0}, &face)
		var ghosts []*game.NPC
		for x := 2721; x <= 2723; x++ {
			ghostFace := SourceTile{X: 2722, Y: 4905, Z: 0}
			if ghost := q.scenes.Actor(scene, 1989,
				SourceTile{X: x, Y: 4904, Z: 0}, &ghostFace); ghost != nil {
				ghosts = append(ghosts, ghost)
			}
		}
		q.scenes.Camera(p, CameraTile{X: 2721, Y: 4897, Height: 350},
			CameraTile{X: 2722, Y: 4911, Height: 25}, DefaultCameraRates)
		if sender := sotsSenderOf(p); sender != nil {
			sender.SendSoundEffect(436, 0, 0, 0)
		}
		q.playTrack(p, 519)
		if tanya != nil {
			tanya.PerformAnimation(425, 0)
		}
		q.scenes.Later(scene, 2, func() {
			if tanya != nil && tanya.IsRegistered() {
				tanya.PerformAnimation(425, 0)
			}
		})
		q.scenes.Later(scene, 4, func() {
			if tanya != nil && tanya.IsRegistered() {
				tanya.PerformAnimation(836, 0)
			}
		})
		q.scenes.Later(scene, 6, func() {
			for _, ghost := range ghosts {
				if ghost.IsRegistered() {
					ghost.PerformAnimation(5532, 0)
				}
			}
		})
		q.scenes.Later(scene, 7, func() {
			if tanya != nil {
				q.scenes.RemoveActor(scene, tanya)
			}
			for _, ghost := range ghosts {
				q.scenes.RemoveActor(scene, ghost)
			}
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendSoundEffect(438, 0, 0, 0)
			}
			if q.tanyaKilled(p) {
				p.SendMessage("You see Tanya killed by ghosts!")
			}
		})
		q.scenes.Later(scene, 10, func() {
			q.phase[p] = ""
			q.endCutscene(p)
			q.scenes.End(p, false)
		})
	})
}

// ---- recruiting helpers ----

func (q *shadowOfTheStorm) recruitEvilDave(p *game.Player) {
	if q.bits(p)&sotsBitDave != 0 {
		return
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		q.afterDialogue(p, func() {
			q.rt.startTranscriptSelect(p, 902, sotsPage,
				"performing-the-ritual-talking-to-evil-dave-2", nil,
				func([]definition.DialogueStep) []definition.DialogueStep {
					return []definition.DialogueStep{{
						Type: "line", HasNPC: true,
						NPCText: "But you'll need to free some inventory space first!",
					}}
				})
		})
		return
	}
	q.setBits(p, q.bits(p)|sotsBitDave)
	p81Give(p, sotsSigilItem, 1)
	q.syncVarbits(p)
	q.scheduleArrival(p, sotsBitDave)
	q.spawnWalker(p, sotsDaveWalking,
		game.Location{X: 2722, Y: 4906, Z: 0}, 9)
}

func (q *shadowOfTheStorm) recruitHelper(p *game.Player, bit int, talked *game.NPC) {
	stage := q.stage(p)
	if stage < sotsStageRitualDone || stage >= sotsStageSummoned {
		return
	}
	if q.bits(p)&bit != 0 || !sotsHas(p, sotsSigilItem) {
		return
	}
	p81Delete(p, sotsSigilItem, 1)
	q.setBits(p, q.bits(p)|bit)
	q.syncVarbits(p)
	q.scheduleArrival(p, bit)
	walkerID := map[int]int{
		sotsBitBadden: sotsBaddenWalking,
		sotsBitReen:   sotsReenWalking,
		sotsBitGolem:  sotsGolemWalking,
	}[bit]
	tile := p.Location()
	if talked != nil {
		tile = talked.Location()
	}
	ticks := map[int]int{
		sotsBitBadden: 8, sotsBitReen: 6, sotsBitGolem: 6,
	}[bit]
	q.spawnWalkerAt(p, walkerID, tile,
		game.Location{X: 3491, Y: 3090, Z: 0}, ticks)
}

func (q *shadowOfTheStorm) spawnWalker(p *game.Player, npcID int, target game.Location, ticks int) {
	q.spawnWalkerAt(p, npcID, p.Location(), target, ticks)
}

func (q *shadowOfTheStorm) spawnWalkerAt(p *game.Player, npcID int, from, target game.Location, ticks int) {
	npc := q.api.SpawnNpc(npcID, from, p)
	if npc == nil {
		return
	}
	npc.SetOwnerOnly(true)
	if q.walkers[p] == nil {
		q.walkers[p] = map[*game.NPC]bool{}
	}
	q.walkers[p][npc] = true
	if queue := npc.MovementQueue(); queue != nil {
		queue.WalkToTile(target, nil, nil, false, 0)
	}
	q.rt.p81Later(p, ticks, func() {
		delete(q.walkers[p], npc)
		q.api.RemoveNpc(npc)
	})
}

func (q *shadowOfTheStorm) scheduleArrival(p *game.Player, bit int) {
	arrived := sotsArrivedBit[bit]
	if q.bits(p)&arrived != 0 {
		return
	}
	q.rt.p81Later(p, sotsArrivalTicks[bit], func() {
		if !p.IsRegistered() {
			return
		}
		q.setBits(p, q.bits(p)|arrived)
		q.syncVarbits(p)
		q.ensureWizardNpcs(p)
	})
}

// ---- second ritual + summoning ----

func (q *shadowOfTheStorm) resolveSecondRitual(p *game.Player) {
	correct := q.picksCorrect(p, false)
	q.animateRitualCast(p, true, correct)
	if !correct {
		q.rt.p81Later(p, 3, func() {
			if !p.IsRegistered() {
				return
			}
			if matthew := q.wizard(p, "matthew"); matthew != nil && matthew.IsRegistered() {
				matthew.ForceChat("No, we need to perform the ritual forwards, as it appears in the book!")
			}
			q.playOutcome(p, 903, sotsSecondRitualVar, "bAuvv8")
			q.holdSigils(p, false)
			q.phase[p] = ""
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
		})
		return
	}
	q.setStage(p, sotsStageSummoned)
	q.rt.p81Later(p, 3, func() {
		if !p.IsRegistered() {
			return
		}
		scene := q.roomScene(p, "summoning")
		q.beginCutscene(p)
		p.SendMessage("")
		circle := q.phaseLoc(p, scene, sotsCircleObject, 2719, 4899, 0)
		q.removeSceneLoc(p, q.closedLoc[p])
		delete(q.closedLoc, p)
		if sender := sotsSenderOf(p); sender != nil {
			sender.SendSoundEffect(1313, 0, 0, 0)
		}
		q.scenes.Camera(p, CameraTile{X: 2717, Y: 4895, Height: 350},
			CameraTile{X: 2719, Y: 4899, Height: 100}, DefaultCameraRates)
		q.scenes.Later(scene, 3, func() {
			q.spawnAgrith(p)
			q.playOutcome(p, 903, sotsSecondRitualVar, "P8GKUN")
			q.guardCutscene(p, scene, "summoning", func() {
				q.demonAttacks(p)
			})
		})
		q.scenes.Later(scene, 9, func() {
			q.removeSceneLoc(p, circle)
		})
	})
}

func (q *shadowOfTheStorm) spawnAgrith(p *game.Player) *game.NPC {
	if demon := q.demon[p]; demon != nil && demon.IsRegistered() {
		return demon
	}
	scene := q.roomScene(p, q.phase[p])
	demon := q.scenes.Actor(scene, sotsAgrithNPCID,
		SourceTile{X: sotsDemonTile.X, Y: sotsDemonTile.Y, Z: 2}, nil)
	if demon == nil {
		return nil
	}
	if queue := demon.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	demon.PerformAnimation(4623, 0)
	demon.PerformGraphic(482, 0, 0)
	if sender := sotsSenderOf(p); sender != nil {
		sender.SendSoundEffect(1312, 0, 0, 0)
	}
	q.playTrack(p, 520)
	q.demon[p] = demon
	return demon
}

func (q *shadowOfTheStorm) demonFireBlastMatthew(p *game.Player) {
	demon := q.demon[p]
	matthew := q.wizard(p, "matthew")
	if demon == nil || !demon.IsRegistered() {
		return
	}
	demon.PerformAnimation(69, 0)
	if sender := sotsSenderOf(p); sender != nil {
		sender.SendSoundEffect(155, 0, 0, 0)
		if matthew != nil {
			sender.SendProjectile(demon.Location(), matthew.Location(),
				0, 10, 130, 30, 30, -1, 0, 0, 0, -1)
		}
	}
}

func (q *shadowOfTheStorm) killMatthew(p *game.Player) {
	if q.bits(p)&sotsBitMatthew != 0 {
		return
	}
	q.setBits(p, q.bits(p)|sotsBitMatthew)
	q.syncVarbits(p)
	matthew := q.wizard(p, "matthew")
	if matthew == nil || !matthew.IsRegistered() {
		return
	}
	tile := matthew.Location()
	matthew.PerformGraphic(131, 100, 0)
	matthew.PerformAnimation(836, 30)
	matthew.ForceChat("Aaaargh!")
	q.rt.p81Later(p, 3, func() {
		q.removeWizard(p, "matthew")
		q.dropFor(p, sotsBonesItem, tile)
	})
}

func (q *shadowOfTheStorm) demonAttacks(p *game.Player) {
	if q.phase[p] != "summoning" && q.stage(p) != sotsStageSummoned {
		return
	}
	q.killMatthew(p)
	demon := q.spawnAgrith(p)
	q.phase[p] = "fight"
	q.holdSigils(p, false)
	q.endCutscene(p)
	for key, npc := range q.wizards[p] {
		if npc == nil || !npc.IsRegistered() {
			continue
		}
		center := sotsDemonTile
		npc.SetPositionToFace(&center)
		if target, ok := sotsScatter[key]; ok {
			if queue := npc.MovementQueue(); queue != nil {
				queue.WalkToTile(game.Location{X: target[0], Y: target[1], Z: 2}, nil, nil, false, 0)
			}
			npcCopy := npc
			q.rt.p81Later(p, 10, func() {
				if npcCopy.IsRegistered() {
					if coordinator := npcCopy.MovementCoordinator(); coordinator != nil {
						coordinator.SetRadius(8)
					}
				}
			})
		}
	}
	if demon != nil && demon.IsRegistered() {
		demon.GetCombat().Attack(&p.Mobile)
	}
}

// ---- Agrith-Naar combat ----

type sotsAgrithCombat struct {
	game.BaseCombatMethod
	quest *shadowOfTheStorm
	style game.CombatType
}

func (m *sotsAgrithCombat) Type() game.CombatType {
	if m.style == 0 {
		return game.CombatTypeMagic
	}
	return m.style
}

func sotsMeleeReach(attacker *game.NPC, target *game.Player) bool {
	a := attacker.Location()
	b := target.Location()
	if a.Z != b.Z {
		return false
	}
	size := attacker.Size()
	if size < 1 {
		size = 1
	}
	dx := 0
	if b.X < a.X {
		dx = a.X - b.X
	} else if b.X > a.X+size-1 {
		dx = b.X - (a.X + size - 1)
	}
	dy := 0
	if b.Y < a.Y {
		dy = a.Y - b.Y
	} else if b.Y > a.Y+size-1 {
		dy = b.Y - (a.Y + size - 1)
	}
	if dx == 0 && dy == 0 {
		return false
	}
	return dx <= 1 && dy <= 1
}

func (m *sotsAgrithCombat) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	player := target.AsPlayer()
	if npc == nil || player == nil {
		return
	}
	if sotsMeleeReach(npc, player) &&
		!game.PrayerActive(target, game.PrayerProtectFromMelee) {
		m.style = game.CombatTypeMelee
		npc.PerformAnimation(4679, 0)
		return
	}
	m.style = game.CombatTypeMagic
	npc.PerformAnimation(69, 0)
	sender := sotsSenderOf(player)
	if sender == nil {
		return
	}
	if !sotsMeleeReach(npc, player) &&
		game.PrayerActive(target, game.PrayerProtectFromMagic) {
		// Telekinetic grab: pull the player to the demon.
		sender.SendSoundEffect(3006, 0, 0, 0)
		sender.SendProjectile(npc.Location(), player.Location(),
			0, 10, 143, 30, 30, -1, 0, 0, 0, -1)
		m.quest.telegrab(player, npc)
		return
	}
	sender.SendSoundEffect(155, 0, 0, 0)
	sender.SendProjectile(npc.Location(), player.Location(),
		0, 10, 130, 30, 30, -1, 0, 0, 0, -1)
}

func (m *sotsAgrithCombat) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	var hits []*game.PendingHit
	if m.Type() == game.CombatTypeMelee {
		hits = game.MeleeMethod.Hits(attacker, target)
	} else {
		hits = game.MagicMethod.Hits(attacker, target)
	}
	player := target.AsPlayer()
	for _, hit := range hits {
		if hit.TotalDamage() > 10 {
			hit.SetTotalDamage(10)
		}
		if m.Type() == game.CombatTypeMagic && player != nil {
			if hit.IsAccurate() {
				player.PerformGraphic(128, 0, 1)
				if sender := sotsSenderOf(player); sender != nil {
					sender.SendSoundEffect(156, 0, 1, 0)
				}
			} else {
				hit.WithoutHitsplat()
				player.PerformGraphic(85, 0, 1)
				if sender := sotsSenderOf(player); sender != nil {
					sender.SendSoundEffect(227, 0, 1, 0)
				}
			}
		}
	}
	return hits
}

func (m *sotsAgrithCombat) AttackSpeed(attacker *game.Mobile) int    { return 4 }
func (m *sotsAgrithCombat) AttackDistance(attacker *game.Mobile) int { return 32 }

func (q *shadowOfTheStorm) telegrab(p *game.Player, demon *game.NPC) {
	from := demon.Location()
	size := demon.Size()
	if size < 1 {
		size = 1
	}
	// Nearest tile on the ring around the footprint.
	best := game.Location{X: from.X - 1, Y: from.Y, Z: from.Z}
	bestDistance := 1 << 30
	at := p.Location()
	for x := from.X - 1; x <= from.X+size; x++ {
		for y := from.Y - 1; y <= from.Y+size; y++ {
			if x >= from.X && x < from.X+size && y >= from.Y && y < from.Y+size {
				continue
			}
			dx := x - at.X
			dy := y - at.Y
			if dx < 0 {
				dx = -dx
			}
			if dy < 0 {
				dy = -dy
			}
			if dx+dy < bestDistance {
				bestDistance = dx + dy
				best = game.Location{X: x, Y: y, Z: from.Z}
			}
		}
	}
	q.rt.p81Later(p, 2, func() {
		if !p.IsRegistered() || !demon.IsRegistered() {
			return
		}
		p81Move(p, best)
		p.PerformGraphic(409, 0, 0)
		if sender := sotsSenderOf(p); sender != nil {
			sender.SendSoundEffect(3007, 0, 0, 0)
			sender.SendSoundEffect(1851, 0, 0, 0)
		}
	})
}

func (q *shadowOfTheStorm) demonOwner(npc *game.NPC) *game.Player {
	for p, demon := range q.demon {
		if demon == npc {
			return p
		}
	}
	if npc != nil {
		return npc.Owner()
	}
	return nil
}

func (q *shadowOfTheStorm) npcBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil || event.NPC.ID != sotsAgrithNPCID {
		return
	}
	p := q.demonOwner(event.NPC)
	if p == nil {
		return
	}
	if sotsSilverlightEquipped(p) && sotsMeleeReach(event.NPC, p) {
		return
	}
	event.PreventDeath = true
	event.NPC.SetHitpoints(sotsDemonRegen)
	if sotsSilverlightEquipped(p) {
		p.SendMessage("Silverlight's power can't affect Agrith-Naar from this far away.")
	}
}

func (q *shadowOfTheStorm) npcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || event.NPC.ID != sotsAgrithNPCID {
		return
	}
	p := q.demonOwner(event.NPC)
	if p == nil {
		return
	}
	delete(q.demon, p)
	if q.stage(p) != sotsStageSummoned {
		return
	}
	// Silverlight becomes Darklight.
	converted := false
	if p.Equipment() != nil {
		for slot, item := range p.Equipment().Items() {
			if item.ID() == sotsSilverlightItem || item.ID() == sotsDyedItem {
				p.Equipment().SetItem(slot, game.NewItem(sotsDarklightItem, 1))
				converted = true
				break
			}
		}
		if converted {
			p.Equipment().RefreshItems()
		}
	}
	if !converted {
		if sotsHas(p, sotsSilverlightItem) {
			p81Delete(p, sotsSilverlightItem, 1)
			p81Give(p, sotsDarklightItem, 1)
		} else if sotsHas(p, sotsDyedItem) {
			p81Delete(p, sotsDyedItem, 1)
			p81Give(p, sotsDarklightItem, 1)
		}
	}
	q.setStage(p, sotsStageKilled)
	q.phase[p] = ""
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewItemStatementDialogue(0, sotsDarklightItem,
		"As you strike the final blow, Silverlight is drenched with<br>Agrith-Naar's foul-smelling ichor!"))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		q.play(p, 903, "summoning-agrith-naar-killing-agrith-naar",
			q.wizard(p, "matthew"))
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

func (q *shadowOfTheStorm) completeQuest(p *game.Player) {
	if q.stage(p) != sotsStageKilled {
		return
	}
	skill, chosen := q.chosenSkill(p)
	if !chosen {
		skill = game.SkillStrength
	}
	if def := q.quest.Def(); def != nil {
		def.XPRewards = []XPReward{{
			SkillID: skill, Amount: sotsCombatXP,
			Label: sotsSkillLabel[skill],
		}}
	}
	q.quest.Complete(p, CompleteOptions{})
	q.syncVarbits(p)
	if demon := q.demon[p]; demon != nil {
		q.api.RemoveNpc(demon)
		delete(q.demon, p)
	}
}

func (q *shadowOfTheStorm) equipmentChanged(payload any) {
	// The producer emits *game.EquipmentChangedEvent; the map
	// shape is the older contract. Both name the player.
	var p *game.Player
	switch event := payload.(type) {
	case *game.EquipmentChangedEvent:
		if event != nil {
			p = event.Player
		}
	case map[string]any:
		p, _ = event["player"].(*game.Player)
	}
	if p == nil || q.stage(p) != sotsStageKilled {
		return
	}
	if q.scenes.ChatOpen(p) {
		return
	}
	if p.Equipment() != nil {
		for _, item := range p.Equipment().Items() {
			if item.ID() == sotsDarklightItem {
				return
			}
		}
	}
	q.play(p, 903, "summoning-agrith-naar-killing-agrith-naar",
		q.wizard(p, "matthew"))
}

func (q *shadowOfTheStorm) canUseItem(event *plugins.CanUseItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID == sotsMouldItem &&
		strings.EqualFold(event.Action, "craft") &&
		q.stage(event.Player) >= sotsStageKilled {
		deny := false
		event.Allow = &deny
		event.Player.SendMessage("There is no need to make another sigil now you have defeated Agrith-Naar.")
	}
}

// ---- dyeing Silverlight + clothing ----

func (q *shadowOfTheStorm) dyeSilverlight(p *game.Player, reagentID int) {
	stage := q.stage(p)
	if stage < sotsStageStarted || stage >= sotsStageRitualDone {
		p.SendMessage("You have no reason to do that.")
		return
	}
	if !sotsHas(p, sotsSilverlightItem) || !sotsHas(p, reagentID) {
		return
	}
	for sotsHas(p, sotsSilverlightItem) {
		p81Delete(p, sotsSilverlightItem, 1)
	}
	p81Delete(p, reagentID, 1)
	p81Give(p, sotsDyedItem, 1)
	q.play(p, 893, "to-uzer-dyeing-silverlight-black", nil)
}

var sotsDyeRecipes = map[int]struct {
	result int
	desert string
}{
	1833: {6750, "shirt"}, 1835: {6752, "robe"},
	1027: {1019, ""}, 1007: {1019, ""}, 1021: {1019, ""},
	1031: {1019, ""}, 6959: {1019, ""}, 1029: {1019, ""},
	1023: {1019, ""}, 577: {581, ""}, 579: {1017, ""},
}

func (q *shadowOfTheStorm) dyeClothing(p *game.Player, clothingID int) {
	recipe, ok := sotsDyeRecipes[clothingID]
	if !ok || !sotsHas(p, sotsInkItem) || !sotsHas(p, clothingID) {
		return
	}
	if recipe.desert != "" {
		// Warning box; the objectbox buttons answer it.
		slots := []int{}
		for slot, item := range p.Inventory().Items() {
			if item.ID() == clothingID || item.ID() == sotsInkItem {
				slots = append(slots, slot)
			}
		}
		q.dyeQuestion[p] = &sotsDyeQuestion{clothingID: clothingID, slots: slots}
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewItemStatementDialogue(0, clothingID,
			"If you dye the "+recipe.desert+" black it will no longer provide<br>protection from the desert sun.<br>You will not be able to remove the dye."))
		p.GetDialogueManager().StartDialogues(chain)
		if sender := sotsSenderOf(p); sender != nil {
			sender.SendClientScript(2868, game.ClientScriptString("Cancel|Dye it"))
		}
		return
	}
	q.applyDye(p, clothingID)
}

func (q *shadowOfTheStorm) applyDye(p *game.Player, clothingID int) {
	recipe, ok := sotsDyeRecipes[clothingID]
	if !ok {
		return
	}
	inkSlot, clothingSlot := -1, -1
	for slot, item := range p.Inventory().Items() {
		if item.ID() == sotsInkItem && inkSlot < 0 {
			inkSlot = slot
		}
		if item.ID() == clothingID && clothingSlot < 0 {
			clothingSlot = slot
		}
	}
	if inkSlot < 0 || clothingSlot < 0 {
		return
	}
	p.Inventory().SetItem(inkSlot, game.NewItem(recipe.result, 1))
	p.Inventory().SetItem(clothingSlot, game.NewItem(sotsVialItem, 1))
	p.Inventory().RefreshItems()
	p.Skills().AddExperiences(game.SkillCrafting, 2) // upstream 2.5, truncated
	text := "You dye the " + strings.ToLower(p.ItemName(clothingID)) + " black."
	if recipe.desert != "" {
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewItemStatementDialogue(0, recipe.result, text))
		p.GetDialogueManager().StartDialogues(chain)
	} else {
		sotsSpam(p, text)
	}
}

func (q *shadowOfTheStorm) objectboxButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	question := q.dyeQuestion[event.Player]
	if question == nil {
		return false
	}
	delete(q.dyeQuestion, event.Player)
	if event.Action == 1 {
		q.applyDye(event.Player, question.clothingID)
	}
	return true
}

// ---- items ----

func (q *shadowOfTheStorm) itemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := strings.ToLower(event.Option)
	switch event.ItemID {
	case sotsTomeItem:
		if strings.Contains(option, "read") {
			event.Handled = true
			q.readTome(p)
		}
	case sotsSigilItem:
		if strings.Contains(option, "chant") {
			event.Handled = true
			q.sigilChant(p)
		}
	}
}

func (q *shadowOfTheStorm) readTome(p *game.Player) {
	words := "the words are not yet known to you"
	if q.packedIncantation(p) != 0 {
		var ordered []string
		for i := 0; i < 5; i++ {
			ordered = append(ordered, sotsWords[q.wordAt(p, i)-1])
		}
		words = strings.Join(ordered, " ")
	}
	// Summary pages written for this port (the upstream tome
	// data file is not imported); the player's own word order
	// is inserted.
	spreads := []BookSpread{
		{
			{{Text: "The Confession of Ellemar"}, {Text: ""},
				{Text: "I write this in the last of my strength,"},
				{Text: "that those who come after may undo"},
				{Text: "what my folly has done."}},
			{{Text: "We were seven who called the demon"},
				{Text: "Agrith-Naar into this world, and seven"},
				{Text: "who bound him beneath Uzer when we"},
				{Text: "saw what we had summoned."}},
		},
		{
			{{Text: "The binding holds by five words of"},
				{Text: "power, spoken in their true order:"},
				{Text: ""}, {Text: words}},
			{{Text: "Spoken backwards, the words send the"},
				{Text: "demon back whence he came. Spoken"},
				{Text: "forwards, they call him forth. Guard"},
				{Text: "this book, and guard your tongue."}},
		},
		{
			{{Text: "No common blade can finish him. Only"},
				{Text: "Silverlight, darkened and wielded in"},
				{Text: "close combat, can strike the final"},
				{Text: "blow. Anything else merely feeds him."}},
			{{Text: "Forgive us. We only wanted knowledge."},
				{Text: ""}, {Text: "- Ellemar"}},
		},
	}
	q.rt.openBook(p, "The Confession of Ellemar",
		bookPagesFromSpreads(spreads), nil)
}

func (q *shadowOfTheStorm) itemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID == sotsMushroomObject && event.ItemID == sotsSilverlightItem {
		event.Handled = true
		q.dyeSilverlight(event.Player, sotsMushroomItem)
	}
}

func (q *shadowOfTheStorm) itemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	used, with := event.UsedItemID, event.UsedWithItemID
	reagent := 0
	if used == sotsSilverlightItem && (with == sotsMushroomItem || with == sotsInkItem) {
		reagent = with
	} else if with == sotsSilverlightItem && (used == sotsMushroomItem || used == sotsInkItem) {
		reagent = used
	}
	if reagent != 0 {
		event.Handled = true
		q.dyeSilverlight(p, reagent)
		return
	}
	if used == sotsInkItem {
		if _, ok := sotsDyeRecipes[with]; ok {
			event.Handled = true
			q.dyeClothing(p, with)
		}
	} else if with == sotsInkItem {
		if _, ok := sotsDyeRecipes[used]; ok {
			event.Handled = true
			q.dyeClothing(p, used)
		}
	}
}

func (q *shadowOfTheStorm) itemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID != sotsImplementItem || !sotsGolemIDs[event.NpcID] {
		return
	}
	stage := q.stage(p)
	bits := q.bits(p)
	if stage < sotsStageRitualDone || stage >= sotsStageKilled ||
		bits&sotsBitGolemRefuse == 0 || bits&sotsBitReprogram != 0 {
		return
	}
	event.Handled = true
	q.play(p, 5136, "performing-the-ritual-reprogramming-the-golem", event.Target)
}

// ---- objects: kilns + portal ----

func (q *shadowOfTheStorm) objectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := q.stage(p)
	for index, kilnID := range sotsKilnObjects {
		if event.ObjectID != kilnID {
			continue
		}
		if stage != sotsStageGolemTold {
			return
		}
		event.Handled = true
		switch {
		case index != q.hiddenKiln(p):
			game.SendStatementDialogue(p,
				"You look in the kiln but you see only sand and fragments of ancient golems.", false)
		case sotsHas(p, sotsTomeItem):
			game.SendStatementDialogue(p, "You have already found the book.", false)
		case p.Inventory() != nil && p.Inventory().IsFull():
			p.SendMessage("You don't have enough inventory space.")
		default:
			p.PerformAnimation(881, 0)
			p81Give(p, sotsTomeItem, 1)
			chain := game.NewDialogueChainBuilder()
			chain.Add(game.NewItemStatementDialogue(0, sotsTomeItem,
				"You find a book in the kiln."))
			p.GetDialogueManager().StartDialogues(chain)
		}
		return
	}
	switch event.ObjectID {
	case sotsPortalEnterObj:
		switch {
		case stage >= sotsStageInGroup:
			event.Handled = true
			if q.quest.IsComplete(p) {
				sotsSpam(p, "You step into the portal.")
			}
			p81Move(p, game.Location{X: 2720, Y: 4884, Z: 2})
			q.rt.p81Later(p, 1, func() {
				if !p.IsRegistered() {
					return
				}
				q.roomScene(p, "")
				q.ensureWizardNpcs(p)
			})
		case stage >= sotsStageStarted:
			event.Handled = true
			q.rt.startTranscriptSelect(p, 902, sotsPage,
				"to-uzer-talking-to-evil-dave", nil,
				func([]definition.DialogueStep) []definition.DialogueStep {
					return []definition.DialogueStep{{
						Type: "line", HasNPC: true,
						NPCText: "Hey! This is our portal! Keep out!",
					}}
				})
		}
	case sotsPortalExitObj, sotsPortalCloseObj:
		if stage < sotsStageInGroup || !sotsInThroneRoom(p) {
			return
		}
		event.Handled = true
		if stage == sotsStageRitualDone && q.bits(p)&sotsBitTanya == 0 {
			q.beginPortalClosing(p)
			return
		}
		sotsSpam(p, "You step into the portal.")
		q.scenes.End(p, false)
		q.removeAllWizards(p)
		if demon := q.demon[p]; demon != nil {
			q.api.RemoveNpc(demon)
			delete(q.demon, p)
		}
		p81Move(p, game.Location{X: 2721, Y: 4911, Z: 0})
	}
}

// ---- sandstorm + stairs ----

func (q *shadowOfTheStorm) stormActive(p *game.Player) bool {
	stage := q.stage(p)
	return stage >= sotsStageRitualDone && stage < sotsStageSummoned
}

func (q *shadowOfTheStorm) enterStorm(p *game.Player) {
	if !q.stormActive(p) || q.stormMount[p] != nil {
		return
	}
	p.SendMessage("You must fight your way against a sandstorm!")
	sotsShake(p, 3)
	if sender := sotsSenderOf(p); sender != nil {
		q.stormMount[p] = sender.MountSubInterfaceWithOptions(
			(161<<16)|1, sotsStormInterface, 1, protocol.WidgetOpenSubOptions{})
		sender.SendSoundEffect(1314, 0, 0, 0)
	}
}

func (q *shadowOfTheStorm) leaveStorm(p *game.Player) {
	if mount := q.stormMount[p]; mount != nil {
		if sender := sotsSenderOf(p); sender != nil {
			sender.CloseSubInterfaceMount(mount)
		}
		delete(q.stormMount, p)
	}
}

func (q *shadowOfTheStorm) beforeObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case sotsStairsUpObject:
		if !q.stormActive(p) || q.bits(p)&sotsBitRocksFell != 0 {
			return
		}
		event.Handled = true
		q.setBits(p, q.bits(p)|sotsBitRocksFell)
		q.rt.p81Later(p, 1, func() {
			if !p.IsRegistered() {
				return
			}
			p.SendMessage("Falling rocks hit you!")
			p.PerformGraphic(271, 0, 0)
			sotsShake(p, 10)
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendSoundEffect(1384, 0, 0, 0)
				sender.SendSoundEffect(518, 0, 0, 0)
			}
			if p.Skills() != nil {
				if hp := p.Skills().CurrentLevel(game.SkillHitpoints); hp > 1 {
					p.Skills().SetCurrentLevel(game.SkillHitpoints, hp-1, true)
				}
			}
		})
		q.rt.p81Later(p, 2, func() {
			if sender := sotsSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
		})
	case sotsStairsDownObj:
		q.leaveStorm(p)
		if sotsInUnderground(p) && q.stormActive(p) {
			delay := 3 + p81RandInt(16)
			q.rt.p81Later(p, delay, func() {
				if p.IsRegistered() && sotsInUnderground(p) {
					q.enterStorm(p)
				}
			})
		}
	}
}

func (q *shadowOfTheStorm) locTeleportArrived(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := event["player"].(*game.Player)
	objectID, _ := event["objectId"].(int)
	if p == nil || objectID != sotsStairsUpObject {
		return
	}
	q.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			q.enterStorm(p)
		}
	})
}

// ---- login / logout / zones ----

func (q *shadowOfTheStorm) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := q.stage(p)
	bits := q.bits(p)
	// Settle helper arrivals that elapsed while offline.
	for _, bit := range []int{sotsBitDave, sotsBitBadden, sotsBitReen, sotsBitGolem} {
		if bits&bit != 0 && bits&sotsArrivedBit[bit] == 0 {
			bits |= sotsArrivedBit[bit]
		}
	}
	if stage >= sotsStageRitualDone {
		bits |= sotsBitDenath
	}
	if stage >= sotsStageSummoned {
		bits |= sotsBitMatthew
	}
	q.setBits(p, bits)
	q.syncVarbits(p)
	if sotsInThroneRoom(p) {
		if stage == sotsStageRitualDone && bits&sotsBitTanya == 0 {
			q.beginPortalClosing(p)
			return
		}
		q.roomScene(p, "")
		q.ensureWizardNpcs(p)
	}
}

func (q *shadowOfTheStorm) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.leaveStorm(p)
	q.scenes.End(p, true)
	q.removeAllWizards(p)
	for npc := range q.walkers[p] {
		q.api.RemoveNpc(npc)
	}
	delete(q.walkers, p)
	if demon := q.demon[p]; demon != nil {
		q.api.RemoveNpc(demon)
		delete(q.demon, p)
	}
	delete(q.phase, p)
	delete(q.picks, p)
	delete(q.dyeQuestion, p)
	delete(q.closedLoc, p)
}

func (q *shadowOfTheStorm) bootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		q.syncVarbits(p)
	}
}

// ---- journal ----

func sotsJournal(p *game.Player, q *shadowOfTheStorm, stage int) []string {
	strike := func(text string) string { return "<str>" + text + "</str>" }
	joined := "I have joined the dark wizards of Uzer."
	sigil := "I have the demonic sigil."
	returned := "I have returned to the throne room."
	switch {
	case stage >= sotsStageComplete:
		return []string{
			strike("I helped Father Reen and Father Badden deal with the"),
			strike("dark wizards beneath Uzer."),
			"",
			"<col=800000>QUEST COMPLETE!",
		}
	case stage >= sotsStageSummoned:
		return []string{
			strike(joined), strike(sigil), strike(returned),
			"",
			"Agrith-Naar has been summoned! I must kill him with",
			"Silverlight in close combat.",
		}
	case stage >= sotsStageRitualDone:
		lines := []string{strike(joined), strike(sigil)}
		if stage >= sotsStagePrepare {
			bits := q.bits(p)
			helper := func(bit int, name string) string {
				if bits&sotsArrivedBit[bit] != 0 {
					return strike(name + " has arrived in the throne room.")
				}
				if bits&bit != 0 {
					return name + " is on the way to the throne room."
				}
				return "I still need to recruit " + name + "."
			}
			lines = append(lines, "",
				helper(sotsBitDave, "Evil Dave"),
				helper(sotsBitBadden, "Father Badden"),
				helper(sotsBitReen, "Father Reen"),
				helper(sotsBitGolem, "The clay golem"))
		} else {
			lines = append(lines, "",
				"Denath has been sent back. I should leave through",
				"the portal and see what happens.")
		}
		return lines
	case stage >= sotsStageBookShown:
		return []string{
			strike(joined), strike(sigil),
			"",
			"I have shown Matthew the book. The ritual is near;",
			"I should speak to him when I am prepared.",
		}
	case stage >= sotsStageGolemTold:
		lines := []string{strike(joined), strike(sigil), ""}
		if sotsHas(p, sotsTomeItem) {
			lines = append(lines,
				"I found Ellemar's book in one of the kilns. I should",
				"show it to Matthew.")
		} else {
			lines = append(lines,
				"The golem said Josef hid a book in one of the kilns",
				"at Uzer. I should search them.")
		}
		return lines
	case stage >= sotsStageMatthew:
		return []string{
			strike(joined), strike(sigil),
			"",
			"Matthew told me Josef hid a book somewhere. The clay",
			"golem at Uzer may know more.",
		}
	case stage >= sotsStageDenathTold:
		return []string{
			strike(joined), strike(sigil),
			"",
			"Denath explained the ritual. I should talk to Matthew",
			"about what happened last night.",
		}
	case stage >= sotsStageInGroup:
		return []string{
			strike(joined), strike(sigil),
			"",
			"I am one of the dark wizards now. I should talk to",
			"Denath and learn what they are planning.",
		}
	case stage >= sotsStageInfiltrate:
		return []string{
			"Father Badden wants me to infiltrate the dark wizards",
			"beneath Uzer. I need black clothing and dyed",
			"Silverlight to convince Evil Dave.",
		}
	case stage >= sotsStageStarted:
		return []string{
			"Father Reen asked me to go to Uzer and find Father",
			"Badden at once.",
		}
	default:
		return []string{
			"I can start this quest by talking to Father Reen in",
			"Al Kharid.",
			"",
			"Requirements: The Golem and Demon Slayer complete.",
		}
	}
}

// ---- registration ----

func registerShadowOfTheStorm(rt *runtime, api *plugins.Api) *shadowOfTheStorm {
	q := &shadowOfTheStorm{
		rt:          rt,
		api:         api,
		phase:       map[*game.Player]string{},
		wizards:     map[*game.Player]map[string]*game.NPC{},
		demon:       map[*game.Player]*game.NPC{},
		picks:       map[*game.Player][]int{},
		walkers:     map[*game.Player]map[*game.NPC]bool{},
		leaving:     map[*game.NPC]bool{},
		closedLoc:   map[*game.Player]*game.GameObject{},
		dyeQuestion: map[*game.Player]*sotsDyeQuestion{},
		stormMount:  map[*game.Player]*session.SubInterfaceMount{},
		baddenTopic: map[*game.Player]string{},
	}
	q.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd: func(p *game.Player, scene *Scene, logout bool) {
			q.rt.p81Later(p, 1, func() {
				if q.scenes.Get(p) == nil {
					q.removeAllWizards(p)
					if demon := q.demon[p]; demon != nil {
						q.api.RemoveNpc(demon)
						delete(q.demon, p)
					}
				}
			})
		},
	})
	q.quest = rt.registerQuest(api, QuestDef{
		Key:       "shadow_of_the_storm",
		Name:      "Shadow of the Storm",
		VarpID:    sotsVarpID,
		HasVarp:   true,
		VarbitID:  sotsStageVarbit,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= sotsStageComplete {
				return sotsVarbitFinished
			}
			return stage
		},
		StartedValue:    intPtr(sotsStageStarted),
		CompletionValue: intPtr(sotsStageComplete),
		QuestPoints:     1,
		ScrollItemID:    intPtr(sotsSigilItem),
		RewardItemLabel: "Darklight",
		OtherRewards:    []string{"10,000 XP in a chosen combat skill"},
		BuildJournal: func(p *game.Player, quest *Quest, stage int, row *Row) []string {
			return sotsJournal(p, q, stage)
		},
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			skill, chosen := q.chosenSkill(p)
			if !chosen {
				skill = game.SkillStrength
			}
			p.Skills().AddExperiences(skill, sotsCombatXP)
		},
	})
	api.PersistAttribute(sotsHelpersAttr, 0)
	api.PersistAttribute(sotsKilnAttr, 0)
	api.PersistAttribute(sotsIncantAttr, 0)
	api.PersistAttribute(sotsRewardAttr, 0)

	api.OnCustomEvent(sotsStartHook, q.startHook)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.npcInteraction,
	})
	api.OnNpcDialogueVariant(q.variantSelector)
	api.OnNpcDialogueCondition(q.condition)
	api.OnCustomEvent("npc-dialogue:condition", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueConditionEvent); ok {
			q.conditionChosen(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			q.dialogueAction(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueLineEvent); ok {
			q.dialogueLine(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:menu", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueMenuEvent); ok {
			q.dialogueMenu(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueChoiceEvent); ok {
			q.dialogueChoice(event)
		}
	})
	api.OnItemAction(q.itemAction)
	api.OnItemOnObject(q.itemOnObject, nil)
	noted := false
	api.OnItemOnItem(q.itemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.itemOnNpc, nil)
	api.OnCanUseItem(q.canUseItem)
	api.OnObjectInteraction(q.objectInteraction)
	api.OnBeforeObjectInteraction(q.beforeObject)
	api.OnInterfaceActionButton(
		[]int{sotsObjectboxGroup << 16}, q.objectboxButton)
	api.RegisterNpcCombatMethodProvider([]int{sotsAgrithNPCID},
		func(npc *game.NPC) any { return &sotsAgrithCombat{quest: q} }, false)
	api.OnNpcBeforeDeath(q.npcBeforeDeath)
	api.OnNpcDeath(q.npcDeath)
	api.OnCustomEvent("equipment:changed", q.equipmentChanged)
	api.OnCustomEvent("loc-teleports:arrived", q.locTeleportArrived)
	api.OnZoneEnter(&plugins.Zone{
		MinX: 3456, MaxX: 3519, MinY: 3072, MaxY: 3135, Levels: []int{0},
	}, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			q.enterStorm(event.Player)
		}
	})
	api.OnZoneExit(&plugins.Zone{
		MinX: 3456, MaxX: 3519, MinY: 3072, MaxY: 3135, Levels: []int{0},
	}, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			q.leaveStorm(event.Player)
		}
	})
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	api.OnCustomEvent("player:bootstrap", q.bootstrap)
	return q
}
