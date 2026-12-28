package quests

import (
	"regexp"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Shadows of Custodia (members), ported from
// ShadowsOfCustodia.Quest.js (1,148 lines).
//
// The words come from the "Shadows of Custodia" transcript
// page. Progress lives in varbit 16632 ("soc", varp 4734
// "soc_main", bits 0-5); the quest-list script treats varbit
// 16632 >= 24 as complete. The client's Auburndale quest locs
// are base "null" multi-locs that transform off this same
// varbit, which pins the stage checkpoints further: 56417
// (Plank) -> 56418 "Plank" (Inspect) at stages 6-9, 56422/
// 56423 (Puddle) -> 56420 "Puddle" (Inspect) around the trail,
// 56424 (Bed) -> 56426 and 56429 (Window) -> 56430 at stage 5,
// 56432 (Wall) transforms off varbit 16659 ("soc_wall_state"):
// 1 Inspect, 2 Reinforce, 3 reinforced.
//
// Stages (live checkpoints): 0 not started, 2 read the notice
// board, 4 asked around (Ictus gates this), 5 parents let you
// search their house (wall inspectable), 6 scratched wall
// inspected (puddles appear), 8 puddle inspected (plank
// reachable), 9 wet fabric scrap fished off the plank, 10
// scrap shown to the parents, 12 inside the Stalker Den, 14
// the boys are back in Auburnvale, 15 reinforcing the wall /
// Captain Ariadna's willow longbows, 16 both tasks done (the
// boys are awake), 18 the boys told you about Antos, 20 the
// strange creatures are dead, 22 Antos brought home, 24
// complete.
//
// One-shot flags mirror the quest's own varbits in the same
// varp: 16633 barkeep, 16634 shopkeep, 16635 citizen, 16639
// sillyman (Ictus), 16640 wallrepair, 16641 bowsmade (0 none,
// 1 agreed, 2 handed in), 16644 parents, 16649 plankfound,
// 16652 preboys chat, 16653 stalkers encountered, 16654 guard
// captain, 16659 wall state. The fabric-destroyed /
// creatures-slain / met flags are private.
//
// Requirements: Children of the Sun, 54 Slayer, 45 Fishing,
// 41 Construction, 36 Hunter (read through the quest registry
// and skill levels; the start hook refuses otherwise).
//
// Rewards: 2 Quest Points, 10,000 Slayer, 4,000 Hunter, 3,000
// Fishing and 3,000 Construction XP, and access to the Stalker
// Den. Completion jingle 153, message colour 0ab0ff, scroll
// icon the antler guard (31081), other-rewards before XP.
//
// Gaps (upstream's own, kept): the shared Ladders plugin owns
// the house ladder, so
// "helping-around-town-attempting-to-climb-the-ladder" plays by
// walking the player back down when they reach the upstairs
// zone during stages 14-15. The parents'
// "talking-to-them-again-before-talking-to-ictus" and the
// bartender's repeat branch both end in a wiki "above" jump
// this server's resolver cannot target on this page (all
// variants share the "parents" family), so the first
// conversations replay instead. The wet fabric scrap has no
// cache actions, so its Inspect flavour variant cannot be
// triggered; choosing Destroy plays the destroy variant from
// the drop policy (replacing the shared DestroyItem
// confirmation) and destroys the scrap. The fishing rod world
// spawn is registered per-player at the wiki's spawn tile
// because it is missing from ground-items.json; the hammer
// spawn is not simulated (the general store sells hammers).
// Multi-speaker cutscenes (Ariadna's lines inside Antos's
// rescue conversation) share the speaking NPC's chathead, as
// startTranscript has no speaker index. The den's injured boy
// and cave Antos are owner-only spawns; the town Antos from
// npc-spawns.json keeps the generic line. Den entry and the
// boys/Antos return moves use the captured fade beats; den
// entry adds the captured rockslide locs through a private
// QuestScene. The quest completes at the end of the rescue
// conversation (its final Ariadna line), which is where the
// transcript puts her scene, rather than after a separate talk
// with her.

const (
	socPage      = "Shadows of Custodia"
	socStartHook = "quest:shadows-of-custodia:start"

	socVarp           = 4734 // "soc_main"
	socVarbitStage    = 16632
	socVarbitBarkeep  = 16633
	socVarbitShopkeep = 16634
	socVarbitCitizen  = 16635
	socVarbitSillyman = 16639
	socVarbitWallFix  = 16640
	socVarbitBows     = 16641
	socVarbitParents  = 16644
	socVarbitPlank    = 16649
	socVarbitPreboys  = 16652
	socVarbitStalkers = 16653
	socVarbitCaptain  = 16654
	socVarbitWall     = 16659

	socStageStarted   = 2
	socStageAsked     = 4
	socStageHouse     = 5
	socStageWall      = 6
	socStagePuddle    = 8
	socStageFabric    = 9
	socStageMountains = 10
	socStageDen       = 12
	socStageBoysHome  = 14
	socStageTasks     = 15
	socStageTasksDone = 16
	socStageBoysTalk  = 18
	socStageCreatures = 20
	socStageAntosHome = 22
	socStageComplete  = 24

	socFlagsAttr = "quest.shadows_of_custodia.flags"
	socBowsAttr  = "quest.shadows_of_custodia.bows"

	socBitBarkeep    = 1 << 0
	socBitShopkeep   = 1 << 1
	socBitCitizen    = 1 << 2
	socBitSillyman   = 1 << 3
	socBitWallRepair = 1 << 4
	socBitParents    = 1 << 5
	socBitPlankFound = 1 << 6
	socBitFabricGone = 1 << 7
	socBitStalkers   = 1 << 8
	socBitCaptain    = 1 << 9
	socBitPreboys    = 1 << 10
	socBitCreatures  = 1 << 11
	socBitAriadnaMet = 1 << 12

	socMarcusNPC     = 14208
	socAntosNPC      = 14209 // the cave Antos
	socIctusNPC      = 14212
	socAemiliaNPC    = 14213
	socFrancisNPC    = 14214
	socInjuredBoyNPC = 14215 // the den spawn
	socShasNPC       = 14216
	socAriadnaNPC    = 14218
	socEtzNPC        = 14219
	socShopkeeperNPC = 14656
	socBartenderNPC  = 14660
	socCreatureNPC   = 14706

	socNoticeBoardObj = 56416 // at (1396,3356)
	socCaveEnterObj   = 56439 // at (1295,3373)
	socCaveExitObj    = 56440 // at (1295,9768)
	// Base "null" multi-locs: the client clicks the
	// varbit-selected transform, the server resolves back to
	// these.
	socPlankObj = 56417 // -> 56418 "Plank" Inspect at stages 6-9

	socWetFabric   = 30936
	socMapleLogs   = 1517
	socWillowBow   = 847
	socHammer      = 2347
	socFishingRod  = 307
	socWallLogCost = 4
	socLongBowCost = 4
	socAntlerGuard = 31081 // the completed-scroll icon

	socSlayerReq       = 54
	socFishingReq      = 45
	socConstructionReq = 41
	socHunterReq       = 36
)

var (
	socFlagVarbits = map[int]int{
		socBitBarkeep:    socVarbitBarkeep,
		socBitShopkeep:   socVarbitShopkeep,
		socBitCitizen:    socVarbitCitizen,
		socBitSillyman:   socVarbitSillyman,
		socBitWallRepair: socVarbitWallFix,
		socBitParents:    socVarbitParents,
		socBitPlankFound: socVarbitPlank,
		socBitStalkers:   socVarbitStalkers,
		socBitCaptain:    socVarbitCaptain,
		socBitPreboys:    socVarbitPreboys,
	}
	socParentNPCs = map[int]bool{socAemiliaNPC: true, socFrancisNPC: true}
	socBoyNPCs    = map[int]bool{
		socShasNPC: true, socEtzNPC: true, socInjuredBoyNPC: true, 14221: true,
		14217: true, // soc_injured_person_intown
		14220: true, // soc_etz_multi
	}
	socPuddleObjs = map[int]bool{56422: true, 56423: true} // -> 56420 "Puddle" Inspect
	// Varbit 16659 transforms the hidden base 56432 through
	// 56434/56433/56435/56436; the visible state (not the base)
	// is what the client clicks.
	socWallObjs    = map[int]bool{56432: true, 56433: true, 56434: true, 56435: true, 56436: true}
	socRodItemIDs  = map[int]bool{307: true, 309: true, 1585: true}
	socDenLanding  = game.Location{X: 1296, Y: 9767, Z: 0}
	socCaveMouth   = game.Location{X: 1295, Y: 3376, Z: 0}
	socBoyTile     = game.Location{X: 1298, Y: 9757, Z: 0}
	socAntosTile   = game.Location{X: 1337, Y: 9753, Z: 0}
	socCreatureAt  = []game.Location{{X: 1331, Y: 9757, Z: 0}, {X: 1328, Y: 9753, Z: 0}, {X: 1331, Y: 9749, Z: 0}}
	socTownLanding = game.Location{X: 1381, Y: 3359, Z: 0}
	socAriadnaLand = game.Location{X: 1369, Y: 3344, Z: 0}
	socLadderLand  = game.Location{X: 1380, Y: 3357, Z: 0}
	// Wiki spawn point for the quest fishing rod.
	socRodSpawnTile = game.Location{X: 1331, Y: 3330, Z: 0}
	// The Stalker Den is map regions 5272/5273/5016
	// (x 1216-1343, y 9728-9855).
	socDenZone      = plugins.Zone{MinX: 1216, MaxX: 1343, MinY: 9728, MaxY: 9855, Levels: []int{0}}
	socUpstairsZone = plugins.Zone{MinX: 1378, MaxX: 1383, MinY: 3357, MaxY: 3360, Levels: []int{1}}

	socBehindYou   = regexp.MustCompile(`(?i)behind\.\.\. you`)
	socAllTheBest  = regexp.MustCompile(`(?i)all the best, traveller`)
	socJournalHist = []string{
		"<str>I read the notice board in the Auburn Pub and offered to help find</str>",
		"<str>Auburnvale's missing people.</str>",
		"<str>I followed a trail of strange puddles from the missing boys' house to</str>",
		"<str>the Custodia Pass and brought the two boys home from a cave there.</str>",
		"<str>I reinforced the wall of their house, armed the guard with longbows and</str>",
		"<str>rescued Antos from the strange creatures in the Stalker Den.</str>",
	}
)

type socDenNPCs struct {
	boy   *game.NPC
	antos *game.NPC
}

type shadowsOfCustodia struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	scenes  *QuestScenes
	den     map[*game.Player]*socDenNPCs
	creat   map[*game.Player]map[*game.NPC]bool
	creatOf map[*game.NPC]*game.Player
}

func (s *shadowsOfCustodia) flags(p *game.Player) int { return p81Attr(p, socFlagsAttr) }

func (s *shadowsOfCustodia) hasFlag(p *game.Player, bit int) bool {
	return s.flags(p)&bit != 0
}

func (s *shadowsOfCustodia) setFlag(p *game.Player, bit int) {
	if s.hasFlag(p, bit) {
		return
	}
	p.SetAttribute(socFlagsAttr, s.flags(p)|bit)
	if varbit, ok := socFlagVarbits[bit]; ok {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(varbit, 1)
		}
	}
}

func (s *shadowsOfCustodia) bowsMade(p *game.Player) int { return p81Attr(p, socBowsAttr) }

func (s *shadowsOfCustodia) setBowsMade(p *game.Player, value int) {
	if s.bowsMade(p) == value {
		return
	}
	p.SetAttribute(socBowsAttr, value)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(socVarbitBows, value)
	}
}

func socHasLongbows(p *game.Player) bool { return p81Has(p, socWillowBow, socLongBowCost) }

// Once wall and guard bow tasks are both done, the boys are
// awake.
func (s *shadowsOfCustodia) syncTasksDone(p *game.Player) {
	if s.hasFlag(p, socBitWallRepair) && s.hasFlag(p, socBitCaptain) &&
		s.quest.GetStage(p) < socStageTasksDone {
		s.quest.SetStage(p, socStageTasksDone)
	}
}

func (s *shadowsOfCustodia) wallState(p *game.Player) int {
	if s.hasFlag(p, socBitWallRepair) {
		return 3
	}
	stage := s.quest.GetStage(p)
	switch {
	case stage >= socStageTasks:
		return 2
	case stage >= socStageFabric:
		return 0
	case stage >= socStageHouse:
		return 1
	}
	return 0
}

func (s *shadowsOfCustodia) syncProgressVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	bits := s.flags(p)
	for bit, varbit := range socFlagVarbits {
		value := 0
		if bits&bit != 0 {
			value = 1
		}
		sender.SendVarbit(varbit, value)
	}
	sender.SendVarbit(socVarbitBows, s.bowsMade(p))
	sender.SendVarbit(socVarbitWall, s.wallState(p))
}

func (s *shadowsOfCustodia) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	return k132aQuestComplete(s.rt, p, "children_of_the_sun") &&
		skills.MaxLevel(game.SkillSlayer) >= socSlayerReq &&
		skills.MaxLevel(game.SkillFishing) >= socFishingReq &&
		skills.MaxLevel(game.SkillConstruction) >= socConstructionReq &&
		skills.MaxLevel(game.SkillHunter) >= socHunterReq
}

// ---- variant selection ----

func (s *shadowsOfCustodia) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	var variant string
	switch {
	case ctx.NpcID == socMarcusNPC:
		variant = s.selectMarcus(p)
	case ctx.NpcID == socIctusNPC:
		variant = s.selectIctus(p)
	case ctx.NpcID == socBartenderNPC:
		variant = s.selectBartender(p)
	case ctx.NpcID == socShopkeeperNPC:
		variant = s.selectShopkeeper(p)
	case socParentNPCs[ctx.NpcID]:
		variant = s.selectParents(p)
	case ctx.NpcID == socAriadnaNPC:
		variant = s.selectAriadna(p)
	case socBoyNPCs[ctx.NpcID]:
		variant = s.selectBoys(p)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(socPage, variant)
}

func (s *shadowsOfCustodia) selectMarcus(p *game.Player) string {
	stage := s.quest.GetStage(p)
	switch {
	case stage == 0:
		return "" // the pub's flat standard dialogue
	case s.quest.IsComplete(p):
		return "post-quest-dialogue-talking-to-marcus"
	case stage >= socStageTasks:
		return "helping-around-town-talking-to-marcus"
	case s.hasFlag(p, socBitCitizen):
		return "parents-anguish-talking-to-marcus-talking-to-marcus-again"
	}
	return "parents-anguish-talking-to-marcus"
}

func (s *shadowsOfCustodia) selectIctus(p *game.Player) string {
	if s.quest.IsComplete(p) {
		return "post-quest-dialogue-talking-to-ictus"
	}
	// The dump has no pre-quest Ictus page, so the first quest
	// chat plays for it too.
	if s.hasFlag(p, socBitSillyman) {
		return "parents-anguish-talking-to-ictus-talking-to-ictus-again"
	}
	return "parents-anguish-talking-to-ictus"
}

func (s *shadowsOfCustodia) selectBartender(p *game.Player) string {
	if s.quest.GetStage(p) == 0 {
		return ""
	}
	// After the missing-people chat the pub's own page (and its
	// shop) returns; the dump's repeat branch jumps "above" in
	// a way this server cannot target.
	if s.hasFlag(p, socBitBarkeep) {
		return ""
	}
	return "parents-anguish-talking-to-the-bartender"
}

func (s *shadowsOfCustodia) selectShopkeeper(p *game.Player) string {
	if s.quest.GetStage(p) == 0 {
		return ""
	}
	// Back to the general store's own page so its shop option
	// keeps working.
	if s.hasFlag(p, socBitShopkeep) {
		return ""
	}
	return "parents-anguish-talking-to-the-shopkeeper"
}

func (s *shadowsOfCustodia) selectParents(p *game.Player) string {
	stage := s.quest.GetStage(p)
	switch {
	case stage == 0:
		return "" // "before-starting-shadows-of-custodia"
	case s.quest.IsComplete(p):
		return "post-quest-dialogue-talking-to-aemilia-or-francis"
	case stage >= socStageBoysTalk:
		return "rescuing-antos-talking-to-aemilia-or-francis"
	case stage >= socStageBoysHome:
		return "helping-around-town-talking-to-aemilia-or-francis"
	case stage >= socStageMountains:
		return "parents-anguish-talking-to-aemilia-or-francis-again"
	case stage >= socStageFabric:
		return "parents-anguish-talking-to-aemilia-or-francis-after-finding-the-fabric"
	case stage >= socStageWall:
		return "parents-anguish-talking-to-aemilia-or-francis-talking-to-them-again-after-finding-the-scratches-puddles"
	case s.hasFlag(p, socBitParents):
		return "parents-anguish-talking-to-aemilia-or-francis-talking-to-them-again-after-talking-to-ictus"
	}
	// Until they trust the player the first conversation
	// replays; it carries the Ictus conditions itself, so a
	// refused player just talks again to get in.
	return "parents-anguish-talking-to-aemilia-or-francis"
}

func (s *shadowsOfCustodia) selectAriadna(p *game.Player) string {
	stage := s.quest.GetStage(p)
	switch {
	case stage == 0:
		return "" // her flat standard dialogue
	case s.quest.IsComplete(p):
		return "post-quest-dialogue-talking-to-captain-ariadna"
	case stage >= socStageBoysTalk:
		return "rescuing-antos-talking-to-captain-ariadna"
	case stage >= socStageBoysHome:
		// Handing the bows in overrides the "still fetching
		// them" reminder.
		if s.bowsMade(p) >= 2 || socHasLongbows(p) {
			return "helping-around-town-talking-to-captain-ariadna-talking-to-her-again"
		}
		if s.bowsMade(p) >= 1 {
			return "helping-around-town-talking-to-captain-ariadna-without-all-four-longbows"
		}
		return "helping-around-town-talking-to-captain-ariadna"
	case stage >= socStagePuddle:
		return "parents-anguish-talking-to-aemilia-or-francis-talking-to-ariadna-again-after-inspecting-puddles"
	case s.hasFlag(p, socBitAriadnaMet):
		return "parents-anguish-talking-to-captain-ariadna-talking-to-ariadna-again"
	}
	return "parents-anguish-talking-to-captain-ariadna"
}

func (s *shadowsOfCustodia) selectBoys(p *game.Player) string {
	stage := s.quest.GetStage(p)
	switch {
	case s.quest.IsComplete(p):
		return "post-quest-dialogue-talking-to-shas-or-etz"
	case stage >= socStageBoysTalk:
		return "rescuing-antos-talking-to-etz-or-shas-talking-to-them-again"
	case stage >= socStageTasksDone:
		return "rescuing-antos-talking-to-etz-or-shas"
	case stage >= socStageMountains && stage < socStageBoysHome:
		return "parents-anguish-talking-to-etz"
	}
	// Stages 14-15 and before: either the boys are resting or
	// the ladder is in the way, so the "come back later" line
	// is the closest the dump has.
	return "helping-around-town-attempting-to-climb-the-ladder"
}

// ---- prose conditions ----

func socIsQuestPage(pages []plugins.NpcDialoguePage) bool {
	for _, page := range pages {
		if page.Page == socPage {
			return true
		}
	}
	return false
}

func (s *shadowsOfCustodia) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if !socIsQuestPage(event.Pages) {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "Mh6NHP": // notice board: not started
		return p81Answer(s.quest.GetStage(p) == 0)
	case "XMeGOU": // notice board: started
		return p81Answer(s.quest.GetStage(p) != 0)
	case "d2x19D": // bartender: first conversation
		return p81Answer(!s.hasFlag(p, socBitBarkeep))
	case "dnZSt6": // bartender: repeat
		return p81Answer(s.hasFlag(p, socBitBarkeep))
	case "sE-Xte": // shopkeeper: first conversation
		return p81Answer(!s.hasFlag(p, socBitShopkeep))
	case "SzvahS": // shopkeeper: repeat
		return p81Answer(s.hasFlag(p, socBitShopkeep))
	case "crIEJs": // parents: not talked to Ictus
		return p81Answer(!s.hasFlag(p, socBitSillyman))
	case "dfjxEe": // parents: talked to Ictus
		return p81Answer(s.hasFlag(p, socBitSillyman))
	case "VUkRy-": // parents: nothing found yet
		return p81Answer(!s.hasFlag(p, socBitPlankFound))
	case "JAMzez": // parents: found the scrap and still have it
		return p81Answer(s.hasFlag(p, socBitPlankFound) && p81Has(p, socWetFabric, 1))
	case "3Zcn7L": // parents: found and destroyed the scrap
		// The only ways to lose the scrap are this plugin's
		// destroy route, so a found-but-missing scrap is treated
		// as destroyed rather than a dead end.
		return p81Answer(s.hasFlag(p, socBitFabricGone) ||
			(s.hasFlag(p, socBitPlankFound) && !p81Has(p, socWetFabric, 1)))
	case "SVrFyl": // parents: wall reinforced, captain not yet told
		return p81Answer(s.hasFlag(p, socBitWallRepair) && !s.hasFlag(p, socBitCaptain))
	case "nKSjoK", "Qf3QS8", "tt_IHB": // parents: captain not talked to
		return p81Answer(!s.hasFlag(p, socBitCaptain))
	case "YHJ4xt": // parents: wall not reinforced, captain not told
		return p81Answer(!s.hasFlag(p, socBitWallRepair) && !s.hasFlag(p, socBitCaptain))
	case "1fB80N": // parents: wall not reinforced, captain told
		return p81Answer(!s.hasFlag(p, socBitWallRepair) && s.hasFlag(p, socBitCaptain))
	case "WTjypu", "xSlkKw": // parents: agreed to get longbows
		return p81Answer(s.bowsMade(p) >= 1)
	case "ozNjKq": // parents: all tasks finished
		return p81Answer(s.hasFlag(p, socBitWallRepair) && s.hasFlag(p, socBitCaptain))
	case "7Ufx1r": // Ariadna: not enough longbows
		return p81Answer(!socHasLongbows(p))
	case "RfYDW_": // Ariadna: enough longbows
		return p81Answer(socHasLongbows(p))
	case "JwwoQ8", "jnCLDv": // boys not talked to yet
		return p81Answer(!s.hasFlag(p, socBitPreboys))
	case "TvxADb", "B3lvui": // boys talked to
		return p81Answer(s.hasFlag(p, socBitPreboys))
	}
	return nil
}

// Side effects of the chosen condition branch.
func (s *shadowsOfCustodia) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "dfjxEe": // the parents trust the player and allow the search
		s.setFlag(p, socBitParents)
		if s.quest.GetStage(p) < socStageHouse {
			s.quest.SetStage(p, socStageHouse)
		}
		s.syncProgressVarbits(p)
	case "JAMzez", "3Zcn7L": // the scrap was recognised; head for the mountains
		if s.quest.GetStage(p) < socStageMountains {
			s.quest.SetStage(p, socStageMountains)
		}
	case "SVrFyl", "YHJ4xt", "1fB80N": // the wall-task chat opens the helping phase
		if s.quest.GetStage(p) < socStageTasks {
			s.quest.SetStage(p, socStageTasks)
			s.syncProgressVarbits(p)
		}
	case "ozNjKq": // wall reinforced and captain told: the boys are awake
		if s.quest.GetStage(p) < socStageTasksDone {
			s.quest.SetStage(p, socStageTasksDone)
		}
	case "7Ufx1r", "RfYDW_": // the captain asked for four willow longbows
		s.setFlag(p, socBitCaptain)
		if s.bowsMade(p) < 1 {
			s.setBowsMade(p, 1)
		}
	}
}

// Scene directions and item hand-ins carried by message/action
// steps.
func (s *shadowsOfCustodia) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "ceSMzY": // hooked a bit of fabric off the plank
		event.Handled = true
		if event.Text != "" {
			p.SendMessage(event.Text)
		}
		if !p81Has(p, socWetFabric, 1) {
			p81Give(p, socWetFabric, 1)
		}
		s.setFlag(p, socBitPlankFound)
		if s.quest.GetStage(p) < socStageFabric {
			s.quest.SetStage(p, socStageFabric)
		}
	case "Z1OThu": // the destroy narrative ends; the scrap is gone
		event.Handled = true
		event.End = true
		if p81Has(p, socWetFabric, 1) {
			p81Delete(p, socWetFabric, 1)
		}
		s.setFlag(p, socBitFabricGone)
	case "I09FpK": // carried the boys back to Auburnvale
		event.Handled = true
		if event.Text != "" {
			p.SendMessage(event.Text)
		}
		s.removeDenNPC(p, true)
		s.scenes.Fade(p, true)
		s.scenes.Later(p, 2, func() {
			p81Move(p, socTownLanding)
			if s.quest.GetStage(p) < socStageBoysHome {
				s.quest.SetStage(p, socStageBoysHome)
			}
			s.syncProgressVarbits(p)
			s.scenes.Fade(p, false)
			s.scenes.Later(p, 2, func() { s.scenes.CloseFade(p) })
		})
	case "atm-AZ", "c3igWy": // handed the four longbows to Ariadna
		event.Handled = true
		// The hand-in action is the durable source of the
		// guard-captain flag. The transcript condition is not a
		// reliable completion hook in the shipped dialogue
		// runner, so keep this idempotent and recover old saves
		// that already show bowsMade=2 but lost the flag.
		if s.quest.GetStage(p) < socStageTasks {
			return
		}
		if s.bowsMade(p) < 2 && socHasLongbows(p) {
			if event.Text != "" {
				p.SendMessage(event.Text)
			}
			p81Delete(p, socWillowBow, socLongBowCost)
			s.setBowsMade(p, 2)
		}
		if s.bowsMade(p) >= 2 {
			s.setFlag(p, socBitCaptain)
			s.syncProgressVarbits(p)
			s.syncTasksDone(p)
		}
	case "d0esGd": // carried Antos back to Auburnvale
		event.Handled = true
		if event.Text != "" {
			p.SendMessage(event.Text)
		}
		s.removeDenNPC(p, false)
		// The Ariadna continuation in this same transcript
		// completes on stage 22; write it before the fade so the
		// final captured line can complete once.
		if s.quest.GetStage(p) < socStageAntosHome {
			s.quest.SetStage(p, socStageAntosHome)
		}
		s.scenes.Fade(p, true)
		s.scenes.Later(p, 2, func() {
			p81Move(p, socAriadnaLand)
			s.scenes.Fade(p, false)
			s.scenes.Later(p, 2, func() { s.scenes.CloseFade(p) })
		})
	}
}

// First-line flags and the rescue conversation's cutscene
// beats.
func (s *shadowsOfCustodia) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	started := s.quest.GetStage(p) >= socStageStarted
	switch {
	case started && event.NPCID == socIctusNPC && !s.hasFlag(p, socBitSillyman):
		s.setFlag(p, socBitSillyman)
		// Ictus completes the "ask around" step; the shopkeeper
		// is optional.
		if s.quest.GetStage(p) < socStageAsked {
			s.quest.SetStage(p, socStageAsked)
		}
	case started && event.NPCID == socMarcusNPC && !s.hasFlag(p, socBitCitizen):
		s.setFlag(p, socBitCitizen)
	case started && event.NPCID == socBartenderNPC && !s.hasFlag(p, socBitBarkeep):
		s.setFlag(p, socBitBarkeep)
	case started && event.NPCID == socShopkeeperNPC && !s.hasFlag(p, socBitShopkeep):
		s.setFlag(p, socBitShopkeep)
	case started && event.NPCID == socAriadnaNPC && !s.hasFlag(p, socBitAriadnaMet):
		s.setFlag(p, socBitAriadnaMet)
	case socBoyNPCs[event.NPCID] && s.quest.GetStage(p) == socStageTasksDone &&
		!s.hasFlag(p, socBitPreboys):
		s.setFlag(p, socBitPreboys)
		s.quest.SetStage(p, socStageBoysTalk)
	case event.NPCID == socAntosNPC && s.quest.GetStage(p) >= socStageBoysTalk &&
		s.quest.GetStage(p) < socStageComplete && !s.hasFlag(p, socBitStalkers):
		if socBehindYou.MatchString(event.Text) {
			s.setFlag(p, socBitStalkers)
			s.spawnCreatures(p)
		}
	case event.NPCID == socAntosNPC && s.quest.GetStage(p) == socStageAntosHome &&
		socAllTheBest.MatchString(event.Text) && !s.quest.IsComplete(p):
		s.quest.Complete(p, CompleteOptions{})
	}
}

func (s *shadowsOfCustodia) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != socStartHook {
		return
	}
	p := event.Player
	if s.quest.GetStage(p) != 0 {
		return
	}
	if !s.meetsRequirements(p) {
		p.SendMessage("You do not meet all of the requirements to start Shadows of Custodia.")
		return
	}
	s.quest.SetStage(p, socStageStarted)
	p.SendMessage("You've started a new quest: <col=0ab0ff>Shadows of Custodia</col>")
}

// ---- object interactions ----

func socObjectAction(event *plugins.ObjectInteractionEvent) string {
	if event.Definition == nil {
		return ""
	}
	interactions := event.Definition.Interactions()
	if event.ClickType < 1 || event.ClickType > len(interactions) {
		return ""
	}
	return interactions[event.ClickType-1]
}

func (s *shadowsOfCustodia) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	action := socObjectAction(event)
	stage := s.quest.GetStage(p)
	switch {
	case event.ObjectID == socNoticeBoardObj:
		if action != "Check" {
			return
		}
		event.Handled = true
		s.rt.startTranscript(p, socAemiliaNPC, socPage,
			"parents-anguish-reading-the-noticeboard", nil)
	case event.ObjectID == socPlankObj:
		if action != "Inspect" {
			return
		}
		event.Handled = true
		variant := "parents-anguish-finding-the-fabric-inspecting-the-plank"
		if stage >= socStageFabric {
			variant = "parents-anguish-finding-the-fabric-reinspecting-the-plank"
		}
		s.rt.startTranscript(p, socAemiliaNPC, socPage, variant, nil)
	case socPuddleObjs[event.ObjectID]:
		if action != "Inspect" {
			return
		}
		event.Handled = true
		s.rt.startTranscript(p, socAemiliaNPC, socPage,
			"parents-anguish-finding-the-fabric-inspecting-a-puddle", nil)
		if stage < socStagePuddle {
			s.quest.SetStage(p, socStagePuddle)
		}
	case socWallObjs[event.ObjectID]:
		switch action {
		case "Inspect":
			event.Handled = true
			s.rt.startTranscript(p, socAemiliaNPC, socPage,
				"parents-anguish-finding-the-fabric-inspecting-the-wall", nil)
			if stage < socStageWall {
				s.quest.SetStage(p, socStageWall)
			}
		case "Reinforce":
			event.Handled = true
			// Quest Helper only exposes Reinforce once the boys
			// are home (stage 15).
			if stage < socStageTasks {
				s.rt.startTranscript(p, socAemiliaNPC, socPage,
					"parents-anguish-finding-the-fabric-inspecting-the-wall", nil)
				if stage < socStageWall {
					s.quest.SetStage(p, socStageWall)
				}
				return
			}
			s.reinforceWall(p)
		}
	case event.ObjectID == socCaveEnterObj:
		if action != "Enter" {
			return
		}
		event.Handled = true
		s.enterDen(p, stage)
	case event.ObjectID == socCaveExitObj:
		if action != "Exit" {
			return
		}
		event.Handled = true
		p81Move(p, socCaveMouth)
	}
}

func (s *shadowsOfCustodia) reinforceWall(p *game.Player) {
	hasLogs := p81Has(p, socMapleLogs, socWallLogCost)
	hasHammer := p81Has(p, socHammer, 1)
	if !hasLogs || !hasHammer {
		variant := "helping-around-town-reinforcing-the-wall-without-enough-logs"
		if hasLogs {
			variant = "helping-around-town-reinforcing-the-wall-without-a-hammer-even-with-logs"
		}
		s.rt.startTranscript(p, socAemiliaNPC, socPage, variant, nil)
		return
	}
	p81Delete(p, socMapleLogs, socWallLogCost)
	s.setFlag(p, socBitWallRepair)
	s.syncProgressVarbits(p)
	s.syncTasksDone(p)
	s.rt.startTranscript(p, socAemiliaNPC, socPage,
		"helping-around-town-reinforcing-the-wall", nil)
}

// Fishing rod onto the plank hooks the wet fabric scrap.
func (s *shadowsOfCustodia) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event.ObjectID != socPlankObj || !socRodItemIDs[event.ItemID] {
		return
	}
	event.Handled = true
	p := event.Player
	stage := s.quest.GetStage(p)
	if stage < socStageWall {
		return
	}
	if stage >= socStageFabric {
		s.rt.startTranscript(p, socAemiliaNPC, socPage,
			"parents-anguish-finding-the-fabric-reinspecting-the-plank", nil)
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need more inventory space.")
		return
	}
	s.rt.startTranscript(p, socAemiliaNPC, socPage,
		"parents-anguish-finding-the-fabric-using-a-fishing-rod-on-the-plank", nil)
}

// The scrap's Destroy option routes through the shared drop
// policy. Playing the destroy variant replaces the DestroyItem
// confirmation (it runs first); the scrap is removed by the
// variant's own action step instead.
func (s *shadowsOfCustodia) handleItemDropPolicy(event *plugins.ItemDropEvent) {
	p := event.Player
	if event.ItemID != socWetFabric {
		return
	}
	stage := s.quest.GetStage(p)
	if stage < socStageFabric || stage >= socStageComplete {
		return
	}
	if s.hasFlag(p, socBitFabricGone) || !p81Has(p, socWetFabric, 1) {
		return
	}
	event.Handled = true
	event.DropToGround = false
	s.rt.startTranscript(p, socAemiliaNPC, socPage,
		"parents-anguish-finding-the-fabric-destroying-the-wet-fabric-scrap", nil)
}

// ---- Antos, the strange creatures and the den spawns ----

func (s *shadowsOfCustodia) handleAntosTalk(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != socAntosNPC {
		return false
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	if stage < socStageBoysTalk || s.quest.IsComplete(p) {
		return false
	}
	variant := "rescuing-antos-talking-to-antos"
	if s.hasFlag(p, socBitCreatures) {
		variant = "rescuing-antos-talking-to-antos-after-killing-the-strange-creatures"
	}
	s.rt.startTranscript(p, socAntosNPC, socPage, variant, event.NPC)
	return true
}

func (s *shadowsOfCustodia) spawnCreatures(p *game.Player) {
	if _, ok := s.creat[p]; ok {
		return
	}
	list := map[*game.NPC]bool{}
	s.creat[p] = list
	for _, tile := range socCreatureAt {
		if npc := p81SpawnOwner(s.api, socCreatureNPC, tile, p); npc != nil {
			s.attachToDenScene(p, npc)
			list[npc] = true
			s.creatOf[npc] = p
		}
	}
}

func (s *shadowsOfCustodia) handleNpcDeath(event *plugins.NpcDeathEvent) {
	owner, ok := s.creatOf[event.NPC]
	if !ok {
		return
	}
	delete(s.creatOf, event.NPC)
	list := s.creat[owner]
	delete(list, event.NPC)
	if len(list) > 0 {
		return
	}
	delete(s.creat, owner)
	s.setFlag(owner, socBitCreatures)
	if s.quest.GetStage(owner) < socStageCreatures {
		s.quest.SetStage(owner, socStageCreatures)
	}
}

// Owner-only den actors must join the private scene area or
// they are hidden.
func (s *shadowsOfCustodia) attachToDenScene(p *game.Player, npc *game.NPC) *game.NPC {
	if scene := s.scenes.Get(p); npc != nil && scene != nil && scene.Area() != nil {
		scene.Area().Add(npc)
	}
	return npc
}

// Wait for the private area's queued NPC removal, then spawn
// world den actors once.
func (s *shadowsOfCustodia) resyncDenAfterScene(p *game.Player, attempts int) {
	if p == nil || !p.IsRegistered() {
		return
	}
	tracked := s.den[p]
	pending := tracked != nil &&
		((tracked.boy != nil && tracked.boy.IsRegistered()) ||
			(tracked.antos != nil && tracked.antos.IsRegistered()))
	if pending && attempts > 0 {
		s.scenes.Later(p, 1, func() { s.resyncDenAfterScene(p, attempts-1) })
		return
	}
	delete(s.den, p)
	s.syncDenNPCs(p)
}

func (s *shadowsOfCustodia) syncDenNPCs(p *game.Player) {
	stage := s.quest.GetStage(p)
	tracked := s.den[p]
	if tracked == nil {
		tracked = &socDenNPCs{}
		s.den[p] = tracked
	}
	wantBoy := stage >= socStageMountains && stage < socStageBoysHome
	switch {
	case wantBoy && (tracked.boy == nil || !tracked.boy.IsRegistered()):
		tracked.boy = s.attachToDenScene(p,
			p81SpawnOwner(s.api, socInjuredBoyNPC, socBoyTile, p))
	case !wantBoy && tracked.boy != nil:
		s.api.RemoveNpc(tracked.boy)
		tracked.boy = nil
	}
	wantAntos := stage >= socStageBoysTalk && !s.quest.IsComplete(p)
	switch {
	case wantAntos && (tracked.antos == nil || !tracked.antos.IsRegistered()):
		tracked.antos = s.attachToDenScene(p,
			p81SpawnOwner(s.api, socAntosNPC, socAntosTile, p))
	case !wantAntos && tracked.antos != nil:
		s.api.RemoveNpc(tracked.antos)
		tracked.antos = nil
	}
	// A relog mid-fight leaves no creatures in the world; bring
	// them back.
	if stage >= socStageBoysTalk && !s.quest.IsComplete(p) &&
		s.hasFlag(p, socBitStalkers) && !s.hasFlag(p, socBitCreatures) {
		if _, ok := s.creat[p]; !ok {
			s.spawnCreatures(p)
		}
	}
}

// removeDenNPC removes the boy (boy=true) or Antos.
func (s *shadowsOfCustodia) removeDenNPC(p *game.Player, boy bool) {
	tracked := s.den[p]
	if tracked == nil {
		return
	}
	if boy && tracked.boy != nil {
		s.api.RemoveNpc(tracked.boy)
		tracked.boy = nil
	}
	if !boy && tracked.antos != nil {
		s.api.RemoveNpc(tracked.antos)
		tracked.antos = nil
	}
}

func (s *shadowsOfCustodia) clearPlayerSpawns(p *game.Player) {
	s.removeDenNPC(p, true)
	s.removeDenNPC(p, false)
	delete(s.den, p)
	for npc := range s.creat[p] {
		delete(s.creatOf, npc)
		s.api.RemoveNpc(npc)
	}
	delete(s.creat, p)
}

// ---- zones, login and the rod spawn ----

func (s *shadowsOfCustodia) enterDen(p *game.Player, stage int) {
	s.scenes.Controls(p, true, true)
	s.scenes.Fade(p, true)
	s.scenes.Later(p, 2, func() {
		if s.scenes.Get(p) == nil {
			scene := s.scenes.Open(p, "custodia-den",
				[]SceneBounds{{1216, 1343, 9728, 9855, 0}}, SceneRules{}, OpenOptions{})
			for _, loc := range []struct{ id, x, y, face int }{
				{57645, 1286, 9744, 3}, {57645, 1289, 9744, 0}, {57642, 1288, 9745, 3},
				{11426, 1299, 9744, 0}, {11426, 1301, 9745, 3}, {57643, 1299, 9746, 1},
				{57642, 1301, 9744, 1}, {11426, 1287, 9743, 1}, {11426, 1285, 9742, 0},
				{57643, 1287, 9742, 2},
			} {
				s.scenes.Loc(scene, SceneLoc{
					ID:   loc.id,
					Tile: SourceTile{X: loc.x, Y: loc.y, Z: 0},
					Face: loc.face,
				}, nil)
			}
		}
		p81Move(p, socDenLanding)
		if stage >= socStageMountains && stage < socStageDen {
			s.quest.SetStage(p, socStageDen)
		}
		s.scenes.Fade(p, false)
		s.scenes.Later(p, 2, func() {
			s.scenes.CloseFade(p)
			// The captured den transition ends with the fade-in.
			// Keeping this private scene alive blocked the normal
			// path and hid owner-only den NPCs.
			s.scenes.End(p, false)
			s.scenes.Later(p, 1, func() { s.resyncDenAfterScene(p, 6) })
		})
	})
}

func (s *shadowsOfCustodia) handleDenZoneEnter(event *plugins.ZoneEvent) {
	p := event.Player
	if p == nil || p.IsBot {
		return
	}
	stage := s.quest.GetStage(p)
	if stage >= socStageMountains && stage < socStageDen {
		s.quest.SetStage(p, socStageDen)
	}
	s.syncDenNPCs(p)
}

func (s *shadowsOfCustodia) handleUpstairsZoneEnter(event *plugins.ZoneEvent) {
	p := event.Player
	if p == nil || p.IsBot {
		return
	}
	stage := s.quest.GetStage(p)
	if stage != socStageBoysHome && stage != socStageTasks {
		return
	}
	p81Move(p, socLadderLand)
	s.rt.startTranscript(p, socAemiliaNPC, socPage,
		"helping-around-town-attempting-to-climb-the-ladder", nil)
}

func (s *shadowsOfCustodia) ensureRodSpawn(p *game.Player) {
	stage := s.quest.GetStage(p)
	if stage < socStageStarted || stage >= socStageMountains {
		return
	}
	// Upstream registers a per-player ground spawn through the
	// item-on-ground manager, checking first for an existing
	// one. Go's ground-item hook has no existence query, so
	// this drops one rod at the wiki tile per login in the
	// window (named gap: duplicates can accumulate).
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(socFishingRod, 1), socRodSpawnTile, p)
	}
}

func (s *shadowsOfCustodia) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p == nil || p.IsBot {
		return
	}
	s.syncProgressVarbits(p)
	s.ensureRodSpawn(p)
	loc := p.Location()
	if loc.Z == 0 && loc.X >= socDenZone.MinX && loc.X <= socDenZone.MaxX &&
		loc.Y >= socDenZone.MinY && loc.Y <= socDenZone.MaxY {
		s.syncDenNPCs(p)
	}
	s.rt.refreshQuestList(p, false)
}

func (s *shadowsOfCustodia) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		s.syncProgressVarbits(p)
	}
}

func (s *shadowsOfCustodia) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event.Player == nil {
		return
	}
	s.scenes.End(event.Player, true)
	s.clearPlayerSpawns(event.Player)
}

// ---- journal and rewards ----

func (s *shadowsOfCustodia) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	history := append([]string(nil), socJournalHist...)
	switch {
	case stage >= socStageComplete:
		return append(history, "", "<col=ff0000>QUEST COMPLETE!</col>")
	case stage >= socStageAntosHome:
		return append(history, "", "I brought Antos back to Auburnvale.")
	case stage >= socStageCreatures:
		return append(history, "", "I should speak to <col=800000>Antos</col> again now the creatures are dead.")
	case stage >= socStageBoysTalk:
		return append(history, "",
			"The boys told me that <col=800000>Antos</col> is still in the cave.",
			"I should rescue him from the strange creatures.")
	case stage >= socStageTasksDone:
		return append(history, "",
			"Both tasks are done, so Etz and Shas should be well enough to talk.",
			"They are upstairs in their parents' house.")
	case stage >= socStageTasks:
		lines := append(history, "")
		if s.hasFlag(p, socBitWallRepair) {
			lines = append(lines, "<str>I have reinforced the scratched wall of the boys' house.</str>")
		} else {
			lines = append(lines, "I need to reinforce the scratched wall with four maple logs and a hammer.")
		}
		switch {
		case s.bowsMade(p) >= 2:
			lines = append(lines, "<str>I gave Captain Ariadna the four willow longbows.</str>")
		case s.bowsMade(p) >= 1:
			lines = append(lines, "I should bring Captain Ariadna four willow longbows.")
		default:
			lines = append(lines, "I should speak to <col=800000>Captain Ariadna</col> by the town gates.")
		}
		return lines
	case stage >= socStageBoysHome:
		return append(history, "",
			"The boys need rest before I can ask them what happened.",
			"Their parents asked me to reinforce the wall and tell Captain Ariadna.")
	case stage >= socStageDen:
		return append(history, "", "I found the boys in a cave in the Custodia Pass.")
	case stage >= socStageMountains:
		return append(history, "", "The puddle trail leads towards the mountains in the Custodia Pass.")
	case stage >= socStageFabric:
		return append(history, "", "I should show the wet fabric scrap to <col=800000>Aemilia</col> and <col=800000>Francis</col>.")
	case stage >= socStagePuddle:
		return append(history, "", "I followed the puddles to the river; something is caught on a plank.")
	case stage >= socStageWall:
		return append(history, "", "The scratches on the wall lead away in a trail of strange puddles.")
	case stage >= socStageHouse:
		return append(history, "", "Their parents let me search the house; I should look at the wall outside.")
	case stage >= socStageAsked:
		return append(history, "", "I should speak to <col=800000>Aemilia</col> and <col=800000>Francis</col>, the missing boys' parents.")
	case stage >= socStageStarted:
		return append(history, "", "I should ask the townsfolk what they know about the disappearances.")
	}
	return []string{
		"I can start this quest by reading the <col=800000>Notice Board</col>",
		"in the Auburn Pub in Auburnvale.",
	}
}

func (s *shadowsOfCustodia) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	skills := p.Skills()
	skills.AddExperiences(game.SkillSlayer, 10000)
	skills.AddExperiences(game.SkillHunter, 4000)
	skills.AddExperiences(game.SkillFishing, 3000)
	skills.AddExperiences(game.SkillConstruction, 3000)
}

func registerShadowsOfCustodia(rt *runtime, api *plugins.Api) *shadowsOfCustodia {
	s := &shadowsOfCustodia{
		rt: rt, api: api,
		den:     map[*game.Player]*socDenNPCs{},
		creat:   map[*game.Player]map[*game.NPC]bool{},
		creatOf: map[*game.NPC]*game.Player{},
	}
	s.scenes = NewQuestScenes(api, SceneOptions{})
	api.PersistAttribute(socFlagsAttr)
	api.PersistAttribute(socBowsAttr)
	s.quest = rt.registerQuest(api, QuestDef{
		Key:                    "shadows_of_custodia",
		Name:                   socPage,
		VarpID:                 socVarp,
		HasVarp:                true,
		VarbitID:               socVarbitStage,
		HasVarbit:              true,
		StartedValue:           intPtr(socStageStarted),
		CompletionValue:        intPtr(socStageComplete),
		QuestPoints:            2,
		CompletionJingleID:     intPtr(153),
		CompletionMessageColor: "0ab0ff",
		ScrollItemID:           intPtr(socAntlerGuard),
		XPRewards: []XPReward{
			{SkillID: game.SkillSlayer, Amount: 10000, Label: "Slayer"},
			{SkillID: game.SkillHunter, Amount: 4000, Label: "Hunter"},
			{SkillID: game.SkillFishing, Amount: 3000, Label: "Fishing"},
			{SkillID: game.SkillConstruction, Amount: 3000, Label: "Construction"},
		},
		OtherRewards: []string{"Stalker Den Access"},
		RewardOrder:  []string{"other", "xp"},
		BuildJournal: s.buildJournal,
		OnReward:     s.grantReward,
	})

	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:condition", s.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", s.handleDialogueLine)
	api.OnNpcInteraction("Antos", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.handleAntosTalk,
	})
	api.OnObjectInteraction(s.handleObjectInteraction)
	api.OnItemOnObject(s.handleItemOnObject, nil)
	api.OnItemDropPolicy(s.handleItemDropPolicy)
	api.OnNpcDeath(s.handleNpcDeath)
	denZone, upstairsZone := socDenZone, socUpstairsZone
	api.OnZoneEnter(&denZone, s.handleDenZoneEnter)
	api.OnZoneEnter(&upstairsZone, s.handleUpstairsZoneEnter)
	api.OnPlayerLogin(s.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", s.handleBootstrap)
	api.OnPlayerLogout(s.handleLogout)
	return s
}
