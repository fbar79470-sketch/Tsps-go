package quests

// Song of the Elves (members, Elf series #8).
//
// Port of upstream SongOfTheElves.Quest.js (4,308 lines).
// Dialogue words come from the "Song of the Elves"
// transcript page; this file supplies registration
// (varp 2305 / varbit 9016, started 10, complete 200,
// 4 quest points, 40,000 XP in eight skills), the
// chapter model (stage = 10 + chapter*10, chapters
// 19-20 held at stage 190 with the late-chapter
// attribute, exactly as upstream setChapter), the
// native varbit mapping (nativeEarlyProgress, simplified
// where it read live instance state), requirements
// (Mourning's End Part II, Making History, Druidic
// Ritual; 70 Agility/Construction/Farming/Herblore/
// Hunter/Mining/Smithing/Woodcutting), variant
// selection, the transcript action/choice/line side
// effects upstream keys by step id, the knight disguise
// and chemical hand-overs, resistance recruitment
// (citizens + fires, capped at 80), the Ithell symbols /
// statue and Meilyr clue trail, elder recruitment
// bits, camp explosives, and the Arianwyn / Fragment
// of Seren boss spawns whose deaths advance the quest
// to the war's-end completion.
//
// Named gaps (fail-closed / simplified seams):
//   - The instanced set pieces upstream builds with
//     PrivateAreas (Ardougne battle waves, Grand Library
//     beam puzzle, Baxtorian Falls pillars, preparation
//     elders, dwarf-camp defence, orb cave, Essyllt,
//     Fragment specials/clones/beams, cutscene actors)
//     are not reproduced tile-for-tile: chapter advance
//     still flows through the same transcript action ids,
//     and the library entry choice moves the player into
//     the Grand Library, but seal/beam solving, battle
//     waves and boss specials are ordinary spawned
//     bosses / transcript progression. Players who cannot
//     trigger a set-piece action can still be advanced
//     by the chapter action ids in dialogue.
//   - Citizen recruitment is granted on Talk-to in the
//     correct outfit (upstream grants it at the
//     recruit-resistance action step its step transform
//     injects, which the Go playback does not emit);
//     support amounts, keys, cap and outfit gates match.
//   - Post-quest dialogue variants for Edmond/Elena/
//     Alrena/Eluned/Halgrive/Rehnisons are selected as
//     upstream; their pages are the generic transcript
//     index's, as upstream.

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	soePage      = "Song of the Elves"
	soeStartHook = "quest:song-of-the-elves:start"

	soeVarpID      = 2305
	soeStageVarbit = 9016

	soePillarOfLightLoc = 9973 // shared with Mourning's End Part II

	soeStageStarted  = 10
	soeStageComplete = 200

	// NPC ids (NpcIdentifiers, transcribed).
	soeEdmondID       = 2202
	soeEdmond2ID      = 4256
	soeElenaID        = 1102
	soeElena2ID       = 4257
	soeElena3ID       = 8791
	soeElena4ID       = 8792
	soePrisonElenaID  = 1150
	soeArianwynBossID = 8865 // ARIANWYN_2
	soeArianwynID     = 9014 // ARIANWYN_6
	soeBaxtorianID    = 8808
	soeFragmentID     = 8917
	soeLordIorwerthID = 8758
	soeMawrthID       = 8928
	soeEoinID         = 8930
	soeIonaID         = 8929
	soeKelynID        = 8913
	soeFfionID        = 8910
	soeHermitID       = 8906
	soeYsgawynID      = 8814
	soeIeuanID        = 8899
	soeBakerWestID    = 8724
	soeBakerEastID    = 8725

	// Item ids (ItemIdentifiers, transcribed).
	soeSteelHelmItem   = 1157
	soeSteelBodyItem   = 1119
	soeSteelLegsItem   = 1069
	soeRedDyeItem      = 1763
	soePurpleDyeItem   = 1773
	soeSilkItem        = 950
	soeKnightHelmItem  = 23785
	soeKnightBodyItem  = 23787
	soeKnightLegsItem  = 23789
	soeTabardItem      = 23791
	soeBlueLiquidItem  = 23792
	soeGreenPowderItem = 23793
	soeClearLiquidItem = 23794
	soeRedPowderItem   = 23795
	soeSulphuricItem   = 25966
	soeOdeItem         = 23796
	soeCrystalSeedItem = 23808
	soeElderCadItem    = 23798
	soeCrystalItem     = 23802
	soeOrbItem         = 23812
	soeExplosiveItem   = 23818
	soeRuniteBarItem   = 2363
	soeLimestoneItem   = 3420
	soeHammerItem      = 2347
	soeSpadeItem       = 952
	soeTinderboxItem   = 590

	// Attributes (upstream names kept so saves carry over).
	soeChemicalChoiceAttr = "quest.song_of_the_elves.chemical-choice"
	soeTabardPaidAttr     = "quest.song_of_the_elves.tabard-paid"
	soeIncitementsAttr    = "quest.song_of_the_elves.incitements"
	soeResistanceAttr     = "quest.song_of_the_elves.resistance-members"
	soeBriefingAttr       = "quest.song_of_the_elves.resistance-briefing"
	soeLateChapterAttr    = "quest.song_of_the_elves.late-chapter"
	soeWarEndDoneAttr     = "quest.song_of_the_elves.war-end-arianwyn-done"
	soeRecruitedAttr      = "quest.song_of_the_elves.recruited-elders"
	soeFragmentAttr       = "quest.song_of_the_elves.fragment-defeated"
	soeDisguiseBriefed    = "song-of-the-elves:disguise-briefed"
	soeElenaEscapeAttr    = "song-of-the-elves:elena-escape-progress"
	soeIthellSymbolsAttr  = "quest.song_of_the_elves.ithell-symbols"
	soeIthellStatueAttr   = "quest.song_of_the_elves.ithell-statue"
	soeIthellStageAttr    = "quest.song_of_the_elves.ithell-clue-stage"
	soeIthellRecruited    = "quest.song_of_the_elves.ithell-recruited"
	soeMeilyrClueAttr     = "quest.song_of_the_elves.meilyr-clue"
	soeCrwysClueAttr      = "quest.song_of_the_elves.crwys-clue-heard"
	soeHefinClueAttr      = "quest.song_of_the_elves.hefin-clue-heard"
	soeCampExplosivesAttr = "quest.song_of_the_elves.camp-explosives"
	soeCampHolesAttr      = "quest.song_of_the_elves.camp-holes"
	soeTraitorAttr        = "quest.song_of_the_elves.lletya-traitor-revealed"
	soeConfrontedAttr     = "quest.song_of_the_elves.lletya-arianwyn-confronted"
	soeChildrenAttr       = "quest.song_of_the_elves.lletya-children"
	soeRevelationsAttr    = "quest.song_of_the_elves.revelations-meeting-started"
	soeYsgawynReturnAttr  = "quest.song_of_the_elves.ysgawyn-return-meeting"
	soeWestKillsAttr      = "quest.song_of_the_elves.west-battle-kills"
	soeCampDefenseDone    = "quest.song_of_the_elves.camp-defense-complete"

	soeIthellVarbit = 9035
	soeMeilyrVarbit = 9036
)

var soeChapters = []string{
	"starting-out", "making-a-knightly-disguise", "freeing-elena",
	"meet-the-ardougne-resistance", "causing-an-insurrection",
	"vive-la-ardougne-r-volution", "battle-of-two-ardougnes",
	"face-to-face-with-lord-iorwerth", "retreating-to-lletya",
	"the-first-meeting", "visiting-baxtorian-falls",
	"preparing-to-enter-prifddinas", "the-grand-library-of-prifddinas",
	"reporting-back-after-the-revelations", "recovering-the-orb",
	"attack-on-lletya", "after-the-attack", "preparations-at-the-dwarf-camp",
	"sealing-the-underground-pass", "the-fragment-of-seren", "the-war-s-end",
}

var soeRequiredQuests = [][2]string{
	{"mournings_end_part_ii", "Mourning's End Part II"},
	{"making_history", "Making History"},
	{"druidic_ritual", "Druidic Ritual"},
}

var soeRequiredSkills = []struct {
	skill int
	name  string
}{
	{game.SkillAgility, "Agility"}, {game.SkillConstruction, "Construction"},
	{game.SkillFarming, "Farming"}, {game.SkillHerblore, "Herblore"},
	{game.SkillHunter, "Hunter"}, {game.SkillMining, "Mining"},
	{game.SkillSmithing, "Smithing"}, {game.SkillWoodcutting, "Woodcutting"},
}

var soeCitizenSupport = map[string]int{
	"Priest": 6, "Nurse Sarah": 6, "Chadwell": 4,
	"Silk merchant": 2, "Western baker": 4, "Eastern baker": 4,
	"Silver merchant": 2, "Gem merchant": 2, "Fur trader": 2,
	"Spice seller": 2, "Town Crier": 8, "Zenesha": 3, "Probita": 2,
	"Estate agent": 2, "Aemad": 4, "Kortan": 4,
	"Doctor Orbon": 6, "Richard": 4, "Bartender": 6,
}

var soeFireSupport = map[string]int{"y9pqh3": 8, "Nn3EkA": 8, "AWdFbp": 8}

// ACTION_CHAPTER: transcript step id -> chapter entered.
var soeActionChapter = map[string]int{
	"jtPiC1": 2, "LeWWCS": 3,
	"Rc0W1H": 7, "UeAKgA": 11,
	"x04RMY": 11, "D1wXY6": 11, "EMxiFg": 11,
	"ycGZ1J": 12, "koxQh3": 13, "FoLVmk": 14,
	"XhOxpi": 15, "YAPX-R": 19, "FK0kOz": 19,
}

var soePostQuestDialogue = map[string][2]string{
	"Edmond":              {"Edmond", "standard-dialogue-after-the-song-of-the-elves-quest"},
	"Elena":               {"Elena", "after-song-of-the-elves"},
	"Alrena":              {"Alrena", "standard-dialogue-after-song-of-the-elves"},
	"Eluned":              {"Eluned", "standard-dialogue-after-song-of-the-elves"},
	"Councillor Halgrive": {"Councillor Halgrive", "standard-dialogue-after-song-of-the-elves"},
	"Martha Rehnison":     {"Martha Rehnison", "standard-dialogue-after-song-of-the-elves"},
	"Ted Rehnison":        {"Ted Rehnison", "standard-dialogue-after-song-of-the-elves"},
	"Milli Rehnison":      {"Milli Rehnison", "standard-dialogue-after-song-of-the-elves"},
}

var soeMournerOutfit = []struct{ slot, item int }{
	{game.HeadSlot, 1506}, {game.BodySlot, 6065}, {game.LegSlot, 6067},
	{game.HandsSlot, 6068}, {game.FeetSlot, 6069}, {game.CapeSlot, 6070},
}

var soeChemicals = []int{soeBlueLiquidItem, soeGreenPowderItem, soeClearLiquidItem, soeRedPowderItem}

var soeMeilyrClueItems = []int{23814, 23815, 23816, 23817}

var soeMeilyrClueText = []string{
	"Dig south-east of Port Tyras near the yew tree, four tiles south of the triple mushroom cluster.",
	"Dig on the east side of the northernmost hut in Zul-Andra, two steps north of the hole.",
	"DEAD ROASTING UPSHIFTS. Dig one square north of the north-eastern elven lamp at Prifddinas's south gates.",
	"Spin outside the Underground Pass entrance in eastern Isafdar with nothing equipped.",
}

var soeIthellSymbols = []struct{ id, x, y, z int }{
	{37307, 2349, 3161, 0}, {37305, 2322, 3163, 0}, {37306, 2340, 3181, 0},
	{37304, 2334, 3183, 1}, {37303, 2351, 3172, 1},
}

var soeMeilyrDigSpots = []struct {
	x, y    int
	message string
}{
	{2225, 3133, "You dig up a clue scroll pointing to Zul-Andra."},
	{2203, 3061, "You dig up a clue scroll pointing to Prifddinas's southern gate."},
	{2240, 3269, "You dig up the final clue scroll. Read it to learn what to do next."},
}

type songOfTheElves struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	boss  map[*game.Player]*game.NPC
}

func (q *songOfTheElves) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *songOfTheElves) chapter(p *game.Player) int {
	if q.quest.IsComplete(p) {
		return len(soeChapters) - 1
	}
	if late := p81Attr(p, soeLateChapterAttr); late >= 19 {
		if late > 20 {
			return 20
		}
		return late
	}
	value := q.stage(p)
	if value >= soeStageComplete {
		return 18
	}
	chapter := (value - soeStageStarted) / 10
	if chapter < 0 {
		chapter = 0
	}
	if chapter > len(soeChapters)-1 {
		chapter = len(soeChapters) - 1
	}
	return chapter
}

func (q *songOfTheElves) setChapter(p *game.Player, chapter int) {
	if chapter < q.chapter(p) {
		return
	}
	if chapter >= 19 {
		q.quest.SetStage(p, 190)
		p.SetAttribute(soeLateChapterAttr, chapter)
		return
	}
	p.SetAttribute(soeLateChapterAttr, 0)
	stage := soeStageStarted + chapter*10
	if stage < 10 {
		stage = 10
	}
	q.quest.SetStage(p, stage)
}

func (q *songOfTheElves) requirementsMet(p *game.Player) bool {
	for _, req := range soeRequiredQuests {
		if !k132aQuestComplete(q.rt, p, req[0]) {
			return false
		}
	}
	for _, req := range soeRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < 70 {
			return false
		}
	}
	return true
}

func (q *songOfTheElves) explainRequirements(p *game.Player) {
	for _, req := range soeRequiredQuests {
		if !k132aQuestComplete(q.rt, p, req[0]) {
			p.SendMessage("You must have completed " + req[1] + " to start this quest.")
		}
	}
	for _, req := range soeRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < 70 {
			p.SendMessage("You need 70 " + req.name + " to start this quest.")
		}
	}
}

func soeWorn(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(slot).ID()
}

func soeWearingDisguise(p *game.Player) bool {
	legs := soeWorn(p, game.LegSlot)
	return soeWorn(p, game.HeadSlot) == soeKnightHelmItem &&
		soeWorn(p, game.BodySlot) == soeKnightBodyItem &&
		(legs == soeSteelLegsItem || legs == soeKnightLegsItem)
}

func soeWearingMourner(p *game.Player) bool {
	for _, piece := range soeMournerOutfit {
		if soeWorn(p, piece.slot) != piece.item {
			return false
		}
	}
	return true
}

func (q *songOfTheElves) resistanceSupport(p *game.Player) int {
	return p81Attr(p, soeResistanceAttr)
}

func (q *songOfTheElves) addResistanceSupport(p *game.Player, amount int, key string) {
	done := map[string]bool{}
	if raw, ok := p.GetAttribute(soeIncitementsAttr).(string); ok {
		for _, part := range strings.Split(raw, ",") {
			if part != "" {
				done[part] = true
			}
		}
	}
	if done[key] {
		return
	}
	done[key] = true
	keys := make([]string, 0, len(done))
	for k := range done {
		keys = append(keys, k)
	}
	p.SetAttribute(soeIncitementsAttr, strings.Join(keys, ","))
	total := q.resistanceSupport(p) + amount
	if total > 80 {
		total = 80
	}
	p.SetAttribute(soeResistanceAttr, total)
	if total >= 80 && q.chapter(p) == 4 {
		p.SendMessage("The resistance has recruited 80 people. Report back to Elena.")
	}
}

// nativeProgress is nativeEarlyProgress: the cache varbit
// value for a saved stage, reading the same sub-state
// upstream reads where Go tracks it.
func (q *songOfTheElves) nativeProgress(value int, p *game.Player) int {
	switch value {
	case 10:
		return 2
	case 20:
		if p81Flag(p, soeDisguiseBriefed) {
			return 10
		}
		return 4
	case 30:
		progress := p81Attr(p, soeElenaEscapeAttr)
		if progress == 0 {
			progress = 18
		}
		if progress == 22 && p81Has(p, soeClearLiquidItem, 1) {
			return 24
		}
		return progress
	case 40:
		if p81Flag(p, soeBriefingAttr) {
			return 32
		}
		return 28
	case 50:
		return 40
	case 60:
		if p81Attr(p, soeWestKillsAttr) >= 10 {
			return 45
		}
		return 44
	case 70:
		return 46
	case 80:
		return 50
	case 90:
		return 56
	case 100:
		return 62
	case 110:
		return 64
	case 120:
		return 72
	case 130:
		return 90
	case 140:
		return 110
	case 150:
		recruited := p81Attr(p, soeRecruitedAttr)
		if (recruited & 3) == 3 {
			return 120
		}
		if recruited&2 != 0 {
			return 116
		}
		if recruited&1 != 0 {
			return 118
		}
		return 112
	case 160:
		if p81Flag(p, soeConfrontedAttr) {
			return 152
		}
		if p81Flag(p, soeTraitorAttr) {
			return 150
		}
		return 142
	case 170:
		if (p81Attr(p, soeRecruitedAttr) & 12) == 12 {
			return 164
		}
		return 160
	case 180:
		holes := p81Attr(p, soeCampHolesAttr) & 127
		placed := 0
		for holes != 0 {
			placed += holes & 1
			holes >>= 1
		}
		return 166 + placed*2
	case 190:
		late := p81Attr(p, soeLateChapterAttr)
		if late == 19 {
			if p81Flag(p, soeFragmentAttr) {
				return 188
			}
			return 186
		}
		if late >= 20 {
			if p81Flag(p, soeWarEndDoneAttr) {
				return 192
			}
			return 190
		}
		if p81Flag(p, soeCampDefenseDone) {
			return 184
		}
		return 180
	}
	return value
}

func (q *songOfTheElves) journal(p *game.Player, _ *Quest, _ int, _ *Row) []string {
	if q.quest.IsComplete(p) {
		return []string{"Prifddinas has been restored.", "The war against the Iorwerth Clan is over."}
	}
	if !q.quest.IsStarted(p) {
		return []string{"I can start this quest by talking to <col=800000>Edmond</col> at his home in <col=800000>East Ardougne</col>, north of the <col=800000>Flying Horse Inn</col>."}
	}
	names := []string{
		"Free Elena from the Ardougne prison.", "Disguise yourself as a Knight of Ardougne.",
		"Free Elena from the Ardougne prison.", "Meet the Ardougne resistance.",
		"Turn the people against King Lathas.", "Help the resistance overthrow the king.",
		"Fight the battle for East and West Ardougne.", "Confront Lord Iorwerth.",
		"Retreat to Lletya.", "Attend the first meeting.", "Visit Baxtorian Falls.",
		"Prepare to enter Prifddinas.", "Explore the Grand Library.",
		"Report back after the revelations.", "Recover the orb.",
		"Defend Lletya from the Iorwerth Clan.", "Help reunite the elven clans.",
		"Prepare at the dwarf camp.", "Seal the Underground Pass.",
		"Defeat the Fragment of Seren.", "Help rebuild Prifddinas.",
	}
	chapter := q.chapter(p)
	objective := names[0]
	if chapter >= 0 && chapter < len(names) {
		objective = names[chapter]
	}
	if chapter == 4 {
		return []string{objective + " (" + strconv.Itoa(q.resistanceSupport(p)) + "/80 recruited)"}
	}
	return []string{objective}
}

func soeChapterFor(variant string) int {
	for i, chapter := range soeChapters {
		if variant == chapter || strings.HasPrefix(variant, chapter+"-") {
			return i
		}
	}
	return -1
}

func (q *songOfTheElves) selectVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	name := ""
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	if q.quest.IsComplete(p) {
		entry, ok := soePostQuestDialogue[name]
		if !ok {
			return nil
		}
		for _, page := range event.Pages {
			if page.Page != entry[0] {
				continue
			}
			for _, variant := range page.Variants {
				if variant == entry[1] {
					return plugins.DialogueVariantOnPage(entry[0], entry[1])
				}
			}
		}
		return nil
	}
	var page *plugins.NpcDialoguePage
	for i := range event.Pages {
		if event.Pages[i].Page == soePage {
			page = &event.Pages[i]
		}
	}
	if page == nil {
		return nil
	}
	if q.stage(p) == 0 {
		if name != "Edmond" || !q.requirementsMet(p) {
			return nil
		}
		for _, variant := range page.Variants {
			if variant == "starting-out-talking-to-edmond" {
				return plugins.DialogueVariantOnPage(soePage, variant)
			}
		}
		return nil
	}
	chapter := q.chapter(p)
	var first, firstPlain string
	for _, variant := range page.Variants {
		if soeChapterFor(variant) != chapter {
			continue
		}
		if first == "" {
			first = variant
		}
		if firstPlain == "" && !strings.Contains(variant, "again") {
			firstPlain = variant
		}
	}
	if firstPlain != "" {
		return plugins.DialogueVariantOnPage(soePage, firstPlain)
	}
	if first != "" {
		return plugins.DialogueVariantOnPage(soePage, first)
	}
	return nil
}

func (q *songOfTheElves) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != soeStartHook {
		return
	}
	if q.quest.IsStarted(event.Player) {
		return
	}
	if !q.requirementsMet(event.Player) {
		q.explainRequirements(event.Player)
		return
	}
	q.quest.SetStage(event.Player, soeStageStarted)
}

func (q *songOfTheElves) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "H43Lmv":
		return p81Answer(soeWearingDisguise(p))
	case "H5jIPU":
		return p81Answer(p.Skills().MaxLevel(game.SkillDefence) >= 5)
	case "bQLjI3":
		return p81Answer(p.Skills().MaxLevel(game.SkillDefence) < 5)
	case "kiR0oJ":
		return p81Answer(p81Has(p, soeSilkItem, 1) && p81Has(p, soePurpleDyeItem, 1))
	case "Ne_wSN":
		return p81Answer(p81Has(p, soeClearLiquidItem, 1) || p81Has(p, soeSulphuricItem, 1))
	case "IqvKw7":
		for _, id := range soeChemicals {
			if id != soeClearLiquidItem && p81Has(p, id, 1) {
				return p81Answer(true)
			}
		}
		return p81Answer(false)
	case "3T9hP1":
		for _, id := range soeChemicals {
			if p81Has(p, id, 1) {
				return p81Answer(false)
			}
		}
		return p81Answer(true)
	case "_iv2oi":
		for _, id := range soeChemicals {
			if p81Has(p, id, 1) {
				return p81Answer(true)
			}
		}
		return p81Answer(false)
	}
	text := event.Text
	switch {
	case strings.Contains(text, "not wearing a mourner's outfit"):
		return p81Answer(!soeWearingMourner(p))
	case strings.Contains(text, "wearing Knight of Ardougne armour"):
		return p81Answer(soeWearingDisguise(p))
	case strings.Contains(text, "wearing a mourner's outfit"):
		return p81Answer(soeWearingMourner(p))
	case strings.Contains(text, "not wearing either"):
		return p81Answer(!soeWearingDisguise(p) && !soeWearingMourner(p))
	}
	for _, page := range event.Pages {
		if page.Page == soePage && strings.HasPrefix(text, "If the player") && !q.requirementsMet(p) {
			return p81Answer(false)
		}
	}
	return nil
}

func (q *songOfTheElves) recordElder(p *game.Player, bit int) {
	recruited := p81Attr(p, soeRecruitedAttr) | bit
	p.SetAttribute(soeRecruitedAttr, recruited)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(soeStageVarbit, q.nativeProgress(q.stage(p), p))
	}
	if (recruited&3) == 3 && q.chapter(p) == 14 {
		q.setChapter(p, 14)
		p.SendMessage("Lord Crwys and Lady Hefin are on their way to Lletya. Return to Baxtorian for the next part of the plan.")
	}
	if (recruited&15) == 15 && q.chapter(p) == 16 {
		q.setChapter(p, 17)
		p.SendMessage("The clan elders are reunited. Return to Baxtorian and help the dwarves prepare to seal the Pass.")
	}
}

func (q *songOfTheElves) sendIthellMeilyrVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	symbols := p81Attr(p, soeIthellSymbolsAttr)
	ithell := p81Attr(p, soeIthellStageAttr)
	if symbols == 31 {
		ithell = 2
	}
	if p81Flag(p, soeIthellStatueAttr) {
		ithell = 3
	}
	if p81Flag(p, soeIthellRecruited) {
		ithell = 4
	}
	sender.SendVarbit(soeIthellVarbit, ithell)
	sender.SendVarbit(soeMeilyrVarbit, p81Attr(p, soeMeilyrClueAttr))
	for i, varbit := range []int{9041, 9039, 9040, 9038, 9037} {
		value := 0
		if symbols&(1<<i) != 0 {
			value = 2
		} else if ithell > 0 {
			value = 1
		}
		sender.SendVarbit(varbit, value)
	}
}

func (q *songOfTheElves) meilyrClueItem(p *game.Player) int {
	step := p81Attr(p, soeMeilyrClueAttr)
	if step < 1 {
		step = 1
	}
	if step > 4 {
		step = 4
	}
	return soeMeilyrClueItems[step-1]
}

func (q *songOfTheElves) giveMeilyrClue(p *game.Player, event *game.NpcDialogueActionEvent) bool {
	if q.chapter(p) != 16 {
		return false
	}
	itemID := q.meilyrClueItem(p)
	if !p81Has(p, itemID, 1) {
		if p81FreeSlots(p) < 1 {
			if event != nil {
				event.Handled = true
			}
			p.SendMessage("You need an empty inventory slot before you can take the clue scroll.")
			return false
		}
		p81Give(p, itemID, 1)
		if event != nil {
			event.Box = &game.NpcDialogueBox{Items: []int{itemID}}
		}
	}
	if p81Attr(p, soeMeilyrClueAttr) < 1 {
		p.SetAttribute(soeMeilyrClueAttr, 1)
	}
	q.sendIthellMeilyrVarbits(p)
	return true
}

func (q *songOfTheElves) spawnBoss(p *game.Player, id int, loc game.Location) *game.NPC {
	if existing := q.boss[p]; existing != nil && existing.IsRegistered() {
		return existing
	}
	npc := p81SpawnOwner(q.api, id, loc, p)
	if npc == nil {
		return nil
	}
	npc.SetMultiCombat(true)
	q.boss[p] = npc
	return npc
}

func (q *songOfTheElves) startFragmentBattle(p *game.Player) bool {
	boss := q.spawnBoss(p, soeFragmentID, game.Location{X: 3294, Y: 5918, Z: 1})
	if boss == nil {
		p.SendMessage("The Fragment of Seren could not be reached. Return to Arianwyn and try again.")
		return false
	}
	p.SetAttribute(soeFragmentAttr, false)
	p81Move(p, game.Location{X: 3294, Y: 5918, Z: 1})
	p.SendMessage("The Fragment of Seren emerges. Watch for its teleport, true echo, healing whirlwinds, and devastating blast.")
	return true
}

func (q *songOfTheElves) startArianwynBattle(p *game.Player) bool {
	if !p81Flag(p, soeTraitorAttr) || q.chapter(p) != 15 {
		return false
	}
	boss := q.spawnBoss(p, soeArianwynBossID, game.Location{X: 2353, Y: 3173, Z: 0})
	if boss == nil {
		p.SendMessage("Arianwyn cannot be reached in the chaos. Speak to him again to try.")
		return false
	}
	p81Move(p, game.Location{X: 2351, Y: 3172, Z: 0})
	p.SendMessage("Arianwyn attacks with a bow. Protect from Range blocks his normal arrows; avoid the orange arrow's marked tile.")
	return true
}

func (q *songOfTheElves) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if q.boss[p] != nil && event.NPC == q.boss[p] {
		delete(q.boss, p)
	}
	switch event.NpcID {
	case soeFragmentID:
		if q.chapter(p) != 19 {
			return
		}
		p.SetAttribute(soeFragmentAttr, true)
		p81Move(p, game.Location{X: 3278, Y: 5918, Z: 1})
		q.rt.startTranscript(p, soeLordIorwerthID, soePage, "the-fragment-of-seren-the-fragment-defeated", nil)
	case soeArianwynBossID:
		if q.chapter(p) != 15 {
			return
		}
		p81Move(p, game.Location{X: 2353, Y: 3172, Z: 0})
		q.rt.startTranscript(p, 7780, soePage, "after-the-attack-a-rebellion-divided", nil)
	}
}

func (q *songOfTheElves) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Action == "recruit-resistance" && q.chapter(p) == 4 {
		event.Handled = true
		name := event.DefinitionName
		if name == "Baker" && event.NPCID == soeBakerWestID {
			name = "Western baker"
		} else if name == "Baker" && event.NPCID == soeBakerEastID {
			name = "Eastern baker"
		}
		loc := p.Location()
		west := loc.X < 2570
		if loc.X < 2430 || loc.X > 2700 || loc.Y < 3250 || loc.Y > 3400 {
			return
		}
		if west && !soeWearingMourner(p) || !west && !soeWearingDisguise(p) {
			return
		}
		amount := soeCitizenSupport[name]
		if amount == 0 {
			return
		}
		citizen := strings.ToLower(name)
		if name == "Aemad" || name == "Kortan" {
			citizen = "general-store"
		}
		side := "east"
		if west {
			side = "west"
		}
		q.addResistanceSupport(p, amount, "npc:"+side+":"+citizen)
		return
	}
	if q.quest.IsComplete(p) {
		return
	}
	if event.Kind == "message" && event.StepID == "zc7ehX" && q.chapter(p) == 14 {
		p.SetAttribute(soeYsgawynReturnAttr, true)
	}
	switch event.StepID {
	case "_moa2Q":
		if p81Has(p, soeSteelHelmItem, 1) && p81Has(p, soeRedDyeItem, 1) {
			p81Delete(p, soeSteelHelmItem, 1)
			p81Delete(p, soeRedDyeItem, 1)
			p81Give(p, soeKnightHelmItem, 1)
		}
	case "I5Jusz":
		if p81Has(p, soeSteelBodyItem, 1) && p81Has(p, soeTabardItem, 1) {
			p81Delete(p, soeSteelBodyItem, 1)
			p81Delete(p, soeTabardItem, 1)
			p81Give(p, soeKnightBodyItem, 1)
		}
	case "tNiXqt", "0nVxB-":
		if p81Flag(p, soeTabardPaidAttr) {
			return
		}
		if !p81Has(p, soeSilkItem, 1) || !p81Has(p, soePurpleDyeItem, 1) {
			event.Handled = true
			event.End = true
			p.SendMessage("You need some silk and some purple dye for Alrena to make the tabard.")
			return
		}
		p81Delete(p, soeSilkItem, 1)
		p81Delete(p, soePurpleDyeItem, 1)
		p.SetAttribute(soeTabardPaidAttr, true)
	case "Y45282", "bGd6H8":
		if !p81Flag(p, soeTabardPaidAttr) {
			return
		}
		p.SetAttribute(soeTabardPaidAttr, false)
		p81Give(p, soeTabardItem, 1)
	case "QMXa3C", "taCC98":
		anyChemical := false
		for _, id := range soeChemicals {
			if p81Has(p, id, 1) {
				anyChemical = true
			}
		}
		if !anyChemical && p81FreeSlots(p) < 1 {
			event.Handled = true
			p.SendMessage("Make room in your inventory before taking a chemical.")
			return
		}
		if event.StepID == "taCC98" {
			for _, id := range soeChemicals {
				p81Delete(p, id, p.Inventory().GetAmount(id))
			}
		}
		chemical := p81Attr(p, soeChemicalChoiceAttr)
		if chemical == 0 {
			chemical = soeClearLiquidItem
		}
		if !p81Has(p, chemical, 1) {
			p81Give(p, chemical, 1)
		}
		p.SetAttribute(soeChemicalChoiceAttr, 0)
		if chemical == soeClearLiquidItem && q.chapter(p) == 2 {
			p.SetAttribute(soeElenaEscapeAttr, 24)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(soeStageVarbit, 24)
			}
		}
	case "PZ3EOG":
		p81Delete(p, soeClearLiquidItem, 1)
		p81Delete(p, soeSulphuricItem, 1)
		p.SetAttribute(soeElenaEscapeAttr, 26)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(soeStageVarbit, 26)
		}
	}
	if amount, ok := soeFireSupport[event.StepID]; ok && q.chapter(p) == 4 && soeWearingMourner(p) {
		q.addResistanceSupport(p, amount, "fire:"+event.StepID)
	}
	if event.Kind == "message" {
		itemByMessage := map[string]int{
			"5Ndx0y": soeOdeItem, "eS601c": soeCrystalSeedItem,
			"0lNCRc": soeElderCadItem, "edE31_": soeCrystalItem,
			"_Q1RaJ": soeOrbItem,
		}
		if itemID, ok := itemByMessage[event.StepID]; ok {
			if p81FreeSlots(p) > 0 && !p81Has(p, itemID, 1) {
				p81Give(p, itemID, 1)
				event.Box = &game.NpcDialogueBox{Items: []int{itemID}}
			} else if p81FreeSlots(p) == 0 {
				event.Handled = true
				p.SendMessage("You need an empty inventory slot before you can take that.")
			}
		}
		switch event.StepID {
		case "vh7Q_s":
			q.giveMeilyrClue(p, event)
		case "ITn7ep":
			if q.chapter(p) == 11 {
				p81Delete(p, soeRuniteBarItem, 1)
			}
		case "koxQh3":
			p.SetAttribute(soeRevelationsAttr, true)
		case "XhOxpi":
			p81Move(p, game.Location{X: 2353, Y: 3172, Z: 0})
			q.setChapter(p, 15)
			q.rt.startTranscript(p, soeMawrthID, soePage, "attack-on-lletya-a-village-on-fire", nil)
		case "UNrb5z":
			q.recordElder(p, 1)
		case "K9K0W4":
			q.recordElder(p, 2)
		case "U-Vihn":
			p.SetAttribute(soeIthellRecruited, true)
			q.recordElder(p, 4)
			q.sendIthellMeilyrVarbits(p)
		case "S3ME_F":
			p81Delete(p, q.meilyrClueItem(p), 1)
			q.recordElder(p, 8)
			q.sendIthellMeilyrVarbits(p)
		case "gBRsQm":
			if !p81Has(p, soeExplosiveItem, 1) && p81FreeSlots(p) < 1 {
				event.Handled = true
				p.SendMessage("You need one empty inventory slot for Elena's stackable explosive potions.")
				return
			}
			if !p81Has(p, soeExplosiveItem, 1) {
				p81Give(p, soeExplosiveItem, 7)
			}
			event.Box = &game.NpcDialogueBox{Items: []int{soeExplosiveItem}}
			p.SetAttribute(soeCampExplosivesAttr, 7)
			p.SendMessage("You take seven explosive potions from Elena.")
		}
		if chapter, ok := soeActionChapter[event.StepID]; ok {
			q.setChapter(p, chapter)
		}
		return
	}
	if chapter, ok := soeActionChapter[event.StepID]; ok &&
		(event.StepID != "jtPiC1" || soeWearingDisguise(p)) {
		q.setChapter(p, chapter)
	}
	switch event.StepID {
	case "UeAKgA":
		p81Move(p, game.Location{X: 3050, Y: 4485, Z: 0})
		p81SpawnOwner(q.api, 8897, game.Location{X: 3051, Y: 4485, Z: 0}, p)
	case "v3r3p_", "D1wXY6":
		p81Move(p, game.Location{X: 2353, Y: 3172, Z: 0})
	case "o4CmGU":
		p81Delete(p, soeOrbItem, p.Inventory().GetAmount(soeOrbItem))
		q.setChapter(p, 15)
	case "eIlh1C":
		p.SetAttribute(soeTraitorAttr, true)
		q.setChapter(p, 15)
	case "9yLw8T":
		q.setChapter(p, 15)
	case "6nBDUf":
		q.setChapter(p, 16)
	case "xfnkES":
		event.Handled = true
		q.setChapter(p, 19)
		q.startFragmentBattle(p)
	case "YAPX-R":
		event.Handled = true
		q.setChapter(p, 19)
	case "FK0kOz":
		q.setChapter(p, 19)
		p.SendMessage("Lord Iorwerth and Arianwyn have entered the Temple of Light. Follow them through the Underground Pass.")
	case "yR9ETJ":
		if p81Flag(p, soeFragmentAttr) {
			q.setChapter(p, 20)
			p81Move(p, game.Location{X: 2241, Y: 3266, Z: 0})
			event.Handled = true
			q.rt.startTranscript(p, soeArianwynID, soePage, "the-war-s-end-arianwyn-atones", nil)
		}
	case "eOtNFO":
		q.setChapter(p, 12)
	case "W-ainS":
		if !p81Flag(p, soeFragmentAttr) || q.chapter(p) != 20 || !p81Flag(p, soeWarEndDoneAttr) {
			event.Handled = true
			p.SendMessage("Finish Arianwyn's farewell before speaking with Baxtorian to end the quest.")
			return
		}
		q.quest.Complete(p, CompleteOptions{})
	}
}

func (q *songOfTheElves) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	name := strings.ToLower(event.DefinitionName)
	chapter := q.chapter(p)
	if chapter == 12 && event.Option == "Yes" && name == "lord ieuan amlodd" {
		if p81FreeSlots(p) < 6 {
			p.SendMessage("You need at least six free inventory spaces before entering the Grand Library.")
			return
		}
		p81Move(p, game.Location{X: 2623, Y: 6144, Z: 0})
		p.SendMessage("You enter the Grand Library. Its doors seal behind you; find the Seal of the Forgotten in the central chamber.")
		return
	}
	if chapter == 14 && name == "baxtorian" {
		if event.Option == "How do I find Lord Crwys?" {
			p.SetAttribute(soeCrwysClueAttr, true)
		}
		if event.Option == "How do I find Lady Hefin?" {
			p.SetAttribute(soeHefinClueAttr, true)
		}
	}
	if chapter == 16 && name == "baxtorian" {
		if event.Option == "What's Lady Ithell's clue?" {
			if p81Attr(p, soeIthellStageAttr) < 1 {
				p.SetAttribute(soeIthellStageAttr, 1)
			}
			q.sendIthellMeilyrVarbits(p)
		} else if event.Option == "What's Lady Meilyr's clue?" {
			q.giveMeilyrClue(p, nil)
		}
	}
	if event.Option == "Climb through it." && chapter >= 3 && chapter <= 6 {
		loc := p.Location()
		if loc.X >= 2522 && loc.X <= 2541 && loc.Y >= 3320 && loc.Y <= 3344 {
			p81Move(p, game.Location{X: 2537, Y: 9745, Z: 0})
			if chapter == 3 {
				p.SetAttribute(soeBriefingAttr, true)
			}
		}
		return
	}
	chemical := map[string]int{
		"The thin blue liquid.":   soeBlueLiquidItem,
		"The light green powder.": soeGreenPowderItem,
		"The thick clear liquid.": soeClearLiquidItem,
		"The dark red powder.":    soeRedPowderItem,
	}[event.Option]
	if chemical != 0 && chapter == 2 {
		p.SetAttribute(soeChemicalChoiceAttr, chemical)
	}
}

func (q *songOfTheElves) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.chapter(p) == 20 && !p81Flag(p, soeWarEndDoneAttr) &&
		event.Text == "And I you. Farewell friend." {
		event.After = func() { p.SetAttribute(soeWarEndDoneAttr, true) }
	}
	if q.chapter(p) == 1 && (event.NPCID == soeEdmondID || event.NPCID == soeEdmond2ID) {
		if strings.HasPrefix(event.Text, "My wife should be able to help you with the tabard.") {
			event.After = func() { p.SetAttribute(soeDisguiseBriefed, true) }
		} else if soeWearingDisguise(p) && strings.Contains(event.Text, "Now get yourself down to the prison") {
			event.After = func() { q.setChapter(p, 2) }
		}
	}
	if q.chapter(p) == 2 && event.Text == "Okay, I'll be back soon." &&
		p81Attr(p, soeElenaEscapeAttr) == 20 {
		event.After = func() {
			p.SetAttribute(soeElenaEscapeAttr, 22)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(soeStageVarbit, q.nativeProgress(q.stage(p), p))
			}
		}
	}
	if q.chapter(p) == 15 && event.Text == "So be it." &&
		strings.ToLower(event.DefinitionName) == "arianwyn" {
		event.After = func() {
			if q.chapter(p) != 15 || !p81Flag(p, soeTraitorAttr) || p81Flag(p, soeConfrontedAttr) {
				return
			}
			p.SetAttribute(soeConfrontedAttr, true)
			q.startArianwynBattle(p)
		}
	}
}

// talkCitizen grants resistance support on Talk-to in the
// correct outfit and falls through to the dialogue (see
// the file header gap note).
func (q *songOfTheElves) talkCitizen(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || q.chapter(event.Player) != 4 {
		return false
	}
	p := event.Player
	name := event.DefinitionName
	if name == "Baker" && event.NpcID == soeBakerWestID {
		name = "Western baker"
	} else if name == "Baker" && event.NpcID == soeBakerEastID {
		name = "Eastern baker"
	}
	amount := soeCitizenSupport[name]
	if amount == 0 {
		return false
	}
	loc := event.Location
	west := loc.X < 2570
	if loc.X < 2430 || loc.X > 2700 || loc.Y < 3250 || loc.Y > 3400 {
		return false
	}
	if west && !soeWearingMourner(p) || !west && !soeWearingDisguise(p) {
		return false
	}
	citizen := strings.ToLower(name)
	if name == "Aemad" || name == "Kortan" {
		citizen = "general-store"
	}
	side := "east"
	if west {
		side = "west"
	}
	q.addResistanceSupport(p, amount, "npc:"+side+":"+citizen)
	return false
}

func (q *songOfTheElves) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := p81OptionOf(event)
	// Pillar of Light (Phase 219): claimed from Mourning's
	// End Part II while this quest is in progress.
	if event.ObjectID == soePillarOfLightLoc &&
		q.quest.IsStarted(p) && !q.quest.IsComplete(p) {
		event.Handled = true
		p.SendMessage("The pillar hums with the Temple of Light's power. Your business here is with the elves, not the crystal.")
		return
	}
	// Ithell symbols.
	if q.chapter(p) == 16 && option == "touch" && p81Attr(p, soeIthellStageAttr) >= 1 {
		for i, symbol := range soeIthellSymbols {
			if event.Location.X != symbol.x || event.Location.Y != symbol.y ||
				event.Location.Z != symbol.z ||
				(event.ObjectID != symbol.id && event.ObjectID != 35878 && event.ObjectID != 35879) {
				continue
			}
			event.Handled = true
			mask := p81Attr(p, soeIthellSymbolsAttr)
			if mask&(1<<i) != 0 {
				p.SendMessage("You have already absorbed the knowledge from this symbol.")
				return
			}
			next := mask | (1 << i)
			p.SetAttribute(soeIthellSymbolsAttr, next)
			if next == 31 {
				p.SetAttribute(soeIthellStageAttr, 2)
				q.rt.startTranscript(p, 0, soePage, "after-the-attack-finding-lady-ithell-touching-the-final-symbol", nil)
			} else {
				q.rt.startTranscript(p, 0, soePage, "after-the-attack-finding-lady-ithell-touching-the-symbols", nil)
			}
			q.sendIthellMeilyrVarbits(p)
			return
		}
	}
	// Ithell statue at the Lletya well.
	if q.chapter(p) == 16 && (option == "build" || option == "construct") &&
		p81Attr(p, soeIthellStageAttr) >= 2 &&
		event.Location.X == 2337 && (event.Location.Y == 3170 || event.Location.Y == 3171) {
		event.Handled = true
		if p81Flag(p, soeIthellStatueAttr) {
			p.SendMessage("The statue is already complete.")
			return
		}
		if !p81Has(p, soeLimestoneItem, 8) || !p81Has(p, soeHammerItem, 1) {
			p.SendMessage("You need a saw, a hammer, and eight limestone bricks to build Lady Ithell's statue.")
			return
		}
		p81Delete(p, soeLimestoneItem, 8)
		p.SetAttribute(soeIthellStatueAttr, true)
		q.sendIthellMeilyrVarbits(p)
		p81SpawnOwner(q.api, soeKelynID, game.Location{X: 2334, Y: 3169, Z: 0}, p)
		p.SendMessage("You build Lady Ithell's statue from the plans. Speak to Kelyn.")
		return
	}
	// Lletya children (chapter 15).
	if q.chapter(p) == 15 && option == "search" {
		if event.ObjectID == 8768 && event.Location.X == 2340 && event.Location.Y == 3158 {
			event.Handled = true
			if q.rt.startTranscript(p, soeEoinID, soePage, "attack-on-lletya-a-village-on-fire-finding-eoin", nil) {
				p.SetAttribute(soeChildrenAttr, 1)
			}
			return
		}
		if (event.ObjectID == 5609 || event.ObjectID == 5610) && event.Location.Z == 1 {
			event.Handled = true
			if p81Attr(p, soeChildrenAttr) < 1 {
				p.SendMessage("You hear movement in the pots upstairs, but should search the table downstairs first.")
				return
			}
			if q.rt.startTranscript(p, soeIonaID, soePage, "attack-on-lletya-a-village-on-fire-finding-iona", nil) {
				p.SetAttribute(soeChildrenAttr, 2)
				p.SetAttribute(soeTraitorAttr, true)
				p.SendMessage("Take the children back to Mawrth in the village square.")
			}
			return
		}
	}
}

func (q *songOfTheElves) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == soeTinderboxItem && q.chapter(p) == 4 {
		loc := event.Location
		switch {
		case loc.X >= 2628 && loc.X <= 2637 && loc.Y >= 3384 && loc.Y <= 3388:
			event.Handled = true
			if !soeWearingDisguise(p) {
				p.SendMessage("You should wear your Knight of Ardougne disguise before setting the sacks on fire.")
				return
			}
			q.addResistanceSupport(p, 4, "fire:east-farm")
			p.SendMessage("You set the grain sacks on fire, upsetting the farmers.")
		case loc.X >= 2600 && loc.X <= 2700 && loc.Y >= 3200 && loc.Y <= 3400:
			event.Handled = true
			if !soeWearingDisguise(p) {
				p.SendMessage("You should wear your Knight of Ardougne disguise before setting the fish barrels on fire.")
				return
			}
			q.addResistanceSupport(p, 4, "fire:east-docks")
			p.SendMessage("You set the fish barrels on fire, upsetting the dock workers.")
		}
		return
	}
	if event.ItemID == soeExplosiveItem && q.chapter(p) == 18 {
		event.Handled = true
		holes := p81Attr(p, soeCampHolesAttr)
		placed := 0
		for h := holes & 127; h != 0; h >>= 1 {
			placed += h & 1
		}
		if placed >= 7 {
			p.SendMessage("All seven explosive holes are filled.")
			return
		}
		p81Delete(p, soeExplosiveItem, 1)
		p.SetAttribute(soeCampHolesAttr, holes|(1<<placed))
		p.SendMessage("You place an explosive potion in the hole.")
	}
}

func (q *songOfTheElves) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := strings.ToLower(event.Option)
	if option == "dig" && event.ItemID == soeSpadeItem && q.chapter(p) == 16 &&
		p81Has(p, q.meilyrClueItem(p), 1) {
		step := p81Attr(p, soeMeilyrClueAttr)
		if step < 1 || step > len(soeMeilyrDigSpots) {
			return
		}
		spot := soeMeilyrDigSpots[step-1]
		loc := p.Location()
		if loc.X != spot.x || loc.Y != spot.y || loc.Z != 0 {
			return
		}
		event.Handled = true
		p81Delete(p, q.meilyrClueItem(p), 1)
		next := step + 1
		if next > 4 {
			next = 4
		}
		p.SetAttribute(soeMeilyrClueAttr, next)
		p81Give(p, q.meilyrClueItem(p), 1)
		q.sendIthellMeilyrVarbits(p)
		p.SendMessage(spot.message)
		return
	}
	if option == "read" && q.chapter(p) == 16 {
		for i, id := range soeMeilyrClueItems {
			if event.ItemID == id && p81Has(p, id, 1) {
				event.Handled = true
				p.SendMessage(soeMeilyrClueText[i])
				return
			}
		}
	}
}

func (q *songOfTheElves) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.sendIthellMeilyrVarbits(p)
	if q.chapter(p) == 20 && p81Flag(p, soeFragmentAttr) && !q.quest.IsComplete(p) &&
		!p81Flag(p, soeWarEndDoneAttr) {
		p81Move(p, game.Location{X: 2241, Y: 3266, Z: 0})
		q.rt.startTranscript(p, soeArianwynID, soePage, "the-war-s-end-arianwyn-atones", nil)
	}
}

func registerSongOfTheElves(rt *runtime, api *plugins.Api) *songOfTheElves {
	q := &songOfTheElves{rt: rt, api: api, boss: map[*game.Player]*game.NPC{}}
	for _, attr := range []string{
		soeChemicalChoiceAttr, soeTabardPaidAttr, soeIncitementsAttr,
		soeResistanceAttr, soeBriefingAttr, soeLateChapterAttr,
		soeWarEndDoneAttr, soeRecruitedAttr, soeFragmentAttr,
		soeDisguiseBriefed, soeElenaEscapeAttr, soeIthellSymbolsAttr,
		soeIthellStatueAttr, soeIthellStageAttr, soeIthellRecruited,
		soeMeilyrClueAttr, soeCrwysClueAttr, soeHefinClueAttr,
		soeCampExplosivesAttr, soeCampHolesAttr, soeTraitorAttr,
		soeConfrontedAttr, soeChildrenAttr, soeRevelationsAttr,
		soeYsgawynReturnAttr, soeWestKillsAttr, soeCampDefenseDone,
	} {
		api.PersistAttribute(attr)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "song_of_the_elves", Name: soePage,
		VarpID: soeVarpID, HasVarp: true,
		VarbitID: soeStageVarbit, HasVarbit: true,
		VarbitValue:     func(stage int, p *game.Player) int { return q.nativeProgress(stage, p) },
		StartedValue:    intPtr(soeStageStarted),
		CompletionValue: intPtr(soeStageComplete),
		QuestPoints:     4,
		OtherRewards: []string{
			"40,000 XP in Agility, Construction, Farming, Herblore, Hunter, Mining, Smithing and Woodcutting",
			"Access to Prifddinas",
			"Ability to change your respawn point to Prifddinas",
		},
		BuildJournal: q.journal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			for _, req := range soeRequiredSkills {
				p.Skills().AddExperienceWithMultipliers(req.skill, 40000, true)
			}
		},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	// Phase 207: claim Arianwyn from Mourning's End
	// Part II while this quest is in progress, so its
	// chapter dialogue plays (ME2 fallthrough contract).
	api.OnCustomEvent("quest-song-of-the-elves:claim-arianwyn",
		func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p != nil && q.quest.IsStarted(p) &&
				!q.quest.IsComplete(p) {
				req["fallthrough"] = true
			}
		})
	// Phase 219: claim the Pillar of Light from Mourning's
	// End Part II while this quest is in progress.
	api.OnCustomEvent("song-of-the-elves:claims-light-pillar",
		func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p != nil && q.quest.IsStarted(p) &&
				!q.quest.IsComplete(p) {
				req["claimed"] = true
			}
		})
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnObjectInteraction(q.handleObject)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(q.handleItemAction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(q.boss, event.Player)
		}
	})
	citizens := make([]string, 0, len(soeCitizenSupport)+1)
	for name := range soeCitizenSupport {
		if name != "Western baker" && name != "Eastern baker" {
			citizens = append(citizens, name)
		}
	}
	citizens = append(citizens, "Baker")
	api.OnNpcsInteraction(citizens, map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkCitizen,
	})
	return q
}
