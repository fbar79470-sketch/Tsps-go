package quests

import (
	"regexp"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Children of the Sun (ChildrenOfTheSun.Quest.js, 1,210
// lines, members). Alina and Noah invite the player to
// the Varlamorian delegation's arrival in Varrock Square;
// a suspicious guard is tailed to a bandit house, the
// plot overheard, the four disguised bandits marked for
// Sergeant Tobyn, and Prince Itzla Arkan interrogates a
// prisoner on the palace roof. Words come from the
// "Children of the Sun" transcript page.
//
// Stages (varbit 9632 "vmq1", varp 4075 bits 0-6; the
// even live checkpoints): 2 accepted, 4 delegation
// arrives, 6 tailing, 8 guard entered the house, 10
// report to Tobyn, 12 marking, 14 all four marked, 16
// escorted to the roof, 18 in the cell, 20 left the cell,
// 22 Itzla departs, 24 complete. Completion sets varbit
// 9645 to 2 and varbit 9652 ("vmq2_first_travel") to 1
// when unset; varbit 9646 marks meeting Alina. The ten
// guard varbits 9633-9644 hold 0 unmarked / 2 marked;
// the first four posts are the disguised bandits.
//
// Rewards: 1 Quest point and access to Varlamore. No XP,
// no item.
//
// Gaps (upstream's own, kept): the tail is a walk along
// the captured route with pauses, no line-of-sight or
// facing spotting check (only within-one-tile spotted and
// more-than-14-tiles-behind too far); multi-speaker
// cutscene lines share the speaking NPC's chathead; no
// post-quest Alina/Noah variant exists, so a completed
// player replays the intro with the start hook guarded;
// all Varrock quest NPCs are per-player owner-only spawns.
// Go-side gap: the tail route BFS reads tile clipping
// through the runtime seam only (no edge canMove check),
// so a corner the live route rounds may route a tile
// differently; the delegation walk uses the movement
// queue's pathfinding in place of PathFinder.

const (
	cotsPage      = "Children of the Sun"
	cotsStartHook = "quest:children-of-the-sun:start"

	cotsVarp                = 4075
	cotsVarbitStage         = 9632
	cotsVarbitCompleteType  = 9645
	cotsVarbitFirstTravel   = 9652
	cotsVarbitMetAlina      = 9646
	cotsGuardMarkedValue    = 2
	cotsCorrectGuardCount   = 4
	cotsTailFailDistance    = 14
	cotsTailSpottedDistance = 1

	cotsStageStarted    = 2
	cotsStageDelegation = 4
	cotsStageTailing    = 6
	cotsStageTailed     = 8
	cotsStageReport     = 10
	cotsStageMarking    = 12
	cotsStageMarked     = 14
	cotsStageRoof       = 16
	cotsStageCell       = 18
	cotsStageLeftCell   = 20
	cotsStageItzlaLeft  = 22
	cotsStageComplete   = 24

	cotsMetAlinaAttr = "quest.children_of_the_sun.met-alina"
	cotsGuardsAttr   = "quest.children_of_the_sun.guards"
	cotsTailFailAttr = "quest.children_of_the_sun.tail-fail"
	cotsSchemaAttr   = "children-of-the-sun:schema"
	cotsSchemaVer    = 2
	cotsTailSpotted  = 1
	cotsTailFar      = 2

	cotsAlinaNPC   = 12644
	cotsNoahNPC    = 12646
	cotsTobynNPC   = 12648
	cotsItzlaNPC   = 12650
	cotsBagGuard   = 12661 // primary; 12662 is the visible sibling
	cotsCellTobyn  = 12649
	cotsCellItzla  = 12651
	cotsCellBandit = 12667

	cotsBanditDoorObject = 50048 // at (3259,3400)
	cotsCellCutaway      = 44066
	cotsCellWall         = 23818
	cotsCellGate         = 50053
)

var (
	cotsGuardVarbits = []int{9633, 9634, 9635, 9636, 9637, 9640, 9641, 9642, 9643, 9644}
	cotsAlinaIDs     = map[int]bool{12644: true, 12645: true}
	cotsNoahIDs      = map[int]bool{12646: true, 12647: true}
	cotsTobynIDs     = map[int]bool{12648: true, 12649: true}
	cotsItzlaIDs     = map[int]bool{12650: true, 12651: true}
	// Guard 1..10 Mark/Unmark ids (12668..12697 step 3).
	cotsGuardUnmarked = []int{12668, 12671, 12674, 12677, 12680, 12683, 12686, 12689, 12692, 12695}
	cotsGuardMarked   = []int{12669, 12672, 12675, 12678, 12681, 12684, 12687, 12690, 12693, 12696}

	cotsBanditDoorTile = game.Location{X: 3259, Y: 3400, Z: 0}
	cotsRoofLanding    = game.Location{X: 3203, Y: 3474, Z: 2}
	cotsTobynRoofTile  = game.Location{X: 3202, Y: 3473, Z: 2}
	cotsItzlaRoofTile  = game.Location{X: 3204, Y: 3473, Z: 2}
	cotsAlinaTile      = game.Location{X: 3225, Y: 3426, Z: 0}
	cotsNoahTile       = game.Location{X: 3228, Y: 3427, Z: 0}
	cotsTobynTile      = game.Location{X: 3211, Y: 3437, Z: 0}
	cotsCellPlayerTile = game.Location{X: 3204, Y: 3473, Z: 2}
	cotsLegacyCellExit = game.Location{X: 10172, Y: 3399, Z: 2}
)

type cotsGuardPost struct {
	x, y, face, wander int
}

// Posts 1-4 are the disguised bandits, 5-10 real guards.
var cotsGuardPosts = []cotsGuardPost{
	{3208, 3422, 4, 2}, {3221, 3430, 7, 2}, {3245, 3429, 0, 2},
	{3237, 3427, 6, 0}, {3227, 3424, 6, 3}, {3218, 3424, 6, 3},
	{3230, 3430, 4, 3}, {3206, 3431, 4, 3}, {3239, 3433, 3, 3},
	{3218, 3433, 3, 3},
}

type cotsWaypoint struct {
	x, y  int
	pause int
	face  *[2]int
}

func cotsFace(x, y int) *[2]int { return &[2]int{x, y} }

// The suspicious guard's captured route, with its stops.
var cotsTailWaypoints = []cotsWaypoint{
	{x: 3228, y: 3430}, {x: 3236, y: 3430}, {x: 3237, y: 3429},
	{x: 3239, y: 3429, pause: 8, face: cotsFace(3237, 3429)},
	{x: 3241, y: 3429}, {x: 3242, y: 3428}, {x: 3242, y: 3424},
	{x: 3243, y: 3423},
	{x: 3243, y: 3412, pause: 8, face: cotsFace(3243, 3414)},
	{x: 3243, y: 3410}, {x: 3242, y: 3409}, {x: 3242, y: 3402},
	{x: 3241, y: 3401},
	{x: 3239, y: 3401, pause: 8, face: cotsFace(3241, 3401)},
	{x: 3237, y: 3401}, {x: 3235, y: 3399}, {x: 3235, y: 3390},
	{x: 3236, y: 3389},
	{x: 3243, y: 3389, pause: 8, face: cotsFace(3241, 3389)},
	{x: 3248, y: 3389}, {x: 3249, y: 3390}, {x: 3249, y: 3396},
	{x: 3250, y: 3397},
	{x: 3253, y: 3397, pause: 8, face: cotsFace(3251, 3397)},
	{x: 3255, y: 3397}, {x: 3258, y: 3400},
	{x: 3259, y: 3400, pause: 2, face: cotsFace(3269, 3400)},
}

type cotsSpawn struct {
	key string
	id  int
	loc game.Location
}

// The delegation walks west into the square; from is the
// captured first tile, to where it stops in formation.
var cotsDelegation = []struct {
	key      string
	id       int
	from, to game.Location
}{
	{"delegation-itzla", 12651, game.Location{X: 3233, Y: 3430}, game.Location{X: 3219, Y: 3430}},
	{"delegation-servius", 12652, game.Location{X: 3233, Y: 3429}, game.Location{X: 3219, Y: 3429}},
	{"delegation-furia", 12653, game.Location{X: 3234, Y: 3430}, game.Location{X: 3220, Y: 3430}},
	{"delegation-ennius", 12654, game.Location{X: 3234, Y: 3429}, game.Location{X: 3220, Y: 3429}},
	{"delegation-knight-1", 12655, game.Location{X: 3232, Y: 3430}, game.Location{X: 3219, Y: 3431}},
	{"delegation-knight-2", 12656, game.Location{X: 3232, Y: 3429}, game.Location{X: 3219, Y: 3428}},
	{"delegation-knight-3", 12657, game.Location{X: 3234, Y: 3430}, game.Location{X: 3220, Y: 3431}},
	{"delegation-knight-4", 12658, game.Location{X: 3234, Y: 3429}, game.Location{X: 3220, Y: 3428}},
	{"delegation-knight-5", 12659, game.Location{X: 3236, Y: 3430}, game.Location{X: 3221, Y: 3430}},
	{"delegation-knight-6", 12660, game.Location{X: 3236, Y: 3429}, game.Location{X: 3221, Y: 3429}},
}

// The bandits waiting inside the house while the player
// listens outside its window.
var cotsEavesdropSpawns = []cotsSpawn{
	{"eavesdrop-guard", 12662, game.Location{X: 3260, Y: 3400}},
	{"eavesdrop-bandit-1", 12663, game.Location{X: 3261, Y: 3398}},
	{"eavesdrop-bandit-2", 12664, game.Location{X: 3263, Y: 3399}},
	{"eavesdrop-bandit-3", 12665, game.Location{X: 3263, Y: 3401}},
	{"eavesdrop-bandit-4", 12666, game.Location{X: 3261, Y: 3402}},
}

var cotsEavesdropPlayerTile = game.Location{X: 3259, Y: 3398, Z: 0}

// Captured cell scenery: [id, x, y, type, rotation] on
// the palace roof (z 2).
var cotsCellScenery = [][5]int{
	{cotsCellCutaway, 3207, 3471, 0, 0},
	{cotsCellCutaway, 3207, 3470, 1, 0},
	{cotsCellCutaway, 3206, 3470, 9, 0},
	{cotsCellCutaway, 3206, 3469, 1, 0},
	{cotsCellCutaway, 3205, 3469, 9, 0},
	{cotsCellGate, 3205, 3471, 0, 1},
	{cotsCellWall, 3205, 3468, 0, 1},
}

// Condition step ids on the quest page.
const (
	cotsCondSpotted      = "4VoF4Q"
	cotsCondTooFar       = "NvaK4l"
	cotsCondFourMarked   = "BYupI1"
	cotsCondIncorrect    = "sIdt4l"
	cotsCondCorrect      = "5o6brO"
	cotsCondBeforeVarl   = "-Jy7tc"
	cotsCondAfterVarl    = "bGkS46"
	cotsStepDelegation   = "wltzqo"
	cotsStepBagGuardOut  = "-vBZ7r"
	cotsStepGuardPasses  = "P8ojsR"
	cotsStepTailBegin    = "I40DOA"
	cotsStepTailRestart  = "r2Pt3E"
	cotsStepEavesBegin   = "V-D092"
	cotsStepEavesEnd     = "HrKPFI"
	cotsStepEscort       = "PiLgte"
	cotsStepEnterCell    = "D5boc3"
	cotsStepLeaveCell    = "4aa1xN"
	cotsStepItzlaDeparts = "VS01WH"
	cotsStepComplete     = "9QLQQG"
	cotsStepInterrogate  = "D6DBki"
)

var (
	cotsF2PConditions     = map[string]bool{"i6hlqM": true, "uSwN8S": true}
	cotsMembersConditions = map[string]bool{"qtA270": true, "YlcV3Z": true}
)

// Captured camera tracks: [offset, move, look]; a nil
// move resets the camera.
type cotsCameraShot struct {
	ticks      int
	move, look *[3]int
}

func cotsCam(x, y, h int) *[3]int { return &[3]int{x, y, h} }

var (
	cotsCameraDelegation = []cotsCameraShot{
		{3, cotsCam(3213, 3433, 460), cotsCam(3225, 3427, 260)},
		{24, cotsCam(3216, 3434, 390), cotsCam(3211, 3438, 190)},
		{38, cotsCam(3223, 3434, 390), cotsCam(3225, 3425, 190)},
		{46, nil, nil},
	}
	cotsCameraEavesdrop = []cotsCameraShot{
		{1, cotsCam(3252, 3396, 490), cotsCam(3260, 3400, 290)},
		{8, cotsCam(3263, 3395, 340), cotsCam(3260, 3403, 300)},
		{16, cotsCam(3252, 3396, 490), cotsCam(3260, 3400, 290)},
		{19, nil, nil},
	}
	cotsCameraCell = []cotsCameraShot{
		{1, cotsCam(3207, 3471, 311), cotsCam(3197, 3469, 300)},
		{34, nil, nil},
	}
)

const (
	cotsVMeet           = "delegation-talking-to-noah-or-alina"
	cotsVBeforeStart    = "delegation-subsequent-dialogues-before-starting-the-quest"
	cotsVStarted        = "delegation-subsequent-dialogues-after-starting-the-quest"
	cotsVTailRestart    = "investigation-talking-to-noah-or-alina-after-starting-to-tail-the-guard"
	cotsVTobynMoveAlong = "investigation-talking-to-sergeant-tobyn-after-starting-to-tail-the-guard"
	cotsVTobynReport    = "investigation-talking-to-sergeant-tobyn"
	cotsVTobynRemind    = "investigation-talking-to-sergeant-tobyn-talking-to-sergeant-tobyn-again"
	cotsVTobynMarked    = "investigation-talking-to-sergeant-tobyn-after-marking-the-imposters"
	cotsVTobynTurnedIn  = "investigation-talking-to-sergeant-tobyn-after-turning-in-the-guards"
	cotsVMark           = "investigation-marking-a-guard"
	cotsVUnmark         = "investigation-unmarking-a-guard"
	cotsVTailFailed     = "investigation-tailing-the-guard"
	cotsVEavesdrop      = "investigation-successfully-following-the-guard"
	cotsVInterrogation  = "interrogation-talking-to-the-prince-or-sergeant"
	cotsVDoneTobyn      = "interrogation-talking-again-after-itzla-departs"
	cotsVDoneItzla      = "interrogation-talking-again-after-finishing-the-interrogation"
)

type cotsSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendCameraReset()
	SendObject(id, x, y, z, typ, face int)
}

func cotsSenderOf(p *game.Player) cotsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(cotsSender)
	return sender
}

type cotsTail struct {
	npc        *game.NPC
	route      []cotsWaypoint
	index      int
	pauseTicks int
	grace      int
	stuck      int
	lastX      int
	lastY      int
}

type childrenOfTheSun struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	tracked        map[*game.Player]map[string]*game.NPC
	roster         map[*game.Player]map[int]*game.NPC
	tail           map[*game.Player]*cotsTail
	doorGuards     map[*game.Player]*game.NPC
	markRejections map[*game.Player]*bool
	cellScenery    map[*game.Player]map[string]plugins.GameObject

	tailRoute      []cotsWaypoint
	tailRouteBuilt bool
}

// ---- state helpers ----

func (c *childrenOfTheSun) metAlina(p *game.Player) bool {
	return p81Flag(p, cotsMetAlinaAttr)
}

func (c *childrenOfTheSun) setMetAlina(p *game.Player) {
	p.SetAttribute(cotsMetAlinaAttr, true)
	if sender := cotsSenderOf(p); sender != nil {
		sender.SendVarbit(cotsVarbitMetAlina, 1)
	}
}

func (c *childrenOfTheSun) guardsMask(p *game.Player) int {
	return p81Attr(p, cotsGuardsAttr)
}

func (c *childrenOfTheSun) guardMarked(p *game.Player, index int) bool {
	return c.guardsMask(p)&(1<<index) != 0
}

func (c *childrenOfTheSun) setGuardMarked(p *game.Player, index int, marked bool) {
	mask := c.guardsMask(p)
	if marked {
		mask |= 1 << index
	} else {
		mask &^= 1 << index
	}
	p.SetAttribute(cotsGuardsAttr, mask)
	value := 0
	if marked {
		value = cotsGuardMarkedValue
	}
	if sender := cotsSenderOf(p); sender != nil {
		sender.SendVarbit(cotsGuardVarbits[index], value)
	}
}

func (c *childrenOfTheSun) markedCount(p *game.Player) int {
	count := 0
	for i := range cotsGuardPosts {
		if c.guardMarked(p, i) {
			count++
		}
	}
	return count
}

func (c *childrenOfTheSun) correctMarked(p *game.Player) int {
	count := 0
	for i := 0; i < cotsCorrectGuardCount; i++ {
		if c.guardMarked(p, i) {
			count++
		}
	}
	return count
}

func (c *childrenOfTheSun) anyWrongMarked(p *game.Player) bool {
	for i := cotsCorrectGuardCount; i < len(cotsGuardPosts); i++ {
		if c.guardMarked(p, i) {
			return true
		}
	}
	return false
}

func (c *childrenOfTheSun) tailFailReason(p *game.Player) int {
	return p81Attr(p, cotsTailFailAttr)
}

func (c *childrenOfTheSun) playTranscript(p *game.Player, npcID int, variant string) {
	c.rt.startTranscript(p, npcID, cotsPage, variant, nil)
}

func (c *childrenOfTheSun) playCamera(p *game.Player, shots []cotsCameraShot) {
	c.scenes.Cancel(p)
	for _, shot := range shots {
		shot := shot
		c.scenes.Later(p, shot.ticks, func() {
			if !p.IsRegistered() {
				return
			}
			if shot.move == nil {
				if sender := cotsSenderOf(p); sender != nil {
					sender.SendCameraReset()
				}
				return
			}
			c.scenes.Camera(p,
				CameraTile{X: shot.move[0], Y: shot.move[1], Height: shot.move[2]},
				CameraTile{X: shot.look[0], Y: shot.look[1], Height: shot.look[2]},
				DefaultCameraRates)
		})
	}
}

func (c *childrenOfTheSun) resetCamera(p *game.Player) {
	c.scenes.Cancel(p)
	if sender := cotsSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

// later schedules fn after ticks on an unshared key, so
// camera-track cancellation never drops it.
func (c *childrenOfTheSun) later(p *game.Player, ticks int, fn func()) {
	c.rt.p81Later(&struct{}{}, ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

// ---- NPC spawns ----

func (c *childrenOfTheSun) spawnOwner(p *game.Player, id int, loc game.Location, face, wander int) *game.NPC {
	npc := c.api.SpawnNpc(id, loc, p)
	if npc == nil {
		return nil
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(wander)
	}
	if face >= 0 {
		npc.SetFace(game.Direction(face))
	}
	return npc
}

func (c *childrenOfTheSun) spawnTracked(p *game.Player, key string, id int, loc game.Location, face, wander int) *game.NPC {
	tracked := c.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		c.tracked[p] = tracked
	}
	if npc := tracked[key]; npc != nil {
		return npc
	}
	npc := c.spawnOwner(p, id, loc, face, wander)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (c *childrenOfTheSun) removeTracked(p *game.Player, key string) {
	tracked := c.tracked[p]
	if tracked == nil {
		return
	}
	if npc := tracked[key]; npc != nil {
		c.api.RemoveNpc(npc)
		delete(tracked, key)
	}
}

func (c *childrenOfTheSun) ensureGroundNpcs(p *game.Player) {
	c.spawnTracked(p, "alina", cotsAlinaNPC, cotsAlinaTile, -1, 0)
	c.spawnTracked(p, "noah", cotsNoahNPC, cotsNoahTile, -1, 0)
	c.spawnTracked(p, "tobyn", cotsTobynNPC, cotsTobynTile, -1, 0)
}

func (c *childrenOfTheSun) ensureRoofNpcs(p *game.Player) {
	c.spawnTracked(p, "tobyn-roof", cotsTobynNPC, cotsTobynRoofTile, -1, 0)
	c.spawnTracked(p, "itzla", cotsItzlaNPC, cotsItzlaRoofTile, -1, 0)
}

func (c *childrenOfTheSun) guardNpcID(p *game.Player, index int) int {
	if c.guardMarked(p, index) {
		return cotsGuardMarked[index]
	}
	return cotsGuardUnmarked[index]
}

func (c *childrenOfTheSun) syncGuardNpc(p *game.Player, index int) {
	roster := c.roster[p]
	if roster == nil {
		roster = map[int]*game.NPC{}
		c.roster[p] = roster
	}
	if previous := roster[index]; previous != nil {
		c.api.RemoveNpc(previous)
	}
	post := cotsGuardPosts[index]
	npc := c.spawnOwner(p, c.guardNpcID(p, index),
		game.Location{X: post.x, Y: post.y, Z: 0}, post.face, post.wander)
	if npc != nil {
		roster[index] = npc
	}
}

func (c *childrenOfTheSun) ensureGuards(p *game.Player) {
	for i := range cotsGuardPosts {
		if c.roster[p] == nil || c.roster[p][i] == nil {
			c.syncGuardNpc(p, i)
		}
	}
}

func (c *childrenOfTheSun) removeGuards(p *game.Player) {
	for _, npc := range c.roster[p] {
		c.api.RemoveNpc(npc)
	}
	delete(c.roster, p)
}

func (c *childrenOfTheSun) syncGuardVarbits(p *game.Player) {
	sender := cotsSenderOf(p)
	if sender == nil {
		return
	}
	for i, varbit := range cotsGuardVarbits {
		value := 0
		if c.guardMarked(p, i) {
			value = cotsGuardMarkedValue
		}
		sender.SendVarbit(varbit, value)
	}
	if c.metAlina(p) {
		sender.SendVarbit(cotsVarbitMetAlina, 1)
	}
	if c.quest.IsComplete(p) {
		sender.SendVarbit(cotsVarbitCompleteType, 2)
		// 0 is "not set"; the first trip writes 2+ later.
		if sender.GetVarbit(cotsVarbitFirstTravel) == 0 {
			sender.SendVarbit(cotsVarbitFirstTravel, 1)
		}
	}
}

// ---- cell scenery ----

func (c *childrenOfTheSun) removeCellScene(p *game.Player) {
	c.removeTracked(p, "cell-bandit")
	c.removeTracked(p, "cell-tobyn")
	c.removeTracked(p, "cell-itzla")
	objects := c.cellScenery[p]
	delete(c.cellScenery, p)
	manager := c.api.GetObjectManager()
	if manager == nil {
		return
	}
	sender := cotsSenderOf(p)
	for _, object := range objects {
		manager.Deregister(object, true)
		// Restore the map original the scenery replaced.
		if sender == nil {
			continue
		}
		for _, original := range manager.MapObjectsAt(object.Location()) {
			if original.Type() == object.Type() && original.ID() != object.ID() {
				loc := original.Location()
				sender.SendObject(original.ID(), loc.X, loc.Y, loc.Z,
					original.Type(), original.Face())
				break
			}
		}
	}
}

func (c *childrenOfTheSun) setCellScenery(p *game.Player, objects map[string]plugins.GameObject, placement [5]int) {
	manager := c.api.GetObjectManager()
	if manager == nil {
		return
	}
	id, x, y, typ, rotation := placement[0], placement[1], placement[2], placement[3], placement[4]
	loc := game.Location{X: x, Y: y, Z: 2}
	for _, original := range manager.MapObjectsAt(loc) {
		if original.Type() == typ && original.ID() == id && original.Face() == rotation {
			return
		}
	}
	object := game.NewGameObject(id, loc, typ, rotation, nil).SetOwner(p)
	manager.Register(object, true)
	objects[itoa(x)+","+itoa(y)+","+itoa(typ)] = object
}

func (c *childrenOfTheSun) recoverCellScene(p *game.Player) {
	c.resetCamera(p)
	c.removeCellScene(p)
	p81Move(p, cotsRoofLanding)
	c.ensureRoofNpcs(p)
}

func (c *childrenOfTheSun) handleInterfaceClosed(event *game.InterfaceClosedEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	objects := c.cellScenery[p]
	if c.quest.GetStage(p) != cotsStageCell || objects == nil {
		return
	}
	// Normal line transitions immediately open their next
	// chatbox; a cancelled scene does not.
	c.later(p, 1, func() {
		if c.quest.GetStage(p) == cotsStageCell &&
			len(c.cellScenery[p]) == len(objects) && !c.scenes.ChatOpen(p) {
			c.recoverCellScene(p)
		}
	})
}

// ---- delegation / eavesdrop / cell ----

func (c *childrenOfTheSun) removeDelegation(p *game.Player) {
	for _, spawn := range cotsDelegation {
		c.removeTracked(p, spawn.key)
	}
}

// ensureDelegation: on login after the scene the
// delegation is already in formation; arriving is only
// set by the scene step.
func (c *childrenOfTheSun) ensureDelegation(p *game.Player, arriving bool) {
	for _, spawn := range cotsDelegation {
		at := spawn.to
		if arriving {
			at = spawn.from
		}
		npc := c.spawnTracked(p, spawn.key, spawn.id, at, 3, 0)
		if npc == nil {
			continue
		}
		npc.SetScriptedMovement(true)
		if arriving {
			if queue := npc.MovementQueue(); queue != nil {
				queue.WalkToTile(spawn.to, nil, nil, false, 0)
			}
		}
	}
}

func (c *childrenOfTheSun) removeEavesdropScene(p *game.Player) {
	for _, spawn := range cotsEavesdropSpawns {
		c.removeTracked(p, spawn.key)
	}
}

func (c *childrenOfTheSun) enterEavesdropScene(p *game.Player) {
	for _, spawn := range cotsEavesdropSpawns {
		c.spawnTracked(p, spawn.key, spawn.id, spawn.loc, -1, 0)
	}
	p81Move(p, cotsEavesdropPlayerTile)
}

func (c *childrenOfTheSun) enterCellScene(p *game.Player) {
	c.removeTracked(p, "tobyn-roof")
	c.removeTracked(p, "itzla")
	c.removeCellScene(p)
	objects := map[string]plugins.GameObject{}
	c.cellScenery[p] = objects
	for _, placement := range cotsCellScenery {
		c.setCellScenery(p, objects, placement)
	}
	c.later(p, 3, func() {
		if len(c.cellScenery[p]) == 0 {
			return
		}
		c.setCellScenery(p, objects, [5]int{cotsCellCutaway, 3205, 3471, 0, 1})
		c.setCellScenery(p, objects, [5]int{cotsCellGate, 3205, 3472, 0, 2})
	})
	c.spawnTracked(p, "cell-bandit", cotsCellBandit,
		game.Location{X: 3201, Y: 3470, Z: 2}, -1, 0)
	c.spawnTracked(p, "cell-tobyn", cotsCellTobyn,
		game.Location{X: 3203, Y: 3473, Z: 2}, -1, 0)
	itzla := c.spawnTracked(p, "cell-itzla", cotsCellItzla,
		game.Location{X: 3205, Y: 3473, Z: 2}, -1, 0)
	p81Move(p, cotsCellPlayerTile)
	if itzla != nil {
		c.later(p, 1, func() { p81MoveNPC(itzla, game.Location{X: 3205, Y: 3471, Z: 2}) })
		c.later(p, 2, func() {
			p81MoveNPC(itzla, game.Location{X: 3204, Y: 3470, Z: 2})
			itzla.SetFace(game.DirWest)
		})
	}
}

func (c *childrenOfTheSun) leaveCellScene(p *game.Player) {
	c.resetCamera(p)
	c.removeCellScene(p)
	p81Move(p, cotsRoofLanding)
	c.ensureRoofNpcs(p)
}

func (c *childrenOfTheSun) ensureQuestNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	c.ensureGroundNpcs(p)
	stage := c.quest.GetStage(p)
	if stage >= cotsStageDelegation && stage < cotsStageTailing {
		c.ensureDelegation(p, false)
	} else {
		c.removeDelegation(p)
	}
	if stage >= cotsStageMarking && stage < cotsStageRoof {
		c.ensureGuards(p)
	}
	if stage == cotsStageCell {
		c.recoverCellScene(p)
		return
	}
	if stage >= cotsStageRoof && !c.quest.IsComplete(p) {
		c.ensureRoofNpcs(p)
		if stage >= cotsStageItzlaLeft {
			c.removeTracked(p, "itzla")
		}
	}
	if stage == cotsStageTailing {
		c.startTail(p)
	}
}

// ---- tailing ----

func (c *childrenOfTheSun) removeTailGuard(p *game.Player) {
	if session := c.tail[p]; session != nil && session.npc != nil {
		c.api.RemoveNpc(session.npc)
	}
	delete(c.tail, p)
}

func (c *childrenOfTheSun) removeDoorGuard(p *game.Player) {
	if npc := c.doorGuards[p]; npc != nil {
		c.api.RemoveNpc(npc)
	}
	delete(c.doorGuards, p)
}

func (c *childrenOfTheSun) walkableTailTile(x, y int) bool {
	if c.rt.clipping == nil {
		return true
	}
	return c.rt.clipping(x, y, 0)&game.BlockedMask == 0
}

// tailSegment is the adjacent route between captured
// corners on the real map, diagonals included (BFS).
func (c *childrenOfTheSun) tailSegment(from, to cotsWaypoint) []cotsWaypoint {
	type tile struct{ x, y int }
	start := tile{from.x, from.y}
	goal := tile{to.x, to.y}
	parent := map[tile]*tile{start: nil}
	queue := []tile{start}
	for i := 0; i < len(queue); i++ {
		current := queue[i]
		if current == goal {
			break
		}
		for _, delta := range [][2]int{
			{1, 0}, {-1, 0}, {0, 1}, {0, -1},
			{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
		} {
			next := tile{current.x + delta[0], current.y + delta[1]}
			if _, seen := parent[next]; seen {
				continue
			}
			if absInt(next.x-from.x) > 30 || absInt(next.y-from.y) > 30 {
				continue
			}
			if !c.walkableTailTile(next.x, next.y) {
				continue
			}
			previous := current
			parent[next] = &previous
			queue = append(queue, next)
		}
	}
	if _, ok := parent[goal]; !ok {
		return nil
	}
	var path []cotsWaypoint
	for at := goal; at != start; {
		path = append([]cotsWaypoint{{x: at.x, y: at.y}}, path...)
		at = *parent[at]
	}
	return path
}

func (c *childrenOfTheSun) buildTailRoute() []cotsWaypoint {
	if c.tailRouteBuilt {
		return c.tailRoute
	}
	c.tailRouteBuilt = true
	var route []cotsWaypoint
	for i := 1; i < len(cotsTailWaypoints); i++ {
		segment := c.tailSegment(cotsTailWaypoints[i-1], cotsTailWaypoints[i])
		if segment == nil {
			c.tailRoute = nil
			return nil
		}
		if len(segment) > 0 {
			segment[len(segment)-1].pause = cotsTailWaypoints[i].pause
			segment[len(segment)-1].face = cotsTailWaypoints[i].face
		}
		route = append(route, segment...)
	}
	c.tailRoute = route
	return route
}

func (c *childrenOfTheSun) startTail(p *game.Player) {
	c.removeTailGuard(p)
	c.removeDoorGuard(p)
	start := cotsTailWaypoints[0]
	npc := c.spawnOwner(p, cotsBagGuard,
		game.Location{X: start.x, Y: start.y, Z: 0}, -1, 0)
	p.SetAttribute(cotsTailFailAttr, 0)
	if npc == nil {
		return
	}
	npc.SetScriptedMovement(true)
	route := c.buildTailRoute()
	if route == nil {
		route = append([]cotsWaypoint(nil), cotsTailWaypoints[1:]...)
	}
	c.tail[p] = &cotsTail{
		npc: npc, route: route, grace: 2, lastX: start.x, lastY: start.y,
	}
	c.quest.SetStage(p, cotsStageTailing)
}

func (c *childrenOfTheSun) failTail(p *game.Player, reason int) {
	session := c.tail[p]
	if session == nil {
		return
	}
	delete(c.tail, p)
	if session.npc != nil {
		c.api.RemoveNpc(session.npc)
	}
	p.SetAttribute(cotsTailFailAttr, reason)
	c.quest.SetStage(p, cotsStageStarted)
	c.playTranscript(p, cotsBagGuard, cotsVTailFailed)
}

func (c *childrenOfTheSun) finishTail(p *game.Player) {
	session := c.tail[p]
	if session == nil {
		return
	}
	delete(c.tail, p)
	c.doorGuards[p] = session.npc
	p.SetAttribute(cotsTailFailAttr, 0)
	c.quest.SetStage(p, cotsStageTailed)
}

func (c *childrenOfTheSun) tickTail(p *game.Player, session *cotsTail) {
	npc := session.npc
	if npc == nil || c.quest.GetStage(p) != cotsStageTailing {
		c.removeTailGuard(p)
		return
	}
	guard := npc.Location()
	here := p.Location()
	distance := max(absInt(here.X-guard.X), absInt(here.Y-guard.Y))
	if session.grace > 0 {
		session.grace--
	} else if distance <= cotsTailSpottedDistance {
		c.failTail(p, cotsTailSpotted)
		return
	} else if distance > cotsTailFailDistance {
		c.failTail(p, cotsTailFar)
		return
	}

	if guard.X == session.lastX && guard.Y == session.lastY {
		session.stuck++
	} else {
		session.stuck = 0
		session.lastX, session.lastY = guard.X, guard.Y
	}

	if session.pauseTicks > 0 {
		session.pauseTicks--
		session.stuck = 0
		return
	}
	queue := npc.MovementQueue()
	if queue != nil && queue.HasPendingWork() {
		if session.stuck > 8 {
			queue.Reset(true)
			session.stuck = 0
		} else {
			return
		}
	}

	if session.index >= len(session.route) {
		c.finishTail(p)
		return
	}
	target := session.route[session.index]
	if guard.X != target.x || guard.Y != target.y {
		npc.SetPositionToFace(nil)
		if queue != nil {
			queue.AddSteps(game.Location{X: target.x, Y: target.y, Z: 0})
		}
		return
	}
	session.stuck = 0
	session.index++
	if target.pause > 0 {
		if target.face != nil {
			face := game.Location{X: target.face[0], Y: target.face[1], Z: 0}
			npc.SetPositionToFace(&face)
		}
		session.pauseTicks = target.pause
		return
	}
	if session.index < len(session.route) {
		next := session.route[session.index]
		npc.SetPositionToFace(nil)
		if queue != nil {
			queue.AddSteps(game.Location{X: next.x, Y: next.y, Z: 0})
		}
	}
}

func (c *childrenOfTheSun) handlePlayerProcess(event *plugins.PlayerProcessEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	if session := c.tail[event.Player]; session != nil {
		c.tickTail(event.Player, session)
	}
}

// ---- escort ----

func (c *childrenOfTheSun) escortToRoof(p *game.Player) {
	c.removeGuards(p)
	c.removeDoorGuard(p)
	c.quest.SetStage(p, cotsStageRoof)
	p81Move(p, cotsRoofLanding)
	c.ensureRoofNpcs(p)
}

// ---- transcript wiring ----

func (c *childrenOfTheSun) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	switch {
	case cotsAlinaIDs[ctx.NpcID] || cotsNoahIDs[ctx.NpcID]:
		stage := c.quest.GetStage(p)
		switch {
		case c.quest.IsComplete(p):
			return plugins.DialogueVariant(cotsVMeet)
		case c.tailFailReason(p) != 0:
			return plugins.DialogueVariant(cotsVTailRestart)
		case stage >= cotsStageTailing && stage < cotsStageTailed:
			return plugins.DialogueVariant(cotsVTailRestart)
		case stage >= cotsStageStarted:
			return plugins.DialogueVariant(cotsVStarted)
		case c.metAlina(p):
			return plugins.DialogueVariant(cotsVBeforeStart)
		default:
			return plugins.DialogueVariant(cotsVMeet)
		}
	case cotsTobynIDs[ctx.NpcID]:
		stage := c.quest.GetStage(p)
		onRoof := p.Location().Z == 2
		switch {
		case c.quest.IsComplete(p):
			if onRoof {
				return plugins.DialogueVariant(cotsVDoneTobyn)
			}
			return nil
		case stage >= cotsStageItzlaLeft:
			if onRoof {
				return plugins.DialogueVariant(cotsVDoneTobyn)
			}
			return plugins.DialogueVariant(cotsVTobynTurnedIn)
		case stage >= cotsStageRoof:
			if onRoof {
				return plugins.DialogueVariant(cotsVInterrogation)
			}
			return plugins.DialogueVariant(cotsVTobynTurnedIn)
		case stage >= cotsStageMarking:
			if c.correctMarked(p) == cotsCorrectGuardCount || c.anyWrongMarked(p) {
				return plugins.DialogueVariant(cotsVTobynMarked)
			}
			return plugins.DialogueVariant(cotsVTobynRemind)
		case stage >= cotsStageReport:
			return plugins.DialogueVariant(cotsVTobynReport)
		case stage >= cotsStageTailing:
			return plugins.DialogueVariant(cotsVTobynMoveAlong)
		default:
			return nil // standard Sergeant Tobyn dialogue
		}
	case cotsItzlaIDs[ctx.NpcID]:
		if c.quest.IsComplete(p) {
			return plugins.DialogueVariant(cotsVDoneItzla)
		}
		return plugins.DialogueVariant(cotsVInterrogation)
	}
	return nil
}

func cotsGuardMarkable(npcID int) bool {
	for _, id := range cotsGuardUnmarked {
		if id == npcID {
			return true
		}
	}
	for _, id := range cotsGuardMarked {
		if id == npcID {
			return true
		}
	}
	return false
}

func (c *childrenOfTheSun) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == cotsPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	p := event.Player
	switch {
	case cotsF2PConditions[event.StepID]:
		return p81Answer(false)
	case cotsMembersConditions[event.StepID]:
		return p81Answer(true)
	case event.StepID == cotsCondSpotted:
		return p81Answer(c.tailFailReason(p) == cotsTailSpotted)
	case event.StepID == cotsCondTooFar:
		return p81Answer(c.tailFailReason(p) == cotsTailFar)
	case event.StepID == cotsCondFourMarked:
		if !cotsGuardMarkable(event.NpcID) {
			return nil
		}
		if forced := c.markRejections[p]; forced != nil {
			return p81Answer(*forced)
		}
		return p81Answer(c.markedCount(p) >= cotsCorrectGuardCount)
	case event.StepID == cotsCondIncorrect:
		if !cotsTobynIDs[event.NpcID] {
			return nil
		}
		return p81Answer(c.anyWrongMarked(p))
	case event.StepID == cotsCondCorrect:
		if !cotsTobynIDs[event.NpcID] {
			return nil
		}
		return p81Answer(c.correctMarked(p) == cotsCorrectGuardCount)
	case event.StepID == cotsCondBeforeVarl:
		return p81Answer(false)
	case event.StepID == cotsCondAfterVarl:
		return p81Answer(true)
	}
	return nil
}

func (c *childrenOfTheSun) handleStartHook(event *game.NpcDialogueHookEvent) {
	if event == nil || event.Player == nil || event.Hook != cotsStartHook {
		return
	}
	if !cotsAlinaIDs[event.NPCID] && !cotsNoahIDs[event.NPCID] {
		return
	}
	if c.quest.GetStage(event.Player) == 0 {
		c.quest.SetStage(event.Player, cotsStageStarted)
	}
}

var cotsGetToIt = regexp.MustCompile(`(?i)get to it`)

func (c *childrenOfTheSun) handleDialogueLine(event *game.NpcDialogueLineEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if (cotsAlinaIDs[event.NPCID] || cotsNoahIDs[event.NPCID]) && !c.metAlina(p) {
		c.setMetAlina(p)
		return
	}
	if cotsTobynIDs[event.NPCID] && c.quest.GetStage(p) == cotsStageReport &&
		cotsGetToIt.MatchString(event.Text) {
		c.quest.SetStage(p, cotsStageMarking)
		c.ensureGuards(p)
	}
}

func (c *childrenOfTheSun) handleAction(event *game.NpcDialogueActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	message := event.Text
	send := func() {
		if message != "" {
			p.SendMessage(message)
		}
	}
	switch event.StepID {
	case cotsStepDelegation:
		event.Handled = true
		send()
		if c.quest.GetStage(p) < cotsStageDelegation {
			c.quest.SetStage(p, cotsStageDelegation)
		}
		c.ensureDelegation(p, true)
		c.playCamera(p, cotsCameraDelegation)
	case cotsStepBagGuardOut, cotsStepGuardPasses, cotsStepInterrogate:
		event.Handled = true
		send()
	case cotsStepTailBegin, cotsStepTailRestart:
		event.Handled = true
		send()
		c.removeDelegation(p)
		if c.quest.GetStage(p) < cotsStageTailing {
			c.startTail(p)
		}
	case cotsStepEavesBegin:
		event.Handled = true
		send()
		c.playCamera(p, cotsCameraEavesdrop)
	case cotsStepEavesEnd:
		event.Handled = true
		send()
		c.removeEavesdropScene(p)
		c.removeDoorGuard(p)
		if c.quest.GetStage(p) < cotsStageReport {
			c.quest.SetStage(p, cotsStageReport)
		}
	case cotsStepEscort:
		event.Handled = true
		event.End = true
		send()
		c.escortToRoof(p)
	case cotsStepEnterCell:
		event.Handled = true
		send()
		c.enterCellScene(p)
		c.playCamera(p, cotsCameraCell)
		if c.quest.GetStage(p) < cotsStageCell {
			c.quest.SetStage(p, cotsStageCell)
		}
	case cotsStepLeaveCell:
		event.Handled = true
		send()
		c.leaveCellScene(p)
		if c.quest.GetStage(p) < cotsStageLeftCell {
			c.quest.SetStage(p, cotsStageLeftCell)
		}
	case cotsStepItzlaDeparts:
		event.Handled = true
		send()
		c.removeTracked(p, "cell-itzla")
		c.removeTracked(p, "cell-bandit")
		c.removeTracked(p, "itzla")
		if c.quest.GetStage(p) < cotsStageItzlaLeft {
			c.quest.SetStage(p, cotsStageItzlaLeft)
		}
	case cotsStepComplete:
		event.Handled = true
		c.removeCellScene(p)
		if !c.quest.IsComplete(p) {
			if sender := cotsSenderOf(p); sender != nil {
				sender.SendVarbit(cotsVarbitCompleteType, 2)
			}
			c.quest.Complete(p, CompleteOptions{})
			c.syncGuardVarbits(p)
		}
	}
}

// handleDoorToggle claims the bandit-house door while
// the tail is done, before Doors swings it.
func (c *childrenOfTheSun) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	if event.ObjectID != cotsBanditDoorObject {
		return
	}
	if event.Location.X != cotsBanditDoorTile.X || event.Location.Y != cotsBanditDoorTile.Y {
		return
	}
	p := event.Player
	if c.quest.GetStage(p) != cotsStageTailed {
		return
	}
	event.Handled = true
	c.removeDoorGuard(p)
	c.enterEavesdropScene(p)
	c.playTranscript(p, cotsBagGuard, cotsVEavesdrop)
}

func cotsGuardIndex(ids []int, npcID int) int {
	for i, id := range ids {
		if id == npcID {
			return i
		}
	}
	return -1
}

func (c *childrenOfTheSun) markGuard(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	index := cotsGuardIndex(cotsGuardUnmarked, event.NpcID)
	if index < 0 {
		return false
	}
	p := event.Player
	stage := c.quest.GetStage(p)
	if stage < cotsStageMarking || stage >= cotsStageRoof {
		return true
	}
	// Decide the message before mutating: the fourth mark
	// plays the normal variant.
	rejected := c.markedCount(p) >= cotsCorrectGuardCount
	if !rejected {
		c.setGuardMarked(p, index, true)
		c.syncGuardNpc(p, index)
		if c.correctMarked(p) == cotsCorrectGuardCount {
			c.quest.SetStage(p, cotsStageMarked)
		}
	}
	c.markRejections[p] = &rejected
	c.playTranscript(p, event.NpcID, cotsVMark)
	delete(c.markRejections, p)
	return true
}

func (c *childrenOfTheSun) unmarkGuard(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	index := cotsGuardIndex(cotsGuardMarked, event.NpcID)
	if index < 0 {
		return false
	}
	p := event.Player
	c.setGuardMarked(p, index, false)
	c.syncGuardNpc(p, index)
	if c.quest.GetStage(p) == cotsStageMarked &&
		c.correctMarked(p) < cotsCorrectGuardCount {
		c.quest.SetStage(p, cotsStageMarking)
	}
	c.playTranscript(p, event.NpcID, cotsVUnmark)
	return true
}

// ---- schema migration / lifecycle ----

func (c *childrenOfTheSun) markSchema(p *game.Player) {
	if p81Attr(p, cotsSchemaAttr) == cotsSchemaVer {
		return
	}
	p.SetAttribute(cotsSchemaAttr, cotsSchemaVer)
}

// Before the native stage split, 22 meant complete; old
// saves without the schema marker move to native 24.
// Rewards are never re-paid.
func (c *childrenOfTheSun) migrateLegacyStage(p *game.Player) {
	if p81Attr(p, cotsSchemaAttr) == cotsSchemaVer {
		return
	}
	if c.quest.GetStage(p) == 22 {
		c.quest.SetStage(p, cotsStageComplete)
	}
	c.markSchema(p)
}

func (c *childrenOfTheSun) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Key != "children_of_the_sun" || event.Player == nil {
		return
	}
	c.markSchema(event.Player)
}

func (c *childrenOfTheSun) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	c.migrateLegacyStage(p)
	if c.quest.GetStage(p) >= cotsStageLeftCell && p.Location() == cotsLegacyCellExit {
		p81Move(p, cotsRoofLanding)
	}
	c.ensureQuestNpcs(p)
	c.syncGuardVarbits(p)
	c.rt.refreshQuestList(p, false)
}

func (c *childrenOfTheSun) handleBootstrap(payload any) {
	p := bootstrapPlayer(payload)
	if p == nil || p.IsBot {
		return
	}
	c.syncGuardVarbits(p)
}

func (c *childrenOfTheSun) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	c.resetCamera(p)
	c.removeTailGuard(p)
	c.removeDoorGuard(p)
	c.removeGuards(p)
	c.removeDelegation(p)
	c.removeEavesdropScene(p)
	c.removeCellScene(p)
	for _, npc := range c.tracked[p] {
		c.api.RemoveNpc(npc)
	}
	delete(c.tracked, p)
}

// ---- journal ----

func (c *childrenOfTheSun) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= cotsStageComplete:
		return []string{
			"<str>Alina told me about the Varlamorian delegation and I agreed to help.</str>",
			"<str>I tailed a suspicious guard and overheard a bandit plot to attack the</str>",
			"<str>delegation, then helped Sergeant Tobyn catch the four disguised bandits.</str>",
			"<str>Prince Itzla Arkan questioned one of the bandits, who revealed that the</str>",
			"<str>Teokan of Ralos was the target. Varlamore is now open for travel.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= cotsStageRoof:
		return []string{
			"Sergeant Tobyn has arrested the bandits.",
			"",
			"I should speak to <col=800000>Sergeant Tobyn</col> on the palace roof",
			"to help with the interrogation.",
		}
	case stage >= cotsStageMarked:
		return []string{
			"Sergeant Tobyn asked me to point out the four bandits disguised as guards.",
			"",
			"I have marked all four disguised bandits.",
			"I should report back to <col=800000>Sergeant Tobyn</col> in Varrock Square.",
		}
	case stage >= cotsStageMarking:
		return []string{
			"Sergeant Tobyn asked me to point out the four bandits disguised as guards.",
			"They are in the square or on the eastern road to the bank.",
			"",
			"I have marked " + itoa(c.correctMarked(p)) + " of the four disguised bandits.",
		}
	case stage >= cotsStageReport:
		return []string{
			"<str>I followed the suspicious guard and overheard bandits planning to</str>",
			"<str>attack the Varlamorian delegation disguised as guards.</str>",
			"",
			"I should tell <col=800000>Sergeant Tobyn</col> in Varrock Square.",
		}
	case stage >= cotsStageTailed:
		return []string{
			"The suspicious guard entered a house in south-east Varrock.",
			"",
			"I should look inside and see what he is up to.",
		}
	case stage >= cotsStageTailing:
		return []string{
			"I am following the suspicious guard through south-east Varrock.",
			"",
			"I must stay hidden from him and not fall too far behind.",
		}
	case stage >= cotsStageDelegation:
		return []string{
			"The Varlamorian delegation has arrived at Varrock Palace.",
			"",
			"I noticed a guard carrying a suspiciously large bag.",
		}
	case stage >= cotsStageStarted:
		return []string{
			"Alina told me about the delegation from Varlamore.",
			"",
			"I should ask her when the delegation will arrive.",
		}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Noah</col> or",
			"<col=800000>Alina</col> in Varrock Square, behind Eliza's stall.",
		}
	}
}

func registerChildrenOfTheSun(rt *runtime, api *plugins.Api) *childrenOfTheSun {
	c := &childrenOfTheSun{
		rt: rt, api: api,
		tracked:        map[*game.Player]map[string]*game.NPC{},
		roster:         map[*game.Player]map[int]*game.NPC{},
		tail:           map[*game.Player]*cotsTail{},
		doorGuards:     map[*game.Player]*game.NPC{},
		markRejections: map[*game.Player]*bool{},
		cellScenery:    map[*game.Player]map[string]plugins.GameObject{},
	}
	c.scenes = NewQuestScenes(api, SceneOptions{})
	api.PersistAttribute(cotsMetAlinaAttr)
	api.PersistAttribute(cotsGuardsAttr)
	api.PersistAttribute(cotsTailFailAttr)
	api.PersistAttribute(cotsSchemaAttr, 0)
	c.quest = rt.registerQuest(api, QuestDef{
		Key:             "children_of_the_sun",
		Name:            cotsPage,
		VarpID:          cotsVarp,
		HasVarp:         true,
		VarbitID:        cotsVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(cotsStageStarted),
		CompletionValue: intPtr(cotsStageComplete),
		QuestPoints:     1,
		OtherRewards: []string{
			"Access to Varlamore through the Quetzal Transport System and fairy rings",
		},
		BuildJournal: c.buildJournal,
	})

	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			c.handleStartHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueLineEvent); ok {
			c.handleDialogueLine(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			c.handleAction(event)
		}
	})
	api.OnCustomEvent("quest:stage-changed", c.handleStageChanged)
	api.OnCustomEvent("door:toggle", c.handleDoorToggle)
	api.OnCustomEvent("interface:closed", func(payload any) {
		if event, ok := payload.(*game.InterfaceClosedEvent); ok {
			c.handleInterfaceClosed(event)
		}
	})
	api.OnNpcInteraction("Guard", map[string]plugins.NpcInteractionHandler{
		"Mark": c.markGuard, "Unmark": c.unmarkGuard,
	})
	api.OnPlayerProcess(c.handlePlayerProcess)
	api.OnPlayerLogin(c.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", c.handleBootstrap)
	api.OnPlayerLogout(c.handleLogout)
	return c
}
