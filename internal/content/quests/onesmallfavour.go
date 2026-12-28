package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// One Small Favour (members), ported from
// OneSmallFavour.Quest.js (2,045 lines).
//
// Yanni Salika's red mahogany favour chains through twenty
// more: forester, Brian, Aggie, Johanhus, Fred, Seth,
// Horvik, the Apothecary, Tassie, Hammerspike, Sanfew,
// Bleemadge, Arhein, Farsight, Cromperty, Tindel, Rantz and
// Gnormadium, then back down the chain. Words come from the
// "One Small Favour" transcript page; this plugin supplies
// the variant selector, prose condition answers, hand-in
// actions, the Feldip landing lights, the weather-vane
// repair, the Slagilith summoning, the gang fight and the
// reward.
//
// Stages (varp 416, no varbit; varp 417 carries the light
// and vane bits through varbits): 1 Yanni, 2 forester, 3
// Brian, 4 Aggie, 5 Johanhus, 6 Fred, 7 Seth, 8 Horvik, 9
// Apothecary, 10 Hammerspike, 11 Sanfew, 12 Bleemadge, 13
// Arhein, 14 Seers, 15 sculpture message, 16 Cromperty, 17
// Tindel, 18 Rantz, 19 lights fixing, 20 lights told, 21
// mattress, 22 iron oxide, 23 scroll, 24 Slagilith, 25
// Petra freed, 26 vane, 27 vane fixed, 28 report, 29 Arhein
// done, 30 Bleemadge done, 31 Sanfew done, 32 gang fight,
// 33 gang defeated, 34 Tassie done, 35 salts, 36 medicine
// given, 37 cages, 38 Seth done, 39 Jimmy, 40 witness, 41
// axe, 42 mahogany, 285 complete.
//
// Rewards: 2 Quest points, two antique lamps (10,000 XP
// each in a skill over level 30) and a steel key ring.
//
// Gaps (upstream's, carried): Bleemadge and Gnormadium are
// spawned once per world on first login; Rantz's quest
// variants are driven by a Talk-to hook because his
// resolved id is not dialogue-indexed; gem cutting is
// Crafting's, so the 500-coin replacement gem only sells a
// lost gem; the pot ground spawn sits outside Tassie's
// pottery; brewing works on any range/oven/fire; Slagilith
// is per-player; lost vane parts are re-granted on search
// instead of the 1,000-coin recovery; the Seers' roof
// ladder/trapdoor link is supplied here; Petra is a
// transcript chathead, not spawned. Go-side: the gang
// attack uses the runtime NPC list seam and fails closed
// when it is not installed; ground-item sync fails closed
// without a ground-item manager.

const (
	osfPage      = "One Small Favour"
	osfStartHook = "quest:one-small-favour:start"
	osfReqMsg    = "You need to have completed Shilo Village and Rune Mysteries, with 36 Agility, 25 Crafting, 18 Herblore and 30 Smithing, before Yanni will ask this favour."

	osfVarp = 416

	osfStageStarted       = 1
	osfStageForester      = 2
	osfStageBrian         = 3
	osfStageAggie         = 4
	osfStageJohanhus      = 5
	osfStageFred          = 6
	osfStageSeth          = 7
	osfStageHorvik        = 8
	osfStageApothecary    = 9
	osfStageHammerspike   = 10
	osfStageSanfew        = 11
	osfStageBleemadge     = 12
	osfStageArhein        = 13
	osfStageSeers         = 14
	osfStageMessage       = 15
	osfStageCromperty     = 16
	osfStageTindel        = 17
	osfStageRantz         = 18
	osfStageLightsFixing  = 19
	osfStageLightsTold    = 20
	osfStageMattress      = 21
	osfStageIronOxide     = 22
	osfStageScroll        = 23
	osfStageSlagilith     = 24
	osfStagePetraFreed    = 25
	osfStageVane          = 26
	osfStageVaneFixed     = 27
	osfStageReport        = 28
	osfStageArheinDone    = 29
	osfStageBleemadgeDone = 30
	osfStageSanfewDone    = 31
	osfStageHammerFight   = 32
	osfStageHammerDone    = 33
	osfStageTassieDone    = 34
	osfStageSalts         = 35
	osfStageMedicineGiven = 36
	osfStageCages         = 37
	osfStageSethDone      = 38
	osfStageJimmy         = 39
	osfStageWitness       = 40
	osfStageAxe           = 41
	osfStageMahogany      = 42
	osfStageComplete      = 285

	osfAttrLightsSearched = "quest.one_small_favour.lights-searched"
	osfAttrLightsFixed    = "quest.one_small_favour.lights-fixed"
	osfAttrVaneSearched   = "quest.one_small_favour.vane-searched"
	osfAttrVaneLoosened   = "quest.one_small_favour.vane-loosened"
	osfAttrVaneTaken      = "quest.one_small_favour.vane-parts-taken"
	osfAttrVaneInstalled  = "quest.one_small_favour.vane-installed"
	osfAttrSlagilithDead  = "quest.one_small_favour.slagilith-killed"
	osfAttrGangKills      = "quest.one_small_favour.gang-kills"
	osfAttrGuthixLearned  = "one-small-favour:guthix-rest-learned"

	osfGuthixRecipeLine = "Ok, you need to heat some water up in a bowl, then pour it into an empty teacup. Add 1 harralander, 2 guam and 1 marrentill...it'll warm that poor fellow up a treat!"
	osfGuthixLockedMsg  = "You need to learn how to make Guthix rest from Sanfew during One Small Favour first."

	// NPCs.
	osfYanniNPC       = 5361
	osfShanksNPC      = 5364
	osfBrianNPC       = 2892
	osfFredNPC        = 732
	osfSethNPC        = 1351
	osfHorvikNPC      = 2882
	osfApothecaryNPC  = 5036
	osfTassieNPC      = 1352
	osfHammerspikeNPC = 1353
	osfSanfewNPC      = 5044
	osfArheinNPC      = 3200
	osfFarsightNPC    = 1357
	osfTindelNPC      = 1358
	osfPetraNPC       = 1360
	osfSlagilithNPC   = 1362

	// Items.
	osfBluntAxeItem    = 4415
	osfSharpAxeItem    = 4444
	osfMahoganyItem    = 4445
	osfTinctureItem    = 4416
	osfSaltsItem       = 4442
	osfAirtightPotItem = 4436
	osfGuthixRest4Item = 4417
	osfStodgyItem      = 4425
	osfComfyItem       = 4426
	osfIronOxideItem   = 4427
	osfScrollItem      = 4428
	osfBrokenDirItem   = 4429
	osfDirectionals    = 4430
	osfBrokenOrnItem   = 4431
	osfOrnamentItem    = 4432
	osfBrokenPillar    = 4433
	osfPillarItem      = 4434
	osfReportItem      = 4435
	osfUnfiredLidItem  = 4438
	osfPotLidItem      = 4440
	osfChickenCageItem = 4443
	osfKeyRingItem     = 4446
	osfLampItem        = 4447
	osfLampXP          = 10000
	osfLampMinLevel    = 30
	osfBowlHotItem     = 4456
	osfCupHotItem      = 4460
	osfEmptyCupItem    = 1980
	osfBowlWaterItem   = 1921
	osfPotItem         = 1931
	osfSoftClayItem    = 1761
	osfPigeonCageItem  = 424
	osfSteelBarItem    = 2353
	osfBronzeBarItem   = 2349
	osfIronBarItem     = 2351
	osfGuamItem        = 249
	osfMarrentillItem  = 251
	osfHarralanderItem = 255
	osfChiselItem      = 1755
	osfHammerItem      = 2347

	// Objects / varbits.
	osfSculptureObj    = 5808
	osfBrokenVaneObj   = 5809
	osfFixedVaneObj    = 5810
	osfVaneMultiObj    = 5811
	osfLandingLightObj = 5815
	osfRoofLadderObj   = 26118
	osfRoofTrapdoorObj = 26119

	osfVarbitAllLights  = 256
	osfVarbitFixedCount = 6241
	osfVarbitVaneFixed  = 258
)

var (
	osfForesterIDs   = map[int]bool{3954: true, 3955: true}
	osfAggieIDs      = map[int]bool{120: true, 121: true}
	osfJohanhusIDs   = map[int]bool{2535: true, 4330: true}
	osfGangIDs       = map[int]bool{1354: true, 1355: true, 1356: true}
	osfBleemadgeIDs  = map[int]bool{10459: true, 10461: true, 10462: true, 10463: true, 10464: true, 10465: true, 10466: true}
	osfCrompertyIDs  = map[int]bool{8480: true, 8481: true}
	osfGnormadiumIDs = map[int]bool{7516: true, 7517: true}
	osfRantzIDs      = map[int]bool{1470: true, 4855: true, 4856: true, 4857: true, 14793: true}
	osfGuthixDoses   = map[int]bool{4417: true, 4419: true, 4421: true, 4423: true}
	osfGuthixOrder   = []int{4417, 4419, 4421, 4423}
	osfCutGems       = map[int]bool{1607: true, 1609: true, 1613: true, 1611: true}
	osfPanelIDs      = map[int]bool{5820: true, 5821: true, 5822: true, 5823: true}
	osfVaneObjects   = map[int]bool{osfVaneMultiObj: true, osfBrokenVaneObj: true, osfFixedVaneObj: true}
	osfHotSources    = map[string]bool{
		"Cooking range": true, "Range": true, "Fire": true, "Oven": true,
		"Clay oven": true, "Small oven": true, "Large oven": true,
	}
	osfBarNames = map[int]string{
		osfBronzeBarItem: "a bronze bar",
		osfIronBarItem:   "an iron bar",
		osfSteelBarItem:  "a steel bar",
	}

	osfHammerspikeRoom = game.Location{X: 2965, Y: 9811, Z: 0}
	osfSculptureTile   = game.Location{X: 2621, Y: 9835, Z: 0}
	osfSlagilithTile   = game.Location{X: 2617, Y: 9835, Z: 0}
	osfRoofLadderTile  = game.Location{X: 2715, Y: 3472, Z: 1}
	osfRoofTrapTile    = game.Location{X: 2715, Y: 3472, Z: 3}
	osfRoofTile        = game.Location{X: 2714, Y: 3472, Z: 3}
	osfRoofExitTile    = game.Location{X: 2715, Y: 3471, Z: 1}
	osfTassiePotTile   = game.Location{X: 3086, Y: 3408, Z: 0}
	osfPigeonTiles     = []game.Location{
		{X: 2615, Y: 3321, Z: 0}, {X: 2616, Y: 3321, Z: 0},
		{X: 2617, Y: 3321, Z: 0}, {X: 2618, Y: 3321, Z: 0},
		{X: 2619, Y: 3321, Z: 0},
	}
)

func osfQuestNPC(id int) bool {
	switch id {
	case osfYanniNPC, osfShanksNPC, osfBrianNPC, osfFredNPC, osfSethNPC,
		osfHorvikNPC, osfApothecaryNPC, osfTassieNPC, osfHammerspikeNPC,
		osfSanfewNPC, osfArheinNPC, osfFarsightNPC, osfTindelNPC, osfPetraNPC:
		return true
	}
	return osfForesterIDs[id] || osfAggieIDs[id] || osfJohanhusIDs[id] ||
		osfGangIDs[id] || osfBleemadgeIDs[id] || osfCrompertyIDs[id] ||
		osfGnormadiumIDs[id] || osfRantzIDs[id]
}

type osfLight struct {
	x, y        int
	gem         string
	uncut, cut  int
	takenVarbit int
	fixedVarbit int
}

var osfLights = []osfLight{
	{2545, 2969, "sapphire", 1623, 1607, 6228, 6240},
	{2545, 2974, "sapphire", 1623, 1607, 6232, 6236},
	{2548, 2969, "opal", 1625, 1609, 6227, 6235},
	{2548, 2974, "opal", 1625, 1609, 6231, 6239},
	{2551, 2969, "red topaz", 1629, 1613, 6226, 6234},
	{2551, 2974, "red topaz", 1629, 1613, 6230, 6238},
	{2554, 2969, "jade", 1627, 1611, 6225, 6233},
	{2554, 2974, "jade", 1627, 1611, 6229, 6237},
}

var (
	osfGemFound = map[string]string{
		"sapphire":  "You find an uncut sapphire in the landing light.",
		"opal":      "You find an uncut opal in the landing light.",
		"red topaz": "You find an uncut red topaz in the landing light.",
		"jade":      "You find an uncut jade in the landing light.",
	}
	osfGemPlaced = map[string]string{
		"sapphire":  "You place the sapphire in the landing light. It seems to look right.",
		"opal":      "You place the opal in the landing light. It seems to look right.",
		"red topaz": "You place the red topaz in the landing light. It seems to look right.",
		"jade":      "You place the jade in the landing light. It seems to look right.",
	}
	osfLightCounts = []string{
		"You've fixed one landing light so far...",
		"You've fixed 2 landing lights so far...",
		"You've fixed 3 landing lights so far...",
		"You've fixed 4 landing lights so far...",
		"You've fixed 5 landing lights so far...",
		"You've fixed 6 landing lights so far...",
		"You've fixed 7 landing lights so far...",
		"You've fixed all the landing lights!",
	}
)

type osfVanePart struct {
	name  string
	fixed int
	bar   int
	bit   int
}

var (
	osfVaneParts = map[int]osfVanePart{
		osfBrokenDirItem: {"directionals", osfDirectionals, osfIronBarItem, 2},
		osfBrokenOrnItem: {"ornament", osfOrnamentItem, osfBronzeBarItem, 1},
		osfBrokenPillar:  {"pillar", osfPillarItem, osfSteelBarItem, 4},
	}
	osfVaneInstall = map[int]osfVanePart{
		osfDirectionals: {"directionals", osfDirectionals, 0, 2},
		osfOrnamentItem: {"ornament", osfOrnamentItem, 0, 1},
		osfPillarItem:   {"pillar", osfPillarItem, 0, 4},
	}
	osfVaneOrder = []int{osfBrokenDirItem, osfBrokenOrnItem, osfBrokenPillar}
)

const osfVaneAllBits = 7

type oneSmallFavour struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu           sync.Mutex
	blocked      map[*game.Player]bool
	pendingVane  map[*game.Player]string
	pendingLamp  map[*game.Player]int
	slagilith    map[*game.Player]*game.NPC
	worldSpawned bool
}

func (o *oneSmallFavour) stage(p *game.Player) int { return o.quest.GetStage(p) }

func (o *oneSmallFavour) setStage(p *game.Player, value int) {
	if o.stage(p) != value {
		o.quest.SetStage(p, value)
	}
}

func (o *oneSmallFavour) advance(p *game.Player, value int) {
	if o.stage(p) < value {
		o.setStage(p, value)
	}
}

func osfBoolAttr(p *game.Player, attr string) bool {
	if p == nil {
		return false
	}
	switch value := p.GetAttribute(attr).(type) {
	case bool:
		return value
	case int:
		return value != 0
	case int64:
		return value != 0
	case float64:
		return value != 0
	}
	return false
}

func (o *oneSmallFavour) play(p *game.Player, npcID int, variant string) bool {
	if variant == "" {
		return false
	}
	o.rt.startTranscript(p, npcID, osfPage, variant, nil)
	return true
}

func (o *oneSmallFavour) meetsRequirements(p *game.Player) bool {
	return k132aQuestComplete(o.rt, p, "shilo_village") &&
		k132aQuestComplete(o.rt, p, "rune_mysteries") &&
		p.Skills().MaxLevel(game.SkillAgility) >= 36 &&
		p.Skills().MaxLevel(game.SkillCrafting) >= 25 &&
		p.Skills().MaxLevel(game.SkillHerblore) >= 18 &&
		p.Skills().MaxLevel(game.SkillSmithing) >= 30
}

func (o *oneSmallFavour) knowsGuthixRest(p *game.Player) bool {
	return osfBoolAttr(p, osfAttrGuthixLearned) || o.stage(p) >= osfStageBleemadge
}

func osfHasGuthixRest(p *game.Player) bool {
	for _, id := range osfGuthixOrder {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func osfDeleteGuthixRest(p *game.Player) {
	for _, id := range osfGuthixOrder {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			return
		}
	}
}

func (o *oneSmallFavour) gangKills(p *game.Player) int {
	return p81Attr(p, osfAttrGangKills)
}

// ---- landing lights ----

func (o *oneSmallFavour) lightsSearched(p *game.Player) int {
	return p81Attr(p, osfAttrLightsSearched)
}

func (o *oneSmallFavour) lightsFixed(p *game.Player) int {
	return p81Attr(p, osfAttrLightsFixed)
}

func (o *oneSmallFavour) sendLightVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	searched, fixed := o.lightsSearched(p), o.lightsFixed(p)
	for index, light := range osfLights {
		sender.SendVarbit(light.takenVarbit, (searched>>index)&1)
		sender.SendVarbit(light.fixedVarbit, (fixed>>index)&1)
	}
	sender.SendVarbit(osfVarbitFixedCount, fixed)
	all := 0
	if fixed == 0xff {
		all = 1
	}
	sender.SendVarbit(osfVarbitAllLights, all)
}

func (o *oneSmallFavour) sendVaneVarbit(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		value := 0
		if o.stage(p) >= osfStageVaneFixed {
			value = 1
		}
		sender.SendVarbit(osfVarbitVaneFixed, value)
	}
}

func (o *oneSmallFavour) syncVarbits(p *game.Player) {
	o.sendLightVarbits(p)
	o.sendVaneVarbit(p)
}

func osfLightAt(location game.Location) (osfLight, int, bool) {
	for index, light := range osfLights {
		if location.X == light.x && location.Y == light.y {
			return light, index, true
		}
	}
	return osfLight{}, 0, false
}

func (o *oneSmallFavour) searchLandingLight(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if o.stage(p) != osfStageLightsFixing {
		return false
	}
	light, index, ok := osfLightAt(event.Location)
	if !ok {
		return false
	}
	event.Handled = true
	bit := 1 << index
	if o.lightsFixed(p)&bit != 0 {
		return true
	}
	if o.lightsSearched(p)&bit == 0 {
		p81Give(p, light.uncut, 1)
		p.SendMessage(osfGemFound[light.gem])
		p.SetAttribute(osfAttrLightsSearched, o.lightsSearched(p)|bit)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(light.takenVarbit, 1)
		}
		return true
	}
	if !p81Has(p, light.uncut, 1) && !p81Has(p, light.cut, 1) {
		p81Give(p, light.uncut, 1)
		p.SendMessage(osfGemFound[light.gem])
	}
	return true
}

func (o *oneSmallFavour) placeLightGem(p *game.Player, light osfLight, index int) {
	if o.stage(p) != osfStageLightsFixing || !p81Has(p, light.cut, 1) {
		return
	}
	p81Delete(p, light.cut, 1)
	next := o.lightsFixed(p) | (1 << index)
	p.SetAttribute(osfAttrLightsFixed, next)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(light.fixedVarbit, 1)
	}
	p.SendMessage(osfGemPlaced[light.gem])
	count := 0
	for i := range osfLights {
		if next&(1<<i) != 0 {
			count++
		}
	}
	p.SendMessage(osfLightCounts[count-1])
	if count == len(osfLights) {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(osfVarbitFixedCount, 0xff)
			sender.SendVarbit(osfVarbitAllLights, 1)
		}
	}
}

// ---- weather vane ----

func (o *oneSmallFavour) installedBits(p *game.Player) int {
	return p81Attr(p, osfAttrVaneInstalled)
}

func (o *oneSmallFavour) grantVaneParts(p *game.Player) {
	for _, brokenID := range osfVaneOrder {
		part := osfVaneParts[brokenID]
		if !p81Has(p, brokenID, 1) && !p81Has(p, part.fixed, 1) {
			p81Give(p, brokenID, 1)
		}
	}
	p.SetAttribute(osfAttrVaneTaken, osfVaneAllBits)
}

func (o *oneSmallFavour) vanePartMissing(p *game.Player) bool {
	for _, brokenID := range osfVaneOrder {
		part := osfVaneParts[brokenID]
		if o.installedBits(p)&part.bit == 0 &&
			!p81Has(p, brokenID, 1) && !p81Has(p, part.fixed, 1) {
			return true
		}
	}
	return false
}

func (o *oneSmallFavour) searchVane(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	event.Handled = true
	if o.stage(p) < osfStageVane {
		return true
	}
	switch {
	case !osfBoolAttr(p, osfAttrVaneSearched):
		p.SetAttribute(osfAttrVaneSearched, true)
		o.play(p, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-searching")
	case !osfBoolAttr(p, osfAttrVaneLoosened):
		o.play(p, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-searching")
	case p81Attr(p, osfAttrVaneTaken) != osfVaneAllBits || o.vanePartMissing(p):
		o.play(p, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-searching-after-loosening-its-parts")
	default:
		o.play(p, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-searching-after-retrieving-its-parts")
	}
	return true
}

func (o *oneSmallFavour) lookVane(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || o.stage(event.Player) < osfStageVane {
		return false
	}
	event.Handled = true
	o.play(event.Player, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-looking")
	return true
}

func (o *oneSmallFavour) climbRoofLadder(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if o.resolvedObjectID(event) != osfRoofLadderObj || event.Location != osfRoofLadderTile {
		return false
	}
	event.Handled = true
	p81Move(event.Player, osfRoofTile)
	return true
}

func (o *oneSmallFavour) descendRoofTrapdoor(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if o.resolvedObjectID(event) != osfRoofTrapdoorObj || event.Location != osfRoofTrapTile {
		return false
	}
	event.Handled = true
	p81Move(event.Player, osfRoofExitTile)
	return true
}

func (o *oneSmallFavour) resolvedObjectID(event *plugins.ObjectInteractionEvent) int {
	if event.Definition != nil {
		return event.Definition.ID()
	}
	if definition := o.api.ObjectDefinition(event.ObjectID, event.Player); definition != nil {
		return definition.ID()
	}
	return event.ObjectID
}

// ---- variant selection ----

func (o *oneSmallFavour) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	variant := o.variantFor(ctx.Player, ctx.NpcID)
	if variant == "" {
		return nil
	}
	return p81Variant(osfPage, variant)
}

func (o *oneSmallFavour) variantFor(p *game.Player, npcID int) string {
	stage := o.stage(p)
	switch {
	case npcID == osfYanniNPC:
		switch {
		case stage == 0:
			return "starting-up-speaking-to-yanni-salika"
		case stage < osfStageComplete:
			if stage == osfStageMahogany && p81Has(p, osfMahoganyItem, 1) {
				return "finishing-up-returning-to-yanni-salika-with-the-red-mahogany"
			}
			return "starting-up-speaking-to-yanni-salika-returning-to-yanni-without-completing-the-favour"
		}
	case osfForesterIDs[npcID]:
		switch {
		case stage == 0:
			return ""
		case stage == osfStageStarted:
			return "the-various-favours-are-asked-asking-jungle-forester-for-red-mahogany"
		case stage >= osfStageMahogany:
			if !p81Has(p, osfMahoganyItem, 1) {
				return "heading-back-to-complete-the-favours-jungle-forester-losing-the-red-mahogany-logs"
			}
			return ""
		case p81Has(p, osfSharpAxeItem, 1):
			return "heading-back-to-complete-the-favours-jungle-forester-with-the-sharpened-axe"
		case !p81Has(p, osfBluntAxeItem, 1):
			return "the-various-favours-are-asked-asking-jungle-forester-for-red-mahogany-returning-to-the-jungle-forester-after-losing-the-blunt-axe"
		}
		return "the-various-favours-are-asked-asking-jungle-forester-for-red-mahogany-returning-to-the-jungle-forester-without-completing-the-favour"
	case npcID == osfShanksNPC:
		switch {
		case stage == osfStageForester:
			return "the-various-favours-are-asked-asking-captain-shanks-for-axe-sharpening"
		case stage > osfStageForester && stage < osfStageComplete:
			return "the-various-favours-are-asked-asking-captain-shanks-for-axe-sharpening-talking-to-captain-shanks-again"
		}
	case npcID == osfBrianNPC:
		switch {
		case stage == osfStageForester:
			return "the-various-favours-are-asked-asking-brian-to-sharpen-the-axe"
		case stage >= osfStageBrian && stage < osfStageWitness:
			return "the-various-favours-are-asked-asking-brian-to-sharpen-the-axe-returning-to-brian-without-completing-the-favour"
		case stage >= osfStageWitness && stage < osfStageAxe:
			return "heading-back-to-complete-the-favours-brian-before-getting-the-axe"
		case stage >= osfStageAxe && stage < osfStageComplete:
			if p81Has(p, osfSharpAxeItem, 1) {
				return "heading-back-to-complete-the-favours-brian-with-the-axe"
			}
			return "heading-back-to-complete-the-favours-brian-without-the-axe"
		}
	case osfAggieIDs[npcID]:
		switch stage {
		case osfStageBrian:
			return "the-various-favours-are-asked-asking-aggie-to-be-a-character-witness"
		case osfStageJimmy:
			return "heading-back-to-complete-the-favours-aggie"
		}
	case osfJohanhusIDs[npcID]:
		switch {
		case stage == osfStageAggie:
			return "the-various-favours-are-asked-asking-johanhus-about-jimmy-s-release"
		case stage == osfStageSethDone:
			return "heading-back-to-complete-the-favours-johanhus"
		case stage >= osfStageJohanhus && stage < osfStageSethDone:
			return "the-various-favours-are-asked-asking-johanhus-about-jimmy-s-release-returning-to-johanhus-without-completing-the-favour"
		}
	case npcID == osfFredNPC:
		if stage == osfStageJohanhus {
			return "the-various-favours-are-asked-asking-fred-for-chickens"
		}
	case npcID == osfSethNPC:
		switch {
		case stage == osfStageFred:
			return "the-various-favours-are-asked-asking-seth-groats-for-chickens"
		case stage == osfStageSeth:
			return "the-various-favours-are-asked-asking-seth-groats-for-chickens-talking-to-him-again-before-talking-to-horvik"
		case stage >= osfStageHorvik && stage < osfStageCages:
			return "the-various-favours-are-asked-asking-seth-groats-for-chickens-after-accepting-a-new-favour-from-horvik"
		case stage >= osfStageCages && stage < osfStageSethDone:
			if p81Has(p, osfChickenCageItem, 5) {
				return "heading-back-to-complete-the-favours-seth-with-all-chicken-cages"
			}
			return "heading-back-to-complete-the-favours-seth-without-all-the-chicken-cages"
		case stage >= osfStageSethDone && stage < osfStageComplete:
			return "heading-back-to-complete-the-favours-seth-after-delivering-the-cages-before-rescuing-jimmy"
		}
	case npcID == osfHorvikNPC:
		return o.horvikVariant(p, stage)
	case npcID == osfApothecaryNPC:
		switch {
		case stage == osfStageHorvik:
			return "the-various-favours-are-asked-asking-the-apothecary-for-medicine"
		case stage >= osfStageApothecary && stage < osfStageSalts:
			if p81Has(p, osfAirtightPotItem, 1) {
				return "heading-back-to-complete-the-favours-apothecary-with-an-airtight-pot"
			}
			return "the-various-favours-are-asked-asking-the-apothecary-for-medicine-returning-to-the-apothecary-without-the-airtight-pot"
		case stage == osfStageSalts:
			if p81Has(p, osfSaltsItem, 1) {
				return "heading-back-to-complete-the-favours-apothecary-with-breathing-salts"
			}
			return "heading-back-to-complete-the-favours-apothecary-without-breathing-salts"
		}
	case npcID == osfTassieNPC:
		switch {
		case stage == osfStageApothecary:
			return "the-various-favours-are-asked-tassie-s-request"
		case stage >= osfStageHammerspike && stage < osfStageHammerDone:
			return "the-various-favours-are-asked-tassie-s-request-returning-to-tassie-without-completing-the-favour"
		case stage >= osfStageHammerDone && stage < osfStageMedicineGiven:
			if stage == osfStageHammerDone {
				return "heading-back-to-complete-the-favours-tassie"
			}
			if !p81Has(p, osfUnfiredLidItem, 1) && !p81Has(p, osfPotLidItem, 1) &&
				!p81Has(p, osfAirtightPotItem, 1) {
				return "heading-back-to-complete-the-favours-tassie"
			}
		}
	case npcID == osfHammerspikeNPC:
		switch {
		case stage == osfStageHammerspike:
			return "the-various-favours-are-asked-dealing-with-hammerspike-talking-to-hammerspike"
		case stage == osfStageSanfew:
			return "the-various-favours-are-asked-dealing-with-hammerspike-returning-to-hammerspike-without-completing-the-favour"
		case stage == osfStageSanfewDone:
			return "heading-back-to-complete-the-favours-hammerspike-reporting-to-hammerspike"
		case stage == osfStageHammerFight:
			if o.gangKills(p) >= 3 {
				o.setStage(p, osfStageHammerDone)
				return "heading-back-to-complete-the-favours-hammerspike-after-defeating-his-men"
			}
			return "heading-back-to-complete-the-favours-hammerspike-reporting-to-hammerspike"
		case stage >= osfStageHammerDone && stage < osfStageComplete:
			return "heading-back-to-complete-the-favours-hammerspike-after-defeating-his-men"
		}
	case osfGangIDs[npcID]:
		if stage >= osfStageHammerspike && stage <= osfStageHammerDone {
			return "the-various-favours-are-asked-dealing-with-hammerspike-talking-to-hammerspike-s-gang-members"
		}
	case npcID == osfSanfewNPC:
		switch stage {
		case osfStageHammerspike:
			return "the-various-favours-are-asked-asking-sanfew-to-take-hammerspike-as-an-initiate-returning-to-sanfew-without-completing-the-favour"
		case osfStageSanfew:
			return "the-various-favours-are-asked-asking-sanfew-to-take-hammerspike-as-an-initiate"
		case osfStageBleemadgeDone:
			return "heading-back-to-complete-the-favours-sanfew"
		}
	case osfBleemadgeIDs[npcID]:
		switch {
		case stage == osfStageSanfew:
			if !o.knowsGuthixRest(p) {
				return ""
			}
			if osfHasGuthixRest(p) {
				return "the-various-favours-are-asked-giving-bleemadge-the-tea-and-talking-about-sanfew-s-favour"
			}
			return "the-various-favours-are-asked-talking-to-bleemadge-without-guthix-s-rest"
		case stage == osfStageBleemadge:
			return "the-various-favours-are-asked-giving-bleemadge-the-tea-and-talking-about-sanfew-s-favour-returning-to-bleemadge-without-completing-the-favour"
		case stage >= osfStageArheinDone && stage < osfStageComplete:
			return "heading-back-to-complete-the-favours-bleemadge"
		}
	case npcID == osfArheinNPC:
		switch stage {
		case osfStageBleemadge, osfStageArhein:
			return "the-various-favours-are-asked-talking-t-r-a-s-h-to-arhein"
		case osfStageReport:
			return "heading-back-to-complete-the-favours-arheim-with-the-weather-report"
		case osfStageArheinDone:
			return "heading-back-to-complete-the-favours-arheim-after-submitting-the-weather-report"
		}
	case npcID == osfFarsightNPC:
		switch {
		case stage == osfStageArhein:
			return "the-various-favours-are-asked-asking-farsight-for-a-forecast"
		case stage >= osfStageSeers && stage <= osfStageSlagilith:
			return "the-various-favours-are-asked-asking-farsight-for-a-forecast-talking-to-phantuwti-fanstuwi-farsight-again"
		case stage == osfStagePetraFreed:
			return "heading-back-to-complete-the-favours-farsight-before-fixing-the-weather-vane"
		case stage == osfStageVane:
			return "heading-back-to-complete-the-favours-farsight-after-freeing-petra"
		case stage == osfStageVaneFixed:
			return "heading-back-to-complete-the-favours-farsight-after-repairing-the-weather-vane"
		case stage >= osfStageReport && stage < osfStageComplete:
			if p81Has(p, osfReportItem, 1) {
				return "heading-back-to-complete-the-favours-farsight-with-the-weather-report"
			}
			return "heading-back-to-complete-the-favours-farsight-after-losing-the-weather-report"
		}
	case osfCrompertyIDs[npcID]:
		switch stage {
		case osfStageMessage:
			return "the-various-favours-are-asked-asking-wizard-cromperty-for-a-spell"
		case osfStageCromperty:
			return "the-various-favours-are-asked-asking-wizard-cromperty-for-a-spell-returning-to-wizard-cromperty-without-completing-the-favour"
		case osfStageIronOxide:
			return "heading-back-to-complete-the-favours-wizard-cromperty-with-the-iron-oxide"
		case osfStageScroll:
			if p81Has(p, osfScrollItem, 1) {
				return "heading-back-to-complete-the-favours-wizard-cromperty-with-the-animate-rock-scroll"
			}
			return "heading-back-to-complete-the-favours-wizard-cromperty-after-losing-the-animate-rock-scroll"
		}
	case npcID == osfTindelNPC:
		switch stage {
		case osfStageCromperty:
			return "the-various-favours-are-asked-asking-tindel-marchant-for-iron-oxide"
		case osfStageTindel:
			if p81Has(p, osfStodgyItem, 1) {
				return "the-various-favours-are-asked-asking-tindel-marchant-for-iron-oxide-returning-to-tindel-marchant-without-completing-the-favour"
			}
			return "the-various-favours-are-asked-asking-tindel-marchant-for-iron-oxide-returning-to-tindel-marchant-after-losing-the-mattress"
		case osfStageMattress:
			return "heading-back-to-complete-the-favours-tindel-with-the-feathered-mattress"
		case osfStageIronOxide:
			if p81Has(p, osfIronOxideItem, 1) {
				return "heading-back-to-complete-the-favours-tindel-with-the-iron-oxide"
			}
			return "heading-back-to-complete-the-favours-tindel-after-losing-the-iron-oxide"
		}
	case osfGnormadiumIDs[npcID]:
		switch {
		case stage == osfStageRantz:
			return "the-various-favours-are-asked-helping-gnormadium-with-the-gnome-glider"
		case stage == osfStageLightsFixing:
			if o.lightsFixed(p) == 0xff {
				return "the-various-favours-are-asked-helping-gnormadium-with-the-gnome-glider-after-fixing-the-lights"
			}
			if !p81Has(p, osfChiselItem, 1) {
				return "the-various-favours-are-asked-helping-gnormadium-with-the-gnome-glider-obtaining-a-chisel"
			}
			return "the-various-favours-are-asked-helping-gnormadium-with-the-gnome-glider-before-repairing-the-lights"
		case stage >= osfStageLightsTold && stage < osfStageComplete:
			return "the-various-favours-are-asked-helping-gnormadium-with-the-gnome-glider-talking-to-gnormadium-again"
		}
	}
	return ""
}

func (o *oneSmallFavour) horvikVariant(p *game.Player, stage int) string {
	switch {
	case stage == osfStageSeth:
		return "the-various-favours-are-asked-asking-horvik-about-chicken-cages"
	case stage >= osfStageHorvik && stage < osfStageSalts:
		return "the-various-favours-are-asked-asking-horvik-about-chicken-cages-returning-to-horvik-without-medicine"
	case stage == osfStageSalts:
		// The upstream transcript slugs spell Horvik "horkiv".
		switch {
		case p81Has(p, osfTinctureItem, 1) && p81Has(p, osfSaltsItem, 1):
			return "heading-back-to-complete-the-favours-horkiv-giving-the-items-to-horkiv-with-the-tincture-and-breathing-salts"
		case p81Has(p, osfTinctureItem, 1):
			return "heading-back-to-complete-the-favours-horkiv-giving-the-items-to-horkiv-with-only-the-herbal-tincture"
		case p81Has(p, osfSaltsItem, 1):
			return "heading-back-to-complete-the-favours-horkiv-giving-the-items-to-horkiv-with-only-breathing-salts"
		}
		return "the-various-favours-are-asked-asking-horvik-about-chicken-cages-returning-to-horvik-without-medicine"
	case stage == osfStageMedicineGiven:
		switch {
		case p81Has(p, osfPigeonCageItem, 5):
			return "heading-back-to-complete-the-favours-horkiv-getting-the-chicken-cages-with-enough-pigeon-cages"
		case p81Has(p, osfPigeonCageItem, 1):
			return "heading-back-to-complete-the-favours-horkiv-getting-the-chicken-cages-without-enough-pigeon-cages"
		}
		return "heading-back-to-complete-the-favours-horkiv-getting-the-chicken-cages-without-any-pigeon-cages"
	case stage == osfStageCages && !p81Has(p, osfChickenCageItem, 5):
		return "heading-back-to-complete-the-favours-horkiv-getting-the-chicken-cages-without-some-of-the-chicken-cages"
	}
	return ""
}

func (o *oneSmallFavour) talkRantz(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !osfRantzIDs[event.NpcID] {
		return false
	}
	p, stage := event.Player, o.stage(event.Player)
	var variant string
	switch stage {
	case osfStageTindel:
		variant = "the-various-favours-are-asked-asking-rantz-the-ogre-for-a-mattress"
	case osfStageRantz:
		variant = "the-various-favours-are-asked-asking-rantz-the-ogre-for-a-mattress-returning-to-rantz-without-completing-the-favour"
	case osfStageLightsTold:
		variant = "heading-back-to-complete-the-favours-rantz-after-helping-with-the-gnome-glider"
	case osfStageMattress:
		if p81Has(p, osfComfyItem, 1) {
			variant = "heading-back-to-complete-the-favours-rantz-with-the-comfy-mattress"
		} else {
			variant = "heading-back-to-complete-the-favours-rantz-after-losing-the-comfy-mattress"
		}
	}
	if variant == "" {
		return false
	}
	event.Handled = true
	return o.play(p, event.NpcID, variant)
}

// ---- prose conditions ----

func (o *oneSmallFavour) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if !osfQuestNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	coins := func(amount int) bool { return p81Has(p, coinsItemID, amount) }
	switch event.StepID {
	case "6nSqlH":
		return p81Answer(p.Skills().CombatLevel() < 45)
	case "b6-Anp":
		return p81Answer(!p81Has(p, osfBluntAxeItem, 1))
	case "-e5oRH":
		return p81Answer(!p81Has(p, osfSteelBarItem, 3))
	case "mqzK4R":
		return p81Answer(p81Has(p, osfSteelBarItem, 3))
	case "ICVUtB":
		if !p81Has(p, osfTinctureItem, 1) &&
			o.stage(p) >= osfStageApothecary && o.stage(p) < osfStageSalts {
			p81Give(p, osfTinctureItem, 1)
			return p81Answer(true)
		}
		return p81Answer(false)
	case "q6QSGi":
		return p81Answer(!coins(10))
	case "ikhDn6":
		return p81Answer(coins(10))
	case "88K3dn":
		return p81Answer(!coins(500))
	case "a5al5_":
		return p81Answer(coins(500))
	case "sxngz5", "mdWr29":
		return p81Answer(!p81Has(p, osfStodgyItem, 1))
	case "J4DYx2", "ZP9lkf":
		return p81Answer(p81Has(p, osfStodgyItem, 1))
	case "dMyGSb", "eJqjrp", "kykUbG", "Eeseq9":
		return p81Answer(!coins(200))
	case "nHmTio", "psbw4U", "wWGutE", "o-UH8V":
		return p81Answer(coins(200))
	case "yXCvko", "_qMM3G":
		return p81Answer(!coins(100))
	case "gfEKIx":
		return p81Answer(coins(100))
	case "fJ6la5":
		return p81Answer(!p.Location().IsWithinDistance(osfSculptureTile, 8))
	case "uqtVzz":
		return p81Answer(p.Location().IsWithinDistance(osfSculptureTile, 8))
	case "VDA6gD":
		if p81FreeSlots(p) < 3 {
			return p81Answer(false)
		}
		o.grantVaneParts(p)
		return p81Answer(true)
	case "qb1gKa":
		return p81Answer(p81FreeSlots(p) < 3)
	case "pCOOeX":
		return p81Answer(o.pendingVanePart(p) == "ornament")
	case "W2jBPO":
		return p81Answer(o.pendingVanePart(p) == "directionals")
	case "rSHT3a":
		return p81Answer(o.pendingVanePart(p) == "pillar")
	case "-WkeEZ":
		return p81Answer(o.pendingVanePart(p) == "ornament" && o.installedBits(p) != osfVaneAllBits)
	case "oVMhAI":
		return p81Answer(o.pendingVanePart(p) == "directionals" && o.installedBits(p) != osfVaneAllBits)
	case "uOuBas":
		return p81Answer(o.pendingVanePart(p) == "pillar" && o.installedBits(p) != osfVaneAllBits)
	case "BZUOhc":
		return p81Answer(o.installedBits(p) == osfVaneAllBits && o.stage(p) >= osfStageVaneFixed)
	case "ih_c4H":
		return p81Answer(!p81Has(p, osfAirtightPotItem, 1))
	case "dWiVwe":
		return p81Answer(p81Has(p, osfAirtightPotItem, 1))
	case "u6jo5G":
		return p81Answer(!p81Has(p, osfChickenCageItem, 1))
	case "tbn-SK":
		return p81Answer(p81Has(p, osfChickenCageItem, 1))
	case "iH7IEM", "T_EyeN", "i0LfuV":
		return p81Answer(false)
	case "kdHSLb":
		return p81Answer(!p81Has(p, osfPigeonCageItem, 1))
	case "c0pX3D":
		return p81Answer(p81Has(p, osfPigeonCageItem, 1) && coins(100))
	}
	return nil
}

func (o *oneSmallFavour) pendingVanePart(p *game.Player) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.pendingVane[p]
}

func (o *oneSmallFavour) setPendingVane(p *game.Player, name string) {
	o.mu.Lock()
	o.pendingVane[p] = name
	o.mu.Unlock()
}

// ---- actions ----

func (o *oneSmallFavour) attackWithGang(p *game.Player) {
	if o.rt.npcsFunc == nil {
		return
	}
	for _, npc := range o.rt.npcsFunc() {
		if npc == nil {
			continue
		}
		if !osfGangIDs[npc.ID] && !osfGangIDs[npc.ContentID()] {
			continue
		}
		if !npc.Location().IsWithinDistance(osfHammerspikeRoom, 12) {
			continue
		}
		if npc.CurrentHitpoints() <= 0 {
			continue
		}
		npc.GetCombat().Attack(&p.Mobile)
	}
}

func osfGiveIfMissing(p *game.Player, itemID int) {
	if !p81Has(p, itemID, 1) {
		p81Give(p, itemID, 1)
	}
}

func osfBuyReplacement(p *game.Player, itemID, price int) {
	if p81Has(p, coinsItemID, price) {
		p81Delete(p, coinsItemID, price)
		osfGiveIfMissing(p, itemID)
	}
}

func (o *oneSmallFavour) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "ul6u_u", "hZfe8O", "xzC4Vz", "CYi9G1", "xeflYu", "rgwHpN",
		"NHdEV4", "p9lJYE", "LFXwI8", "tGR6yI", "YS3u_-", "jUx6wG",
		"_rAzFg", "xfzTuc", "HcMSzd", "V5ywNF", "d7iIGS", "5Oxk_Y",
		"YmddNA", "pCW_ta", "ZAlvcR", "RWoHyM", "QI-MkK", "pQ4G8_",
		"t0mBD3", "mLqEi5", "do1_2-":
		// Message steps the transcript plays itself.
	case "HBrQGQ":
		if o.stage(p) == osfStageSeers {
			o.setStage(p, osfStageMessage)
		}
	case "RzuWDD":
		osfGiveIfMissing(p, osfBluntAxeItem)
		o.advance(p, osfStageForester)
	case "xC0PO1":
		if p81Has(p, osfBluntAxeItem, 1) {
			p81Delete(p, osfBluntAxeItem, 1)
		}
		o.advance(p, osfStageBrian)
	case "bR3mg_":
		if p81Has(p, osfSteelBarItem, 3) {
			p81Delete(p, osfSteelBarItem, 3)
		}
		o.advance(p, osfStageHorvik)
	case "ZnDUL6":
		osfGiveIfMissing(p, osfTinctureItem)
		o.advance(p, osfStageApothecary)
	case "e017Ln":
		event.Handled = true
	case "30_mgi":
		if !osfBleemadgeIDs[event.NPCID] || o.stage(p) != osfStageSanfew ||
			!o.knowsGuthixRest(p) || !osfHasGuthixRest(p) {
			return
		}
		osfDeleteGuthixRest(p)
		o.advance(p, osfStageBleemadge)
	case "QVgWFx":
		osfGiveIfMissing(p, osfStodgyItem)
		o.advance(p, osfStageTindel)
	case "XDJxj8":
		osfBuyReplacement(p, osfStodgyItem, 100)
	case "S8UwpK":
		if p81Has(p, coinsItemID, 10) && !p81Has(p, osfChiselItem, 1) {
			p81Delete(p, coinsItemID, 10)
			p81Give(p, osfChiselItem, 1)
		}
	case "khx7U0":
		if p81Has(p, osfStodgyItem, 1) {
			p81Delete(p, osfStodgyItem, 1)
		}
		osfGiveIfMissing(p, osfComfyItem)
		o.advance(p, osfStageMattress)
	case "AjI0FX":
		osfBuyReplacement(p, osfComfyItem, 200)
	case "bkR9OA":
		if p81Has(p, osfComfyItem, 1) {
			p81Delete(p, osfComfyItem, 1)
		}
		osfGiveIfMissing(p, osfIronOxideItem)
		o.advance(p, osfStageIronOxide)
	case "yPSGYz":
		osfBuyReplacement(p, osfIronOxideItem, 200)
	case "TVeRFq":
		if p81Has(p, osfIronOxideItem, 1) {
			p81Delete(p, osfIronOxideItem, 1)
		}
	case "Bza02G":
		osfGiveIfMissing(p, osfScrollItem)
		o.advance(p, osfStageScroll)
	case "J0bzxQ":
		osfGiveIfMissing(p, osfReportItem)
		o.advance(p, osfStageReport)
	case "fItdaI":
		if p81Has(p, osfReportItem, 1) {
			p81Delete(p, osfReportItem, 1)
		}
		o.advance(p, osfStageArheinDone)
	case "oBokWK":
		o.setStage(p, osfStageHammerFight)
		p.SetAttribute(osfAttrGangKills, 0)
		o.attackWithGang(p)
	case "r-WDZ7":
		osfGiveIfMissing(p, osfSoftClayItem)
	case "CNZzA5":
		if p81Has(p, osfSoftClayItem, 1) {
			p81Delete(p, osfSoftClayItem, 1)
		}
		if !p81Has(p, osfUnfiredLidItem, 1) && !p81Has(p, osfPotLidItem, 1) &&
			!p81Has(p, osfAirtightPotItem, 1) {
			p81Give(p, osfUnfiredLidItem, 1)
		}
		o.advance(p, osfStageTassieDone)
		o.syncGroundItems(p)
	case "HwUNbQ":
		if p81Has(p, osfAirtightPotItem, 1) {
			p81Delete(p, osfAirtightPotItem, 1)
		}
	case "2zkKoZ":
		osfGiveIfMissing(p, osfSaltsItem)
		o.advance(p, osfStageSalts)
	case "tBZ_3K":
		if p81Has(p, osfAirtightPotItem, 1) && p81Has(p, coinsItemID, 200) {
			p81Delete(p, osfAirtightPotItem, 1)
			p81Delete(p, coinsItemID, 200)
			osfGiveIfMissing(p, osfSaltsItem)
		}
	case "RGnIIu":
		if p81Has(p, osfPigeonCageItem, 5) {
			p81Delete(p, osfPigeonCageItem, 5)
		}
	case "rEm3R4":
		if amount := p.Inventory().GetAmount(osfPigeonCageItem); amount > 0 {
			p81Delete(p, osfPigeonCageItem, amount)
		}
		if held := p.Inventory().GetAmount(osfChickenCageItem); held < 5 {
			p81Give(p, osfChickenCageItem, 5-held)
		}
		o.advance(p, osfStageCages)
	case "0hbmgc":
		if p81Has(p, osfChickenCageItem, 5) {
			p81Delete(p, osfChickenCageItem, 5)
		}
		o.advance(p, osfStageSethDone)
	case "unKHdm":
		osfGiveIfMissing(p, osfSharpAxeItem)
		o.advance(p, osfStageAxe)
	case "HIa9CW":
		osfGiveIfMissing(p, osfSharpAxeItem)
	case "f0A05v":
		if p81Has(p, osfSharpAxeItem, 1) {
			p81Delete(p, osfSharpAxeItem, 1)
		}
	case "tY7TjH":
		osfGiveIfMissing(p, osfMahoganyItem)
		o.advance(p, osfStageMahogany)
	case "0DCnZC":
		osfBuyReplacement(p, osfMahoganyItem, 200)
	case "-A_EOB":
		if !p81Has(p, osfKeyRingItem, 1) {
			p81Give(p, osfKeyRingItem, 1)
			if p81Has(p, osfKeyRingItem, 1) {
				o.api.EmitCustomEvent("steel-key-ring:received",
					map[string]any{"player": p})
			}
		}
	case "_KicpJ":
		if !o.quest.IsComplete(p) {
			o.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- choices / hook / lines ----

func (o *oneSmallFavour) buyMissingGem(p *game.Player) {
	if !p81Has(p, coinsItemID, 500) {
		return
	}
	fixed := o.lightsFixed(p)
	for index, light := range osfLights {
		if fixed&(1<<index) != 0 {
			continue
		}
		if p81Has(p, light.uncut, 1) || p81Has(p, light.cut, 1) {
			continue
		}
		p81Delete(p, coinsItemID, 500)
		p81Give(p, light.uncut, 1)
		return
	}
}

func (o *oneSmallFavour) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID := event.Player, event.NPCID
	switch event.Option {
	case "Oh, Ok, I'll see if I can find Jimmy.":
		if osfAggieIDs[npcID] {
			o.advance(p, osfStageAggie)
		}
	case "Good news! Jimmy has been released!":
		if osfAggieIDs[npcID] && o.stage(p) == osfStageJimmy {
			o.setStage(p, osfStageWitness)
		}
	case "Ok, Jimmy has to be worth more than a few scrawny chickens!":
		if osfJohanhusIDs[npcID] {
			o.advance(p, osfStageJohanhus)
		}
	case "You're in luck, I've managed to swing that chicken deal for you.":
		if osfJohanhusIDs[npcID] && o.stage(p) == osfStageSethDone {
			o.setStage(p, osfStageJimmy)
		}
	case "I need to talk to you about Jimmy.":
		if npcID == osfFredNPC {
			o.advance(p, osfStageFred)
		}
	case "Here's the red mahogany you asked for.":
		if npcID == osfYanniNPC && o.stage(p) == osfStageMahogany &&
			p81Has(p, osfMahoganyItem, 1) {
			p81Delete(p, osfMahoganyItem, 1)
		}
	case "Oh, ok! I guess it's not that much further to Varrock!":
		if npcID == osfSethNPC {
			o.advance(p, osfStageSeth)
		}
	case "I have the tincture and the breathing salts.":
		if npcID == osfHorvikNPC && p81Has(p, osfTinctureItem, 1) &&
			p81Has(p, osfSaltsItem, 1) {
			p81Delete(p, osfTinctureItem, 1)
			p81Delete(p, osfSaltsItem, 1)
			o.setStage(p, osfStageMedicineGiven)
			o.syncGroundItems(p)
		}
	case "Ok, I'll pay, here's the pigeon cage[s] and [X] gold.":
		if npcID != osfHorvikNPC {
			return
		}
		missing := 5 - p.Inventory().GetAmount(osfChickenCageItem)
		swaps := missing
		if held := p.Inventory().GetAmount(osfPigeonCageItem); held < swaps {
			swaps = held
		}
		if affordable := p.Inventory().GetAmount(coinsItemID) / 100; affordable < swaps {
			swaps = affordable
		}
		if swaps > 0 {
			p81Delete(p, osfPigeonCageItem, swaps)
			p81Delete(p, coinsItemID, swaps*100)
			p81Give(p, osfChickenCageItem, swaps)
		}
	case "Ok, I'll deal with Hammerspike!":
		if npcID == osfTassieNPC {
			o.advance(p, osfStageHammerspike)
		}
	case "Ok, another favour...I think I can manage that.":
		if npcID == osfHammerspikeNPC {
			o.advance(p, osfStageSanfew)
		}
	case "Yep, it's a deal.":
		if npcID == osfSanfewNPC {
			o.advance(p, osfStageSanfew)
		}
	case "Hi there, the Gnome Pilot has agreed to take you to see the ogres!":
		if npcID == osfSanfewNPC && o.stage(p) == osfStageBleemadgeDone {
			o.setStage(p, osfStageSanfewDone)
		}
	case "Ok, I'll go and get you some T.R.A.S.H.":
		if osfBleemadgeIDs[npcID] && o.stage(p) == osfStageSanfew &&
			o.knowsGuthixRest(p) && osfHasGuthixRest(p) {
			o.setStage(p, osfStageBleemadge)
		}
	case "Hey there, did you get your T.R.A.S.H?":
		if osfBleemadgeIDs[npcID] && o.stage(p) == osfStageArheinDone {
			o.setStage(p, osfStageBleemadgeDone)
		}
	case "Yes, Ok, I'll do it!":
		if npcID == osfArheinNPC {
			o.advance(p, osfStageArhein)
		}
	case "Yes, Ok, I'll do it.":
		if npcID == osfFarsightNPC {
			o.advance(p, osfStageSeers)
		}
	case "Ok, show me where this weather vane is...I want to look at it.":
		if npcID == osfFarsightNPC && o.stage(p) >= osfStagePetraFreed &&
			o.stage(p) < osfStageVaneFixed {
			o.setStage(p, osfStageVane)
		}
	case "Oh! Ok, one more 'small favour' isn't going to kill me...I hope!":
		if osfCrompertyIDs[npcID] {
			o.advance(p, osfStageCromperty)
		}
	case "Okay, I'll do it!":
		if npcID == osfTindelNPC {
			o.advance(p, osfStageTindel)
		}
	case "Ok, I'll see what I can do.":
		if osfRantzIDs[npcID] {
			o.advance(p, osfStageRantz)
		}
	case "Yes, I'll take a look at them.":
		if osfGnormadiumIDs[npcID] {
			o.advance(p, osfStageLightsFixing)
		}
	case "I've fixed all the lights!":
		if osfGnormadiumIDs[npcID] && o.lightsFixed(p) == 0xff &&
			o.stage(p) == osfStageLightsFixing {
			o.setStage(p, osfStageLightsTold)
		}
	case "Okay, here's 500 coins, I'll buy one.":
		if osfGnormadiumIDs[npcID] {
			o.buyMissingGem(p)
		}
	}
}

func (o *oneSmallFavour) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != osfStartHook {
		return
	}
	p := event.Player
	if o.quest.IsComplete(p) || o.stage(p) != 0 {
		return
	}
	if !o.meetsRequirements(p) {
		o.mu.Lock()
		o.blocked[p] = true
		o.mu.Unlock()
		p.SendMessage(osfReqMsg)
		return
	}
	o.mu.Lock()
	delete(o.blocked, p)
	o.mu.Unlock()
	o.setStage(p, osfStageStarted)
}

func (o *oneSmallFavour) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Sanfew's recipe line teaches Guthix rest.
	if event.NPCID == osfSanfewNPC && o.stage(p) == osfStageSanfew &&
		event.Text == osfGuthixRecipeLine {
		for _, page := range event.Pages {
			if strings.TrimPrefix(page.Page, "Transcript:") == osfPage {
				after := event.After
				event.After = func() {
					if after != nil {
						after()
					}
					p.SetAttribute(osfAttrGuthixLearned, true)
				}
				break
			}
		}
	}
	o.mu.Lock()
	blocked := o.blocked[p]
	o.mu.Unlock()
	if blocked && strings.HasPrefix(event.Text, "Great, nice of you to do it for me.") {
		event.Skip = true
	}
}

// ---- items / objects ----

func (o *oneSmallFavour) readScroll(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != osfScrollItem {
		return false
	}
	p, stage := event.Player, o.stage(event.Player)
	if stage < osfStageScroll || stage > osfStageSlagilith {
		return false
	}
	if !p.Location().IsWithinDistance(osfSculptureTile, 8) {
		o.play(p, osfPetraNPC, "heading-back-to-complete-the-favours-petra-using-the-animate-rock-scroll")
		return true
	}
	if stage == osfStageSlagilith && osfBoolAttr(p, osfAttrSlagilithDead) {
		o.play(p, osfPetraNPC, "heading-back-to-complete-the-favours-petra-freeing-petra")
		o.setStage(p, osfStagePetraFreed)
		return true
	}
	o.play(p, osfPetraNPC, "heading-back-to-complete-the-favours-petra-using-the-animate-rock-scroll")
	if stage == osfStageScroll {
		o.setStage(p, osfStageSlagilith)
	}
	o.spawnSlagilith(p)
	return true
}

func (o *oneSmallFavour) spawnSlagilith(p *game.Player) {
	if p.IsBot {
		return
	}
	o.mu.Lock()
	existing := o.slagilith[p]
	o.mu.Unlock()
	if existing != nil && existing.IsRegistered() && existing.CurrentHitpoints() > 0 {
		return
	}
	npc := p81SpawnOwner(o.api, osfSlagilithNPC, osfSlagilithTile, p)
	if npc == nil {
		return
	}
	npc.GetCombat().Attack(&p.Mobile)
	o.mu.Lock()
	o.slagilith[p] = npc
	o.mu.Unlock()
}

func (o *oneSmallFavour) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID := event.Player, event.ItemID
	objectID := event.ObjectID
	objectName := ""
	if definition := o.api.ObjectDefinition(objectID, p); definition != nil {
		objectID = definition.ID()
		objectName = definition.Name()
	}

	if itemID == osfHammerItem && osfVaneObjects[objectID] {
		event.Handled = true
		if o.stage(p) < osfStageVane || osfBoolAttr(p, osfAttrVaneLoosened) {
			return
		}
		p.SetAttribute(osfAttrVaneLoosened, true)
		o.play(p, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-using-a-hammer-to-loosen-its-parts")
		return
	}

	if part, ok := osfVaneParts[itemID]; ok &&
		strings.Contains(strings.ToLower(objectName), "anvil") {
		event.Handled = true
		if o.stage(p) < osfStageVane {
			return
		}
		if !p81Has(p, part.bar, 1) {
			p.SendMessage("You need " + osfBarNames[part.bar] +
				" to repair the " + part.name + ".")
			return
		}
		p81Delete(p, part.bar, 1)
		p81Delete(p, itemID, 1)
		p81Give(p, part.fixed, 1)
		o.setPendingVane(p, part.name)
		o.play(p, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-fixing-the-parts")
		return
	}

	if install, ok := osfVaneInstall[itemID]; ok && osfVaneObjects[objectID] {
		event.Handled = true
		stage := o.stage(p)
		if stage < osfStageVane || stage >= osfStageVaneFixed {
			return
		}
		if o.installedBits(p)&install.bit != 0 {
			return
		}
		p81Delete(p, itemID, 1)
		bits := o.installedBits(p) | install.bit
		p.SetAttribute(osfAttrVaneInstalled, bits)
		o.setPendingVane(p, install.name)
		if bits == osfVaneAllBits {
			o.setStage(p, osfStageVaneFixed)
			o.sendVaneVarbit(p)
		}
		o.play(p, osfFarsightNPC, "heading-back-to-complete-the-favours-farsight-weather-vane-repairing-the-weather-vane")
		return
	}

	if osfCutGems[itemID] &&
		(objectID == osfLandingLightObj || osfPanelIDs[objectID]) {
		if light, index, ok := osfLightAt(event.Location); ok && light.cut == itemID {
			if o.stage(p) == osfStageLightsFixing && p81Has(p, light.cut, 1) {
				event.Handled = true
			}
			o.placeLightGem(p, light, index)
		}
		return
	}

	if itemID == osfBowlWaterItem && osfHotSources[objectName] {
		if o.stage(p) < osfStageSanfew || o.stage(p) >= osfStageComplete {
			return
		}
		event.Handled = true
		p81Delete(p, osfBowlWaterItem, 1)
		p81Give(p, osfBowlHotItem, 1)
		p.SendMessage("You heat the bowl of water.")
	}
}

func (o *oneSmallFavour) validateDrink(payload any) {
	request, ok := payload.(*consumables.PotionsValidateDrinkRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if !osfGuthixDoses[request.ItemID] || o.knowsGuthixRest(request.Player) {
		return
	}
	request.Allowed = false
	request.Message = osfGuthixLockedMsg
}

func (o *oneSmallFavour) brewGuthixRest(p *game.Player) {
	if !o.knowsGuthixRest(p) {
		if o.stage(p) == 0 {
			p.SendMessage("You have no idea what effect this would have.")
		} else {
			p.SendMessage(osfGuthixLockedMsg)
		}
		return
	}
	if p.Skills().CurrentLevel(game.SkillHerblore) < 18 {
		p.SendMessage("You need 18 Herblore to make Guthix rest.")
		return
	}
	if !p81Has(p, osfHarralanderItem, 1) || !p81Has(p, osfGuamItem, 2) ||
		!p81Has(p, osfMarrentillItem, 1) {
		p.SendMessage("You need 1 harralander, 2 guam leaves and 1 marrentill to brew Guthix's rest.")
		return
	}
	p81Delete(p, osfHarralanderItem, 1)
	p81Delete(p, osfGuamItem, 2)
	p81Delete(p, osfMarrentillItem, 1)
	if p81Has(p, osfBowlHotItem, 1) {
		p81Delete(p, osfBowlHotItem, 1)
	} else {
		p81Delete(p, osfCupHotItem, 1)
	}
	p81Give(p, osfGuthixRest4Item, 1)
	p.SendMessage("You brew a cup of Guthix's rest.")
}

func (o *oneSmallFavour) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case pair[osfPotLidItem] && pair[osfPotItem]:
		event.Handled = true
		p81Delete(p, osfPotLidItem, 1)
		p81Delete(p, osfPotItem, 1)
		p81Give(p, osfAirtightPotItem, 1)
		p.SendMessage("You seal the pot with the lid, making it airtight.")
	case pair[osfBowlHotItem] && pair[osfEmptyCupItem]:
		event.Handled = true
		p81Delete(p, osfBowlHotItem, 1)
		p81Delete(p, osfEmptyCupItem, 1)
		p81Give(p, osfCupHotItem, 1)
		p.SendMessage("You pour the hot water into the cup.")
	case pair[osfHarralanderItem] && (pair[osfBowlHotItem] || pair[osfCupHotItem]):
		event.Handled = true
		o.brewGuthixRest(p)
	}
}

func (o *oneSmallFavour) rubLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != osfLampItem {
		return false
	}
	p, slot := event.Player, event.Slot
	o.mu.Lock()
	o.pendingLamp[p] = slot
	o.mu.Unlock()
	o.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: osfLampMinLevel,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, name string) *string {
			o.mu.Lock()
			pending, ok := o.pendingLamp[p]
			if ok && pending == slot {
				delete(o.pendingLamp, p)
			}
			o.mu.Unlock()
			if !ok || pending != slot {
				return nil
			}
			if p.Inventory().ItemAt(slot).ID() != osfLampItem {
				return nil
			}
			before := p.Skills().Experience(skill)
			p.Skills().AddExperienceWithMultipliers(skill, osfLampXP, true)
			if p.Skills().Experience(skill) == before {
				return nil
			}
			p.Inventory().DeleteAtSlot(slot, 1, true)
			if name == "" {
				name = game.SkillName(skill)
			}
			text := "You have been awarded 10000 " + name + " XP!"
			return &text
		},
	})
	return true
}

func (o *oneSmallFavour) lookSculpture(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || o.stage(event.Player) < osfStageSeers {
		return false
	}
	event.Handled = true
	o.play(event.Player, osfPetraNPC, "the-various-favours-are-asked-searching-for-petra-in-the-goblin-cave-looking-at-the-sculpture")
	return true
}

func (o *oneSmallFavour) searchSculpture(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || o.stage(event.Player) < osfStageSeers {
		return false
	}
	event.Handled = true
	o.play(event.Player, osfPetraNPC, "the-various-favours-are-asked-searching-for-petra-in-the-goblin-cave-searching-the-sculpture")
	return true
}

// ---- world spawns / ground items / deaths / login ----

func (o *oneSmallFavour) ensureWorldNpcs() {
	o.mu.Lock()
	if o.worldSpawned {
		o.mu.Unlock()
		return
	}
	o.worldSpawned = true
	o.mu.Unlock()
	o.api.SpawnNpc(7516, game.Location{X: 2544, Y: 2971, Z: 0}, nil)
	o.api.SpawnNpc(10459, game.Location{X: 2846, Y: 3498, Z: 0}, nil)
}

func (o *oneSmallFavour) syncGroundItems(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	manager := o.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	stage := o.stage(p)
	place := func(itemID int, tile game.Location) {
		if manager.GetGroundItem(p.Username, itemID, tile) != nil {
			return
		}
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, tile,
			itemID, 1, nil, false, -1, false, nil))
	}
	if stage >= osfStageMedicineGiven && stage < osfStageCages {
		for _, tile := range osfPigeonTiles {
			place(osfPigeonCageItem, tile)
		}
	}
	if stage >= osfStageTassieDone && stage < osfStageMedicineGiven &&
		!p81Has(p, osfPotItem, 1) {
		place(osfPotItem, osfTassiePotTile)
	}
}

func (o *oneSmallFavour) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if event.NpcID == osfSlagilithNPC {
		p.SetAttribute(osfAttrSlagilithDead, true)
		o.mu.Lock()
		if o.slagilith[p] == event.NPC {
			delete(o.slagilith, p)
		}
		o.mu.Unlock()
		return
	}
	if osfGangIDs[event.NpcID] && o.stage(p) >= osfStageHammerFight {
		p.SetAttribute(osfAttrGangKills, o.gangKills(p)+1)
	}
}

func (o *oneSmallFavour) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	o.ensureWorldNpcs()
	o.syncVarbits(event.Player)
	o.syncGroundItems(event.Player)
}

func (o *oneSmallFavour) handleBootstrap(payload any) {
	switch event := payload.(type) {
	case *plugins.PlayerLoginEvent:
		if event != nil && event.Player != nil {
			o.syncVarbits(event.Player)
		}
	case map[string]any:
		if p, ok := event["player"].(*game.Player); ok && p != nil {
			o.syncVarbits(p)
		}
	}
}

// ---- registration ----

func registerOneSmallFavour(rt *runtime, api *plugins.Api) *oneSmallFavour {
	o := &oneSmallFavour{
		rt: rt, api: api,
		blocked:     make(map[*game.Player]bool),
		pendingVane: make(map[*game.Player]string),
		pendingLamp: make(map[*game.Player]int),
		slagilith:   make(map[*game.Player]*game.NPC),
	}
	o.quest = rt.registerQuest(api, QuestDef{
		Key: "one_small_favour", Name: osfPage,
		VarpID: osfVarp, HasVarp: true,
		StartedValue:    intPtr(osfStageStarted),
		CompletionValue: intPtr(osfStageComplete),
		QuestPoints:     2,
		RewardItemID:    intPtr(osfLampItem),
		RewardItemLabel: "2 Antique lamps (10,000 XP each)",
		OtherRewards: []string{
			"A steel key ring",
			"The ability to make and drink Guthix rest tea",
			"The ability to craft pot lids",
			"Access to the gnome glider route to the Feldip Hills",
		},
		BuildJournal: o.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			if !p81Has(p, osfKeyRingItem, 1) {
				giveReward(p, osfKeyRingItem, 1)
			}
			giveReward(p, osfLampItem, 1)
		},
	})
	api.OnNpcDialogueVariant(o.selectVariant)
	api.OnNpcDialogueCondition(o.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", o.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", o.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", o.handleLine)
	api.OnCustomEvent("npc-dialogue:hook", o.handleHook)
	api.OnCustomEvent("potions:validate-drink", o.validateDrink)
	api.OnCustomEvent("player:bootstrap-complete", o.handleBootstrap)
	api.OnItemOnObject(o.handleItemOnObject, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnItem(o.handleItemOnItem, nil)
	api.OnItemActionNamed("Animate rock scroll", map[string]plugins.ItemActionHandler{
		"Read": o.readScroll,
	}, nil)
	api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
		"Rub": o.rubLamp,
	}, nil)
	api.OnObjectInteractionNamed("Sculpture", map[string]plugins.ObjectInteractionHandler{
		"Look": o.lookSculpture, "Search": o.searchSculpture,
	})
	api.OnObjectInteractionNamed("Weathervane", map[string]plugins.ObjectInteractionHandler{
		"Look": o.lookVane, "Search": o.searchVane,
	})
	api.OnObjectInteractionNamed("Gnome landing light", map[string]plugins.ObjectInteractionHandler{
		"Search": o.searchLandingLight,
	})
	api.OnObjectInteractionNamed("Ladder", map[string]plugins.ObjectInteractionHandler{
		"Climb-up": o.climbRoofLadder,
	})
	api.OnObjectInteractionNamed("Trapdoor", map[string]plugins.ObjectInteractionHandler{
		"Climb-down": o.descendRoofTrapdoor,
	})
	api.OnNpcInteraction("Rantz", map[string]plugins.NpcInteractionHandler{
		"Talk-to": o.talkRantz,
	})
	api.OnNpcDeath(o.handleNpcDeath)
	api.OnPlayerLogin(o.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		p := event.Player
		o.mu.Lock()
		delete(o.blocked, p)
		delete(o.pendingVane, p)
		delete(o.pendingLamp, p)
		slagilith := o.slagilith[p]
		delete(o.slagilith, p)
		o.mu.Unlock()
		if slagilith != nil && slagilith.IsRegistered() {
			api.RemoveNpc(slagilith)
		}
	})
	return o
}

func (o *oneSmallFavour) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	_ = row
	switch {
	case stage >= osfStageComplete:
		return []string{
			"<str>Yanni asked me to fetch a piece of red mahogany from the Kharazi</str>",
			"<str>Jungle, and one small favour turned into a chain of twenty of them.</str>",
			"<str>I finally got the wood and the favour is repaid.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage == 0:
		return []string{
			"I can start this quest by talking to <col=800000>Yanni Salika</col> in his",
			"antiques shop in <col=800000>Shilo Village</col>.",
		}
	case stage >= osfStageMahogany:
		return []string{
			"<str>Everyone's favours are done and I have the red mahogany log.</str>",
			"I should take it back to <col=800000>Yanni Salika</col> in Shilo Village.",
		}
	case stage >= osfStageAxe:
		return []string{
			"<str>Brian sharpened the jungle forester's axe.</str>",
			"I should take the <col=800000>sharpened axe</col> back to the",
			"<col=800000>jungle forester</col> south of Shilo Village.",
		}
	case stage >= osfStageWitness:
		return []string{
			"<str>Aggie agreed to be Brian's character witness.</str>",
			"I should return to <col=800000>Brian</col> in Port Sarim for the axe.",
		}
	case stage >= osfStageJimmy:
		return []string{
			"<str>Johanhus released Jimmy the Chisel.</str>",
			"I should tell <col=800000>Aggie</col> in Draynor Village the good news.",
		}
	case stage >= osfStageSethDone:
		return []string{
			"<str>Seth has his chicken cages.</str>",
			"I should tell <col=800000>Johanhus Ulsbrecht</col> in the H.A.M. hideout",
			"to release Jimmy the Chisel.",
		}
	case stage >= osfStageCages:
		return []string{
			"<str>Horvik turned the pigeon cages into chicken cages.</str>",
			"I should take the <col=800000>chicken cages</col> to",
			"<col=800000>Seth Groats</col> at the farm east of the River Lum.",
		}
	case stage >= osfStageMedicineGiven:
		return []string{
			"<str>Horvik has his medicine.</str>",
			"I need five <col=800000>pigeon cages</col> (from the house south of",
			"the north Ardougne bank) for him to convert.",
		}
	case stage >= osfStageSalts:
		return []string{
			"<str>The Apothecary gave me the breathing salts.</str>",
			"Take the <col=800000>herbal tincture</col> and",
			"<col=800000>breathing salts</col> back to <col=800000>Horvik</col>.",
		}
	case stage >= osfStageTassieDone:
		return []string{
			"<str>Hammerspike agreed to leave Tassie alone and she showed me</str>",
			"<str>how to make pot lids.</str>",
			"Make the <col=800000>airtight pot</col> (fire the lid, use it on a pot)",
			"and take it to the <col=800000>Apothecary</col> in Varrock.",
		}
	case stage >= osfStageHammerDone:
		return []string{
			"<str>Hammerspike's gang was beaten and he agreed to leave Tassie alone.</str>",
			"I should tell <col=800000>Tassie Slipcast</col> in Barbarian Village.",
		}
	case stage >= osfStageSanfewDone:
		return []string{
			"<str>Sanfew will take the dwarf as an initiate.</str>",
			"I should report the good news to <col=800000>Hammerspike</col> in",
			"the Dwarven Mine west cave.",
		}
	case stage >= osfStageBleemadgeDone:
		return []string{
			"<str>Bleemadge installed the T.R.A.S.H. and will fly Sanfew.</str>",
			"I should tell <col=800000>Sanfew</col> in Taverley.",
		}
	case stage >= osfStageArheinDone:
		return []string{
			"<str>Arhein has the weather report and sent the T.R.A.S.H.</str>",
			"I should tell <col=800000>Captain Bleemadge</col> on White Wolf Mountain.",
		}
	case stage >= osfStageReport:
		return []string{
			"<str>Phantuwti gave me the weather report.</str>",
			"Take it to <col=800000>Arhein</col> in Catherby.",
		}
	case stage >= osfStageVaneFixed:
		return []string{
			"<str>The weather vane is repaired.</str>",
			"I should tell <col=800000>Phantuwti Fanstuwi Farsight</col> for the",
			"weather report.",
		}
	case stage >= osfStageVane:
		return []string{
			"<str>Petra is safe and the weather vane is broken.</str>",
			"Search it on the Seers' Village roof, whack it with a hammer, then",
			"repair <col=800000>ornament</col>, <col=800000>directionals</col> and",
			"<col=800000>pillar</col> on an anvil with bronze, iron and steel bars.",
		}
	case stage >= osfStagePetraFreed:
		return []string{
			"<str>Slagilith is beaten and Petra is free.</str>",
			"I should tell <col=800000>Phantuwti Fanstuwi Farsight</col> in",
			"Seers' Village.",
		}
	case stage >= osfStageSlagilith:
		return []string{
			"<str>The animate rock spell misfired and summoned a Slagilith!</str>",
			"Defeat it, then read the <col=800000>animate rock scroll</col> in",
			"front of Petra's sculpture again.",
		}
	case stage >= osfStageScroll:
		return []string{
			"<str>Wizard Cromperty gave me the animate rock scroll.</str>",
			"Take it to the <col=800000>sculpture</col> in the Goblin Cave east of",
			"the Fishing Guild and read it to free Petra.",
		}
	case stage >= osfStageMattress:
		return []string{
			"<str>Rantz filled the mattress with feathers.</str>",
			"Take the <col=800000>comfy mattress</col> back to",
			"<col=800000>Tindel Marchant</col> in Port Khazard for the iron oxide,",
			"then take it to Wizard Cromperty.",
		}
	case stage >= osfStageLightsTold:
		return []string{
			"<str>The landing lights are fixed and Gnormadium can finish the strip.</str>",
			"Return to <col=800000>Rantz</col> in the Feldip Hills for the mattress.",
		}
	case stage >= osfStageLightsFixing:
		return []string{
			"<str>Rantz sent me to help Gnormadium Avlafrim with the glider.</str>",
			"Search the eight <col=800000>landing lights</col>, cut the gems with a",
			"chisel and put them back.",
		}
	case stage >= osfStageRantz:
		return []string{
			"<str>Rantz will fill the mattress once the gnome glider is finished.</str>",
			"Help <col=800000>Gnormadium Avlafrim</col> at the Feldip Hills landing",
			"strip.",
		}
	case stage >= osfStageTindel:
		return []string{
			"<str>Tindel gave me his stodgy mattress.</str>",
			"Take it to <col=800000>Rantz</col> in the Feldip Hills to be filled",
			"with chompy feathers.",
		}
	case stage >= osfStageMessage:
		return []string{
			"<str>Cromperty needs iron oxide from Port Khazard.</str>",
			"Ask <col=800000>Tindel Marchant</col> for some.",
		}
	case stage >= osfStageSeers:
		return []string{
			"<str>Phantuwti asked me to find the missing Petra.</str>",
			"Search the <col=800000>sculpture</col> in the Goblin Cave east of the",
			"Fishing Guild for a clue.",
		}
	case stage >= osfStageArhein:
		return []string{
			"<str>Arhein wants a weather report from the Seers.</str>",
			"Ask <col=800000>Phantuwti Fanstuwi Farsight</col> in Seers' Village.",
		}
	case stage >= osfStageBleemadge:
		return []string{
			"<str>Bleemadge wants some T.R.A.S.H. from Arhein.</str>",
			"Ask <col=800000>Arhein</col> in Catherby.",
		}
	case stage >= osfStageSanfew:
		return []string{
			"<str>Sanfew wants a Guthix rest for the gnome pilot and the ogres.</str>",
			"Brew the tea (harralander, 2 guam, marrentill and hot water) and take",
			"it to <col=800000>Captain Bleemadge</col> on White Wolf Mountain.",
		}
	case stage >= osfStageHammerspike:
		return []string{
			"<str>Hammerspike wants to become a druid initiate.</str>",
			"Ask <col=800000>Sanfew</col> in Taverley to accept him.",
		}
	case stage >= osfStageApothecary:
		return []string{
			"<str>The Apothecary gave me the herbal tincture.</str>",
			"Ask <col=800000>Tassie Slipcast</col> in Barbarian Village to make an",
			"airtight pot for the breathing salts.",
		}
	case stage >= osfStageHorvik:
		return []string{
			"<str>Horvik has his steel bars and is ill.</str>",
			"Get <col=800000>herbal tincture</col> and",
			"<col=800000>breathing salts</col> from the Apothecary in Varrock.",
		}
	case stage >= osfStageSeth:
		return []string{
			"<str>Seth Groats agreed to supply the chickens.</str>",
			"Take 3 <col=800000>steel bars</col> to <col=800000>Horvik</col> in",
			"Varrock to arrange the chicken cages.",
		}
	case stage >= osfStageFred:
		return []string{
			"<str>Fred can't supply the chickens; Seth Groats can.</str>",
			"Talk to <col=800000>Seth Groats</col> at the farm east of the River Lum.",
		}
	case stage >= osfStageJohanhus:
		return []string{
			"<str>Johanhus wants a month's supply of chickens for Jimmy's release.</str>",
			"Ask <col=800000>Fred the Farmer</col> north of the H.A.M. hideout.",
		}
	case stage >= osfStageAggie:
		return []string{
			"<str>Aggie asked me to find her missing apprentice, Jimmy the Chisel.</str>",
			"Search the <col=800000>H.A.M. Hideout</col> east of Draynor Village.",
		}
	case stage >= osfStageBrian:
		return []string{
			"<str>Brian gave me a small favour before he sharpens the axe.</str>",
			"Ask <col=800000>Aggie</col> in Draynor Village to be his character",
			"witness.",
		}
	case stage >= osfStageForester:
		return []string{
			"<str>The jungle forester gave me his blunt axe to be sharpened.</str>",
			"Take it to <col=800000>Captain Shanks</col> west of Shilo Village, then",
			"to <col=800000>Brian</col> in Port Sarim.",
		}
	}
	return []string{
		"<str>Yanni Salika asked me to fetch some red mahogany.</str>",
		"Talk to the <col=800000>jungle forester</col> south of Shilo Village.",
	}
}
