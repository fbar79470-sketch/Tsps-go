package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Icthlarin's Little Helper (members), ported from
// IcthlarinsLittleHelper.Quest.js (1,830 lines). The words
// come from the "Icthlarin's Little Helper" transcript
// page; this supplies the variant selector for the
// Wanderer, Sphinx, Klenter, High Priest, priests, Siamun,
// Embalmer, Carpenter, Raetul and Jex, the prose-condition
// answers, the start hook, the Sphinx riddle step merge,
// and the item/object actions, plus the pyramid pit,
// doors, canopic jars, suntrap and the Devourer's
// possessed priest.
//
// Stage lives in varbit 418 (ics_little_var, base varp
// 445 main_ics_var): 0 not started, 1 supplies promised,
// 2 woke in Sophanem, 3 first flashback, 4 first memory
// recovered, 5 Sphinx riddle, 6 Sphinx's token, 7
// returning the jar, 8 jar room, 9 apparition guardian,
// 10 guardian defeated, 11 jar taken, 12 second memory
// left, 13 jar returned, 14 High Priest told, 15 ceremony
// preparations, 16 ceremony started, 17 unholy symbol, 18
// third flashback over, 19 eastern chamber, 20 possessed
// priest, 23 ceremony saved, 24 Icthlarin's flashback, 25
// finishing up, 26 complete. The quest key keeps
// upstream's spelling ("ictlharins_little_helper"), which
// Contact!, Ratcatchers, Beneath Cursed Sands and A Tail
// of Two Cats already read.
//
// Rewards: 2 Quest points, 4,500 Thieving, 4,000 Agility
// and 4,000 Woodcutting XP, the amulet of catspeak and
// access to Sophanem.
//
// Gaps/approximations (upstream's own, kept):
// - the pyramid is not instanced; the flashbacks teleport
//   to the real Klenter's Pyramid map and the tile puzzle
//   is replaced by opening the western door (44059); the
//   traps, mummies and scarabs are not simulated;
// - the apparition fight spawns the jar's guardian
//   owner-only and ends on the NPC death event; the
//   guardian potion drop is not reproduced;
// - tree sap is gathered by using a knife on any
//   "Evergreen tree" with a bucket (the wiki's route), so
//   the supply is recoverable if it is lost;
// - a wrong riddle answer removes cat items and the owned
//   cat follower;
// - the post-quest cat cutscene and the sarcophagus
//   "Search" loot are left to their default handlers.
//
// Go seam named: owned-NPC scans (cat follower, stale
// quest spawns) read rt.npcsFunc, installed by cmd/server
// at world build; with no seam they read as no NPCs, so a
// cat follower is then only seen as a carried cat item.

const (
	ilhPage      = "Icthlarin's Little Helper"
	ilhStartHook = "quest:icthlarin-s-little-helper:start"
	ilhKey       = "ictlharins_little_helper"

	ilhVarp            = 445
	ilhVarbitStage     = 418
	ilhVarbitKlenter   = 449 // ics_specvis
	ilhStageNotStarted = 0
	ilhStageStarted    = 1
	ilhStageSophanem   = 2
	ilhStageFlashback1 = 3
	ilhStageFirstMem   = 4
	ilhStageSphinx     = 5
	ilhStageHighPriest = 6
	ilhStageFlashback2 = 7
	ilhStageJarRoom    = 8
	ilhStageApparition = 9
	ilhStageGuardian   = 10
	ilhStageJarHeld    = 11
	ilhStageFlash2End  = 12
	ilhStageReturnJar  = 13
	ilhStageJarBack    = 14
	ilhStagePrepare    = 15
	ilhStageRitual     = 16
	ilhStageFlashback3 = 17
	ilhStageFlash3End  = 18
	ilhStageEastRoom   = 19
	ilhStageFight      = 20
	ilhStageSaved      = 23
	ilhStageFlashback4 = 24
	ilhStageFinish     = 25
	ilhStageComplete   = 26

	ilhKlenterNPC         = 948
	ilhCeremonyPriestMult = 11649
	ilhIcthlarinNPC       = 4199

	ilhTinderboxItem   = 590
	ilhKnifeItem       = 946
	ilhWillowLogsItem  = 1519
	ilhBucketItem      = 1925
	ilhWaterskin4Item  = 1823
	ilhWaterskin4bItem = 1824
	ilhBagOfSaltItem   = 4161
	ilhCatspeakItem    = 4677
	ilhHolySymbolItem  = 4682
	ilhUnholySymItem   = 4683
	ilhLinenItem       = 4684
	ilhBucketSapItem   = 4687
	ilhPileSaltItem    = 4689
	ilhSphinxTokenItem = 4691
	ilhBucketSaltItem  = 4693

	ilhPyramidDoorObj = 6614
	ilhWaterEdgeObj   = 6605
	ilhSuntrapObj     = 6606
	ilhHoleObj        = 6620
	ilhRockObj        = 6621
	ilhPitSouthObj    = 6632
	ilhPitNorthObj    = 6633
	ilhLadderObj      = 6645
	ilhWestDoorObj    = 44059
	ilhEastDoorObj    = 44060
	ilhSarcophagusObj = 44600

	ilhBitsAttr = "quest.ictlharins_little_helper.bits"
	ilhJarAttr  = "quest.ictlharins_little_helper.jar"

	ilhBitEnteredPyramid = 1 << 0
	ilhBitSphinxMet      = 1 << 1
	ilhBitRiddleSeen     = 1 << 2
	ilhBitRiddleAnswered = 1 << 3
	ilhBitWrongPending   = 1 << 4
	ilhBitCatLost        = 1 << 5
	ilhBitEmbalmerInit   = 1 << 6
	ilhBitEmbalmerMet    = 1 << 7
	ilhBitNeedsSap       = 1 << 8
	ilhBitNeedsSalt      = 1 << 9
	ilhBitNeedsLinen     = 1 << 10
	ilhBitEmbalmerGave   = 1 << 11
	ilhBitCarpenterMet   = 1 << 12
	ilhBitCarpenterLogs  = 1 << 13
	ilhBitSymbolGiven    = 1 << 14
)

var (
	ilhSophanemWake    = game.Location{X: 3294, Y: 2781, Z: 0}
	ilhInsideCity      = game.Location{X: 3320, Y: 2794, Z: 0}
	ilhOutsideHole     = game.Location{X: 3323, Y: 2796, Z: 0}
	ilhPyramidSouth    = game.Location{X: 3292, Y: 9193, Z: 0}
	ilhPyramidNorth    = game.Location{X: 3292, Y: 9197, Z: 0}
	ilhWestRoom        = game.Location{X: 3284, Y: 9195, Z: 0}
	ilhEastRoom        = game.Location{X: 3306, Y: 9196, Z: 0}
	ilhApparitionSpawn = game.Location{X: 3284, Y: 9195, Z: 0}
	ilhPriestSpawn     = game.Location{X: 3304, Y: 9193, Z: 0}
	ilhCeremonySpawn   = game.Location{X: 3308, Y: 9197, Z: 0}

	ilhWandererNPCs       = map[int]bool{4193: true, 4194: true, 11590: true}
	ilhSphinxNPCs         = map[int]bool{2637: true, 4209: true}
	ilhTownPriestNPCs     = map[int]bool{4206: true, 11502: true}
	ilhCeremonyPriestNPCs = map[int]bool{11602: true, 11603: true, 11604: true, 11605: true}
	ilhPriestNPCs         = map[int]bool{
		4207: true, 4208: true, 11503: true, 11606: true,
		11607: true, 11609: true, 11610: true,
	}
	ilhEmbalmerNPCs   = map[int]bool{4202: true, 11596: true}
	ilhCarpenterNPCs  = map[int]bool{4203: true, 11597: true}
	ilhRaetulNPCs     = map[int]bool{11598: true, 11599: true, 11600: true}
	ilhJexNPCs        = map[int]bool{3875: true, 11562: true, 11563: true}
	ilhSiamunNPCs     = map[int]bool{4205: true, 11601: true}
	ilhApparitionNPCs = map[int]bool{
		4195: true, 4196: true, 4197: true, 4198: true,
	}
	ilhPossessedNPCs = map[int]bool{4210: true, 11608: true}
	ilhGhostspeak    = map[int]bool{
		552: true, 4250: true, 16918: true, 17771: true,
	}
	ilhCatNPCs = func() map[int]bool {
		m := map[int]bool{}
		for id := 1619; id <= 1625; id++ {
			m[id] = true
		}
		for id := 5591; id <= 5604; id++ {
			m[id] = true
		}
		return m
	}()
	ilhCatItems = []int{
		1555, 1556, 1557, 1558, 1559, 1560,
		1561, 1562, 1563, 1564, 1565, 1566,
		1567, 1568, 1569, 1570, 1571, 1572,
		7581, 7582, 7583,
	}
	ilhCeremonyItems = []int{
		ilhBucketSapItem, ilhPileSaltItem, ilhBucketSaltItem, ilhLinenItem,
	}
)

type ilhJar struct {
	key          string
	itemID       int
	objectID     int
	varbit       int
	apparitionID int
}

var ilhJars = []ilhJar{
	{"liver", 4678, 6634, 404, 4195},
	{"intestines", 4679, 6640, 407, 4196},
	{"stomach", 4680, 6638, 406, 4197},
	{"lungs", 4681, 6636, 405, 4198},
}

func ilhOwnedNPC(npcID int) bool {
	return ilhWandererNPCs[npcID] || ilhSphinxNPCs[npcID] ||
		npcID == ilhKlenterNPC || ilhTownPriestNPCs[npcID] ||
		ilhCeremonyPriestNPCs[npcID] || ilhPriestNPCs[npcID] ||
		ilhEmbalmerNPCs[npcID] || ilhCarpenterNPCs[npcID] ||
		ilhRaetulNPCs[npcID] || ilhSiamunNPCs[npcID] || ilhJexNPCs[npcID]
}

type icthlarinsLittleHelper struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	tracked map[*game.Player]map[string]*game.NPC
}

func (q *icthlarinsLittleHelper) stage(p *game.Player) int {
	return q.quest.GetStage(p)
}

func (q *icthlarinsLittleHelper) bits(p *game.Player) int {
	return p81Attr(p, ilhBitsAttr)
}

func (q *icthlarinsLittleHelper) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&bit != 0
}

func (q *icthlarinsLittleHelper) setBit(p *game.Player, bit int) {
	p.SetAttribute(ilhBitsAttr, q.bits(p)|bit)
}

func (q *icthlarinsLittleHelper) clearBit(p *game.Player, bit int) {
	p.SetAttribute(ilhBitsAttr, q.bits(p)&^bit)
}

func (q *icthlarinsLittleHelper) chosenJar(p *game.Player) ilhJar {
	key, _ := p.GetAttribute(ilhJarAttr).(string)
	for _, jar := range ilhJars {
		if jar.key == key {
			return jar
		}
	}
	return ilhJars[0]
}

func (q *icthlarinsLittleHelper) rememberJar(p *game.Player) {
	if key, _ := p.GetAttribute(ilhJarAttr).(string); key != "" {
		return
	}
	skills := p.Skills()
	levels := []int{
		skills.CurrentLevel(game.SkillAttack),
		skills.CurrentLevel(game.SkillStrength),
		skills.CurrentLevel(game.SkillRanged),
		skills.CurrentLevel(game.SkillMagic),
	}
	best := 0
	for i, level := range levels {
		if level > levels[best] {
			best = i
		}
	}
	p.SetAttribute(ilhJarAttr, ilhJars[best].key)
}

func ilhHasSupplies(p *game.Player) bool {
	return (p81Has(p, ilhWaterskin4Item, 1) || p81Has(p, ilhWaterskin4bItem, 1)) &&
		p81Has(p, ilhTinderboxItem, 1)
}

func ilhWearingGhostspeak(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		ilhGhostspeak[p.Equipment().ItemAt(game.AmuletSlot).ID()]
}

func ilhPlayerInsideCity(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 3262 && loc.X <= 3322 && loc.Y >= 2751 && loc.Y <= 2809
}

func (q *icthlarinsLittleHelper) ownedNPCs(p *game.Player) []*game.NPC {
	if q.rt.npcsFunc == nil {
		return nil
	}
	var out []*game.NPC
	for _, npc := range q.rt.npcsFunc() {
		if npc != nil && npc.Owner() == p {
			out = append(out, npc)
		}
	}
	return out
}

func (q *icthlarinsLittleHelper) hasCatFollower(p *game.Player) bool {
	for _, npc := range q.ownedNPCs(p) {
		if ilhCatNPCs[npc.ContentID()] || ilhCatNPCs[npc.ID] {
			return true
		}
	}
	return false
}

func (q *icthlarinsLittleHelper) hasCat(p *game.Player) bool {
	if q.hasCatFollower(p) {
		return true
	}
	for _, id := range ilhCatItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func ilhHasAnyJar(p *game.Player) bool {
	for _, jar := range ilhJars {
		if p81Has(p, jar.itemID, 1) {
			return true
		}
	}
	return false
}

func ilhRemoveAll(p *game.Player, itemID int) {
	if p.Inventory() != nil {
		if amount := p.Inventory().GetAmount(itemID); amount > 0 {
			p.Inventory().DeleteNumber(itemID, amount)
		}
	}
}

func (q *icthlarinsLittleHelper) clearQuestItems(p *game.Player) {
	for _, jar := range ilhJars {
		ilhRemoveAll(p, jar.itemID)
	}
	for _, id := range append([]int{
		ilhSphinxTokenItem, ilhHolySymbolItem, ilhUnholySymItem,
	}, ilhCeremonyItems...) {
		ilhRemoveAll(p, id)
	}
	p.SetAttribute(ilhJarAttr, "")
}

func (q *icthlarinsLittleHelper) loseCat(p *game.Player) {
	q.setBit(p, ilhBitCatLost)
	q.clearBit(p, ilhBitRiddleAnswered)
	q.clearBit(p, ilhBitWrongPending)
	for _, id := range ilhCatItems {
		ilhRemoveAll(p, id)
	}
	for _, npc := range q.ownedNPCs(p) {
		if ilhCatNPCs[npc.ContentID()] || ilhCatNPCs[npc.ID] {
			q.api.RemoveNpc(npc)
		}
	}
}

func (q *icthlarinsLittleHelper) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := q.stage(p)
	klenter := 0
	if stage >= ilhStageSophanem && stage < ilhStageJarBack {
		klenter = 1
	}
	sender.SendVarbit(ilhVarbitKlenter, klenter)
	chosen := q.chosenJar(p)
	for _, jar := range ilhJars {
		visible := q.quest.IsComplete(p) || stage >= ilhStageJarBack ||
			(stage >= ilhStageFlashback2 &&
				!(stage >= ilhStageJarHeld && stage < ilhStageReturnJar &&
					jar.key == chosen.key))
		value := 1
		if visible {
			value = 0
		}
		sender.SendVarbit(jar.varbit, value)
	}
}

func (q *icthlarinsLittleHelper) setStage(p *game.Player, value int) {
	q.quest.SetStage(p, value)
	q.syncVarbits(p)
}

func (q *icthlarinsLittleHelper) initEmbalmerNeeds(p *game.Player) {
	if q.hasBit(p, ilhBitEmbalmerInit) {
		return
	}
	q.setBit(p, ilhBitEmbalmerInit)
	q.setBit(p, ilhBitNeedsSap|ilhBitNeedsSalt|ilhBitNeedsLinen)
}

func (q *icthlarinsLittleHelper) needsEmbalmerItems(p *game.Player) bool {
	return q.hasBit(p, ilhBitNeedsSap|ilhBitNeedsSalt|ilhBitNeedsLinen)
}

func (q *icthlarinsLittleHelper) grantJar(p *game.Player) {
	jar := q.chosenJar(p)
	if !p81Has(p, jar.itemID, 1) {
		p81Give(p, jar.itemID, 1)
	}
}

func (q *icthlarinsLittleHelper) removeOwned(p *game.Player, ids map[int]bool, keep *game.NPC) {
	for _, npc := range q.ownedNPCs(p) {
		if npc == keep {
			continue
		}
		if ids[npc.ID] || ids[npc.ContentID()] {
			q.api.RemoveNpc(npc)
		}
	}
}

func (q *icthlarinsLittleHelper) trackNPC(p *game.Player, key string, id int, loc game.Location) *game.NPC {
	tracked := q.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		q.tracked[p] = tracked
	}
	if existing := tracked[key]; existing != nil && existing.IsRegistered() {
		q.removeOwned(p, map[int]bool{id: true}, existing)
		return existing
	}
	delete(tracked, key)
	q.removeOwned(p, map[int]bool{id: true}, nil)
	npc := p81SpawnOwner(q.api, id, loc, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (q *icthlarinsLittleHelper) clearAllTracked(p *game.Player) {
	for key, npc := range q.tracked[p] {
		if npc != nil {
			q.api.RemoveNpc(npc)
		}
		delete(q.tracked[p], key)
	}
	ids := map[int]bool{ilhCeremonyPriestMult: true}
	for id := range ilhApparitionNPCs {
		ids[id] = true
	}
	for id := range ilhPossessedNPCs {
		ids[id] = true
	}
	q.removeOwned(p, ids, nil)
}

func (q *icthlarinsLittleHelper) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, ilhPage, variant, nil)
}

func (q *icthlarinsLittleHelper) playSelect(p *game.Player, npcID int, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	return q.rt.startTranscriptSelect(p, npcID, ilhPage, variant, nil, selectFn)
}

// --- Sphinx riddle step merge ---

func ilhNormText(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ilhCloneSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	if steps == nil {
		return nil
	}
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		out[i] = step
		out[i].Steps = ilhCloneSteps(step.Steps)
		if step.Options != nil {
			out[i].Options = make([]definition.DialogueOptionStep, len(step.Options))
			for j, option := range step.Options {
				out[i].Options[j] = option
				out[i].Options[j].Steps = ilhCloneSteps(option.Steps)
			}
		}
	}
	return out
}

var (
	ilhHusbandWifeRe = regexp.MustCompile(`(?i)husband and wife`)
	ilhAreYouSureRe  = regexp.MustCompile(`(?i)are you sure`)
	ilhSameAsRe      = regexp.MustCompile(`(?i)^Same as answering (\S+?)\b`)
	ilhContinueRe    = regexp.MustCompile(`(?i)^continue`)
	ilhGraveRobberRe = regexp.MustCompile(`You're a grave robber\.$`)
)

const ilhAccusedVariant = "figuring-out-what-on-gielinor-is-going-on-being-accused-of-robbing-a-grave-after-answering-the-sphinx-s-riddle"

func (q *icthlarinsLittleHelper) mergeRiddleOption(fair definition.DialogueOptionStep) definition.DialogueOptionStep {
	inner := fair.Steps
	riddleIndex := -1
	var wrongFlow *definition.DialogueStep
	var answers *definition.DialogueStep
	for i := range inner {
		step := &inner[i]
		if step.Type == "line" && ilhHusbandWifeRe.MatchString(step.Text) {
			riddleIndex = i
		}
		if step.Type == "line" && ilhAreYouSureRe.MatchString(step.Text) && wrongFlow == nil {
			wrongFlow = step
		}
		if step.Type == "choice" {
			answers = step
		}
	}
	if riddleIndex == -1 || wrongFlow == nil || answers == nil {
		return fair
	}
	playerLine := func(text string) definition.DialogueStep {
		return definition.DialogueStep{HasPlayer: true, PlayerText: text}
	}
	wrong := func(text string) definition.DialogueOptionStep {
		return definition.DialogueOptionStep{
			Text:  text,
			Steps: []definition.DialogueStep{playerLine(text), ilhCloneSteps([]definition.DialogueStep{*wrongFlow})[0]},
		}
	}
	options := []definition.DialogueOptionStep{wrong("7.")}
	for _, option := range answers.Options {
		if ilhNormText(option.Text) == "9" {
			options = append(options, definition.DialogueOptionStep{
				Text: option.Text, Steps: ilhCloneSteps(option.Steps),
				Condition: option.Condition, ConditionID: option.ConditionID,
				ID: option.ID, Hook: option.Hook, Quest: option.Quest,
			})
		}
	}
	options = append(options, wrong("12."), wrong("14."))
	for _, option := range answers.Options {
		if ilhNormText(option.Text) == "idontknow" {
			options = append(options, definition.DialogueOptionStep{
				Text: option.Text, Steps: ilhCloneSteps(option.Steps),
				Condition: option.Condition, ConditionID: option.ConditionID,
				ID: option.ID, Hook: option.Hook, Quest: option.Quest,
			})
		}
	}
	out := fair
	out.Steps = append(ilhCloneSteps(inner[:riddleIndex+1]),
		definition.DialogueStep{Type: "choice", Options: options})
	return out
}

func ilhReplaySameAs(choice definition.DialogueStep) definition.DialogueStep {
	byNumber := map[string]definition.DialogueOptionStep{}
	for _, option := range choice.Options {
		byNumber[strings.TrimSpace(strings.TrimSuffix(option.Text, "."))] = option
	}
	out := choice
	out.Options = make([]definition.DialogueOptionStep, len(choice.Options))
	for i, option := range choice.Options {
		out.Options[i] = option
		if len(option.Steps) != 1 {
			continue
		}
		only := option.Steps[0]
		if only.Type != "action" {
			continue
		}
		match := ilhSameAsRe.FindStringSubmatch(only.Text)
		if match == nil {
			continue
		}
		target, ok := byNumber[match[1]]
		if !ok || target.Text == option.Text {
			continue
		}
		var tail []definition.DialogueStep
		for j, step := range target.Steps {
			if j == 0 && step.HasPlayer {
				continue
			}
			tail = append(tail, step)
		}
		out.Options[i].Steps = append(
			[]definition.DialogueStep{{HasPlayer: true, PlayerText: option.Text}},
			ilhCloneSteps(tail)...)
	}
	return out
}

func (q *icthlarinsLittleHelper) mergeRiddle(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		out[i] = step
		if step.Type == "jump" && ilhContinueRe.MatchString(step.Reference) && !step.HasSteps && i > 0 {
			prev := steps[i-1]
			if prev.Type == "line" &&
				(prev.Text == "With your grave robbing problem?" || ilhGraveRobberRe.MatchString(prev.Text)) {
				if record := q.rt.transcriptRecord(ilhPage); record != nil {
					if accused := record.Variants[ilhAccusedVariant]; len(accused) > 0 {
						out[i].Steps = ilhCloneSteps(accused)
						out[i].HasSteps = true
						continue
					}
				}
			}
		}
		if step.Type == "choice" {
			merged := step
			merged.Options = make([]definition.DialogueOptionStep, len(step.Options))
			for j, option := range step.Options {
				own := option
				if ilhNormText(option.Text) == "okaythatsoundsfair" {
					own = q.mergeRiddleOption(option)
				}
				own.Steps = q.mergeRiddle(own.Steps)
				merged.Options[j] = own
			}
			out[i] = ilhReplaySameAs(merged)
			continue
		}
		if step.HasSteps {
			out[i].Steps = q.mergeRiddle(step.Steps)
		}
	}
	return out
}

// --- NPC talk overrides ---

func (q *icthlarinsLittleHelper) sphinxTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !ilhSphinxNPCs[event.NpcID] || q.stage(p) != ilhStageSphinx {
		return false
	}
	if q.hasBit(p, ilhBitRiddleAnswered) || q.hasBit(p, ilhBitCatLost) {
		return false
	}
	event.Handled = true
	q.playSelect(p, event.NpcID,
		"figuring-out-what-on-gielinor-is-going-on-asking-the-sphinx-for-help",
		q.mergeRiddle)
	return true
}

func (q *icthlarinsLittleHelper) highPriestTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !ilhTownPriestNPCs[event.NpcID] || q.stage(p) != ilhStageHighPriest ||
		!p81Has(p, ilhSphinxTokenItem, 1) {
		return false
	}
	event.Handled = true
	q.play(p, event.NpcID,
		"figuring-out-what-on-gielinor-is-going-on-talking-to-the-high-priest-after-receiving-the-sphinx-s-token")
	return true
}

func (q *icthlarinsLittleHelper) jexTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !ilhJexNPCs[event.NpcID] {
		return false
	}
	variant := q.selectJexVariant(p, q.stage(p))
	if variant == "" {
		return false
	}
	event.Handled = true
	q.play(p, event.NpcID, variant)
	return true
}

func (q *icthlarinsLittleHelper) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	stage := q.stage(event.Player)
	switch event.ObjectID {
	case ilhWestDoorObj:
		q.handleWestDoor(event.Player, stage, &event.Handled)
	case ilhEastDoorObj:
		q.handleEastDoor(event.Player, stage, &event.Handled)
	}
}

// --- Variant selection ---

func (q *icthlarinsLittleHelper) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := q.stage(p)
	variant := ""
	switch {
	case ilhWandererNPCs[npcID]:
		if stage == ilhStageNotStarted {
			variant = "starting-out-meeting-the-wanderer"
		} else if stage == ilhStageStarted {
			if ilhHasSupplies(p) {
				variant = "starting-out-when-the-player-has-all-the-supplies"
			} else {
				variant = "starting-out-talking-to-the-wanderer-or-using-a-full-waterskin-or-tinderbox-on-her"
			}
		}
	case ilhSphinxNPCs[npcID]:
		variant = q.selectSphinxVariant(p, stage)
	case npcID == ilhKlenterNPC:
		if stage >= ilhStageSophanem && stage < ilhStageJarBack {
			variant = "city-of-the-dead-talking-to-klenter"
		}
	case ilhTownPriestNPCs[npcID]:
		variant = q.selectTownPriestVariant(p, stage)
	case ilhCeremonyPriestNPCs[npcID]:
		if stage == ilhStageSaved {
			q.setStage(p, ilhStageFlashback4)
			variant = "the-devourer-revealed-talking-to-the-high-priest-after-saving-the-ceremony"
		}
	case ilhPriestNPCs[npcID]:
		variant = q.selectPriestVariant(npcID, stage)
	case ilhEmbalmerNPCs[npcID]:
		variant = q.selectEmbalmerVariant(p, stage)
	case ilhCarpenterNPCs[npcID]:
		variant = q.selectCarpenterVariant(p, stage)
	case ilhRaetulNPCs[npcID]:
		if stage >= ilhStageSophanem && stage < ilhStageJarBack {
			variant = "city-of-the-dead-talking-to-raetul"
		} else if stage == ilhStagePrepare && q.hasBit(p, ilhBitEmbalmerMet) {
			variant = "ceremony-preparations-aiding-the-embalmer-buying-linen-from-raetul"
		}
	case ilhSiamunNPCs[npcID]:
		if stage >= ilhStageSophanem && stage < ilhStageJarBack {
			variant = "city-of-the-dead-talking-to-siamun"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(ilhPage, variant)
}

func (q *icthlarinsLittleHelper) selectSphinxVariant(p *game.Player, stage int) string {
	if stage < ilhStageSphinx {
		if q.hasBit(p, ilhBitSphinxMet) {
			return "city-of-the-dead-talking-to-the-sphinx-talking-to-the-sphinx-again"
		}
		q.setBit(p, ilhBitSphinxMet)
		return "city-of-the-dead-talking-to-the-sphinx"
	}
	if stage == ilhStageSphinx {
		if q.hasBit(p, ilhBitRiddleAnswered) || q.hasBit(p, ilhBitCatLost) {
			return ilhAccusedVariant
		}
		return "figuring-out-what-on-gielinor-is-going-on-asking-the-sphinx-for-help"
	}
	if stage == ilhStageHighPriest {
		return "figuring-out-what-on-gielinor-is-going-on-talking-to-the-sphinx-after-receiving-the-sphinx-s-token"
	}
	if stage < ilhStageJarBack {
		return "putting-things-right-talking-to-the-sphinx-after-being-told-to-return-the-jar"
	}
	return ""
}

func (q *icthlarinsLittleHelper) selectTownPriestVariant(p *game.Player, stage int) string {
	switch {
	case stage <= ilhStageSphinx:
		return "city-of-the-dead-talking-to-the-high-priest"
	case stage == ilhStageHighPriest:
		return "figuring-out-what-on-gielinor-is-going-on-talking-to-the-high-priest-after-receiving-the-sphinx-s-token"
	case stage < ilhStageJarBack:
		return "putting-things-right-talking-to-the-high-priest-after-being-told-to-return-the-jar"
	case stage == ilhStageJarBack:
		q.initEmbalmerNeeds(p)
		q.setStage(p, ilhStagePrepare)
		return "putting-things-right-informing-the-high-priest-of-the-jar-s-return"
	case stage == ilhStagePrepare:
		return "ceremony-preparations-talking-to-the-high-priest-after-being-asked-to-help-with-the-ceremony"
	case stage == ilhStageFinish:
		return "finishing-up-speaking-with-the-high-priest-at-the-temple"
	}
	return ""
}

func (q *icthlarinsLittleHelper) selectPriestVariant(npcID, stage int) string {
	switch {
	case stage >= ilhStageFinish:
		return "the-devourer-revealed-talking-to-a-priest-in-the-temple-after-saving-the-ceremony"
	case stage == ilhStageJarBack:
		return "putting-things-right-talking-to-a-priest-after-returning-the-jar"
	case stage == ilhStagePrepare:
		return "ceremony-preparations-talking-to-a-priest-by-a-gate"
	case stage == ilhStageHighPriest:
		return "figuring-out-what-on-gielinor-is-going-on-talking-to-a-priest-after-receiving-the-sphinx-s-token"
	case stage >= ilhStageSophanem && stage < ilhStageJarBack:
		if npcID == 4208 {
			return "city-of-the-dead-talking-to-a-priest-talking-to-a-priest-by-a-gate"
		}
		return "city-of-the-dead-talking-to-a-priest-talking-to-a-priest-in-the-temple"
	}
	return ""
}

func (q *icthlarinsLittleHelper) selectEmbalmerVariant(p *game.Player, stage int) string {
	if stage >= ilhStageSophanem && stage < ilhStageJarBack {
		return "city-of-the-dead-talking-to-the-embalmer"
	}
	if stage != ilhStagePrepare {
		return ""
	}
	q.initEmbalmerNeeds(p)
	if !q.hasBit(p, ilhBitEmbalmerMet) {
		q.setBit(p, ilhBitEmbalmerMet)
		return "ceremony-preparations-aiding-the-embalmer"
	}
	if q.hasBit(p, ilhBitSymbolGiven) && !q.needsEmbalmerItems(p) {
		return "ceremony-preparations-talking-to-the-embalmer-after-aiding-both-him-and-the-carpenter"
	}
	if !q.needsEmbalmerItems(p) {
		return "ceremony-preparations-aiding-the-embalmer-talking-to-the-embalmer-after-handing-in-all-the-items-and-before-aiding-the-carpenter"
	}
	return "ceremony-preparations-aiding-the-embalmer-talking-to-the-embalmer-again"
}

func (q *icthlarinsLittleHelper) selectCarpenterVariant(p *game.Player, stage int) string {
	if stage >= ilhStageSophanem && stage < ilhStageJarBack {
		return "city-of-the-dead-talking-to-the-carpenter"
	}
	if stage != ilhStagePrepare {
		return ""
	}
	if q.hasBit(p, ilhBitSymbolGiven) {
		return "ceremony-preparations-talking-to-the-carpenter-after-aiding-both-him-and-the-embalmer"
	}
	if q.hasBit(p, ilhBitCarpenterLogs) {
		if q.needsEmbalmerItems(p) {
			return "ceremony-preparations-aiding-the-carpenter-talking-to-the-carpenter-after-handing-in-the-logs-and-before-aiding-the-embalmer"
		}
		return "ceremony-preparations-aiding-the-carpenter-talking-to-the-carpenter-after-handing-in-the-logs-and-after-aiding-the-embalmer"
	}
	if !q.hasBit(p, ilhBitCarpenterMet) {
		q.setBit(p, ilhBitCarpenterMet)
		return "ceremony-preparations-aiding-the-carpenter"
	}
	return "ceremony-preparations-aiding-the-carpenter-talking-to-the-carpenter-again"
}

func (q *icthlarinsLittleHelper) selectJexVariant(p *game.Player, stage int) string {
	if stage < ilhStageSophanem || stage >= ilhStageFlashback2 {
		return ""
	}
	return "city-of-the-dead-talking-to-jex"
}

// --- Conditions ---

func (q *icthlarinsLittleHelper) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !ilhOwnedNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	answer := func(v bool) *bool { return p81Answer(v) }
	switch event.StepID {
	case "pnKe_x", "ptRhnS":
		return answer(ilhHasSupplies(p))
	case "aP6wOy", "3ZYnCf":
		return answer(!ilhHasSupplies(p))
	case "SB19GE":
		return answer(q.hasCatFollower(p))
	case "lrOe_5":
		return answer(!q.hasCatFollower(p))
	case "X5AziL", "CHEt9f":
		return answer(ilhWearingGhostspeak(p))
	case "CBPOsk", "HFDnfW":
		return answer(!ilhWearingGhostspeak(p))
	case "Pd5RL1":
		return answer(ilhPlayerInsideCity(p))
	case "49Xo0U", "D-HbGr", "CFMl8w", "4fMYHu", "pr4swa", "ibGGn2", "jDxKab":
		return answer(q.hasCat(p))
	case "DNzgqI", "WbhXk3", "yO0q7C", "Ivtofg", "RH5k1y", "WlWWGQ":
		return answer(!q.hasCat(p))
	case "UfkEmo":
		return answer(q.hasBit(p, ilhBitCatLost))
	case "wJoAYB":
		return answer(!q.hasBit(p, ilhBitRiddleSeen))
	case "cOkgIB":
		return answer(q.hasBit(p, ilhBitRiddleSeen))
	case "i6RE2X":
		return answer(!p81Has(p, ilhSphinxTokenItem, 1))
	case "Obm1lw":
		return answer(p81Has(p, ilhSphinxTokenItem, 1))
	case "Q7PciU", "GpRiuU", "uh4uT6":
		return answer(!ilhHasAnyJar(p))
	case "e97WE_":
		return answer(ilhHasAnyJar(p))
	case "FipZzG":
		return answer(p81Has(p, ilhBucketSapItem, 1))
	case "vtJH1G":
		return answer(p81Has(p, ilhPileSaltItem, 1) || p81Has(p, ilhBagOfSaltItem, 1))
	case "3itQb0":
		return answer(p81Has(p, ilhLinenItem, 1))
	case "f4YnBg":
		return answer(q.hasBit(p, ilhBitEmbalmerGave))
	case "1DWXC3":
		return answer(!p81Has(p, ilhBucketSaltItem, 1))
	case "vWEPUP":
		return answer(p81Has(p, ilhBucketSaltItem, 1))
	case "YcBgrw":
		return answer(!p81Has(p, coinsItemID, 30))
	case "vATPuD":
		return answer(p81Has(p, coinsItemID, 30))
	case "St2Jxp":
		return answer(q.hasBit(p, ilhBitNeedsSap) && p81Has(p, ilhBucketSapItem, 1))
	case "qwUTPR":
		return answer(q.hasBit(p, ilhBitNeedsSalt) &&
			(p81Has(p, ilhPileSaltItem, 1) || p81Has(p, ilhBagOfSaltItem, 1)))
	case "WV7N7z":
		return answer(q.hasBit(p, ilhBitNeedsLinen) && p81Has(p, ilhLinenItem, 1))
	case "OX3qHy":
		return answer(!q.needsEmbalmerItems(p))
	case "A5ETbK":
		return answer(q.hasBit(p, ilhBitEmbalmerGave) && q.needsEmbalmerItems(p))
	case "8yiKsL":
		return answer(!q.hasBit(p, ilhBitEmbalmerGave) && q.needsEmbalmerItems(p))
	case "3WZub2", "Hha-Jz":
		return answer(!p81Has(p, ilhWillowLogsItem, 1))
	case "kR3DQi", "Tl8pfv":
		return answer(p81Has(p, ilhWillowLogsItem, 1))
	case "l89Bzp":
		return answer(p81Has(p, ilhHolySymbolItem, 1))
	case "--itYY":
		return answer(!p81Has(p, ilhHolySymbolItem, 1))
	case "hYZphZ":
		return answer(q.hasBit(p, ilhBitNeedsSap))
	case "HDW4Ru":
		return answer(q.hasBit(p, ilhBitNeedsSalt))
	case "VaetBI":
		return answer(q.hasBit(p, ilhBitNeedsLinen))
	}
	return nil
}

// --- Dialogue hooks / actions ---

func (q *icthlarinsLittleHelper) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != ilhStartHook || !ilhWandererNPCs[event.NPCID] {
		return
	}
	p := event.Player
	if q.stage(p) == ilhStageNotStarted {
		if !k132aQuestComplete(q.rt, p, "gertrudes_cat") {
			p.SendMessage("You must complete Gertrude's Cat to start this quest.")
			return
		}
		p.SetAttribute(ilhBitsAttr, 0)
		p.SetAttribute(ilhJarAttr, "")
		q.setStage(p, ilhStageStarted)
	}
}

func (q *icthlarinsLittleHelper) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || !ilhOwnedNPC(event.NPCID) {
		return
	}
	if event.StepID == "wJoAYB" {
		q.setBit(event.Player, ilhBitRiddleSeen)
	}
}

func (q *icthlarinsLittleHelper) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !ilhSphinxNPCs[event.NPCID] {
		return
	}
	p := event.Player
	switch value := strings.ToLower(strings.TrimSpace(event.Option)); {
	case value == "9.":
		q.setBit(p, ilhBitRiddleAnswered)
		q.clearBit(p, ilhBitWrongPending)
	case value == "7." || value == "12." || value == "14.":
		q.setBit(p, ilhBitWrongPending)
	case value == "totally positive.":
		if q.hasBit(p, ilhBitWrongPending) {
			q.loseCat(p)
		}
	case strings.HasPrefix(value, "i don't know"):
		q.clearBit(p, ilhBitRiddleAnswered)
		q.clearBit(p, ilhBitWrongPending)
	}
}

func ilhUpToDefeat(steps []definition.DialogueStep) []definition.DialogueStep {
	var out []definition.DialogueStep
	for _, step := range steps {
		if step.ID == "GO06qT" {
			break
		}
		out = append(out, step)
	}
	return out
}

func ilhOnlyDefeat(steps []definition.DialogueStep) []definition.DialogueStep {
	var out []definition.DialogueStep
	for _, step := range steps {
		if step.ID == "GO06qT" {
			out = append(out, step)
		}
	}
	return out
}

func (q *icthlarinsLittleHelper) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stage(event.Player)
	switch event.StepID {
	case "bLiUSH":
		event.Handled = true
		if p81Has(p, ilhTinderboxItem, 1) {
			p81Delete(p, ilhTinderboxItem, 1)
		}
	case "V52ykg":
		event.Handled = true
		for _, id := range []int{ilhWaterskin4Item, ilhWaterskin4bItem} {
			if p81Has(p, id, 1) {
				p81Delete(p, id, 1)
				break
			}
		}
	case "exQl3V":
		if stage != ilhStageStarted {
			return
		}
		q.rememberJar(p)
		q.grantJar(p)
	case "0pXftE":
		if stage != ilhStageStarted {
			return
		}
		event.Handled = true
		q.setStage(p, ilhStageSophanem)
		p81Move(p, ilhSophanemWake)
		q.rt.p81Later(p, 1, func() { q.play(p, ilhKlenterNPC, "city-of-the-dead") })
	case "ZzAs_W":
		if stage != ilhStageFlashback1 {
			return
		}
		event.Handled = true
		q.setStage(p, ilhStageSophanem)
		p81Move(p, ilhSophanemWake)
	case "U696Aj":
		if stage != ilhStageFirstMem {
			return
		}
		event.Handled = true
		q.setStage(p, ilhStageSphinx)
		p81Move(p, ilhSophanemWake)
	case "M40-5y":
		if stage != ilhStageSphinx {
			return
		}
		event.Handled = true
		q.loseCat(p)
	case "SqSxtA":
		if stage != ilhStageSphinx {
			return
		}
		if !p81Has(p, ilhSphinxTokenItem, 1) {
			p81Give(p, ilhSphinxTokenItem, 1)
		}
		q.setStage(p, ilhStageHighPriest)
	case "-btvsf":
		if stage != ilhStageHighPriest {
			return
		}
		if !p81Has(p, ilhSphinxTokenItem, 1) {
			p81Give(p, ilhSphinxTokenItem, 1)
		}
	case "Z1e3FH":
		if stage != ilhStageHighPriest {
			return
		}
		if p81Has(p, ilhSphinxTokenItem, 1) {
			p81Delete(p, ilhSphinxTokenItem, 1)
		}
		q.setStage(p, ilhStageFlashback2)
	case "rQcSO2", "2cyI1G", "4TL_gG":
		if stage >= ilhStageJarBack {
			return
		}
		q.grantJar(p)
	case "zeRYgo", "ZDfXBL":
		if stage != ilhStageFlashback2 && stage != ilhStageJarHeld {
			return
		}
		event.Handled = true
		q.setBit(p, ilhBitEnteredPyramid)
		p81Move(p, ilhPyramidSouth)
	case "WIfuzl":
		if stage != ilhStageRitual {
			return
		}
		event.Handled = true
		q.setBit(p, ilhBitEnteredPyramid)
		p81Move(p, ilhPyramidSouth)
	case "XVMTfp", "Us0gTE":
		event.Handled = true
	case "GO06qT":
		if stage != ilhStageApparition {
			return
		}
		event.Handled = true
		q.setStage(p, ilhStageGuardian)
		p.SendMessage("(The player defeats the apparition.)")
	case "kIq4Pq":
		if stage != ilhStageGuardian {
			return
		}
		q.rememberJar(p)
		q.grantJar(p)
		q.setStage(p, ilhStageJarHeld)
	case "w37dWs":
		if stage != ilhStageJarHeld {
			return
		}
		event.Handled = true
		q.setStage(p, ilhStageFlash2End)
		p81Move(p, ilhPyramidSouth)
	case "3yABi3":
		if stage != ilhStageReturnJar && stage != ilhStageFlash2End {
			return
		}
		jar := q.chosenJar(p)
		if p81Has(p, jar.itemID, 1) {
			p81Delete(p, jar.itemID, 1)
		}
		q.setStage(p, ilhStageJarBack)
	case "wicewv", "0cuTDj":
		if stage != ilhStagePrepare {
			return
		}
		if p81Has(p, ilhBucketSapItem, 1) {
			p81Delete(p, ilhBucketSapItem, 1)
		}
		q.clearBit(p, ilhBitNeedsSap)
		q.setBit(p, ilhBitEmbalmerMet|ilhBitEmbalmerGave)
	case "qpmBy3", "vOXcKj":
		if stage != ilhStagePrepare {
			return
		}
		if p81Has(p, ilhPileSaltItem, 1) {
			p81Delete(p, ilhPileSaltItem, 1)
		}
		if p81Has(p, ilhBagOfSaltItem, 1) {
			p81Delete(p, ilhBagOfSaltItem, 1)
		}
		q.clearBit(p, ilhBitNeedsSalt)
		q.setBit(p, ilhBitEmbalmerMet|ilhBitEmbalmerGave)
	case "YmyQBe", "M83RRg":
		if stage != ilhStagePrepare {
			return
		}
		if p81Has(p, ilhLinenItem, 1) {
			p81Delete(p, ilhLinenItem, 1)
		}
		q.clearBit(p, ilhBitNeedsLinen)
		q.setBit(p, ilhBitEmbalmerMet|ilhBitEmbalmerGave)
	case "v-TFI2":
		if stage != ilhStagePrepare || !q.hasBit(p, ilhBitNeedsSalt) {
			return
		}
		if p81Has(p, ilhBucketSaltItem, 1) {
			p81Delete(p, ilhBucketSaltItem, 1)
		}
		if !p81Has(p, ilhPileSaltItem, 1) {
			p81Give(p, ilhPileSaltItem, 1)
		}
	case "uBXp8K":
		if stage != ilhStagePrepare || !q.hasBit(p, ilhBitNeedsLinen) {
			return
		}
		if p81Has(p, coinsItemID, 30) {
			p81Delete(p, coinsItemID, 30)
			if !p81Has(p, ilhLinenItem, 1) {
				p81Give(p, ilhLinenItem, 1)
			}
		}
	case "-BYp-2", "T25MCO":
		if stage != ilhStagePrepare || q.hasBit(p, ilhBitSymbolGiven) {
			return
		}
		if p81Has(p, ilhWillowLogsItem, 1) {
			p81Delete(p, ilhWillowLogsItem, 1)
		}
		q.setBit(p, ilhBitCarpenterMet|ilhBitCarpenterLogs)
	case "dCaTsh", "XO50xP", "agi1bx", "FnTufS":
		if stage != ilhStagePrepare {
			return
		}
		if !p81Has(p, ilhHolySymbolItem, 1) {
			p81Give(p, ilhHolySymbolItem, 1)
		}
		q.setBit(p, ilhBitCarpenterMet|ilhBitSymbolGiven)
		if !q.needsEmbalmerItems(p) && q.hasBit(p, ilhBitEmbalmerMet) {
			q.setStage(p, ilhStageRitual)
		}
	case "aEUIIO":
		if stage != ilhStageFlashback3 {
			return
		}
		if p81Has(p, ilhUnholySymItem, 1) {
			p81Delete(p, ilhUnholySymItem, 1)
		}
		q.setStage(p, ilhStageFlash3End)
		p81Move(p, ilhPyramidSouth)
	case "jqHLk2":
		if stage != ilhStageFight {
			return
		}
		event.Handled = true
		q.setStage(p, ilhStageSaved)
	case "Ochbk1":
		if stage != ilhStageSaved && stage != ilhStageFlashback4 {
			return
		}
		if p81Has(p, ilhHolySymbolItem, 1) {
			p81Delete(p, ilhHolySymbolItem, 1)
		}
	case "6y5c1d":
		if stage != ilhStageFinish {
			return
		}
		event.Handled = true
		event.End = true
		if !q.quest.IsComplete(p) {
			q.clearQuestItems(p)
			q.syncVarbits(p)
			q.quest.Complete(p, CompleteOptions{})
		}
	}
}

// --- Object interactions ---

func (q *icthlarinsLittleHelper) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, stage := event.Player, q.stage(event.Player)
	switch event.ObjectID {
	case ilhRockObj:
		if stage < ilhStageSophanem {
			return
		}
		event.Handled = true
		p81Move(p, ilhInsideCity)
	case ilhHoleObj:
		if stage < ilhStageSophanem {
			return
		}
		event.Handled = true
		p81Move(p, ilhOutsideHole)
	case ilhPyramidDoorObj:
		q.handlePyramidDoor(event, p, stage)
	case ilhPitSouthObj, ilhPitNorthObj:
		q.handlePit(event, p, stage)
	case ilhWestDoorObj:
		q.handleWestDoor(p, stage, &event.Handled)
	case ilhEastDoorObj:
		q.handleEastDoor(p, stage, &event.Handled)
	case ilhLadderObj:
		q.handleLadder(event, p, stage)
	case ilhSuntrapObj:
		if stage != ilhStagePrepare {
			return
		}
		event.Handled = true
		q.play(p, 4202, "ceremony-preparations-aiding-the-embalmer-using-the-suntrap")
	case ilhWaterEdgeObj:
		if stage != ilhStagePrepare || !p81Has(p, ilhBucketItem, 1) {
			return
		}
		event.Handled = true
		p81Delete(p, ilhBucketItem, 1)
		p81Give(p, ilhBucketSaltItem, 1)
		p.SendMessage("You fill the bucket with salt water.")
	default:
		for _, jar := range ilhJars {
			if jar.objectID == event.ObjectID {
				q.handleJarInteraction(event, p, stage, jar)
				return
			}
		}
	}
}

func (q *icthlarinsLittleHelper) handlePyramidDoor(event *plugins.ObjectInteractionEvent, p *game.Player, stage int) {
	if stage < ilhStageSophanem {
		return
	}
	event.Handled = true
	switch {
	case stage == ilhStageSophanem:
		q.play(p, 4194, "figuring-out-what-on-gielinor-is-going-on-flashback-1-touching-the-door-of-klenter-s-pyramid")
		q.setStage(p, ilhStageFlashback1)
		p81Move(p, ilhPyramidSouth)
	case stage == ilhStageFlashback1 || stage == ilhStageFirstMem:
		p81Move(p, ilhPyramidSouth)
	case stage < ilhStageFlashback2:
		q.play(p, 4194, "figuring-out-what-on-gielinor-is-going-on-trying-to-enter-the-pyramid-again")
	case q.quest.IsComplete(p):
		q.play(p, 4194, "finishing-up-trying-to-enter-the-pyramid-after-the-quest")
	case stage == ilhStageFlashback2 || stage == ilhStageJarHeld:
		variant := "putting-things-right-entering-klenter-s-pyramid"
		if q.hasBit(p, ilhBitEnteredPyramid) {
			variant = "putting-things-right-entering-klenter-s-pyramid-entering-the-pyramid-again-after-leaving"
		}
		q.play(p, 4194, variant)
	default:
		q.setBit(p, ilhBitEnteredPyramid)
		if stage == ilhStageRitual {
			p81Move(p, ilhPyramidSouth)
		} else {
			p81Move(p, ilhPyramidNorth)
		}
	}
}

func (q *icthlarinsLittleHelper) handlePit(event *plugins.ObjectInteractionEvent, p *game.Player, stage int) {
	event.Handled = true
	switch stage {
	case ilhStageFlashback1:
		p81Move(p, ilhPyramidNorth)
		q.setStage(p, ilhStageFirstMem)
	case ilhStageFlashback2:
		q.play(p, 4194, "putting-things-right-flashback-2-jumping-over-the-pit")
		p81Move(p, ilhPyramidNorth)
		q.setStage(p, ilhStageJarRoom)
	case ilhStageJarHeld:
		q.play(p, 4194, "putting-things-right-flashback-2-jumping-over-the-pit-leaving-through-the-western-hallway")
		p81Move(p, ilhPyramidSouth)
		q.setStage(p, ilhStageFlash2End)
	case ilhStageRitual:
		if !p81Has(p, ilhUnholySymItem, 1) && p81FreeSlots(p) < 1 {
			p.SendMessage("You don't have enough inventory space to do that.")
			return
		}
		q.play(p, 4194, "reconsecrating-the-tomb-flashback-3-jumping-over-the-pit-after-the-ceremony-has-begun")
		if !p81Has(p, ilhUnholySymItem, 1) {
			p81Give(p, ilhUnholySymItem, 1)
		}
		p81Move(p, ilhPyramidNorth)
		q.setStage(p, ilhStageFlashback3)
	case ilhStageFlash3End:
		p81Move(p, ilhPyramidNorth)
		q.setStage(p, ilhStageEastRoom)
	default:
		if stage == ilhStageFlashback3 && !p81Has(p, ilhUnholySymItem, 1) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You don't have enough inventory space to do that.")
			} else {
				p81Give(p, ilhUnholySymItem, 1)
			}
		}
		if p.Location().Y <= 9194 {
			p81Move(p, ilhPyramidNorth)
		} else {
			p81Move(p, ilhPyramidSouth)
		}
	}
}

func (q *icthlarinsLittleHelper) handleWestDoor(p *game.Player, stage int, handled *bool) {
	switch {
	case stage == ilhStageFirstMem:
		*handled = true
		q.play(p, 4194, "figuring-out-what-on-gielinor-is-going-on-flashback-1-touching-the-door-of-klenter-s-pyramid-solving-the-puzzle")
	case stage == ilhStageFlash2End:
		*handled = true
		p81Move(p, ilhWestRoom)
		q.setStage(p, ilhStageReturnJar)
	case stage >= ilhStageJarRoom && stage <= ilhStageJarHeld:
		*handled = true
		p81Move(p, ilhWestRoom)
	case stage == ilhStageFlashback3:
		*handled = true
		p81Move(p, ilhWestRoom)
	}
}

func (q *icthlarinsLittleHelper) handleEastDoor(p *game.Player, stage int, handled *bool) {
	switch {
	case stage == ilhStageFlashback3:
		*handled = true
		p81Move(p, ilhEastRoom)
	case stage == ilhStageEastRoom:
		*handled = true
		q.play(p, 4206, "the-devourer-revealed-opening-the-door-to-the-eastern-chamber")
		q.trackNPC(p, "priest", 4210, ilhPriestSpawn)
		q.trackNPC(p, "ceremonyPriest", ilhCeremonyPriestMult, ilhCeremonySpawn)
		p81Move(p, ilhEastRoom)
		q.setStage(p, ilhStageFight)
	case stage >= ilhStageFight && stage <= ilhStageSaved:
		*handled = true
		if stage == ilhStageFight {
			q.trackNPC(p, "priest", 4210, ilhPriestSpawn)
			q.trackNPC(p, "ceremonyPriest", ilhCeremonyPriestMult, ilhCeremonySpawn)
		}
		p81Move(p, ilhEastRoom)
	}
}

func (q *icthlarinsLittleHelper) handleLadder(event *plugins.ObjectInteractionEvent, p *game.Player, stage int) {
	event.Handled = true
	if stage >= ilhStageSaved {
		q.removeOwned(p, ilhPossessedNPCs, nil)
		q.removeOwned(p, map[int]bool{ilhCeremonyPriestMult: true}, nil)
		delete(q.tracked[p], "priest")
		delete(q.tracked[p], "ceremonyPriest")
	}
	switch stage {
	case ilhStageFlashback1:
		q.play(p, 4194, "figuring-out-what-on-gielinor-is-going-on-flashback-1-touching-the-door-of-klenter-s-pyramid-attempting-to-climb-up-the-ladder-during-the-flashback")
	case ilhStageFlashback4:
		q.play(p, ilhIcthlarinNPC, "the-devourer-revealed-flashback-4-leaving-the-ceremonial-room")
		p81Move(p, ilhSophanemWake)
		q.setStage(p, ilhStageFinish)
	default:
		p81Move(p, ilhSophanemWake)
	}
}

func (q *icthlarinsLittleHelper) handleJarInteraction(event *plugins.ObjectInteractionEvent, p *game.Player, stage int, jar ilhJar) {
	chosen := q.chosenJar(p)
	wrong := "putting-things-right-flashback-2-jumping-over-the-pit-attempting-to-take-the-wrong-jar"
	switch stage {
	case ilhStageJarRoom:
		event.Handled = true
		if jar.key != chosen.key {
			q.play(p, 4194, wrong)
			return
		}
		q.trackNPC(p, "apparition", chosen.apparitionID, ilhApparitionSpawn)
		q.playSelect(p, 4194,
			"putting-things-right-flashback-2-jumping-over-the-pit-attempting-to-take-the-correct-jar",
			ilhUpToDefeat)
		q.setStage(p, ilhStageApparition)
	case ilhStageApparition:
		event.Handled = true
		q.trackNPC(p, "apparition", chosen.apparitionID, ilhApparitionSpawn)
		p.SendMessage("You must defeat the apparition first.")
	case ilhStageGuardian:
		event.Handled = true
		if jar.key != chosen.key {
			q.play(p, 4194, wrong)
			return
		}
		q.play(p, 4194, "putting-things-right-flashback-2-jumping-over-the-pit-taking-the-jar-after-defeating-the-apparition")
	default:
		if (stage == ilhStageJarHeld || stage == ilhStageFlash2End || stage == ilhStageReturnJar) &&
			p81Has(p, chosen.itemID, 1) {
			event.Handled = true
			if jar.key != chosen.key {
				q.play(p, 4194, wrong)
				return
			}
			if stage == ilhStageReturnJar || stage == ilhStageFlash2End {
				q.play(p, 4194, "putting-things-right-returning-the-jar")
				return
			}
			q.play(p, 4194, "putting-things-right-attempting-to-take-a-jar-again")
		}
	}
}

func (q *icthlarinsLittleHelper) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if event.ItemID == ilhUnholySymItem && event.ObjectID == ilhSarcophagusObj {
		if q.stage(p) != ilhStageFlashback3 {
			return
		}
		event.Handled = true
		q.play(p, 4206, "reconsecrating-the-tomb-flashback-3-jumping-over-the-pit-after-the-ceremony-has-begun-hiding-the-symbol-in-a-sarcophagus")
		return
	}
	if event.ItemID == ilhBucketSaltItem && event.ObjectID == ilhSuntrapObj {
		if q.stage(p) != ilhStagePrepare || !q.hasBit(p, ilhBitNeedsSalt) {
			return
		}
		event.Handled = true
		q.play(p, 4202, "ceremony-preparations-aiding-the-embalmer-using-the-suntrap")
	}
}

func (q *icthlarinsLittleHelper) handleKnifeOnTree(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != ilhKnifeItem {
		return false
	}
	p := event.Player
	if q.stage(p) != ilhStagePrepare || !q.hasBit(p, ilhBitNeedsSap) {
		return false
	}
	event.Handled = true
	if p81Has(p, ilhBucketSapItem, 1) {
		p.SendMessage("You already have a bucket of sap.")
		return true
	}
	if !p81Has(p, ilhBucketItem, 1) {
		p.SendMessage("You need a bucket to collect the tree sap.")
		return true
	}
	p81Delete(p, ilhBucketItem, 1)
	p81Give(p, ilhBucketSapItem, 1)
	p.SendMessage("You cut the tree and allow some sap to drip into your bucket.")
	return true
}

func (q *icthlarinsLittleHelper) emptyCeremonyBucket(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.Option != "Empty" {
		return false
	}
	if event.ItemID != ilhBucketSapItem && event.ItemID != ilhBucketSaltItem {
		return false
	}
	event.Handled = true
	p81Delete(event.Player, event.ItemID, 1)
	p81Give(event.Player, ilhBucketItem, 1)
	if event.ItemID == ilhBucketSapItem {
		event.Player.SendMessage("You empty the bucket of sap.")
	} else {
		event.Player.SendMessage("You empty the bucket of salt water.")
	}
	return true
}

func (q *icthlarinsLittleHelper) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	tracked := q.tracked[p]
	if tracked["apparition"] != nil && tracked["apparition"] == event.NPC &&
		ilhApparitionNPCs[event.NpcID] {
		delete(tracked, "apparition")
		q.removeOwned(p, ilhApparitionNPCs, event.NPC)
		q.playSelect(p, 4194,
			"putting-things-right-flashback-2-jumping-over-the-pit-attempting-to-take-the-correct-jar",
			ilhOnlyDefeat)
		return
	}
	if tracked["priest"] != nil && tracked["priest"] == event.NPC &&
		ilhPossessedNPCs[event.NpcID] {
		delete(tracked, "priest")
		q.removeOwned(p, ilhPossessedNPCs, event.NPC)
		q.play(p, 4210, "the-devourer-revealed-defeating-the-posessed-priest")
	}
}

func (q *icthlarinsLittleHelper) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.stage(p) == ilhStageNotStarted && q.bits(p) != 0 {
		p.SetAttribute(ilhBitsAttr, 0)
		p.SetAttribute(ilhJarAttr, "")
	}
	if q.quest.IsComplete(p) {
		q.clearQuestItems(p)
	}
	q.syncVarbits(p)
	q.rt.refreshQuestList(p, false)
}

func (q *icthlarinsLittleHelper) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		q.clearAllTracked(event.Player)
	}
}

func (q *icthlarinsLittleHelper) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ilhStageComplete:
		return []string{
			"<str>I met a strange wanderer in the desert north of Sophanem who</str>",
			"<str>hypnotised me into stealing Klenter's burial jar. With the</str>",
			"<str>Sphinx's help I returned it and helped the priests protect</str>",
			"<str>their ceremony from the Devourer.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ilhStageFinish:
		return []string{
			"<str>I helped the priests defend Klenter's tomb from the Devourer.</str>",
			"",
			"I should speak to the <col=800000>High Priest</col> in Sophanem.",
		}
	case stage >= ilhStageFlashback4:
		return []string{
			"<str>I helped the priests defend Klenter's tomb from the Devourer.</str>",
			"",
			"I should leave the <col=800000>pyramid</col>.",
		}
	case stage >= ilhStageSaved:
		return []string{
			"<str>I defeated the priest possessed by the Devourer.</str>",
			"",
			"I should speak to the <col=800000>High Priest</col> in the eastern chamber.",
		}
	case stage >= ilhStageFight:
		return []string{
			"<str>A priest was possessed by the Devourer during the ceremony!</str>",
			"",
			"I must defeat the <col=800000>possessed priest</col>.",
		}
	case stage >= ilhStageEastRoom:
		return []string{
			"<str>The ceremony has begun and the Devourer is coming.</str>",
			"",
			"I should jump the pit and enter the <col=800000>eastern chamber</col>.",
		}
	case stage >= ilhStageFlash3End:
		return []string{
			"<str>In the memory I hid the unholy symbol, then the flashback ended.</str>",
			"",
			"I should cross the <col=800000>pit</col> and warn the priests.",
		}
	case stage >= ilhStageFlashback3:
		return []string{
			"<str>I am reliving another memory. I must hide the unholy symbol</str>",
			"<str>in a sarcophagus in the eastern chamber.</str>",
		}
	case stage >= ilhStageRitual:
		return []string{
			"<str>The ceremony has started without me. I need my cat to get in.</str>",
			"",
			"I should enter <col=800000>Klenter's Pyramid</col> and cross the pit.",
		}
	case stage >= ilhStagePrepare:
		return []string{
			"<str>The High Priest asked me to help prepare the ceremony.</str>",
			"",
			"I should help the <col=800000>embalmer</col> gather a bucket of sap,",
			"salt and linen, and bring <col=800000>willow logs</col> to the carpenter",
			"so he can make a <col=800000>holy symbol</col>.",
		}
	case stage >= ilhStageJarBack:
		return []string{
			"<str>I returned Klenter's burial jar to the pyramid.</str>",
			"",
			"I should tell the <col=800000>High Priest</col> in Sophanem.",
		}
	case stage >= ilhStageFlash2End:
		return []string{
			"<str>In the memory I took the burial jar away from the guardian.</str>",
			"",
			"I should solve the puzzle again and put the",
			"<col=800000>burial jar</col> back where I found it.",
		}
	case stage >= ilhStageJarHeld:
		return []string{
			"<str>I defeated the guardian and took the burial jar.</str>",
			"",
			"I should leave the memory and return the <col=800000>burial jar</col>.",
		}
	case stage >= ilhStageGuardian:
		return []string{
			"<str>A ghostly apparition guards the canopic jars; I defeated it.</str>",
			"",
			"I should take the <col=800000>canopic jar</col> I came for.",
		}
	case stage >= ilhStageApparition:
		return []string{
			"<str>I tried to take a canopic jar and an apparition appeared!</str>",
			"",
			"I must defeat the <col=800000>apparition</col>.",
		}
	case stage >= ilhStageJarRoom:
		return []string{
			"<str>I am reliving the theft. I must take the correct canopic jar</str>",
			"<str>from the western chamber.</str>",
		}
	case stage >= ilhStageFlashback2:
		return []string{
			"<str>The High Priest asked me to return Klenter's burial jar.</str>",
			"",
			"I should enter <col=800000>Klenter's Pyramid</col> with my cat",
			"and cross the pit.",
		}
	case stage >= ilhStageHighPriest:
		return []string{
			"<str>The Sphinx gave me a token to show the High Priest.</str>",
			"",
			"I should speak to the <col=800000>High Priest</col> in Sophanem.",
		}
	case stage >= ilhStageSphinx:
		return []string{
			"<str>I remember the wanderer hypnotised me. The Sphinx may help.</str>",
			"",
			"I should speak to the <col=800000>Sphinx</col> with my cat.",
		}
	case stage >= ilhStageFirstMem:
		return []string{
			"<str>Another flashback began as I touched the pyramid door.</str>",
			"",
			"I should jump the <col=800000>pit</col> and solve the puzzle",
			"in the western chamber of the pyramid.",
		}
	case stage >= ilhStageFlashback1:
		return []string{
			"<str>Touching the pyramid door started a flashback.</str>",
			"",
			"I should make my way through <col=800000>Klenter's Pyramid</col>.",
		}
	case stage >= ilhStageSophanem:
		return []string{
			"<str>The wanderer hypnotised me and I woke up in Sophanem.</str>",
			"",
			"I should touch the door of the <col=800000>pyramid</col> to",
			"remember what happened.",
		}
	case stage >= ilhStageStarted:
		return []string{
			"<str>The wanderer will show me a secret way into Sophanem.</str>",
			"",
			"I need to bring her a full <col=800000>waterskin</col> and a",
			"<col=800000>tinderbox</col>.",
		}
	default:
		return []string{
			"I can start this quest by talking to the <col=800000>wanderer</col>",
			"in the desert north of Sophanem.",
			"I will need a cat, a full waterskin and a tinderbox.",
		}
	}
}

func registerIcthlarinsLittleHelper(rt *runtime, api *plugins.Api) *icthlarinsLittleHelper {
	q := &icthlarinsLittleHelper{
		rt: rt, api: api,
		tracked: map[*game.Player]map[string]*game.NPC{},
	}
	api.PersistAttribute(ilhBitsAttr, nil)
	api.PersistAttribute(ilhJarAttr, nil)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             ilhKey,
		Name:            ilhPage,
		VarpID:          ilhVarp,
		HasVarp:         true,
		VarbitID:        ilhVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(ilhStageStarted),
		CompletionValue: intPtr(ilhStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 4500, Label: "Thieving"},
			{SkillID: game.SkillAgility, Amount: 4000, Label: "Agility"},
			{SkillID: game.SkillWoodcutting, Amount: 4000, Label: "Woodcutting"},
		},
		RewardItemID:    intPtr(ilhCatspeakItem),
		RewardItemLabel: "Amulet of catspeak",
		OtherRewards:    []string{"Access to the city of Sophanem"},
		BuildJournal:    q.buildJournal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillThieving, 4500)
			p.Skills().AddExperiences(game.SkillAgility, 4000)
			p.Skills().AddExperiences(game.SkillWoodcutting, 4000)
			q.syncVarbits(p)
		},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnNpcInteraction("Sphinx", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.sphinxTalk,
	})
	api.OnNpcInteraction("High Priest", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.highPriestTalk,
	})
	api.OnNpcInteraction("Jex", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.jexTalk,
	})
	api.OnCustomEvent("door:toggle", q.handleDoorToggle)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", q.handleCondition)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnItemOnObject(q.handleItemOnObject, nil)
	api.OnItemOnObjectNamed("Knife", "Evergreen tree", q.handleKnifeOnTree, nil)
	api.OnItemActionNamed("Bucket of sap", map[string]plugins.ItemActionHandler{
		"Empty": q.emptyCeremonyBucket,
	}, nil)
	api.OnItemActionNamed("Bucket of saltwater", map[string]plugins.ItemActionHandler{
		"Empty": q.emptyCeremonyBucket,
	}, nil)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	return q
}
