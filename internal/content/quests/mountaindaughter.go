package quests

import (
	"regexp"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Mountain Daughter (MountainDaughter.Quest.js, 1,248
// lines, members). The words come from the "Mountain
// Daughter" transcript page; this file supplies the
// per-stage variant selectors for Hamal, Jokul, Ragnar,
// Svidi, the camp dwellers and the Mountain Camp guards,
// the shared Brundt Talk-to (The Fremennik Trials owns
// his default variant selector), the prose-condition
// answers, the lake crossing (mud/tree/clump/flat
// stones), the diplomacy and food chains, the Kendal's
// lair (owner-only boss spawn, corpse pickup and burial)
// and the completion reward.
//
// Stages: varp 423 "mdaughter_var", varbit 260
// "mdaughter_quest_var" bits 0-7 (the sibling varbits
// 261-274 name the relations, food, mud, burial and bear
// state). QuestHelper's stage map (0/10/20/30/40/50/60)
// fixes the milestone values; completion is 70 because
// the wiki's last guided stage is 60 (Hamal's burial
// task), and the server needs a distinct complete value.
// Stage map: 0 not started, 10 Hamal allows a search, 20
// Asleif's two tasks active, 30 tasks done - find the
// creature that killed her, 40 the Kendal attacked, 50
// the Kendal dead, 60 Hamal asked for the burial, 70
// complete (cairn built). Sibling state lives in
// persisted "mountain-daughter:*" attributes because the
// quest stage is a single varbit.
//
// Requirements (OSRS Wiki): 20 Agility (not required to
// start; 10 Agility to enter the camp initially, checked
// against visible Agility at the rope boulder), rope,
// pickaxe, axe, plank, a staff/pole and gloves. Rewards:
// 2 Quest Points, 2,000 Prayer XP, 1,000 Attack XP, the
// Bearhead (collected from the Kendal's corpse) and
// Mountain Camp access.
//
// Ids confirmed in the cache: objects 5842 Boulder
// (rope), 5847 Rockslide, 5848 Tall tree, 5849 Clump of
// rocks, 5850/5851 Flat stones, 5856 Thorny bushes, 5857
// Cave entrance, 5858/5859 Cave exits, 5862 Burial
// mound, 5863 Burial cairn, 5883 Mud, 5895 Ancient Rock,
// 5897 Shining pool, 5902-5904 Dead trees (blocking; the
// shared Woodcutting plugin already chops them); NPCs
// 1371/1372 guards, 1373 Hamal, 1374 Ragnar, 1375 Svidi,
// 1376 Jokul, 1377/1378 The Kendal (talk/fight),
// 1379-1383 camp dwellers, Brundt's transform ids (the
// fremenniktrials.go brundtNPCIDs family); items 4484
// safety guarantee, 4485 white pearl, 4486 seed, 4487
// half a rock, 4488 corpse of woman, 4489 necklace, 4490
// mud, 4492 muddy rock, 4494 pole, 4496 broken pole, 4502
// bearhead.
//
// Gaps (upstream's own, kept):
// - The transcript dump has no prose branch for a
//   Fremennik greeting at Brundt's first mountain-camp
//   question (the hJKpGK branch is an unavailable
//   marker); Fremennik players get the same lines as
//   outlanders.
// - The transcript's "another corpse" and "rock already
//   split" flavour steps are unreachable (one corpse and
//   one rock are issued, and re-taking after a drop would
//   otherwise soft-lock); a dropped half a rock can be
//   mined again.
// - Crossing the lake teleports between shores/islands
//   (no pathfinding over the pool), the rope boulder
//   drops the player into the camp, both lair exits
//   return to the surface cave mouth, and the dead trees
//   open via the shared Woodcutting plugin rather than
//   quest-specific stumps.
// - Other skill requirements are not enforced (no
//   failed-check dialogue exists in the transcript). The
//   rope-entry refusal uses local descriptive wording.
// - Journal lines are written here (the wiki publishes
//   no journal text).
// Go-side: the corpse ground item rides the ground-item
// manager's owner-only Register (upstream
// registerLocation); the burial mound/cairn are shared
// runtime objects exactly as upstream (one global state,
// not per-player).

const (
	mdVarp        = 423 // "mdaughter_var"
	mdVarbitStage = 260 // mdaughter_quest_var, bits 0-7

	mdStageStarted  = 10
	mdStageHelping  = 20
	mdStageKendal   = 30
	mdStageFight    = 40
	mdStageCorpse   = 50
	mdStageBurial   = 60
	mdStageComplete = 70

	mdPage                 = "Mountain Daughter"
	mdFremennikTrialsKey   = "fremennik_trials"
	mdThroneOfMiscKey      = "throne_of_miscellania"
	mdScenerySpeakerNPCID  = 1373 // Hamal; scenery transcripts only carry message/player lines
	mdGuardEntranceNPCID   = 1371 // outside the rockslide
	mdGuardCampNPCID       = 1372 // inside the camp
	mdHamalNPCID           = 1373
	mdRagnarNPCID          = 1374
	mdSvidiNPCID           = 1375
	mdJokulNPCID           = 1376
	mdKendalNPCID          = 1377 // talkable
	mdKendalFightingNPCID  = 1378 // attackable
	mdBrundtNPCID          = 8048
	mdRopeItemID           = 954
	mdPlankItemID          = 960
	mdMudItemID            = 4490
	mdMuddyRockItemID      = 4492
	mdHalfARockItemID      = 4487
	mdSafetyGuaranteeID    = 4484
	mdWhitePearlItemID     = 4485
	mdWhitePearlSeedItemID = 4486
	mdCorpseItemID         = 4488
	mdNecklaceItemID       = 4489
	mdBearheadItemID       = 4502

	mdBoulderObjectID       = 5842
	mdRockslideObjectID     = 5847
	mdTallTreeObjectID      = 5848
	mdClumpOfRocksObjectID  = 5849
	mdFlatStoneObjectID     = 5850 // crossing to the island
	mdFlatStoneReturnObjID  = 5851 // back to the north shore
	mdThornyBushesObjectID  = 5856
	mdCaveEntranceObjectID  = 5857
	mdBurialMoundObjectID   = 5862
	mdBurialCairnObjectID   = 5863
	mdMudObjectID           = 5883 // "Dig-up"
	mdAncientRockObjectID   = 5895
	mdCampEntryAgilityLevel = 10
	mdRelationsAttribute    = "mountain-daughter:relations" // 0/10/20/30/40/50/60
	mdFoodAttribute         = "mountain-daughter:food"      // 0/10/20
	mdMudAttribute          = "mountain-daughter:mud-on-tree"
	mdCorpseAttribute       = "mountain-daughter:has-corpse"
	mdNecklaceAttribute     = "mountain-daughter:has-necklace"
	mdKendalDeadAttribute   = "mountain-daughter:kendal-dead"
	mdBurialTaskAttribute   = "mountain-daughter:burial-task"
	mdBuriedAttribute       = "mountain-daughter:buried"
)

var (
	mdCampDwellerNPCIDs = map[int]bool{
		1379: true, 1380: true, 1381: true, 1382: true, 1383: true,
	}
	mdBrokenPoleItemIDs = map[int]bool{4496: true, 4497: true}
	mdCaveExitObjectIDs = map[int]bool{5858: true, 5859: true}
	mdShiningPoolObjIDs = map[int]bool{5855: true, 5897: true}

	// Moving the rope boulder lands the player inside the camp.
	mdRockslideTile  = game.Location{X: 2760, Y: 3658, Z: 0}
	mdCampDropTile   = game.Location{X: 2764, Y: 3667, Z: 0}
	mdCampTile       = game.Location{X: 2761, Y: 3661, Z: 0}
	mdOutsideTile    = game.Location{X: 2760, Y: 3655, Z: 0}
	mdShoreTile      = game.Location{X: 2771, Y: 3680, Z: 0}
	mdIslandOneTile  = game.Location{X: 2773, Y: 3684, Z: 0}
	mdIslandTwoTile  = game.Location{X: 2773, Y: 3691, Z: 0}
	mdIslandThree    = game.Location{X: 2778, Y: 3692, Z: 0}
	mdBurialTile     = game.Location{X: 2783, Y: 3694, Z: 0}
	mdCorpseTile     = game.Location{X: 2784, Y: 10078, Z: 0}
	mdKendalTile     = game.Location{X: 2788, Y: 10081, Z: 0}
	mdLairEntryTile  = game.Location{X: 2804, Y: 10098, Z: 0}
	mdCaveMouthTile  = game.Location{X: 2809, Y: 3706, Z: 0}
	mdLairZone       = &plugins.Zone{MinX: 2746, MaxX: 2828, MinY: 10047, MaxY: 10118, Levels: []int{0}}
	mdPlankPattern   = regexp.MustCompile(`(?i)plank`)
	mdPickaxePattern = regexp.MustCompile(`(?i)pickaxe`)
	mdBrokenPattern  = regexp.MustCompile(`(?i)broken`)
	mdPoleBadPattern = regexp.MustCompile(`(?i)dramen|broken|rat pole`)
	mdPolePattern    = regexp.MustCompile(`(?i)staff|pole|battlestaff`)
	mdGlovesBadPat   = regexp.MustCompile(`(?i)slayer|ranger|moonclan|lunar|mystic|vambrace|infinity`)
	mdGlovesPattern  = regexp.MustCompile(`(?i)gloves|gauntlets`)
)

type mountainDaughter struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	// Transient dialogue context: "ok" | "broken" | "bad"
	// (the item used on the clump of rocks), "yes" | "no"
	// (whether a plank was used on the flat stones), and
	// the white pearl's Eat action playing the fruit
	// transcript.
	clumpUse    map[*game.Player]string
	plankUse    map[*game.Player]string
	pearlEaten  map[*game.Player]bool
	kendalByPlr map[*game.Player]*game.NPC

	// The shared burial scenery (one global state).
	burialMound plugins.GameObject
	burialCairn plugins.GameObject
}

// ---- small helpers ----

func mdState(p *game.Player, key string) int { return p81Attr(p, key) }

func mdFlag(p *game.Player, key string) bool {
	if p == nil {
		return false
	}
	value := p.GetAttribute(key)
	return value == true || attrInt(value) == 1
}

func (m *mountainDaughter) relationsOf(p *game.Player) int {
	return mdState(p, mdRelationsAttribute)
}

func (m *mountainDaughter) foodOf(p *game.Player) int { return mdState(p, mdFoodAttribute) }

func (m *mountainDaughter) setRelations(p *game.Player, value int) {
	p.SetAttribute(mdRelationsAttribute, max(m.relationsOf(p), value))
}

func (m *mountainDaughter) setFood(p *game.Player, value int) {
	p.SetAttribute(mdFoodAttribute, max(m.foodOf(p), value))
}

func mdHas(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func mdRockCount(p *game.Player) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(mdMuddyRockItemID)
}

func mdGive(p *game.Player, itemID int) bool {
	if p81FreeSlots(p) <= 0 {
		if p != nil && p.Inventory() != nil {
			p.Inventory().Full()
		}
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func mdItemName(p *game.Player, itemID int) string {
	if p == nil {
		return ""
	}
	return p.ItemName(itemID)
}

func mdIsPlank(p *game.Player, itemID int) bool {
	return itemID == mdPlankItemID || mdPlankPattern.MatchString(mdItemName(p, itemID))
}

func mdIsPickaxe(p *game.Player, itemID int) bool {
	return mdPickaxePattern.MatchString(mdItemName(p, itemID))
}

func mdIsBrokenPole(p *game.Player, itemID int) bool {
	return mdBrokenPoleItemIDs[itemID] || mdBrokenPattern.MatchString(mdItemName(p, itemID))
}

func mdIsPoleOrStaff(p *game.Player, itemID int) bool {
	name := mdItemName(p, itemID)
	if mdPoleBadPattern.MatchString(name) {
		return false
	}
	return mdPolePattern.MatchString(name)
}

func mdWearingGloves(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	itemID := p.Equipment().ItemAt(game.HandsSlot).ID()
	if itemID < 0 {
		return false
	}
	name := mdItemName(p, itemID)
	if mdGlovesBadPat.MatchString(name) {
		return false
	}
	return mdGlovesPattern.MatchString(name)
}

func mdWearingBearhead(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.HeadSlot).ID() == mdBearheadItemID
}

func (m *mountainDaughter) hasCorpse(p *game.Player) bool {
	return mdFlag(p, mdCorpseAttribute) || mdHas(p, mdCorpseItemID)
}

func mdCarryingCorpse(p *game.Player) bool { return mdHas(p, mdCorpseItemID) }
func mdHasNecklace(p *game.Player) bool    { return mdHas(p, mdNecklaceItemID) }
func mdKendalDead(p *game.Player) bool     { return mdFlag(p, mdKendalDeadAttribute) }

func (m *mountainDaughter) hasQuest(p *game.Player, key string) bool {
	return k132aQuestComplete(m.rt, p, key)
}

func (m *mountainDaughter) playVariant(p *game.Player, npcID int, variant string) bool {
	return m.rt.startTranscript(p, npcID, mdPage, variant, nil)
}

func mdInsideLair(loc game.Location) bool {
	return loc.X >= mdLairZone.MinX && loc.X <= mdLairZone.MaxX &&
		loc.Y >= mdLairZone.MinY && loc.Y <= mdLairZone.MaxY
}

// onIsland: island three (centre of the pool) bounds from
// QuestHelper's zone.
func mdOnIsland(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 2776 && loc.X <= 2787 && loc.Y >= 3688 && loc.Y <= 3698
}

// ---- variant selectors ----

func (m *mountainDaughter) hamalVariant(p *game.Player, stage int) string {
	switch {
	case stage >= mdStageComplete:
		return "talking-to-hamal-after-quest-completion"
	case stage >= mdStageBurial:
		return "fighting-the-kendal-talking-to-hamal-again"
	case stage >= mdStageCorpse:
		if mdFlag(p, mdBurialTaskAttribute) {
			return "fighting-the-kendal-talking-to-hamal-again"
		}
		return "fighting-the-kendal-talking-to-hamal-about-the-kendal-for-the-first-time"
	case stage >= mdStageKendal:
		return "finding-food-talking-to-hamal-before-fighting-the-kendal"
	case stage >= mdStageHelping:
		if mdHas(p, mdWhitePearlSeedItemID) {
			return "finding-food-talking-to-hamal-after-obtaining-the-white-pearl"
		}
		if m.relationsOf(p) >= 40 {
			if m.foodOf(p) >= 10 {
				return "finding-food-talking-to-hamal-before-obtaining-the-white-pearl"
			}
			return "making-peace-returning-to-hamal"
		}
		return "making-peace-talking-to-hamal-before-removing-the-rock"
	case stage >= mdStageStarted:
		return "hamal-s-daughter-talking-to-hamal-again"
	default:
		return "hamal-s-daughter"
	}
}

func (m *mountainDaughter) jokulVariant(p *game.Player, stage int) string {
	switch {
	case stage >= mdStageComplete:
		return "" // own post-quest page
	case stage < mdStageHelping:
		return "crisis-jokul"
	case m.foodOf(p) >= 20:
		return "finding-food-talking-to-jokul-after-giving-hamal-the-white-pearl-seed"
	case mdHas(p, mdWhitePearlItemID) || mdHas(p, mdWhitePearlSeedItemID):
		return "finding-food-talking-to-jokul-after-obtaining-the-white-pearl"
	case m.foodOf(p) >= 10:
		return "finding-food-talking-to-jokkul-again"
	}
	// The first briefing is what unlocks picking the
	// fruit; the transcript has no post-line hook, so
	// record it when its variant is chosen.
	m.setFood(p, 10)
	return "finding-food-talking-to-jokul"
}

func (m *mountainDaughter) ragnarVariant(p *game.Player, stage int) string {
	switch {
	case stage >= mdStageComplete:
		return "" // own post-quest page
	case stage >= mdStageBurial:
		// The receipt flag stops Ragnar from handing over
		// a second necklace.
		if mdFlag(p, mdNecklaceAttribute) {
			return ""
		}
		return "fighting-the-kendal-talking-to-ragnar-again"
	case stage >= mdStageCorpse:
		return "fighting-the-kendal-talking-to-ragnar-before-hamal"
	case stage >= mdStageHelping:
		return "crisis-speaking-with-ragnar-again"
	case stage >= mdStageStarted:
		return "crisis-ragnar"
	default:
		return ""
	}
}

func (m *mountainDaughter) svidiVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := m.quest.GetStage(p)
	relations := m.relationsOf(p)
	switch {
	case stage >= mdStageComplete || relations >= 60:
		return plugins.DialogueVariantOnPage("Svidi", "after-mountain-daughter")
	case relations >= 50:
		return plugins.DialogueVariant("making-peace-returning-to-svidi-with-the-safety-guarantee")
	case relations >= 20:
		return plugins.DialogueVariant("making-peace-talking-to-svidi-before-receiving-the-safety-guarantee")
	case stage >= mdStageHelping:
		return plugins.DialogueVariant("making-peace-svidi")
	default:
		return nil
	}
}

func mdGuardVariant(stage int) string {
	switch {
	case stage >= mdStageComplete:
		return "guard-at-entrance-to-mountain-camp-talking-to-guard-after-mountain-daughter-quest"
	case stage >= mdStageStarted:
		return "guard-at-entrance-to-mountain-camp-talking-to-guard-during-mountain-daughter-quest"
	default:
		return ""
	}
}

func (m *mountainDaughter) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := m.quest.GetStage(p)
	switch {
	case ctx.NpcID == mdHamalNPCID:
		return plugins.DialogueVariant(m.hamalVariant(p, stage))
	case ctx.NpcID == mdJokulNPCID:
		return plugins.DialogueVariant(m.jokulVariant(p, stage))
	case ctx.NpcID == mdRagnarNPCID:
		return plugins.DialogueVariant(m.ragnarVariant(p, stage))
	case ctx.NpcID == mdSvidiNPCID:
		return m.svidiVariant(p)
	case ctx.NpcID == mdKendalNPCID:
		return plugins.DialogueVariant("fighting-the-kendal-the-kendal-talking-to-him")
	case ctx.NpcID == mdGuardEntranceNPCID:
		return plugins.DialogueVariant(mdGuardVariant(stage))
	case ctx.NpcID == mdGuardCampNPCID:
		return plugins.DialogueVariant("guard-in-the-mountain-camp")
	case mdCampDwellerNPCIDs[ctx.NpcID]:
		if stage >= mdStageStarted && stage < mdStageComplete {
			return plugins.DialogueVariant("crisis-camp-dwellers")
		}
	}
	return nil
}

// ---- prose conditions ----

func (m *mountainDaughter) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	p := event.Player
	switch event.StepID {
	// The Fremennik Trials state (Hamal, Ragnar, Brundt,
	// the post-quest menu).
	case "r3V1Co", "KMyoRo", "Vlftst", "_ItCLB", "03ta-g", "VH-IKj", "EhwZoV", "k7aov_":
		return p81Answer(m.hasQuest(p, mdFremennikTrialsKey))
	case "Du9HrG", "Eeyk_-", "sONtGs", "Zk_it4", "AdDojf":
		return p81Answer(!m.hasQuest(p, mdFremennikTrialsKey))
	// Brundt's first mountain-camp answer has no
	// Fremennik text in the dump (the branch is an
	// unavailable marker), so Fremennik players read the
	// outlander explanation rather than the chat closing
	// on them.
	case "hJKpGK":
		return p81Answer(false)
	case "QR9Kpc":
		return p81Answer(true)
	case "Cw8Ces", "i5opnr", "n8Be5z":
		return p81Answer(m.hasQuest(p, mdThroneOfMiscKey))
	// Lake crossing.
	case "oAZcif":
		return p81Answer(m.clumpUse[p] == "broken")
	case "rTERuu":
		return p81Answer(m.clumpUse[p] == "ok")
	case "gPOlgk":
		return p81Answer(m.clumpUse[p] == "bad")
	case "nE3LdB":
		return p81Answer(m.plankUse[p] == "yes")
	case "3DNRiT":
		return p81Answer(m.plankUse[p] == "no")
	// Diplomacy chain.
	case "9qwT9e":
		return p81Answer(m.relationsOf(p) < 30)
	case "ezCXox":
		return p81Answer(m.relationsOf(p) >= 30)
	case "3xTupz":
		return p81Answer(mdHas(p, mdHalfARockItemID))
	case "YhPP6_":
		return p81Answer(false) // the rock can be re-mined if the half is dropped
	case "wfcq1J":
		return p81Answer(m.relationsOf(p) < 60)
	case "mpfkmm":
		return p81Answer(m.relationsOf(p) >= 60)
	// White pearl bush (also drives the Eat action).
	case "INNns-":
		return p81Answer(mdWearingGloves(p) && !mdHas(p, mdWhitePearlItemID) && !mdHas(p, mdWhitePearlSeedItemID))
	case "d9_nMI":
		return p81Answer(!mdWearingGloves(p) && !mdHas(p, mdWhitePearlItemID) && !mdHas(p, mdWhitePearlSeedItemID))
	case "2l5mjB":
		return p81Answer(mdHas(p, mdWhitePearlItemID) && !m.pearlEaten[p])
	case "xT0m1k":
		return p81Answer(m.pearlEaten[p])
	case "Ip48ma":
		return p81Answer(false)
	case "tiuQGo":
		return p81Answer(mdHas(p, mdWhitePearlSeedItemID))
	case "r_F56j":
		return p81Answer(mdHas(p, mdWhitePearlItemID))
	case "iPibuc":
		return p81Answer(mdHas(p, mdWhitePearlSeedItemID))
	// The Kendal.
	case "tR4h_w", "awXg8J":
		return p81Answer(!mdCarryingCorpse(p))
	case "UkbDoK", "-EpuoR":
		return p81Answer(mdCarryingCorpse(p))
	case "aXxa_d", "mA_5of":
		return p81Answer(!mdKendalDead(p))
	case "qEnk22":
		return p81Answer(mdKendalDead(p) && !mdWearingBearhead(p))
	case "gisknQ":
		return p81Answer(mdKendalDead(p) && mdWearingBearhead(p))
	case "HTStMp":
		return p81Answer(mdKendalDead(p))
	// Burial.
	case "CBiFxn":
		return p81Answer(!mdHasNecklace(p))
	case "XI3-HI":
		return p81Answer(mdHasNecklace(p))
	case "Zr6BI1":
		return p81Answer(mdRockCount(p) < 5)
	case "2Yki-x":
		return p81Answer(mdRockCount(p) >= 5)
	// Post-quest Hamal "have you seen my helmet?" option.
	case "3OkZxS":
		return p81Answer(!mdHas(p, mdBearheadItemID))
	case "8D8658":
		return p81Answer(true)
	}
	return nil
}

// ---- dialogue choices ----

func (m *mountainDaughter) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == mdHamalNPCID {
		switch {
		case event.Option == "I will search for her!" && m.quest.GetStage(p) == 0:
			m.quest.SetStage(p, mdStageStarted)
			return
		case event.Option == "Why do you hate them so much?" && m.quest.GetStage(p) == mdStageHelping:
			m.setRelations(p, 10)
			return
		case event.Option == "I will." && m.quest.GetStage(p) == mdStageCorpse:
			p81SetFlag(p, mdBurialTaskAttribute, true)
			m.quest.SetStage(p, mdStageBurial)
			return
		}
	}
	if event.NPCID == mdSvidiNPCID && event.Option == "Can't I persuade you to go in there somehow?" {
		m.setRelations(p, 20)
		return
	}
	if brundtNPCIDs[event.NPCID] && event.Option == "Ask about the mountain camp." && m.relationsOf(p) == 20 {
		m.setRelations(p, 30)
		return
	}
	if event.Option == "I'll get right on it." && m.quest.GetStage(p) == mdStageStarted {
		m.quest.SetStage(p, mdStageHelping)
	}
}

// ---- transcript actions and messages ----

func (m *mountainDaughter) receiveSafetyGuarantee(p *game.Player) {
	if m.relationsOf(p) < 50 {
		return
	}
	if !mdHas(p, mdSafetyGuaranteeID) {
		mdGive(p, mdSafetyGuaranteeID)
	}
}

func (m *mountainDaughter) giveHalfRock(p *game.Player) {
	if !mdHas(p, mdHalfARockItemID) {
		return
	}
	p81Delete(p, mdHalfARockItemID, 1)
	m.setRelations(p, 50)
	// The Fremennik Trials branch of the transcript loses
	// its receive step in the dump, so Fremennik players
	// get the guarantee here instead.
	if m.hasQuest(p, mdFremennikTrialsKey) && !mdHas(p, mdSafetyGuaranteeID) {
		mdGive(p, mdSafetyGuaranteeID)
	}
}

func (m *mountainDaughter) giveSafetyGuarantee(p *game.Player) {
	if !mdHas(p, mdSafetyGuaranteeID) {
		return
	}
	p81Delete(p, mdSafetyGuaranteeID, 1)
	m.setRelations(p, 60)
}

func (m *mountainDaughter) givePearlSeed(p *game.Player) {
	if !mdHas(p, mdWhitePearlSeedItemID) {
		return
	}
	p81Delete(p, mdWhitePearlSeedItemID, 1)
	m.setFood(p, 20)
}

func (m *mountainDaughter) receiveNecklace(p *game.Player) {
	if mdHasNecklace(p) {
		return
	}
	p81SetFlag(p, mdNecklaceAttribute, true)
	if !mdHas(p, mdNecklaceItemID) {
		mdGive(p, mdNecklaceItemID)
	}
}

// handleAction: mud on the tree, the tree climb and the
// pool transcripts' message hooks, keyed by step id.
func (m *mountainDaughter) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "iKqP0b":
		m.receiveSafetyGuarantee(p)
		event.Handled = true
	case "9VNcQJ":
		m.giveHalfRock(p)
		event.Handled = true
	case "9oxUoI":
		m.giveSafetyGuarantee(p)
		event.Handled = true
	case "_qEzld":
		m.givePearlSeed(p)
		event.Handled = true
	case "kxrT5o":
		m.receiveNecklace(p)
		event.Handled = true
	case "MHEmJQ", "2mnEQp", "_yZDMm":
		m.kendalAttacks(p)
		event.Handled = true
	case "OqX8RN":
		if !mdHas(p, mdBearheadItemID) {
			mdGive(p, mdBearheadItemID)
		}
	case "jq0n0d":
		if !mdHas(p, mdWhitePearlItemID) && !mdHas(p, mdWhitePearlSeedItemID) {
			mdGive(p, mdWhitePearlItemID)
		}
	case "GoRPl9":
		// setHitpoints(max(1, hp-4)): a capped pending hit.
		damage := min(4, p.Skills().CurrentLevel(game.SkillHitpoints)-1)
		if damage > 0 {
			p.GetCombat().HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
		}
	case "ZCw-_2":
		delete(m.pearlEaten, p)
		if mdHas(p, mdWhitePearlItemID) {
			p81Delete(p, mdWhitePearlItemID, 1)
		}
		if !mdHas(p, mdWhitePearlSeedItemID) {
			mdGive(p, mdWhitePearlSeedItemID)
		}
	case "TSkyF9":
		if !mdHas(p, mdHalfARockItemID) {
			mdGive(p, mdHalfARockItemID)
			m.setRelations(p, 40)
		}
	case "NoN3nI":
		p81Move(p, mdShoreTile)
	case "n7WQai":
		if !mdHas(p, mdBearheadItemID) {
			mdGive(p, mdBearheadItemID)
		}
	case "JV0dSu":
		m.buryCorpse(p)
	case "q_5aqc":
		m.buildCairnNow(p)
	case "O22xXE":
		event.Handled = true
		p.SendMessage("You don't have enough rocks to build a cairn. You need " +
			strconv.Itoa(5-mdRockCount(p)) + " more rock(s).")
	case "rpqdYE":
		event.Handled = true
		if m.quest.GetStage(p) >= mdStageBurial {
			m.quest.Complete(p, CompleteOptions{})
		}
	// Dump gaps on the path: the first spirit explanation
	// and Brundt's missing Fremennik branch are wiki
	// "unavailable" markers. Continue the branch instead
	// of closing the conversation with the fallback line.
	case "O65y2B", "uFH9MS":
		event.Handled = true
	}
}

// ---- Hamal's burial ----

func (m *mountainDaughter) registerBurialMound() {
	if m.burialMound != nil || m.burialCairn != nil {
		return
	}
	manager := m.api.GetObjectManager()
	if manager == nil {
		return
	}
	m.burialMound = game.NewGameObject(mdBurialMoundObjectID, mdBurialTile, 10, 0, nil)
	manager.Register(m.burialMound, true)
}

func (m *mountainDaughter) registerBurialCairn() {
	if m.burialCairn != nil {
		return
	}
	manager := m.api.GetObjectManager()
	if manager == nil {
		return
	}
	if m.burialMound != nil {
		manager.Deregister(m.burialMound, true)
		m.burialMound = nil
	}
	m.burialCairn = game.NewGameObject(mdBurialCairnObjectID, mdBurialTile, 10, 0, nil)
	manager.Register(m.burialCairn, true)
}

func (m *mountainDaughter) buryCorpse(p *game.Player) {
	if !mdHas(p, mdCorpseItemID) {
		return
	}
	p81Delete(p, mdCorpseItemID, 1)
	if mdHas(p, mdNecklaceItemID) {
		p81Delete(p, mdNecklaceItemID, 1)
	}
	p81SetFlag(p, mdCorpseAttribute, false)
	// The necklace flag stays set so Ragnar does not offer
	// a second one.
	p81SetFlag(p, mdBuriedAttribute, true)
	m.registerBurialMound()
	p81Move(p, game.Location{X: mdBurialTile.X - 1, Y: mdBurialTile.Y, Z: 0})
}

func (m *mountainDaughter) buildCairnNow(p *game.Player) {
	p81Delete(p, mdMuddyRockItemID, 5)
	m.registerBurialCairn()
}

func (m *mountainDaughter) buryAsleif(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != mdCorpseItemID {
		return false
	}
	event.Handled = true
	if !mdFlag(event.Player, mdBurialTaskAttribute) {
		m.playVariant(event.Player, mdKendalNPCID,
			"fighting-the-kendal-the-kendal-trying-to-bury-the-corpse-before-talking-to-hamal")
		return true
	}
	m.playVariant(event.Player, mdScenerySpeakerNPCID,
		"fighting-the-kendal-laying-asleif-to-rest-burying-the-corpse")
	return true
}

// ---- the Kendal ----

func (m *mountainDaughter) removeOwnedKendal(p *game.Player) {
	npc := m.kendalByPlr[p]
	delete(m.kendalByPlr, p)
	if npc != nil && npc.IsRegistered() {
		m.api.RemoveNpc(npc)
	}
}

func (m *mountainDaughter) ensureKendal(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage < mdStageKendal || m.quest.IsComplete(p) || mdKendalDead(p) {
		return
	}
	if current := m.kendalByPlr[p]; current != nil && current.IsRegistered() {
		return
	}
	npc := p81SpawnOwner(m.api, mdKendalNPCID, mdKendalTile, p)
	if npc == nil {
		return
	}
	npc.SetSkipDefaultRespawn(true)
	m.kendalByPlr[p] = npc
}

func (m *mountainDaughter) kendalAttacks(p *game.Player) {
	npc := m.kendalByPlr[p]
	if npc == nil || npc.ID != mdKendalNPCID {
		return
	}
	fighting := p81SpawnOwner(m.api, mdKendalFightingNPCID, npc.Location(), p)
	if fighting == nil {
		return
	}
	fighting.SetSkipDefaultRespawn(true)
	m.api.RemoveNpc(npc)
	m.kendalByPlr[p] = fighting
	fighting.GetCombat().Attack(&p.Mobile)
	if m.quest.GetStage(p) < mdStageFight {
		m.quest.SetStage(p, mdStageFight)
	}
}

func (m *mountainDaughter) ensureCorpse(p *game.Player) {
	if m.hasCorpse(p) || mdFlag(p, mdBuriedAttribute) || m.quest.IsComplete(p) {
		return
	}
	manager := m.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, mdCorpseItemID, mdCorpseTile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, mdCorpseTile,
		mdCorpseItemID, 1, nil, false, -1, false, nil))
}

func (m *mountainDaughter) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || event.NpcID != mdKendalFightingNPCID {
		return
	}
	killer := event.Killer
	if killer == nil || m.kendalByPlr[killer] != event.NPC {
		return
	}
	delete(m.kendalByPlr, killer)
	p81SetFlag(killer, mdKendalDeadAttribute, true)
	if m.quest.GetStage(killer) < mdStageCorpse {
		m.quest.SetStage(killer, mdStageCorpse)
	}
	if !mdHas(killer, mdBearheadItemID) {
		mdGive(killer, mdBearheadItemID)
	}
	m.playVariant(killer, mdKendalNPCID, "fighting-the-kendal-the-kendal-killing-the-kendal")
}

func (m *mountainDaughter) handleCanAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if attacker == nil || target == nil || target.ID != mdKendalNPCID {
		return
	}
	if mdKendalDead(attacker) {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	if manager := attacker.GetDialogueManager(); manager == nil || !manager.IsActive() {
		m.playVariant(attacker, mdKendalNPCID,
			"fighting-the-kendal-the-kendal-attacking-him-before-talking-to-him")
	}
}

func (m *mountainDaughter) handleGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != mdCorpseItemID {
		return
	}
	p := event.Player
	if !mdKendalDead(p) {
		event.Handled = true
		m.playVariant(p, mdKendalNPCID,
			"fighting-the-kendal-the-kendal-trying-to-pick-up-the-corpse-of-woman-before-killing-him")
		return
	}
	if m.hasCorpse(p) {
		event.Handled = true
		m.playVariant(p, mdKendalNPCID,
			"fighting-the-kendal-the-kendal-trying-to-pick-up-another-corpse")
		return
	}
	if p81FreeSlots(p) <= 0 {
		event.Handled = true
		p.Inventory().Full()
		return
	}
	p81SetFlag(p, mdCorpseAttribute, true)
}

func (m *mountainDaughter) handleLairEnter(p *game.Player) {
	m.ensureKendal(p)
	m.ensureCorpse(p)
}

func (m *mountainDaughter) handleLairExit(p *game.Player) {
	m.removeOwnedKendal(p)
}

// ---- object interactions ----

func (m *mountainDaughter) useRopeOnBoulder(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID != mdBoulderObjectID || event.ItemID != mdRopeItemID {
		return
	}
	event.Handled = true
	if p.Skills().CurrentLevel(game.SkillAgility) < mdCampEntryAgilityLevel {
		p.SendMessage("You need an Agility level of " +
			strconv.Itoa(mdCampEntryAgilityLevel) + " to climb down here.")
		return
	}
	m.playVariant(p, mdScenerySpeakerNPCID, "entering-the-camp")
	p81Move(p, mdCampDropTile)
}

func (m *mountainDaughter) climbRockslide(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.ObjectID != mdRockslideObjectID {
		return
	}
	event.Handled = true
	stage := m.quest.GetStage(p)
	entering := p.Location().Y < mdRockslideTile.Y
	switch {
	case stage >= mdStageComplete:
		m.playVariant(p, mdGuardEntranceNPCID,
			"guard-at-entrance-to-mountain-camp-climbing-over-the-rockslide-entering-or-exiting-after-mountain-daughter-quest")
	case stage >= mdStageStarted:
		variant := "guard-at-entrance-to-mountain-camp-climbing-over-the-rockslide-exiting-before-or-during-mountain-daughter-quest"
		if entering {
			variant = "guard-at-entrance-to-mountain-camp-climbing-over-the-rockslide-entering-during-mountain-daughter-quest"
		}
		m.playVariant(p, mdGuardEntranceNPCID, variant)
	default:
		m.playVariant(p, mdGuardEntranceNPCID,
			"guard-at-entrance-to-mountain-camp-climbing-over-the-rockslide-entering-before-mountain-daughter-quest")
		return
	}
	if entering {
		p81Move(p, mdCampTile)
	} else {
		p81Move(p, mdOutsideTile)
	}
}

func (m *mountainDaughter) digMud(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.ObjectID != mdMudObjectID {
		return
	}
	event.Handled = true
	if mdHas(p, mdMudItemID) {
		return
	}
	m.playVariant(p, mdScenerySpeakerNPCID, "crisis-the-shining-pool-gathering-the-mud")
	mdGive(p, mdMudItemID)
}

func (m *mountainDaughter) climbTallTree(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.ObjectID != mdTallTreeObjectID {
		return
	}
	event.Handled = true
	if !mdFlag(p, mdMudAttribute) {
		m.playVariant(p, mdScenerySpeakerNPCID,
			"crisis-the-shining-pool-attempting-to-climbing-the-slippery-tree")
		return
	}
	m.playVariant(p, mdScenerySpeakerNPCID, "crisis-using-the-mud-on-the-tree-climbing-the-tree")
	p81Move(p, mdIslandOneTile)
}

func (m *mountainDaughter) useMudOnTree(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID != mdTallTreeObjectID || event.ItemID != mdMudItemID {
		return
	}
	event.Handled = true
	if mdFlag(p, mdMudAttribute) {
		return
	}
	p81Delete(p, mdMudItemID, 1)
	p81SetFlag(p, mdMudAttribute, true)
	m.playVariant(p, mdScenerySpeakerNPCID, "crisis-using-the-mud-on-the-tree")
}

func (m *mountainDaughter) useItemOnClump(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID != mdClumpOfRocksObjectID {
		return
	}
	use := "bad"
	switch {
	case mdIsBrokenPole(p, event.ItemID):
		use = "broken"
	case mdIsPoleOrStaff(p, event.ItemID):
		use = "ok"
	}
	event.Handled = true
	m.clumpUse[p] = use
	m.playVariant(p, mdScenerySpeakerNPCID,
		"crisis-using-the-mud-on-the-tree-jumping-across-the-clump-of-rocks")
	switch use {
	case "ok":
		p81Move(p, mdIslandTwoTile)
	case "bad":
		p81Move(p, mdShoreTile)
	}
}

func mdHasPoleOrStaff(p *game.Player) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for _, item := range p.Inventory().Items() {
		if item.ID() >= 0 && mdIsPoleOrStaff(p, item.ID()) {
			return true
		}
	}
	return false
}

func (m *mountainDaughter) jumpAcrossClump(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.ObjectID != mdClumpOfRocksObjectID {
		return
	}
	event.Handled = true
	equipped := 0
	if p.Equipment() != nil {
		equipped = p.Equipment().ItemAt(game.WeaponSlot).ID()
	}
	use := "bad"
	if mdIsPoleOrStaff(p, equipped) || mdHasPoleOrStaff(p) {
		use = "ok"
	}
	m.clumpUse[p] = use
	m.playVariant(p, mdScenerySpeakerNPCID,
		"crisis-using-the-mud-on-the-tree-jumping-across-the-clump-of-rocks")
	if use == "ok" {
		p81Move(p, mdIslandTwoTile)
	} else {
		p81Move(p, mdShoreTile)
	}
}

func (m *mountainDaughter) jumpFlatStone(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID != mdFlatStoneReturnObjID {
		return
	}
	event.Handled = true
	p81Move(event.Player, mdShoreTile)
}

func (m *mountainDaughter) usePlankOnFlatStone(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if !mdIsPlank(p, event.ItemID) {
		return
	}
	switch event.ObjectID {
	case mdFlatStoneObjectID:
		event.Handled = true
		m.plankUse[p] = "yes"
		m.playVariant(p, mdScenerySpeakerNPCID,
			"crisis-using-the-mud-on-the-tree-using-the-plank-on-the-flat-stones")
		p81Move(p, mdIslandThree)
	case mdFlatStoneReturnObjID:
		event.Handled = true
		m.playVariant(p, mdScenerySpeakerNPCID,
			"crisis-using-the-mud-on-the-tree-returning-to-shore")
	}
}

func (m *mountainDaughter) usePickaxeOnAncientRock(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID != mdAncientRockObjectID || !mdIsPickaxe(p, event.ItemID) {
		return
	}
	event.Handled = true
	if m.relationsOf(p) < 30 {
		return
	}
	m.playVariant(p, mdScenerySpeakerNPCID,
		"making-peace-removing-the-half-a-rock-from-the-ancient-rock")
}

func (m *mountainDaughter) pickThornyBush(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.ObjectID != mdThornyBushesObjectID {
		return
	}
	event.Handled = true
	stage := m.quest.GetStage(p)
	if stage < mdStageHelping || m.quest.IsComplete(p) {
		return
	}
	if m.foodOf(p) < 10 {
		return
	}
	m.playVariant(p, mdScenerySpeakerNPCID, "finding-food-obtaining-the-white-pearl-seed")
}

func (m *mountainDaughter) eatWhitePearl(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != mdWhitePearlItemID {
		return false
	}
	if !mdHas(event.Player, mdWhitePearlItemID) {
		return false
	}
	event.Handled = true
	m.pearlEaten[event.Player] = true
	m.playVariant(event.Player, mdScenerySpeakerNPCID,
		"finding-food-obtaining-the-white-pearl-seed")
	return true
}

func (m *mountainDaughter) listenToShiningPool(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if !mdShiningPoolObjIDs[event.ObjectID] {
		return
	}
	event.Handled = true
	stage := m.quest.GetStage(p)
	if stage >= mdStageComplete {
		return
	}
	if !mdOnIsland(p) {
		m.playVariant(p, mdScenerySpeakerNPCID,
			"crisis-the-shining-pool-listening-to-the-outer-shining-pools")
		return
	}
	switch {
	case stage <= mdStageStarted:
		m.playVariant(p, mdScenerySpeakerNPCID,
			"crisis-using-the-mud-on-the-tree-listening-to-the-center-shining-pool")
	case stage == mdStageHelping:
		if m.relationsOf(p) >= 60 && m.foodOf(p) >= 20 {
			m.quest.SetStage(p, mdStageKendal)
			m.playVariant(p, mdScenerySpeakerNPCID, "fighting-the-kendal-shining-pool")
			return
		}
		m.playVariant(p, mdScenerySpeakerNPCID,
			"crisis-using-the-mud-on-the-tree-listening-to-the-center-shining-pool")
	case stage == mdStageKendal || stage == mdStageFight:
		m.playVariant(p, mdScenerySpeakerNPCID, "fighting-the-kendal-shining-pool")
	case stage == mdStageCorpse:
		m.playVariant(p, mdScenerySpeakerNPCID,
			"fighting-the-kendal-talking-to-shining-pool-before-hamal")
	case stage == mdStageBurial:
		variant := "fighting-the-kendal-listening-to-the-shining-pool-before-laying-asleif-to-rest"
		if mdFlag(p, mdBuriedAttribute) {
			variant = "fighting-the-kendal-listening-to-the-shining-pool-before-building-the-cairn"
		}
		m.playVariant(p, mdScenerySpeakerNPCID, variant)
	}
}

func (m *mountainDaughter) useRocksOnMound(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID != mdBurialMoundObjectID || event.ItemID != mdMuddyRockItemID {
		return
	}
	event.Handled = true
	if !mdFlag(p, mdBuriedAttribute) || m.quest.GetStage(p) < mdStageBurial {
		return
	}
	m.playVariant(p, mdScenerySpeakerNPCID,
		"fighting-the-kendal-listening-to-the-shining-pool-before-building-the-cairn-building-the-cairn")
}

func (m *mountainDaughter) enterCave(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.ObjectID != mdCaveEntranceObjectID {
		return
	}
	event.Handled = true
	stage := m.quest.GetStage(p)
	if m.quest.IsComplete(p) || stage < mdStageKendal {
		m.playVariant(p, mdScenerySpeakerNPCID,
			"crisis-using-the-mud-on-the-tree-attempting-to-enter-the-cave")
		return
	}
	m.playVariant(p, mdScenerySpeakerNPCID, "fighting-the-kendal-entering-the-cave")
	p81Move(p, mdLairEntryTile)
	m.handleLairEnter(p)
}

func (m *mountainDaughter) exitCave(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if !mdCaveExitObjectIDs[event.ObjectID] {
		return
	}
	event.Handled = true
	m.playVariant(p, mdScenerySpeakerNPCID, "fighting-the-kendal-the-kendal-leaving-the-cave")
	p81Move(p, mdCaveMouthTile)
	m.handleLairExit(p)
}

func (m *mountainDaughter) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch {
	case event.ObjectID == mdRockslideObjectID:
		m.climbRockslide(event)
	case event.ObjectID == mdTallTreeObjectID:
		m.climbTallTree(event)
	case event.ObjectID == mdClumpOfRocksObjectID:
		m.jumpAcrossClump(event)
	case event.ObjectID == mdFlatStoneReturnObjID:
		m.jumpFlatStone(event)
	case event.ObjectID == mdMudObjectID:
		m.digMud(event)
	case mdShiningPoolObjIDs[event.ObjectID]:
		m.listenToShiningPool(event)
	case event.ObjectID == mdThornyBushesObjectID:
		m.pickThornyBush(event)
	case event.ObjectID == mdCaveEntranceObjectID:
		m.enterCave(event)
	case mdCaveExitObjectIDs[event.ObjectID]:
		m.exitCave(event)
	}
}

func (m *mountainDaughter) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch event.ObjectID {
	case mdBoulderObjectID:
		m.useRopeOnBoulder(event)
	case mdTallTreeObjectID:
		m.useMudOnTree(event)
	case mdClumpOfRocksObjectID:
		m.useItemOnClump(event)
	case mdFlatStoneObjectID, mdFlatStoneReturnObjID:
		m.usePlankOnFlatStone(event)
	case mdAncientRockObjectID:
		m.usePickaxeOnAncientRock(event)
	case mdBurialMoundObjectID:
		m.useRocksOnMound(event)
	}
}

// ---- Brundt (The Fremennik Trials owns his default
// variant selector) ----

func (m *mountainDaughter) talkToBrundt(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !brundtNPCIDs[event.NpcID] {
		return false
	}
	p := event.Player
	if m.quest.GetStage(p) < mdStageHelping {
		return false
	}
	relations := m.relationsOf(p)
	if relations < 10 || relations >= 60 {
		return false
	}
	event.Handled = true
	switch {
	case relations < 30:
		m.playVariant(p, mdBrundtNPCID, "making-peace-brundt-the-chieftain")
	case relations < 40:
		m.playVariant(p, mdBrundtNPCID, "making-peace-talking-to-brundt-before-receiving-the-rock")
	case relations < 50:
		m.playVariant(p, mdBrundtNPCID,
			"making-peace-talking-to-brundt-the-chieftain-after-obtaining-half-a-rock")
	default:
		m.playVariant(p, mdBrundtNPCID, "making-peace-talking-to-brundt-before-receiving-the-rock")
	}
	return true
}

// ---- login / logout ----

func (m *mountainDaughter) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	m.rt.refreshQuestList(p, false)
	m.removeOwnedKendal(p)
	if mdInsideLair(p.Location()) {
		m.handleLairEnter(p)
	}
	if mdFlag(p, mdBuriedAttribute) {
		m.registerBurialMound()
	}
	if m.quest.IsComplete(p) {
		m.registerBurialCairn()
	}
}

func (m *mountainDaughter) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	m.removeOwnedKendal(event.Player)
	delete(m.clumpUse, event.Player)
	delete(m.plankUse, event.Player)
	delete(m.pearlEaten, event.Player)
}

// ---- journal / rewards ----

func (m *mountainDaughter) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= mdStageComplete:
		return []string{
			"<str>I agreed to help Hamal the Chieftain find his missing daughter.</str>",
			"<str>Her spirit asked me to make peace with Rellekka and find new food.</str>",
			"<str>I killed the Kendal and buried Asleif with her necklace on the island.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= mdStageBurial:
		last := "I need to bury Asleif on the island with one of her possessions."
		if mdFlag(p, mdBuriedAttribute) {
			last = "I need to build a cairn on Asleif's burial mound with 5 muddy rocks."
		}
		return []string{
			"<str>I agreed to help Hamal the Chieftain find his missing daughter.</str>",
			"<str>I convinced Hamal of Asleif's death and he asked for a burial.</str>",
			"",
			last,
		}
	case stage >= mdStageCorpse:
		if m.hasCorpse(p) {
			return []string{
				"<str>I agreed to help Hamal the Chieftain find his missing daughter.</str>",
				"<str>I killed the Kendal and recovered Asleif's corpse.</str>",
				"",
				"I should take Asleif's corpse to <col=800000>Hamal</col>.",
			}
		}
		return []string{
			"<str>I agreed to help Hamal the Chieftain find his missing daughter.</str>",
			"<str>The Kendal is dead. I should take Asleif's remains from his cave.</str>",
		}
	case stage >= mdStageKendal:
		return []string{
			"<str>I agreed to help Hamal the Chieftain find his missing daughter.</str>",
			"<str>I made peace with Rellekka and found the White Pearl fruit.</str>",
			"",
			"Asleif's spirit says the creature that killed her dragged her north.",
			"I should enter the <col=800000>cave</col> by the pool.",
		}
	case stage >= mdStageHelping:
		lines := []string{
			"<str>I agreed to help Hamal the Chieftain find his missing daughter.</str>",
			"<str>Asleif's spirit asked me to help her tribe survive.</str>",
			"",
		}
		if m.relationsOf(p) >= 60 {
			lines = append(lines, "<str>I made peace between the camp and Rellekka.</str>")
		} else {
			lines = append(lines, "I need to make peace between the camp and <col=800000>Rellekka</col>.")
		}
		if m.foodOf(p) >= 20 {
			lines = append(lines, "<str>I found the camp a new supply of food.</str>")
		} else {
			lines = append(lines, "I need to find a new food supply for the camp.")
		}
		return lines
	case stage >= mdStageStarted:
		return []string{
			"<str>I agreed to help Hamal the Chieftain look for his daughter, Asleif.</str>",
			"",
			"I should search for clues by the <col=800000>shining pool</col> north-west",
			"of the Mountain Camp, and speak to her fiance <col=800000>Ragnar</col>.",
		}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>Hamal the Chieftain</col>",
			"in the <col=800000>Mountain Camp</col>, east of Rellekka.",
			"",
			"I will need a rope, pickaxe, axe, plank and gloves.",
		}
	}
}

func mdReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillAttack, 1000)
	p.Skills().AddExperiences(game.SkillPrayer, 2000)
}

func registerMountainDaughter(rt *runtime, api *plugins.Api) *mountainDaughter {
	m := &mountainDaughter{
		rt: rt, api: api,
		clumpUse:    map[*game.Player]string{},
		plankUse:    map[*game.Player]string{},
		pearlEaten:  map[*game.Player]bool{},
		kendalByPlr: map[*game.Player]*game.NPC{},
	}
	api.PersistAttribute(mdRelationsAttribute)
	api.PersistAttribute(mdFoodAttribute)
	api.PersistAttribute(mdMudAttribute)
	api.PersistAttribute(mdCorpseAttribute)
	api.PersistAttribute(mdNecklaceAttribute)
	api.PersistAttribute(mdKendalDeadAttribute)
	api.PersistAttribute(mdBurialTaskAttribute)
	api.PersistAttribute(mdBuriedAttribute)
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "mountain_daughter",
		Name:            mdPage,
		VarpID:          mdVarp,
		HasVarp:         true,
		VarbitID:        mdVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(mdStageStarted),
		CompletionValue: intPtr(mdStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: 2000, Label: "Prayer"},
			{SkillID: game.SkillAttack, Amount: 1000, Label: "Attack"},
		},
		ScrollItemID:    intPtr(mdBearheadItemID),
		RewardItemLabel: "A Bearhead",
		OtherRewards:    []string{"The ability to pass into the Mountain Camp"},
		BuildJournal:    m.journal,
		OnReward:        mdReward,
	})
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", m.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnNpcInteraction("Brundt the Chieftain", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkToBrundt,
	})
	api.OnCanAttack(m.handleCanAttack)
	api.OnNpcDeath(m.handleNpcDeath)
	api.OnGroundItemPickup(m.handleGroundItemPickup)
	api.OnItemActionNamed("Corpse of woman", map[string]plugins.ItemActionHandler{
		"Bury": m.buryAsleif,
	}, nil)
	api.OnItemActionNamed("White pearl", map[string]plugins.ItemActionHandler{
		"Eat": m.eatWhitePearl,
	}, nil)
	noted := false
	api.OnItemOnObject(m.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(m.handleObjectInteraction)
	api.OnZoneEnter(mdLairZone, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			m.handleLairEnter(event.Player)
		}
	})
	api.OnZoneExit(mdLairZone, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			m.handleLairExit(event.Player)
		}
	})
	api.OnPlayerLogin(m.handleLogin)
	api.OnPlayerLogout(m.handleLogout)
	return m
}
