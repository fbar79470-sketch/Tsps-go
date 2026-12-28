package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Perilous Moons (members), ported from
// PerilousMoons.Quest.js (~2,186 lines).
//
// Stages are the cache's own (varbit 9819 "pmoon_quest",
// varp 4144 bits 0-5): 0 not started, 2 accepted (kill
// the sulphur nagua), 4 nagua dealt with, 5 city access,
// 6 inside Cam Torum, 7 enter Neypotzli, 8 talk to the
// trio, 10 camps, 12 camps reported, 15 talismans, 16
// enchanted, 17 infused, 18 return to Neypotzli, 19
// Eyatlalli found, 23 gather ritual items, 27 ritual,
// 28/29 fighting the Moons, 30 all three defeated, 31
// finishing line, 36 complete.
//
// Requirements: 48 Slayer, 20 Hunter, 20 Fishing, 20
// Runecraft, 10 Construction and Twilight's Promise
// (unregistered prerequisite fails closed).
// Rewards: 2 Quest Points; 40,000 Slayer, 5,000
// Runecraft/Hunter/Fishing XP; Neypotzli, the Moons of
// Peril and lesser nagua Slayer tasks.
//
// Gaps / approximations (fail closed, named):
//   - The camp-phase cavern copies (private instances),
//     entrance fades/camera work and the Eclipse meeting
//     camera track are not reproduced: entrances teleport
//     to the captured landings in the real map, and camp
//     building is the persisted camp mask + sibling
//     varbits, with no loc_add/loc_del scenery swap.
//     Anti-softlock: every step is reachable in the real
//     Neypotzli instead of only inside a copy.
//   - The Moons themselves are the MoonsOfPeril boss
//     plugin's. This quest answers
//     "moons-of-peril:can-enter" / "camps-open" and
//     counts "moons-of-peril:killed"; if that plugin is
//     absent, killing a Moon NPC directly (blood/blue/
//     eclipse ids below) also counts, so the ritual
//     stage cannot soft-lock waiting for the event.
//   - Moss lizard trapping is single-step per rock/bush
//     (upstream approximation kept); the trap varbit is
//     sent, not read. Supply crates/saplings/fishing
//     before the camps are guarded by Jessamine's line.
//   - The talisman Locate pull messages are plain system
//     messages with the captured target tile; no sounds.

const (
	perilPage      = "Perilous Moons"
	perilStartHook = "quest:perilous-moons:start"

	perilVarp         = 4144
	perilVarbitStage  = 9819
	perilVarbitMurals = 9823
	perilVarbitEyat   = 16624
	perilVarbitTrap   = 9871

	perilStageStarted   = 2
	perilStageNagua     = 4
	perilStageCityOpen  = 5
	perilStageInCity    = 6
	perilStageInNey     = 7
	perilStageTrio      = 8
	perilStageCamps     = 10
	perilStageCampsDone = 12
	perilStageTalismans = 15
	perilStageEnchanted = 16
	perilStageInfused   = 17
	perilStageLocate    = 18
	perilStageEyatFound = 19
	perilStageGather    = 23
	perilStageRitual    = 27
	perilStageMoons     = 28
	perilStageMoonsDone = 30
	perilStageFinished  = 31
	perilStageComplete  = 36

	perilAttalaNPC     = 12861
	perilAttalaCityNPC = 13099
	perilZumaNPC       = 12860
	perilZumaAltNPC    = 13347
	perilJessNPC       = 12862
	perilJessCityNPC   = 12865
	perilEyatNPC       = 12869
	perilNahtaNPC      = 13036
	perilBlacksmithNPC = 13038
	perilNaguaNPC      = 12879

	perilWaterTalisman   = 1444
	perilEarthTalisman   = 1440
	perilEnchWater       = 28964
	perilEnchEarth       = 28965
	perilInfusedWater    = 28966
	perilInfusedEarth    = 28967
	perilSuppliesItem    = 28968
	perilLizardTailItem  = 28969
	perilBreamScalesItem = 28970
	perilGrubPasteItem   = 29079
	perilRawLizardItem   = 29076
	perilRawBreamItem    = 29216
	perilKnifeItem       = 946
	perilRopeItem        = 954
	perilHammerItem      = 2347
	perilSawItem         = 8794

	perilCampSpotObj = 50858
	perilSaplingObj  = 51365
	perilBushObj     = 51358
	perilRockObj     = 51359
	perilCratesObj   = 51371
	perilFishingObj  = 62193

	perilMoonBloodBit   = 1
	perilMoonEclipseBit = 2
	perilMoonBlueBit    = 4
	perilAllMoonsMask   = perilMoonBloodBit | perilMoonEclipseBit | perilMoonBlueBit
	perilTrioAttala     = 1
	perilTrioJess       = 2
	perilTrioZuma       = 4

	perilAttrCamps   = "perilous-moons:camps"
	perilAttrMurals  = "perilous-moons:murals"
	perilAttrMoons   = "perilous-moons:moons"
	perilAttrTrio    = "perilous-moons:trio-talked"
	perilAttrTraps   = "perilous-moons:traps-set"
	perilAttrEclipse = "perilous-moons:eclipse-cutscene"
	perilAttrFinish  = "perilous-moons:finish-talked"
)

var (
	perilAttalaIDs = map[int]bool{perilAttalaNPC: true, perilAttalaCityNPC: true}
	perilZumaIDs   = map[int]bool{perilZumaNPC: true, perilZumaAltNPC: true, 13363: true, 13365: true}
	perilJessIDs   = map[int]bool{perilJessNPC: true, perilJessCityNPC: true}
	perilEyatIDs   = map[int]bool{perilEyatNPC: true}
	perilCampBits  = []int{1, 2, 4}
	perilCampNames = []string{"Ancient Prison", "Earthbound Cavern", "Streambound Cavern"}
	// Moon boss NPC ids by mask bit (MoonsOfPeril content;
	// direct kills count as the anti-softlock fallback).
	perilMoonNPCBits = map[int]int{
		13003: perilMoonBloodBit,   // Blood Moon
		13004: perilMoonBlueBit,    // Blue Moon
		13005: perilMoonEclipseBit, // Eclipse Moon
	}
	perilEntranceObjects = map[int]bool{
		51375: true, 51376: true, 51377: true, 51378: true,
	}
	perilLocateTile  = game.Location{X: 1485, Y: 9694, Z: 0}
	perilNeyLanding  = game.Location{X: 1440, Y: 9615, Z: 1}
	perilCityLanding = game.Location{X: 1439, Y: 9509, Z: 1}
	perilSurfaceTile = game.Location{X: 1435, Y: 3128, Z: 0}
)

type perilousMoons struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (q *perilousMoons) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *perilousMoons) setStage(p *game.Player, stage int) {
	if q.stage(p) < stage {
		q.quest.SetStage(p, stage)
	}
	q.syncVarbits(p)
}

func (q *perilousMoons) campsBuilt(p *game.Player) int {
	n := 0
	for _, bit := range perilCampBits {
		if p81Attr(p, perilAttrCamps)&bit != 0 {
			n++
		}
	}
	return n
}

func (q *perilousMoons) allMoonsDead(p *game.Player) bool {
	return p81Attr(p, perilAttrMoons)&perilAllMoonsMask == perilAllMoonsMask
}

func (q *perilousMoons) meetsRequirements(p *game.Player) bool {
	if p == nil {
		return false
	}
	s := p.Skills()
	return s.MaxLevel(game.SkillSlayer) >= 48 &&
		s.MaxLevel(game.SkillHunter) >= 20 &&
		s.MaxLevel(game.SkillFishing) >= 20 &&
		s.MaxLevel(game.SkillRunecrafting) >= 20 &&
		s.MaxLevel(game.SkillConstruction) >= 10 &&
		k132aQuestComplete(q.rt, p, "twilights_promise")
}

func (q *perilousMoons) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(perilVarbitMurals, p81Attr(p, perilAttrMurals)&0x3)
	for i, bit := range perilCampBits {
		v := 0
		if p81Attr(p, perilAttrCamps)&bit != 0 {
			v = 1
		}
		sender.SendVarbit(9820+i, v)
	}
	if q.stage(p) < perilStageComplete {
		moons := p81Attr(p, perilAttrMoons)
		for bit, varbit := range map[int]int{
			perilMoonBloodBit: 9858, perilMoonBlueBit: 9859, perilMoonEclipseBit: 9860,
		} {
			v := 0
			if moons&bit != 0 {
				v = 1
			}
			sender.SendVarbit(varbit, v)
		}
	}
	eyat := 0
	if q.stage(p) >= perilStageComplete {
		eyat = 1
	}
	sender.SendVarbit(perilVarbitEyat, eyat)
	sender.SendVarbit(perilVarbitTrap, p81Attr(p, perilAttrTraps))
}

func (q *perilousMoons) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, perilPage, variant, nil)
}

func (q *perilousMoons) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= perilStageComplete:
		return []string{
			"<str>I helped Attala, Zuma and Jessamine reach Neypotzli, built</str>",
			"<str>their camps and found Eyatlalli, the last of the old ones.</str>",
			"<str>I defeated the Blood, Blue and Eclipse Moons.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= perilStageMoonsDone:
		return []string{"<str>All three Moons are defeated.</str>", "",
			"I should talk to <col=800000>Jessamine</col> and <col=800000>Zuma</col>, then <col=800000>Eyatlalli</col>."}
	case stage >= perilStageRitual:
		return []string{"<str>The ritual has begun.</str>", "",
			"I must defeat the <col=800000>Blood</col>, <col=800000>Blue</col> and <col=800000>Eclipse Moons</col>."}
	case stage >= perilStageGather:
		return []string{"<str>Eyatlalli needs items for the ritual.</str>", "",
			"I should gather <col=800000>bream scales</col>, a <col=800000>moss lizard tail</col>",
			"and <col=800000>moonlight grub paste</col> in Neypotzli."}
	case stage >= perilStageLocate:
		return []string{"<str>Nahta and the blacksmith prepared the talismans.</str>", "",
			"I should use the infused talismans in <col=800000>Neypotzli</col> to locate Eyatlalli."}
	case stage >= perilStageTalismans:
		return []string{"<str>Jessamine gave me earth and water talismans.</str>", "",
			"<col=800000>Nahta</col> can enchant them and the <col=800000>blacksmith</col> can infuse them."}
	case stage >= perilStageCamps:
		lines := []string{"<str>The trio need camps in Neypotzli.</str>", ""}
		for i, name := range perilCampNames {
			state := "not built"
			if p81Attr(p, perilAttrCamps)&perilCampBits[i] != 0 {
				state = "built"
			}
			lines = append(lines, name+" camp - "+state)
		}
		return lines
	case stage >= perilStageTrio:
		return []string{"<str>I entered Neypotzli.</str>", "",
			"I should talk to <col=800000>Attala</col>, <col=800000>Zuma</col> and <col=800000>Jessamine</col>."}
	case stage >= perilStageCityOpen:
		return []string{"<str>I dealt with the sulphur nagua and may enter Cam Torum.</str>", "",
			"I should talk to <col=800000>Jessamine</col> in the city."}
	case stage >= perilStageStarted:
		return []string{"<str>Attala and Zuma asked for my help.</str>", "",
			"I should kill the <col=800000>sulphur nagua</col> outside Cam Torum."}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Attala</col> or <col=800000>Zuma</col>",
		"outside <col=800000>Cam Torum</col>.",
		"",
		"I need 48 Slayer, 20 Hunter, 20 Fishing, 20 Runecraft,",
		"10 Construction and Twilight's Promise.",
	}
}

func (q *perilousMoons) grantReward(p *game.Player, _ *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	p.Skills().AddExperiences(game.SkillSlayer, 40000)
	p.Skills().AddExperiences(game.SkillRunecrafting, 5000)
	p.Skills().AddExperiences(game.SkillHunter, 5000)
	p.Skills().AddExperiences(game.SkillFishing, 5000)
	q.syncVarbits(p)
}

func (q *perilousMoons) trioTalk(p *game.Player, bit int) {
	p.SetAttribute(perilAttrTrio, p81Attr(p, perilAttrTrio)|bit)
	if p81Attr(p, perilAttrTrio)&(perilTrioAttala|perilTrioJess|perilTrioZuma) ==
		(perilTrioAttala|perilTrioJess|perilTrioZuma) && q.stage(p) >= perilStageTrio {
		q.setStage(p, perilStageCamps)
	}
}

func (q *perilousMoons) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stage(ctx.Player)
	variant := ""
	switch {
	case perilAttalaIDs[npcID]:
		switch {
		case stage >= perilStageComplete:
			variant = "post-quest-dialogue-talking-to-attalla"
		case stage == 0:
			variant = "ruins-in-cam-torum-talking-to-zuma-or-attala"
		case stage >= perilStageStarted && stage < perilStageNagua:
			variant = "ruins-in-cam-torum-talking-to-zuma-or-attala-talking-to-either-again"
		case stage >= perilStageNagua && stage < perilStageCityOpen:
			q.setStage(p, perilStageCityOpen)
			variant = "ruins-in-cam-torum-returning-to-attala"
		case stage >= perilStageCityOpen && stage < perilStageTrio:
			variant = "ruins-in-cam-torum-talking-to-attala"
		case stage >= perilStageTrio && stage < perilStageCampsDone:
			q.trioTalk(p, perilTrioAttala)
			variant = "remnants-of-the-old-ones-talking-to-attala"
		case stage >= perilStageCampsDone && stage < perilStageEnchanted:
			variant = "remnants-of-the-old-ones-talking-to-attala-before-finishing-the-talismans"
		case stage >= perilStageEnchanted && stage < perilStageInfused:
			variant = "remnants-of-the-old-ones-talking-to-attala-after-getting-the-enchanted-talismans"
		case stage >= perilStageInfused && stage < perilStageLocate:
			q.setStage(p, perilStageLocate)
			variant = "remnants-of-the-old-ones-talking-to-attala-after-infusing-the-talismans"
		case stage >= perilStageRitual && stage < perilStageMoonsDone:
			variant = "the-moons-of-peril-talking-to-attala"
		case stage >= perilStageMoonsDone:
			variant = "finishing-up-talking-to-attala-after-defeating-the-moons"
		}
	case perilZumaIDs[npcID]:
		switch {
		case stage >= perilStageComplete:
			variant = "post-quest-dialogue-talking-to-zuma"
		case stage == 0:
			variant = "ruins-in-cam-torum-talking-to-zuma-or-attala"
		case stage >= perilStageStarted && stage < perilStageCityOpen:
			variant = "ruins-in-cam-torum-talking-to-zuma-or-attala-talking-to-either-again"
		case stage >= perilStageCityOpen && stage < perilStageTrio:
			variant = "ruins-in-cam-torum-talking-to-zuma"
		case stage >= perilStageTrio && stage < perilStageCampsDone:
			q.trioTalk(p, perilTrioZuma)
			variant = "remnants-of-the-old-ones-talking-to-zuma"
		case stage >= perilStageCampsDone && stage < perilStageEnchanted:
			variant = "remnants-of-the-old-ones-talking-to-zuma-before-finishing-the-talismans"
		case stage >= perilStageEnchanted && stage < perilStageInfused:
			variant = "remnants-of-the-old-ones-talking-to-zuma-after-enchanting-the-talismans"
		case stage >= perilStageInfused && stage < perilStageGather:
			variant = "remnants-of-the-old-ones-talking-to-zuma-after-talking-to-attala-about-the-infused-talismans"
		case stage >= perilStageMoonsDone:
			p.SetAttribute(perilAttrFinish, p81Attr(p, perilAttrFinish)|perilTrioZuma)
			variant = "finishing-up-talking-to-zuma-or-the-builders"
		}
	case perilJessIDs[npcID]:
		switch {
		case stage >= perilStageComplete:
			variant = "post-quest-dialogue-talking-to-jessamine"
		case stage >= perilStageCityOpen && stage < perilStageInNey:
			q.setStage(p, perilStageInNey)
			variant = "ruins-in-cam-torum-talking-to-jessamine"
		case stage >= perilStageInNey && stage < perilStageTrio:
			q.setStage(p, perilStageTrio)
			variant = "remnants-of-the-old-ones-talking-to-jessamine"
		case stage >= perilStageTrio && stage < perilStageCampsDone:
			q.trioTalk(p, perilTrioJess)
			if q.campsBuilt(p) >= 3 {
				q.setStage(p, perilStageCampsDone)
				variant = "remnants-of-the-old-ones-talking-to-jessamine-after-setting-up-all-three-camps"
			} else {
				variant = "remnants-of-the-old-ones-talking-to-jessamine-talking-to-jessamine-again"
			}
		case stage >= perilStageCampsDone && stage < perilStageTalismans:
			q.setStage(p, perilStageTalismans)
			if !p81Has(p, perilEarthTalisman, 1) {
				p81Give(p, perilEarthTalisman, 1)
			}
			if !p81Has(p, perilWaterTalisman, 1) {
				p81Give(p, perilWaterTalisman, 1)
			}
			variant = "remnants-of-the-old-ones-talking-to-jessamine-after-setting-up-all-three-camps"
		case stage >= perilStageTalismans && stage < perilStageEnchanted:
			variant = "remnants-of-the-old-ones-talking-to-jessamine-before-finishing-the-talismans"
		case stage >= perilStageEnchanted && stage < perilStageInfused:
			variant = "remnants-of-the-old-ones-talking-to-jessamine-after-enchanting-the-talismans"
		case stage >= perilStageInfused && stage < perilStageGather:
			variant = "remnants-of-the-old-ones-talking-to-jessamine-after-talking-to-attala-about-the-infused-talismans"
		case stage >= perilStageEyatFound && stage < perilStageGather:
			variant = "remnants-of-the-old-ones-talking-to-jessamine-after-meeting-eyatlalli"
		case stage >= perilStageRitual && stage < perilStageMoonsDone:
			variant = "the-moons-of-peril-talking-to-jessamine"
		case stage >= perilStageMoonsDone:
			p.SetAttribute(perilAttrFinish, p81Attr(p, perilAttrFinish)|perilTrioJess)
			variant = "finishing-up-talking-to-jessamine-after-defeating-the-moons"
		}
	case perilEyatIDs[npcID]:
		switch {
		case stage >= perilStageComplete:
			variant = "post-quest-dialogue-talking-to-eyatlalli"
		case stage >= perilStageMoonsDone:
			// Finishing route: Jessamine and Zuma first.
			if p81Attr(p, perilAttrFinish)&(perilTrioJess|perilTrioZuma) ==
				(perilTrioJess | perilTrioZuma) {
				q.setStage(p, perilStageFinished)
			}
			variant = "finishing-up-talking-to-eyatlalli-after-defeating-the-moons"
		case stage >= perilStageGather && stage < perilStageRitual:
			if q.hasRitualItems(p) {
				variant = "remnants-of-the-old-ones-talking-to-eyatlalli-with-the-items"
			} else {
				variant = "remnants-of-the-old-ones-talking-to-jessamine-after-meeting-eyatlalli-talking-to-eyatlalli-again"
			}
		case stage >= perilStageEyatFound:
			q.setStage(p, perilStageGather)
			variant = "remnants-of-the-old-ones-talking-to-jessamine-after-meeting-eyatlalli-talking-to-eyatlalli-again"
		}
	case npcID == perilNahtaNPC:
		if stage >= perilStageTalismans && stage < perilStageEnchanted {
			variant = "remnants-of-the-old-ones-talking-to-nahta"
		}
	case npcID == perilBlacksmithNPC:
		if stage >= perilStageEnchanted && stage < perilStageInfused {
			variant = "remnants-of-the-old-ones-talking-to-the-blacksmith"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(perilPage, variant)
}

func (q *perilousMoons) hasRitualItems(p *game.Player) bool {
	return p81Has(p, perilBreamScalesItem, 1) &&
		p81Has(p, perilLizardTailItem, 1) &&
		p81Has(p, perilGrubPasteItem, 1)
}

func (q *perilousMoons) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "fwVmLJ":
		return p81Answer(!q.meetsRequirements(p))
	case "90IfKT":
		return p81Answer(q.meetsRequirements(p))
	case "ZHVLKb", "TcJ6YB":
		return p81Answer(q.stage(p) >= perilStageNagua)
	case "lFcJjv":
		return p81Answer(false)
	case "PGSjVR", "x2SoCu", "yu3RG9", "5C8U-_", "CvjcoR", "6WrMq3":
		return p81Answer(p81FreeSlots(p) < 1)
	case "18rygm":
		return p81Answer(p81FreeSlots(p) >= 1)
	case "dsWeAo":
		return p81Answer(p81FreeSlots(p) == 1)
	case "ZEd02O":
		return p81Answer(p81FreeSlots(p) == 2)
	case "JnXWzC":
		return p81Answer(p81FreeSlots(p) >= 3)
	case "Ku2Wtl":
		return p81Answer(!p81Has(p, perilHammerItem, 1) && !p81Has(p, perilSawItem, 1))
	case "-s3dx2":
		return p81Answer(p81Has(p, perilHammerItem, 1) && !p81Has(p, perilSawItem, 1))
	case "EsUGwK":
		return p81Answer(!p81Has(p, perilWaterTalisman, 1))
	case "vW9v5h":
		return p81Answer(p81Attr(p, perilAttrMoons)&perilMoonBlueBit != 0)
	case "Az3yns":
		return p81Answer(p81Attr(p, perilAttrMoons)&perilMoonBloodBit != 0)
	case "6FlKDI":
		return p81Answer(p81Attr(p, perilAttrMoons)&perilMoonEclipseBit != 0)
	}
	return nil
}

func (q *perilousMoons) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != perilStartHook {
		return
	}
	if !perilAttalaIDs[event.NPCID] && !perilZumaIDs[event.NPCID] {
		return
	}
	p := event.Player
	if q.stage(p) != 0 || !q.meetsRequirements(p) {
		return
	}
	q.setStage(p, perilStageStarted)
}

func (q *perilousMoons) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	text := strings.ToLower(event.Text)
	switch {
	case strings.Contains(text, "ritual") && q.stage(p) >= perilStageGather && q.hasRitualItems(p):
		q.startRitual(p)
	case q.stage(p) >= perilStageFinished && !q.quest.IsComplete(p) &&
		perilEyatIDs[event.NPCID]:
		q.quest.Complete(p, CompleteOptions{})
	}
}

func (q *perilousMoons) startRitual(p *game.Player) {
	for _, id := range []int{perilBreamScalesItem, perilLizardTailItem, perilGrubPasteItem} {
		p81Delete(p, id, 1)
	}
	q.setStage(p, perilStageMoons)
}

func (q *perilousMoons) moonKilled(p *game.Player, bit int) {
	if q.stage(p) < perilStageRitual || q.stage(p) >= perilStageComplete {
		return
	}
	p.SetAttribute(perilAttrMoons, p81Attr(p, perilAttrMoons)|bit)
	q.syncVarbits(p)
	if q.allMoonsDead(p) {
		q.setStage(p, perilStageMoonsDone)
	} else {
		q.setStage(p, perilStageMoons)
	}
}

func (q *perilousMoons) handleMoonKilledEvent(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	moon, _ := request["moon"].(string)
	if p == nil {
		return
	}
	switch strings.ToLower(moon) {
	case "blood":
		q.moonKilled(p, perilMoonBloodBit)
	case "blue":
		q.moonKilled(p, perilMoonBlueBit)
	case "eclipse":
		q.moonKilled(p, perilMoonEclipseBit)
	}
}

func (q *perilousMoons) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if event.NpcID == perilNaguaNPC && q.stage(p) >= perilStageStarted && q.stage(p) < perilStageNagua {
		q.setStage(p, perilStageNagua)
		q.play(p, perilAttalaNPC, "ruins-in-cam-torum-killing-the-sulphur-nagua")
		return
	}
	if bit, ok := perilMoonNPCBits[event.NpcID]; ok {
		q.moonKilled(p, bit)
	}
}

func (q *perilousMoons) buildCamp(p *game.Player, tile game.Location) {
	if q.stage(p) < perilStageCamps || q.stage(p) >= perilStageTalismans {
		p.SendMessage("You have no reason to build a camp here.")
		return
	}
	if !p81Has(p, perilSuppliesItem, 1) {
		p.SendMessage("You need building supplies to build this camp.")
		return
	}
	// Nearest camp site by tile (captured range tiles).
	sites := []game.Location{
		{X: 1349, Y: 9580, Z: 0}, {X: 1374, Y: 9710, Z: 0}, {X: 1510, Y: 9693, Z: 0},
	}
	best, bestDist := 0, 1<<30
	for i, site := range sites {
		dx, dy := tile.X-site.X, tile.Y-site.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx+dy < bestDist {
			best, bestDist = i, dx+dy
		}
	}
	if p81Attr(p, perilAttrCamps)&perilCampBits[best] != 0 {
		p.SendMessage("This camp is already built.")
		return
	}
	p81Delete(p, perilSuppliesItem, 1)
	p.SetAttribute(perilAttrCamps, p81Attr(p, perilAttrCamps)|perilCampBits[best])
	p.Skills().AddExperiences(game.SkillConstruction, 250)
	p.SendMessage("You build the " + perilCampNames[best] + " camp.")
	if q.campsBuilt(p) >= 3 {
		q.setStage(p, perilStageCampsDone)
	}
	q.syncVarbits(p)
}

func (q *perilousMoons) guardGathering(p *game.Player) bool {
	if q.stage(p) >= perilStageGather {
		return false
	}
	if q.stage(p) >= perilStageTrio {
		q.play(p, perilJessNPC, "remnants-of-the-old-ones-trapping-rocks-collecting-from-grubby-saplings-fishing-or-rustling-bushes-before-building-the-camps")
		return true
	}
	return false
}

func (q *perilousMoons) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == perilCampSpotObj:
		q.buildCamp(p, event.Location)
		event.Handled = true
	case event.ObjectID == perilCratesObj:
		if q.stage(p) >= perilStageCamps && q.stage(p) < perilStageTalismans {
			if p81FreeSlots(p) >= 1 && !p81Has(p, perilSuppliesItem, 1) {
				p81Give(p, perilSuppliesItem, 1)
				p.SendMessage("You take some building supplies.")
			}
			if !p81Has(p, perilHammerItem, 1) && p81FreeSlots(p) >= 1 {
				p81Give(p, perilHammerItem, 1)
			}
			if !p81Has(p, perilSawItem, 1) && p81FreeSlots(p) >= 1 {
				p81Give(p, perilSawItem, 1)
			}
			event.Handled = true
		}
	case event.ObjectID == perilSaplingObj:
		if q.guardGathering(p) {
			event.Handled = true
			return
		}
		if p81FreeSlots(p) >= 1 && !p81Has(p, perilGrubPasteItem, 1) {
			p81Give(p, perilGrubPasteItem, 1)
			p.SendMessage("You collect some moonlight grub paste.")
		}
		event.Handled = true
	case event.ObjectID == perilRockObj:
		if q.guardGathering(p) {
			event.Handled = true
			return
		}
		p.SetAttribute(perilAttrTraps, p81Attr(p, perilAttrTraps)+1)
		p.SendMessage("You set a trap by the rock.")
		q.syncVarbits(p)
		event.Handled = true
	case event.ObjectID == perilBushObj:
		if q.guardGathering(p) {
			event.Handled = true
			return
		}
		if p81Attr(p, perilAttrTraps) >= 1 && p81FreeSlots(p) >= 1 {
			p.SetAttribute(perilAttrTraps, p81Attr(p, perilAttrTraps)-1)
			p81Give(p, perilRawLizardItem, 1)
			p.SendMessage("You catch a moss lizard.")
		} else {
			p.SendMessage("You rustle the bush, but nothing comes out.")
		}
		q.syncVarbits(p)
		event.Handled = true
	case event.ObjectID == perilFishingObj:
		if q.guardGathering(p) {
			event.Handled = true
			return
		}
		if p81FreeSlots(p) >= 1 {
			p81Give(p, perilRawBreamItem, 1)
			p.SendMessage("You catch a bream.")
		}
		event.Handled = true
	case perilEntranceObjects[event.ObjectID]:
		if q.stage(p) >= perilStageInNey {
			p81Move(p, perilNeyLanding)
			event.Handled = true
		} else if q.stage(p) >= perilStageCityOpen {
			p81Move(p, perilCityLanding)
			event.Handled = true
		}
	}
}

func (q *perilousMoons) locate(p *game.Player, earth bool) {
	if q.stage(p) < perilStageLocate || q.stage(p) >= perilStageGather {
		return
	}
	loc := p.Location()
	dx, dy := perilLocateTile.X-loc.X, perilLocateTile.Y-loc.Y
	near := dx >= -1 && dx <= 1 && dy >= -1 && dy <= 1 && loc.Z == perilLocateTile.Z
	if near {
		q.setStage(p, perilStageEyatFound)
		q.play(p, perilEyatNPC, "remnants-of-the-old-ones-locating-the-talismans-at-the-correct-position")
		return
	}
	// Earth pulls north-south, water east-west (capture).
	dir := ""
	if earth {
		if dy > 0 {
			dir = "north"
		} else if dy < 0 {
			dir = "south"
		}
	} else {
		if dx > 0 {
			dir = "east"
		} else if dx < 0 {
			dir = "west"
		}
	}
	if dir == "" {
		p.SendMessage("The talisman is still.")
	} else {
		p.SendMessage("The talisman pulls you " + dir + ".")
	}
}

func (q *perilousMoons) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch event.ItemID {
	case perilInfusedEarth:
		q.locate(event.Player, true)
		event.Handled = true
	case perilInfusedWater:
		q.locate(event.Player, false)
		event.Handled = true
	}
}

func (q *perilousMoons) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.NpcID == perilNahtaNPC &&
		(event.ItemID == perilWaterTalisman || event.ItemID == perilEarthTalisman):
		if q.stage(p) < perilStageTalismans {
			return
		}
		if p81Has(p, perilWaterTalisman, 1) && p81Has(p, perilEarthTalisman, 1) {
			p81Delete(p, perilWaterTalisman, 1)
			p81Delete(p, perilEarthTalisman, 1)
			p81Give(p, perilEnchWater, 1)
			p81Give(p, perilEnchEarth, 1)
			q.setStage(p, perilStageEnchanted)
			q.play(p, perilNahtaNPC, "remnants-of-the-old-ones-using-a-water-or-earth-talisman-on-nahta")
		} else {
			p.SendMessage("Nahta needs both the earth and water talismans.")
		}
		event.Handled = true
	case event.NpcID == perilBlacksmithNPC &&
		(event.ItemID == perilEnchWater || event.ItemID == perilEnchEarth):
		if q.stage(p) < perilStageEnchanted {
			return
		}
		if p81Has(p, perilEnchWater, 1) && p81Has(p, perilEnchEarth, 1) {
			p81Delete(p, perilEnchWater, 1)
			p81Delete(p, perilEnchEarth, 1)
			p81Give(p, perilInfusedWater, 1)
			p81Give(p, perilInfusedEarth, 1)
			q.setStage(p, perilStageInfused)
			q.play(p, perilBlacksmithNPC, "remnants-of-the-old-ones-using-an-enchanted-talisman-on-the-blacksmith")
		} else {
			p.SendMessage("The blacksmith needs both enchanted talismans.")
		}
		event.Handled = true
	case perilEyatIDs[event.NpcID] && q.stage(p) >= perilStageGather && q.hasRitualItems(p):
		q.startRitual(p)
		event.Handled = true
	}
}

func (q *perilousMoons) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case pair[perilKnifeItem] && pair[perilRawBreamItem]:
		p81Delete(p, perilRawBreamItem, 1)
		p81Give(p, perilBreamScalesItem, 1)
		p.SendMessage("You cut the scales from the bream.")
		event.Handled = true
	case pair[perilKnifeItem] && pair[perilRawLizardItem]:
		p81Delete(p, perilRawLizardItem, 1)
		p81Give(p, perilLizardTailItem, 1)
		p.SendMessage("You cut the tail from the moss lizard.")
		event.Handled = true
	}
}

func registerPerilousMoons(rt *runtime, api *plugins.Api) *perilousMoons {
	q := &perilousMoons{rt: rt, api: api}
	for _, attr := range []string{
		perilAttrCamps, perilAttrMurals, perilAttrMoons, perilAttrTrio,
		perilAttrTraps, perilAttrEclipse, perilAttrFinish,
	} {
		api.PersistAttribute(attr)
	}
	rewards := []XPReward{
		{SkillID: game.SkillSlayer, Amount: 40000, Label: "Slayer"},
		{SkillID: game.SkillRunecrafting, Amount: 5000, Label: "Runecraft"},
		{SkillID: game.SkillHunter, Amount: 5000, Label: "Hunter"},
		{SkillID: game.SkillFishing, Amount: 5000, Label: "Fishing"},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "perilous_moons", Name: perilPage,
		VarpID: perilVarp, HasVarp: true,
		VarbitID: perilVarbitStage, HasVarbit: true,
		StartedValue:    intPtr(perilStageStarted),
		CompletionValue: intPtr(perilStageComplete),
		QuestPoints:     2,
		XPRewards:       rewards,
		OtherRewards: []string{
			"Access to Neypotzli and the Moons of Peril",
			"The ability to be assigned lesser nagua as a Slayer task",
		},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantReward,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnItemAction(q.handleItemAction)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnObjectInteraction(q.handleObject)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnCustomEvent("moons-of-peril:can-enter", func(payload any) {
		if request, ok := payload.(map[string]any); ok {
			if p, ok := request["player"].(*game.Player); ok && p != nil {
				request["canEnter"] = q.stage(p) >= perilStageRitual || q.quest.IsComplete(p)
			}
		}
	})
	api.OnCustomEvent("moons-of-peril:killed", q.handleMoonKilledEvent)
	api.OnCustomEvent("moons-of-peril:camps-open", func(payload any) {
		if request, ok := payload.(map[string]any); ok {
			if p, ok := request["player"].(*game.Player); ok && p != nil {
				request["open"] = q.stage(p) >= perilStageCamps
			}
		}
	})
	api.OnCustomEvent("cam-torum:arrived", func(payload any) {
		if request, ok := payload.(map[string]any); ok {
			if p, ok := request["player"].(*game.Player); ok && p != nil &&
				q.stage(p) >= perilStageCityOpen && q.stage(p) < perilStageInCity {
				q.setStage(p, perilStageInCity)
			}
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.syncVarbits(event.Player)
		}
	})
	return q
}
