package quests

import (
	"strings"
	"time"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Secrets of the North (members), ported from
// SecretsOfTheNorth.Quest.js (~2,450 lines).
//
// Key "secrets_of_the_north", internal stages 1..34 on
// varbit 14722 (varp 3742). The client-facing varbit is
// the captured even sequence 2..90 (puzzle sub-steps
// collapse to 74; the scroll hand-in reads 52), mapped in
// VarbitValue while the saved stage stays readable for
// the My Arm quests that read it directly.
//
// Requirements: 69 Agility, 64 Thieving, 56 Hunter,
// Making Friends with My Arm, Devious Minds and Hazeel
// Cult complete. Rewards: 2 Quest Points, 60,000 Agility,
// 50,000 Thieving and 40,000 Hunter XP, Phantom Muspah
// access and ancient essence mining.
//
// Gaps / approximations (fail closed, named):
//   - The General's Shadow miniquest prerequisite is not
//     enforced: this server has no implementation for it
//     (upstream parity).
//   - Talk-to is claimed by NPC id set (upstream registers
//     by name and re-checks ids); handlers return false
//     outside the stages this quest owns so other content
//     keeps its conversations. The quest guard, Snowflake
//     (8431) and My Arm copies are owner-only spawns, as
//     the world parents are nameless in this cache.
//   - Quest objects are installed once at startup/login
//     through the object manager when one is installed;
//     without it the placed cache locs keep their options
//     and the handlers still answer the quest ids (fail
//     closed: nothing is faked as placed).
//   - The 809/810 puzzle locks are re-implemented here
//     (no shared Go QuestPuzzleLocks helper exists): same
//     interfaces, setup script 6963 and packed entered
//     amounts as upstream.
//   - Solved gates send the captured per-player open
//     visual (38848 + 46604) and step the player across
//     the threshold; there is no walk-route hook in Go,
//     so an open direction gate is crossed by clicking
//     it again rather than by walking through (the lever
//     still closes it, as captured). Server clipping is
//     never removed for other players.
//   - The mine-arrival and lair-vision scenes use
//     QuestScenes with the captured bounds, actors,
//     cameras and music; sub-tick actor arcs are the
//     captured walk tiles only. Combat specials (Evelot
//     prayer drain, assassin smoke bombs, Muspah morphs)
//     are not scripted; the fights are real NPC kills.
//   - Stale owned NPC copies after relog are culled from
//     the tracked map only (no world NPC scan seam is
//     guaranteed); syncNpcs re-ensures the wanted set on
//     every stage change and login.

const (
	sotnPage      = "Secrets of the North"
	sotnStartHook = "quest:secrets-of-the-north:start"

	sotnVarp       = 3742
	sotnVarbit     = 14722
	sotnSideAttr   = "quest.hazeel_cult.side"
	sotnSideHelped = 1

	sotnStageStarted       = 1
	sotnStageMurder        = 2
	sotnStageGuardTold     = 3
	sotnStageBribed        = 4
	sotnStageTrail         = 5
	sotnStageEvelot        = 6
	sotnStageCult          = 7
	sotnStageFamily        = 8
	sotnStageChef          = 9
	sotnStageRoom          = 10
	sotnStageScroll        = 11
	sotnStageScrollRead    = 12
	sotnStageNorth         = 13
	sotnStageWeiss         = 14
	sotnStageMine          = 15
	sotnStageAssassin      = 16
	sotnStageAssassinDead  = 17
	sotnStageDungeon       = 18
	sotnStageDirectionGate = 19
	sotnStageList          = 20
	sotnStageHandle        = 21
	sotnStageLever         = 22
	sotnStagePillar        = 23
	sotnStageBloodGate     = 24
	sotnStageBraziers      = 25
	sotnStageWestChest     = 26
	sotnStageJewel         = 27
	sotnStageIcyChest      = 28
	sotnStageIcyKey        = 29
	sotnStageIcyGate       = 30
	sotnStageCreature      = 31
	sotnStageFinale        = 32
	sotnStageTeleported    = 33
	sotnStageComplete      = 34

	sotnEvidenceAttr     = "secrets-of-the-north:evidence"
	sotnTrailAttr        = "secrets-of-the-north:trail"
	sotnButtonAttr       = "secrets-of-the-north:button"
	sotnHiddenAttr       = "secrets-of-the-north:hidden-room"
	sotnBribeAttr        = "secrets-of-the-north:bribe-paid"
	sotnScrollReadAttr   = "secrets-of-the-north:scroll-read"
	sotnScrollHandedAttr = "secrets-of-the-north:scroll-handed-in"
	sotnBraziersAttr     = "secrets-of-the-north:braziers"
	sotnHiddenPassAttr   = "secrets-of-the-north:hidden-passage"
	sotnToldAttr         = "secrets-of-the-north:explained"
	sotnQuestionsAttr    = "secrets-of-the-north:questions"

	sotnEvidenceBody   = 1
	sotnEvidenceWindow = 2
	sotnEvidenceWall   = 4
	sotnEvidenceChest  = 8
	sotnEvidenceAll    = 15

	sotnTrailBarrels     = 1
	sotnTrailBoulderWest = 2
	sotnTrailBush        = 4
	sotnTrailStump       = 8
	sotnTrailBoulderEast = 16
	sotnTrailBushEast    = 32
	sotnTrailAll         = 63

	sotnToldWindow = 1
	sotnToldBody   = 2
	sotnToldChest  = 4
	sotnToldAll    = 7

	sotnAskedKiller = 1
	sotnAskedRitual = 2
	sotnAskedAll    = 3

	sotnVarbitArdougneTeleport = 14745
	sotnVarbitLever            = 14753
	sotnVarbitBrazierChest     = 14758
	sotnVarbitStartProgress    = 14769

	sotnGuardNPC          = 12045
	sotnClausNPC          = 1199
	sotnPhilipeNPC        = 1201
	sotnBarmanNPC         = 1214
	sotnEvelotNPC         = 12046
	sotnBigFishNPC        = 12053
	sotnDeadWolfNPC       = 12060
	sotnAssassinNPC       = 12062
	sotnAssassinSceneNPC  = 12061
	sotnCreatureNPC       = 12063
	sotnCreatureFightNPC  = 12074
	sotnJhallanNPC        = 12064
	sotnJhallanSceneNPC   = 12065
	sotnHazeelCultNPC     = 12050
	sotnHazeelDungeonNPC  = 12051
	sotnHazeelSceneNPC    = 12052
	sotnKhazardCultNPC    = 3510
	sotnKhazardDungeonNPC = 12056
	sotnKhazardSceneNPC   = 12057
	sotnKhazardSwordNPC   = 12055
	sotnAlomoneNPC        = 12092
	sotnSnowflakeNPC      = 8431
	sotnSnowflakeOutside  = 8432
	sotnSnowflakePost     = 8433
	sotnMyArmNPC          = 742

	sotnMusicTheme   = 743
	sotnMusicShadows = 744
	sotnMusicMuspah  = 742

	sotnDustyScrollItem   = 27595
	sotnTulliaLetterItem  = 27596
	sotnAncientMapItem    = 27597
	sotnStrangeCipherItem = 27598
	sotnStrangeListItem   = 27599
	sotnDukeNoteItem      = 27600
	sotnNumbersNoteItem   = 27601
	sotnSettlementsItem   = 27602
	sotnLeverHandleItem   = 27603
	sotnIcyChestItem      = 27604
	sotnJewelShardPillar  = 27605
	sotnJewelShardChest   = 27606
	sotnAncientJewelItem  = 27607
	sotnIcyKeyItem        = 27608
	sotnCoinsItem         = 995
	sotnTinderboxItem     = 590

	sotnCorpseObj         = 46564
	sotnBrokenWindowObj   = 46569
	sotnHiddenChestParent = 46903
	sotnHiddenChestObj    = 46572
	sotnFalseWallParent   = 46902
	sotnFalseWallObj      = 46707
	sotnKitchenWallObj    = 46590
	sotnKitchenChestObj   = 46592
	sotnLadderUpObj       = 16683
	sotnLadderDownObj     = 16679
	sotnShelvesObj        = 46589
	sotnShelves2Obj       = 46852

	sotnTrailBarrelsObj     = 46574
	sotnTrailBoulderWestObj = 46576
	sotnTrailBoulderEastObj = 46578
	sotnTrailFallenTreeObj  = 46580
	sotnTrailStumpObj       = 46582
	sotnTrailBushObj        = 46584
	sotnRowboatObj          = 46573

	sotnDungeonBarrelObj       = 46609
	sotnDungeonCrateMapObj     = 46607
	sotnDungeonCrateTinderObj  = 46608
	sotnDungeonTableDukeObj    = 46605
	sotnDungeonTableNumbersObj = 46606
	sotnDungeonChestLetterObj  = 46620
	sotnDungeonChestListObj    = 46616
	sotnDungeonChestWestObj    = 46618
	sotnDungeonChestNorthObj   = 46619
	sotnLeverMechanismObj      = 46610
	sotnDungeonLeverObj        = 46611
	sotnDungeonPillarObj       = 46613
	sotnDungeonBrazierObj      = 46614
	sotnGateDirectionObj       = 46601
	sotnGateBloodObj           = 46602
	sotnGateIcyObj             = 46603
	sotnGateOpenInviswallObj   = 38848
	sotnGateOpenLeafObj        = 46604
	sotnCreviceExitObj         = 46596
	sotnCreviceCreatureObj     = 46597
	sotnMineCaveObj            = 46839
	sotnLairExitObj            = 46598
	sotnGhorrockEntranceObj    = 46638
	sotnCreatureEscapeObj      = 46599 // CREVICE_42

	sotnDecorBarrelObj  = 46690
	sotnDecorCrateObj   = 46688
	sotnDecorTable1Obj  = 46674
	sotnDecorTable2Obj  = 46675
	sotnDecorChestObj   = 46680
	sotnDecorLeverObj   = 46687
	sotnDecorPillarObj  = 46629
	sotnDecorBrazierObj = 46691

	sotnCombinationGroup  = 809
	sotnCombinationScript = 6963
	sotnDirectionalGroup  = 810
)

var (
	sotnNativeVarbit = map[int]int{
		sotnStageStarted: 2, sotnStageMurder: 6, sotnStageGuardTold: 14,
		sotnStageBribed: 18, sotnStageTrail: 24, sotnStageEvelot: 28,
		sotnStageCult: 36, sotnStageFamily: 38, sotnStageChef: 40,
		sotnStageRoom: 44, sotnStageScroll: 48, sotnStageScrollRead: 50,
		sotnStageNorth: 56, sotnStageWeiss: 58, sotnStageMine: 62,
		sotnStageAssassin: 66, sotnStageAssassinDead: 68,
		sotnStageDungeon: 72, sotnStageDirectionGate: 74,
		sotnStageList: 74, sotnStageHandle: 74, sotnStageLever: 74,
		sotnStagePillar: 74, sotnStageBloodGate: 74,
		sotnStageBraziers: 74, sotnStageWestChest: 74,
		sotnStageJewel: 74, sotnStageIcyChest: 74,
		sotnStageIcyKey: 76, sotnStageIcyGate: 78,
		sotnStageCreature: 80, sotnStageFinale: 82,
		sotnStageTeleported: 88, sotnStageComplete: 90,
	}
	sotnGuardIDs    = map[int]bool{12045: true, 12087: true, 12088: true}
	sotnHenryetaIDs = map[int]bool{1202: true, 12101: true}
	sotnClivetIDs   = map[int]bool{1206: true, 12049: true, 12095: true}
	sotnAlomoneIDs  = map[int]bool{12092: true, 12093: true, 12094: true}
	sotnHazeelIDs   = map[int]bool{1205: true, 12050: true, 12051: true, 12052: true}
	sotnKhazardIDs  = map[int]bool{
		3510: true, 12055: true, 12056: true,
		12057: true, 12058: true, 12059: true,
	}
	sotnMyArmIDs = map[int]bool{
		741: true, 742: true, 750: true, 751: true, 752: true,
		8411: true, 8412: true, 8413: true, 8414: true,
		8415: true, 8416: true, 8417: true,
	}
	sotnLockpickIDs = map[int]bool{1523: true, 13883: true, 28415: true}

	sotnEvidenceVarbits = []struct{ bit, varbit int }{
		{sotnEvidenceWall, 14726}, {sotnEvidenceBody, 14727},
		{sotnEvidenceWindow, 14728}, {sotnEvidenceChest, 14729},
	}
	sotnToldVarbits = []struct{ bit, varbit int }{
		{sotnToldBody, 14730}, {sotnToldWindow, 14731}, {sotnToldChest, 14732},
	}
	sotnQuestionVarbits = []struct{ bit, varbit int }{
		{sotnAskedKiller, 14743}, {sotnAskedRitual, 14744},
	}
	sotnTrailVarbits = map[int]int{
		sotnTrailBarrels: 14733, sotnTrailBoulderWest: 14734,
		sotnTrailBush: 14735, sotnTrailStump: 14736,
		sotnTrailBoulderEast: 14737, sotnTrailBushEast: 14738,
	}
	// NW, SE, NE, SW: captured child varbits and values.
	sotnBrazierTiles   = [][2]int{{2916, 10331}, {2922, 10325}, {2922, 10331}, {2916, 10325}}
	sotnBrazierVarbits = []int{14754, 14755, 14756, 14757}
	sotnBrazierValues  = []int{4, 1, 3, 2}

	sotnHiddenChestTile = game.Location{X: 2571, Y: 3269, Z: 2}
)

type sotnSender interface {
	p81Sender
	SendCameraReset()
	SendSong(trackID int)
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(id, x, y, z, typ, face int)
}

func sotnSenderOf(p *game.Player) sotnSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(sotnSender)
	return sender
}

type sotnGate struct {
	closed, x, y, face, leafFace, stage int
}

var sotnSolvedGates = []sotnGate{
	{sotnGateDirectionObj, 2916, 10338, 3, 0, sotnStageDirectionGate},
	{sotnGateBloodObj, 2924, 10329, 2, 3, sotnStageBloodGate},
	{sotnGateIcyObj, 2918, 10321, 2, 3, sotnStageIcyGate},
}

type sotnFalseWallState struct {
	stage int
	at    int64
}

type sotnLockState struct {
	group    int
	expected int
	action   *game.EnteredAmountAction
	onSolved func(*game.Player)
	finished bool
}

type secretsOfTheNorth struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
	now    func() int64

	tracked     map[*game.Player]map[string]*game.NPC
	hiddenChest map[*game.Player]*game.GameObject
	pendingWall map[*game.Player]*sotnFalseWallState
	wallClick   map[*game.Player]*sotnFalseWallState
	locks       map[*game.Player]*sotnLockState
	openGate    map[*game.Player]sotnGate
	crossing    map[*game.Player]sotnGate
	objectsIn   bool
}

func (q *secretsOfTheNorth) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *secretsOfTheNorth) setStage(p *game.Player, value int) {
	if q.stageOf(p) == value {
		return
	}
	q.quest.SetStage(p, value)
	q.syncNpcs(p)
}

func (q *secretsOfTheNorth) advanceTo(p *game.Player, value int) {
	if q.stageOf(p) < value {
		q.setStage(p, value)
	}
}

func (q *secretsOfTheNorth) wireStage(stage int, p *game.Player) int {
	if stage == sotnStageScrollRead && p81Flag(p, sotnScrollHandedAttr) {
		return 52
	}
	return sotnNativeVarbit[stage]
}

func sotnHelpedCult(p *game.Player) bool {
	return p81Attr(p, sotnSideAttr) == sotnSideHelped
}

func (q *secretsOfTheNorth) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAgility) >= 69 &&
		p.Skills().MaxLevel(game.SkillThieving) >= 64 &&
		p.Skills().MaxLevel(game.SkillHunter) >= 56 &&
		k132aQuestComplete(q.rt, p, "making_friends_with_my_arm") &&
		k132aQuestComplete(q.rt, p, "devious_minds") &&
		k132aQuestComplete(q.rt, p, "hazeel_cult")
}

func sotnEvidence(p *game.Player) int  { return p81Attr(p, sotnEvidenceAttr) }
func sotnTrail(p *game.Player) int     { return p81Attr(p, sotnTrailAttr) }
func sotnTold(p *game.Player) int      { return p81Attr(p, sotnToldAttr) }
func sotnQuestions(p *game.Player) int { return p81Attr(p, sotnQuestionsAttr) }
func sotnBraziers(p *game.Player) int  { return p81Attr(p, sotnBraziersAttr) }

func sotnEvidenceCount(p *game.Player) int {
	count := 0
	for _, bit := range []int{sotnEvidenceBody, sotnEvidenceWindow, sotnEvidenceWall, sotnEvidenceChest} {
		if sotnEvidence(p)&bit != 0 {
			count++
		}
	}
	return count
}

func sotnHasLockpick(p *game.Player) bool {
	for id := range sotnLockpickIDs {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (q *secretsOfTheNorth) syncDetails(p *game.Player) {
	publish := func(pairs []struct{ bit, varbit int }, bits int) {
		for _, pair := range pairs {
			pogSendVarbit(p, pair.varbit, boolInt(bits&pair.bit != 0))
		}
	}
	publish(sotnEvidenceVarbits, sotnEvidence(p))
	publish(sotnToldVarbits, sotnTold(p))
	publish(sotnQuestionVarbits, sotnQuestions(p))
}

func (q *secretsOfTheNorth) markEvidence(p *game.Player, bit int) {
	p.SetAttribute(sotnEvidenceAttr, sotnEvidence(p)|bit)
	q.syncDetails(p)
}

func (q *secretsOfTheNorth) playMusic(p *game.Player, trackID int) {
	q.api.EmitCustomEvent("music:unlock-track",
		map[string]any{"player": p, "trackId": trackID})
	if sender := sotnSenderOf(p); sender != nil {
		sender.SendSong(trackID)
	}
}

func sotnWithoutBlankLines(steps []definition.DialogueStep) []definition.DialogueStep {
	out := steps[:0]
	for _, step := range steps {
		if step.Type == "line" && strings.TrimSpace(step.Text) == "" {
			continue
		}
		out = append(out, step)
	}
	return out
}

func (q *secretsOfTheNorth) play(p *game.Player, npcID int, variant string) {
	q.rt.startTranscript(p, npcID, sotnPage, variant, nil)
}

func (q *secretsOfTheNorth) playClean(p *game.Player, npcID int, variant string) {
	q.rt.startTranscriptSelect(p, npcID, sotnPage, variant, nil, sotnWithoutBlankLines)
}

func (q *secretsOfTheNorth) playDeferred(p *game.Player, npcID int, variant string) {
	q.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			q.playClean(p, npcID, variant)
		}
	})
}

// ---- tracked spawns ----

func (q *secretsOfTheNorth) trackedFor(p *game.Player) map[string]*game.NPC {
	tracked := q.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		q.tracked[p] = tracked
	}
	return tracked
}

func (q *secretsOfTheNorth) spawnTracked(p *game.Player, key string, npcID int, loc game.Location) *game.NPC {
	tracked := q.trackedFor(p)
	if existing := tracked[key]; existing != nil && existing.IsRegistered() {
		return existing
	}
	npc := p81SpawnOwner(q.api, npcID, loc, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (q *secretsOfTheNorth) removeTracked(p *game.Player, key string) {
	tracked := q.tracked[p]
	npc := tracked[key]
	if npc == nil {
		return
	}
	q.api.RemoveNpc(npc)
	delete(tracked, key)
}

func (q *secretsOfTheNorth) ensureNpc(p *game.Player, key string, npcID int, loc game.Location, wanted bool) {
	if wanted {
		q.spawnTracked(p, key, npcID, loc)
	} else {
		q.removeTracked(p, key)
	}
}

func (q *secretsOfTheNorth) clearHiddenChest(p *game.Player) {
	owned := q.hiddenChest[p]
	if owned == nil {
		return
	}
	delete(q.hiddenChest, p)
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Deregister(owned, true)
		if base := manager.Get(sotnHiddenChestParent, owned.Location()); base != nil {
			if sender := sotnSenderOf(p); sender != nil {
				loc := base.Location()
				sender.SendObject(base.ID(), loc.X, loc.Y, loc.Z, base.Type(), base.Face())
			}
		}
	}
}

func (q *secretsOfTheNorth) syncHiddenChest(p *game.Player) {
	if q.stageOf(p) != sotnStageMurder {
		q.clearHiddenChest(p)
		return
	}
	if q.hiddenChest[p] != nil {
		return
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	base := manager.Get(sotnHiddenChestParent, sotnHiddenChestTile)
	if base == nil {
		return
	}
	owned := game.NewGameObject(sotnHiddenChestObj, sotnHiddenChestTile,
		base.Type(), base.Face(), nil).SetOwner(p)
	manager.Register(owned, true)
	q.hiddenChest[p] = owned
}

func (q *secretsOfTheNorth) syncNpcs(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	q.syncHiddenChest(p)
	stage := q.stageOf(p)
	at := func(x, y, z int) game.Location { return game.Location{X: x, Y: y, Z: z} }
	inCult := stage >= sotnStageCult && stage < sotnStageNorth
	hazeelAtCult := inCult || (stage == sotnStageEvelot && !sotnHelpedCult(p))
	q.ensureNpc(p, "hazeel:cult", sotnHazeelCultNPC, at(2609, 9673, 0), hazeelAtCult)
	q.ensureNpc(p, "khazard:cult", sotnKhazardCultNPC, at(2611, 9670, 0), inCult)
	q.ensureNpc(p, "alomone:cult", sotnAlomoneNPC, at(2609, 9670, 0), inCult && sotnHelpedCult(p))
	q.ensureNpc(p, "guard", sotnGuardNPC, at(2571, 3275, 0), true)
	q.ensureNpc(p, "claus", sotnClausNPC, at(2540, 9699, 0),
		stage >= sotnStageFamily && stage < sotnStageScroll)
	q.ensureNpc(p, "evelot", sotnEvelotNPC, at(2642, 3202, 0), stage == sotnStageTrail)
	atWeiss := stage >= sotnStageScrollRead && stage < sotnStageMine
	q.ensureNpc(p, "big-fish", sotnBigFishNPC, at(2880, 3946, 0), atWeiss)
	q.ensureNpc(p, "dead-wolf", sotnDeadWolfNPC, at(2879, 3946, 0), atWeiss)
	q.ensureNpc(p, "snowflake", sotnSnowflakeNPC, at(2872, 3934, 0), atWeiss)
	q.ensureNpc(p, "my-arm", sotnMyArmNPC, at(2874, 3934, 0), atWeiss)
	inDungeon := stage >= sotnStageAssassin && stage < sotnStageFinale
	q.ensureNpc(p, "hazeel:dungeon", sotnHazeelDungeonNPC, at(2902, 10334, 0), inDungeon)
	q.ensureNpc(p, "khazard:dungeon", sotnKhazardDungeonNPC, at(2928, 10347, 0), inDungeon)
	q.ensureNpc(p, "assassin", sotnAssassinNPC, at(2927, 10352, 0), stage == sotnStageAssassin)
	q.ensureNpc(p, "hazeel:lair", sotnHazeelDungeonNPC, at(2925, 10349, 0), stage == sotnStageFinale)
	q.ensureNpc(p, "khazard:lair", sotnKhazardDungeonNPC, at(2928, 10349, 0), stage == sotnStageFinale)
	q.ensureNpc(p, "creature", sotnCreatureFightNPC, at(2845, 4257, 0), stage == sotnStageCreature)
}

// ---- object installation ----

func (q *secretsOfTheNorth) placeObject(id, x, y, z, typ, face int) {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	loc := game.Location{X: x, Y: y, Z: z}
	if manager.Get(id, loc) != nil {
		return
	}
	manager.Register(game.NewGameObject(id, loc, typ, face, nil), true)
}

func (q *secretsOfTheNorth) replaceObject(oldID, newID, x, y, z, typ, face int) {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	loc := game.Location{X: x, Y: y, Z: z}
	if old := manager.Get(oldID, loc); old != nil {
		manager.Deregister(old, true)
	}
	if manager.Get(newID, loc) != nil {
		return
	}
	manager.Register(game.NewGameObject(newID, loc, typ, face, nil), true)
}

func (q *secretsOfTheNorth) installQuestObjects() {
	if q.objectsIn {
		return
	}
	if q.api.GetObjectManager() == nil {
		return // retry at login once a manager exists
	}
	q.objectsIn = true
	q.placeObject(sotnCorpseObj, 2573, 3269, 1, 10, 1)
	q.placeObject(sotnBrokenWindowObj, 2575, 3268, 1, 10, 0)
	q.placeObject(sotnKitchenWallObj, 2544, 9698, 0, 0, 3)
	q.placeObject(sotnKitchenWallObj, 2533, 9617, 0, 0, 1)
	q.placeObject(sotnKitchenChestObj, 2535, 9621, 0, 10, 2)
	q.placeObject(sotnTrailBarrelsObj, 2568, 3152, 0, 10, 0)
	q.placeObject(sotnTrailBoulderWestObj, 2573, 3181, 0, 10, 0)
	q.placeObject(sotnTrailBushObj, 2567, 3202, 0, 10, 0)
	q.placeObject(sotnTrailFallenTreeObj, 2561, 3204, 0, 10, 0)
	q.placeObject(sotnTrailStumpObj, 2584, 3197, 0, 10, 0)
	q.placeObject(sotnTrailBoulderEastObj, 2605, 3188, 0, 10, 0)
	q.placeObject(sotnTrailBushObj, 2621, 3193, 0, 10, 0)
	q.placeObject(sotnRowboatObj, 2645, 3202, 0, 10, 0)
	q.replaceObject(sotnDecorBarrelObj, sotnDungeonBarrelObj, 2923, 10322, 0, 10, 3)
	q.replaceObject(sotnDecorCrateObj, sotnDungeonCrateMapObj, 2936, 10327, 0, 10, 1)
	q.replaceObject(sotnDecorCrateObj, sotnDungeonCrateTinderObj, 2916, 10329, 0, 10, 2)
	q.replaceObject(sotnDecorTable1Obj, sotnDungeonTableDukeObj, 2914, 10341, 0, 10, 0)
	q.replaceObject(sotnDecorTable2Obj, sotnDungeonTableNumbersObj, 2935, 10321, 0, 10, 3)
	q.replaceObject(sotnDecorChestObj, sotnDungeonChestListObj, 2933, 10320, 0, 10, 0)
	q.replaceObject(sotnDecorChestObj, sotnDungeonChestWestObj, 2916, 10327, 0, 10, 1)
	q.replaceObject(sotnDecorChestObj, sotnDungeonChestNorthObj, 2919, 10331, 0, 10, 2)
	q.replaceObject(sotnDecorLeverObj, sotnLeverMechanismObj, 2917, 10342, 0, 10, 2)
	q.replaceObject(sotnDecorPillarObj, sotnDungeonPillarObj, 2924, 10346, 0, 10, 0)
	for _, tile := range sotnBrazierTiles {
		q.replaceObject(sotnDecorBrazierObj, sotnDungeonBrazierObj, tile[0], tile[1], 0, 10, 0)
	}
	q.placeObject(sotnGateDirectionObj, 2916, 10338, 0, 0, 3)
	q.placeObject(sotnGateBloodObj, 2924, 10329, 0, 0, 2)
	q.placeObject(sotnGateIcyObj, 2918, 10321, 0, 0, 2)
	q.placeObject(sotnMineCaveObj, 2845, 10332, 0, 10, 1)
	q.placeObject(sotnLairExitObj, 2860, 4258, 0, 10, 0)
}

// ---- Talk-to ----

func (q *secretsOfTheNorth) startFinalTeleport(p *game.Player, npcID int) {
	q.rt.startTranscriptSelect(p, npcID, sotnPage,
		"more-mahjarrat-more-problems-defeating-the-creature", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if step.Type == "choice" &&
					strings.HasPrefix(step.Prompt, "Teleport to East Ardougne") {
					return []definition.DialogueStep{step}
				}
			}
			return steps
		})
}

func (q *secretsOfTheNorth) handleTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !strings.EqualFold(p81NpcOptionOf(event), "Talk-to") {
		return false
	}
	p, npcID, stage := event.Player, event.NpcID, q.stageOf(event.Player)
	claim := func(variant string) bool {
		event.Handled = true
		q.play(p, npcID, variant)
		return true
	}
	switch {
	case sotnGuardIDs[npcID]:
		switch {
		case stage >= sotnStageComplete:
			return claim("post-quest-talking-to-the-guard-post-quest")
		case stage >= sotnStageFinale:
			return claim("more-mahjarrat-more-problems-talking-to-the-guard")
		case stage >= sotnStageScroll:
			return claim("the-mysterious-benefactor-talking-to-the-carnillean-guard-after-obtaining-the-dusty-scroll")
		case stage >= sotnStageCult:
			handled := claim("the-mysterious-benefactor-talking-to-the-carnillean-guard")
			q.advanceTo(p, sotnStageFamily)
			return handled
		case stage == sotnStageEvelot:
			return claim("on-the-trail-talking-to-the-carnillean-guard-after-the-conversation-with-evelot")
		case stage >= sotnStageBribed:
			return claim("on-the-trail-talking-to-the-carnillean-guard-after-talking-to-the-barman")
		case stage >= sotnStageGuardTold:
			return claim("a-death-in-the-family-talking-to-the-carnillean-guard-after-he-mentions-the-bar")
		case stage == sotnStageMurder:
			if sotnEvidence(p) == sotnEvidenceAll {
				return claim("a-death-in-the-family-talking-to-the-carnillean-guard-after-inspecting-the-crime-scene")
			}
			return claim("a-death-in-the-family-talking-to-the-carnillean-guard-upstairs-talking-to-the-guard-again")
		case stage == sotnStageStarted:
			handled := claim("a-death-in-the-family-talking-to-the-carnillean-guard-upstairs")
			q.advanceTo(p, sotnStageMurder)
			return handled
		case stage == 0:
			event.Handled = true
			if !q.meetsRequirements(p) {
				p.SendMessage("You do not meet all of the requirements to start the Secrets of the North quest.")
				return true
			}
			q.play(p, npcID, "a-death-in-the-family-talking-to-the-carnillean-guard")
			return true
		}
	case npcID == sotnClausNPC:
		switch {
		case stage < sotnStageMurder:
			return claim("pre-quest-talking-to-claus-the-chef")
		case stage >= sotnStageComplete:
			return claim("post-quest-talking-to-claus-the-chef-post-quest")
		case stage >= sotnStageScroll:
			return claim("the-mysterious-benefactor-talking-to-claus-the-chef-after-obtaining-the-dusty-scroll")
		case stage >= sotnStageChef:
			return claim("the-mysterious-benefactor-talking-to-claus-the-chef-talking-to-claus-the-chef-again")
		case stage >= sotnStageFamily:
			return claim("the-mysterious-benefactor-talking-to-claus-the-chef")
		case stage >= sotnStageCult:
			return claim("the-mysterious-benefactor-talking-to-claus-the-chef-before-talking-to-the-guard")
		case stage >= sotnStageMurder:
			return claim("a-death-in-the-family-talking-to-claus-the-chef-after-learning-of-the-death")
		}
	case sotnHenryetaIDs[npcID]:
		switch {
		case stage < sotnStageMurder:
			return claim("pre-quest-talking-to-henryeta-carnillean")
		case stage >= sotnStageComplete:
			return claim("post-quest-talking-to-henryeta-carnillean-post-quest")
		case stage >= sotnStageFamily:
			return claim("the-mysterious-benefactor-talking-to-henryeta-carnillean")
		case stage >= sotnStageCult:
			return claim("the-mysterious-benefactor-talking-to-henryeta-carnillean-before-talking-to-the-guard")
		case stage >= sotnStageMurder:
			return claim("a-death-in-the-family-talking-to-henryeta-carnillean-after-learning-of-the-death")
		}
	case npcID == sotnPhilipeNPC:
		switch {
		case stage < sotnStageMurder:
			return claim("pre-quest-talking-to-philipe-carnillean")
		case stage >= sotnStageComplete:
			return claim("post-quest-talking-to-philipe-carnillean-post-quest")
		case stage >= sotnStageFamily:
			return claim("the-mysterious-benefactor-talking-to-philipe-carnillean")
		case stage >= sotnStageCult:
			return claim("the-mysterious-benefactor-talking-to-philipe-carnillean-before-talking-to-the-guard")
		case stage >= sotnStageMurder:
			return claim("a-death-in-the-family-talking-to-philipe-carnillean-after-learning-of-the-death")
		}
	case npcID == sotnBarmanNPC:
		if stage < sotnStageGuardTold || stage > sotnStageTrail {
			return false
		}
		if stage >= sotnStageBribed {
			return claim("on-the-trail-talking-to-the-khazard-barman-after-giving-him-100-coins")
		}
		return claim("on-the-trail-talking-to-the-khazard-barman")
	case npcID == sotnEvelotNPC:
		if stage != sotnStageTrail {
			return false
		}
		return claim("on-the-trail-talking-to-evelot")
	case sotnHazeelIDs[npcID]:
		switch {
		case stage == sotnStageEvelot:
			return claim("on-the-trail-talking-to-hazeel-alomone")
		case stage >= sotnStageCult && stage < sotnStageScroll:
			return claim("on-the-trail-talking-to-hazeel-after-he-asks-you-to-investigate-the-carnillean-mansion")
		case stage == sotnStageScrollRead:
			return claim("the-mysterious-benefactor-talking-to-hazeel-or-general-khazard-after-reading-the-dusty-scroll")
		case stage == sotnStageScroll:
			event.Handled = true
			p.SendMessage("You should read the dusty scroll before returning it.")
			return true
		case stage == sotnStageAssassinDead:
			return claim("in-the-north-talking-to-hazeel-after-defeating-the-assassin")
		case stage >= sotnStageDungeon && stage <= sotnStageIcyGate:
			return claim("in-the-north-talking-to-hazeel-after-defeating-the-assassin-talking-to-hazeel-again")
		case stage == sotnStageCreature:
			return claim("more-mahjarrat-more-problems-talking-to-hazeel-after-encountering-the-strange-creature")
		case stage == sotnStageFinale:
			event.Handled = true
			q.startFinalTeleport(p, npcID)
			return true
		}
	case sotnKhazardIDs[npcID]:
		switch {
		case stage == sotnStageAssassinDead:
			return claim("in-the-north-defeating-the-assassin-talking-to-khazard-again")
		case stage >= sotnStageDungeon && stage <= sotnStageIcyGate:
			return claim("in-the-north-talking-to-khazard-after-reporting-to-hazeel")
		case stage == sotnStageCreature:
			return claim("more-mahjarrat-more-problems-talking-to-hazeel-after-encountering-the-strange-creature")
		case stage == sotnStageFinale:
			event.Handled = true
			q.startFinalTeleport(p, npcID)
			return true
		}
	case sotnClivetIDs[npcID] || sotnAlomoneIDs[npcID]:
		switch {
		case stage == sotnStageEvelot:
			return claim("on-the-trail-talking-to-hazeel-alomone")
		case stage >= sotnStageCult && stage < sotnStageScroll:
			return claim("on-the-trail-talking-to-clivet-alomone")
		case stage == sotnStageScroll || stage == sotnStageScrollRead:
			return claim("the-mysterious-benefactor-talking-to-clivet-alomone-after-obtaining-the-dusty-scroll")
		}
	case npcID == sotnBigFishNPC || npcID == sotnDeadWolfNPC:
		switch stage {
		case sotnStageScrollRead:
			return claim("in-the-north-talking-to-big-fish-or-dead-wolf")
		case sotnStageNorth:
			return claim("in-the-north-talking-to-big-fish-or-dead-wolf-talking-big-fish-or-dead-wolf-again")
		case sotnStageWeiss:
			return claim("in-the-north-talking-to-big-fish-or-dead-wolf-after-hearing-about-the-weirdness-in-the-mine")
		}
	case npcID == sotnSnowflakeNPC || npcID == sotnSnowflakeOutside || npcID == sotnSnowflakePost:
		switch stage {
		case sotnStageScrollRead:
			return claim("in-the-north-talking-to-my-arm-or-snowflake-before-contacting-the-mahjarrat")
		case sotnStageNorth:
			return claim("in-the-north-talking-to-my-arm-or-snowflake")
		case sotnStageWeiss:
			return claim("in-the-north-talking-to-my-arm-or-snowflake-talking-to-my-arm-or-snowflake-again")
		}
	case sotnMyArmIDs[npcID]:
		if stage < sotnStageScrollRead || stage >= sotnStageMine {
			return false
		}
		variant := "in-the-north-talking-to-my-arm-or-snowflake-talking-to-my-arm-or-snowflake-again"
		if stage == sotnStageScrollRead {
			variant = "in-the-north-talking-to-my-arm-or-snowflake-before-contacting-the-mahjarrat"
		} else if stage == sotnStageNorth {
			variant = "in-the-north-talking-to-my-arm-or-snowflake"
		}
		return claim(variant)
	}
	return false
}

// ---- conditions ----

func (q *secretsOfTheNorth) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	own := false
	for _, page := range event.Pages {
		if page.Page == sotnPage {
			own = true
		}
	}
	if !own {
		return nil
	}
	p := event.Player
	text := strings.ToLower(event.Text)
	switch {
	case strings.Contains(text, "opposed the cult"):
		return p81Answer(!sotnHelpedCult(p))
	case strings.Contains(text, "helped the cult"):
		return p81Answer(sotnHelpedCult(p))
	case strings.Contains(text, "third piece of evidence"):
		return p81Answer(sotnEvidenceCount(p) >= 3)
	case strings.Contains(text, "song of the elves has not been completed"):
		return p81Answer(!k132aQuestComplete(q.rt, p, "song_of_the_elves"))
	case strings.Contains(text, "song of the elves has been completed"):
		return p81Answer(k132aQuestComplete(q.rt, p, "song_of_the_elves"))
	case strings.Contains(text, "does not have 100 coins"):
		return p81Answer(!p81Has(p, sotnCoinsItem, 100))
	case strings.Contains(text, "has 100 coins"):
		return p81Answer(p81Has(p, sotnCoinsItem, 100))
	case strings.Contains(text, "no lockpick"):
		return p81Answer(!sotnHasLockpick(p))
	case strings.Contains(text, "no inventory space"):
		return p81Answer(p81FreeSlots(p) == 0)
	case strings.Contains(text, "already has the scroll"):
		return p81Answer(p81Has(p, sotnDustyScrollItem, 1))
	case strings.Contains(text, "when entering the hidden room"):
		return p81Answer(!p81Flag(p, sotnHiddenAttr))
	case strings.Contains(text, "when leaving the hidden room"):
		return p81Answer(p81Flag(p, sotnHiddenAttr))
	case strings.Contains(text, "gone through the three options"):
		return p81Answer(sotnTold(p)&sotnToldAll == sotnToldAll)
	case strings.Contains(text, "asked both questions"):
		return p81Answer(sotnQuestions(p)&sotnAskedAll == sotnAskedAll)
	}
	return nil
}

func (q *secretsOfTheNorth) handleChosenCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.stageOf(p) == sotnStageGuardTold &&
		(event.StepID == "8h0Upv" || event.StepID == "pceDDA") &&
		p81Has(p, sotnCoinsItem, 100) {
		p81Delete(p, sotnCoinsItem, 100)
		p81SetFlag(p, sotnBribeAttr, true)
		q.setStage(p, sotnStageBribed)
	}
}

// ---- false wall / ladder ----

func sotnNearMansion(p *game.Player) bool {
	at := p.Location()
	return at.X >= 2568 && at.X <= 2576 && at.Y >= 3266 && at.Y <= 3273
}

func sotnAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (q *secretsOfTheNorth) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.pendingWall[p] == nil {
		return
	}
	at := p.Location()
	delete(q.pendingWall, p)
	delete(q.wallClick, p)
	if at.Z != 1 || sotnAbs(at.X-2572) > 2 || sotnAbs(at.Y-3270) > 2 {
		return
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(event.Option)), "yes") {
		return
	}
	stage := q.stageOf(p)
	if stage < sotnStageMurder || stage >= sotnStageNorth {
		return
	}
	p81SetFlag(p, sotnHiddenPassAttr, true)
	p81Move(p, game.Location{X: 2572, Y: 3270, Z: 1})
	p.SendMessage("You push against the false wall and step into the hidden passage.")
}

func (q *secretsOfTheNorth) routeHiddenLadder(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || !sotnNearMansion(event.Player) {
		return
	}
	stage := q.stageOf(event.Player)
	if stage < sotnStageMurder || stage >= sotnStageNorth {
		return
	}
	at := event.Player.Location()
	if event.ObjectID == sotnLadderUpObj && at.Z == 1 {
		dest := game.Location{X: 2572, Y: 3270, Z: 1}
		event.Destination = &dest
	} else if event.ObjectID == sotnLadderDownObj && at.Z == 2 {
		dest := game.Location{X: 2572, Y: 3271, Z: 2}
		event.Destination = &dest
	}
}

func (q *secretsOfTheNorth) climbHiddenLadder(p *game.Player, dest game.Location, animation int) {
	start := p.Location()
	p.PerformAnimation(animation, 0)
	q.rt.p81Later(p, 1, func() {
		if p.Location() == start {
			p81Move(p, dest)
		}
	})
}

func (q *secretsOfTheNorth) claimHiddenLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	p := request.Player
	if !sotnNearMansion(p) {
		return
	}
	stage := q.stageOf(p)
	if stage < sotnStageMurder || stage >= sotnStageNorth {
		return
	}
	at := p.Location()
	if request.ObjectID == sotnLadderUpObj && at.Z == 1 {
		request.Handled = true
		if !p81Flag(p, sotnHiddenPassAttr) {
			p.SendMessage("The wall is still closed.")
			return
		}
		q.climbHiddenLadder(p, game.Location{X: 2572, Y: 3271, Z: 2}, 828)
	} else if request.ObjectID == sotnLadderDownObj && at.Z == 2 {
		request.Handled = true
		q.climbHiddenLadder(p, game.Location{X: 2572, Y: 3269, Z: 1}, 827)
	}
}

// ---- scenes ----

func (q *secretsOfTheNorth) openScene(p *game.Player, name string, bounds []SceneBounds) *Scene {
	scene := q.scenes.Open(p, name, bounds, SceneRules{}, OpenOptions{})
	q.scenes.Controls(p, true, true)
	q.scenes.Fade(p, true)
	return scene
}

func (q *secretsOfTheNorth) endScene(p *game.Player) {
	if q.scenes.Get(p) != nil {
		q.scenes.End(p, false)
	}
}

func sotnFace(x, y int) *SourceTile { return &SourceTile{X: x, Y: y} }

// ---- dialogue actions / lines / hook ----

func sotnOwnPage(pages []game.TranscriptPageRef) bool {
	if len(pages) == 0 {
		return true // direct handler tests carry no pages
	}
	for _, page := range pages {
		if page.Page == sotnPage {
			return true
		}
	}
	return false
}

func (q *secretsOfTheNorth) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !sotnOwnPage(event.Pages) {
		return
	}
	p := event.Player
	switch event.StepID {
	case "kSSea9":
		if sotnEvidence(p)&sotnEvidenceBody == 0 {
			q.markEvidence(p, sotnEvidenceBody)
		}
	case "dEf_k3":
		if sotnEvidence(p)&sotnEvidenceWindow == 0 {
			q.markEvidence(p, sotnEvidenceWindow)
		}
	case "HJ2S0x", "r7ksPz":
		if sotnEvidence(p)&sotnEvidenceWall == 0 {
			q.markEvidence(p, sotnEvidenceWall)
		}
		if click := q.wallClick[p]; click != nil &&
			click.stage == q.stageOf(p) && sotnNearMansion(p) {
			q.pendingWall[p] = &sotnFalseWallState{stage: click.stage, at: q.now()}
			delete(q.wallClick, p)
		}
	case "iHp8Db", "VKTCTa":
		if sotnEvidence(p)&sotnEvidenceChest == 0 {
			q.markEvidence(p, sotnEvidenceChest)
		}
	case "w415Kw":
		q.advanceTo(p, sotnStageGuardTold)
	case "ijqT1z":
		if evelot := q.tracked[p]["evelot"]; evelot != nil {
			evelot.GetCombat().Attack(&p.Mobile)
		}
	case "Lmr3tb":
		q.removeTracked(p, "evelot")
	case "Ci5SW8", "IWDZjw":
		q.spawnTracked(p, "khazard:cult", sotnKhazardCultNPC,
			game.Location{X: 2611, Y: 9670, Z: 0})
		q.advanceTo(p, sotnStageCult)
	case "ZFwohZ":
		q.spawnTracked(p, "hazeel:cult", sotnHazeelCultNPC,
			game.Location{X: 2609, Y: 9673, Z: 0})
	case "zJc3Yx":
		p81SetFlag(p, sotnButtonAttr, true)
	case "8QrPbp":
		p81SetFlag(p, sotnHiddenAttr, true)
		p81Move(p, game.Location{X: 2535, Y: 9620, Z: 0})
		q.advanceTo(p, sotnStageRoom)
	case "nwF5Kh":
		p81SetFlag(p, sotnHiddenAttr, false)
		p81Move(p, game.Location{X: 2544, Y: 9697, Z: 0})
	case "z_T8BY":
		p81Grant(p, sotnDustyScrollItem)
		q.advanceTo(p, sotnStageScroll)
	case "JsBkbT":
		p81Grant(p, sotnDustyScrollItem)
		if !p81Flag(p, sotnScrollReadAttr) {
			q.advanceTo(p, sotnStageScroll)
		}
	case "tdT_B_":
		if p81Has(p, sotnDustyScrollItem, 1) {
			p81Delete(p, sotnDustyScrollItem, 1)
		}
		for _, key := range []string{
			"hazeel:cult", "hazeel:dungeon", "hazeel:lair",
			"khazard:cult", "khazard:dungeon", "khazard:lair", "alomone:cult",
		} {
			q.removeTracked(p, key)
		}
		if q.stageOf(p) == sotnStageScrollRead {
			p81SetFlag(p, sotnScrollHandedAttr, true)
			// Force the same-stage varbit resend (52).
			q.quest.SetStage(p, sotnStageScrollRead)
		}
		q.syncNpcs(p)
	case "qDWLCo":
		scene := q.openScene(p, "sotn-mine-arrival",
			[]SceneBounds{{MinX: 2890, MaxX: 2936, MinY: 10290, MaxY: 10360, Z: 0}})
		p81Move(p, game.Location{X: 2902, Y: 10337, Z: 0})
		q.scenes.Actor(scene, sotnHazeelSceneNPC,
			SourceTile{X: 2910, Y: 10335, Z: 0}, sotnFace(2925, 10335))
		khazard := q.scenes.Actor(scene, sotnKhazardSceneNPC,
			SourceTile{X: 2911, Y: 10332, Z: 0}, sotnFace(2926, 10337))
		walk := [][2]int{{2912, 10333}, {2913, 10334}, {2914, 10334}, {2915, 10334},
			{2916, 10334}, {2917, 10334}, {2918, 10334}, {2919, 10334}, {2920, 10334}}
		for i, tile := range walk {
			tile := tile
			q.scenes.Later(scene, 27+i, func() {
				if khazard != nil {
					p81MoveNPC(khazard, game.Location{X: tile[0], Y: tile[1], Z: 0})
				}
			})
		}
		q.scenes.Later(scene, 36, func() {
			if khazard != nil {
				q.scenes.RemoveActor(scene, khazard)
			}
		})
		q.playMusic(p, sotnMusicTheme)
		q.scenes.Later(scene, 2, func() { q.scenes.Fade(p, false) })
		q.advanceTo(p, sotnStageAssassin)
	case "2rSlND":
		p81Move(p, game.Location{X: 2926, Y: 10344, Z: 0})
		beginFight := func() {
			q.endScene(p)
			assassin := q.spawnTracked(p, "assassin", sotnAssassinNPC,
				game.Location{X: 2927, Y: 10352, Z: 0})
			if assassin != nil {
				face := game.Location{X: 2927, Y: 10357, Z: 0}
				assassin.SetPositionToFace(&face)
				assassin.GetCombat().Attack(&p.Mobile)
			}
			q.playMusic(p, sotnMusicShadows)
			q.advanceTo(p, sotnStageAssassin)
			if khazard := q.tracked[p]["khazard:dungeon"]; khazard != nil {
				p81MoveNPC(khazard, game.Location{X: 2928, Y: 10343, Z: 0})
				q.rt.p81Later(p, 1, func() {
					p81MoveNPC(khazard, game.Location{X: 2928, Y: 10347, Z: 0})
				})
			}
		}
		if scene := q.scenes.Get(p); scene != nil {
			q.scenes.Actor(scene, sotnAssassinSceneNPC,
				SourceTile{X: 2927, Y: 10352, Z: 0}, sotnFace(2927, 10357))
			q.scenes.Later(scene, 2, beginFight)
		} else {
			beginFight()
		}
	case "t1w8IH":
		q.removeTracked(p, "big-fish")
		q.removeTracked(p, "dead-wolf")
		q.advanceTo(p, sotnStageMine)
	case "HWDQ6d":
		p81Move(p, game.Location{X: 2856, Y: 4259, Z: 0})
		creature := q.spawnTracked(p, "creature", sotnCreatureFightNPC,
			game.Location{X: 2845, Y: 4257, Z: 0})
		if creature != nil {
			creature.GetCombat().Attack(&p.Mobile)
		}
		q.playMusic(p, sotnMusicMuspah)
		q.placeObject(sotnCreatureEscapeObj, 2860, 4258, 0, 10, 0)
		q.advanceTo(p, sotnStageCreature)
	case "-gmPXV":
		if scene := q.scenes.Get(p); scene != nil {
			for _, actor := range append([]*game.NPC{}, scene.Actors...) {
				if actor != nil && actor.ID == sotnJhallanNPC {
					q.scenes.RemoveActor(scene, actor)
				}
			}
			q.scenes.Actor(scene, sotnJhallanSceneNPC,
				SourceTile{X: 2849, Y: 4258, Z: 0}, sotnFace(2869, 4260))
			q.scenes.Actor(scene, sotnAssassinSceneNPC,
				SourceTile{X: 2856, Y: 4259, Z: 0}, sotnFace(2829, 4258))
			q.scenes.Loc(scene, SceneLoc{
				ID:   sotnGhorrockEntranceObj,
				Tile: SourceTile{X: 2860, Y: 4258, Z: 0}, Type: 10, Face: 0,
			}, nil)
			p81Move(p, game.Location{X: 2853, Y: 4259, Z: 0})
			q.scenes.Camera(p, CameraTile{X: 2853, Y: 4251, Height: 510},
				CameraTile{X: 2853, Y: 4266, Height: 310}, DefaultCameraRates)
			q.scenes.Later(scene, 1, func() { q.scenes.Fade(p, false) })
		}
	case "1jsvX1":
		if scene := q.scenes.Get(p); scene != nil {
			for _, actor := range append([]*game.NPC{}, scene.Actors...) {
				if actor != nil && (actor.ID == sotnJhallanSceneNPC ||
					actor.ID == sotnAssassinSceneNPC) {
					q.scenes.RemoveActor(scene, actor)
				}
			}
		}
		q.removeTracked(p, "assassin")
	case "vvqW3S":
		q.syncNpcs(p)
	case "BsyVHb":
		q.advanceTo(p, sotnStageFinale)
		q.syncNpcs(p)
	case "0QH9r5":
		q.endScene(p)
		p81Move(p, game.Location{X: 2927, Y: 10344, Z: 0})
		q.scenes.Camera(p, CameraTile{X: 2927, Y: 10341, Height: 494},
			CameraTile{X: 2927, Y: 10358, Height: 294}, DefaultCameraRates)
		q.syncNpcs(p)
	case "kQnPVV":
		if sender := sotnSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
		p81Move(p, game.Location{X: 2570, Y: 3276, Z: 0})
		pogSendVarbit(p, sotnVarbitArdougneTeleport, 1)
		for _, key := range []string{
			"hazeel:cult", "hazeel:dungeon", "hazeel:lair",
			"khazard:cult", "khazard:dungeon", "khazard:lair",
		} {
			q.removeTracked(p, key)
		}
		q.advanceTo(p, sotnStageTeleported)
	case "uUYIAn":
		if sender := sotnSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
		if !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
		q.syncNpcs(p)
	}
}

func (q *secretsOfTheNorth) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !sotnOwnPage(event.Pages) {
		return
	}
	p, line := event.Player, event.Text
	if strings.HasPrefix(line, "The wall looks to have been slightly damaged.") ||
		strings.HasPrefix(line, "The false wall looks to have been slightly damaged.") {
		if click := q.wallClick[p]; click != nil {
			q.pendingWall[p] = &sotnFalseWallState{stage: click.stage, at: q.now()}
			delete(q.wallClick, p)
		}
		return
	}
	if q.pendingWall[p] != nil || q.wallClick[p] != nil {
		delete(q.pendingWall, p)
		delete(q.wallClick, p)
	}
	switch {
	case strings.HasPrefix(line, "The window was broken from the outside."):
		p.SetAttribute(sotnToldAttr, sotnTold(p)|sotnToldWindow)
		q.syncDetails(p)
	case strings.HasPrefix(line, "Ceril was stabbed from behind."):
		p.SetAttribute(sotnToldAttr, sotnTold(p)|sotnToldBody)
		q.syncDetails(p)
	case strings.HasPrefix(line, "A hidden room above us was broken into."):
		p.SetAttribute(sotnToldAttr, sotnTold(p)|sotnToldChest)
		q.syncDetails(p)
	case strings.HasPrefix(line, "Why would the killer come here?"):
		p.SetAttribute(sotnQuestionsAttr, sotnQuestions(p)|sotnAskedKiller)
		q.syncDetails(p)
	case strings.HasPrefix(line, "What is this ritual you keep talking about?"):
		p.SetAttribute(sotnQuestionsAttr, sotnQuestions(p)|sotnAskedRitual)
		q.syncDetails(p)
	case strings.HasPrefix(line, "Speak with their leader and find out if anything of note has occurred here recently."):
		q.advanceTo(p, sotnStageNorth)
	case strings.HasPrefix(line, "There was the cave-in recently down there as well."):
		q.advanceTo(p, sotnStageWeiss)
	case strings.HasPrefix(line, "Well... I thought I saw this shadow in the room"):
		q.advanceTo(p, sotnStageChef)
	case strings.HasPrefix(line, "This assassin must be found."):
		q.advanceTo(p, sotnStageDungeon)
	}
}

func (q *secretsOfTheNorth) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != sotnStartHook {
		return
	}
	p := event.Player
	if q.stageOf(p) != 0 || !q.meetsRequirements(p) {
		return
	}
	pogSendVarbit(p, 14739, 1)
	pogSendVarbit(p, 14740, 1)
	pogSendVarbit(p, sotnVarbitStartProgress, 2)
	q.setStage(p, sotnStageStarted)
	p.SendMessage("You have started a new quest: Secrets of the North")
}

// ---- puzzle locks (809/810) ----

func sotnCombinationAmount(digits []int) int {
	value := 0
	for _, digit := range digits {
		value = value*10 + digit
	}
	for i := len(digits); i < 6; i++ {
		value *= 10
	}
	return value
}

func sotnDirectionalAmount(solution []int) int {
	packed, place := 0, 1
	for _, direction := range solution {
		packed += direction * place
		place *= 4
	}
	return packed*10 + len(solution)
}

func (q *secretsOfTheNorth) cancelLock(p *game.Player, removeInterface bool) {
	state := q.locks[p]
	if state == nil {
		return
	}
	delete(q.locks, p)
	if p.GetEnteredAmountAction() == state.action {
		p.SetEnteredAmountAction(nil)
	}
	if removeInterface && p.GetInterfaceId() == state.group {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
}

func (q *secretsOfTheNorth) openLock(p *game.Player, group, expected int,
	open func(*game.Player), onSolved func(*game.Player)) {
	q.cancelLock(p, true)
	state := &sotnLockState{group: group, expected: expected, onSolved: onSolved}
	q.locks[p] = state
	open(p)
	p.SetInterfaceId(group)
	action := &game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			if q.locks[p] != state || state.finished {
				return
			}
			if p.GetEnteredAmountAction() != state.action {
				return
			}
			if id := p.GetInterfaceId(); id >= 0 && id != group {
				return
			}
			state.finished = true
			solved := amount == expected
			q.cancelLock(p, true)
			if solved {
				state.onSolved(p)
			} else {
				p.SendMessage("That doesn't seem to work.")
			}
		},
	}
	state.action = action
	p.SetEnteredAmountAction(action)
}

func (q *secretsOfTheNorth) openCombinationLock(p *game.Player, digits []int,
	datasetRow int, onSolved func(*game.Player)) {
	q.openLock(p, sotnCombinationGroup, sotnCombinationAmount(digits),
		func(p *game.Player) {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterface(sotnCombinationGroup)
				sender.SendInterfaceScriptWithArgs(sotnCombinationScript,
					game.ClientScriptInt((sotnCombinationGroup<<16)|1),
					game.ClientScriptInt((sotnCombinationGroup<<16)|4),
					game.ClientScriptInt(len(digits)),
					game.ClientScriptInt(datasetRow),
					game.ClientScriptInt(1),
					game.ClientScriptInt(-1))
			}
		}, onSolved)
}

func (q *secretsOfTheNorth) openDirectionalLock(p *game.Player, solution []int,
	onSolved func(*game.Player)) {
	q.openLock(p, sotnDirectionalGroup, sotnDirectionalAmount(solution),
		func(p *game.Player) {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterface(sotnDirectionalGroup)
			}
		}, onSolved)
}

func (q *secretsOfTheNorth) solvedDirectionGate(p *game.Player) {
	if q.stageOf(p) >= sotnStageDirectionGate {
		return
	}
	q.advanceTo(p, sotnStageDirectionGate)
	p.SendMessage("You unlock the gate.")
}

func (q *secretsOfTheNorth) solvedBloodGate(p *game.Player) {
	if q.stageOf(p) >= sotnStageBloodGate {
		return
	}
	q.advanceTo(p, sotnStageBloodGate)
	p.SendMessage("You unlock the gate.")
}

func (q *secretsOfTheNorth) solvedIcyChest(p *game.Player) {
	if q.stageOf(p) >= sotnStageIcyChest {
		return
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You need at least one free inventory slot to take the chest.")
		return
	}
	p81Grant(p, sotnIcyChestItem)
	q.advanceTo(p, sotnStageIcyChest)
	p.SendMessage("You unlock the chest and find a smaller chest inside.")
}

// ---- solved gates ----

func sotnGateDelta(face int) (int, int) {
	switch face & 3 {
	case 0:
		return -1, 0
	case 1:
		return 0, 1
	case 2:
		return 1, 0
	default:
		return 0, -1
	}
}

func (q *secretsOfTheNorth) sendGateState(p *game.Player, gate sotnGate, open bool) {
	sender := sotnSenderOf(p)
	if sender == nil {
		return
	}
	dx, dy := sotnGateDelta(gate.face)
	leafX, leafY := gate.x+dx, gate.y+dy
	if open {
		sender.SendObjectRemoval(gate.closed, gate.x, gate.y, 0, 0, gate.face)
		sender.SendObject(sotnGateOpenInviswallObj, gate.x, gate.y, 0, 0, gate.face)
		sender.SendObject(sotnGateOpenLeafObj, leafX, leafY, 0, 0, gate.leafFace)
	} else {
		sender.SendObjectRemoval(sotnGateOpenInviswallObj, gate.x, gate.y, 0, 0, gate.face)
		sender.SendObjectRemoval(sotnGateOpenLeafObj, leafX, leafY, 0, 0, gate.leafFace)
		sender.SendObject(gate.closed, gate.x, gate.y, 0, 0, gate.face)
	}
}

func (q *secretsOfTheNorth) closeSolvedGate(p *game.Player, closedID int) bool {
	gate, ok := q.crossing[p]
	if !ok {
		gate, ok = q.openGate[p]
	}
	if !ok || (closedID != 0 && gate.closed != closedID) {
		return false
	}
	q.sendGateState(p, gate, false)
	delete(q.crossing, p)
	delete(q.openGate, p)
	return true
}

func (q *secretsOfTheNorth) crossSolvedGate(p *game.Player, objectID int, at game.Location) bool {
	var gate sotnGate
	found := false
	for _, candidate := range sotnSolvedGates {
		if candidate.closed == objectID {
			gate, found = candidate, true
		}
	}
	if !found || q.stageOf(p) < gate.stage {
		return false
	}
	if at.X != gate.x || at.Y != gate.y || at.Z != 0 {
		return false
	}
	from := p.Location()
	if from.Z != 0 || sotnAbs(from.X-gate.x) > 1 || sotnAbs(from.Y-gate.y) > 1 {
		return false
	}
	if _, busy := q.crossing[p]; busy {
		return true // claimed; a crossing is already running
	}
	dx, dy := sotnGateDelta(gate.face)
	side := (from.X-gate.x)*dx + (from.Y-gate.y)*dy
	dest := game.Location{X: gate.x + dx, Y: gate.y + dy, Z: 0}
	if side > 0 {
		dest = game.Location{X: gate.x, Y: gate.y, Z: 0}
	}
	q.crossing[p] = gate
	q.sendGateState(p, gate, true)
	q.rt.p81Later(p, 1, func() {
		if q.crossing[p] != gate {
			return
		}
		if p.IsRegistered() {
			p81Move(p, dest)
		}
		if gate.closed == sotnGateDirectionObj {
			// Stays open until the lever, as captured.
			delete(q.crossing, p)
			q.openGate[p] = gate
			return
		}
		q.rt.p81Later(p, 1, func() { q.closeSolvedGate(p, gate.closed) })
	})
	return true
}

func (q *secretsOfTheNorth) handleDungeonGate(p *game.Player, objectID int) {
	switch objectID {
	case sotnGateDirectionObj:
		if q.stageOf(p) >= sotnStageDirectionGate {
			p.SendMessage("The gate is already open.")
			return
		}
		q.openDirectionalLock(p, []int{3, 0, 3, 2}, q.solvedDirectionGate)
	case sotnGateBloodObj:
		if q.stageOf(p) >= sotnStageBloodGate {
			p.SendMessage("The gate is already open.")
			return
		}
		q.openCombinationLock(p, []int{3, 5, 9, 4, 7}, 2340, q.solvedBloodGate)
	default: // icy gate
		if !p81Has(p, sotnIcyKeyItem, 1) {
			p.SendMessage("The gate is locked. A small keyhole glints in the ice.")
			return
		}
		q.advanceTo(p, sotnStageIcyGate)
		p.SendMessage("You use the icy key to unlock the gate.")
	}
}

func (q *secretsOfTheNorth) handleDoorToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != sotnGateDirectionObj &&
		request.ObjectID != sotnGateBloodObj &&
		request.ObjectID != sotnGateIcyObj {
		return
	}
	request.Handled = true
	if q.crossSolvedGate(request.Player, request.ObjectID, request.Location) {
		return
	}
	q.handleDungeonGate(request.Player, request.ObjectID)
}

// ---- objects ----

func (q *secretsOfTheNorth) inspectTrailObject(p *game.Player, objectID int, loc game.Location) {
	stage := q.stageOf(p)
	if stage < sotnStageBribed || stage > sotnStageTrail {
		return
	}
	bit := 0
	switch objectID {
	case sotnTrailBarrelsObj:
		bit = sotnTrailBarrels
	case sotnTrailBoulderWestObj:
		bit = sotnTrailBoulderWest
	case sotnTrailStumpObj:
		bit = sotnTrailStump
	case sotnTrailBoulderEastObj:
		bit = sotnTrailBoulderEast
	case sotnTrailBushObj:
		if loc.X == 2621 {
			bit = sotnTrailBushEast
		} else {
			bit = sotnTrailBush
		}
	}
	if bit == 0 {
		p.SendMessage("You search the fallen tree but find nothing.")
		return
	}
	bits := sotnTrail(p)
	if bits&bit != 0 {
		p.SendMessage("You have already searched here.")
		return
	}
	p.SetAttribute(sotnTrailAttr, bits|bit)
	switch bit {
	case sotnTrailBarrels:
		p.SendMessage("The barrels have been disturbed recently. Someone came this way.")
	case sotnTrailBoulderWest, sotnTrailBoulderEast:
		p.SendMessage("The ground around the boulder has been disturbed recently. Someone came this way.")
	case sotnTrailStump:
		p.SendMessage("The tree stump has been disturbed recently. Someone came this way.")
	default:
		p.SendMessage("The bush has been disturbed recently. Someone came this way.")
	}
	pogSendVarbit(p, sotnTrailVarbits[bit], 1)
	if bits|bit == sotnTrailAll {
		for _, varbit := range sotnTrailVarbits {
			pogSendVarbit(p, varbit, 0)
		}
		q.advanceTo(p, sotnStageTrail)
	}
}

func (q *secretsOfTheNorth) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	objectID := event.ObjectID
	if event.Definition != nil {
		objectID = event.Definition.ID()
	}
	claim := func() { event.Handled = true }
	switch objectID {
	case sotnCorpseObj:
		if stage < sotnStageStarted {
			return
		}
		claim()
		if stage < sotnStageMurder {
			q.play(p, sotnGuardNPC, "a-death-in-the-family-inspecting-sir-ceril-carnillean-before-talking-to-the-guard")
		} else {
			q.play(p, sotnGuardNPC, "a-death-in-the-family-inspecting-sir-ceril-s-corpse")
		}
	case sotnBrokenWindowObj:
		if stage < sotnStageMurder {
			return
		}
		claim()
		q.play(p, sotnGuardNPC, "a-death-in-the-family-inspecting-the-broken-window")
	case sotnFalseWallParent, sotnFalseWallObj:
		if stage < sotnStageMurder {
			return
		}
		claim()
		delete(q.pendingWall, p)
		q.wallClick[p] = &sotnFalseWallState{stage: stage, at: q.now()}
		q.play(p, sotnGuardNPC, "a-death-in-the-family-knocking-at-the-false-wall")
	case sotnHiddenChestObj:
		if stage < sotnStageMurder {
			return
		}
		claim()
		q.play(p, sotnGuardNPC, "a-death-in-the-family-inspecting-the-chest")
	case sotnHiddenChestParent:
		if stage < sotnStageMurder || event.Location != sotnHiddenChestTile {
			return
		}
		claim()
		q.play(p, sotnGuardNPC, "a-death-in-the-family-inspecting-the-chest")
	case sotnTrailBarrelsObj, sotnTrailBoulderWestObj, sotnTrailBoulderEastObj,
		sotnTrailFallenTreeObj, sotnTrailStumpObj, sotnTrailBushObj:
		claim()
		q.inspectTrailObject(p, objectID, event.Location)
	case sotnMineCaveObj:
		if stage != sotnStageMine {
			return
		}
		claim()
		q.playClean(p, sotnKhazardCultNPC, "in-the-north-entering-the-salt-mine")
	case sotnLairExitObj:
		if stage != sotnStageFinale {
			return
		}
		claim()
		p81Move(p, game.Location{X: 2908, Y: 10317, Z: 0})
		q.syncNpcs(p)
	case sotnShelvesObj, sotnShelves2Obj:
		if stage < sotnStageFamily || stage >= sotnStageScroll {
			return
		}
		claim()
		q.play(p, sotnGuardNPC, "the-mysterious-benefactor-searching-the-south-west-cooking-shelves")
	case sotnKitchenWallObj:
		if stage < sotnStageChef {
			return
		}
		claim()
		switch {
		case p81Flag(p, sotnHiddenAttr):
			q.play(p, sotnGuardNPC, "the-mysterious-benefactor-inspecting-the-wall-after-entering-the-hidden-room")
		case !p81Flag(p, sotnButtonAttr):
			p.SendMessage("The wall looks solid.")
		default:
			q.play(p, sotnGuardNPC, "the-mysterious-benefactor-inspecting-the-wall-before-entering-the-hidden-room")
		}
	case sotnKitchenChestObj:
		if stage < sotnStageRoom {
			return
		}
		claim()
		if p81Has(p, sotnDustyScrollItem, 1) || p81Flag(p, sotnScrollReadAttr) {
			q.play(p, sotnGuardNPC, "the-mysterious-benefactor-searching-the-chest-after-it-is-unlocked")
		} else {
			q.play(p, sotnGuardNPC, "the-mysterious-benefactor-picklocking-the-chest")
		}
	case sotnDungeonBarrelObj:
		if stage < sotnStageDungeon {
			return
		}
		claim()
		p81Grant(p, sotnLeverHandleItem)
		p.SendMessage("You search the barrel and find a lever handle among the weapons inside.")
	case sotnDungeonCrateMapObj:
		if stage < sotnStageDungeon {
			return
		}
		claim()
		p81Grant(p, sotnAncientMapItem)
		p.SendMessage("You search the crate and find an ancient map of the empire's settlements.")
	case sotnDungeonCrateTinderObj:
		if stage < sotnStageDungeon {
			return
		}
		claim()
		p81Grant(p, sotnTinderboxItem)
		p.SendMessage("You search the crate and find a tinderbox.")
	case sotnDungeonTableDukeObj:
		if stage < sotnStageDungeon {
			return
		}
		claim()
		p81Grant(p, sotnDukeNoteItem)
		p.SendMessage("You search the damaged table and find the Duke's note.")
	case sotnDungeonTableNumbersObj:
		if stage < sotnStageBloodGate {
			return
		}
		claim()
		p81Grant(p, sotnNumbersNoteItem)
		p.SendMessage("You search the damaged table and find a numbers note.")
	case sotnDungeonChestLetterObj:
		if stage < sotnStageDungeon {
			return
		}
		claim()
		if p81Has(p, sotnTulliaLetterItem, 1) {
			p.SendMessage("The chest is empty.")
			return
		}
		p81Grant(p, sotnTulliaLetterItem)
		p.SendMessage("You search the chest and find Tullia's letter.")
	case sotnDungeonChestListObj:
		if stage < sotnStageDungeon {
			return
		}
		claim()
		p81Grant(p, sotnStrangeListItem)
		q.advanceTo(p, sotnStageList)
		p.SendMessage("You search the chest and find a strange list.")
	case sotnLeverMechanismObj:
		claim()
		p.SendMessage("The lever mechanism is missing its handle. It could probably be found nearby.")
	case sotnDungeonLeverObj:
		if stage < sotnStageHandle {
			return
		}
		claim()
		q.closeSolvedGate(p, sotnGateDirectionObj)
		pogSendVarbit(p, sotnVarbitLever, 2)
		p.SendMessage("As you pull the lever, you hear a strange click coming from the north east.")
		q.advanceTo(p, sotnStageLever)
	case sotnDungeonPillarObj:
		if stage < sotnStageLever {
			return
		}
		claim()
		if p81Has(p, sotnJewelShardPillar, 1) && p81Has(p, sotnStrangeCipherItem, 1) {
			p.SendMessage("You have already searched the pillar.")
			return
		}
		p81Grant(p, sotnJewelShardPillar)
		p81Grant(p, sotnStrangeCipherItem)
		q.advanceTo(p, sotnStagePillar)
		p.SendMessage("You find a jewel shard and a strange cipher hidden in the pillar.")
	case sotnGateDirectionObj, sotnGateBloodObj, sotnGateIcyObj:
		if q.crossSolvedGate(p, objectID, event.Location) {
			claim()
			return
		}
		claim()
		q.handleDungeonGate(p, objectID)
	case sotnDungeonBrazierObj:
		claim()
		p.SendMessage("The brazier is unlit. A tinderbox could light it.")
	case sotnDungeonChestWestObj:
		claim()
		switch {
		case stage < sotnStageBraziers:
			p.SendMessage("The chest is sealed shut.")
		case stage >= sotnStageWestChest:
			p.SendMessage("The chest is empty.")
		case p81FreeSlots(p) == 0:
			p.SendMessage("You need at least one free inventory slot to take the contents.")
		default:
			p81Grant(p, sotnJewelShardChest)
			p81Grant(p, sotnSettlementsItem)
			q.advanceTo(p, sotnStageWestChest)
			p.SendMessage("You open the chest and find an old note and a strange shard inside.")
		}
	case sotnDungeonChestNorthObj:
		claim()
		switch {
		case stage < sotnStageJewel:
			p.SendMessage("The chest has four dials. You need the right passcode.")
		case stage >= sotnStageIcyChest:
			if stage >= sotnStageIcyKey && stage < sotnStageIcyGate &&
				!p81Has(p, sotnIcyKeyItem, 1) {
				if p81FreeSlots(p) == 0 {
					p.SendMessage("You need at least one free inventory slot to take the chest.")
					return
				}
				p81Grant(p, sotnIcyKeyItem)
				p.SendMessage("You recover a key from within.")
				return
			}
			p.SendMessage("The chest is empty.")
		case p81FreeSlots(p) == 0:
			p.SendMessage("You need at least one free inventory slot to take the chest.")
		default:
			q.openCombinationLock(p, []int{7, 4, 0, 2}, 2339, q.solvedIcyChest)
		}
	case sotnCreviceExitObj:
		if stage < sotnStageAssassin {
			return
		}
		claim()
		p81Move(p, game.Location{X: 2867, Y: 3940, Z: 0})
	case sotnCreviceCreatureObj:
		if stage > sotnStageCreature {
			return
		}
		claim()
		if stage < sotnStageIcyGate {
			p.SendMessage("The crevice is too narrow to squeeze through here.")
			return
		}
		q.playClean(p, sotnCreatureNPC,
			"more-mahjarrat-more-problems-upon-entering-the-strange-creature-room")
	}
}

// ---- items ----

func sotnBrazierIndex(loc game.Location) int {
	for i, tile := range sotnBrazierTiles {
		if tile[0] == loc.X && tile[1] == loc.Y {
			return i
		}
	}
	return -1
}

func (q *secretsOfTheNorth) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	objectID := event.ObjectID
	if definition := q.api.ObjectDefinition(objectID, p); definition != nil {
		objectID = definition.ID()
	}
	if event.ItemID == sotnTinderboxItem && objectID == sotnDungeonBrazierObj {
		event.Handled = true
		if q.stageOf(p) < sotnStageBloodGate {
			p.SendMessage("The braziers are behind the sealed gate.")
			return
		}
		index := sotnBrazierIndex(event.Location)
		lit := sotnBraziers(p)
		switch {
		case index == -1 || index < lit:
			p.SendMessage("This brazier is already lit.")
		case index > lit:
			p.SetAttribute(sotnBraziersAttr, 0)
			for _, varbit := range sotnBrazierVarbits {
				pogSendVarbit(p, varbit, 0)
			}
			p.SendMessage("The flame sputters out. They must be lit in a specific order.")
		default:
			p.SetAttribute(sotnBraziersAttr, lit+1)
			pogSendVarbit(p, sotnBrazierVarbits[index], sotnBrazierValues[index])
			if lit+1 >= len(sotnBrazierTiles) {
				for _, varbit := range sotnBrazierVarbits {
					pogSendVarbit(p, varbit, 0)
				}
				pogSendVarbit(p, sotnVarbitBrazierChest, 1)
				q.advanceTo(p, sotnStageBraziers)
				p.SendMessage("You light the brazier with your tinderbox and hear a click as you do so.")
			} else {
				p.SendMessage("You light the brazier with your tinderbox.")
			}
		}
		return
	}
	if event.ItemID == sotnLeverHandleItem && objectID == sotnLeverMechanismObj {
		event.Handled = true
		if q.stageOf(p) < sotnStageDungeon {
			return
		}
		p81Delete(p, sotnLeverHandleItem, 1)
		q.replaceObject(sotnLeverMechanismObj, sotnDungeonLeverObj, 2917, 10342, 0, 10, 2)
		pogSendVarbit(p, sotnVarbitLever, 1)
		q.advanceTo(p, sotnStageHandle)
		p.SendMessage("You replace the missing lever handle.")
	}
}

func (q *secretsOfTheNorth) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case pair[sotnJewelShardPillar] && pair[sotnJewelShardChest]:
		event.Handled = true
		if q.stageOf(p) < sotnStageWestChest {
			return
		}
		p81Delete(p, sotnJewelShardPillar, 1)
		p81Delete(p, sotnJewelShardChest, 1)
		p81Grant(p, sotnAncientJewelItem)
		q.advanceTo(p, sotnStageJewel)
		p.SendMessage("You fit the two jewel shards together into an ancient jewel.")
	case pair[sotnAncientJewelItem] && pair[sotnIcyChestItem]:
		event.Handled = true
		if q.stageOf(p) < sotnStageIcyChest {
			return
		}
		p81Delete(p, sotnIcyChestItem, 1)
		p81Grant(p, sotnIcyKeyItem)
		q.advanceTo(p, sotnStageIcyKey)
		p.SendMessage("You insert the jewel into the slot on the chest and it opens. You recover a key from within.")
	}
}

func (q *secretsOfTheNorth) readDustyScroll(p *game.Player) {
	if p81Flag(p, sotnScrollReadAttr) {
		return
	}
	p81SetFlag(p, sotnScrollReadAttr, true)
	if q.stageOf(p) == sotnStageScroll {
		q.setStage(p, sotnStageScrollRead)
	}
	q.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			q.playClean(p, sotnGuardNPC, "the-mysterious-benefactor-reading-the-scroll")
		}
	})
}

func (q *secretsOfTheNorth) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := strings.ToLower(event.Option)
	if option != "read" && option != "inspect" {
		return
	}
	switch event.ItemID {
	case sotnDustyScrollItem:
		event.Handled = true
		q.readDustyScroll(p)
	case sotnTulliaLetterItem:
		event.Handled = true
		p.SendMessage("The purple letters read S, P, C, D, L. The letter names the settlements Senntisten, Paddewwa, Carrallanger, Dareeyak and Lassar.")
	case sotnAncientMapItem:
		event.Handled = true
		p.SendMessage("The map marks the old Zarosian settlements: Senntisten, Paddewwa, Carrallanger, Dareeyak, Lassar, Kharyrll and Kharid-et.")
	case sotnDukeNoteItem:
		event.Handled = true
		p.SendMessage("Names of old Zarosian figures, some letters missing. The strange list would fill in the blanks.")
	case sotnStrangeCipherItem:
		event.Handled = true
		p.SendMessage("A cipher matching symbols to letters.")
	case sotnStrangeListItem:
		event.Handled = true
		p.SendMessage("A list of names. With the cipher and the Duke note it spells out a hidden message.")
	case sotnNumbersNoteItem:
		event.Handled = true
		p.SendMessage("The note shows the number 3241, with 4: NE written in the top left.")
	case sotnSettlementsItem:
		event.Handled = true
		p.SendMessage("Lines connect the old settlements. Together with the ancient map they give a four-digit passcode.")
	}
}

// ---- deaths / zones / lifecycle ----

func (q *secretsOfTheNorth) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	tracked := q.tracked[p]
	if tracked == nil {
		return
	}
	stage := q.stageOf(p)
	switch {
	case tracked["evelot"] == event.NPC:
		delete(tracked, "evelot")
		if stage != sotnStageTrail {
			return
		}
		q.advanceTo(p, sotnStageEvelot)
		q.playDeferred(p, sotnEvelotNPC, "on-the-trail-talking-to-evelot-after-defeating-her")
	case tracked["assassin"] == event.NPC:
		delete(tracked, "assassin")
		if stage != sotnStageAssassin {
			return
		}
		if khazard := tracked["khazard:dungeon"]; khazard != nil {
			khazard.SetNpcTransformationID(sotnKhazardSwordNPC)
		}
		q.advanceTo(p, sotnStageAssassinDead)
		q.playDeferred(p, sotnKhazardCultNPC, "in-the-north-defeating-the-assassin")
	case tracked["creature"] == event.NPC:
		delete(tracked, "creature")
		if stage != sotnStageCreature {
			return
		}
		q.advanceTo(p, sotnStageFinale)
		q.replaceObject(sotnCreatureEscapeObj, sotnLairExitObj, 2860, 4258, 0, 10, 0)
		scene := q.openScene(p, "sotn-finale",
			[]SceneBounds{{MinX: 2820, MaxX: 2870, MinY: 4230, MaxY: 4290, Z: 0}})
		p81Move(p, game.Location{X: 2845, Y: 4257, Z: 0})
		q.scenes.Actor(scene, sotnJhallanNPC,
			SourceTile{X: 2846, Y: 4257, Z: 0}, sotnFace(2845, 4257))
		q.scenes.Loc(scene, SceneLoc{
			ID: sotnLairExitObj, Tile: SourceTile{X: 2860, Y: 4258, Z: 0},
			Type: 10, Face: 0,
		}, nil)
		q.playMusic(p, sotnMusicTheme)
		q.scenes.Later(scene, 2, func() { q.scenes.Fade(p, false) })
		q.playDeferred(p, sotnJhallanNPC,
			"more-mahjarrat-more-problems-defeating-the-creature")
	}
}

func (q *secretsOfTheNorth) handleSaltMineEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if q.stageOf(event.Player) != sotnStageMine {
		return
	}
	q.playDeferred(event.Player, sotnKhazardCultNPC, "in-the-north-entering-the-salt-mine")
}

func (q *secretsOfTheNorth) handleLogout(p *game.Player) {
	if p == nil {
		return
	}
	q.clearHiddenChest(p)
	delete(q.pendingWall, p)
	delete(q.wallClick, p)
	q.cancelLock(p, true)
	q.closeSolvedGate(p, 0)
	if q.scenes.Get(p) != nil {
		q.scenes.End(p, true)
	}
}

func (q *secretsOfTheNorth) handleLogin(p *game.Player) {
	if p == nil {
		return
	}
	q.installQuestObjects()
	if q.scenes.Get(p) != nil {
		q.scenes.End(p, false)
		switch q.stageOf(p) {
		case sotnStageAssassin:
			p81Move(p, game.Location{X: 2902, Y: 10337, Z: 0})
		case sotnStageFinale:
			p81Move(p, game.Location{X: 2927, Y: 10344, Z: 0})
		}
	}
	if p81Flag(p, sotnHiddenPassAttr) {
		if at := p.Location(); at == (game.Location{X: 2572, Y: 3270, Z: 1}) {
			p81Move(p, game.Location{X: 2572, Y: 3269, Z: 1})
		}
	}
	if q.stageOf(p) == sotnStageFinale {
		if sender := sotnSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
	}
	q.syncDetails(p)
	q.syncNpcs(p)
}

func (q *secretsOfTheNorth) handleInterfaceClosed(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	delete(q.pendingWall, p)
	delete(q.wallClick, p)
	if state := q.locks[p]; state != nil {
		if id, has := request["interfaceId"]; !has || attrInt(id) == state.group {
			q.cancelLock(p, false)
		}
	}
}

// ---- journal / registration ----

func (q *secretsOfTheNorth) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= sotnStageComplete:
		return []string{
			"<str>I helped Hazeel and Khazard investigate Sir Ceril's murder,</str>",
			"<str>tracked the killer to the Ghorrock Dungeon and uncovered</str>",
			"<str>the plot of a hidden Mahjarrat.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= sotnStageTeleported:
		return []string{"I should report back to the <col=800000>guard</col> at the Carnillean Mansion."}
	case stage >= sotnStageFinale:
		return []string{
			"The assassin escaped into the prison. I should report back to the",
			"<col=800000>guard</col> at the Carnillean Mansion.",
		}
	case stage >= sotnStageDungeon:
		last := "I should solve the dungeon's locks and find the prison's key."
		if stage >= sotnStageIcyGate {
			last = "I should enter the <col=800000>crevice</col> beyond the icy gate."
		}
		return []string{
			"<str>Sir Ceril was murdered and Hazeel and Khazard came north.</str>",
			"<str>After beating the assassin, I must search the Ghorrock Dungeon.</str>",
			"", last,
		}
	case stage >= sotnStageAssassinDead:
		return []string{"I should speak to <col=800000>Hazeel</col> in the Ghorrock Dungeon."}
	case stage >= sotnStageMine:
		return []string{"I should meet Hazeel and Khazard in the <col=800000>salt mine</col> beneath Weiss."}
	case stage >= sotnStageNorth:
		return []string{
			"I should ask the Weiss trolls, <col=800000>Snowflake</col> and <col=800000>My Arm</col>,",
			"whether they have seen anything odd, then report to <col=800000>Big Fish</col>.",
		}
	case stage >= sotnStageScrollRead:
		if !p81Has(p, sotnDustyScrollItem, 1) {
			return []string{
				"I should meet <col=800000>Hazeel</col> and <col=800000>Khazard</col> outside",
				"the troll settlement of <col=800000>Weiss</col> in the north.",
			}
		}
		return []string{"I should take the <col=800000>dusty scroll</col> to <col=800000>Hazeel</col> at the cult hideout."}
	case stage >= sotnStageScroll:
		return []string{"I found a <col=800000>dusty scroll</col> in the hidden room. I should read it."}
	case stage >= sotnStageChef:
		return []string{"I should search the <col=800000>cooking shelves</col> in the mansion kitchen."}
	case stage >= sotnStageFamily:
		return []string{
			"I should question the Carnillean family.",
			"The chef <col=800000>Claus</col> is down in the kitchen.",
		}
	case stage >= sotnStageCult:
		return []string{
			"<col=800000>Hazeel</col> wants the Carnillean family questioned.",
			"I should speak to the <col=800000>guard</col> at the mansion first.",
		}
	case stage >= sotnStageEvelot:
		return []string{
			"<col=800000>Evelot</col> was hired to steal a scroll and delivered it to",
			"the cultists south of the city. I should find their hideout.",
		}
	case stage >= sotnStageTrail:
		return []string{"The tracks lead to a <col=800000>rowboat</col> south of the Tower of Life."}
	case stage >= sotnStageBribed:
		return []string{
			"I bribed the barman. I should search the <col=800000>Fight Arena</col> area",
			"for traces of <col=800000>Evelot</col>.",
		}
	case stage >= sotnStageGuardTold:
		return []string{
			"The guard found a Khazard Army amulet with the name <col=800000>Evelot</col>.",
			"I should ask about her at the <col=800000>Fight Arena bar</col>.",
		}
	case stage >= sotnStageMurder:
		return []string{
			"I should inspect the crime scene: Sir Ceril's body, the <col=800000>broken window</col>,",
			"the <col=800000>false wall</col> and the chest in the hidden room.",
		}
	case stage >= sotnStageStarted:
		return []string{"I should follow the <col=800000>guard</col> and hear what happened."}
	}
	return []string{
		"I can start this quest by talking to the <col=800000>guard</col> outside",
		"the <col=800000>Carnillean Mansion</col> in East Ardougne.", "",
		"I must have completed Making Friends with My Arm, Devious Minds and",
		"Hazeel Cult and have 69 Agility, 64 Thieving and 56 Hunter.",
	}
}

func registerSecretsOfTheNorth(rt *runtime, api *plugins.Api) *secretsOfTheNorth {
	q := &secretsOfTheNorth{
		rt: rt, api: api,
		now:         func() int64 { return time.Now().UnixMilli() },
		tracked:     map[*game.Player]map[string]*game.NPC{},
		hiddenChest: map[*game.Player]*game.GameObject{},
		pendingWall: map[*game.Player]*sotnFalseWallState{},
		wallClick:   map[*game.Player]*sotnFalseWallState{},
		locks:       map[*game.Player]*sotnLockState{},
		openGate:    map[*game.Player]sotnGate{},
		crossing:    map[*game.Player]sotnGate{},
	}
	q.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd: func(p *game.Player, _ *Scene, _ bool) {
			if p != nil {
				q.syncNpcs(p)
			}
		},
	})
	for _, attr := range []string{
		sotnEvidenceAttr, sotnTrailAttr, sotnButtonAttr, sotnHiddenAttr,
		sotnBribeAttr, sotnScrollReadAttr, sotnBraziersAttr,
	} {
		api.PersistAttribute(attr)
	}
	api.PersistAttribute(sotnScrollHandedAttr, false)
	api.PersistAttribute(sotnHiddenPassAttr, false)
	api.PersistAttribute(sotnToldAttr, 0)
	api.PersistAttribute(sotnQuestionsAttr, 0)
	rewards := []XPReward{
		{SkillID: game.SkillAgility, Amount: 60000, Label: "Agility"},
		{SkillID: game.SkillThieving, Amount: 50000, Label: "Thieving"},
		{SkillID: game.SkillHunter, Amount: 40000, Label: "Hunter"},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "secrets_of_the_north", Name: sotnPage,
		VarpID: sotnVarp, HasVarp: true,
		VarbitID: sotnVarbit, HasVarbit: true,
		VarbitValue:     q.wireStage,
		StartedValue:    intPtr(sotnStageStarted),
		CompletionValue: intPtr(sotnStageComplete),
		QuestPoints:     2,
		XPRewards:       rewards,
		ScrollItemID:    intPtr(sotnDustyScrollItem),
		OtherRewards: []string{
			"Access to the Phantom Muspah",
			"Ability to mine ancient essence crystals",
		},
		BuildJournal: q.buildJournal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if opts.experience() {
				for _, reward := range rewards {
					p.Skills().AddExperiences(reward.SkillID, reward.Amount)
				}
			}
			q.syncNpcs(p)
		},
	})
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:condition", q.handleChosenCondition)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnObjectRoute(q.routeHiddenLadder)
	api.OnCustomEvent("ladders:climb", q.claimHiddenLadder)
	api.OnCustomEvent("door:toggle", q.handleDoorToggle)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.handleTalk,
	})
	api.OnObjectInteraction(q.handleObject)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnItemAction(q.handleItemAction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnZoneEnter(&plugins.Zone{
		MinX: 2820, MaxX: 2856, MinY: 10324, MaxY: 10362, Levels: []int{0},
	}, q.handleSaltMineEnter)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { q.installQuestObjects() })
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.handleLogin(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			q.handleLogout(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			q.handleLogout(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil && event.Player != nil {
			delete(q.pendingWall, event.Player)
			delete(q.wallClick, event.Player)
			q.cancelLock(event.Player, true)
		}
	})
	api.OnCustomEvent("interface:closed", q.handleInterfaceClosed)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncDetails(p)
			q.syncNpcs(p)
		}
	})
	return q
}
