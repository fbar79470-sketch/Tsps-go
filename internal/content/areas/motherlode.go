package areas

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// MotherlodeMine (Phase 124): port of areas/MotherlodeMine.plugin.js
// (248) + motherlode/{State 147, Veins 222, Machine 372,
// Rockfalls 111, Crates 54, World 49}. Data transcribed to Go
// literals; no verbatim JSON import. Mine pay-dirt from ore
// veins, wash it in Prospector Percy's machine (hoppers, channel,
// sack), repair the water wheels' broken struts, clear rockfalls,
// search the six crates, climb to the upper level once Percy is
// paid, and buy his three nugget unlocks through his transcript
// conditions/pay steps. The HUD (interface 382 in 161:8) shows
// while inside the mine's map square.
//
// Already in Go and NOT duplicated here: the crawl in/out and the
// western dark tunnel (content/shortcuts, Phase 95) and the
// eastern dark tunnel (content/agility); upstream registers those
// in this plugin, so they are deliberately absent below. The
// Falador diary listens for "motherlode:strut-repaired" — emitted
// on every successful repair, upstream payload shape.
//
// Named gaps (fail-closed where noted):
//   - The gem pre-roll cannot reach Mining's "mining:gem-roll"
//     answerer: its payload type is unexported in content/mining
//     (no alias like RollIntervalRequest/XpMultiplierRequest), so
//     veins never yield uncut gems until that alias exists. The
//     event is still emitted with the upstream fields as a map.
//   - No nugget shop lives in the upstream area files (Percy's
//     Trade is transcript/shop data; golden nugget is already an
//     item currency in content/shopkeepers). Only his three
//     unlock purchases are here, as upstream.
//   - Veins/struts/water need the object manager and the channel
//     pay-dirt/Percy lines need the spawn/world seams; unwired,
//     those pieces stay inert (handlers fall through or no-op)
//     rather than inventing state. Production wiring already
//     installs all of them for areas (SetWorldSeams/SetRegions,
//     registerShared's spawn/remove).
//   - Fractional XP truncates at the grant (engine int XP):
//     prospector-multiplied pay-dirt XP and 1.5x-level repair XP.

const (
	mlPayDirt       = 12011 // ItemIds.PAY_DIRT
	mlGoldenNugget  = 12012 // ItemIds.GOLDEN_NUGGET
	mlHammer        = 2347  // ItemIds.HAMMER
	mlBronzePickaxe = 1265  // ItemIds.BRONZE_PICKAXE
	mlPercyNPC      = 6562  // NpcIds.PROSPECTOR_PERCY
	mlMercyNPC      = 5562  // NpcIds.MERCY (upper-hopper line)
	mlFloatingNPC   = 6564  // NpcIds.COL_FF9040_PAY_DIRT_COL

	mlPayDirtLevel    = 30
	mlUpperLevelLevel = 57
	mlSackCapacity    = 108
	mlBiggerSackCap   = 189

	mlVarbitSack       = 5558
	mlVarbitBiggerSack = 5556
	mlVarbitUpperLevel = 2086
	mlSackTransmitMax  = 255

	mlHUD            = 382
	mlOverlayHUDUID  = (161 << 16) | 8
	mlLadderBottom   = 19044
	mlLadderTop      = 19045
	mlLadderTicks    = 2
	mlStateAttribute = "motherlode"

	mlViewDistance = 15
)

// The mine's map square (State.MINE); upper level is a bridge on
// the same plane.
var mlMineZone = &plugins.Zone{
	MinX: 3712, MaxX: 3775, MinY: 5632, MaxY: 5695, Levels: []int{0},
}

// mlOre is one State.ORES row: rolled top-down until one succeeds
// (coal, with no low/high, when none do).
type mlOre struct {
	key   string
	item  int
	level int
	xp    int
	low   int
	high  int
	rolls bool
}

var mlOres = []mlOre{
	{"nugget", mlGoldenNugget, mlPayDirtLevel, 0, 7, 7, true},
	{"runite", 451, 85, 75, -20, 5, true},          // RUNITE_ORE
	{"adamantite", 449, 70, 45, -90, 50, true},     // ADAMANTITE_ORE
	{"mithril", 447, 55, 30, -19, 90, true},        // MITHRIL_ORE
	{"gold", 444, 40, 15, -40, 126, true},          // GOLD_ORE
	{"coal", 453, mlPayDirtLevel, 15, 0, 0, false}, // COAL
}

func mlOreByKey(key string) (mlOre, bool) {
	for _, ore := range mlOres {
		if ore.key == key {
			return ore, true
		}
	}
	return mlOre{}, false
}

// mlUpperRows is State.UPPER_ROWS: y -> inclusive x ranges of the
// upper level's tiles.
var mlUpperRows = map[int][][2]int{
	5654: {{3763, 3765}}, 5655: {{3760, 3766}}, 5656: {{3760, 3766}}, 5657: {{3760, 3766}},
	5658: {{3761, 3765}}, 5659: {{3761, 3764}}, 5660: {{3761, 3763}}, 5661: {{3761, 3764}},
	5662: {{3761, 3764}}, 5663: {{3761, 3765}}, 5664: {{3761, 3765}}, 5665: {{3762, 3765}},
	5666: {{3763, 3765}}, 5667: {{3762, 3764}}, 5668: {{3761, 3764}}, 5669: {{3761, 3764}},
	5670: {{3761, 3764}}, 5671: {{3760, 3763}}, 5672: {{3759, 3763}}, 5673: {{3757, 3764}},
	5674: {{3755, 3765}}, 5675: {{3754, 3766}}, 5676: {{3752, 3766}}, 5677: {{3752, 3766}},
	5678: {{3751, 3766}}, 5679: {{3750, 3765}}, 5680: {{3747, 3764}},
	5681: {{3735, 3739}, {3745, 3764}}, 5682: {{3734, 3764}}, 5683: {{3733, 3764}},
	5684: {{3733, 3763}}, 5685: {{3733, 3748}, {3750, 3761}},
	5686: {{3733, 3736}, {3740, 3747}, {3757, 3758}}, 5687: {{3743, 3744}},
}

func mlIsUpperLevel(x, y, z int) bool {
	if z != 0 {
		return false
	}
	for _, span := range mlUpperRows[y] {
		if x >= span[0] && x <= span[1] {
			return true
		}
	}
	return false
}

// mlSuccessChance is State.successChance: the OSRS skilling roll
// between low at level 1 and high at 99, over 256.
func mlSuccessChance(low, high, level int) float64 {
	clamped := min(99, max(1, level))
	chance := (1 + math.Floor((float64(low*(99-clamped))/98)+
		(float64(high*(clamped-1))/98)+0.5)) / 256
	return min(1, max(0, chance))
}

// mlPlayerState is the persisted "motherlode" attribute:
// {sack, machine, held, upperLevel?, biggerSack?, upperHopper?}.
type mlPlayerState struct {
	sack        map[string]int
	machine     []string
	held        []string
	upperLevel  bool
	biggerSack  bool
	upperHopper bool
}

func mlStateOf(p *game.Player) mlPlayerState {
	st := mlPlayerState{sack: map[string]int{}}
	raw, _ := p.GetAttribute(mlStateAttribute).(map[string]any)
	if raw == nil {
		return st
	}
	switch sack := raw["sack"].(type) {
	case map[string]any:
		for key, value := range sack {
			st.sack[key] = mlAttrNumber(value)
		}
	case map[string]int:
		for key, value := range sack {
			st.sack[key] = value
		}
	}
	st.machine = mlAttrKeys(raw["machine"])
	st.held = mlAttrKeys(raw["held"])
	st.upperLevel, _ = raw["upperLevel"].(bool)
	st.biggerSack, _ = raw["biggerSack"].(bool)
	st.upperHopper, _ = raw["upperHopper"].(bool)
	return st
}

func mlAttrNumber(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func mlAttrKeys(value any) []string {
	switch list := value.(type) {
	case []string:
		return append([]string(nil), list...)
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if key, ok := item.(string); ok {
				out = append(out, key)
			}
		}
		return out
	}
	return nil
}

func mlSave(p *game.Player, st mlPlayerState) {
	sack := map[string]any{}
	for key, amount := range st.sack {
		sack[key] = amount
	}
	machine := make([]any, len(st.machine))
	for i, key := range st.machine {
		machine[i] = key
	}
	held := make([]any, len(st.held))
	for i, key := range st.held {
		held[i] = key
	}
	raw := map[string]any{"sack": sack, "machine": machine, "held": held}
	if st.upperLevel {
		raw["upperLevel"] = true
	}
	if st.biggerSack {
		raw["biggerSack"] = true
	}
	if st.upperHopper {
		raw["upperHopper"] = true
	}
	p.SetAttribute(mlStateAttribute, raw)
}

func (st mlPlayerState) sackTotal() int {
	total := 0
	for _, ore := range mlOres {
		total += st.sack[ore.key]
	}
	return total
}

func (st mlPlayerState) capacity() int {
	if st.biggerSack {
		return mlBiggerSackCap
	}
	return mlSackCapacity
}

// space is pay-dirt the sack still has room for, counting what is
// being washed.
func (st mlPlayerState) space() int {
	return st.capacity() - st.sackTotal() - len(st.machine)
}

// motherlodeCtx is this area's own state (batch4a precedent): the
// shared areas state cannot grow fields from a new file.
type motherlodeCtx struct {
	*state

	mu         sync.Mutex
	started    bool
	now        int64
	veins      map[game.Location]*mlVein
	miners     map[*game.Player]*mlMiner
	struts     []*mlStrut
	batches    map[*game.Player][]*mlBatch
	hammering  map[*game.Player]*mlHammerWork
	cleared    []*mlCleared
	rockMiners map[*game.Player]*mlRockMiner
	waterShown bool
}

var motherlodeShared = newMotherlodeCtx(nil)

func newMotherlodeCtx(s *state) *motherlodeCtx {
	return &motherlodeCtx{
		state:      s,
		veins:      map[game.Location]*mlVein{},
		miners:     map[*game.Player]*mlMiner{},
		struts:     mlNewStruts(),
		batches:    map[*game.Player][]*mlBatch{},
		hammering:  map[*game.Player]*mlHammerWork{},
		rockMiners: map[*game.Player]*mlRockMiner{},
	}
}

func (c *motherlodeCtx) randFloat() float64 {
	if c.state != nil && c.rand != nil {
		return c.rand()
	}
	return 0
}

// mlRandom is upstream random([min, max]): inclusive both ends.
func (c *motherlodeCtx) mlRandom(minimum, maximum int) int {
	return minimum + int(c.randFloat()*float64(maximum-minimum+1))
}

func (c *motherlodeCtx) later(p *game.Player, ticks int, fn func()) {
	run := func() {
		if p == nil || p.IsRegistered() {
			fn()
		}
	}
	if c.taskManager() == nil {
		run()
		return
	}
	c.after(ticks, run)
}

// mlSender is the HUD sub-interface surface.
type mlSender interface {
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
}

func mlSenderOf(p *game.Player) mlSender {
	if p == nil || p.Session == nil {
		return nil
	}
	snd, _ := p.Session.(mlSender)
	return snd
}

func mlMiningLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillMining)
}

func mlBaseMiningLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().MaxLevel(game.SkillMining)
}

func (c *motherlodeCtx) syncVarbits(p *game.Player) {
	st := mlStateOf(p)
	sendVarbit(p, mlVarbitSack, min(mlSackTransmitMax, st.sackTotal()))
	bigger := 0
	if st.biggerSack {
		bigger = 1
	}
	sendVarbit(p, mlVarbitBiggerSack, bigger)
	at := p.Location()
	upper := 0
	if mlIsUpperLevel(at.X, at.Y, at.Z) {
		upper = 1
	}
	sendVarbit(p, mlVarbitUpperLevel, upper)
}

func (c *motherlodeCtx) enterMine(event *plugins.ZoneEvent) {
	p := event.Player
	c.syncVarbits(p)
	if snd := mlSenderOf(p); snd != nil {
		snd.SendSubInterface(mlOverlayHUDUID, mlHUD, 1)
	}
}

func (c *motherlodeCtx) leaveMine(event *plugins.ZoneEvent) {
	p := event.Player
	sendVarbit(p, mlVarbitUpperLevel, 0)
	if snd := mlSenderOf(p); snd != nil {
		snd.CloseSubInterface(mlOverlayHUDUID)
	}
}

// moveTo moves within the mine, keeping the ladders right for the
// player's level.
func (c *motherlodeCtx) moveTo(p *game.Player, x, y int) {
	game.MovePlayerTo(p, game.Location{X: x, Y: y, Z: 0})
	upper := 0
	if mlIsUpperLevel(x, y, 0) {
		upper = 1
	}
	sendVarbit(p, mlVarbitUpperLevel, upper)
}

func (c *motherlodeCtx) climb(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != mlLadderBottom && event.ObjectID != mlLadderTop {
		return false
	}
	p := event.Player
	up := event.ObjectID == mlLadderBottom
	if up && !mlStateOf(p).upperLevel {
		p.SendMessage("You need to pay Prospector Percy to access the upper level of the mine.")
		return true
	}
	toX, toY, animation := 3755, 5672, 827
	if up {
		toX, toY, animation = 3755, 5675, 828
	}
	p.PerformAnimation(animation, 0)
	c.later(p, mlLadderTicks, func() {
		c.moveTo(p, toX, toY)
		p.PerformAnimation(game.ResetAnimationID, 0)
	})
	return true
}

// beforeObject claims the upper-level ladder before the generic
// Ladders handler (upstream areas/ ordering); everything else
// falls through untouched.
func (c *motherlodeCtx) beforeObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Handled {
		return
	}
	if strings.EqualFold(event.Option, "Climb") && c.climb(event) {
		event.Handled = true
	}
}

// --- World helpers (World.MotherlodeMine.js) ---

func mlLoc(id int, tile game.Location, typ, face int) *game.GameObject {
	return game.NewGameObject(id, tile, typ, face, nil)
}

// swapLoc replaces from with to on its tile, sending only the new
// loc: remove the old first so its clipping goes first.
func (c *motherlodeCtx) swapLoc(from plugins.GameObject, to *game.GameObject) {
	objects := c.objectManager()
	if objects == nil {
		return
	}
	objects.Deregister(from, false)
	objects.Register(to, true)
}

func (c *motherlodeCtx) findLoc(id int, tile game.Location) plugins.GameObject {
	objects := c.objectManager()
	if objects == nil {
		return nil
	}
	return objects.Get(id, tile)
}

func (c *motherlodeCtx) nearbyPlayers(x, y, z, distance int) []*game.Player {
	var found []*game.Player
	for _, p := range c.allPlayers() {
		if p == nil {
			continue
		}
		at := p.Location()
		if at.Z == z && abs(at.X-x) <= distance && abs(at.Y-y) <= distance {
			found = append(found, p)
		}
	}
	return found
}

func (c *motherlodeCtx) areaSound(soundID int, tile game.Location, delay, radius int) {
	for _, p := range c.nearbyPlayers(tile.X, tile.Y, 0, mlViewDistance) {
		if snd := richSenderOf(p); snd != nil {
			snd.SendAreaSound(soundID, tile.X, tile.Y, 0, 1, delay, radius, 0)
		}
	}
}

// --- Ore veins (Veins.MotherlodeMine.js) ---

// Depleted vein (in the map) -> the live vein spawned over it.
var mlVeinForDepleted = map[int]int{26665: 26661, 26666: 26662, 26667: 26663, 26668: 26664}

const (
	mlPayDirtXP     = 60
	mlPayDirtLow    = 60
	mlPayDirtHigh   = 105
	mlAnimTicks     = 3
	mlPayDirtSound  = 3600
	mlDepleteSound  = 2661
	mlRockGolemBase = 247200
)

// Wall-mining animation per pickaxe item id; others use the
// pickaxe's own swing.
var mlWallAnimations = map[int]int{
	1265:  6753, // bronze
	1267:  6754, // iron
	1269:  6755, // steel
	12297: 3866, // black
	1273:  6757, // mithril
	1271:  6756, // adamant
	1275:  6752, // rune
	11920: 6758, // dragon
}

type mlVein struct {
	tile       game.Location
	depletedID int
	oreID      int
	typ        int
	face       int
	upper      bool
	depletesAt int64 // -1 until first pay-dirt
	respawnsAt int64 // -1 while live
}

type mlMiner struct {
	vein            *mlVein
	nextRollIn      int
	nextAnimationIn int
}

// spawnAllVeins spawns a live vein over each depleted one in the
// map square.
func (c *motherlodeCtx) spawnAllVeins() {
	if c.objectManager() == nil {
		return
	}
	for x := mlMineZone.MinX; x <= mlMineZone.MaxX; x++ {
		for y := mlMineZone.MinY; y <= mlMineZone.MaxY; y++ {
			tile := game.Location{X: x, Y: y, Z: 0}
			for depletedID, oreID := range mlVeinForDepleted {
				depleted := c.findLoc(depletedID, tile)
				if depleted == nil {
					continue
				}
				vein := &mlVein{
					tile: tile, depletedID: depletedID, oreID: oreID,
					typ: depleted.Type(), face: depleted.Face(),
					upper: mlIsUpperLevel(x, y, 0), depletesAt: -1, respawnsAt: -1,
				}
				c.veins[tile] = vein
				c.swapLoc(depleted, mlLoc(oreID, tile, vein.typ, vein.face))
			}
		}
	}
}

func (c *motherlodeCtx) depleteVein(vein *mlVein) {
	if ore := c.findLoc(vein.oreID, vein.tile); ore != nil {
		c.swapLoc(ore, mlLoc(vein.depletedID, vein.tile, vein.typ, vein.face))
	}
	vein.depletesAt = -1
	if vein.upper {
		vein.respawnsAt = c.now + int64(c.mlRandom(94, 101))
	} else {
		vein.respawnsAt = c.now + int64(c.mlRandom(159, 176))
	}
	c.areaSound(mlDepleteSound, vein.tile, 10, 1)
}

func (c *motherlodeCtx) respawnVein(vein *mlVein) {
	if depleted := c.findLoc(vein.depletedID, vein.tile); depleted != nil {
		c.swapLoc(depleted, mlLoc(vein.oreID, vein.tile, vein.typ, vein.face))
	}
	vein.respawnsAt = -1
}

func mlWallAnimation(pickaxe *mining.Pickaxe) int {
	if animation, ok := mlWallAnimations[pickaxe.ID]; ok {
		return animation
	}
	return pickaxe.Animation
}

func (c *motherlodeCtx) bestPickaxe(p *game.Player) *mining.Pickaxe {
	request := &mining.BestPickaxeRequest{Player: p}
	c.emitEvent("mining:best-pickaxe", request)
	return request.Pickaxe
}

// veinRefusal is why the player can't mine this vein now: a
// message, "" for a silent refusal, or nil-able ok=false pair —
// (message, refused).
func (c *motherlodeCtx) veinRefusal(p *game.Player, vein *mlVein) (string, bool) {
	st := mlStateOf(p)
	if mlBaseMiningLevel(p) < mlPayDirtLevel {
		return fmt.Sprintf("You need a Mining level of %d to mine this vein.", mlPayDirtLevel), true
	}
	if c.bestPickaxe(p) == nil {
		return "You need a pickaxe to mine this rock.", true
	}
	if st.sackTotal() >= st.capacity() {
		return "The sack is full. You should collect your ore before mining any more pay-dirt.", true
	}
	if p.Inventory().IsFull() {
		return "Your inventory is too full to hold any more pay-dirt.", true
	}
	if vein.respawnsAt >= 0 {
		return "", true
	}
	return "", false
}

// rollTicks is ticks to the next roll, as Mining rolls anywhere,
// then content's pace.
func (c *motherlodeCtx) rollTicks(p *game.Player, pickaxe *mining.Pickaxe) int {
	request := &mining.RollIntervalRequest{Pickaxe: pickaxe}
	c.emitEvent("mining:roll-interval", request)
	ticks := pickaxe.AttemptIntervalTicks
	if request.Ticks != nil {
		ticks = *request.Ticks
	}
	return skillactions.ActionInterval(c.emitEvent, p, game.SkillMining, "mine", ticks, 0)
}

func (c *motherlodeCtx) mineVein(event *plugins.ObjectInteractionEvent) bool {
	live := false
	for _, oreID := range mlVeinForDepleted {
		if event.ObjectID == oreID {
			live = true
		}
	}
	if !live {
		return false
	}
	vein := c.veins[event.Location]
	if vein == nil {
		return false
	}
	p := event.Player
	if message, refused := c.veinRefusal(p, vein); refused {
		if message != "" {
			p.SendMessage(message)
		}
		return true
	}
	st := mlStateOf(p)
	if st.space()-p.Inventory().GetAmount(mlPayDirt) <= 0 {
		p.SendMessage("You already have enough pay-dirt to fill the sack.")
	}
	pickaxe := c.bestPickaxe(p)
	p.SendMessage("You swing your pick at the rock.")
	p.PerformAnimation(mlWallAnimation(pickaxe), 0)
	// The first roll is Mining's fixed delay, whatever the
	// pickaxe; later rolls follow the pickaxe (rollTicks).
	c.miners[p] = &mlMiner{vein: vein, nextRollIn: mining.FirstRollDelayTicks, nextAnimationIn: mlAnimTicks}
	return true
}

func (c *motherlodeCtx) stopMining(p *game.Player, resetAnimation bool) {
	if _, mining := c.miners[p]; !mining {
		return
	}
	delete(c.miners, p)
	if resetAnimation {
		p.PerformAnimation(game.ResetAnimationID, 0)
	}
}

// rollOre rolls what one pay-dirt washes into (determined when
// mined, not when cleaning). nuggets multiplies the golden
// nugget's chance.
func (c *motherlodeCtx) rollOre(level int, nuggets float64) string {
	for _, ore := range mlOres {
		if !ore.rolls {
			return ore.key
		}
		chance := mlSuccessChance(ore.low, ore.high, level)
		if ore.item == mlGoldenNugget {
			chance *= max(1, nuggets)
		}
		if level >= ore.level && c.randFloat() < chance {
			return ore.key
		}
	}
	return mlOres[len(mlOres)-1].key
}

func mlMultiplier(payload map[string]any) float64 {
	switch value := payload["multiplier"].(type) {
	case float64:
		return value
	case int:
		return float64(value)
	}
	return 1
}

func (c *motherlodeCtx) awardPayDirt(p *game.Player, vein *mlVein) {
	st := mlStateOf(p)
	nuggets := map[string]any{
		"player": p, "minigame": "motherlode-mine",
		"kind": "golden-nugget", "multiplier": 1,
	}
	c.emitEvent("minigame:chance", nuggets)
	st.held = append(st.held, c.rollOre(mlMiningLevel(p), mlMultiplier(nuggets)))
	mlSave(p, st)
	// The Rock golem, per pay-dirt, before the pay-dirt lands.
	c.emitEvent("pets:skilling-roll", &woodcutting.SkillingRollRequest{
		Player: p, Skill: game.SkillMining, PetBase: mlRockGolemBase,
	})
	inventory := p.Inventory()
	if inventory.GetAddableAmount(game.NewItem(mlPayDirt, 1)) > 0 {
		inventory.Add(game.NewItem(mlPayDirt, 1), true)
	} else {
		c.dropForPlayer(p, mlPayDirt, p.Location())
	}
	xp := &mining.XpMultiplierRequest{Player: p, Multiplier: 1}
	c.emitEvent("mining:xp-multiplier", xp)
	p.Skills().AddExperiences(game.SkillMining, int(mlPayDirtXP*xp.Multiplier))
	p.SendMessage("You manage to mine some pay-dirt.")
	if snd := richSenderOf(p); snd != nil {
		snd.SendSound(mlPayDirtSound, 0, 0)
	}
	if vein.depletesAt < 0 {
		if vein.upper {
			vein.depletesAt = c.now + int64(c.mlRandom(60, 67))
		} else {
			vein.depletesAt = c.now + int64(c.mlRandom(38, 45))
		}
	}
}

func (c *motherlodeCtx) tickMiner(p *game.Player, miner *mlMiner) {
	if !p.IsRegistered() || (p.MovementQueue() != nil && p.MovementQueue().Size() > 0) {
		c.stopMining(p, true)
		return
	}
	if message, refused := c.veinRefusal(p, miner.vein); refused {
		if message != "" {
			p.SendMessage(message)
		}
		c.stopMining(p, true)
		return
	}
	pickaxe := c.bestPickaxe(p)
	miner.nextAnimationIn--
	if miner.nextAnimationIn <= 0 {
		miner.nextAnimationIn = mlAnimTicks
		p.PerformAnimation(mlWallAnimation(pickaxe), 0)
	}
	miner.nextRollIn--
	if miner.nextRollIn > 0 {
		return
	}
	miner.nextRollIn = c.rollTicks(p, pickaxe)
	// The gem pre-roll first: a hit is that attempt's whole
	// result. See the header gap: Mining's answerer payload is
	// unexported, so this map is never answered today.
	gem := map[string]any{"player": p, "gem": false}
	c.emitEvent("mining:gem-roll", gem)
	if hit, _ := gem["gem"].(bool); hit {
		return
	}
	if c.randFloat() < mlSuccessChance(mlPayDirtLow, mlPayDirtHigh, mlMiningLevel(p)) {
		c.awardPayDirt(p, miner.vein)
	}
}

func (c *motherlodeCtx) tickVeins() {
	for _, vein := range c.veins {
		if vein.depletesAt >= 0 && c.now >= vein.depletesAt {
			c.depleteVein(vein)
		} else if vein.respawnsAt >= 0 && c.now >= vein.respawnsAt {
			c.respawnVein(vein)
		}
	}
	for p, miner := range c.miners {
		c.tickMiner(p, miner)
	}
}

// --- The washing machine (Machine.MotherlodeMine.js) ---

const (
	mlHopper        = 26674
	mlSack          = 26688
	mlBrokenStrut   = 26670
	mlFixedStrut    = 26669
	mlBrokenWheel   = 26672
	mlFixedWheel    = 26671
	mlWaterfallFoam = 2016
	mlCentrepiece   = 10

	mlStrutRoundTicks = 97
	mlHammerAnimation = 3971
	mlHammerSound     = 1786
	mlHammerAnimTicks = 4

	mlWaterOverlay     = 10459
	mlWaterFoam        = 2018
	mlGroundDecoration = 22
	mlWaterTicks       = 3

	mlChannelTiles = 11
	mlDepositAnim  = 832
	mlDepositSound = 2496
	mlCleanedSound = 2739
	mlPercyTicks   = 6
)

var (
	mlLowerHopper         = game.Location{X: 3748, Y: 5672, Z: 0}
	mlUpperHopper         = game.Location{X: 3755, Y: 5677, Z: 0}
	mlUpperHopperApproach = game.Location{X: 3755, Y: 5676, Z: 0}
	mlChannelStart        = game.Location{X: 3748, Y: 5671, Z: 0}
)

type mlStrut struct {
	strut    game.Location
	wheel    game.Location
	foam     game.Location
	broken   bool
	breaksAt int64
	foamLoc  *game.GameObject
}

func mlNewStruts() []*mlStrut {
	return []*mlStrut{
		{strut: game.Location{X: 3742, Y: 5669, Z: 0}, wheel: game.Location{X: 3743, Y: 5668, Z: 0},
			foam: game.Location{X: 3743, Y: 5671, Z: 0}, broken: true, breaksAt: -1},
		{strut: game.Location{X: 3742, Y: 5663, Z: 0}, wheel: game.Location{X: 3743, Y: 5662, Z: 0},
			foam: game.Location{X: 3743, Y: 5665, Z: 0}, broken: true, breaksAt: -1},
	}
}

type mlBatch struct {
	ores  []string
	npc   *game.NPC
	tiles int // -1 until it appears at the channel top
}

type mlHammerWork struct {
	strut           *mlStrut
	nextAnimationIn int
}

var mlPercyOneBroken = []string{
	"We got us a jammed wheel!", "Ye'd better fix that wheel!", "Git yer hammer an' fix that wheel!",
}
var mlPercyBothBroken = []string{
	"That water ain't flowing!", "Both them wheels be jammed!", "Git yer hammer an' fix them wheels!",
}

// mlChannelWater is the channel's flowing-water overlays
// (tile, face), as captured.
func mlChannelWater() []struct {
	tile game.Location
	face int
} {
	var water []struct {
		tile game.Location
		face int
	}
	add := func(x, y, face int) {
		water = append(water, struct {
			tile game.Location
			face int
		}{game.Location{X: x, Y: y, Z: 0}, face})
	}
	for i := 0; i < 12; i++ {
		add(3743, 5660+i, 2)
	}
	add(3743, 5672, 3)
	for i := 0; i < 4; i++ {
		add(3744+i, 5672, 3)
	}
	for i := 0; i < 12; i++ {
		add(3748, 5661+i, 0)
	}
	for i := 0; i < 5; i++ {
		add(3744+i, 5660, 1)
	}
	return water
}

var mlChannelFoams = []struct {
	tile game.Location
	face int
}{
	{game.Location{X: 3744, Y: 5660, Z: 0}, 0},
	{game.Location{X: 3744, Y: 5672, Z: 0}, 2},
	{game.Location{X: 3748, Y: 5660, Z: 0}, 0},
	{game.Location{X: 3748, Y: 5671, Z: 0}, 3},
}

func (c *motherlodeCtx) isFlowing() bool {
	for _, strut := range c.struts {
		if !strut.broken {
			return true
		}
	}
	return false
}

func (c *motherlodeCtx) repairStrut(strut *mlStrut) {
	if broken := c.findLoc(mlBrokenStrut, strut.strut); broken != nil {
		c.swapLoc(broken, mlLoc(mlFixedStrut, strut.strut, mlCentrepiece, 0))
	}
	if wheel := c.findLoc(mlBrokenWheel, strut.wheel); wheel != nil {
		c.swapLoc(wheel, mlLoc(mlFixedWheel, strut.wheel, mlCentrepiece, 0))
	}
	strut.foamLoc = mlLoc(mlWaterfallFoam, strut.foam, mlCentrepiece, 1)
	if objects := c.objectManager(); objects != nil {
		objects.Register(strut.foamLoc, true)
	}
	strut.broken = false
	strut.breaksAt = c.now + int64(mlStrutRoundTicks*c.mlRandom(2, 4))
}

func (c *motherlodeCtx) breakStrut(strut *mlStrut) {
	if fixed := c.findLoc(mlFixedStrut, strut.strut); fixed != nil {
		c.swapLoc(fixed, mlLoc(mlBrokenStrut, strut.strut, mlCentrepiece, 0))
	}
	if wheel := c.findLoc(mlFixedWheel, strut.wheel); wheel != nil {
		c.swapLoc(wheel, mlLoc(mlBrokenWheel, strut.wheel, mlCentrepiece, 2))
	}
	if strut.foamLoc != nil {
		if objects := c.objectManager(); objects != nil {
			objects.Deregister(strut.foamLoc, true)
		}
	}
	strut.foamLoc = nil
	strut.broken = true
	strut.breaksAt = -1
}

// percyLines is the lines Percy picks from this tick, or nil when
// he's quiet.
func (c *motherlodeCtx) percyLines() []string {
	broken := false
	for _, strut := range c.struts {
		if strut.broken {
			broken = true
		}
	}
	if c.now%mlPercyTicks != 0 || !broken {
		return nil
	}
	if c.isFlowing() {
		return mlPercyOneBroken
	}
	return mlPercyBothBroken
}

func (c *motherlodeCtx) percySays(lines []string) {
	if c.npcs == nil {
		return
	}
	for _, npc := range c.npcs() {
		if npc != nil && npc.ContentID() == mlPercyNPC {
			npc.ForceChat(lines[c.pickIndex(len(lines))])
			return
		}
	}
}

func mlRepairChance(p *game.Player) float64 {
	level := 1
	if p.Skills() != nil {
		level = min(99, max(1, p.Skills().CurrentLevel(game.SkillSmithing)))
	}
	return 0.12 + (0.27-0.12)*float64(level-1)/98
}

func (c *motherlodeCtx) hammerStrut(event *plugins.ObjectInteractionEvent) bool {
	var strut *mlStrut
	for _, candidate := range c.struts {
		if candidate.strut == event.Location {
			strut = candidate
		}
	}
	if strut == nil {
		return false
	}
	if !strut.broken {
		return true
	}
	p := event.Player
	if !p.Inventory().Contains(mlHammer) {
		p.SendMessage("You need a hammer to repair the strut.")
		return true
	}
	c.hammering[p] = &mlHammerWork{strut: strut}
	return true
}

func (c *motherlodeCtx) tickHammering(p *game.Player, work *mlHammerWork) {
	strut := work.strut
	if !strut.broken || !p.IsRegistered() ||
		(p.MovementQueue() != nil && p.MovementQueue().Size() > 0) {
		delete(c.hammering, p)
		p.PerformAnimation(game.ResetAnimationID, 0)
		return
	}
	work.nextAnimationIn--
	if work.nextAnimationIn <= 0 {
		work.nextAnimationIn = mlHammerAnimTicks
		p.PerformAnimation(mlHammerAnimation, 10)
		if snd := richSenderOf(p); snd != nil {
			snd.SendSound(mlHammerSound, 0, 10)
		}
	}
	if c.randFloat() >= mlRepairChance(p) {
		return
	}
	c.repairStrut(strut)
	c.emitEvent("motherlode:strut-repaired", map[string]any{
		"player": p, "strut": [2]int{strut.strut.X, strut.strut.Y},
	})
	level := 1
	if p.Skills() != nil {
		level = p.Skills().MaxLevel(game.SkillSmithing)
	}
	p.Skills().AddExperiences(game.SkillSmithing, int(float64(level)*1.5))
}

// takeHeld is the ores of count deposited pay-dirt: those rolled
// as it was mined, then a roll now for any from elsewhere.
func (c *motherlodeCtx) takeHeld(p *game.Player, st *mlPlayerState, count int) []string {
	ores := append([]string(nil), st.held[:min(count, len(st.held))]...)
	st.held = append([]string(nil), st.held[min(count, len(st.held)):]...)
	for len(ores) < count {
		ores = append(ores, c.rollOre(mlMiningLevel(p), 1))
	}
	if p.Inventory().GetAmount(mlPayDirt) == 0 {
		st.held = nil
	}
	return ores
}

func (c *motherlodeCtx) deposit(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != mlHopper {
		return false
	}
	p := event.Player
	st := mlStateOf(p)
	if event.Location == mlUpperHopper && !st.upperHopper {
		if dm := p.GetDialogueManager(); dm != nil {
			dm.StartDialogues(game.NewDialogueChainBuilder().
				Add(game.NewNpcDialogue(0, mlMercyNPC,
					"I don't think you should be using that without speaking to Percy first.")).
				Add(game.NewEndDialogue(1)))
		}
		return true
	}
	held := p.Inventory().GetAmount(mlPayDirt)
	if held <= 0 {
		p.SendMessage("You don't have any pay-dirt to deposit.")
		return true
	}
	count := min(held, st.space())
	if count <= 0 {
		p.SendMessage("The sack is too full to hold any more pay-dirt. You should collect your ore first.")
		return true
	}
	p.Inventory().DeleteNumber(mlPayDirt, count)
	ores := c.takeHeld(p, &st, count)
	st.machine = append(st.machine, ores...)
	mlSave(p, st)
	p.PerformAnimation(mlDepositAnim, 0)
	if snd := richSenderOf(p); snd != nil {
		snd.SendSound(mlDepositSound, 0, 0)
	}
	c.queueBatch(p, ores)
	if count < held {
		p.SendMessage("The sack can't hold all of your pay-dirt, so you keep the rest.")
	}
	return true
}

// routeToHopper walks to the upper hopper's railing rather than
// to a side of it.
func (c *motherlodeCtx) routeToHopper(event *plugins.ObjectRouteEvent) {
	if event.ObjectID != mlHopper || event.Object == nil ||
		event.Object.Location() != mlUpperHopper {
		return
	}
	destination := mlUpperHopperApproach
	event.Destination = &destination
}

func (c *motherlodeCtx) queueBatch(p *game.Player, ores []string) {
	c.batches[p] = append(c.batches[p], &mlBatch{ores: ores, tiles: -1})
}

func (c *motherlodeCtx) spawnFloating() *game.NPC {
	if c.spawnNPC == nil {
		return nil
	}
	npc := c.spawnNPC(mlFloatingNPC, mlChannelStart, nil)
	if npc != nil {
		npc.SetScriptedMovement(true)
	}
	return npc
}

// cleanBatch: the batch reached the sack; its pay-dirt is ore
// now, with the bonus XP.
func (c *motherlodeCtx) cleanBatch(p *game.Player, batch *mlBatch) {
	if batch.npc != nil && c.removeNPC != nil {
		c.removeNPC(batch.npc)
	}
	st := mlStateOf(p)
	xp := 0
	for _, key := range batch.ores {
		index := -1
		for i, queued := range st.machine {
			if queued == key {
				index = i
				break
			}
		}
		if index < 0 {
			continue
		}
		st.machine = append(st.machine[:index], st.machine[index+1:]...)
		st.sack[key]++
		if ore, ok := mlOreByKey(key); ok {
			xp += ore.xp
		}
	}
	mlSave(p, st)
	if xp > 0 {
		p.Skills().AddExperiences(game.SkillMining, xp)
	}
	c.syncVarbits(p)
	if snd := richSenderOf(p); snd != nil {
		snd.SendSound(mlCleanedSound, 0, 30)
	}
	if st.sackTotal() >= st.capacity() {
		p.SendMessage("Some ore is ready to be collected from the sack. It's getting full.")
	} else {
		p.SendMessage("Some ore is ready to be collected from the sack.")
	}
}

func (c *motherlodeCtx) tickBatches() {
	flowing := c.isFlowing()
	for p, queue := range c.batches {
		kept := queue[:0]
		for _, batch := range queue {
			if batch.tiles < 0 {
				batch.tiles = 0
				batch.npc = c.spawnFloating()
				kept = append(kept, batch)
				continue
			}
			if !flowing {
				kept = append(kept, batch)
				continue
			}
			batch.tiles++
			if batch.npc != nil {
				batch.npc.SetLocation(game.Location{
					X: mlChannelStart.X, Y: mlChannelStart.Y - batch.tiles, Z: 0,
				})
			}
			if batch.tiles >= mlChannelTiles {
				c.cleanBatch(p, batch)
				continue
			}
			kept = append(kept, batch)
		}
		if len(kept) == 0 {
			delete(c.batches, p)
		} else {
			c.batches[p] = kept
		}
	}
}

// resumeMachine: on login, pay-dirt left in the machine carries
// on down the channel.
func (c *motherlodeCtx) resumeMachine(p *game.Player) {
	st := mlStateOf(p)
	if len(st.machine) > 0 && len(c.batches[p]) == 0 {
		c.queueBatch(p, append([]string(nil), st.machine...))
	}
}

func (c *motherlodeCtx) forgetMachine(p *game.Player) {
	for _, batch := range c.batches[p] {
		if batch.npc != nil && c.removeNPC != nil {
			c.removeNPC(batch.npc)
		}
	}
	delete(c.batches, p)
	delete(c.hammering, p)
}

// searchSack: nuggets first, then each ore into the free slots.
func (c *motherlodeCtx) searchSack(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != mlSack {
		return false
	}
	p := event.Player
	st := mlStateOf(p)
	if st.sackTotal() == 0 {
		if len(st.machine) > 0 {
			p.SendMessage("Your pay-dirt is still being cleaned.")
		} else {
			p.SendMessage("The sack is empty.")
		}
		return true
	}
	collected := 0
	for _, ore := range mlOres {
		stored := st.sack[ore.key]
		if stored == 0 {
			continue
		}
		inventory := p.Inventory()
		var take int
		if ore.item == mlGoldenNugget {
			if inventory.Contains(ore.item) || inventory.GetFreeSlots() > 0 {
				take = stored
			}
		} else {
			take = min(stored, inventory.GetFreeSlots())
		}
		if take == 0 {
			continue
		}
		if ore.item == mlGoldenNugget {
			inventory.Add(game.NewItem(ore.item, take), true)
			c.emitEvent("motherlode:nuggets", map[string]any{"player": p, "amount": take})
		} else {
			for i := 0; i < take; i++ {
				inventory.Add(game.NewItem(ore.item, 1), true)
			}
		}
		st.sack[ore.key] = stored - take
		collected += take
	}
	mlSave(p, st)
	c.syncVarbits(p)
	if collected == 0 {
		p.SendMessage("Your inventory is too full to hold any more ore.")
		return true
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, mlPayDirt, "You collect your ore from the sack.")).
			Add(game.NewEndDialogue(1)))
	}
	return true
}

func (c *motherlodeCtx) waterLocs() []*game.GameObject {
	var locs []*game.GameObject
	for _, water := range mlChannelWater() {
		locs = append(locs, mlLoc(mlWaterOverlay, water.tile, mlGroundDecoration, water.face))
	}
	for _, foam := range mlChannelFoams {
		locs = append(locs, mlLoc(mlWaterFoam, foam.tile, mlCentrepiece, foam.face))
	}
	return locs
}

func (c *motherlodeCtx) showWater() {
	if objects := c.objectManager(); objects != nil {
		for _, water := range c.waterLocs() {
			objects.Register(water, true)
		}
	}
	c.waterShown = true
}

func (c *motherlodeCtx) hideWater() {
	if objects := c.objectManager(); objects != nil {
		for _, water := range c.waterLocs() {
			if standing := objects.Get(water.ID(), water.Location()); standing != nil {
				objects.Deregister(standing, true)
			}
		}
	}
	c.waterShown = false
}

func (c *motherlodeCtx) startMachine() {
	for _, strut := range c.struts {
		c.repairStrut(strut)
	}
	c.showWater()
}

func (c *motherlodeCtx) tickMachine() {
	if !c.isFlowing() {
		if c.waterShown {
			c.hideWater()
		}
	} else if c.now%mlWaterTicks == 0 {
		c.showWater()
	}
	for _, strut := range c.struts {
		if !strut.broken && c.now >= strut.breaksAt {
			c.breakStrut(strut)
		}
	}
	if lines := c.percyLines(); lines != nil {
		c.percySays(lines)
	}
	for p, work := range c.hammering {
		c.tickHammering(p, work)
	}
	c.tickBatches()
}

// forceBreak is ::mlmstrut — breaks a working strut now.
func (c *motherlodeCtx) forceBreak(event *game.CommandEvent) bool {
	for _, strut := range c.struts {
		if !strut.broken {
			c.breakStrut(strut)
			return true
		}
	}
	if event.Player != nil {
		event.Player.SendMessage("Both struts are already broken.")
	}
	return true
}

// --- Rockfalls (Rockfalls.MotherlodeMine.js) ---

const (
	mlRockfallMineTicks = 2
	mlRockfallXP        = 10
	mlRockfallSound     = 3600
	mlFallingRock       = 645
	mlFallCycles        = 30
	mlFallEndHeight     = 25
	mlCrashSound        = 360
)

var mlRockfallIDs = map[int]bool{26679: true, 26680: true}

type mlCleared struct {
	object      plugins.GameObject
	collapsesAt int64
	landsAt     int64 // -1 until falling
}

type mlRockMiner struct {
	object  plugins.GameObject
	minedAt int64
}

// mlProjectileSender is the session projectile surface.
type mlProjectileSender interface {
	SendProjectile(start, end game.Location, offset, speed, projectileID int,
		startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

func (c *motherlodeCtx) mineRockfall(event *plugins.ObjectInteractionEvent) bool {
	if !mlRockfallIDs[event.ObjectID] {
		return false
	}
	p := event.Player
	pickaxe := c.bestPickaxe(p)
	if pickaxe == nil {
		p.SendMessage("You need a pickaxe to mine this rock.")
		return true
	}
	p.PerformAnimation(pickaxe.Animation, 0)
	c.rockMiners[p] = &mlRockMiner{object: event.Object, minedAt: c.now + mlRockfallMineTicks}
	return true
}

func (c *motherlodeCtx) clearRockfall(p *game.Player, object plugins.GameObject) {
	for _, entry := range c.cleared {
		if entry.object == object {
			return
		}
	}
	if objects := c.objectManager(); objects != nil && object != nil {
		objects.Deregister(object, true)
	}
	c.cleared = append(c.cleared, &mlCleared{
		object: object, collapsesAt: c.now + int64(c.mlRandom(78, 100)), landsAt: -1,
	})
	p.Skills().AddExperiences(game.SkillMining, mlRockfallXP)
	if object != nil {
		c.areaSound(mlRockfallSound, object.Location(), 0, 3)
	}
}

// collapseRockfall: the rocks start falling; they land a tick
// later.
func (c *motherlodeCtx) collapseRockfall(entry *mlCleared) {
	target := entry.object.Location()
	falls := []struct{ delay, height int }{{0, 1000}, {10, 900}}
	for _, p := range c.nearbyPlayers(target.X, target.Y, 0, mlViewDistance) {
		snd, _ := p.Session.(mlProjectileSender)
		if snd == nil {
			continue
		}
		for _, fall := range falls {
			source := game.Location{
				X: target.X + c.mlRandom(-2, 2),
				Y: target.Y + c.mlRandom(-2, 2), Z: 0,
			}
			snd.SendProjectile(source, target, 0, mlFallCycles, mlFallingRock,
				float64(fall.height)/4, float64(mlFallEndHeight)/4, 0, fall.delay, 0, 0, 0)
		}
	}
	c.areaSound(mlCrashSound, target, mlFallCycles, 2)
	entry.landsAt = c.now + 1
}

func (c *motherlodeCtx) landRockfall(entry *mlCleared) {
	target := entry.object.Location()
	if objects := c.objectManager(); objects != nil {
		objects.Register(entry.object, true)
	}
	neighbours := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	for _, p := range c.nearbyPlayers(target.X, target.Y, 0, 0) {
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{
				game.NewHitDamage(c.mlRandom(1, 4), game.HitMaskRed),
			})
		}
		for _, offset := range neighbours {
			tile := game.Location{X: target.X + offset[0], Y: target.Y + offset[1], Z: 0}
			clipping := int32(0)
			if c.regions != nil {
				clipping = c.regions.GetClipping(tile.X, tile.Y, 0)
			}
			if clipping == 0 {
				game.MovePlayerTo(p, tile)
				break
			}
		}
	}
}

func (c *motherlodeCtx) tickRockfalls() {
	for p, mining := range c.rockMiners {
		if !p.IsRegistered() || (p.MovementQueue() != nil && p.MovementQueue().Size() > 0) {
			delete(c.rockMiners, p)
			continue
		}
		if c.now < mining.minedAt {
			continue
		}
		delete(c.rockMiners, p)
		p.PerformAnimation(game.ResetAnimationID, 0)
		c.clearRockfall(p, mining.object)
	}
	kept := c.cleared[:0]
	for _, entry := range c.cleared {
		switch {
		case entry.landsAt < 0 && c.now >= entry.collapsesAt:
			c.collapseRockfall(entry)
			kept = append(kept, entry)
		case entry.landsAt >= 0 && c.now >= entry.landsAt:
			c.landRockfall(entry)
		default:
			kept = append(kept, entry)
		}
	}
	c.cleared = kept
}

// --- Crates (Crates.MotherlodeMine.js) ---

// By tile: the item each crate holds and its found line.
var mlCrates = map[game.Location]struct {
	item  int
	found string
}{
	{X: 3752, Y: 5674, Z: 0}: {mlHammer, "You've found a hammer. How handy."},
	{X: 3756, Y: 5668, Z: 0}: {mlHammer, "You've found a hammer. How handy."},
	{X: 3752, Y: 5664, Z: 0}: {mlHammer, "You've found a hammer. How handy."},
	{X: 3758, Y: 5671, Z: 0}: {mlBronzePickaxe, "You've found a bronze pickaxe. How handy."},
	{X: 3755, Y: 5665, Z: 0}: {mlBronzePickaxe, "You've found a bronze pickaxe. How handy."},
	{X: 3753, Y: 5659, Z: 0}: {mlBronzePickaxe, "You've found a bronze pickaxe. How handy."},
}

func (c *motherlodeCtx) searchCrate(event *plugins.ObjectInteractionEvent) bool {
	crate, ok := mlCrates[event.Location]
	if !ok {
		return false
	}
	p := event.Player
	inventory := p.Inventory()
	if inventory.Contains(crate.item) {
		p.SendMessage("You search the crate but find nothing.")
		return true
	}
	if inventory.GetFreeSlots() <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	inventory.Add(game.NewItem(crate.item, 1), true)
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, crate.item, crate.found)))
	}
	return true
}

// --- Prospector Percy's unlocks ---

var mlPrices = map[string]int{"upperLevel": 100, "upperHopper": 50, "biggerSack": 200}

// The transcript steps that are the purchases: "You pay Percy N
// nuggets."
var mlPaySteps = map[string]string{
	"oc01u6": "upperLevel", "gj_wc0": "upperHopper", "percyBiggerSack": "biggerSack",
}

func mlNuggets(p *game.Player) int {
	return p.Inventory().GetAmount(mlGoldenNugget)
}

// percyCondition answers the transcript's "If the player ..."
// conditions.
func (c *motherlodeCtx) percyCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event.NpcID != mlPercyNPC {
		return nil
	}
	p := event.Player
	st := mlStateOf(p)
	owned := [3]bool{st.upperLevel, st.biggerSack, st.upperHopper}
	// A purchase's "has N nuggets" is false once it's owned: the
	// transcript can replay a menu after it.
	answers := map[string]bool{
		"If the player has none of the three upgrades unlocked:":                                             !owned[0] && !owned[1] && !owned[2],
		"If the player has only the upper level unlocked:":                                                   owned[0] && !owned[1] && !owned[2],
		"If the player has only the bigger sack unlocked:":                                                   !owned[0] && owned[1] && !owned[2],
		"If the player has both the upper level and bigger sack unlocked without the super hopper unlocked:": owned[0] && owned[1] && !owned[2],
		"If the player has the upper level, bigger sack, and super hopper unlocked:":                         owned[0] && owned[1] && owned[2],
		// The transcript says 54 here and 57 everywhere else; the
		// requirement is 57.
		"If the player has 100 nuggets and is at least level 54 Mining:": !owned[0] && mlNuggets(p) >= mlPrices["upperLevel"] &&
			mlBaseMiningLevel(p) >= mlUpperLevelLevel,
		"If the player is not at least level 57 Mining:": mlBaseMiningLevel(p) < mlUpperLevelLevel,
		"If the player does not have 100 nuggets:":       mlNuggets(p) < mlPrices["upperLevel"],
		"If the player has 200 nuggets:":                 !owned[1] && mlNuggets(p) >= mlPrices["biggerSack"],
		"If the player does not have 200 nuggets:":       mlNuggets(p) < mlPrices["biggerSack"],
		"If the player has 50 nuggets:":                  !owned[2] && mlNuggets(p) >= mlPrices["upperHopper"],
		"If the player doesn't have 50 nuggets:":         mlNuggets(p) < mlPrices["upperHopper"],
	}
	answer, ok := answers[event.Text]
	if !ok {
		return nil
	}
	return &answer
}

func (c *motherlodeCtx) buyUpgrade(p *game.Player, upgrade string) bool {
	st := mlStateOf(p)
	owned := map[string]bool{
		"upperLevel": st.upperLevel, "biggerSack": st.biggerSack, "upperHopper": st.upperHopper,
	}
	if owned[upgrade] || mlNuggets(p) < mlPrices[upgrade] {
		return false
	}
	p.Inventory().DeleteNumber(mlGoldenNugget, mlPrices[upgrade])
	switch upgrade {
	case "upperLevel":
		st.upperLevel = true
	case "biggerSack":
		st.biggerSack = true
	case "upperHopper":
		st.upperHopper = true
	}
	mlSave(p, st)
	c.syncVarbits(p)
	return true
}

// percyPays: "You pay Percy N nuggets." is where each purchase
// happens.
func (c *motherlodeCtx) percyPays(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.NPCID != mlPercyNPC || event.Kind != "message" {
		return
	}
	if upgrade, ok := mlPaySteps[event.StepID]; ok {
		c.buyUpgrade(event.Player, upgrade)
	}
}

// --- Clock, login/out, registration ---

func (c *motherlodeCtx) tick() {
	c.now++
	c.tickVeins()
	c.tickMachine()
	c.tickRockfalls()
}

func (c *motherlodeCtx) start() {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()
	c.spawnAllVeins()
	c.startMachine()
	c.everyTick(c.tick)
}

func attachMotherlodeMine(api *plugins.Api) {
	registerShared(api)
	c := motherlodeShared
	c.state = shared
	api.PersistAttribute(mlStateAttribute, map[string]any{
		"sack": map[string]any{}, "machine": []any{}, "held": []any{},
	})
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { c.start() })
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		c.resumeMachine(event.Player)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		c.stopMining(event.Player, false)
		c.forgetMachine(event.Player)
		delete(c.rockMiners, event.Player)
	})
	api.OnZoneEnter(mlMineZone, c.enterMine)
	api.OnZoneExit(mlMineZone, c.leaveMine)
	// Cave/Tunnel crawl and Dark tunnel are shortcuts/agility's
	// (see header); the ladder is claimed before generic Ladders.
	api.OnBeforeObjectInteraction(c.beforeObject)
	api.OnObjectInteractionNamed("Ladder", map[string]plugins.ObjectInteractionHandler{
		"Climb": c.climb,
	})
	api.OnObjectInteractionNamed("Ore vein", map[string]plugins.ObjectInteractionHandler{
		"Mine": c.mineVein,
	})
	api.OnObjectInteractionNamed("Rockfall", map[string]plugins.ObjectInteractionHandler{
		"Mine": c.mineRockfall,
	})
	api.OnObjectInteractionNamed("Hopper", map[string]plugins.ObjectInteractionHandler{
		"Deposit": c.deposit,
	})
	api.OnObjectRoute(c.routeToHopper)
	api.OnObjectInteractionNamed("Sack", map[string]plugins.ObjectInteractionHandler{
		"Search": c.searchSack,
	})
	api.OnObjectInteractionNamed("Empty sack", map[string]plugins.ObjectInteractionHandler{
		"Search": c.searchSack,
	})
	api.OnObjectInteractionNamed("Broken strut", map[string]plugins.ObjectInteractionHandler{
		"Hammer": c.hammerStrut,
	})
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Search": c.searchCrate,
	})
	api.OnNpcDialogueCondition(c.percyCondition)
	api.OnCustomEvent(plugins.NpcDialogueActionEventName, c.percyPays)
	api.RegisterCommand("mlmstrut", c.forceBreak, game.RightsDeveloper,
		"Break a Motherlode Mine strut")
}

// MotherlodeMinePlugin is the MotherlodeMine plugin value.
var MotherlodeMinePlugin = plugins.Plugin{
	Name:        "MotherlodeMine",
	Description: "Motherlode Mine: mining pay-dirt, washing it in Prospector Percy's machine and collecting ore from the sack, with its HUD.",
	Members:     true,
	Register:    attachMotherlodeMine,
}
