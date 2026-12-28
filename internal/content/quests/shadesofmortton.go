package quests

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/content/construction"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Shades of Mort'ton (members, 3 Quest Points), ported
// from ShadesOfMortton.Quest.js (1,670 lines).
//
// Herbi Flax's diary, serum 207, curing Ulsquire and
// Razmire, killing five shades, rebuilding the Flamtaer
// temple (shared world repair, per-player resources and
// sanctity, HUD), sanctifying serum 208 and sacred oil,
// pyre logs, and the cremation stages.
//
// Stage varp 339: 0, 5 read diary, 10 made serum, 15 kill
// shades, 20/25/30/35/40 kills 1-5, 45 remains to Razmire,
// 47 remains to Ulsquire, 50 temple discussed, 55 repair
// begun, 60 can light altar, 65 sacred oil, 70 pyre logs,
// 75 logs on pyre, 80 cremated, 85 complete. Multi varp
// 340, temple repaired 343 (shared), resources 344,
// sanctity 345. Temple HUD interface 171.
//
// Fail-closed seams (absent in Go, not invented):
//   - The pyre minigame: no Go content emits
//     "shades-of-mortton:pyre-logs", so stage 75 cannot be
//     reached through pyres until it is ported; the
//     listeners for pyre-logs/cremated are registered so
//     the diary/treasure-trail consumers and a future
//     minigame plug straight in. Cremated (stage 80) is
//     likewise only reachable via that event.
//   - No region-loaded hook and no world player list: the
//     temple tick starts lazily on login/first temple
//     interaction and tracks players seen there; walls and
//     altar swap through the object manager when present.
//   - The Flamtaer bag is absent in Go; material storage
//     is queried through the construction storage events
//     and simply answers nothing until a bag exists.

const (
	somPage = "Shades of Mort'ton"

	somStageVarp     = 339
	somMultiVarp     = 340
	somRepairedVarp  = 343
	somResourcesVarp = 344
	somSanctityVarp  = 345
	somHUDInterface  = 171
	somHUDUID        = (161 << 16) | 8

	somStageReadDiary  = 5
	somStageMadeSerum  = 10
	somStageKillShades = 15
	somStageKilled1    = 20
	somStageKilled5    = 40
	somStageToRazmire  = 45
	somStageToUlsquire = 47
	somStageTemple     = 50
	somStageRebuild    = 55
	somStageCanLight   = 60
	somStageSacredOil  = 65
	somStagePyreLogs   = 70
	somStageLogsOnPyre = 75
	somStageLitPyre    = 80
	somStageComplete   = 85

	somAfflictedUlsquire = 1287
	somUlsquire          = 1288
	somAfflictedRazmire  = 1289
	somRazmire           = 1290

	somDiaryItem        = 3395
	somAshesItem        = 592
	somTarrominUnfItem  = 95
	somTarrominItem     = 253
	somGrimyTarromin    = 203
	somGrimyRoguesPurse = 1533
	somLimestoneBrick   = 3420
	somTimberBeam       = 8837
	somPlank            = 960
	somSwampPaste       = 1941
	somHammer           = 2347
	somImcandoHammer    = 25644
	somFlamtaerHammer   = 3678
	somFlamtaerBracelet = 21180
	somTinderbox        = 590
	somCoins            = 995
	somVial             = 229

	somShelfObject        = 4062
	somSmashedTableObject = 4064
	somFlamingAltar       = 4090
	somFireAltar          = 4091
	somBrokenAltar        = 4092
	somBrokenWall         = 4068
	somBrokenCorner       = 4079

	somKillsAttribute       = "quest.shades_of_mortton.shade_kills"
	somMetUlsquireAttribute = "quest.shades_of_mortton.met_ulsquire"
	somMetRazmireAttribute  = "quest.shades_of_mortton.met_razmire"
	somOliveOilAttribute    = "quest.shades_of_mortton.olive_oil"
	somTableAttribute       = "quest.shades_of_mortton.table_searched"
	somResourcesAttribute   = "shades-of-mortton:temple-resources"
	somBraceletAttribute    = "shades-of-mortton:flamtaer-bracelet-charges"
	somPermUlsquireAttr     = "shades-of-mortton:perm-ulsquire"
	somPermRazmireAttr      = "shades-of-mortton:perm-razmire"
	somMultiAttribute       = "shades-of-mortton:multi"
	somPermGiftAttribute    = "shades-of-mortton:perm-gift"
	somMadePermAttribute    = "shades-of-mortton:made-perm-serum"
	somSanctityAttribute    = "shades-of-mortton:sanctity-tenths"

	somRepairMaterialsMessage = "~ Repairing the temple ~To repair the temple you need to increase your material resource pool by bringing limestone bricks, timber beams (or wooden planks) and swamp paste, either in your inventory or in a Flamtaer bag."
)

var (
	somRemainsItems = []int{3396, 3398, 3400, 3402, 3404}
	somSerum207     = []int{3408, 3410, 3412, 3414} // 4..1 doses
	somSerum208     = []int{3416, 3417, 3418, 3419}
	somOliveOil     = []int{3422, 3424, 3426, 3428}
	somSacredOil    = []int{3430, 3432, 3434, 3436}
	somShadeNPCs    = map[int]bool{
		1276: true, 1277: true, 1279: true, 1280: true, 1281: true,
		1282: true, 1283: true, 1284: true, 1285: true, 1286: true,
	}
	somVillagers = map[int]int{1293: 1291, 1294: 1292, 1297: 1295, 1298: 1296}
	somDoseStage = map[int]int{
		3408: 3410, 3410: 3412, 3412: 3414, 3414: somVial,
		3416: 3417, 3417: 3418, 3418: 3419, 3419: somVial,
		3422: 3424, 3424: 3426, 3426: 3428, 3428: somVial,
		3430: 3432, 3432: 3434, 3434: 3436, 3436: somVial,
	}
	somPyreRecipes = map[int]struct {
		product, doses int
	}{
		1511: {3438, 2}, 1521: {3440, 2}, 10810: {10808, 2},
		1519: {3442, 3}, 6333: {6211, 3}, 1517: {3444, 3}, 6332: {6213, 3},
		1515: {3446, 4}, 32904: {31383, 4}, 1513: {3448, 4},
		32907: {31386, 4}, 19669: {19672, 4}, 32910: {31389, 4},
	}
	somGibberish = []string{
		"Urrgh...", "Mrrph...", "Gah...", "Nnngh...", "Blurble...",
		"Wibble...", "Flamtaer...", "Shades...", "Mort'ton...",
	}
)

type somWall struct {
	x, y, rotation int
	corner         bool
}

var somTempleWalls = []somWall{
	{3504, 3315, 0, false}, {3504, 3316, 0, false}, {3504, 3317, 0, false},
	{3505, 3314, 3, false}, {3505, 3318, 1, false}, {3506, 3318, 1, false},
	{3507, 3314, 3, false}, {3507, 3318, 1, false},
	{3508, 3315, 2, false}, {3508, 3316, 2, false}, {3508, 3317, 2, false},
	{3504, 3314, 3, true}, {3504, 3318, 0, true},
	{3508, 3314, 2, true}, {3508, 3318, 1, true},
}

var somAltarTile = game.Location{X: 3506, Y: 3316, Z: 0}

type shadesOfMortton struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	templeRepaired int
	lastBuildTick  int64
	templeTicks    int64
	taskStarted    bool
	altarRestored  bool
	altarLit       bool
	wallStep       int
	hudShown       map[*game.Player]bool
	tracked        map[*game.Player]bool
	cureTokens     map[*game.NPC]int
	cureTokenSeq   int
	repairing      map[*game.Player]game.Location
	sanctifying    map[*game.Player]bool
	serumLooping   map[*game.Player]bool
}

func somClamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *shadesOfMortton) sanctityOf(p *game.Player) int {
	return somClamp(p81Attr(p, somSanctityAttribute), 0, 1000)
}

func (s *shadesOfMortton) setSanctity(p *game.Player, tenths int) {
	p.SetAttribute(somSanctityAttribute, somClamp(tenths, 0, 1000))
	s.syncTemple(p)
}

func (s *shadesOfMortton) resourcesOf(p *game.Player) int {
	return somClamp(p81Attr(p, somResourcesAttribute), 0, 100)
}

func (s *shadesOfMortton) setResources(p *game.Player, value int) {
	p.SetAttribute(somResourcesAttribute, somClamp(value, 0, 100))
	s.syncTemple(p)
}

func (s *shadesOfMortton) syncTemple(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarp(somRepairedVarp, s.templeRepaired)
	sender.SendVarp(somResourcesVarp, s.resourcesOf(p))
	sender.SendVarp(somSanctityVarp, s.sanctityOf(p)/10)
}

func (s *shadesOfMortton) syncMulti(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(somMultiVarp, p81Attr(p, somMultiAttribute))
	}
}

func (s *shadesOfMortton) setMultiBits(p *game.Player, mask int) {
	p.SetAttribute(somMultiAttribute, p81Attr(p, somMultiAttribute)|mask)
	s.syncMulti(p)
}

func somInTemple(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 3496 && loc.X <= 3516 &&
		loc.Y >= 3306 && loc.Y <= 3326
}

func (s *shadesOfMortton) remainingCount(p *game.Player) int {
	total := 0
	for _, id := range somRemainsItems {
		total += p81Count(p, id)
	}
	return total
}

func p81Count(p *game.Player, itemID int) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(itemID)
}

func (s *shadesOfMortton) removeRemains(p *game.Player, amount int) {
	for _, id := range somRemainsItems {
		if amount <= 0 {
			return
		}
		take := p81Count(p, id)
		if take > amount {
			take = amount
		}
		if take > 0 {
			p81Delete(p, id, take)
			amount -= take
		}
	}
}

// ---- requirements / start ----

func (s *shadesOfMortton) missingSkills(p *game.Player) []string {
	var missing []string
	for _, req := range []struct {
		skill int
		level int
		label string
	}{
		{game.SkillCrafting, 20, "Crafting"},
		{game.SkillHerblore, 15, "Herblore"},
		{game.SkillFiremaking, 5, "Firemaking"},
	} {
		if p.Skills().MaxLevel(req.skill) < req.level {
			missing = append(missing, req.label+" level of "+itoa(req.level))
		}
	}
	return missing
}

func (s *shadesOfMortton) meetsStartRequirements(p *game.Player) bool {
	return len(s.missingSkills(p)) == 0 &&
		k132aQuestComplete(s.rt, p, "priest_in_peril")
}

func (s *shadesOfMortton) notifyStartRequirements(p *game.Player) {
	for _, missing := range s.missingSkills(p) {
		p.SendMessage("You need a " + missing + " to start this quest.")
	}
	if !k132aQuestComplete(s.rt, p, "priest_in_peril") {
		p.SendMessage("You must complete Priest in Peril to start this quest.")
	}
}

func (s *shadesOfMortton) startHook(p *game.Player) {
	if s.quest.GetStage(p) >= somStageReadDiary {
		return
	}
	if s.meetsStartRequirements(p) {
		s.quest.SetStage(p, somStageReadDiary)
	} else {
		s.notifyStartRequirements(p)
	}
}

func (s *shadesOfMortton) openDiary(p *game.Player) {
	s.rt.openBook(p, "Diary of Herbi Flax", []BookPage{
		{Lines: map[int]string{
			44: "<col=000080> ~ Page 11 ~ ",
			45: "<col=000000>Some local townsfolk are",
			46: "<col=000000>worried about the mists",
			47: "<col=000000>coming from the North East.",
			48: "<col=000000>Ordered more fire logs from",
			49: "<col=000000>Razmire's shop, must find a",
			50: "<col=000000>more reliable source of",
			51: "<col=000000>fyreneght. That money",
			52: "<col=000000>grabbing Razmire didn't",
			53: "<col=000000>know what I was talking",
			54: "<col=000000>about, had to explain they",
			55: "<col=000000>were ashes! Herbs like",
			56: "<col=000000>harralander, marrentil and",
			57: "<col=000000>tarromin in short supply. I'm",
			58: "<col=000000>hoping the latter will make",
			60: "<col=000000>solution 194 the best yet.",
			61: "",
			62: "The remains of a primitive",
			63: "temple to the north have",
			64: "piqued my curiosity.",
		}},
	}, nil)
}

// ---- transcript hooks ----

func (s *shadesOfMortton) recureOnTalk(p *game.Player, npc *game.NPC, npcID int) {
	if npc == nil {
		return
	}
	switch npcID {
	case somAfflictedUlsquire:
		if p81Flag(p, somPermUlsquireAttr) {
			npc.SetNpcTransformationID(somUlsquire)
		}
	case somAfflictedRazmire:
		if p81Flag(p, somPermRazmireAttr) {
			npc.SetNpcTransformationID(somRazmire)
		}
	}
}

func (s *shadesOfMortton) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	ulsquire := npcID == somAfflictedUlsquire || npcID == somUlsquire
	razmire := npcID == somAfflictedRazmire || npcID == somRazmire
	if !ulsquire && !razmire {
		return nil
	}
	s.recureOnTalk(p, ctx.NPC, npcID)
	stage := s.quest.GetStage(p)
	if ulsquire {
		switch {
		case stage >= somStageComplete:
			return p81Variant("Ulsquire Shauncy", "after-shades-of-mort-ton")
		case stage >= somStageLitPyre:
			return p81Variant(somPage, "talking-to-ulsquire-after-burning-shade-remains")
		case stage >= somStageLogsOnPyre:
			return p81Variant(somPage, "burning-the-remains-putting-the-logs-on-the-funeral-pyre-talking-to-ulsquire")
		case stage >= somStagePyreLogs:
			return p81Variant(somPage, "making-pyre-logs-returning-to-ulsquire-after-making-pyre-logs")
		case stage >= somStageSacredOil:
			return p81Variant(somPage, "making-sacred-oil-talking-to-ulsquire")
		case stage >= somStageRebuild:
			return p81Variant(somPage, "talking-with-ulsquire-again-returning-to-ulsquire-before-making-sacred-oil")
		case stage >= somStageToUlsquire:
			return p81Variant(somPage, "talking-with-ulsquire-again")
		case stage >= somStageToRazmire:
			if s.remainingCount(p) > 0 {
				return p81Variant(somPage, "giving-ulsquire-the-remains")
			}
			return p81Variant(somPage, "giving-razmire-his-shades-going-to-ulsquire-without-remains")
		case stage >= somStageKillShades:
			return p81Variant(somPage, "curing-razmire-talking-to-ulsquire-before-giving-razmire-5-shade-remains")
		case stage >= somStageMadeSerum:
			met := p.GetAttribute(somMetUlsquireAttribute)
			if met == nil {
				return nil
			}
			if met == "talked" {
				return p81Variant(somPage, "reading-the-book-curing-ulsquire-talking-to-him-again")
			}
			return p81Variant(somPage, "reading-the-book-curing-ulsquire")
		}
		return nil
	}
	switch {
	case stage >= somStageComplete:
		return p81Variant("Razmire Keelgan", "after-shades-of-mort-ton")
	case stage >= somStageLitPyre:
		return p81Variant(somPage, "burning-the-remains-returning-to-razmire-after-burning-shade-remains")
	case stage >= somStageSacredOil:
		return p81Variant(somPage, "making-pyre-logs-talking-to-razmire")
	case stage >= somStageRebuild:
		return p81Variant(somPage, "talking-with-ulsquire-again-returning-to-razmire-before-making-sacred-oil")
	case stage >= somStageToRazmire:
		return p81Variant(somPage, "giving-razmire-his-shades-talking-to-razmire-again")
	case stage >= somStageKilled5:
		if s.remainingCount(p) >= 5 {
			return p81Variant(somPage, "giving-razmire-his-shades")
		}
		return p81Variant(somPage, "killing-shades-returning-without-the-five-shade-remains")
	case stage >= somStageKilled1:
		return p81Variant(somPage, "killing-shades-talking-to-razmire")
	case stage >= somStageKillShades:
		return p81Variant(somPage, "curing-razmire-returning-before-killing-5-shade-remains")
	case stage >= somStageMadeSerum:
		if p.GetAttribute(somMetRazmireAttribute) == nil {
			return nil
		}
		return p81Variant(somPage, "curing-razmire")
	}
	return nil
}

func (s *shadesOfMortton) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	text := strings.ToLower(event.Text)
	gotOil := p81Flag(event.Player, somOliveOilAttribute)
	var answer bool
	switch {
	case strings.Contains(text, "has not already received olive oil"):
		answer = !gotOil
	case strings.Contains(text, "has received olive oil already"):
		answer = gotOil
	default:
		return nil
	}
	return &answer
}

func (s *shadesOfMortton) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !strings.Contains(strings.ToLower(event.Text), "you've made your own serum") {
		return
	}
	switch event.NPCID {
	case somAfflictedUlsquire, somUlsquire:
		event.Player.SetAttribute(somMetUlsquireAttribute, "talked")
	case somAfflictedRazmire, somRazmire:
		event.Player.SetAttribute(somMetRazmireAttribute, "talked")
	}
}

func (s *shadesOfMortton) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	switch {
	case strings.HasPrefix(event.Option, "Yes, I'll dispatch") &&
		stage >= somStageMadeSerum && stage < somStageKillShades:
		s.quest.SetStage(p, somStageKillShades)
	case strings.Contains(event.Option, "What can you tell me about that temple?") &&
		stage >= somStageToUlsquire && stage < somStageTemple:
		s.quest.SetStage(p, somStageTemple)
	}
}

func (s *shadesOfMortton) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	switch event.StepID {
	case "eINek0":
		event.Handled = true
		s.startHook(p)
		s.openDiary(p)
	case "LyXCwi":
		event.Handled, event.End = true, true
		if stage >= somStageLitPyre && stage < somStageComplete {
			s.quest.Complete(p, CompleteOptions{})
		}
	case "BYUtF3":
		event.Handled = true
		if !p81Flag(p, somOliveOilAttribute) {
			p81SetFlag(p, somOliveOilAttribute, true)
			giveReward(p, 3424, 1) // olive oil (3)
		}
	case "yUgA1J":
		event.Handled = true
		if stage == somStageKilled5 && s.remainingCount(p) >= 5 {
			s.removeRemains(p, 2)
			s.quest.SetStage(p, somStageToRazmire)
		}
	case "tSotiE":
		event.Handled = true
		if stage == somStageToRazmire && s.remainingCount(p) > 0 {
			s.removeRemains(p, 1)
			s.quest.SetStage(p, somStageToUlsquire)
		}
	}
}

// afflictedRazmireTalk is the gibberish talk-to.
func (s *shadesOfMortton) afflictedRazmireTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != somAfflictedRazmire || p81Flag(p, somPermRazmireAttr) {
		return false
	}
	words := 1 + rand.Intn(6)
	parts := make([]string, words)
	for i := range parts {
		parts[i] = somGibberish[rand.Intn(len(somGibberish))]
	}
	p85Play(p, []p85Step{
		p85NPC(somAfflictedRazmire, strings.Join(parts, " ")),
		p85Msg("<col=0000ff>He doesn't seem to be making any sense.</col>"),
	})
	return true
}

func (s *shadesOfMortton) razmireTrade(shopID int) plugins.NpcInteractionHandler {
	return func(event *plugins.NpcInteractionEvent) bool {
		if event.NpcID != somRazmire {
			return false
		}
		if core := s.api.Core(); core != nil && core.ShopManager() != nil {
			core.ShopManager().Open(event.Player, shopID, true)
		}
		return true
	}
}

func (s *shadesOfMortton) readDiary(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != somDiaryItem {
		return false
	}
	if s.quest.GetStage(p) == 0 {
		s.rt.startTranscript(p, somAfflictedUlsquire, somPage, "reading-the-book", nil)
		return true
	}
	s.openDiary(p)
	return true
}

// ---- shade kills ----

func (s *shadesOfMortton) onNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || !somShadeNPCs[event.NpcID] {
		return
	}
	p := event.Killer
	stage := s.quest.GetStage(p)
	if stage >= somStageTemple && somInTemple(p) {
		s.setSanctity(p, s.sanctityOf(p)+20)
		s.checkAltarUnlock(p)
	}
	if stage < somStageKillShades || stage >= somStageToRazmire {
		return
	}
	kills := p81Attr(p, somKillsAttribute) + 1
	if kills > 5 {
		kills = 5
	}
	p.SetAttribute(somKillsAttribute, kills)
	words := []string{"one", "two", "three", "four", "five"}
	p.SendMessage("You've killed " + words[kills-1] + " of the five Shades.")
	if kills == 5 {
		p.SendMessage("That's all five Shades!")
	}
	s.quest.SetStage(p, somStageKilled1+(kills-1)*5)
}

// ---- serum 207 / pyre logs (item on item) ----

func (s *shadesOfMortton) makeSerumOnce(p *game.Player, ashesSlot, vialSlot int) bool {
	inv := p.Inventory()
	if inv == nil || s.quest.GetStage(p) < somStageReadDiary {
		return false
	}
	if p.Skills().CurrentLevel(game.SkillHerblore) < 15 {
		p85Play(p, []p85Step{p85Statement("You need a Herblore level of 15 to combine those.")})
		return false
	}
	ashes := inv.ItemAt(ashesSlot)
	vial := inv.ItemAt(vialSlot)
	if ashes.ID() != somAshesItem || vial.ID() != somTarrominUnfItem {
		return false
	}
	inv.DeleteAtSlot(ashesSlot, 1, true)
	inv.SetItem(vialSlot, game.NewItem(3410, 1)) // serum 207 (3)
	inv.RefreshItems()
	p.Skills().AddExperiences(game.SkillHerblore, 50)
	if seq, ok := s.rt.gamevalID("seq", "human_herbing_vial"); ok && seq > 0 {
		p.PerformAnimation(seq, 0)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(2608, 1, 0)
		p.SendTypedMessage(protocol.ChatTypeSpam, "You make serum 207.", "")
	}
	if s.quest.GetStage(p) == somStageReadDiary {
		s.quest.SetStage(p, somStageMadeSerum)
	}
	return true
}

func (s *shadesOfMortton) serumItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	var ashesSlot, vialSlot int
	switch {
	case event.UsedItemID == somAshesItem && event.UsedWithItemID == somTarrominUnfItem:
		ashesSlot, vialSlot = event.UsedItemSlot, event.UsedWithItemSlot
	case event.UsedItemID == somTarrominUnfItem && event.UsedWithItemID == somAshesItem:
		ashesSlot, vialSlot = event.UsedWithItemSlot, event.UsedItemSlot
	default:
		return
	}
	if s.quest.GetStage(p) < somStageReadDiary {
		return
	}
	event.Handled = true
	if !s.makeSerumOnce(p, ashesSlot, vialSlot) {
		return
	}
	// Repeat: next after 2 ticks, then every 3, while the
	// ingredients remain in those slots.
	if s.serumLooping[p] {
		return
	}
	s.serumLooping[p] = true
	tick := 0
	s.rt.p81Every(somSerumKey{p}, func() bool {
		tick++
		if tick < 2 || (tick-2)%3 != 0 {
			return true
		}
		if !s.makeSerumOnce(p, ashesSlot, vialSlot) {
			s.serumLooping[p] = false
			return false
		}
		return true
	})
}

type somSerumKey struct{ p *game.Player }
type somRepairKey struct{ p *game.Player }
type somSanctifyKey struct{ p *game.Player }

func somDosesOf(chain []int, itemID int) int {
	for i, id := range chain {
		if id == itemID {
			return len(chain) - i
		}
	}
	return 0
}

func (s *shadesOfMortton) pyreLogsItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	var oilID, oilSlot, logID, logSlot int
	switch {
	case somDosesOf(somSacredOil, event.UsedItemID) > 0:
		oilID, oilSlot = event.UsedItemID, event.UsedItemSlot
		logID, logSlot = event.UsedWithItemID, event.UsedWithItemSlot
	case somDosesOf(somSacredOil, event.UsedWithItemID) > 0:
		oilID, oilSlot = event.UsedWithItemID, event.UsedWithItemSlot
		logID, logSlot = event.UsedItemID, event.UsedItemSlot
	default:
		return
	}
	recipe, ok := somPyreRecipes[logID]
	if !ok {
		return
	}
	event.Handled = true
	if s.quest.GetStage(p) < somStageSacredOil {
		p.SendMessage("This sacred oil doesn't seem fresh. You should make your own.")
		return
	}
	if somDosesOf(somSacredOil, oilID) < recipe.doses {
		p.SendMessage("This needs " + itoa(recipe.doses) + " doses of sacred oil.")
		return
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	oil := oilID
	for i := 0; i < recipe.doses; i++ {
		oil = somDoseStage[oil]
	}
	inv.SetItem(oilSlot, game.NewItem(oil, 1))
	inv.SetItem(logSlot, game.NewItem(recipe.product, 1))
	inv.RefreshItems()
	p.Skills().AddExperiences(game.SkillFiremaking, 5*recipe.doses)
	p.SendMessage("You use the sacred oil on the logs and get pyre logs.")
	if s.quest.GetStage(p) < somStagePyreLogs {
		s.quest.SetStage(p, somStagePyreLogs)
	}
}

// ---- curing with serum ----

func (s *shadesOfMortton) drainDose(p *game.Player, slot, itemID int) {
	if inv := p.Inventory(); inv != nil {
		inv.SetItem(slot, game.NewItem(somDoseStage[itemID], 1))
		inv.RefreshItems()
	}
}

func (s *shadesOfMortton) transformCured(npc *game.NPC, curedID, ticks int) {
	if npc == nil {
		return
	}
	s.cureTokenSeq++
	token := s.cureTokenSeq
	s.cureTokens[npc] = token
	npc.SetNpcTransformationID(curedID)
	s.rt.p81Later(struct {
		npc   *game.NPC
		token int
	}{npc, token}, ticks, func() {
		if s.cureTokens[npc] == token && npc.ContentID() == curedID {
			npc.SetNpcTransformationID(-1)
			delete(s.cureTokens, npc)
		}
	})
}

func (s *shadesOfMortton) villagerReward(p *game.Player, permanent bool) {
	roll := rand.Float64()
	switch {
	case permanent && roll < 0.04:
		key := 3450 + rand.Intn(5)
		giveReward(p, key, 1)
		p.SendMessage("You've been given a bronze key.")
	case roll < 0.30 || (permanent && roll < 0.34):
		amount := 1 + rand.Intn(3)
		giveReward(p, somTarrominItem, amount)
		if amount == 1 {
			p.SendMessage("You've been given some tarromin.")
		} else {
			p.SendMessage("You've been given " + itoa(amount) + " tarromin.")
		}
	case roll < 0.50 || (permanent && roll < 0.59):
		oil := somOliveOil[rand.Intn(len(somOliveOil))]
		giveReward(p, oil, 1)
		p.SendMessage("You've been given some olive oil.")
	default:
		coins := 3 + rand.Intn(23)
		if permanent {
			coins = 20 + rand.Intn(41)
		}
		giveReward(p, somCoins, coins)
		p.SendMessage("You've been given " + itoa(coins) + " coins.")
	}
}

func (s *shadesOfMortton) serumOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	is207 := somDosesOf(somSerum207, event.ItemID) > 0
	is208 := somDosesOf(somSerum208, event.ItemID) > 0
	if !is207 && !is208 {
		return
	}
	curedVillager, isVillager := somVillagers[event.NpcID]
	isUlsquire := event.NpcID == somAfflictedUlsquire || event.NpcID == somUlsquire
	isRazmire := event.NpcID == somAfflictedRazmire || event.NpcID == somRazmire
	if !isVillager && !isUlsquire && !isRazmire {
		return
	}
	event.Handled = true
	if s.quest.GetStage(p) < somStageReadDiary {
		return
	}
	fresh := is208 || s.quest.GetStage(p) >= somStageMadeSerum
	if isVillager {
		s.drainDose(p, event.Slot, event.ItemID)
		s.transformCured(event.Target, curedVillager, 100)
		s.villagerReward(p, is208)
		return
	}
	if !fresh {
		p.SendMessage("The serum doesn't seem fresh. You should make your own.")
		s.drainDose(p, event.Slot, event.ItemID)
		curedID := somUlsquire
		if isRazmire {
			curedID = somRazmire
		}
		s.transformCured(event.Target, curedID, 30)
		return
	}
	s.drainDose(p, event.Slot, event.ItemID)
	curedID, metAttr, permAttr := somUlsquire, somMetUlsquireAttribute, somPermUlsquireAttr
	multiMask, permBit := 0b0011, 1<<5
	if isRazmire {
		curedID, metAttr, permAttr = somRazmire, somMetRazmireAttribute, somPermRazmireAttr
		multiMask, permBit = 0b1100, 1<<6
	}
	if is208 {
		p81SetFlag(p, permAttr, true)
		s.setMultiBits(p, multiMask|permBit)
		s.transformCured(event.Target, curedID, 1000)
		if !p81Flag(p, somPermGiftAttribute) {
			p81SetFlag(p, somPermGiftAttribute, true)
			coins := 180 + rand.Intn(41)
			giveReward(p, somCoins, coins)
			p.SendMessage("You've been given " + itoa(coins) + " coins.")
		}
	} else {
		if p.GetAttribute(metAttr) == nil {
			p.SetAttribute(metAttr, "cured")
		}
		s.setMultiBits(p, multiMask)
		s.transformCured(event.Target, curedID, 300)
	}
}

// ---- temple ----

func (s *shadesOfMortton) track(p *game.Player) {
	if p != nil && !p.IsBot {
		s.tracked[p] = true
	}
	s.startTempleTask()
}

func (s *shadesOfMortton) startTempleTask() {
	if s.taskStarted {
		return
	}
	s.taskStarted = true
	s.rt.p81Every("shades-of-mortton:temple", func() bool {
		s.templeTick()
		return true
	})
}

func (s *shadesOfMortton) templeTick() {
	s.templeTicks++
	for p := range s.tracked {
		if somInTemple(p) && s.quest.GetStage(p) >= somStageTemple {
			s.showHUD(p)
		} else {
			s.hideHUD(p)
		}
		if s.templeTicks%100 == 0 && s.sanctityOf(p) > 0 {
			s.setSanctity(p, s.sanctityOf(p)-10)
		}
	}
	if s.templeTicks%100 == 0 && s.templeTicks-s.lastBuildTick >= 100 &&
		s.templeRepaired > 0 {
		s.setTempleRepaired(s.templeRepaired - 1)
	}
}

func (s *shadesOfMortton) showHUD(p *game.Player) {
	if s.hudShown[p] {
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSubInterface(somHUDUID, somHUDInterface, 1)
		s.hudShown[p] = true
		s.syncTemple(p)
	}
}

func (s *shadesOfMortton) hideHUD(p *game.Player) {
	if !s.hudShown[p] {
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.CloseSubInterface(somHUDUID)
	}
	delete(s.hudShown, p)
}

func (s *shadesOfMortton) setTempleRepaired(value int) {
	s.templeRepaired = somClamp(value, 0, 100)
	for p := range s.tracked {
		s.syncTemple(p)
	}
	s.refreshWalls()
	s.refreshAltar()
}

func (s *shadesOfMortton) refreshWalls() {
	step := s.templeRepaired / 10
	if step == s.wallStep && s.templeRepaired != 0 {
		// still refresh on first call below via step change
	}
	s.wallStep = step
	om := s.api.GetObjectManager()
	if om == nil {
		return
	}
	for _, wall := range somTempleWalls {
		base := somBrokenWall
		if wall.corner {
			base = somBrokenCorner
		}
		loc := game.Location{X: wall.x, Y: wall.y, Z: 0}
		s.swapObject(om, game.NewGameObject(base+step, loc, 10, wall.rotation, nil))
	}
}

// swapObject replaces the type-10 loc on incoming's tile,
// or registers it when none stands there.
func (s *shadesOfMortton) swapObject(om plugins.ObjectManagerAPI, incoming *game.GameObject) {
	for _, existing := range append(om.ObjectsAt(incoming.Location()),
		om.MapObjectsAt(incoming.Location())...) {
		if existing != nil && existing.Type() == 10 {
			if existing.ID() != incoming.ID() {
				om.ReplaceInPlace(existing, incoming)
			}
			return
		}
	}
	om.Register(incoming, true)
}

func (s *shadesOfMortton) refreshAltar() {
	if s.templeRepaired >= 100 {
		s.altarRestored = true
	} else if s.templeRepaired < 50 {
		s.altarRestored = false
	}
	if !s.altarRestored || s.templeRepaired < 90 {
		s.altarLit = false
	}
	om := s.api.GetObjectManager()
	if om == nil {
		return
	}
	id := somBrokenAltar
	if s.altarLit {
		id = somFlamingAltar
	} else if s.altarRestored {
		id = somFireAltar
	}
	s.swapObject(om, game.NewGameObject(id, somAltarTile, 10, 0, nil))
}

func (s *shadesOfMortton) checkAltarUnlock(p *game.Player) {
	stage := s.quest.GetStage(p)
	if s.templeRepaired >= 100 && s.sanctityOf(p) >= 200 &&
		stage >= somStageRebuild && stage < somStageCanLight {
		s.quest.SetStage(p, somStageCanLight)
		p.SendMessage("You are now allowed to light the holy fire altar.")
	}
}

// ---- materials ----

func (s *shadesOfMortton) storageAmount(p *game.Player, itemID int) int {
	request := &construction.StorageAmountRequest{Player: p, ItemID: itemID}
	s.api.EmitCustomEvent("storage:amount", request)
	return request.Amount
}

func (s *shadesOfMortton) storageTake(p *game.Player, itemID, amount int) int {
	request := &construction.StorageTakeRequest{Player: p, ItemID: itemID, Amount: amount}
	s.api.EmitCustomEvent("storage:take", request)
	return request.Taken
}

func (s *shadesOfMortton) materialTotal(p *game.Player, itemID int) int {
	return p81Count(p, itemID) + s.storageAmount(p, itemID)
}

func (s *shadesOfMortton) takeMaterial(p *game.Player, itemID, amount int) {
	fromInv := p81Count(p, itemID)
	if fromInv > amount {
		fromInv = amount
	}
	if fromInv > 0 {
		p81Delete(p, itemID, fromInv)
	}
	if rest := amount - fromInv; rest > 0 {
		s.storageTake(p, itemID, rest)
	}
}

func (s *shadesOfMortton) topUpResources(p *game.Player) {
	for s.resourcesOf(p)+5 <= 100 {
		bricks := s.materialTotal(p, somLimestoneBrick)
		timber := s.materialTotal(p, somTimberBeam) + p81Count(p, somPlank)
		paste := s.materialTotal(p, somSwampPaste) / 5
		sets := bricks
		if timber < sets {
			sets = timber
		}
		if paste < sets {
			sets = paste
		}
		if sets <= 0 {
			return
		}
		s.takeMaterial(p, somLimestoneBrick, 1)
		switch {
		case p81Count(p, somTimberBeam) > 0:
			p81Delete(p, somTimberBeam, 1)
		case p81Count(p, somPlank) > 0:
			p81Delete(p, somPlank, 1)
		default:
			s.storageTake(p, somTimberBeam, 1)
		}
		s.takeMaterial(p, somSwampPaste, 5)
		s.setResources(p, s.resourcesOf(p)+5)
	}
}

// ---- repair ----

func somHammerBoost(p *game.Player) (int, bool) {
	switch {
	case p81Has(p, somFlamtaerHammer, 1):
		return 40, true
	case p81Has(p, somHammer, 1) || p81Has(p, somImcandoHammer, 1):
		return 0, true
	}
	return 0, false
}

func (s *shadesOfMortton) repairWall(p *game.Player, loc game.Location) {
	s.track(p)
	if s.quest.GetStage(p) < somStageTemple {
		p.SendMessage("You're not sure how you would go about fixing this.")
		return
	}
	if current, ok := s.repairing[p]; ok && current == loc && s.resourcesOf(p) > 0 {
		return
	}
	if _, ok := somHammerBoost(p); !ok {
		p.SendMessage("You need a hammer to repair this temple.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < 20 {
		p.SendMessage("You need a Crafting level of 20 to repair this temple.")
		return
	}
	s.topUpResources(p)
	if s.resourcesOf(p) < 1 {
		p.SendMessage(somRepairMaterialsMessage)
		return
	}
	if s.quest.GetStage(p) == somStageTemple {
		s.quest.SetStage(p, somStageRebuild)
	}
	s.showHUD(p)
	s.repairing[p] = loc
	s.repairAttempt(p, loc)
	tick := 0
	s.rt.p81Every(somRepairKey{p}, func() bool {
		if s.repairing[p] != loc {
			return false
		}
		tick++
		if tick%4 != 0 {
			return true
		}
		return s.repairAttempt(p, loc)
	})
}

func (s *shadesOfMortton) repairAttempt(p *game.Player, loc game.Location) bool {
	boost, hasHammer := somHammerBoost(p)
	if !hasHammer {
		p.SendMessage("You need a hammer to repair this temple.")
		delete(s.repairing, p)
		return false
	}
	if s.resourcesOf(p) < 1 {
		s.topUpResources(p)
	}
	if s.resourcesOf(p) < 1 {
		p.SendMessage("You have run out of building resources.")
		delete(s.repairing, p)
		return false
	}
	level := p.Skills().CurrentLevel(game.SkillCrafting)
	chance := 0.25 + float64(level+boost-20)/200
	if chance < 0.25 {
		chance = 0.25
	}
	if chance > 0.6 {
		chance = 0.6
	}
	if rand.Float64() >= chance {
		return true
	}
	s.setResources(p, s.resourcesOf(p)-1)
	s.lastBuildTick = s.templeTicks
	s.setTempleRepaired(s.templeRepaired + 1)
	p.Skills().AddExperiences(game.SkillCrafting, 76)
	gain := 30
	if s.wearingBracelet(p) {
		gain = 53 // round(30 * 1.75)
		s.degradeBracelet(p)
	}
	s.setSanctity(p, s.sanctityOf(p)+gain-10)
	s.checkAltarUnlock(p)
	s.rt.p81Later(struct {
		p    *game.Player
		tick int64
	}{p, s.templeTicks}, 4, func() {
		s.setSanctity(p, s.sanctityOf(p)+10)
		s.checkAltarUnlock(p)
	})
	return true
}

func (s *shadesOfMortton) wearingBracelet(p *game.Player) bool {
	eq := p.Equipment()
	return eq != nil && eq.ItemAt(game.HandsSlot).ID() == somFlamtaerBracelet
}

func (s *shadesOfMortton) degradeBracelet(p *game.Player) {
	charges := p81Attr(p, somBraceletAttribute)
	if charges <= 0 {
		charges = 80
	}
	charges--
	if charges > 0 {
		p.SetAttribute(somBraceletAttribute, charges)
		return
	}
	p.SetAttribute(somBraceletAttribute, 80)
	if eq := p.Equipment(); eq != nil {
		eq.Set(game.HandsSlot, game.Item{})
	}
	p.SendMessage("Your Flamtaer bracelet crumbles to dust.")
}

// ---- altar ----

func (s *shadesOfMortton) sanctifyGate(p *game.Player, item string) bool {
	if s.quest.GetStage(p) < somStageCanLight {
		p.SendMessage("You are not allowed to use this altar yet.")
		return false
	}
	if !s.altarLit {
		p.SendMessage("The fire altar needs to be lit before you can sanctify " + item + ".")
		return false
	}
	return true
}

// sanctifyOnce returns 1 made, 0 nothing, -1 sanctity.
func (s *shadesOfMortton) sanctifySerumOnce(p *game.Player) int {
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	for i, id := range somSerum207 {
		slot := inv.GetSlotForItemID(id)
		if slot < 0 {
			continue
		}
		doses := len(somSerum207) - i
		cost := doses * 50
		need := cost
		if need < 200 {
			need = 200
		}
		if s.sanctityOf(p) < need {
			return -1
		}
		inv.SetItem(slot, game.NewItem(somSerum208[i], 1))
		inv.RefreshItems()
		s.setSanctity(p, s.sanctityOf(p)-cost)
		p81SetFlag(p, somMadePermAttribute, true)
		s.setMultiBits(p, 1<<7)
		p.SendMessage("You sanctify the serum in the sacred flame.")
		return 1
	}
	return 0
}

func (s *shadesOfMortton) sanctifyOilOnce(p *game.Player) int {
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	for i, id := range somOliveOil {
		slot := inv.GetSlotForItemID(id)
		if slot < 0 {
			continue
		}
		doses := len(somOliveOil) - i
		cost := doses * 9
		need := cost
		if need < 100 {
			need = 100
		}
		if s.sanctityOf(p) < need {
			return -1
		}
		inv.SetItem(slot, game.NewItem(somSacredOil[i], 1))
		inv.RefreshItems()
		s.setSanctity(p, s.sanctityOf(p)-cost)
		p.SendMessage("You carefully sanctify the oil in the sacred flame.")
		if s.quest.GetStage(p) < somStageSacredOil {
			s.quest.SetStage(p, somStageSacredOil)
		}
		return 1
	}
	return 0
}

func (s *shadesOfMortton) sanctifyLoop(p *game.Player, item string) {
	s.track(p)
	if !s.sanctifyGate(p, item) {
		return
	}
	if s.sanctifying[p] {
		return
	}
	s.sanctifying[p] = true
	step := func() bool {
		if !s.altarLit {
			s.sanctifying[p] = false
			return false
		}
		made := 0
		if result := s.sanctifyOilOnce(p); result != 0 {
			if result < 0 {
				p.SendMessage("You don't have enough sanctity to do that.")
				s.sanctifying[p] = false
				return false
			}
			made++
		}
		if result := s.sanctifySerumOnce(p); result != 0 {
			if result < 0 {
				p.SendMessage("You don't have enough sanctity to do that.")
				s.sanctifying[p] = false
				return false
			}
			made++
		}
		if made == 0 {
			p.SendMessage("You have nothing to sanctify.")
			s.sanctifying[p] = false
			return false
		}
		return true
	}
	if !step() {
		return
	}
	tick := 0
	s.rt.p81Every(somSanctifyKey{p}, func() bool {
		if !s.sanctifying[p] {
			return false
		}
		tick++
		if tick%3 != 0 {
			return true
		}
		return step()
	})
}

func (s *shadesOfMortton) lightAltar(p *game.Player) {
	s.track(p)
	switch {
	case s.quest.GetStage(p) < somStageCanLight:
		p.SendMessage("You are not allowed to light this altar yet.")
	case !s.altarRestored:
		p.SendMessage("The temple needs to be repaired before the fire altar can be lit.")
	case !p81Has(p, somTinderbox, 1):
		p.SendMessage("You need a tinderbox to light the fire altar.")
	case s.altarLit:
		p.SendMessage("The fire altar is already lit.")
	default:
		s.altarLit = true
		s.refreshAltar()
		p.SendMessage("You light the temple fire.")
	}
}

func somIsWall(id int) bool {
	return (id >= 4068 && id <= 4078) || (id >= 4079 && id <= 4089)
}

func somIsAltar(id int) bool {
	return id == somFlamingAltar || id == somFireAltar || id == somBrokenAltar
}

func (s *shadesOfMortton) itemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case somIsWall(event.ObjectID):
		event.Handled = true
		s.repairWall(p, event.Location)
	case somIsAltar(event.ObjectID) && somDosesOf(somOliveOil, event.ItemID) > 0:
		event.Handled = true
		s.sanctifyLoop(p, "oil")
	case somIsAltar(event.ObjectID) && somDosesOf(somSerum207, event.ItemID) > 0:
		event.Handled = true
		s.sanctifyLoop(p, "serum")
	case somIsAltar(event.ObjectID) && event.ItemID == somTinderbox:
		event.Handled = true
		s.lightAltar(p)
	}
}

func (s *shadesOfMortton) objectClick(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case somIsWall(event.ObjectID):
		event.Handled = true
		s.repairWall(p, event.Location)
	case event.ObjectID == somFireAltar:
		event.Handled = true
		s.lightAltar(p)
	case event.ObjectID == somFlamingAltar:
		event.Handled = true
		s.sanctifyLoop(p, "oil")
	case event.ObjectID == somShelfObject:
		event.Handled = true
		s.searchShelf(p)
	case event.ObjectID == somSmashedTableObject:
		event.Handled = true
		s.searchTable(p)
	}
}

func (s *shadesOfMortton) searchShelf(p *game.Player) {
	switch {
	case p81Has(p, somDiaryItem, 1):
		p.SendMessage("You find nothing useful here.")
	case p81FreeSlots(p) < 1:
		p.SendMessage("There's a book on the shelf but you don't have room to take it.")
	default:
		giveReward(p, somDiaryItem, 1)
		p.SendMessage("You find an interesting looking book on the shelf.")
	}
}

func (s *shadesOfMortton) searchTable(p *game.Player) {
	switch {
	case p81Flag(p, somTableAttribute):
		p.SendMessage("You search the table but find nothing.")
	case p81FreeSlots(p) < 3:
		p.SendMessage("You search the table and find some herbs, but you don't have room to take them.")
	default:
		p81SetFlag(p, somTableAttribute, true)
		giveReward(p, somGrimyTarromin, 2)
		giveReward(p, somGrimyRoguesPurse, 1)
		p.SendMessage("You find a selection of herbs.")
	}
}

// ---- pyre seam (fail-closed: no minigame in Go) ----

func somPlayerOf(payload any) *game.Player {
	switch value := payload.(type) {
	case *game.Player:
		return value
	case map[string]any:
		player, _ := value["player"].(*game.Player)
		return player
	case interface{ Player() *game.Player }:
		return value.Player()
	}
	return nil
}

func (s *shadesOfMortton) onPyreLogs(payload any) {
	p := somPlayerOf(payload)
	if p == nil {
		return
	}
	if stage := s.quest.GetStage(p); stage >= somStagePyreLogs && stage < somStageLogsOnPyre {
		s.quest.SetStage(p, somStageLogsOnPyre)
	}
}

func (s *shadesOfMortton) onCremated(payload any) {
	p := somPlayerOf(payload)
	if p == nil {
		return
	}
	if stage := s.quest.GetStage(p); stage >= somStagePyreLogs && stage < somStageLitPyre {
		s.quest.SetStage(p, somStageLitPyre)
	}
}

// ---- journal / registration ----

func (s *shadesOfMortton) journal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= somStageComplete:
		return []string{
			"<str>I travelled to Mort'ton and found Herbi Flax's diary.</str>",
			"<str>I made serum 207 and used it to cure the afflicted.</str>",
			"<str>I killed five shades for Razmire and helped rebuild</str>",
			"<str>the temple of Flamtaer. I cremated a shade's remains,</str>",
			"<str>putting its spirit to rest.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= somStageLitPyre:
		return []string{"The shade's spirit was released.", "I should tell Ulsquire."}
	case stage >= somStageLogsOnPyre:
		return []string{
			"I need to put the shade remains on the funeral",
			"pyre and light it to put the shade to rest.",
		}
	case stage >= somStagePyreLogs:
		return []string{
			"Ulsquire says the pyre logs are connected to the",
			"shade remains. I can try to put a spirit to rest.",
		}
	case stage >= somStageSacredOil:
		return []string{
			"When all of the temple walls were rebuilt an altar",
			"appeared. I sanctified olive oil in the sacred flame.",
		}
	case stage >= somStageCanLight:
		return []string{
			"I helped rebuild the temple of Flamtaer.",
			"The holy fire altar can now be lit.",
		}
	case stage >= somStageRebuild:
		return []string{
			"I'm rebuilding the temple using limestone bricks,",
			"wooden planks and swamp paste.",
		}
	case stage >= somStageTemple:
		return []string{
			"Ulsquire is interested in 'Flaemtaer temple'.",
			"I should help him rebuild it.",
		}
	case stage >= somStageToUlsquire:
		return []string{
			"I showed Ulsquire the shade remains.",
			"A holy cremation with pyre logs should put the",
			"shades' spirits to rest.",
		}
	case stage >= somStageToRazmire:
		return []string{"I gave Razmire the shade remains.", "He said to show some to Ulsquire."}
	case stage >= somStageKilled1:
		kills := p81Attr(p, somKillsAttribute)
		if kills > 5 {
			kills = 5
		}
		lines := []string{"I have killed " + itoa(kills) + " of the five shades."}
		if s.remainingCount(p) < 5 {
			lines = append(lines, "I must collect the remains and bring them to Razmire.")
		} else {
			lines = append(lines, "I have five shade remains to bring to Razmire.")
		}
		return lines
	case stage >= somStageKillShades:
		return []string{
			"Razmire asked me to kill five shades and bring",
			"him their remains.",
		}
	case stage >= somStageMadeSerum:
		return []string{
			"I made serum 207 from tarromin, water and ashes",
			"using Herbi Flax's diary.",
			"I should use it on an afflicted local.",
		}
	case stage >= somStageReadDiary:
		return []string{
			"I found Herbi Flax's diary in Mort'ton.",
			"Tarromin, a vial of water and ashes make serum 207.",
		}
	default:
		return []string{
			"I can start this quest by exploring the town of",
			"<col=800000>Mort'ton</col>, accessible from the",
			"southern edge of <col=800000>Mort Myre</col>.",
		}
	}
}

func registerShadesOfMortton(rt *runtime, api *plugins.Api) *shadesOfMortton {
	s := &shadesOfMortton{
		rt: rt, api: api,
		hudShown: map[*game.Player]bool{}, tracked: map[*game.Player]bool{},
		cureTokens: map[*game.NPC]int{}, repairing: map[*game.Player]game.Location{},
		sanctifying: map[*game.Player]bool{}, serumLooping: map[*game.Player]bool{},
	}
	s.quest = rt.registerQuest(api, QuestDef{
		Key: "shades_of_mortton", Name: "Shades of Mort'ton",
		VarpID: somStageVarp, HasVarp: true,
		StartedValue: intPtr(somStageReadDiary), CompletionValue: intPtr(somStageComplete),
		QuestPoints: 3,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 2000},
			{SkillID: game.SkillHerblore, Amount: 2000},
		},
		OtherRewards: []string{"Access to the Shade Lair", "Access to Razmire's stores"},
		BuildJournal: s.journal,
	})
	for _, attr := range []string{
		somKillsAttribute, somResourcesAttribute, somMultiAttribute,
	} {
		api.PersistAttribute(attr, 0)
	}
	api.PersistAttribute(somBraceletAttribute, 80)
	for _, attr := range []string{
		somOliveOilAttribute, somTableAttribute, somPermUlsquireAttr,
		somPermRazmireAttr, somPermGiftAttribute, somMadePermAttribute,
	} {
		api.PersistAttribute(attr, false)
	}
	// Retired attributes kept registered so old saves load.
	api.PersistAttribute("shades-of-mortton:temple-repaired", 0)
	api.PersistAttribute("shades-of-mortton:temple-sanctity", 0)

	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("quest:shades-of-mort-ton:start", func(payload any) {
		if p := somPlayerOf(payload); p != nil {
			s.startHook(p)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", s.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", s.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("shades-of-mortton:pyre-logs", s.onPyreLogs)
	api.OnCustomEvent("shades-of-mortton:cremated", s.onCremated)

	api.OnNpcInteraction("Afflicted(Razmire)", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.afflictedRazmireTalk,
	})
	api.OnNpcInteraction("Razmire Keelgan", map[string]plugins.NpcInteractionHandler{
		"Trade-General-Store":  s.razmireTrade(1294),
		"Trade-Builders-Store": s.razmireTrade(1293),
	})
	api.OnItemActionNamed("Diary", map[string]plugins.ItemActionHandler{
		"Read": s.readDiary,
	}, nil)
	api.OnNpcDeath(s.onNpcDeath)
	api.OnItemOnItem(s.serumItemOnItem, nil)
	api.OnItemOnItem(s.pyreLogsItemOnItem, nil)
	api.OnItemOnNpc(s.serumOnNpc, nil)
	api.OnItemOnObject(s.itemOnObject, nil)
	api.OnObjectInteraction(s.objectClick)

	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil || event.Player.IsBot {
			return
		}
		p := event.Player
		delete(s.hudShown, p)
		p.SetAttribute(somSanctityAttribute, 0)
		if stage := s.quest.GetStage(p); stage > somStageComplete {
			s.quest.SetStage(p, somStageComplete)
		}
		s.track(p)
		s.syncTemple(p)
		s.syncMulti(p)
		rt.refreshQuestList(p, false)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		delete(s.hudShown, event.Player)
		delete(s.tracked, event.Player)
		delete(s.repairing, event.Player)
		delete(s.sanctifying, event.Player)
		delete(s.serumLooping, event.Player)
	})
	return s
}
