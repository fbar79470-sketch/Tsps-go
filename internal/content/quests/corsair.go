package quests

import (
	"math/rand"
	"regexp"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The Corsair Curse (CorsairCurse.Quest.js, 1,203
// lines). Words come from npc-dialogues.json; this file
// supplies the Tock/Ithoi/Arsen/Colin/Gnocci/Tess/Yusuf
// variant selectors and the step-id condition answers,
// the milestone lines (start, navigator, the three crew
// theories, traitor flags, confession, proof plan, kill
// order), the transcript actions (Tock leaves, sail to
// the cove, ogre artefact hand-over, Ithoi extinguishes,
// quest complete), the Rimmington/Corsair Cove travel
// flips, the telescope/doll/dig/driftwood interactions,
// the bespoke private-area scenes (ship, Colin, Gnocci,
// telescope, fire) with their camera work, the Ithoi hut
// arena and his magic combat-method provider (five
// wrapped strike/curse spells), Yusuf's bank flip, the
// vine/stairs climb claims, and login progress varbits.
//
// Named gaps: Go has no player NPC-transformation state
// (appearance.go), so the Colin/Gnocci scenes play
// untransformed where upstream swaps the player's model;
// the scene model argument is carried and dropped. The
// atmospheric camera-shake stop sends directly (a
// stopping shake is always sent upstream, so the
// settings gate does not apply). Ithoi's spells resolve
// from the standard-spell registry at cast time; with
// the table uninstalled the cast falls back to the NPC
// no-spell magic branch.

const (
	corsairVarp            = 1677
	corsairVarbitProgress  = 6071
	corsairVarbitCabinboy  = 6072
	corsairVarbitCook      = 6073
	corsairVarbitThief     = 6074
	corsairVarbitNavigator = 6075

	corsairStageNotStarted    = 0
	corsairStageStarted       = 1
	corsairStageArrived       = 2
	corsairStageInvestigating = 3
	corsairStageTraitorKnown  = 4
	corsairStageFiringKnown   = 5
	corsairStageConfessed     = 6
	corsairStageProved        = 7
	corsairStageKillOrder     = 8
	corsairStageKilled        = 9
	corsairStageComplete      = 10

	corsairPage = "The Corsair Curse"

	captainTockStartNPCID = 7956
	captainTockPostNPCID  = 7957
	captainTockFerryNPCID = 7958
	ithoiNPCID            = 7961
	ithoi2NPCID           = 7963
	ithoiFightNPCID       = 7964
	colinNPCID            = 7965
	colin2NPCID           = 7966
	colinPostNPCID        = 7967
	gnocciNPCID           = 7970
	gnocci2NPCID          = 7971
	gnocci3NPCID          = 7972
	dollNPCID             = 7975
	arsenNPCID            = 7976
	yusufNPCID            = 7981
	yusuf2NPCID           = 7982
	chiefTessNPCID        = 7988
	bugs2NPCID            = 7969

	ogreArtefactItemID   = 21837
	tinderboxItemID      = 590
	corsairSpadeItemID   = 952
	corsairFeatherItemID = 314
	abyssalWhipItemID    = 4151
	telescopeObjectID    = 31632
	spadeObjectID        = 31585
	tinderboxObjectID    = 31634
	driftwoodObjectID    = 31721
	burningDriftwoodID   = 31722
	wetDriftwoodID       = 31723
	driftwoodParentID    = 31724
	dungeonHoleObjectID  = 31791
	ogreCaveObjectID     = 31766
	vineLadderObjectID   = 31790
	hutStairsObjectID    = 31735

	corsairDollScript        = 2085
	corsairTelescopeIface    = 386
	corsairOverlayUID        = (161 << 16) | 1
	corsairJingle            = 154
	cabinboyHeard            = 1
	cabinboyTelescope        = 2
	cabinboyTold             = 3
	cookHeard                = 1
	cookDug                  = 2
	cookTold                 = 3
	thiefHeard               = 1
	thiefHasArtefact         = 2
	thiefReturnedRelic       = 3
	thiefTold                = 4
	navigatorTold            = 1
	traitorGnocci            = 1 << 0
	traitorArsen             = 1 << 1
	traitorColin             = 1 << 2
	corsairCabinboyAttr      = "quest.the_corsair_curse.cabinboy"
	corsairCookAttr          = "quest.the_corsair_curse.cook"
	corsairThiefAttr         = "quest.the_corsair_curse.thief"
	corsairNavigatorAttr     = "quest.the_corsair_curse.navigator"
	corsairTraitorAttr       = "quest.the_corsair_curse.traitor"
	corsairProofAttr         = "corsair-curse:proof-plan"
	corsairThiefStoryAttr    = "corsair-curse:thief-story"
	corsairThiefReportAttr   = "corsair-curse:thief-report"
	corsairDepartedAttr      = "corsair-curse:captain-departed"
	corsairCondNoTockYet     = "EXq6K1"
	corsairCondNoTessYet     = "pEzzRs"
	corsairCondNoChompyScope = "HqAI6F"
	corsairCondChompyScope   = "_SmqOy"
	corsairCondNoChompyBack  = "q6KWx3"
	corsairCondChompyBack    = "Kk6cWa"
	corsairCondNoCrafting    = "k-Ae5A"
	corsairCondCrafting      = "gZdLev"
	corsairCondSpokenArsen   = "Sc-0qW"
	corsairActionTockLeaves  = "9srM-C"
	corsairActionSailCove    = "GnY-u6"
	corsairActionReceive     = "yRckkD"
	corsairActionPresent     = "wenZvG"
	corsairActionExtinguish  = "Qx1uew"
	corsairActionComplete    = "SaQ1Mg"
)

var (
	corsairTockTile       = game.Location{X: 3030, Y: 3273, Z: 0}
	corsairRimmingtonTile = game.Location{X: 2910, Y: 3226, Z: 0}
	corsairRimmingtonLand = game.Location{X: 2911, Y: 3226, Z: 0}
	corsairCoveLanding    = game.Location{X: 2578, Y: 2837, Z: 1}
	corsairArsenTile      = game.Location{X: 2556, Y: 2856, Z: 1}
	corsairColinTile      = game.Location{X: 2559, Y: 2856, Z: 1}
	corsairGnocciTile     = game.Location{X: 2546, Y: 2862, Z: 1}
	corsairIthoiTile      = game.Location{X: 2529, Y: 2837, Z: 1}
	corsairPostTockTile   = game.Location{X: 2586, Y: 2866, Z: 0}
	corsairDungeonLanding = game.Location{X: 2011, Y: 9007, Z: 1}
	corsairCaveLanding    = game.Location{X: 2483, Y: 2889, Z: 0}
	corsairDigTile        = game.Location{X: 2503, Y: 2839, Z: 0}
	corsairDriftwoodTile  = game.Location{X: 2530, Y: 2837, Z: 0}
)

var corsairDigOption = regexp.MustCompile(`(?i)dig`)

// corsairSender is the session surface the quest sends
// through.
type corsairSender interface {
	SendVarbit(id, value int)
	SendString(text string, uid int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendChatboxInterface(groupID int, unclamp bool)
	SendNpcHeadOnInterface(npcID, uid int)
	SendPlayerHeadOnInterface(uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraUnlock(unlock bool)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

func corsairSenderOf(p *game.Player) corsairSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(corsairSender)
	return sender
}

// corsairScene is one bespoke cinematic private area
// (CorsairScene): ±40 tiles on both floors around the
// scene tile, no teleporting, no attacking.
type corsairScene struct {
	owner      *game.Player
	kind       string
	area       *game.PrivateArea
	returnTile game.Location
	model      int
}

// corsairFight is the Ithoi hut arena fight.
type corsairFight struct {
	arena *game.PrivateArea
	npc   *game.NPC
}

// corsairCurse is the quest content state; the maps are
// the TS WeakMaps.
type corsairCurse struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	scenes map[*game.Player]*corsairScene
	fights map[*game.Player]*corsairFight
	dolls  map[*game.Player]*game.NPC
}

func corsairSub(p *game.Player, attribute string) int {
	return shieldAttr(p, attribute)
}

func (q *corsairCurse) cabinboy(p *game.Player) int  { return corsairSub(p, corsairCabinboyAttr) }
func (q *corsairCurse) cook(p *game.Player) int      { return corsairSub(p, corsairCookAttr) }
func (q *corsairCurse) thief(p *game.Player) int     { return corsairSub(p, corsairThiefAttr) }
func (q *corsairCurse) navigator(p *game.Player) int { return corsairSub(p, corsairNavigatorAttr) }
func (q *corsairCurse) traitorFlags(p *game.Player) int {
	return corsairSub(p, corsairTraitorAttr)
}

func (q *corsairCurse) setSub(p *game.Player, attribute string, varbit, value int) {
	p.SetAttribute(attribute, value)
	if sender := corsairSenderOf(p); sender != nil {
		wire := value
		if varbit == corsairVarbitThief {
			wire = q.thiefWire(p)
		}
		sender.SendVarbit(varbit, wire)
		if q.quest != nil {
			sender.SendVarbit(corsairVarbitProgress, q.wireStage(p))
		}
	}
}

func (q *corsairCurse) setCabinboy(p *game.Player, value int) {
	q.setSub(p, corsairCabinboyAttr, corsairVarbitCabinboy, value)
}
func (q *corsairCurse) setCook(p *game.Player, value int) {
	q.setSub(p, corsairCookAttr, corsairVarbitCook, value)
}
func (q *corsairCurse) setThief(p *game.Player, value int) {
	q.setSub(p, corsairThiefAttr, corsairVarbitThief, value)
}
func (q *corsairCurse) setNavigator(p *game.Player, value int) {
	q.setSub(p, corsairNavigatorAttr, corsairVarbitNavigator, value)
}

func (q *corsairCurse) addTraitorFlag(p *game.Player, flag int) {
	p.SetAttribute(corsairTraitorAttr, q.traitorFlags(p)|flag)
}

func (q *corsairCurse) maybeAdvanceTraitor(p *game.Player) {
	flags := q.traitorFlags(p)
	if flags&traitorGnocci != 0 && flags&traitorArsen != 0 {
		q.advance(p, corsairStageFiringKnown)
	}
}

func (q *corsairCurse) anyTheoryHeard(p *game.Player) bool {
	return q.thief(p) >= thiefHeard || q.cabinboy(p) >= cabinboyHeard ||
		q.cook(p) >= cookHeard
}

func (q *corsairCurse) thiefWire(p *game.Player) int {
	switch stage := q.thief(p); {
	case stage == thiefHeard:
		if corsairSub(p, corsairThiefStoryAttr) != 0 {
			return 1
		}
		return 2
	case stage == thiefHasArtefact:
		return 3
	case stage == thiefReturnedRelic:
		if corsairSub(p, corsairThiefReportAttr) != 0 {
			return 5
		}
		return 4
	case stage >= thiefTold:
		return 6
	}
	return 0
}

func (q *corsairCurse) crewResolved(p *game.Player) bool {
	return q.thief(p) >= thiefTold && q.cabinboy(p) >= cabinboyTold &&
		q.cook(p) >= cookTold
}

func (q *corsairCurse) wireStage(p *game.Player) int {
	if scene := q.scenes[p]; scene != nil && scene.kind == "fire" {
		return 49
	}
	switch q.quest.GetStage(p) {
	case corsairStageStarted:
		if corsairSub(p, corsairDepartedAttr) != 0 {
			return 10
		}
		return 5
	case corsairStageArrived:
		return 15
	case corsairStageInvestigating:
		if q.crewResolved(p) {
			return 20
		}
		return 15
	case corsairStageTraitorKnown:
		if q.traitorFlags(p)&(traitorGnocci|traitorArsen) != 0 {
			return 30
		}
		return 25
	case corsairStageFiringKnown:
		return 35
	case corsairStageConfessed:
		if corsairSub(p, corsairProofAttr) != 0 {
			return 45
		}
		return 40
	case corsairStageProved:
		return 50
	case corsairStageKillOrder:
		return 52
	case corsairStageKilled:
		return 55
	case corsairStageComplete:
		return 60
	}
	return 0
}

func (q *corsairCurse) bigChompyComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "big_chompy_bird_hunting"}
	q.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

func corsairCraftingLevel(p *game.Player) int {
	if p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillCrafting)
}

func corsairNearRimmington(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	loc := npc.Location()
	dx := loc.X - corsairRimmingtonTile.X
	if dx < 0 {
		dx = -dx
	}
	dy := loc.Y - corsairRimmingtonTile.Y
	if dy < 0 {
		dy = -dy
	}
	return dx <= 8 && dy <= 8
}

func corsairNear(p *game.Player, tile game.Location, radius int) bool {
	loc := p.Location()
	dx := loc.X - tile.X
	if dx < 0 {
		dx = -dx
	}
	dy := loc.Y - tile.Y
	if dy < 0 {
		dy = -dy
	}
	return dx <= radius && dy <= radius
}

func (q *corsairCurse) advance(p *game.Player, value int) {
	if q.quest.GetStage(p) < value {
		q.quest.SetStage(p, value)
	}
}

func (q *corsairCurse) later(owner any, ticks int, fn func()) *game.Task {
	tasks := q.rt.taskManager()
	if tasks == nil {
		return nil
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = owner
	tasks.Schedule(task)
	return task
}

// ---- travel ----

func (q *corsairCurse) sailToCove(p *game.Player) {
	game.MovePlayerTo(p, corsairCoveLanding)
	q.advance(p, corsairStageArrived)
}

func (q *corsairCurse) sailToRimmington(p *game.Player) {
	game.MovePlayerTo(p, corsairRimmingtonLand)
}

func (q *corsairCurse) handleTravel(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	if q.quest.GetStage(event.Player) == corsairStageNotStarted {
		return false
	}
	if corsairNearRimmington(event.NPC) {
		q.sailToCove(event.Player)
	} else {
		q.sailToRimmington(event.Player)
	}
	return true
}

// placeDriftwood registers scenery local to the scene
// viewer; main-world driftwood uses the multi-loc and
// the progress varbit.
func (q *corsairCurse) placeDriftwood(p *game.Player, id int) {
	scene := q.scenes[p]
	if scene == nil {
		return
	}
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Register(game.NewGameObject(id, corsairDriftwoodTile, 10, 0, scene.area), true)
	}
}

// ---- transcript variant selection ----

func corsairVariant(variant string) *plugins.NpcDialogueVariantChoice {
	if variant == "" {
		return nil
	}
	return plugins.DialogueVariantOnPage(corsairPage, variant)
}

func corsairIsTock(npcID int) bool {
	return npcID == captainTockStartNPCID || npcID == captainTockPostNPCID ||
		npcID == captainTockFerryNPCID
}

func corsairIsIthoi(npcID int) bool {
	return npcID == ithoiNPCID || npcID == ithoi2NPCID || npcID == ithoiFightNPCID
}

func corsairIsColin(npcID int) bool {
	return npcID == colinNPCID || npcID == colin2NPCID || npcID == colinPostNPCID
}

func corsairIsGnocci(npcID int) bool {
	return npcID == gnocciNPCID || npcID == gnocci2NPCID || npcID == gnocci3NPCID
}

func (q *corsairCurse) selectTockVariant(p *game.Player, npc *game.NPC) string {
	stage := q.quest.GetStage(p)
	if stage >= corsairStageComplete {
		return "after-corsair-curse"
	}
	if stage == corsairStageNotStarted {
		return "the-cursed-crew-talking-to-captain-tock"
	}
	if corsairNearRimmington(npc) {
		return "the-cursed-crew-talking-to-captain-tock-again"
	}
	switch stage {
	case corsairStageStarted:
		return "the-cursed-crew-talking-to-captain-tock"
	case corsairStageInvestigating:
		if q.thief(p) == thiefHeard {
			return "arsen-s-curse-talking-to-captain-tock"
		}
		if q.crewResolved(p) {
			return "traitor-in-the-midst-talking-to-captain-tock"
		}
		if q.anyTheoryHeard(p) {
			return "gnocci-s-curse-talking-to-captain-tock-during-the-investigation-of-the-curses"
		}
		return "the-cursed-crew-talking-to-captain-tock-after-ithoi"
	case corsairStageTraitorKnown:
		return "traitor-in-the-midst-talking-to-captain-tock-talking-to-captain-tock-again"
	case corsairStageFiringKnown:
		return "traitor-in-the-midst-talking-to-captain-tock-after-talking-to-everyone-else"
	case corsairStageConfessed:
		return "traitor-in-the-midst-talking-to-ithoi-after-talking-to-everyone-else-talking-to-captain-tock-after-ithoi-admits-he-poisoned-the-crew"
	case corsairStageProved, corsairStageKillOrder:
		return "traitor-in-the-midst-talking-to-captain-tock-after-proving-ithoi-poisoned-the-crew"
	case corsairStageKilled:
		return "traitor-in-the-midst-talking-to-captain-tock-after-killing-ithoi"
	}
	return "the-cursed-crew-talking-to-captain-tock-after-ithoi"
}

func (q *corsairCurse) selectIthoiVariant(p *game.Player) string {
	stage := q.quest.GetStage(p)
	if stage >= corsairStageKillOrder {
		return ""
	}
	if stage >= corsairStageProved {
		return "traitor-in-the-midst-attempting-to-light-the-the-driftwood-after-discovering-ithoi-s-lie-talking-to-ithoi-again"
	}
	if stage == corsairStageConfessed {
		return "traitor-in-the-midst-talking-to-ithoi-after-talking-to-everyone-else-talking-to-ithoi-again"
	}
	if stage == corsairStageFiringKnown {
		return "traitor-in-the-midst-talking-to-ithoi-after-talking-to-everyone-else"
	}
	if stage == corsairStageTraitorKnown {
		return "traitor-in-the-midst-talking-to-ithoi-before-talking-to-everyone-else"
	}
	if stage == corsairStageInvestigating {
		if q.anyTheoryHeard(p) {
			return "gnocci-s-curse-talking-to-ithoi-during-the-investigation-of-the-curses"
		}
		return "the-cursed-crew-talking-to-ithoi"
	}
	if stage == corsairStageArrived {
		return "the-cursed-crew-talking-to-ithoi"
	}
	return "before-the-corsair-curse"
}

func (q *corsairCurse) selectArsenVariant(p *game.Player) string {
	stage := q.quest.GetStage(p)
	if stage >= corsairStageComplete {
		return "after-the-corsair-curse"
	}
	if stage == corsairStageTraitorKnown || stage == corsairStageFiringKnown {
		return "traitor-in-the-midst-talking-to-arsen"
	}
	if stage == corsairStageConfessed {
		return "traitor-in-the-midst-talking-to-ithoi-after-talking-to-everyone-else-talking-to-arsen-after-ithoi-admits-he-poisoned-the-crew"
	}
	if stage == corsairStageProved || stage == corsairStageKillOrder {
		return "traitor-in-the-midst-talking-to-arsen-after-proving-ithoi-poisoned-the-crew"
	}
	if stage == corsairStageKilled {
		return "traitor-in-the-midst-talking-to-arsen-after-killing-ithoi"
	}
	if stage < corsairStageInvestigating {
		if stage >= corsairStageArrived {
			return "the-cursed-crew-talking-to-arsen-before-talking-to-ithoi"
		}
		return "before-the-corsair-curse"
	}
	progress := q.thief(p)
	if progress == 0 {
		return "arsen-s-curse-talking-to-arsen"
	}
	if progress <= thiefHasArtefact {
		return "arsen-s-curse-talking-to-arsen-talking-to-arsen-again"
	}
	return "arsen-s-curse-returning-to-arsen"
}

func (q *corsairCurse) selectColinVariant(p *game.Player, npc *game.NPC) string {
	stage := q.quest.GetStage(p)
	if stage >= corsairStageComplete {
		if corsairNearRimmington(npc) {
			return "after-the-corsair-curse-rimmington"
		}
		return "after-the-corsair-curse-corsair-cove"
	}
	if stage == corsairStageTraitorKnown {
		return "traitor-in-the-midst-talking-to-colin"
	}
	if stage == corsairStageFiringKnown {
		return "traitor-in-the-midst-talking-to-colin-talking-to-colin-again"
	}
	if stage == corsairStageConfessed {
		return "traitor-in-the-midst-talking-to-ithoi-after-talking-to-everyone-else-talking-to-colin-after-ithoi-admits-he-poisoned-the-crew"
	}
	if stage == corsairStageProved || stage == corsairStageKillOrder {
		return "traitor-in-the-midst-talking-to-colin-after-proving-ithoi-poisoned-the-crew"
	}
	if stage == corsairStageKilled {
		return "traitor-in-the-midst-talking-to-colin-after-killing-ithoi"
	}
	if stage < corsairStageInvestigating {
		if stage >= corsairStageArrived {
			return "the-cursed-crew-talking-to-colin-before-talking-to-ithoi"
		}
		return "before-the-corsair-curse"
	}
	progress := q.cabinboy(p)
	if progress == 0 {
		return "colin-s-curse-talking-to-colin"
	}
	if progress == cabinboyHeard {
		return "colin-s-curse-talking-to-colin-talking-to-colin-again"
	}
	return "colin-s-curse-returning-to-colin"
}

func (q *corsairCurse) selectGnocciVariant(p *game.Player) string {
	stage := q.quest.GetStage(p)
	if stage >= corsairStageComplete {
		return "after-the-corsair-curse"
	}
	if stage == corsairStageTraitorKnown {
		return "traitor-in-the-midst-talking-to-gnocchi"
	}
	if stage == corsairStageFiringKnown {
		return "traitor-in-the-midst-talking-to-gnocchi-talking-to-gnocchi-again"
	}
	if stage == corsairStageConfessed {
		return "traitor-in-the-midst-talking-to-ithoi-after-talking-to-everyone-else-talking-to-gnocchi-after-ithoi-admits-he-poisoned-the-crew"
	}
	if stage == corsairStageProved || stage == corsairStageKillOrder {
		return "traitor-in-the-midst-talking-to-gnocci-after-proving-ithoi-poisoned-the-crew"
	}
	if stage == corsairStageKilled {
		return "traitor-in-the-midst-talking-to-gnocci-after-killing-ithoi"
	}
	if stage < corsairStageInvestigating {
		if stage >= corsairStageArrived {
			return "the-cursed-crew-talking-to-gnocci-before-talking-to-ithoi"
		}
		return "before-the-corsair-curse"
	}
	progress := q.cook(p)
	if progress == 0 {
		return "gnocci-s-curse-talking-to-gnocci"
	}
	if progress == cookHeard {
		return "gnocci-s-curse-talking-to-gnocci-talking-to-gnocci-again"
	}
	return "gnocci-s-curse-returning-to-gnocci"
}

func (q *corsairCurse) selectTessVariant(p *game.Player) string {
	if q.quest.GetStage(p) != corsairStageInvestigating {
		return ""
	}
	if q.thief(p) == thiefHeard {
		return "arsen-s-curse-talking-to-chief-tess-before-talking-to-captain-tock"
	}
	if q.thief(p) == thiefHasArtefact {
		return "arsen-s-curse-talking-to-chief-tess-after-talking-to-captain-tock"
	}
	return ""
}

func (q *corsairCurse) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	switch {
	case corsairIsTock(npcID):
		return corsairVariant(q.selectTockVariant(p, ctx.NPC))
	case corsairIsIthoi(npcID):
		return corsairVariant(q.selectIthoiVariant(p))
	case npcID == arsenNPCID:
		return corsairVariant(q.selectArsenVariant(p))
	case corsairIsColin(npcID):
		return corsairVariant(q.selectColinVariant(p, ctx.NPC))
	case corsairIsGnocci(npcID):
		return corsairVariant(q.selectGnocciVariant(p))
	case npcID == chiefTessNPCID:
		return corsairVariant(q.selectTessVariant(p))
	case npcID == yusufNPCID || npcID == yusuf2NPCID:
		variant := "before-completion-of-the-corsair-curse"
		if q.quest.IsComplete(p) {
			variant = "standard-dialogue"
		}
		return plugins.DialogueVariantOnPage("Yusuf", variant)
	}
	return nil
}

// ---- prose conditions ----

func (q *corsairCurse) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, npcID := event.Player, event.NpcID
	answer := func(v bool) *bool { return &v }
	switch event.StepID {
	case corsairCondNoTockYet:
		if npcID != arsenNPCID {
			return nil
		}
		return answer(q.thief(p) < thiefHasArtefact)
	case corsairCondNoTessYet:
		if npcID != arsenNPCID {
			return nil
		}
		return answer(q.thief(p) < thiefReturnedRelic)
	case corsairCondNoChompyScope, corsairCondNoChompyBack:
		if !corsairIsIthoi(npcID) && !corsairIsColin(npcID) {
			return nil
		}
		return answer(!q.bigChompyComplete(p))
	case corsairCondChompyScope, corsairCondChompyBack:
		if !corsairIsIthoi(npcID) && !corsairIsColin(npcID) {
			return nil
		}
		return answer(q.bigChompyComplete(p))
	case corsairCondNoCrafting:
		if !corsairIsGnocci(npcID) {
			return nil
		}
		return answer(corsairCraftingLevel(p) < 18)
	case corsairCondCrafting:
		if !corsairIsGnocci(npcID) {
			return nil
		}
		return answer(corsairCraftingLevel(p) >= 18)
	case corsairCondSpokenArsen:
		if !corsairIsGnocci(npcID) {
			return nil
		}
		return answer(q.traitorFlags(p)&traitorArsen != 0)
	}
	return nil
}

// ---- transcript actions and choices ----

func (q *corsairCurse) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	if q.sceneAction(event) {
		return
	}
	switch event.StepID {
	case corsairActionTockLeaves:
		event.Handled = true
		event.Box = statementBox()
		p.SetAttribute(corsairDepartedAttr, true)
		if q.quest.GetStage(p) < corsairStageStarted {
			q.advance(p, corsairStageStarted)
		} else {
			q.sendProgress(p)
		}
	case corsairActionSailCove:
		event.Handled = true
		q.advance(p, corsairStageArrived)
		event.Box = statementBox()
		q.later(p, 3, func() { game.MovePlayerTo(p, corsairCoveLanding) })
	case corsairActionReceive:
		event.Handled = true
		if p.Inventory() != nil && p.Inventory().IsFull() {
			p.SendMessage("You need more inventory space.")
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{ogreArtefactItemID}}
		event.Handled = false
		if q.thief(p) == thiefHeard && p.Inventory() != nil {
			p.Inventory().Adds(ogreArtefactItemID, 1)
			q.setThief(p, thiefHasArtefact)
		}
	case corsairActionPresent:
		event.Handled = true
		if q.thief(p) != thiefHasArtefact || p.Inventory() == nil ||
			p.Inventory().GetAmount(ogreArtefactItemID) == 0 {
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{ogreArtefactItemID}}
		event.Handled = false
		p.Inventory().DeleteNumber(ogreArtefactItemID, 1)
	case corsairActionExtinguish:
		event.Handled = true
		q.placeDriftwood(p, wetDriftwoodID)
	case corsairActionComplete:
		if q.quest.GetStage(p) >= corsairStageKilled && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (q *corsairCurse) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	if corsairIsTock(npcID) && option == "Please take me back to Rimmington." {
		q.sailToRimmington(p)
	}
	if npcID == colinPostNPCID && q.quest.IsComplete(p) {
		if option == "Please take me back to Rimmington." {
			q.sailToRimmington(p)
		}
		if option == "Yes please." {
			q.sailToCove(p)
		}
	}
	if corsairIsGnocci(npcID) &&
		option == "Search for the possessed doll and face the consequences." &&
		q.cook(p) == cookHeard {
		p.PerformAnimation(830, 0)
		q.later(p, 1, func() {
			if q.cook(p) != cookHeard {
				return
			}
			q.setCook(p, cookDug)
			doll := q.api.SpawnNpc(dollNPCID, game.Location{X: 2505, Y: 2839, Z: 0}, p)
			if doll == nil {
				return
			}
			doll.SetSkipDefaultRespawn(true)
			doll.SetOwnerOnly(true)
			if coordinator := doll.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
			q.dolls[p] = doll
			// The captured route crosses the map's blocked
			// edge between 2509,2839 and 2509,2838; queued
			// steps are clipped.
			if queue := doll.MovementQueue(); queue != nil {
				queue.SetIgnoreClipping(true)
			}
			path := [][2]int{{2505, 2840}, {2506, 2841}, {2507, 2842}, {2508, 2842},
				{2509, 2841}, {2509, 2840}, {2509, 2839}, {2509, 2838}, {2509, 2839}}
			// moveTo teleports and resets movement; queue
			// each tile so the doll uses its walk sequence.
			for index, tile := range path {
				tile := tile
				q.later(p, index+1, func() {
					if q.dolls[p] != doll {
						return
					}
					if queue := doll.MovementQueue(); queue != nil {
						queue.AddSteps(game.Location{X: tile[0], Y: tile[1], Z: 0})
					} else {
						doll.SetLocation(game.Location{X: tile[0], Y: tile[1], Z: 0})
					}
				})
			}
			q.later(p, 10, func() { q.removeDoll(p) })
		})
	}
}

func (q *corsairCurse) removeDoll(p *game.Player) {
	if doll := q.dolls[p]; doll != nil {
		q.api.RemoveNpc(doll)
	}
	delete(q.dolls, p)
}

// ---- object and item interactions ----

func (q *corsairCurse) observeTelescope(p *game.Player) bool {
	stage := q.quest.GetStage(p)
	if stage == corsairStageInvestigating {
		progress := q.cabinboy(p)
		if progress == cabinboyHeard {
			q.rt.startTranscript(p, ithoiNPCID, corsairPage,
				"colin-s-curse-using-ithoi-s-telescope", nil)
			return true
		}
		if progress >= cabinboyTelescope {
			q.rt.startTranscript(p, ithoiNPCID, corsairPage,
				"colin-s-curse-using-ithoi-s-telescope-again", nil)
			return true
		}
		return false
	}
	if stage >= corsairStageTraitorKnown && stage < corsairStageComplete {
		q.rt.startTranscript(p, ithoiNPCID, corsairPage,
			"traitor-in-the-midst-observing-the-telescope-again", nil)
		return true
	}
	return false
}

func (q *corsairCurse) climbVine(p *game.Player, entering bool) {
	threshold := 9005
	if entering {
		threshold = 2861
	}
	north := p.Location().Y > threshold
	p.PerformAnimation(828, 0)
	q.later(p, 1, func() {
		if entering {
			y := 9004
			if north {
				y = 9006
			}
			game.MovePlayerTo(p, game.Location{X: 2012, Y: y, Z: 1})
		} else {
			y := 2860
			if north {
				y = 2862
			}
			game.MovePlayerTo(p, game.Location{X: 2523, Y: y, Z: 0})
		}
	})
}

func (q *corsairCurse) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case telescopeObjectID:
		if q.observeTelescope(p) {
			event.Handled = true
		}
	case dungeonHoleObjectID, ogreCaveObjectID:
		event.Handled = true
		if event.ObjectID == dungeonHoleObjectID {
			q.climbVine(p, true)
		} else {
			game.MovePlayerTo(p, corsairDungeonLanding)
		}
	case vineLadderObjectID:
		event.Handled = true
		q.climbVine(p, false)
	case spadeObjectID:
		event.Handled = true
		if p.Inventory() != nil && p.Inventory().GetAmount(corsairSpadeItemID) == 0 {
			p.Inventory().Adds(corsairSpadeItemID, 1)
		}
	case tinderboxObjectID:
		event.Handled = true
		if p.Inventory() != nil && p.Inventory().GetAmount(tinderboxItemID) == 0 {
			p.Inventory().Adds(tinderboxItemID, 1)
		}
	}
}

// claimClimb owns the vine ladder and Ithoi's hut
// stairs: the generic Ladders plugin asks "which way?"
// for a lone "Climb".
func (q *corsairCurse) claimClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if request.ObjectID == vineLadderObjectID {
		request.Handled = true
		q.climbVine(request.Player, false)
	} else if request.ObjectID == hutStairsObjectID {
		// Ithoi's stairs are a ramp: each end leads only
		// one way, so the floor of the clicked end decides.
		floor := request.Player.Location().Z
		if request.Object != nil {
			floor = request.Object.Location().Z
		}
		request.Handled = true
		eventName := "ladders:climbDown"
		if floor == 0 {
			eventName = "ladders:climbUp"
		}
		q.api.EmitCustomEvent(eventName, &ladders.ClimbEvent{
			Player: request.Player, Object: request.Object,
		})
	}
}

func (q *corsairCurse) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ItemID != tinderboxItemID {
		return
	}
	p := event.Player
	if event.ObjectID == wetDriftwoodID {
		event.Handled = true
		p.SendMessage("The driftwood is too wet to light.")
		return
	}
	if event.ObjectID != driftwoodObjectID && event.ObjectID != driftwoodParentID {
		return
	}
	if p.Inventory() == nil || p.Inventory().GetAmount(tinderboxItemID) == 0 {
		return
	}
	event.Handled = true
	stage := q.quest.GetStage(p)
	if stage >= corsairStageProved {
		p.SendMessage("The driftwood is too wet to light.")
		return
	}
	if stage == corsairStageConfessed && corsairSub(p, corsairProofAttr) != 0 {
		if q.scenes[p] != nil {
			return
		}
		p.PerformAnimation(733, 0)
		q.startFireScene(p)
		return
	}
	if stage >= corsairStageInvestigating {
		q.rt.startTranscript(p, ithoiNPCID, corsairPage,
			"traitor-in-the-midst-attempting-to-light-the-the-driftwood-before-discovering-ithoi-s-lie", nil)
	}
}

func (q *corsairCurse) handleDig(p *game.Player) bool {
	if q.quest.GetStage(p) != corsairStageInvestigating {
		return false
	}
	if q.cook(p) != cookHeard {
		return false
	}
	if !corsairNear(p, corsairDigTile, 3) {
		return false
	}
	q.rt.startTranscript(p, gnocciNPCID, corsairPage, "gnocci-s-curse-digging-for-her", nil)
	return true
}

func (q *corsairCurse) claimDig(event *plugins.CanUseItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID == corsairSpadeItemID && corsairDigOption.MatchString(event.Option) &&
		q.handleDig(event.Player) {
		allow := false
		event.Allow = &allow
	}
}

func (q *corsairCurse) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Target == nil ||
		!corsairIsIthoi(event.Target.ContentID()) {
		return
	}
	if event.ItemID != corsairFeatherItemID && event.ItemID != abyssalWhipItemID {
		return
	}
	event.Handled = true
	q.rt.startTranscript(event.Player, ithoiNPCID, corsairPage,
		"traitor-in-the-midst-using-any-abyssal-whip-or-a-feather-on-him", nil)
}

func (q *corsairCurse) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if event.NPC.ContentID() != ithoiFightNPCID {
		return
	}
	fight := q.fights[p]
	if q.quest.GetStage(p) != corsairStageKillOrder || fight == nil ||
		fight.npc != event.NPC {
		return
	}
	q.clearFight(p)
	q.advance(p, corsairStageKilled)
}

// ---- scenes ----

func (q *corsairCurse) beginScene(p *game.Player, kind string, tile game.Location, model int) *corsairScene {
	if q.scenes[p] != nil {
		q.endScene(p)
	}
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(tile.X-40, tile.X+40, tile.Y-40, tile.Y+40, 0),
		game.NewBoundary(tile.X-40, tile.X+40, tile.Y-40, tile.Y+40, 1),
	})
	scene := &corsairScene{
		owner: p, kind: kind, area: area,
		returnTile: p.Location(), model: model,
	}
	no := false
	area.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		return &no
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return &no
	}
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == p {
			q.endScene(p)
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	q.scenes[p] = scene
	area.Enter(p)
	game.MovePlayerTo(p, tile)
	// The model swap has no Go form (see the file header).
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	if sender := corsairSenderOf(p); sender != nil {
		sender.SendVarbit(6719, 2)
		sender.SendVarbit(12393, 1)
		for axis := 0; axis < 5; axis++ {
			sender.SendCameraShake(axis, 0, 0, 0)
		}
	}
	return scene
}

func (q *corsairCurse) endScene(p *game.Player) {
	scene := q.scenes[p]
	if scene == nil {
		return
	}
	delete(q.scenes, p)
	if tasks := q.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(scene)
	}
	if sender := corsairSenderOf(p); sender != nil {
		if scene.kind == "telescope" {
			sender.CloseSubInterface(corsairOverlayUID)
		}
	}
	p.PerformAnimation(-1, 0)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	if sender := corsairSenderOf(p); sender != nil {
		sender.SendVarbit(6719, 0)
		sender.SendVarbit(12393, 0)
		sender.SendCameraUnlock(false)
		sender.SendCameraReset()
	}
	if p.PrivateArea() == scene.area {
		scene.area.Leave(p, false)
	}
	game.MovePlayerTo(p, scene.returnTile)
	scene.area.Destroy()
}

func (q *corsairCurse) camera(p *game.Player, x, y, height, tx, ty, th, rate, rate2 int) {
	if sender := corsairSenderOf(p); sender != nil {
		motion := protocol.CameraMotionRates(rate, rate2, false)
		sender.SendCameraMoveTo(x, y, height, motion)
		sender.SendCameraLookAt(tx, ty, th, motion)
	}
}

func (q *corsairCurse) moveCamera(p *game.Player, x, y, height, rate, rate2 int) {
	if sender := corsairSenderOf(p); sender != nil {
		sender.SendCameraMoveTo(x, y, height, protocol.CameraMotionRates(rate, rate2, false))
	}
}

// sceneTail returns the steps after the anchor step
// (matched by id, text, or player text), searching
// nested bodies and option branches.
func corsairSceneTail(steps []definition.DialogueStep, anchor string) []definition.DialogueStep {
	for i := range steps {
		step := steps[i]
		if step.ID == anchor || step.Text == anchor || step.PlayerText == anchor {
			return steps[i+1:]
		}
		if tail := corsairSceneTail(step.Steps, anchor); tail != nil {
			return tail
		}
		for _, option := range step.Options {
			if tail := corsairSceneTail(option.Steps, anchor); tail != nil {
				return tail
			}
		}
	}
	return nil
}

func (q *corsairCurse) freezeScene(p *game.Player) {
	if manager := p.GetDialogueManager(); manager != nil {
		chain := game.NewDialogueChainBuilder().Add(game.NewActionDialogue(0,
			game.DialogueActionFunc(func() {
				game.SendStatementDialogue(p, "", false)
			})))
		manager.StartDialogues(chain)
	}
}

func (q *corsairCurse) sceneSpeech(p *game.Player, npcID int, name, text string) {
	sender := corsairSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendChatboxInterface(231, false)
	sender.SendNpcHeadOnInterface(npcID, (231<<16)|2)
	sender.SendString(name, (231<<16)|4)
	sender.SendString(text, (231<<16)|6)
	sender.SendString("", (231<<16)|5)
	sender.SendInterfaceFlagsRange((231<<16)|5, -1, -1, 0)
}

// pauseScene freezes the dialogue and resumes the
// variant's tail after the anchor step, ticks later.
func (q *corsairCurse) pauseScene(p *game.Player, anchor string, ticks int) {
	scene := q.scenes[p]
	if scene == nil {
		return
	}
	q.freezeScene(p)
	q.later(scene, ticks, func() {
		npcID, variant := gnocciNPCID, "gnocci-s-curse-talking-to-gnocci"
		if scene.kind == "colin" {
			npcID, variant = colinNPCID, "colin-s-curse-talking-to-colin"
		}
		q.rt.startTranscriptSelect(p, npcID, corsairPage, variant, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if tail := corsairSceneTail(steps, anchor); tail != nil {
					return tail
				}
				return []definition.DialogueStep{}
			})
	})
}

func (q *corsairCurse) gnocciBurial(p *game.Player) {
	scene := q.scenes[p]
	if scene == nil {
		return
	}
	q.freezeScene(p)
	if sender := corsairSenderOf(p); sender != nil {
		sender.SendClientScript(corsairDollScript)
	}
	q.sceneSpeech(p, gnocciNPCID, "Gnocci the Cook",
		"She's moving!<br>SHE'S POSSESSED!<br>HELP!")
	q.later(scene, 8, func() {
		game.SendStatementDialogue(p, "", false)
		q.camera(p, 2510, 2835, 350, 2504, 2840, 200, 232, 100)
		doll := q.api.SpawnNpc(dollNPCID, game.Location{X: 2505, Y: 2839, Z: 0}, p)
		if doll != nil {
			doll.SetOwnerOnly(true)
			if coordinator := doll.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
			scene.area.Enter(doll)
		}
	})
	q.later(scene, 10, func() { p.PerformAnimation(830, 0) })
	line := "I buried Her in the sand, by that tree, to the west. But I still feel Her eyes staring into my soul. Please find Her, and kill the demon inside!"
	q.later(scene, 13, func() {
		q.sceneSpeech(p, gnocciNPCID, "Gnocci the Cook", line)
	})
	q.later(scene, 18, func() {
		q.endScene(p)
		q.setCook(p, cookHeard)
		q.rt.startTranscriptSelect(p, gnocciNPCID, corsairPage,
			"gnocci-s-curse-talking-to-gnocci", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if tail := corsairSceneTail(steps, "OV-LNe"); tail != nil {
					return tail
				}
				return []definition.DialogueStep{}
			})
	})
}

func (q *corsairCurse) sceneAction(event *game.NpcDialogueActionEvent) bool {
	p, stepID := event.Player, event.StepID
	switch stepID {
	case "Gsd1jQ":
		scene := q.beginScene(p, "colin", game.Location{X: 2528, Y: 2841, Z: 1}, colin2NPCID)
		q.camera(p, 2527, 2824, 700, 2527, 2839, 350, 232, 100)
		q.later(scene, 1, func() { q.moveCamera(p, 2527, 2828, 700, 1, 1) })
		q.pauseScene(p, stepID, 1)
	case "p6ox6g":
		scene := q.scenes[p]
		q.freezeScene(p)
		q.later(scene, 2, func() {
			q.endScene(p)
			q.setCabinboy(p, cabinboyHeard)
			q.rt.startTranscriptSelect(p, colinNPCID, corsairPage,
				"colin-s-curse-talking-to-colin", nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					if tail := corsairSceneTail(steps, "p6ox6g"); tail != nil {
						return tail
					}
					return []definition.DialogueStep{}
				})
		})
	case "Cs_rhQ":
		scene := q.beginScene(p, "gnocci", game.Location{X: 2500, Y: 2840, Z: 0}, gnocci3NPCID)
		q.camera(p, 2499, 2833, 800, 2505, 2837, 200, 232, 100)
		p.PerformAnimation(619, 0)
		q.later(scene, 1, func() { q.moveCamera(p, 2503, 2830, 280, 3, 3) })
		q.pauseScene(p, stepID, 1)
	case "OV-LNe":
		q.gnocciBurial(p)
	case "36K07h":
		p.PerformAnimation(2171, 0)
		scene := q.beginScene(p, "telescope", game.Location{X: 2528, Y: 2816, Z: 0}, -1)
		q.camera(p, 2528, 2821, 400, 2528, 2822, 300, 232, 100)
		q.later(scene, 1, func() {
			q.moveCamera(p, 2528, 2818, 400, 1, 1)
			if sender := corsairSenderOf(p); sender != nil {
				sender.SendSubInterface(corsairOverlayUID, corsairTelescopeIface, 1)
			}
		})
		ogre := q.api.SpawnNpc(bugs2NPCID, game.Location{X: 2528, Y: 2822, Z: 0}, p)
		if ogre != nil {
			ogre.SetOwnerOnly(true)
			if coordinator := ogre.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
			scene.area.Enter(ogre)
		}
		q.freezeScene(p)
		q.later(scene, 9, func() {
			sender := corsairSenderOf(p)
			if sender == nil {
				return
			}
			sender.SendChatboxInterface(217, false)
			sender.SendPlayerHeadOnInterface((217 << 16) | 2)
			sender.SendString("That doesn't look anything like a mermaid. That's an ogre!", (217<<16)|6)
			sender.SendString("", (217<<16)|5)
			sender.SendInterfaceFlagsRange((217<<16)|5, -1, -1, 0)
		})
		q.later(scene, 18, func() {
			q.endScene(p)
			q.setCabinboy(p, cabinboyTelescope)
			q.rt.startTranscriptSelect(p, ithoiNPCID, corsairPage,
				"colin-s-curse-using-ithoi-s-telescope", nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					if len(steps) > 2 {
						return steps[2:]
					}
					return []definition.DialogueStep{}
				})
		})
	case "rqXQdP", "Xub2Df", "gXvRex", "8whjhh":
		scene := q.scenes[p]
		if scene == nil || scene.kind != "colin" {
			return false
		}
		p.PerformAnimation(2171, 0)
		if stepID == "Xub2Df" {
			q.moveCamera(p, 2523, 2830, 700, 1, 1)
			q.pauseScene(p, stepID, 3)
		} else {
			delay := 3
			if stepID == "gXvRex" {
				delay = 2
			}
			q.later(scene, delay, func() {
				q.camera(p, 2523, 2831, 650, 2540, 2844, 350, 232, 100)
			})
			pause := 6
			if stepID == "rqXQdP" {
				pause = 3
			} else if stepID == "gXvRex" {
				pause = 5
			}
			q.pauseScene(p, stepID, pause)
		}
	default:
		return false
	}
	event.Handled = true
	return true
}

func (q *corsairCurse) startFireScene(p *game.Player) {
	if q.scenes[p] != nil {
		return
	}
	game.SendStatementDialogue(p, "You light the driftwood...", true)
	q.later(p, 2, func() {
		if !p.IsRegistered() || q.quest.GetStage(p) != corsairStageConfessed {
			return
		}
		scene := q.beginScene(p, "fire", game.Location{X: 2530, Y: 2841, Z: 1}, -1)
		scene.returnTile = game.Location{X: 2529, Y: 2838, Z: 0}
		q.sendProgress(p)
		q.placeDriftwood(p, burningDriftwoodID)
		q.later(scene, 3, func() { q.camera(p, 2529, 2835, 200, 2529, 2841, 170, 232, 100) })
		q.later(scene, 4, func() { q.moveCamera(p, 2529, 2837, 200, 1, 1) })
		q.later(scene, 10, func() {
			game.MovePlayerTo(p, game.Location{X: 2529, Y: 2838, Z: 0})
			q.camera(p, 2531, 2841, 300, 2531, 2835, 240, 232, 100)
			// From the foot of his stairs (31735,
			// 2531,2833): every tile west of it on that row
			// is blocked on the map.
			ithoi := q.api.SpawnNpc(ithoi2NPCID, game.Location{X: 2532, Y: 2833, Z: 0}, p)
			if ithoi == nil {
				return
			}
			ithoi.SetOwnerOnly(true)
			if coordinator := ithoi.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
			scene.area.Enter(ithoi)
			ithoi.ForceChat("Arrr... uh-oh!")
			// moveTo teleports; queued steps play 7963's
			// walk sequence, human_running. The route
			// covers up to 2 tiles a tick.
			ithoi.SetMovementSteps(2)
			for _, step := range []struct{ tick, x, y int }{
				{3, 2532, 2835}, {4, 2532, 2836},
			} {
				step := step
				q.later(scene, step.tick, func() {
					if queue := ithoi.MovementQueue(); queue != nil {
						queue.AddSteps(game.Location{X: step.x, Y: step.y, Z: 0})
					} else {
						ithoi.SetLocation(game.Location{X: step.x, Y: step.y, Z: 0})
					}
				})
			}
			q.later(scene, 8, func() {
				ithoi.ForceChat("Arrr!")
				ithoi.PerformAnimation(711, 0)
				ithoi.PerformGraphic(93, 92, 0)
				// Water Strike (the Wiki transcript: "Ithoi
				// casts Water Strike"): cast graphic 93,
				// projectile 94, as CombatSpells.WATER_STRIKE.
				if sender := corsairSenderOf(p); sender != nil {
					sender.SendProjectile(ithoi.Location(), corsairDriftwoodTile,
						0, 90, 94, 43, 31, -1, 51, 0, 0, -1)
				}
				q.placeDriftwood(p, wetDriftwoodID)
				// Wiki: he "returns to his hut". The tick he
				// leaves isn't recorded: the next one is
				// ours, to the foot of his stairs.
				q.later(scene, 1, func() {
					if queue := ithoi.MovementQueue(); queue != nil {
						queue.AddSteps(game.Location{X: 2532, Y: 2833, Z: 0})
					} else {
						ithoi.SetLocation(game.Location{X: 2532, Y: 2833, Z: 0})
					}
				})
			})
		})
		q.later(scene, 22, func() { q.moveCamera(p, 2531, 2840, 300, 1, 1) })
		q.later(scene, 26, func() {
			q.endScene(p)
			q.advance(p, corsairStageProved)
			q.rt.startTranscriptSelect(p, ithoiNPCID, corsairPage,
				"traitor-in-the-midst-attempting-to-light-the-the-driftwood-after-discovering-ithoi-s-lie", nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					if len(steps) > 0 {
						return steps[len(steps)-1:]
					}
					return []definition.DialogueStep{}
				})
		})
	})
}

// ---- menu warning and milestone lines ----

func (q *corsairCurse) menuWarning(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !corsairIsTock(event.NPCID) || q.quest.GetStage(event.Player) != 0 {
		return
	}
	if strings.Contains(event.Prompt, "Start") &&
		event.Player.Skills().CombatLevel() < 20 {
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 20."
	}
}

func (q *corsairCurse) renderLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, line := event.Player, event.NPCID, event.Text
	if corsairIsTock(npcID) && strings.HasPrefix(line, "Now, I've a ship moored west of Rimmington.") {
		event.Before = func() {
			if q.quest.GetStage(p) != corsairStageStarted {
				return
			}
			scene := q.beginScene(p, "ship", game.Location{X: 2918, Y: 3231, Z: 0}, -1)
			q.freezeScene(p)
			q.sceneSpeech(p, captainTockStartNPCID, "Captain Tock", line)
			q.later(scene, 2, func() { q.camera(p, 2943, 3224, 800, 2928, 3224, 100, 232, 100) })
			q.later(scene, 3, func() { q.camera(p, 2926, 3224, 800, 2911, 3224, 100, 6, 0) })
			q.later(scene, 12, func() {
				if sender := corsairSenderOf(p); sender != nil {
					sender.SendCameraLookAt(2911, 3227, 100, protocol.CameraMotionRates(1, 0, false))
				}
			})
			q.later(scene, 23, func() {
				q.endScene(p)
				q.rt.startTranscriptSelect(p, captainTockStartNPCID, corsairPage,
					"the-cursed-crew-talking-to-captain-tock", nil,
					func(steps []definition.DialogueStep) []definition.DialogueStep {
						if tail := corsairSceneTail(steps, line); tail != nil {
							return tail
						}
						return []definition.DialogueStep{}
					})
			})
		}
		return
	}
	// Every line passes through here: keep a hook another
	// quest set for the same line.
	previous := event.Before
	event.Before = func() {
		if previous != nil {
			previous()
		}
		stage := q.quest.GetStage(p)
		if corsairIsTock(npcID) && line == "Sure, I'll try to help with your curse." && stage == 0 {
			q.advance(p, corsairStageStarted)
			p.SendMessage("You've started a new quest: <col=081190>The Corsair Curse</col>")
		}
		if corsairIsIthoi(npcID) && strings.HasPrefix(line, "Okay, it doesn't sound like you know") {
			q.setNavigator(p, navigatorTold)
			if stage < corsairStageInvestigating {
				q.advance(p, corsairStageInvestigating)
			}
		}
		if npcID == arsenNPCID && strings.HasPrefix(line, "I'd hoped I could use my amazing") {
			p.SetAttribute(corsairThiefStoryAttr, true)
			q.setThief(p, thiefHeard)
		}
		if npcID == arsenNPCID && strings.HasPrefix(line, "Maybe you could get the relic back") {
			p.SetAttribute(corsairThiefStoryAttr, false)
			q.setThief(p, thiefHeard)
		}
		if npcID == chiefTessNPCID && strings.HasPrefix(line, "Dis is tooth-pick.") {
			q.setThief(p, thiefReturnedRelic)
		}
		if npcID == arsenNPCID && strings.HasPrefix(line, "Their chief, Tess, says") {
			p.SetAttribute(corsairThiefReportAttr, true)
			q.sendProgress(p)
		}
		if npcID == arsenNPCID && strings.HasPrefix(line, "She didn't care - she's got lots") {
			p.SetAttribute(corsairThiefReportAttr, false)
			q.setThief(p, thiefTold)
		}
		if corsairIsColin(npcID) && strings.HasPrefix(line, "Oh. Oh, I see. Okay...") {
			q.setCabinboy(p, cabinboyTold)
		}
		if corsairIsGnocci(npcID) && strings.HasPrefix(line, "Clockwork? Oh,") {
			q.setCook(p, cookTold)
		}
		if corsairIsTock(npcID) && strings.HasPrefix(line, "Arrr, I don't rightly know. It began") {
			q.advance(p, corsairStageTraitorKnown)
		}
		if corsairIsGnocci(npcID) && strings.HasPrefix(line, "Anyway I didn't dare try to fish") {
			q.addTraitorFlag(p, traitorGnocci)
			q.maybeAdvanceTraitor(p)
			q.sendProgress(p)
		}
		if npcID == arsenNPCID && strings.HasPrefix(line, "My brother, Francois, says") {
			q.addTraitorFlag(p, traitorArsen)
			q.maybeAdvanceTraitor(p)
			q.sendProgress(p)
		}
		if corsairIsIthoi(npcID) && strings.HasPrefix(line, "Arrr! Too clever ye be") {
			q.advance(p, corsairStageConfessed)
		}
		if corsairIsIthoi(npcID) && strings.HasPrefix(line, "The Corsairs all think I'm sick too") {
			p.SetAttribute(corsairProofAttr, true)
			q.sendProgress(p)
		}
		if corsairIsTock(npcID) && strings.HasPrefix(line, "Arrr! So he was never sick at all!") {
			q.advance(p, corsairStageKillOrder)
		}
		scene := q.scenes[p]
		if scene != nil && scene.kind == "telescope" &&
			strings.HasPrefix(line, "That doesn't look anything like a mermaid.") {
			q.endScene(p)
			q.setCabinboy(p, cabinboyTelescope)
		}
		if scene != nil && scene.kind == "colin" {
			if strings.HasPrefix(line, "... yes, it's a mermaid!") {
				q.moveCamera(p, 2523, 2831, 650, 1, 1)
			}
			if strings.HasPrefix(line, "I hope she's not angry.") {
				q.moveCamera(p, 2516, 2827, 1300, 2, 2)
			}
		}
		if scene != nil && scene.kind == "gnocci" &&
			strings.HasPrefix(line, "Ooh, what's this?") {
			p.PerformAnimation(4185, 0)
		}
		if scene != nil && scene.kind == "gnocci" &&
			strings.HasPrefix(line, "She's moving!") {
			q.gnocciBurial(p)
		}
	}
	scene := q.scenes[p]
	if scene != nil && scene.kind == "colin" &&
		strings.HasPrefix(line, "... yes, it's a mermaid!") {
		anchor := event.Step.ID
		if anchor == "" {
			anchor = line
		}
		event.After = func() {
			q.pauseScene(p, anchor, 2)
			q.later(scene, 1, func() { q.camera(p, 2524, 2834, 400, 2540, 2839, 350, 232, 100) })
		}
	}
	if scene != nil && scene.kind == "colin" &&
		strings.HasPrefix(line, "I can see you moving your arms") {
		anchor := event.Step.ID
		if anchor == "" {
			anchor = line
		}
		event.After = func() {
			q.pauseScene(p, anchor, 6)
			q.later(scene, 2, func() { q.camera(p, 2524, 2834, 400, 2540, 2839, 350, 232, 100) })
		}
	}
	if scene != nil && scene.kind == "gnocci" &&
		strings.HasPrefix(line, "Ooh, what's this?") {
		anchor := event.Step.ID
		if anchor == "" {
			anchor = line
		}
		event.After = func() {
			q.moveCamera(p, 2505, 2839, 220, 1, 1)
			q.pauseScene(p, anchor, 2)
		}
	}
	if scene != nil && scene.kind == "gnocci" &&
		strings.HasPrefix(line, "C'mon little lobsters. We don't want to keep the Captain") {
		anchor := event.Step.ID
		if anchor == "" {
			anchor = line
		}
		event.After = func() {
			q.pauseScene(p, anchor, 2)
			q.later(scene, 1, func() { q.camera(p, 2504, 2841, 220, 2505, 2835, 170, 232, 100) })
		}
	}
}

// ---- Ithoi fight ----

// processHut is IthoiHut.process: entering the hut at
// the kill-order stage starts the private fight.
func (q *corsairCurse) processHut(actor game.AreaActor) {
	p := actor.AsPlayer()
	if p == nil || q.quest.GetStage(p) != corsairStageKillOrder || q.fights[p] != nil {
		return
	}
	arena := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(2525, 2534, 2834, 2843, 1),
	})
	prevPostLeave := arena.PostLeaveHook
	arena.PostLeaveHook = func(left game.AreaActor, logout bool) {
		if left != nil && left.AsPlayer() == p {
			q.clearFight(p)
		}
		if prevPostLeave != nil {
			prevPostLeave(left, logout)
		}
	}
	arena.Enter(p)
	npc := q.api.SpawnNpc(ithoiFightNPCID, game.Location{X: 2529, Y: 2839, Z: 1}, p)
	if npc == nil {
		arena.Leave(p, false)
		return
	}
	npc.SetSkipDefaultRespawn(true)
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	arena.Enter(npc)
	q.fights[p] = &corsairFight{arena: arena, npc: npc}
	if combat := npc.GetCombat(); combat != nil {
		combat.Attack(&p.Mobile)
	}
}

func (q *corsairCurse) clearFight(p *game.Player) {
	fight := q.fights[p]
	if fight == nil {
		return
	}
	delete(q.fights, p)
	q.api.RemoveNpc(fight.npc)
	if p.PrivateArea() == fight.arena {
		fight.arena.Leave(p, false)
	}
	fight.arena.Destroy()
}

func (q *corsairCurse) ithoiDying(event *plugins.NpcBeforeDeathEvent) {
	if event != nil && event.NPC != nil && event.NPC.ContentID() == ithoiFightNPCID {
		event.NPC.ForceChat("Awww!")
	}
}

// ithoiSpell wraps one standard spell as Ithoi casts it:
// his cast animation and projectile, strike damage capped
// at 6, and Curse's replaced effect (Defence drain only
// at full Defence).
type ithoiSpell struct {
	game.CombatSpell
	index      int
	projectile int
}

var ithoiSpellIDs = []int{1152, 1154, 1156, 1158, 1161}
var ithoiSpellProjectiles = []int{91, 94, 97, 100, 109}

func ithoiSpells() []*ithoiSpell {
	spells := make([]*ithoiSpell, 0, len(ithoiSpellIDs))
	for index, id := range ithoiSpellIDs {
		base := game.GetCombatSpell(id)
		if base == nil {
			continue
		}
		spells = append(spells, &ithoiSpell{
			CombatSpell: base, index: index,
			projectile: ithoiSpellProjectiles[index],
		})
	}
	return spells
}

func (s *ithoiSpell) MaximumHit() int {
	if s.index < 4 {
		if max := s.CombatSpell.MaximumHit(); max < 6 {
			return max
		}
		return 6
	}
	return s.CombatSpell.MaximumHit()
}

func (s *ithoiSpell) StartCast(caster, target *game.Mobile) {
	animation := 9144
	if s.index == 4 {
		animation = 11428
	}
	caster.PerformAnimation(animation, 0)
	// An NPC spell's usual flight (51 -> 46 + 10 a tile),
	// which the magic method times the hit to; a flat 90
	// crossed the hut at one speed.
	speed := game.ArrivalCycles(caster, target, game.LegacyMagicEndBase, 10)
	var source, victim game.ProjectileMobile
	if npc := caster.AsNPC(); npc != nil {
		source = npc
	} else if player := caster.AsPlayer(); player != nil {
		source = player
	}
	if player := target.AsPlayer(); player != nil {
		victim = player
	} else if npc := target.AsNPC(); npc != nil {
		victim = npc
	}
	if source != nil && victim != nil {
		game.CreateProjectile(source, victim, s.projectile, 51, speed, 43, 31).SendProjectile()
	}
}

func (s *ithoiSpell) FinishCast(attacker, target *game.Mobile, accurate bool, damage int) {
	if s.index < 4 {
		s.CombatSpell.FinishCast(attacker, target, accurate, damage)
		return
	}
	if !accurate {
		return
	}
	p := target.AsPlayer()
	if p == nil || p.Skills() == nil {
		return
	}
	skills := p.Skills()
	current := skills.CurrentLevel(game.SkillDefence)
	if current >= skills.MaxLevel(game.SkillDefence) {
		skills.SetCurrentLevelCombat(game.SkillDefence,
			max(0, current-current*5/100))
		skills.UpdateSkill(game.SkillDefence)
		p.SendMessage("You feel weakened.")
	}
}

// ithoiCombat is IthoiCombat: the magic method with a
// random wrapped spell and a taunt per cast, speed 5,
// Curse dealing no damage.
type ithoiCombat struct {
	game.CombatMethod
}

func newIthoiCombat() *ithoiCombat {
	return &ithoiCombat{CombatMethod: game.MagicMethod}
}

func (m *ithoiCombat) Start(attacker, target *game.Mobile) {
	if spells := ithoiSpells(); len(spells) > 0 {
		attacker.GetCombat().SetCastSpell(spells[rand.Intn(len(spells))])
	}
	taunts := []string{"Ye'll pay!", "Curse you!", "Curse 'em all!", "Arrr, land-lubber!"}
	if npc := attacker.AsNPC(); npc != nil {
		npc.ForceChat(taunts[rand.Intn(len(taunts))])
	}
	m.CombatMethod.Start(attacker, target)
}

func (m *ithoiCombat) AttackSpeed(attacker *game.Mobile) int { return 5 }

func (m *ithoiCombat) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := m.CombatMethod.Hits(attacker, target)
	if spell, ok := attacker.GetCombat().SelectedSpell().(*ithoiSpell); ok && spell.index == 4 {
		for _, hit := range hits {
			hit.SetTotalDamage(0)
		}
	}
	return hits
}

func (m *ithoiCombat) Finished(attacker, target *game.Mobile) {
	attacker.GetCombat().SetCastSpell(nil)
}

func (q *corsairCurse) useYusufBank(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !q.quest.IsComplete(p) {
		q.rt.startTranscript(p, yusufNPCID, "Yusuf",
			"before-completion-of-the-corsair-curse", nil)
		return true
	}
	game.BankOpen(p)
	return true
}

// ---- session lifecycle ----

func (q *corsairCurse) sendProgress(p *game.Player) {
	sender := corsairSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(corsairVarbitProgress, q.wireStage(p))
	sender.SendVarbit(corsairVarbitCabinboy, q.cabinboy(p))
	sender.SendVarbit(corsairVarbitCook, q.cook(p))
	sender.SendVarbit(corsairVarbitThief, q.thiefWire(p))
	sender.SendVarbit(corsairVarbitNavigator, q.navigator(p))
}

func (q *corsairCurse) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.rt.refreshQuestList(event.Player, false)
	q.sendProgress(event.Player)
}

func (q *corsairCurse) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.endScene(p)
	q.clearFight(p)
	q.removeDoll(p)
	if tasks := q.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(p)
	}
}

// ---- journal ----

func corsairCrewLine(progress, done int, text string) string {
	if progress >= done {
		return "<str>" + text + "</str>"
	}
	return text
}

func (q *corsairCurse) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= corsairStageComplete:
		return []string{
			"<str>Captain Tock asked me to help lift the curse on his crew.</str>",
			"<str>I looked into the crew's stories and found the curse was fake.</str>",
			"<str>Ithoi the Navigator had poisoned the crew to keep his place on</str>",
			"<str>the ship, and I dealt with him for Captain Tock.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= corsairStageKilled:
		return []string{
			"<str>Ithoi had poisoned the crew and faked the curse.</str>",
			"<str>I killed Ithoi as Captain Tock asked.</str>",
			"",
			"I should tell <col=800000>Captain Tock</col> what has happened.",
		}
	case stage >= corsairStageKillOrder:
		return []string{
			"<str>I proved Ithoi's curse was fake.</str>",
			"Captain Tock has asked me to kill <col=800000>Ithoi the Navigator</col>.",
		}
	case stage >= corsairStageProved:
		return []string{
			"<str>Ithoi confessed that he poisoned the crew and faked the curse.</str>",
			"<str>I lit the driftwood under his hut and he ran out to put it out,</str>",
			"<str>proving he was never sick.</str>",
			"",
			"I should tell <col=800000>Captain Tock</col>.",
		}
	case stage >= corsairStageConfessed:
		return []string{
			"<str>Ithoi admitted poisoning the crew to save his place on the ship.</str>",
			"",
			"He will not get up on his own, so I need to prove he is faking his illness.",
		}
	case stage >= corsairStageFiringKnown:
		return []string{
			"<str>Captain Tock says the crew fell ill after dinner, but Ithoi, who</str>",
			"<str>did not eat it, felt ill too.</str>",
			"",
			"<str>Gnocci says Ithoi cooked that meal, and Arsen says the Captain</str>",
			"<str>may dismiss Ithoi now the Corsairs no longer need a navigator.</str>",
			"",
			"I should confront <col=800000>Ithoi the Navigator</col>.",
		}
	case stage >= corsairStageTraitorKnown:
		return []string{
			"<str>None of the crew's own theories could have caused the curse.</str>",
			"",
			"<str>Captain Tock says the crew fell ill after dinner, but Ithoi, who</str>",
			"<str>did not eat it, felt ill too.</str>",
			"",
			"I should ask the crew about <col=800000>that meal</col>.",
		}
	case stage >= corsairStageInvestigating:
		return []string{
			"<str>Captain Tock asked me to help lift the curse on his crew.</str>",
			"<str>Ithoi the Navigator says the crew really are cursed.</str>",
			"",
			"I should investigate the crew's stories:",
			corsairCrewLine(q.thief(p), thiefTold, "Arsen's relic was only a tooth-pick."),
			corsairCrewLine(q.cabinboy(p), cabinboyTold, "The mermaid Colin saw was an ogre."),
			corsairCrewLine(q.cook(p), cookTold, "The possessed doll was clockwork."),
		}
	case stage >= corsairStageArrived:
		return []string{
			"<str>Captain Tock asked me to help lift the curse on his crew.</str>",
			"<str>We sailed to Corsair Cove.</str>",
			"",
			"I should speak to <col=800000>Ithoi the Navigator</col>, whose hut is",
			"on the beach to the south-west, before the other crew members.",
		}
	case stage >= corsairStageStarted:
		return []string{
			"Captain Tock asked me to help lift the curse on his crew.",
			"",
			"His ship is moored at the west end of <col=800000>Rimmington</col>.",
			"I should meet him on board and sail to <col=800000>Corsair Cove</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Captain Tock</col>",
		"at the crossroads north of <col=800000>Port Sarim</col>.",
	}
}

func registerCorsairCurse(rt *runtime, api *plugins.Api) *corsairCurse {
	q := &corsairCurse{
		rt: rt, api: api,
		scenes: make(map[*game.Player]*corsairScene),
		fights: make(map[*game.Player]*corsairFight),
		dolls:  make(map[*game.Player]*game.NPC),
	}
	rt.corsair = q
	api.PersistAttribute(corsairProofAttr, false)
	api.PersistAttribute(corsairThiefStoryAttr, false)
	api.PersistAttribute(corsairThiefReportAttr, false)
	api.PersistAttribute(corsairDepartedAttr, false)
	api.PersistAttribute(corsairCabinboyAttr, 0)
	api.PersistAttribute(corsairCookAttr)
	api.PersistAttribute(corsairThiefAttr)
	api.PersistAttribute(corsairNavigatorAttr)
	api.PersistAttribute(corsairTraitorAttr)
	jingle := corsairJingle
	q.quest = rt.registerQuest(api, QuestDef{
		Key:                "the_corsair_curse",
		Name:               "The Corsair Curse",
		VarpID:             corsairVarp,
		HasVarp:            true,
		VarbitID:           corsairVarbitProgress,
		HasVarbit:          true,
		VarbitValue:        func(stage int, p *game.Player) int { return q.wireStage(p) },
		StartedValue:       intPtr(corsairStageStarted),
		CompletionValue:    intPtr(corsairStageComplete),
		QuestPoints:        2,
		CompletionJingleID: &jingle,
		OtherRewards: []string{
			"Access to Yusuf's bank in the Corsair Cove",
			"The ability to dock your boat at the Corsair Cove Port",
		},
		BuildJournal: q.journal,
	})

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", q.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:line", q.renderLine)
	api.OnCustomEvent("npc-dialogue:menu", q.menuWarning)
	api.OnCustomEvent("npc-dialogue:choice", q.handleDialogueChoice)
	api.OnNpcInteraction("Captain Tock", map[string]plugins.NpcInteractionHandler{
		"Travel": q.handleTravel,
	})
	api.OnNpcInteraction("Cabin Boy Colin", map[string]plugins.NpcInteractionHandler{
		"Travel": q.handleTravel,
	})
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnItemOnObject(q.handleItemOnObject, nil)
	api.OnCanUseItem(q.claimDig)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnNpcBeforeDeath(q.ithoiDying)
	api.RegisterNpcCombatMethodProvider([]int{ithoiFightNPCID},
		func(npc *game.NPC) any { return newIthoiCombat() }, false)
	hut := game.NewArea("IthoiHut", []game.Boundary{
		game.NewBoundary(2525, 2534, 2834, 2843, 1),
	})
	hut.ProcessHook = q.processHut
	api.RegisterArea(hut)
	api.OnNpcInteraction("Yusuf", map[string]plugins.NpcInteractionHandler{
		"Bank": q.useYusufBank,
	})
	api.OnCustomEvent("ladders:climb", q.claimClimb)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	return q
}
