package hunter

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Traps.Hunter.js — the trap families (bird snare, box trap,
// deadfall, net trap, magic box, monkey boulder, rabbit snare,
// pitfall): lay/check/dismantle/reset/investigate/build, bait,
// lure-interval, rewards event. Citations are line numbers in
// Traps.Hunter.js; the trap/creature rows come from
// s.tables (Data.Hunter.js:12-77, transcribed in data.go).

// Trap timer constants (Traps.Hunter.js:7-30).
const (
	trapTimerScript       = 5474
	trapTimerID           = 4
	trapTimerIdleColour   = 16765184
	trapTimerCaughtColour = 2031427
	trapTimerFailedColour = 16711696
	trapClosingTicks      = 2
	trapResetLayTicks     = 3
	trapDismantleSound    = 2632
	trapNetSoundDelay     = 25
	trapSoundRadius       = 5
	trapLureTicks         = 5
	trapPitIdleValue      = 1
	trapPitClosingValue   = 2
	trapPitCaughtValue    = 3
	trapPitIdleTicks      = 300
	trapPitCaughtTicks    = 140
	trapCoordTimerScript  = 5478
	trapClearTimerScript  = 6678
	trapExpireTicks       = 100
)

// hunterTrap is one laid trap (Traps.Hunter.js lay, :197-215):
// the player, kind, tile, private area, base loc (tree /
// boulder / pit, nil for item traps), spawned locs, state,
// expiry, next lure tick, lured NPC, bait, smoke, rewards.
type hunterTrap struct {
	player    *game.Player
	kind      string
	location  game.Location
	area      *game.PrivateArea
	base      *game.GameObject
	objects   []*game.GameObject
	state     string
	expires   int64
	next      int64
	npc       *game.NPC
	bait      *trapBait
	smoked    bool
	rewards   []itemAmount
	xp        float64
	hasXP     bool
	creature  *CreatureRow
	closing   *trapClosing
	luredAt   int64
	luredFrom game.Location
	setting   *game.GameObject
}

// trapBait is a trap's bait (Traps.Hunter.js bait, :397-423).
type trapBait struct {
	id     int
	amount int
	baits  map[int]int // creature NPC id -> its preferred bait item
}

// trapClosing is a trap mid-close (Traps.Hunter.js attempt,
// :457-475): the catch resolves at due.
type trapClosing struct {
	due      int64
	success  bool
	creature *CreatureRow
}

// hunterRewardsRequest is the "hunter:rewards" answerable
// request (Traps.Hunter.js rewardsFor, :540-545).
type hunterRewardsRequest struct {
	Player  *game.Player
	Kind    string
	NPCID   int
	Rewards []itemAmount
	XP      float64
}

// hunterLureIntervalRequest is the "hunter:lure-interval"
// answerable request (Traps.Hunter.js lureInterval, :548-552).
type hunterLureIntervalRequest struct {
	Player *game.Player
	Kind   string
	Ticks  int
}

// --- shared small seams (used by the other Worker B files) ---
// hunterSendVarbit, hunterItemID, hunterNPCID and minInt
// live in catching.go (Worker C); this file adds only the
// loc resolver and the object conversion.

// hunterSendClientScript sends a client script when the
// session supports it.
func hunterSendClientScript(p *game.Player, scriptID int, args ...game.ClientScriptArg) {
	if p == nil || p.Session == nil {
		return
	}
	if w, ok := p.Session.(interface {
		SendClientScript(scriptID int, args ...game.ClientScriptArg)
	}); ok {
		w.SendClientScript(scriptID, args...)
	}
}

// hunterSound plays a direct sound effect to the player
// (the agility sound precedent, seams.go:170).
func hunterSound(p *game.Player, id, delay int) {
	if p == nil || id <= 0 {
		return
	}
	game.SendSoundEffect(p, id, 1, delay, 1)
}

// hunterAreaSound plays a sound at a tile for nearby players
// (the agility areaSound precedent, seams.go:180).
func hunterAreaSound(source *game.Player, id int, at game.Location, radius int) {
	if source == nil || id <= 0 {
		return
	}
	game.PlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: id, X: at.X, Y: at.Y, Level: at.Z, Radius: radius, Source: source,
	})
}

// hunterProjectileSender is the session surface for a
// tile-to-tile projectile (game.ProjectileSender).
type hunterProjectileSender interface {
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

// hunterSendProjectile sends a projectile to one viewer when
// the session supports it.
func hunterSendProjectile(p *game.Player, start, end game.Location, speed, graphic int) {
	if p == nil || p.Session == nil {
		return
	}
	if w, ok := p.Session.(hunterProjectileSender); ok {
		w.SendProjectile(start, end, 0, speed, graphic, 0, 0, -1, 0, 0, 0, 0)
	}
}

// hunterLocID resolves a TS enum key / gameval name to a
// loc id (the tables.go loc() resolver shape); -1 when
// unresolvable.
func (s *shared) hunterLocID(name string) int {
	if !s.tablesOK() || s.tables.defs == nil || name == "" {
		return -1
	}
	lower := strings.ToLower(name)
	if id, ok, _ := s.tables.defs.GetLocId(lower); ok && id > 0 {
		return id
	}
	if gv, ok := locGamevals[lower]; ok {
		if id, ok, _ := s.tables.defs.GetLocId(gv); ok && id > 0 {
			return id
		}
	}
	return -1
}

// gameObjectOf converts a plugin GameObject event value to
// the concrete *game.GameObject (the firemaking handlers
// precedent); nil when it is not one.
func gameObjectOf(obj plugins.GameObject) *game.GameObject {
	if concrete, ok := obj.(*game.GameObject); ok {
		return concrete
	}
	return nil
}

// creatureNPCID answers a creature row's NPC id by its TS key.
func (s *shared) creatureNPCID(key string) int {
	if !s.tablesOK() {
		return -1
	}
	for _, row := range s.tables.Creatures {
		if row.Key == key {
			return row.NPC
		}
	}
	return -1
}

// trapRow answers a trap family's row, or nil.
func (s *shared) trapRow(kind string) *TrapRow {
	if !s.tablesOK() {
		return nil
	}
	return s.tables.Traps[kind]
}

// ensureTrapState allocates the trap state map.
func (s *shared) ensureTrapState() {
	if s.trapState == nil {
		s.trapState = &trapState{}
	}
	if s.trapState.traps == nil {
		s.trapState.traps = map[*hunterTrap]bool{}
	}
}

// --- registration ---

// registerTraps wires the Traps hooks
// (Hunter.plugin.js:64-66, 72-75, 79-81). It also wires the
// pouch handlers: hunter.go's register() has no
// registerPouches call (Worker A wrote the registrar list
// before pouches.go existed), so registerTraps — the first
// Worker B registrar to run — calls it; see pouches.go.
func (s *shared) registerTraps(api *plugins.Api) {
	s.ensureTrapState()
	for _, name := range []string{"Bird snare", "Box trap", "Rabbit snare"} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Lay": s.trapActivate,
		}, nil)
	}
	api.OnItemActionNamed("Magic box", map[string]plugins.ItemActionHandler{
		"Activate": s.trapActivate,
	}, nil)
	for _, name := range []string{"Bird snare", "Box trap", "Shaking box", "Magic box", "Magic box failed",
		"Deadfall", "Boulder", "Large boulder", "Net trap", "Young tree", "Collapsed trap"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Check":       s.trapCheck,
			"Retrieve":    s.trapCheck,
			"Dismantle":   s.dismantle,
			"Deactivate":  s.trapDismantle,
			"Reset":       s.trapReset,
			"Investigate": s.trapInvestigate,
			"Set-trap":    s.trapBuild,
			"Trap":        s.trapBuild,
		})
	}
	api.OnObjectInteractionNamed("Rabbit snare", map[string]plugins.ObjectInteractionHandler{
		"Check":     s.trapCheck,
		"Dismantle": s.trapDismantle,
		"Reset":     s.trapReset,
	})
	ids := []int{}
	for _, kind := range []string{"bird", "box", "magic", "rabbit"} {
		if row := s.trapRow(kind); row != nil && row.Item > 0 {
			ids = append(ids, row.Item)
		}
	}
	if len(ids) > 0 {
		api.OnGroundItemClick(ids, 4, s.trapGroundActivate)
	}
	s.registerPouches(api)
}

// trapCheck is Traps.check (Traps.Hunter.js:379).
func (s *shared) trapCheck(event *plugins.ObjectInteractionEvent) bool {
	return s.trapCollect(event, false, true)
}

// trapDismantle is Traps.dismantle (Traps.Hunter.js:380).
func (s *shared) trapDismantle(event *plugins.ObjectInteractionEvent) bool {
	return s.trapCollect(event, false, false)
}

// trapReset is Traps.reset (Traps.Hunter.js:381).
func (s *shared) trapReset(event *plugins.ObjectInteractionEvent) bool {
	return s.trapCollect(event, true, false)
}

// --- lookup ---

// findTrap answers the trap owning one of the objects at the
// clicked loc (Traps.Hunter.js find, :40-44).
func (s *shared) findTrap(object *game.GameObject) *hunterTrap {
	if object == nil || s.trapState == nil {
		return nil
	}
	for trap := range s.trapState.traps {
		if trap.area != object.PrivateArea() {
			continue
		}
		for _, o := range trap.objects {
			if o.Location() == object.Location() {
				return trap
			}
		}
	}
	return nil
}

// ownedTrap answers the trap at the object when it belongs
// to the player (Traps.Hunter.js owned, :46-52).
func (s *shared) ownedTrap(p *game.Player, object *game.GameObject) *hunterTrap {
	trap := s.findTrap(object)
	if trap == nil {
		return nil
	}
	if trap.player != p {
		p.SendMessage("This isn't your trap.")
		return nil
	}
	for _, o := range trap.objects {
		if o.ID() == object.ID() && o.Location() == object.Location() {
			return trap
		}
	}
	return nil
}

// trapLimit is Traps.limit (Traps.Hunter.js:54-60): rabbits
// cap by level; a family with a Max caps there; otherwise the
// level formula (two traps from level 1 — the Wilderness +1
// has no Go seam, so the bonus is not applied; see the
// report).
func (s *shared) trapLimit(p *game.Player, kind string) int {
	if kind == "rabbit" {
		return minInt(5, maxInt(2, 1+level(p, game.SkillHunter)/20))
	}
	if def := s.trapRow(kind); def != nil && def.Max > 0 {
		return def.Max
	}
	return minInt(5, maxInt(2, 1+level(p, game.SkillHunter)/20))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// trapMaterials answers a family's lay materials
// (Traps.Hunter.js materials, :62-69).
func (s *shared) trapMaterials(def *TrapRow, p *game.Player) []itemAmount {
	if def == nil {
		return nil
	}
	if len(def.Inputs) > 0 {
		out := make([]itemAmount, 0, len(def.Inputs))
		for _, in := range def.Inputs {
			out = append(out, itemAmount{ID: in.Item, Amount: in.Amount})
		}
		return out
	}
	if def.Tree > 0 {
		return []itemAmount{
			{ID: s.hunterItemID("ROPE"), Amount: 1},
			{ID: s.hunterItemID("SMALL_FISHING_NET"), Amount: 1},
		}
	}
	if def.Logs {
		for _, key := range []string{"LOGS", "OAK_LOGS", "WILLOW_LOGS", "TEAK_LOGS", "MAPLE_LOGS", "MAHOGANY_LOGS", "YEW_LOGS", "MAGIC_LOGS"} {
			if id := s.hunterItemID(key); id > 0 && p != nil && p.Inventory().Contains(id) {
				return []itemAmount{{ID: id, Amount: 1}}
			}
		}
		return []itemAmount{{ID: s.hunterItemID("LOGS"), Amount: 1}}
	}
	return []itemAmount{{ID: def.Item, Amount: 1}}
}

// boxTrapsUnlocked is Traps.boxTrapsUnlocked
// (Traps.Hunter.js:78-83): Eagles' Peak stage 6+ (the
// questComplete ">= 2" fallback would let stages 2-5
// through, so the stage alone decides).
func (s *shared) boxTrapsUnlocked(p *game.Player) bool {
	return s.questStage(p, "eagles_peak") >= 6
}

// canLay is Traps.canLay (Traps.Hunter.js:85-115). The
// map-occupancy read (MapObjects.getType /
// RegionManager.blocked / MapObjects.exists) has no Go seam,
// so a tile that is already occupied is not refused here —
// see the report.
func (s *shared) canLay(p *game.Player, kind string, location game.Location, base *game.GameObject, ground *game.ItemOnGround) bool {
	def := s.trapRow(kind)
	if def == nil {
		return false
	}
	required := def.Level
	if kind == "pit" && base != nil {
		if pitCreature := s.pitCreature(base); pitCreature != nil {
			required = pitCreature.Level
		}
	}
	if !active(p) || !requireLevel(p, required, game.SkillHunter) {
		return false
	}
	if def.Knife && !s.hasTool(p, s.tables.KnifeIDs[0]) {
		p.SendMessage(firstNonEmpty(def.Refusal, "You need a knife and logs to build this trap."))
		return false
	}
	s.ensureTrapState()
	mine := []*hunterTrap{}
	for trap := range s.trapState.traps {
		if trap.player == p {
			mine = append(mine, trap)
		}
	}
	count := 0
	if def.Max > 0 {
		for _, t := range mine {
			if t.kind == kind {
				count++
			}
		}
	} else {
		for _, t := range mine {
			if row := s.trapRow(t.kind); row == nil || row.Max == 0 {
				count++
			}
		}
	}
	max := s.trapLimit(p, kind)
	if count >= max {
		if max == 1 {
			p.SendMessage("You may set up only one trap at a time at your Hunter level.")
		} else {
			p.SendMessage(fmt.Sprintf("You may set up only %d traps at a time at your Hunter level.", max))
		}
		return false
	}
	if base != nil && s.findTrap(base) != nil {
		p.SendMessage("You can't set up a trap here.")
		return false
	}
	if kind == "monkey" && (!s.hasTool(p, s.hunterItemID("KRUK_MONKEY_GREEGREE")) || !s.questComplete(p, "monkey_madness_ii")) {
		p.SendMessage("You need Monkey Madness II and a Kruk monkey greegree to hunt here.")
		return false
	}
	if kind == "box" && !s.boxTrapsUnlocked(p) {
		p.SendMessage("You need to learn how to use box traps from Nickolaus during Eagles' Peak.")
		return false
	}
	if ground != nil {
		return true
	}
	if !s.exchange(p, s.trapMaterials(def, p), nil, false) {
		p.SendMessage(firstNonEmpty(def.Refusal, "You don't have the materials to set this trap."))
		return false
	}
	return true
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// pitCreature answers the pit creature whose caught loc a
// pit base transforms into (Traps.Hunter.js canLay, :87-88).
func (s *shared) pitCreature(base *game.GameObject) *CreatureRow {
	if base == nil || !s.tablesOK() || s.tables.defs == nil {
		return nil
	}
	def := s.tables.defs.GetObject(base.ID())
	if def == nil {
		return nil
	}
	for _, row := range s.tables.Creatures {
		if row.Trap != "pit" {
			continue
		}
		for _, id := range def.Transforms {
			if id == row.Caught {
				return row
			}
		}
	}
	return nil
}

// pitBaseTransforms answers whether a pit base's transforms
// include the given caught loc (Traps.Hunter.js:460).
func (s *shared) pitBaseTransforms(base *game.GameObject, caught int) bool {
	if base == nil || !s.tablesOK() || s.tables.defs == nil {
		return false
	}
	def := s.tables.defs.GetObject(base.ID())
	if def == nil {
		return false
	}
	for _, id := range def.Transforms {
		if id == caught {
			return true
		}
	}
	return false
}

// --- object plumbing ---

// spawnTrapObject registers a trap loc and records it
// (Traps.Hunter.js spawn, :117-122).
func (s *shared) spawnTrapObject(trap *hunterTrap, id int, location game.Location, typ, face int) *game.GameObject {
	object := game.NewGameObject(id, location, typ, face, trap.area)
	if s.addObject != nil {
		s.addObject(object, true)
	}
	trap.objects = append(trap.objects, object)
	return object
}

// varbitPit reports whether the trap is a map pit whose
// state the owner's varbit draws (Traps.Hunter.js:125-127).
func (s *shared) varbitPit(trap *hunterTrap) bool {
	return trap != nil && trap.kind == "pit" && trap.base != nil && s.pitVarbit(trap.base) != -1
}

// pitVarbit answers a pit base's transform varbit
// (Traps.Hunter.js pitVarbit, :129-131).
func (s *shared) pitVarbit(base *game.GameObject) int {
	if base == nil || !s.tablesOK() || s.tables.defs == nil {
		return -1
	}
	if def := s.tables.defs.GetObject(base.ID()); def != nil {
		return def.TransformVarbit
	}
	return -1
}

// pitCoordinate packs a pit base's coord for the coord-timer
// scripts (Traps.Hunter.js pitCoordinate, :133-136).
func pitCoordinate(trap *hunterTrap) int {
	at := trap.base.Location()
	return (at.Z << 28) | (at.X << 14) | at.Y
}

// setPitState moves a varbit pit to a state
// (Traps.Hunter.js setPitState, :143-155).
func (s *shared) setPitState(trap *hunterTrap, state string, creature *CreatureRow, value int) {
	trap.objects = []*game.GameObject{trap.base}
	trap.state = state
	trap.creature = creature
	switch state {
	case "idle":
		trap.expires = s.tick + trapPitIdleTicks
	case "caught":
		trap.expires = s.tick + trapPitCaughtTicks
	}
	hunterSendVarbit(trap.player, s.pitVarbit(trap.base), value)
	hunterSendClientScript(trap.player, trapClearTimerScript, game.ClientScriptInt(pitCoordinate(trap)))
	colour, ok := map[string]int{"idle": trapTimerIdleColour, "caught": trapTimerCaughtColour, "failed": trapTimerFailedColour}[state]
	if (state == "idle" || state == "caught") && ok {
		hunterSendClientScript(trap.player, trapCoordTimerScript, game.ClientScriptInt(pitCoordinate(trap)),
			game.ClientScriptInt(trapTimerID), game.ClientScriptInt(int(trap.expires-s.tick+1)),
			game.ClientScriptInt(colour), game.ClientScriptInt(1))
	}
}

// setTrapState moves a trap to a state
// (Traps.Hunter.js setState, :157-178).
func (s *shared) setTrapState(trap *hunterTrap, state string, creature *CreatureRow, animatedID int) {
	if s.varbitPit(trap) {
		value := trapPitIdleValue
		switch state {
		case "closing":
			value = trapPitClosingValue
		case "caught":
			value = trapPitCaughtValue
		}
		s.setPitState(trap, state, creature, value)
		return
	}
	for _, object := range trap.objects {
		s.removeObject(object)
	}
	trap.objects = nil
	trap.state = state
	trap.creature = creature
	trap.expires = s.tick + trapExpireTicks
	def := s.trapRow(trap.kind)
	id := animatedID
	if id <= 0 {
		switch state {
		case "caught":
			if creature != nil {
				id = creature.Caught
			}
		case "failed":
			if def != nil {
				id = def.Fail
			}
		default:
			if def != nil {
				id = def.Idle
			}
		}
	}
	base := trap.base
	if def != nil && def.Tree > 0 && state == "idle" {
		s.spawnTrapObject(trap, def.IdleTree, base.Location(), base.Type(), base.Face())
		s.spawnTrapObject(trap, id, s.netTile(trap), base.Type(), base.Face())
	} else if def != nil && def.Tree > 0 {
		tree, net := base.Location(), s.netTile(trap)
		loc := game.Location{X: minInt(tree.X, net.X), Y: minInt(tree.Y, net.Y), Z: tree.Z}
		s.spawnTrapObject(trap, id, loc, base.Type(), base.Face())
	} else if id > 0 {
		typ, face := 10, 0
		if base != nil {
			typ, face = base.Type(), base.Face()
		}
		s.spawnTrapObject(trap, id, trap.location, typ, face)
	}
	s.sendTrapTimer(trap)
}

// netTile is a net trap's net tile (Traps.Hunter.js netTile,
// :181-184).
func (s *shared) netTile(trap *hunterTrap) game.Location {
	dirs := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	d := dirs[trap.base.Face()&3]
	at := trap.base.Location()
	return game.Location{X: at.X + d[0], Y: at.Y + d[1], Z: at.Z}
}

// trapTile is where a trap's sounds play and its items fall
// (Traps.Hunter.js trapTile, :187-190).
func (s *shared) trapTile(trap *hunterTrap) game.Location {
	if def := s.trapRow(trap.kind); def != nil && def.Tree > 0 && trap.base != nil {
		return s.netTile(trap)
	}
	if len(trap.objects) > 0 {
		return trap.objects[len(trap.objects)-1].Location()
	}
	return trap.location
}

// sendTrapTimer draws the trap's overlay timer
// (Traps.Hunter.js sendTimer, :192-198).
func (s *shared) sendTrapTimer(trap *hunterTrap) {
	colour, ok := map[string]int{"idle": trapTimerIdleColour, "caught": trapTimerCaughtColour, "failed": trapTimerFailedColour}[trap.state]
	if !ok || len(trap.objects) == 0 {
		return
	}
	object := trap.objects[len(trap.objects)-1]
	at := object.Location()
	coordinate := (at.Z << 28) | (at.X << 14) | at.Y
	hunterSendClientScript(trap.player, trapTimerScript, game.ClientScriptInt(coordinate),
		game.ClientScriptInt(object.ID()), game.ClientScriptInt(object.Type()), game.ClientScriptInt(trapTimerID),
		game.ClientScriptInt(int(trap.expires-s.tick+1)), game.ClientScriptInt(colour), game.ClientScriptInt(1))
}

// trapSound plays a trap's area sound (Traps.Hunter.js
// trapSound, :200-203).
func (s *shared) trapSound(trap *hunterTrap, soundID int, at ...game.Location) {
	if soundID <= 0 {
		return
	}
	tile := s.trapTile(trap)
	if len(at) > 0 {
		tile = at[0]
	}
	hunterAreaSound(trap.player, soundID, tile, trapSoundRadius)
}

// --- laying ---

// lay lays a trap (Traps.Hunter.js lay, :213-280). The
// ground-item form places the trap item on the floor until
// the loc replaces it; a base form turns the base into its
// setting loc first. The post-lay step-aside walk and the
// setting loc's object animation have no Go seam, so the
// player stays put and the setting loc is silent — see the
// report.
func (s *shared) lay(p *game.Player, kind string, location game.Location, base *game.GameObject, ground *game.ItemOnGround, layTicks int, lead int) {
	if !s.tablesOK() {
		return
	}
	if base != nil {
		if !s.nearbyObject(p, base, 2) || !s.canLay(p, kind, location, base, ground) {
			return
		}
	} else if distance(p.Location(), location) > 2 || !s.canLay(p, kind, location, base, ground) {
		return
	}
	def := s.trapRow(kind)
	if def == nil {
		return
	}
	ticks := layTicks
	if ticks <= 0 {
		ticks = def.LayTicks
	}
	if ticks <= 0 {
		ticks = 3
	}
	placed := ground
	var setting *game.GameObject
	restore := func() {
		if setting == nil {
			return
		}
		s.removeObject(setting)
		setting = nil
		if base != nil && s.addObject != nil {
			s.addObject(base, true)
		}
	}
	announce := func() {
		if def.LaySound > 0 && kind != "pit" {
			if def.LayAreaSound {
				hunterAreaSound(p, def.LaySound, location, trapSoundRadius)
			} else {
				hunterSound(p, def.LaySound, 0)
			}
		}
		if msg := def.LayMessage; msg != "" {
			p.SendTypedMessage(protocol.ChatTypeSpam, msg, "")
		} else if def.Item > 0 {
			p.SendTypedMessage(protocol.ChatTypeSpam, "You begin setting up the trap.", "")
		}
	}
	var stepRun func()
	if lead > 0 {
		stepRun = func() {
			p.PerformAnimation(def.Animation, 0)
			announce()
		}
	}
	anim := def.Animation
	if lead > 0 {
		anim = -1
	}
	finish := func() {
		restore()
		if !s.canLay(p, kind, location, base, placed) {
			return
		}
		if placed != nil {
			if s.deregisterGroundItem != nil {
				s.deregisterGroundItem(placed)
			}
			if placed.Amount > 1 {
				s.drop(p, []itemAmount{{ID: placed.ItemID, Amount: placed.Amount - 1}}, location, p.PrivateArea())
			}
		} else if !s.exchange(p, s.trapMaterials(def, p), nil, true) {
			return
		}
		trap := &hunterTrap{
			player: p, kind: kind, location: location, area: p.PrivateArea(), base: base,
			state: "idle", expires: s.tick + trapExpireTicks,
			next: s.tick + int64(lureTicksOf(def)),
		}
		if kind != "rabbit" && kind != "pit" && !def.NoSmoke {
			if salt := s.hunterItemID("ANTI_ODOUR_SALT"); salt > 0 && p.Inventory().Contains(salt) &&
				s.exchange(p, []itemAmount{{ID: salt, Amount: 1}}, nil, true) {
				trap.smoked = true
			}
		}
		s.ensureTrapState()
		s.trapState.traps[trap] = true
		if base != nil && !s.varbitPit(trap) && s.deregisterObject != nil {
			s.deregisterObject(base, true)
		}
		s.setTrapState(trap, "idle", nil, 0)
		if def.Item > 0 {
			p.PerformAnimation(def.Animation, 0)
		}
		if kind == "pit" {
			hunterSound(p, def.LaySound, 0)
		}
	}
	opts := []beginOption{withReset(!def.KeepsAnimation)}
	if stepRun != nil {
		opts = append(opts, withStep(lead, stepRun))
	}
	if !s.begin(p, ticks+lead, anim, finish, restore, opts...) {
		return
	}
	if placed == nil && def.Item > 0 {
		if s.exchange(p, []itemAmount{{ID: def.Item, Amount: 1}}, nil, true) && s.registerGroundItem != nil {
			placed = game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username, location, def.Item, 1, nil, false, -1, false, nil)
			s.registerGroundItem(placed)
		}
	}
	if base != nil && def.Setting > 0 {
		if s.deregisterObject != nil {
			s.deregisterObject(base, true)
		}
		setting = game.NewGameObject(def.Setting, base.Location(), base.Type(), base.Face(), base.PrivateArea())
		if s.addObject != nil {
			s.addObject(setting, true)
		}
	}
	if lead <= 0 {
		announce()
	}
}

func lureTicksOf(def *TrapRow) int {
	if def == nil {
		return trapLureTicks
	}
	if def.LureTicks > 0 {
		return def.LureTicks
	}
	return trapLureTicks
}

// --- removal ---

// releasePrey frees a trap's lured NPC (Traps.Hunter.js
// releasePrey, :282-287).
func (s *shared) releasePrey(trap *hunterTrap) {
	if trap.npc != nil && s.reserved[trap.npc] {
		delete(s.reserved, trap.npc)
		trap.npc.MovementQueue().Reset(true)
	}
	trap.npc = nil
}

// removeTrap removes a trap and restores its base
// (Traps.Hunter.js remove, :289-302).
func (s *shared) removeTrap(trap *hunterTrap) {
	s.releasePrey(trap)
	if s.trapState != nil {
		delete(s.trapState.traps, trap)
	}
	if s.varbitPit(trap) {
		trap.objects = nil
		hunterSendVarbit(trap.player, s.pitVarbit(trap.base), 0)
		hunterSendClientScript(trap.player, trapClearTimerScript, game.ClientScriptInt(pitCoordinate(trap)))
		return
	}
	for _, object := range trap.objects {
		s.removeObject(object)
	}
	trap.objects = nil
	if trap.base != nil && s.addObject != nil {
		s.addObject(trap.base, true)
	}
}

// returnedItems answers what dismantling / collapse gives
// back (Traps.Hunter.js returnedItems, :304-310).
func (s *shared) returnedItems(trap *hunterTrap) []itemAmount {
	def := s.trapRow(trap.kind)
	if def == nil {
		return nil
	}
	var items []itemAmount
	if !def.Logs && len(def.Inputs) == 0 {
		items = append(items, s.trapMaterials(def, trap.player)...)
	}
	if trap.state == "caught" && trap.kind == "magic" {
		return items
	}
	if trap.bait != nil && trap.state != "caught" {
		items = append(items, itemAmount{ID: trap.bait.id, Amount: trap.bait.amount})
	}
	return items
}

// --- check / dismantle / reset ---

// trapCollect is Traps.collect (Traps.Hunter.js:322-360):
// check (a catch only), dismantle, or reset (lay again).
func (s *shared) trapCollect(event *plugins.ObjectInteractionEvent, reset, check bool) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	if s.findTrap(object) == nil {
		return false
	}
	trap := s.ownedTrap(p, object)
	if trap == nil || !s.nearbyObject(p, object, 2) {
		return true
	}
	if trap.state == "luring" || trap.state == "closing" {
		p.SendMessage("Wait until the creature has finished investigating your trap.")
		return true
	}
	if check && trap.state != "caught" {
		return true
	}
	var rewards []itemAmount
	if trap.state == "caught" {
		if trap.rewards == nil {
			trap.rewards = s.rewardsFor(p, trap)
		}
		rewards = trap.rewards
	}
	items := append(append([]itemAmount{}, s.returnedItems(trap)...), rewards...)
	if !s.catchExchange(p, nil, items, false) {
		s.catchRefusal(p, nil, items)
		return true
	}
	def := s.trapRow(trap.kind)
	if def == nil {
		return true
	}
	dismantleTicks := def.DismantleTicks
	if dismantleTicks <= 0 {
		dismantleTicks = 2
	}
	dismantleAnim := def.Dismantle
	if dismantleAnim <= 0 {
		dismantleAnim = animTake
	}
	finish := func() {
		if s.trapState == nil || !s.trapState.traps[trap] || s.ownedTrap(p, object) == nil ||
			!s.catchExchange(p, nil, items, true) {
			return
		}
		if trap.state == "caught" {
			xp := trap.creature.XP
			if trap.hasXP {
				xp = trap.xp
			}
			npcID := 0
			if trap.creature != nil {
				npcID = trap.creature.NPC
			}
			s.xp(p, xp, trap.kind, npcID, nil)
		}
		kind, location, base := trap.kind, trap.location, trap.base
		caught := trap.state == "caught"
		s.removeTrap(trap)
		if caught && def.CaughtDismantleAreaSound {
			s.trapSound(trap, firstInt(def.DismantleSound, trapDismantleSound))
		} else if !def.DismantleSoundFirst {
			hunterSound(p, firstInt(def.DismantleSound, trapDismantleSound), 0)
		}
		lines := s.dismantleLines(trap)
		start := 0
		if def.DismantleTicks == 1 {
			start = 1
		}
		for _, line := range lines[start:] {
			p.SendTypedMessage(protocol.ChatTypeSpam, line, "")
		}
		if reset {
			delay := def.ResetDelay
			if delay <= 0 {
				delay = trapResetLayTicks
			}
			s.begin(p, delay, -1, func() {
				s.lay(p, kind, location, base, nil, def.ResetLayTicks, def.ResetSettingLead)
			}, nil, withReset(!def.KeepsAnimation))
		}
	}
	if !s.begin(p, dismantleTicks, dismantleAnim, finish, nil, withReset(!def.KeepsAnimation)) {
		return true
	}
	if def.DismantleSoundFirst {
		delay := 0
		if trap.state == "caught" {
			delay = trapNetSoundDelay
		}
		hunterSound(p, trapDismantleSound, delay)
	}
	if def.DismantleTicks == 1 {
		p.SendTypedMessage(protocol.ChatTypeSpam, "You dismantle the trap.", "")
	}
	return true
}

func firstInt(a, b int) int {
	if a > 0 {
		return a
	}
	return b
}

// dismantleLines is Traps.dismantleLines
// (Traps.Hunter.js:362-369).
func (s *shared) dismantleLines(trap *hunterTrap) []string {
	if trap.state != "caught" || trap.creature == nil {
		return []string{"You dismantle the trap."}
	}
	if s.tablesOK() {
		if lines, ok := s.tables.CatchLines[trap.creature.NPC]; ok {
			return lines
		}
	}
	name := "creature"
	if s.tablesOK() && s.tables.defs != nil {
		if def := s.tables.defs.GetNpc(trap.creature.NPC); def != nil && def.Name != "" {
			name = def.Name
		} else if trap.creature.Key != "" {
			name = strings.ToLower(strings.ReplaceAll(trap.creature.Key, "_", " "))
		}
	}
	name = strings.ToLower(name)
	article := "a"
	if len(name) > 0 && strings.ContainsRune("aeiou", rune(name[0])) {
		article = "an"
	}
	suffix := "."
	if def := s.trapRow(trap.kind); def != nil && def.CaughtSuffix != "" {
		suffix = def.CaughtSuffix
	}
	return []string{"You dismantle the trap.", fmt.Sprintf("You've caught %s %s%s", article, name, suffix)}
}

// trapInvestigate is Traps.investigate
// (Traps.Hunter.js:383-388).
func (s *shared) trapInvestigate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	object := gameObjectOf(event.Object)
	if object == nil || s.findTrap(object) == nil {
		return false
	}
	if trap := s.ownedTrap(event.Player, object); trap != nil {
		baited := "It has no bait."
		if trap.bait != nil {
			baited = "It has been baited."
		}
		smoked := "Your scent lingers around it."
		if trap.smoked {
			smoked = "Its scent is masked."
		}
		event.Player.SendMessage(fmt.Sprintf("Your trap is %s. %s %s", trap.state, baited, smoked))
	}
	return true
}

// trapActivate is Traps.activate (Traps.Hunter.js:390-395):
// the Lay / Activate item action.
func (s *shared) trapActivate(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	for kind, def := range s.tables.Traps {
		if def.Item == event.ItemID {
			s.lay(event.Player, kind, event.Player.Location(), nil, nil, 0, 0)
			return true
		}
	}
	return false
}

// trapGroundActivate is Traps.groundActivate
// (Traps.Hunter.js:397-402): the op-4 ground-item Lay.
func (s *shared) trapGroundActivate(event *plugins.GroundItemClickEvent) bool {
	if event == nil || event.Player == nil || event.GroundItem == nil || !s.tablesOK() {
		return false
	}
	for kind, def := range s.tables.Traps {
		if def.Item == event.GroundItemID {
			s.lay(event.Player, kind, event.GroundItem.Position, nil, event.GroundItem, 0, 0)
			return true
		}
	}
	return false
}

// trapBuild is Traps.build (Traps.Hunter.js:404-411): the
// Set-trap / Trap object action on a young tree or boulder.
func (s *shared) trapBuild(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil || !s.tablesOK() {
		return false
	}
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	var kind string
	for key, def := range s.tables.Traps {
		if def.Tree > 0 && def.Tree == event.ObjectID {
			kind = key
			break
		}
	}
	if kind == "" {
		boulder14, boulder15, large := s.hunterLocID("BOULDER_14"), s.hunterLocID("BOULDER_15"), s.hunterLocID("LARGE_BOULDER")
		switch event.ObjectID {
		case boulder14, boulder15:
			kind = "deadfall"
		case large:
			kind = "monkey"
		}
	}
	if kind == "" {
		return false
	}
	s.lay(event.Player, kind, object.Location(), object, nil, 0, 0)
	return true
}

// --- bait ---

// trapBait is Traps.bait (Traps.Hunter.js:413-452), the
// item-on-object step of the object-use dispatch: it claims
// the use whenever the object is one of this player's traps.
func (s *shared) trapBait(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	if s.findTrap(object) == nil {
		return false
	}
	trap := s.ownedTrap(p, object)
	if trap == nil || trap.state != "idle" || !s.nearbyObject(p, object, 2) {
		return true
	}
	def := s.trapRow(trap.kind)
	if def == nil {
		return true
	}
	itemID := event.ItemID
	if itemID == s.hunterItemID("LIT_TORCH") || itemID == s.hunterItemID("BRUMA_TORCH") {
		if def.NoSmoke {
			p.SendMessage("Nothing interesting happens.")
			return true
		}
		trap.smoked = true
		p.PerformAnimation(animSmall, 0)
		p.SendMessage("You mask your scent with smoke.")
		return true
	}
	if itemID == s.hunterItemID("UNLIT_TORCH") {
		p.SendMessage("You must light the torch first.")
		return true
	}
	deadfallBaits := map[int]int{
		s.creatureNPCID("WILD_KEBBIT"):          s.hunterItemID("RAW_BEEF"),
		s.creatureNPCID("BARB_TAILED_KEBBIT"):   s.hunterItemID("RAW_RAINBOW_FISH"),
		s.creatureNPCID("PRICKLY_KEBBIT"):       s.hunterItemID("BARLEY"),
		s.creatureNPCID("SABRE_TOOTHED_KEBBIT"): s.hunterItemID("RAW_BEEF"),
		s.creatureNPCID("PYRE_FOX"):             s.hunterItemID("JERBOA_TAIL"),
	}
	boxBaits := map[int]int{
		s.creatureNPCID("CHINCHOMPA"):             s.hunterItemID("SPICY_TOMATO"),
		s.creatureNPCID("CARNIVOROUS_CHINCHOMPA"): s.hunterItemID("SPICY_MINCED_MEAT"),
		s.creatureNPCID("BLACK_CHINCHOMPA"):       s.hunterItemID("SPICY_MINCED_MEAT"),
	}
	accepted := false
	switch {
	case def.NoBait:
		accepted = false
	case def.Bait > 0:
		accepted = itemID == def.Bait
	case trap.kind == "magic":
		for _, bead := range []string{"RED_BEAD", "YELLOW_BEAD", "BLACK_BEAD", "WHITE_BEAD"} {
			if itemID == s.hunterItemID(bead) {
				accepted = true
			}
		}
	case trap.kind == "deadfall":
		for _, bait := range deadfallBaits {
			if itemID == bait {
				accepted = true
			}
		}
	case trap.kind == "box":
		for _, bait := range boxBaits {
			if itemID == bait {
				accepted = true
			}
		}
	}
	if !accepted {
		p.SendMessage("That isn't suitable bait for this trap.")
		return true
	}
	if trap.bait != nil {
		p.SendMessage("This trap is already baited.")
		return true
	}
	amount := 1
	if def.Bait > 0 {
		amount = 5
	}
	if !s.exchange(p, []itemAmount{{ID: itemID, Amount: amount}}, nil, true) {
		p.SendMessage(fmt.Sprintf("You need %d of that bait.", amount))
		return true
	}
	baits := map[int]int{}
	for k, v := range deadfallBaits {
		baits[k] = v
	}
	for k, v := range boxBaits {
		baits[k] = v
	}
	trap.bait = &trapBait{id: itemID, amount: amount, baits: baits}
	p.PerformAnimation(animSmall, 0)
	if trap.kind == "deadfall" {
		name := strings.ToLower(s.tables.itemName(itemID))
		p.SendMessage(fmt.Sprintf("You lay the %s beneath the deadfall as bait.", name))
	} else {
		p.SendMessage("You bait the trap.")
	}
	return true
}

// --- catching ---

// trapEligible is Traps.eligible (Traps.Hunter.js:454-463).
func (s *shared) trapEligible(trap *hunterTrap, npc *game.NPC, creature *CreatureRow) bool {
	if creature == nil || creature.Trap != trap.kind || !s.available(npc) ||
		npc.PrivateArea() != trap.area || level(trap.player, game.SkillHunter) < creature.Level {
		return false
	}
	if trap.kind == "box" && !s.boxTrapsUnlocked(trap.player) {
		return false
	}
	if trap.player.Location() == trap.location {
		return false
	}
	if trap.base != nil && trap.kind == "pit" && !s.pitBaseTransforms(trap.base, creature.Caught) {
		return false
	}
	if trap.kind == "deadfall" && (creature.NPC == s.creatureNPCID("PYRE_FOX")) != (trap.location.X < 2000) {
		return false
	}
	if combat := npc.GetCombat(); combat != nil && (combat.Target() != nil || combat.Attacker() != nil) {
		return false
	}
	def := s.trapRow(trap.kind)
	lureRange := 3
	if def != nil && def.LureRange > 0 {
		lureRange = def.LureRange
	}
	return distance(npc.Location(), trap.location) <= float64(lureRange)
}

// trapAttempt is Traps.attempt (Traps.Hunter.js:473-495).
func (s *shared) trapAttempt(trap *hunterTrap) {
	npc := trap.npc
	if npc == nil {
		return
	}
	creature := s.tables.CreatureByNPC[npc.ContentID()]
	if creature == nil {
		s.releasePrey(trap)
		s.setTrapState(trap, "idle", nil, 0)
		return
	}
	def := s.trapRow(trap.kind)
	bonus := 0.0
	if trap.bait != nil && (trap.kind == "magic" || (def != nil && def.Bait > 0) ||
		trap.bait.baits[creature.NPC] == trap.bait.id) {
		bonus += 3.0 / 256
	}
	if trap.smoked {
		bonus += 2.0 / 256
	}
	success := s.chance(trap.player, creature, bonus, creature.Level)
	s.releasePrey(trap)
	closing := s.closingLoc(trap, creature, success)
	if closing > 0 {
		trap.closing = &trapClosing{due: s.tick + trapClosingTicks, success: success, creature: creature}
		s.setTrapState(trap, "closing", nil, closing)
		at := trap.objects[len(trap.objects)-1].Location()
		if !success && def != nil && def.Tree > 0 && at != s.trapTile(trap) {
			s.trapSound(trap, def.TrappingSound, at)
		}
		if success && def != nil {
			s.trapSound(trap, def.CatchSound)
		}
		if def != nil {
			s.trapSound(trap, def.TrappingSound)
		}
	} else if success {
		s.setTrapState(trap, "caught", creature, 0)
	} else {
		s.setTrapState(trap, "failed", nil, 0)
	}
	if success {
		s.hide(npc, 10, 0)
		trap.bait = nil
	}
}

// closingLoc is Traps.closingLoc (Traps.Hunter.js:497-505):
// the trapping/catching loc of the catch, or the failing
// loc. The cache loc-name read has no failure mode in Go
// beyond a missing name, which returns no closing loc.
func (s *shared) closingLoc(trap *hunterTrap, creature *CreatureRow, success bool) int {
	def := s.trapRow(trap.kind)
	if def == nil {
		return 0
	}
	if trap.kind == "monkey" {
		if success {
			return s.hunterLocID("LARGE_BOULDER_3")
		}
		return 0
	}
	if !success {
		if creature.NPC == s.creatureNPCID("PYRE_FOX") {
			return 0
		}
		return def.Failing
	}
	if !s.tablesOK() || s.tables.defs == nil {
		return 0
	}
	names, err := s.tables.defs.GetLocNames()
	if err != nil {
		return 0
	}
	full := names[creature.Caught]
	if full == "" {
		return 0
	}
	stage := full
	if strings.HasPrefix(full, "hunting_sapling_") {
		stage = strings.Replace(full, "_full_", "_catching_", 1)
	} else {
		stage = strings.Replace(full, "_full_", "_trapping_", 1)
	}
	if stage == full {
		return 0
	}
	if trap.kind == "box" {
		stage = stage + "_" + s.trapHeading(trap)
	}
	return s.hunterLocID(stage)
}

// trapHeading is Traps.heading (Traps.Hunter.js:508-512).
func (s *shared) trapHeading(trap *hunterTrap) string {
	from := trap.luredFrom
	dx, dy := from.X-trap.location.X, from.Y-trap.location.Y
	if absInt(dy) >= absInt(dx) {
		if dy > 0 {
			return "n"
		}
		return "s"
	}
	if dx > 0 {
		return "e"
	}
	return "w"
}

// processTraps is Traps.process (Traps.Hunter.js:514-556).
func (s *shared) processTraps() {
	if s.trapState == nil {
		return
	}
	for trap := range s.trapState.traps {
		if trap.area != trap.player.PrivateArea() {
			for _, item := range s.returnedItems(trap) {
				if !s.exchange(trap.player, nil, []itemAmount{item}, true) {
					s.drop(trap.player, []itemAmount{item}, trap.player.Location(), trap.player.PrivateArea())
				}
			}
			s.removeTrap(trap)
			continue
		}
		if s.tick >= trap.expires {
			def := s.trapRow(trap.kind)
			at := trap.location
			if def != nil && def.Tree > 0 {
				at = s.netTile(trap)
			}
			s.drop(trap.player, s.returnedItems(trap), at, trap.area)
			s.removeTrap(trap)
			if def != nil {
				msg := firstNonEmpty(def.CollapseMessage, "Your trap has collapsed.")
				trap.player.SendTypedMessage(def.CollapseChat, msg, "")
			}
			continue
		}
		switch trap.state {
		case "closing":
			if trap.closing != nil && s.tick >= trap.closing.due {
				success, creature := trap.closing.success, trap.closing.creature
				trap.closing = nil
				if success {
					s.setTrapState(trap, "caught", creature, 0)
				} else {
					s.setTrapState(trap, "failed", nil, 0)
				}
				if success {
					if def := s.trapRow(trap.kind); def != nil {
						s.trapSound(trap, def.FullSound)
					}
				}
			}
		case "luring":
			npc := trap.npc
			if npc == nil || !npc.IsRegistered() || !npc.Visible || npc.Hitpoints <= 0 || s.tick-trap.luredAt >= 12 {
				s.releasePrey(trap)
				s.setTrapState(trap, "idle", nil, 0)
			} else {
				// The lured NPC walks to the trap one tile
				// per tick (the drift-net step-towards
				// precedent): MovementQueue.RequestWalk is
				// player-only, so a RequestWalk here is a
				// no-op and the lure never fires live —
				// found in Phase 61 live verification
				// (snares stayed idle for 65s with a swift
				// in range).
				npc.SetLocation(driftStepTowards(npc.Location(), trap.location))
				def := s.trapRow(trap.kind)
				reach := 0
				if def != nil && (def.Tree > 0 || trap.kind == "deadfall") {
					reach = 1
				}
				if distance(npc.Location(), trap.location) <= float64(reach) {
					s.trapAttempt(trap)
				}
			}
		case "idle":
			if trap.kind == "pit" || trap.kind == "rabbit" || s.tick < trap.next {
				continue
			}
			trap.next = s.tick + int64(s.lureInterval(trap))
			for _, npc := range s.nearbyNPCs(trap) {
				creature := s.tables.CreatureByNPC[npc.ContentID()]
				if !s.trapEligible(trap, npc, creature) {
					continue
				}
				s.reserve(npc)
				trap.npc = npc
				trap.state = "luring"
				trap.luredAt = s.tick
				trap.luredFrom = npc.Location()
				// Clear the NPC's wander path so the lure
				// steps (below) are not fighting stale
				// checkpoints; the walk itself is the
				// per-tick step in the "luring" case —
				// RequestWalk is player-only and a no-op
				// for NPCs (see there).
				if q := npc.MovementQueue(); q != nil {
					q.Reset(true)
				}
				break
			}
		}
	}
}

// nearbyNPCs answers the NPCs near a trap's first loc (the
// Go form of World.getNearbyNpcsForUpdate, Traps.Hunter.js:545:
// the npcsFunc seam, filtered to the trap's area and lure
// range + 1).
func (s *shared) nearbyNPCs(trap *hunterTrap) []*game.NPC {
	if s.npcsFunc == nil || len(trap.objects) == 0 {
		return nil
	}
	at := trap.objects[0].Location()
	var out []*game.NPC
	for _, npc := range s.npcsFunc() {
		if npc == nil || npc.PrivateArea() != trap.area {
			continue
		}
		if distance(npc.Location(), at) <= 4 {
			out = append(out, npc)
		}
	}
	return out
}

// rewardsFor is Traps.rewardsFor (Traps.Hunter.js:559-565).
func (s *shared) rewardsFor(p *game.Player, trap *hunterTrap) []itemAmount {
	req := &hunterRewardsRequest{
		Player: p, Kind: trap.kind, NPCID: trap.creature.NPC,
		Rewards: s.catchRewards(trap), XP: trap.creature.XP,
	}
	s.emitEvent("hunter:rewards", req)
	trap.xp = req.XP
	trap.hasXP = true
	return req.Rewards
}

// lureInterval is Traps.lureInterval
// (Traps.Hunter.js:568-572).
func (s *shared) lureInterval(trap *hunterTrap) int {
	def := s.trapRow(trap.kind)
	ticks := lureTicksOf(def)
	req := &hunterLureIntervalRequest{Player: trap.player, Kind: trap.kind, Ticks: ticks}
	s.emitEvent("hunter:lure-interval", req)
	if req.Ticks < 1 {
		return 1
	}
	return req.Ticks
}

// catchRewards is Traps.catchRewards
// (Traps.Hunter.js:574-589): the creature's loot, the tecu
// / monkey rare swaps, and the larupia / graahk / kyatt fur
// + raw-meat additions (the tatty-fur roll is TS's explicit
// estimate — see the plan §1.6).
func (s *shared) catchRewards(trap *hunterTrap) []itemAmount {
	items := rewardItems(trap.creature.Loot)
	if trap.kind == "tecu" && roll(1, 1000) == 1 && len(items) > 0 {
		if id := s.hunterItemID("TECU_SALAMANDER"); id > 0 {
			items[0].ID = id
		}
	}
	if trap.kind == "monkey" && roll(1, 5000) == 1 && len(items) > 0 {
		if id := s.hunterItemID("MONKEY_TAIL"); id > 0 {
			items[0].ID = id
		}
	}
	type furSet struct{ fur, tatty, raw string }
	furs := map[int]furSet{
		s.creatureNPCID("SPINED_LARUPIA"):      {fur: "LARUPIA_FUR", tatty: "TATTY_LARUPIA_FUR", raw: "RAW_LARUPIA"},
		s.creatureNPCID("HORNED_GRAAHK"):       {fur: "GRAAHK_FUR", tatty: "TATTY_GRAAHK_FUR", raw: "RAW_GRAAHK"},
		s.creatureNPCID("SABRE_TOOTHED_KYATT"): {fur: "KYATT_FUR", tatty: "TATTY_KYATT_FUR", raw: "RAW_KYATT"},
	}
	if set, ok := furs[trap.creature.NPC]; ok {
		furID := s.hunterItemID(set.fur)
		if mathRandFloat64() >= probability(0, 255, level(trap.player, game.SkillHunter)) {
			if tatty := s.hunterItemID(set.tatty); tatty > 0 {
				for i := range items {
					if items[i].ID == furID {
						items[i].ID = tatty
					}
				}
			}
		}
		if raw := s.hunterItemID(set.raw); raw > 0 {
			items = append(items, itemAmount{ID: raw, Amount: 1})
		}
	}
	return items
}

// cleanupTraps is Traps.cleanup (Traps.Hunter.js:591-596).
func (s *shared) cleanupTraps(p *game.Player) {
	if s.trapState == nil {
		return
	}
	for trap := range s.trapState.traps {
		if trap.player != p {
			continue
		}
		s.drop(p, s.returnedItems(trap), trap.location, trap.area)
		s.removeTrap(trap)
	}
}
