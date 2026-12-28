package farming

import (
	"fmt"
	"math"
	"strings"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
	"osrs-go-server/internal/protocol"
)

// Patches is the Go port of Patches.Farming.js (1,419 lines):
// the patch router, WORK/PENDING queues, the farming tick,
// syncPatch, login/logout, object/item routing, spirit travel,
// woodcutting integration and seedling growth.

// Animations and sounds (Patches.Farming.js ANIM / SOUND; the
// numeric ids are the rev-242 seq ids the probe resolved, and
// the sounds are the rsprox-captured values in docs/farming.md).
const (
	animRake         = 2273
	animPlant        = 2291
	animPlantBare    = 10721
	animSapling      = 830
	animFillPot      = 11121
	animWater        = 2293
	animDig          = 830
	animPickLow      = 2282
	animPickHigh     = 2280
	animPickMushroom = 2292
	animCompost      = 2283
	animCure         = 2288
	animPrune        = 2275
	animFillBin      = 832
	animBinLid       = 810
	animChop         = 879

	soundRake           = 2442
	soundPlant          = 2432
	soundDig            = 1470
	soundPick           = 2437
	soundCompost        = 2427
	soundCrystalShatter = 2541
	soundFillBin        = 2441
)

// patchNouns names each patch type in its lines
// ("You treat the tree patch with compost.").
var patchNouns = map[string]string{
	"ALLOTMENT": "allotment", "HERB": "herb patch", "FLOWER": "flower patch",
	"HOPS": "hops patch", "BUSH": "bush patch", "TREE": "tree patch",
	"FRUIT_TREE": "fruit tree patch", "HARDWOOD_TREE": "hardwood tree patch",
	"SPIRIT_TREE": "spirit tree patch", "CALQUAT": "calquat tree patch",
	"CACTUS": "cactus patch", "MUSHROOM": "bittercap mushroom patch",
	"BELLADONNA": "belladonna patch", "ANIMA": "anima patch",
	"HESPORI": "hespori patch", "REDWOOD": "redwood patch",
	"CRYSTAL_TREE": "crystal tree patch", "SEAWEED": "seaweed patch",
	"CELASTRUS": "celastrus patch", "GRAPES": "vine patch",
	"CORAL": "coral patch",
}

func patchNoun(patch *Patch) string {
	if patch == nil {
		return "patch"
	}
	if noun, ok := patchNouns[patch.Type]; ok {
		return noun
	}
	return strings.ToLower(strings.ReplaceAll(patch.Type, "_", " ")) + " patch"
}

// pickSpec is one PICKS entry: how a grown crop is picked —
// the animation (with its sound) every three ticks, the produce
// `delay` ticks later, and the lines said. Types not listed pick
// with the low pick and no line.
type pickSpec struct {
	anim      int
	sound     int
	pickSound int
	delay     int
	begin     bool
	// each is "" (no line), "generic" (the "You pick a/an X."
	// line), or a literal line ("You ..." used as-is, else
	// "You pick <each>.").
	each  string
	swing string
}

var picks = map[string]pickSpec{
	"ALLOTMENT":  {anim: animDig, sound: soundDig, delay: 1, begin: true},
	"HOPS":       {anim: animDig, sound: soundDig, delay: 1, begin: true},
	"HERB":       {anim: animPickLow, delay: 1, begin: true},
	"FRUIT_TREE": {anim: animPickHigh, pickSound: soundPick, delay: 2, each: "generic"},
	"MUSHROOM":   {anim: animPickMushroom, sound: soundPick, delay: 2, each: "a Bittercap mushroom"},
	"BELLADONNA": {anim: animPickLow, sound: soundPick, delay: 3, each: "some Deadly Nightshade"},
	"FLOWER":     {anim: animPickMushroom, sound: soundPick, delay: 3},
}

const (
	pickPeriod  = 3
	rakePeriod  = 4
	clearTicks  = 5
	sweepMillis = 5 * minuteMillis
)

// digWarningDisabledVarbit is settings_farming_dig_disable_
// warning (17797): All Settings "Warning on digging up a
// farming patch" off.
const digWarningDisabledVarbit = 17797

// farmWork is one queued WORK entry (Patches WORK): a
// rake/harvest/clear/bin job stepped every farming tick.
type farmWork struct {
	patch         *Patch
	action        string // "rake", "harvest", "clear", "fill-bin", "take-bin"
	position      game.Location
	swung         bool
	swungAt       int64
	nextTick      int64
	digs          int
	finish        func()
	input         *binInput
	depositing    bool
	levelUpPaused bool
	pick          *pickSpec
}

// SetLevelUpPaused holds the work through a level-up pop-up
// (skillactions.Session, the pauseWork precedent).
func (w *farmWork) SetLevelUpPaused(paused bool) { w.levelUpPaused = paused }

// pendingEntry is one PENDING entry: an action due on a later
// farming tick (a seed, compost or pot already used on the
// click). They finish even if the player walks off, and run at
// once on logout so nothing is lost.
type pendingEntry struct {
	at     int64
	action func()
}

// stateFor returns a patch's state, creating an empty one when
// absent (Patches.Farming.js stateFor): 3 weeds, or 0 for
// GRAPES / CORAL / SEAWEED.
func (s *shared) stateFor(p *game.Player, patch *Patch) map[string]any {
	farm := s.farmFor(p)
	if farm == nil || patch == nil {
		return nil
	}
	if state := stateFor(farm, patch); state != nil {
		return state
	}
	weeds := 3
	switch patch.Type {
	case "GRAPES", "CORAL", "SEAWEED":
		weeds = 0
	}
	state := emptyPatch(s.now(), farm, weeds)
	farmPatches(farm)[patch.Key()] = state
	return state
}

// hasTool reports whether the player carries or wears a tool
// by display name.
func (s *shared) hasTool(p *game.Player, name string) bool {
	if s == nil || s.tables == nil || p == nil {
		return false
	}
	id := s.tables.ItemID(name)
	if id < 0 {
		return false
	}
	if inv := p.Inventory(); inv != nil && inv.Contains(id) {
		return true
	}
	if eq := p.Equipment(); eq != nil && eq.Contains(id) {
		return true
	}
	return false
}

// requireTool refuses unless the player has a tool (the
// barbarian level-3 planting waives the seed dibber).
func (s *shared) requireTool(p *game.Player, name string, refusal ...string) bool {
	if name == "Seed dibber" {
		if farm := s.farmFor(p); farm != nil {
			if barb, ok := farm["barbarian"].(map[string]any); ok && stInt(barb, "planting") == 3 {
				return true
			}
		}
	}
	if s.hasTool(p, name) {
		return true
	}
	msg := fmt.Sprintf("You need a %s to do that.", strings.ToLower(name))
	if len(refusal) > 0 {
		msg = refusal[0]
	}
	p.SendMessage(msg)
	return false
}

// spam sends a filterable (SPAM-channel) line.
func spam(p *game.Player, text string) {
	if p == nil {
		return
	}
	p.SendTypedMessage(protocol.ChatTypeSpam, text, "")
}

// sound plays a sound effect (a 0 id plays nothing).
func sound(p *game.Player, id int) {
	if p == nil || id == 0 {
		return
	}
	if w, ok := p.Session.(soundSender); ok {
		w.SendSound(id, 1, 0)
	}
}

func article(noun string) string {
	if noun == "" {
		return noun
	}
	switch strings.ToLower(noun[:1]) {
	case "a", "e", "i", "o", "u":
		return "an " + noun
	}
	return "a " + noun
}

// after queues an action `ticks` farming ticks from now (see
// PENDING).
func (s *shared) after(p *game.Player, ticks int64, action func()) {
	if s == nil || p == nil || action == nil {
		return
	}
	s.pending[p] = append(s.pending[p], pendingEntry{at: s.tick + ticks, action: action})
}

// runPending runs a player's due PENDING entries (all of them
// when all is true, e.g. on logout).
func (s *shared) runPending(p *game.Player, all bool) {
	if s == nil || p == nil {
		return
	}
	queue := s.pending[p]
	if len(queue) == 0 {
		return
	}
	var keep []pendingEntry
	for _, entry := range queue {
		if all || entry.at <= s.tick {
			entry.action()
			continue
		}
		keep = append(keep, entry)
	}
	if len(keep) == 0 {
		delete(s.pending, p)
	} else {
		s.pending[p] = keep
	}
}

// hasLevel checks the Farming level for a plant/place/make
// action (`kind`: "plant", "scarecrow", "seedling"); content
// may waive it via the "farming:level-rules" event (a league
// relic — no Go consumer, so the refusal stands).
func (s *shared) hasLevel(p *game.Player, required int, kind string, refusal ...string) bool {
	if p == nil {
		return false
	}
	if p.Skills().CurrentLevel(game.SkillFarming) >= required {
		return true
	}
	rules := &levelRulesRequest{Player: p, Kind: kind, Required: required}
	s.ask("farming:level-rules", rules)
	if rules.Waived {
		return true
	}
	msg := fmt.Sprintf("You need level %d Farming.", required)
	if len(refusal) > 0 {
		msg = refusal[0]
	}
	p.SendMessage(msg)
	return false
}

// clickGate is the 600 ms click-delay gate (Patches gate):
// false while a PENDING queue is running or the click delay
// has not elapsed.
func (s *shared) clickGate(p *game.Player) bool {
	if p == nil {
		return false
	}
	if len(s.pending[p]) > 0 {
		return false
	}
	if !p.ClickDelayElapsed(600) {
		return false
	}
	p.ResetClickDelay()
	return true
}

// nearPatch reports whether the player is within 16 tiles of a
// patch (on the same height).
func nearPatch(p *game.Player, patch *Patch) bool {
	if p == nil || patch == nil {
		return false
	}
	loc := p.Location()
	return loc.Z == patch.Z && loc.X >= patch.X-16 && loc.X <= patch.MaxX+16 &&
		loc.Y >= patch.Y-16 && loc.Y <= patch.MaxY+16
}

// playerBusy is Player.busy (Player.ts:831-845): an open
// interface, dead, awaiting placement, teleporting, in a modal
// status, or under a force movement. A nil player reads busy
// (fail closed).
func playerBusy(p *game.Player) bool {
	if p == nil {
		return true
	}
	if p.GetInterfaceId() >= 0 {
		return true
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return true
	}
	if p.NeedsPlacement {
		return true
	}
	if p.Teleporting() {
		return true
	}
	if p.Status() != game.PlayerStatusNone {
		return true
	}
	return p.ForceMovement() != nil
}

// findPatch resolves a clicked object to its patch: by id and
// footprint, else the Redwood transform-varbit fallback within
// 12 tiles (Patches.Farming.js findPatch).
func (s *shared) findPatch(id int, loc game.Location) *Patch {
	if s == nil || s.tables == nil {
		return nil
	}
	if patch := s.tables.PatchAt(id, loc); patch != nil {
		return patch
	}
	var transformVarbit int = -1
	if s.tables.defs != nil {
		if obj := s.tables.defs.GetObject(id); obj != nil {
			transformVarbit = obj.TransformVarbit
		}
	}
	if transformVarbit < 0 {
		return nil
	}
	for _, p := range s.tables.Patches {
		if p.Type == "REDWOOD" && p.Varbit == transformVarbit &&
			absInt(p.X-loc.X) < 12 && absInt(p.Y-loc.Y) < 12 {
			return p
		}
	}
	return nil
}

// syncPatch sends a patch's current render value to the player
// (Patches.Farming.js syncPatch): the varbit write plus the
// per-player map-object removal/re-add for the patch's
// footprint (the client rebuilds loc geometry on object
// updates, not varbit updates). A changed patch reschedules
// its owner's next growth (the dirty set — the farming tick
// re-reads nextDue).
func (s *shared) syncPatchFull(p *game.Player, patch *Patch) {
	if s == nil || s.tables == nil || p == nil || patch == nil {
		return
	}
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	var value int
	var ok bool
	if strings.Contains(patch.Type, "COMPOST") {
		value, ok = s.binValue(patch, state)
	} else {
		value, ok = patchValue(s.tables, patch, state)
	}
	if !ok {
		return
	}
	rendered, hasRendered := s.rendered[p]
	if hasRendered && rendered[patch.Key()] == value && getVarbit(p, patch.Varbit) == value {
		return
	}
	if s.rendered[p] == nil {
		s.rendered[p] = map[string]int{}
	}
	s.rendered[p][patch.Key()] = value
	if s.tracked[p] {
		s.dirty[p] = true
	}
	sendVarbit(p, patch.Varbit, value)
	if patch.Type == "REDWOOD" {
		s.redwoodRefresh(p, patch)
	}
	// Use the actual map locs so multi-tile patches retain
	// every shape/rotation.
	if acc, ok := p.Session.(objectsAccessor); ok && acc.Objects() != nil {
		for x := patch.X; x <= patch.MaxX; x++ {
			for y := patch.Y; y <= patch.MaxY; y++ {
				if acc.Objects().HideMapObjectFor(patch.ID, x, y, patch.Z) {
					acc.Objects().ShowMapObjectFor(patch.ID, x, y, patch.Z)
				}
			}
		}
	}
}

// objectsAccessor reaches the session's per-player object sync.
type objectsAccessor interface {
	Objects() objectHider
}

// objectHider is the Hide/Show surface of the session's
// ObjectSync (HideMapObjectFor / ShowMapObjectFor).
type objectHider interface {
	HideMapObjectFor(id, x, y, z int) bool
	ShowMapObjectFor(id, x, y, z int)
}

// syncNearby sends the nearest patch within 64 tiles for each
// varbit indexed around the player (Patches syncNearby).
func (s *shared) syncNearby(p *game.Player) {
	if s == nil || s.tables == nil || p == nil {
		return
	}
	pos := p.Location()
	nearest := map[int]*Patch{}
	nearestDist := map[int]int{}
	for _, patch := range s.patchesByRegion(regionKey(pos)) {
		dist := maxInt(absInt((patch.X+patch.MaxX)/2-pos.X), absInt((patch.Y+patch.MaxY)/2-pos.Y))
		if dist > 64 {
			continue
		}
		if prev, ok := nearestDist[patch.Varbit]; !ok || dist < prev {
			nearest[patch.Varbit] = patch
			nearestDist[patch.Varbit] = dist
		}
	}
	for _, patch := range nearest {
		s.syncPatchFull(p, patch)
	}
}

// regionKey is the 64-tile map-square key of a location
// (Patches squareKey).
func regionKey(loc game.Location) string {
	return fmt.Sprintf("%d:%d:%d", loc.X/64, loc.Y/64, loc.Z)
}

// patchesByRegion answers the patches visible from a region
// (PATCHES_BY_REGION: the patch's own region and its
// neighbours; Redwood covers z, z+1 and z+2).
func (s *shared) patchesByRegion(key string) []*Patch {
	if s == nil || s.tables == nil {
		return nil
	}
	if s.regionPatches == nil {
		s.regionPatches = map[string][]*Patch{}
		for _, patch := range s.tables.Patches {
			rx := (patch.X + patch.MaxX) / 128
			ry := (patch.Y + patch.MaxY) / 128
			zs := []int{patch.Z}
			if patch.Type == "REDWOOD" {
				zs = []int{patch.Z, patch.Z + 1, patch.Z + 2}
			}
			for x := rx - 1; x <= rx+1; x++ {
				for y := ry - 1; y <= ry+1; y++ {
					for _, z := range zs {
						k := fmt.Sprintf("%d:%d:%d", x, y, z)
						s.regionPatches[k] = append(s.regionPatches[k], patch)
					}
				}
			}
		}
	}
	return s.regionPatches[key]
}

// pace returns the ticks between rake swings or harvest picks;
// content may make them faster ("skills:action-interval", a
// league relic's 2-tick pace).
func (s *shared) pace(p *game.Player, kind string, ticks int) int {
	return skillactions.ActionInterval(s.emit, p, game.SkillFarming, kind, ticks, 0)
}

// startWork starts a rake or harvest job (Patches startWork).
func (s *shared) startWork(p *game.Player, patch *Patch, action string) {
	if s == nil || p == nil || patch == nil {
		return
	}
	work := &farmWork{patch: patch, action: action, position: p.Location(), nextTick: s.tick}
	if action == "rake" {
		state := s.stateFor(p, patch)
		if state == nil || stString(state, "crop") != "" || stBool(state, "scarecrow") || stInt(state, "weeds") == 0 {
			return
		}
		if !s.requireTool(p, "Rake", "You need a rake to weed a farming patch.") {
			return
		}
		work.nextTick = s.tick + 2
	} else {
		pick := s.canPick(p, patch)
		if pick == nil {
			return
		}
		work.pick = pick
		if pick.begin {
			spam(p, fmt.Sprintf("You begin to harvest the %s.", patchNoun(patch)))
		}
	}
	s.work[p] = work
	if work.nextTick <= s.tick {
		s.workStep(p, work)
	}
}

// startClear digs a patch clear: the dig twice, three ticks
// apart, then `finish` five ticks after the click.
func (s *shared) startClear(p *game.Player, patch *Patch, start string, finish func()) {
	spam(p, start)
	work := &farmWork{patch: patch, action: "clear", position: p.Location(), nextTick: s.tick, finish: finish}
	s.work[p] = work
	s.workStep(p, work)
}

// clearStep steps a clear job: dig, dig, finish.
func (s *shared) clearStep(p *game.Player, work *farmWork) bool {
	if work.digs < 2 {
		p.PerformAnimation(animDig, 0)
		sound(p, soundDig)
		work.digs++
		if work.digs == 1 {
			work.nextTick = s.tick + 3
		} else {
			work.nextTick = s.tick + (clearTicks - 3)
		}
		return true
	}
	if work.finish != nil {
		work.finish()
	}
	return false
}

// startBinWork starts a compost-bin fill job.
func (s *shared) startBinWork(p *game.Player, patch *Patch, input *binInput, action string) {
	if action == "" {
		action = "fill-bin"
	}
	s.work[p] = &farmWork{patch: patch, action: action, input: input, nextTick: s.tick + 2, position: p.Location()}
}

// workStep steps one WORK entry (Patches workStep): a dead,
// busy, moved or moving player drops the work.
func (s *shared) workStep(p *game.Player, work *farmWork) {
	if p == nil || work == nil {
		return
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || playerBusy(p) ||
		p.Location() != work.position || (p.MovementQueue() != nil && p.MovementQueue().IsMoving()) {
		delete(s.work, p)
		return
	}
	if work.levelUpPaused || s.tick < work.nextTick {
		return
	}
	var again bool
	switch work.action {
	case "fill-bin":
		again = s.fillBinStep(p, work)
	case "take-bin":
		again = s.takeBinStep(p, work)
	case "clear":
		again = s.clearStep(p, work)
	case "rake":
		again = s.rakeStep(p, work)
	default:
		again = s.harvestStep(p, work)
	}
	if !again {
		delete(s.work, p)
	}
	if !strings.HasSuffix(work.action, "-bin") {
		s.syncPatchFull(p, work.patch)
	}
}

// rakeStep steps a rake job: the first swing only animates;
// each swing after the first pulls a weed.
func (s *shared) rakeStep(p *game.Player, work *farmWork) bool {
	state := s.stateFor(p, work.patch)
	if state == nil {
		return false
	}
	if work.swung && !s.rake(p, work.patch) {
		return false
	}
	if stString(state, "crop") != "" || stBool(state, "scarecrow") || stInt(state, "weeds") == 0 || !s.hasTool(p, "Rake") {
		return false
	}
	p.PerformAnimation(animRake, 0)
	sound(p, soundRake)
	work.swung = true
	work.nextTick = s.tick + int64(s.pace(p, "rake", rakePeriod))
	return true
}

// rake pulls one weed: the weeds item, the next-growth reset,
// 4 XP (0.4 in TS — the award takes tenths, so 40), and the
// "farming:raked" event.
func (s *shared) rake(p *game.Player, patch *Patch) bool {
	state := s.stateFor(p, patch)
	if state == nil || stString(state, "crop") != "" || stBool(state, "scarecrow") || stInt(state, "weeds") == 0 {
		return false
	}
	if !s.give(p, s.tables.ItemID("Weeds"), 1) {
		return false
	}
	state["weeds"] = stInt(state, "weeds") - 1
	state["nextAt"] = nextGrowth(s.now(), growthTickMinutes, farmOffset(s.farmFor(p)))
	s.award(p, 40, nil)
	s.ask("farming:raked", map[string]any{"player": p, "patch": patch, "patchType": patch.Type})
	return stInt(state, "weeds") > 0
}

// harvestStep steps a harvest job: swing, then the produce
// `delay` ticks later.
func (s *shared) harvestStep(p *game.Player, work *farmWork) bool {
	pick := work.pick
	if pick == nil {
		return false
	}
	if work.swung {
		work.swung = false
		sound(p, pick.pickSound)
		again := s.harvest(p, work.patch)
		if again {
			req := &harvestsPerActionRequest{Player: p, Patch: work.patch, Crop: stString(s.stateFor(p, work.patch), "crop"), Harvests: 1}
			s.ask("farming:harvests-per-action", req)
			harvests := req.Harvests
			if harvests < 1 || harvests > 100 {
				harvests = 1
			}
			for more := 1; more < harvests && again && !work.levelUpPaused; more++ {
				again = s.harvest(p, work.patch)
			}
		}
		if again && !s.hasSpaceFor(p, s.stateFor(p, work.patch)) {
			spam(p, "You have run out of inventory space.")
			again = false
		}
		if !again {
			return false
		}
		work.nextTick = work.swungAt + int64(s.pace(p, "harvest", pickPeriod))
		return s.tick < work.nextTick
	}
	if s.canPick(p, work.patch) == nil {
		return false
	}
	if pick.swing != "" {
		spam(p, pick.swing)
	}
	p.PerformAnimation(pick.anim, 0)
	sound(p, pick.sound)
	work.swung = true
	work.swungAt = s.tick
	work.nextTick = s.tick + int64(pick.delay)
	return true
}

// fillBinStep steps a compost-bin fill: animate at +2, deposit
// at +3, then repeat both phases every two ticks
// (Patches fillBinStep).
func (s *shared) fillBinStep(p *game.Player, work *farmWork) bool {
	patch, input := work.patch, work.input
	if patch == nil || input == nil {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	state := s.stateFor(p, patch)
	bin := binFor(state)
	capacity := 15
	if patch.Type == "BIG_COMPOST" {
		capacity = 30
	}
	if !sameMap(bin, input.bin) || stInt(bin, "closedAt") != 0 || stBool(bin, "open") || stInt(bin, "count") >= capacity || !inv.Contains(input.id) {
		return false
	}
	// Captures: animate at +2, deposit at +3, then repeat both
	// phases every two ticks.
	if !work.depositing {
		p.PerformAnimation(animFillBin, 0)
		sound(p, soundFillBin)
	} else {
		inv.DeleteNumber(input.id, 1)
		bin["count"] = stInt(bin, "count") + 1
		if input.superItem {
			bin["super"] = stInt(bin, "super") + 1
		}
		if input.tomato {
			bin["tomatoes"] = stInt(bin, "tomatoes") + 1
		}
		if stInt(bin, "super") == stInt(bin, "count") {
			bin["tier"] = 2
		} else if stInt(bin, "tomatoes") == stInt(bin, "count") {
			bin["tier"] = 4
		} else {
			bin["tier"] = 1
		}
		s.syncPatchFull(p, patch)
		if stInt(bin, "count") >= capacity || !inv.Contains(input.id) {
			return false
		}
	}
	work.depositing = !work.depositing
	work.nextTick = s.tick + 1
	return true
}

// ---------------------------------------------------------------------------
// Planting
// ---------------------------------------------------------------------------

// seedSource is where seeds come from: the inventory, or a seed
// box used on the patch.
type seedSource struct {
	amount func() int
	take   func(count int)
}

func inventorySeeds(p *game.Player, id int) seedSource {
	return seedSource{
		amount: func() int { return p.Inventory().GetAmount(id) },
		take:   func(count int) { p.Inventory().DeleteNumber(id, count) },
	}
}

// plant plants a seed/sapling in a patch (Patches plant).
func (s *shared) plant(p *game.Player, patch *Patch, id int, seeds seedSource) {
	if s == nil || s.tables == nil || p == nil || patch == nil {
		return
	}
	crop := s.tables.Seeds[id]
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	if stString(state, "crop") != "" || stBool(state, "scarecrow") {
		p.SendMessage("There is already something growing here.")
		return
	}
	if stInt(state, "weeds") != 0 {
		p.SendMessage("You need to rake the weeds out first.")
		return
	}
	if crop == nil {
		p.SendMessage("That cannot be planted in this patch.")
		return
	}
	if crop.Type != patch.Type {
		noun := seedNoun(s, crop)
		if crop.Sapling >= 0 {
			noun = saplingNoun(crop)
		}
		patchName := patchNouns[crop.Type]
		if patchName == "" {
			patchName = "patch"
		}
		p.SendMessage(fmt.Sprintf("You can only plant %ss in %s.", noun, article(patchName)))
		return
	}
	if patch == s.trollHerbPatch() && crop.Key == "GOUTWEED" {
		p.SendMessage("Regular goutweed cannot grow in this patch.")
		return
	}
	if !s.hasLevel(p, crop.Level, "plant", fmt.Sprintf("You need level %d Farming to plant that.", crop.Level)) {
		return
	}
	farm := s.farmFor(p)
	barbarian, _ := farm["barbarian"].(map[string]any)
	barbPlanting := 0
	if barbarian != nil {
		barbPlanting = stInt(barbarian, "planting")
	}
	bareHanded := crop.Sapling < 0 && crop.Type != "GRAPES" && barbPlanting > 0 && !s.hasTool(p, "Seed dibber")
	if !bareHanded && !s.requireTool(p, toolForPlant(crop)) {
		return
	}
	if patch.Type == "GRAPES" && stInt(state, "compost") == 0 {
		p.SendMessage("Treat the vine patch with saltpetre first.")
		return
	}
	if crop.Type == "SPIRIT_TREE" {
		level := p.Skills().CurrentLevel(game.SkillFarming)
		limit := 1
		switch {
		case level >= 99:
			limit = 1 << 30
		case level >= 96:
			limit = 4
		case level >= 93:
			limit = 3
		case level >= 88:
			limit = 2
		}
		grown := 0
		for _, raw := range farmPatches(farm) {
			if st, ok := raw.(map[string]any); ok && stString(st, "crop") == crop.Key {
				grown++
			}
		}
		if grown >= limit {
			p.SendMessage("You cannot grow any more spirit trees at your Farming level.")
			return
		}
	}
	if seeds.amount() < crop.SeedCount {
		p.SendMessage(fmt.Sprintf("You need %d seeds to plant this crop.", crop.SeedCount))
		return
	}
	if bareHanded && barbPlanting == 1 && mathRandFloat64() < barbarianPlantFailChance {
		seeds.take(crop.SeedCount)
		p.SendMessage("You crush the seeds while trying to plant them bare-handed.")
		return
	}
	// Content may keep the seed, grow the crop at once or keep
	// it from disease and death ("farming:plant-rules", a league
	// relic — no Go consumer, so the defaults stand).
	rules := &plantRulesRequest{Player: p, Crop: crop.Key, SeedID: id, Patch: patch}
	s.ask("farming:plant-rules", rules)
	keepSeed := rules.KeepSeed
	seedCount := crop.SeedCount
	if !keepSeed && patch.Type == "ALLOTMENT" && s.hasTool(p, "Amulet of bounty") && mathRandFloat64() < amuletOfBountySaveChance {
		seedCount = 1
		charges := 10
		if v, ok := farm["bountyCharges"]; ok {
			charges = numInt(v)
		}
		charges--
		farm["bountyCharges"] = charges
		if charges <= 0 {
			amuletID := s.tables.ItemID("Amulet of bounty")
			p.Equipment().DeleteNumber(amuletID, 1)
			p.Equipment().RefreshItems()
			farm["bountyCharges"] = 10
			p.SendMessage("Your amulet of bounty crumbles to dust.")
		} else {
			p.SendMessage("Your amulet of bounty saves two seeds.")
		}
	}
	// Captures: a seed leaves the inventory with the dibbing
	// (bare-handed: _nodib) and its sound, and takes root three
	// ticks later; a sapling is dug in with the spade and planted
	// the next tick.
	if crop.Sapling >= 0 {
		p.PerformAnimation(animSapling, 0)
	} else if bareHanded {
		p.PerformAnimation(animPlantBare, 0)
	} else {
		p.PerformAnimation(animPlant, 0)
	}
	if crop.Sapling >= 0 {
		sound(p, soundDig)
	} else {
		sound(p, soundPlant)
	}
	if !keepSeed && crop.Sapling < 0 {
		seeds.take(seedCount)
	}
	delay := int64(3)
	if crop.Sapling >= 0 {
		delay = 1
	}
	s.after(p, delay, func() {
		if !keepSeed && crop.Sapling >= 0 {
			if !p.Inventory().Contains(id) {
				return
			}
			p.Inventory().DeleteNumber(id, seedCount)
			// Barbarian auto-smash returns the pot as dust
			// instead of an empty plant pot.
			autoSmash := false
			smashing := 0
			if barbarian != nil {
				smashing = stInt(barbarian, "smashing")
				autoSmash = stBool(barbarian, "autoSmash")
			}
			if autoSmash {
				p.SendMessage("You smash the empty plant pot to dust.")
				if smashing == 1 && crop.Type != "SPIRIT_TREE" && barbarian != nil {
					barbarian["smashing"] = 2
				}
			} else {
				p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Plant pot"), 1))
			}
		}
		if bareHanded && barbPlanting == 1 && barbarian != nil {
			barbarian["planting"] = 2
			p.SendMessage("You feel you have learned more of barbarian ways. Otto might wish to talk to you more.")
		}
		plantedAt := s.now()
		offset := farmOffset(farm)
		state["crop"] = crop.Key
		state["stage"] = 0
		state["status"] = "growing"
		state["checked"] = false
		state["protected"] = false
		state["watered"] = false
		state["lives"] = 0
		state["plantExperiencePending"] = true
		state["plantedAt"] = plantedAt
		state["plantedTick"] = tickIndex(plantedAt, offset)
		state["nextAt"] = nextGrowth(plantedAt, int64(stageMinutes(crop, 0)), offset)
		state["diseaseFree"] = rules.DiseaseFree
		state["undying"] = rules.Undying
		// Fully grown at once, as the growth model leaves a crop
		// on its last stage (an anima plant's last stage is its end).
		if rules.Grown && crop.Type != "ANIMA" {
			state["stage"] = crop.Stages
			state["status"] = "grown"
			state["lives"] = startingLives(crop, stInt(state, "compost"))
			if crop.Regrow != 0 {
				state["nextAt"] = nextGrowth(s.now(), int64(crop.Regrow), farmOffset(farm))
			}
		}
		spam(p, plantLine(s, crop, patch, crop.SeedCount))
		if rules.Message != "" {
			p.SendMessage(rules.Message)
		}
		s.syncPatchFull(p, patch)
		s.ask("farming:planted", map[string]any{"player": p, "crop": crop.Key, "seedId": id, "patch": patch})
	})
}

// toolForPlant is the tool planting needs: a spade for a
// sapling, a seed dibber for a seed.
func toolForPlant(crop *Crop) string {
	if crop != nil && crop.Sapling >= 0 {
		return "Spade"
	}
	return "Seed dibber"
}

// plantFromBox plants from a seed box used on a patch (Patches
// plantFromBox): the first seed in the box, in slot order,
// that suits the patch — a seed the player has the level for
// first. On a tree patch, which takes saplings, nothing
// happens.
func (s *shared) plantFromBox(p *game.Player, patch *Patch, box game.Item, id, slot int) {
	if s == nil || s.tables == nil || p == nil || patch == nil {
		return
	}
	if box.ID() != id {
		return
	}
	for _, crop := range s.tables.Crops {
		if crop.Type == patch.Type && crop.Sapling >= 0 {
			p.SendMessage("Nothing interesting happens.")
			return
		}
	}
	entries := seedBoxEntries(box)
	var fits []seedBoxEntry
	for _, entry := range entries {
		crop := s.tables.Seeds[entry.seed]
		if crop == nil || crop.Type != patch.Type {
			continue
		}
		if patch == s.trollHerbPatch() && crop.Key == "GOUTWEED" {
			continue
		}
		fits = append(fits, entry)
	}
	level := p.Skills().CurrentLevel(game.SkillFarming)
	var chosen *seedBoxEntry
	for i := range fits {
		if s.tables.Seeds[fits[i].seed].Level <= level {
			chosen = &fits[i]
			break
		}
	}
	if chosen == nil && len(fits) > 0 {
		chosen = &fits[0]
	}
	if chosen == nil {
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, "Your seed box does not contain any seeds that can be planted in this patch.")))
		return
	}
	seed := chosen.seed
	s.plant(p, patch, seed, seedSource{
		amount: func() int { return seedBoxAmount(box, seed) },
		take: func(count int) {
			seedBoxTake(&box, seed, count)
			if inv := p.Inventory(); inv != nil {
				inv.SetItem(slot, box)
			}
		},
	})
}

// plantLine is the captured planting line: "You plant a
// tarromin seed in the herb patch.", "You plant 3 potato seeds
// in the allotment."
func plantLine(s *shared, crop *Crop, patch *Patch, count int) string {
	if crop.Type == "SPIRIT_TREE" {
		return "You plant the Spirit Tree sapling."
	}
	// Every captured hardwood sapling (mahogany, teak) is named
	// "the plantpot" in live.
	if crop.Type == "HARDWOOD_TREE" {
		return fmt.Sprintf("You plant the plantpot in the %s.", patchNoun(patch))
	}
	if crop.Sapling >= 0 {
		return fmt.Sprintf("You plant the %s in the %s.", saplingNoun(crop), patchNoun(patch))
	}
	seed := seedNoun(s, crop)
	if count > 1 {
		return fmt.Sprintf("You plant %d %ss in the %s.", count, seed, patchNoun(patch))
	}
	return fmt.Sprintf("You plant %s in the %s.", article(seed), patchNoun(patch))
}

// saplingNoun names a sapling: live calls the oak to yew
// saplings "<tree> sapling" and every other one "<tree> tree
// sapling".
func saplingNoun(crop *Crop) string {
	name := strings.ToLower(strings.TrimSuffix(crop.Name, " tree"))
	if crop.Type == "TREE" && crop.Key != "MAGIC" {
		return name + " sapling"
	}
	return name + " tree sapling"
}

var hopSeeds = map[string]bool{
	"HAMMERSTONE": true, "ASGARNIAN": true, "YANILLIAN": true,
	"KRANDORIAN": true, "WILDBLOOD": true,
}

// seedNoun names a seed: "snape grass seed", "Yanillian hop
// seeds", "Bittercap mushroom spore" (Patches seedNoun).
func seedNoun(s *shared, crop *Crop) string {
	if crop.Key == "MUSHROOM" {
		return "Bittercap mushroom spore"
	}
	if hopSeeds[crop.Key] {
		return crop.Name + " hop seed"
	}
	if s != nil && s.tables != nil {
		if name := s.itemName(crop.Seed); name != "" {
			return strings.ToLower(name)
		}
	}
	return strings.ToLower(crop.Name) + " seed"
}

// trollHerbPatch is the Troll Stronghold herb patch (2826, 3694).
func (s *shared) trollHerbPatch() *Patch {
	if s == nil || s.tables == nil {
		return nil
	}
	for _, p := range s.tables.Patches {
		if p.Type == "HERB" && p.X == 2826 && p.Y == 3694 && p.Z == 0 {
			return p
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Watering
// ---------------------------------------------------------------------------

// gricollerWaterMeta is Gricoller's can's doses of water (item
// meta, as Rewards.Farming saves it).
const gricollerWaterMeta = "farming:water"

// isWateringCan reports whether an item is a watering can with
// water or Gricoller's can (matching `id` when given). By name:
// the cache has no "Magic watering can", and looking one up
// threw for Gricoller's can.
func (s *shared) isWateringCan(item game.Item, id int) bool {
	if !item.IsValid() || (id >= 0 && item.ID() != id) {
		return false
	}
	name := s.itemName(item.ID())
	return isWateringCanName(name)
}

func isWateringCanName(name string) bool {
	if strings.HasPrefix(name, "Watering can(") && strings.HasSuffix(name, ")") {
		inner := name[len("Watering can(") : len(name)-1]
		return inner >= "1" && inner <= "8"
	}
	return name == "Gricoller's can"
}

// pour pours one charge from a can in a slot; false when it is
// Gricoller's can with none left. The mutated item is written
// back to its slot.
func (s *shared) pour(p *game.Player, slot int, can game.Item) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	name := s.itemName(can.ID())
	if name == "Gricoller's can" {
		charges, _ := metaInt(can, gricollerWaterMeta)
		if charges <= 0 {
			return false
		}
		setMetaInt(&can, gricollerWaterMeta, charges-1)
		inv.SetItem(slot, can)
		inv.RefreshItems()
		return true
	}
	if strings.HasPrefix(name, "Watering can(") {
		inner := name[len("Watering can(") : len(name)-1]
		n := 0
		fmt.Sscanf(inner, "%d", &n)
		if n == 1 {
			can.SetID(s.tables.ItemID("Watering can"))
		} else {
			can.SetID(s.tables.ItemID(fmt.Sprintf("Watering can(%d)", n-1)))
		}
		inv.SetItem(slot, can)
		inv.RefreshItems()
		return true
	}
	return false
}

// water pours from a can (the first carried can with water, or
// the can in `slot` when given); false with the refusal when
// there is none.
func (s *shared) water(p *game.Player, id int, slot int) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	var can game.Item
	canSlot := -1
	if slot >= 0 {
		can = inv.ForSlot(slot)
		canSlot = slot
	} else {
		for i, item := range inv.Items() {
			if s.isWateringCan(item, id) {
				can, canSlot = item, i
				break
			}
		}
	}
	if !s.isWateringCan(can, id) {
		p.SendMessage("You need a watering can containing water.")
		return false
	}
	if !s.pour(p, canSlot, can) {
		p.SendMessage("Your can is empty.")
		return false
	}
	p.PerformAnimation(animWater, 0)
	return true
}

// waterPatch waters a growing patch.
func (s *shared) waterPatch(p *game.Player, patch *Patch, id, slot int) {
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	if stString(state, "crop") == "" || stString(state, "status") != "growing" || !waterableTypes[patch.Type] {
		p.SendMessage("This patch does not need watering.")
		return
	}
	if stBool(state, "watered") {
		p.SendMessage("This crop is already watered.")
		return
	}
	if s.water(p, id, slot) {
		state["watered"] = true
	}
}

// ---------------------------------------------------------------------------
// Compost
// ---------------------------------------------------------------------------

// canCompost reports whether a patch can be treated now.
func (s *shared) canCompost(p *game.Player, patch *Patch) bool {
	state := s.stateFor(p, patch)
	if state == nil {
		return false
	}
	if stInt(state, "weeds") != 0 || stInt(state, "compost") != 0 || stString(state, "status") == "dead" ||
		patch.Type == "ANIMA" || patch.Type == "GRAPES" || patch.Type == "CORAL" {
		if stInt(state, "compost") != 0 {
			p.SendMessage("This patch has already been treated.")
		} else {
			p.SendMessage("You cannot compost this patch now.")
		}
		return false
	}
	return true
}

// treat applies a compost tier to a patch (treat XP in tenths:
// [0, 180, 260, 360]).
func (s *shared) treat(p *game.Player, patch *Patch, tier int, xpTenths ...int) {
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	state["compost"] = tier
	if stString(state, "status") == "grown" && compostableYieldTypes[patch.Type] {
		state["lives"] = stInt(state, "lives") + tier
	}
	xp := []int{0, 180, 260, 360}[tier]
	if len(xpTenths) > 0 {
		xp = xpTenths[0]
	}
	s.award(p, xp, nil)
	s.syncPatchFull(p, patch)
}

// fertilize treats the patch at once (the Fertile Soil spell).
// fertilize treats a patch with a compost tier (Patches
// fertilize): the spell form passes consume=false and an XP
// override in tenths (Fertile Soil always pays 18 XP — 180
// tenths — even for ultracompost, TS Spells 72); the bucket
// form consumes the item and uses the tier default.
func (s *shared) fertilize(p *game.Player, patch *Patch, tier int, consume bool, xpTenths ...int) bool {
	if !s.canCompost(p, patch) {
		return false
	}
	if consume {
		id := s.tables.ItemID([]string{"", "Compost", "Supercompost", "Ultracompost"}[tier])
		if !p.Inventory().Contains(id) {
			return false
		}
		p.Inventory().DeleteNumber(id, 1)
		p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Bucket"), 1))
	}
	s.treat(p, patch, tier, xpTenths...)
	// Only a bucket is poured. The spell has already played its
	// own cast animation, and playing the pour over it is what
	// made Fertile Soil look like a bucket of supercompost.
	if consume {
		p.PerformAnimation(animCompost, 0)
	}
	return true
}

// swapForBucket swaps one compost item for an empty bucket.
func (s *shared) swapForBucket(p *game.Player, id int) bool {
	if !p.Inventory().Contains(id) {
		return false
	}
	p.Inventory().DeleteNumber(id, 1)
	p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Bucket"), 1))
	return true
}

// pourCompost pours compost from a bucket: the pour and its
// sound now, the patch treated and named two ticks later
// (captures). `use` takes the compost then and says whether
// there was any.
func (s *shared) pourCompost(p *game.Player, patch *Patch, tier int, use func() bool) bool {
	if !s.canCompost(p, patch) {
		return false
	}
	p.PerformAnimation(animCompost, 0)
	sound(p, soundCompost)
	s.after(p, 2, func() {
		if stInt(s.stateFor(p, patch), "compost") != 0 || !use() {
			return
		}
		s.treat(p, patch, tier)
		p.SendMessage(fmt.Sprintf("You treat the %s with %s.", patchNoun(patch), compostWords[tier]))
	})
	return true
}

// ---------------------------------------------------------------------------
// Cure / health-check
// ---------------------------------------------------------------------------

// cure cures a diseased plant (or prunes it, or cuts willow
// branches). useItem false is the spell form (no item used).
func (s *shared) cure(p *game.Player, patch *Patch, useItem bool, usedID int) bool {
	state := s.stateFor(p, patch)
	if state == nil {
		return false
	}
	// A grown, checked willow with no stump gives branches when
	// cured with anything but plant cure.
	if useItem && usedID != s.tables.ItemID("Plant cure") && stString(state, "crop") == "WILLOW" &&
		stString(state, "status") == "grown" && stBool(state, "checked") && !stBool(state, "stump") {
		if !s.hasTool(p, "Secateurs") && !s.requireTool(p, "Magic secateurs") {
			return false
		}
		now := s.now()
		branchAt := stInt64(state, "branchAt")
		if branchAt == 0 {
			branchAt = now
		}
		elapsed := int((now - branchAt) / (5 * minuteMillis))
		branches, hasBranches := state["branches"]
		branchCount := 6
		if hasBranches {
			branchCount = numInt(branches)
		}
		branchCount = minInt(6, branchCount+elapsed)
		state["branches"] = branchCount
		state["branchAt"] = branchAt + int64(elapsed*5*minuteMillis)
		if branchCount == 0 {
			p.SendMessage("There are no branches ready to cut yet.")
			return false
		}
		if !s.give(p, s.tables.ItemID("Willow branch"), 1) {
			return false
		}
		state["branches"] = branchCount - 1
		p.PerformAnimation(animPrune, 0)
		return true
	}
	if stString(state, "status") != "diseased" {
		p.SendMessage("This plant is not diseased.")
		return false
	}
	if useItem {
		pruning := s.pruningPatch(p, patch, state)
		plantCureID := s.tables.ItemID("Plant cure")
		secateursID := s.tables.ItemID("Secateurs")
		magicSecateursID := s.tables.ItemID("Magic secateurs")
		if pruning && (usedID == plantCureID || (!s.hasTool(p, "Secateurs") && !s.hasTool(p, "Magic secateurs"))) {
			p.SendMessage("Use secateurs to prune the diseased leaves.")
			return false
		}
		if !pruning && (usedID == secateursID || usedID == magicSecateursID) {
			p.SendMessage("This plant needs plant cure, not pruning.")
			return false
		}
		if !pruning {
			if !p.Inventory().Contains(plantCureID) {
				p.SendMessage("You need plant cure to cure this plant.")
				return false
			}
			p.Inventory().DeleteNumber(plantCureID, 1)
			p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Vial"), 1))
		}
		if pruning {
			p.PerformAnimation(animPrune, 0)
		} else {
			p.PerformAnimation(animCure, 0)
		}
		if pruning && mathRandFloat64() < pruneFailureChance {
			p.SendMessage("There are still some diseased leaves left.")
			return false
		}
	}
	state["status"] = "growing"
	crop := s.tables.Crops[stString(state, "crop")]
	state["nextAt"] = nextGrowth(s.now(), int64(stageMinutes(crop, stInt(state, "stage"))), farmOffset(s.farmFor(p)))
	s.syncPatchFull(p, patch)
	return true
}

// pruningPatch reports whether a diseased patch is cured by
// pruning (the current render variant's actions include
// "Prune") rather than by plant cure.
func (s *shared) pruningPatch(p *game.Player, patch *Patch, state map[string]any) bool {
	if s == nil || s.tables == nil || s.tables.defs == nil {
		return false
	}
	loc := s.tables.defs.GetObject(patch.ID)
	if loc == nil || len(loc.Transforms) == 0 {
		return false
	}
	value, ok := patchValue(s.tables, patch, state)
	if !ok || value < 0 || value >= len(loc.Transforms) {
		return false
	}
	variant := s.tables.defs.GetObject(loc.Transforms[value])
	if variant == nil {
		return false
	}
	for _, action := range variant.Actions {
		if action == "Prune" {
			return true
		}
	}
	return false
}

// healthCheck checks a grown crop's health (the check-health
// action): the check XP, the pending planting XP, the
// "farming:check-health" event (Guild contracts consume it).
func (s *shared) healthCheck(p *game.Player, patch *Patch) {
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	crop := s.tables.Crops[stString(state, "crop")]
	if crop == nil || stString(state, "status") != "grown" || stBool(state, "checked") {
		return
	}
	state["checked"] = true
	s.award(p, crop.CheckXP, crop)
	s.awardPendingPlantExperience(p, patch, state)
	// Captured nouns: "the tree" (tree, fruit, hardwood and
	// crystal patches), "the Spirit Tree", "the Calquat Tree",
	// "the potato cactus"; the Wiki gives "the bush".
	var noun string
	switch crop.Type {
	case "SPIRIT_TREE":
		noun = "Spirit Tree"
	case "CALQUAT":
		noun = "Calquat Tree"
	case "CACTUS":
		noun = strings.ToLower(crop.Name)
	case "BUSH":
		noun = "bush"
	default:
		noun = "tree"
	}
	spam(p, fmt.Sprintf("You examine the %s for signs of disease and find that it is in perfect health.", noun))
	s.cropRewards(p, crop)
	s.ask("farming:check-health", map[string]any{"player": p, "crop": crop.Key, "type": crop.Type, "patch": patch, "experience": crop.CheckXP})
}

// awardPendingPlantExperience pays the deferred planting XP
// (Model: planting XP is deferred until the crop is harvested
// or cleared dead; herbs always pend, other crops pend only
// when plantExperiencePending is true).
func (s *shared) awardPendingPlantExperience(p *game.Player, patch *Patch, state map[string]any) bool {
	if state == nil {
		return false
	}
	crop := s.tables.Crops[stString(state, "crop")]
	if crop == nil {
		return false
	}
	if pending, ok := state["plantExperiencePending"]; ok && pending == false {
		return false
	}
	_, has := state["plantExperiencePending"]
	pending := false
	if v, ok := state["plantExperiencePending"].(bool); ok && v {
		pending = true
	} else if !has && crop.Type == "HERB" {
		pending = true
	}
	if !pending {
		return false
	}
	s.award(p, crop.PlantXP, crop)
	state["plantExperiencePending"] = false
	return true
}

// hasSpaceFor reports whether the player can take another
// harvest from a patch (an open herb sack takes the herbs
// itself).
func (s *shared) hasSpaceFor(p *game.Player, state map[string]any) bool {
	if p == nil || state == nil {
		return false
	}
	crop := s.tables.Crops[stString(state, "crop")]
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	if !inv.IsFull() {
		return true
	}
	// An open herb sack takes the herbs itself (Guild.storeCrop).
	if crop != nil && crop.Type == "HERB" && s.openHerbSack(p) {
		return true
	}
	if crop == nil || crop.Produce < 0 {
		return false
	}
	obj := s.tables.defs.GetItem(crop.Produce)
	return obj != nil && obj.Stackability != 0 && inv.Contains(crop.Produce)
}

// canPick reports whether a grown patch can be picked now, and
// how (PICKS); it says why not.
func (s *shared) canPick(p *game.Player, patch *Patch) *pickSpec {
	state := s.stateFor(p, patch)
	if state == nil {
		return nil
	}
	crop := s.tables.Crops[stString(state, "crop")]
	if crop == nil || stString(state, "status") != "grown" {
		return nil
	}
	if crop.CheckXP != 0 && !stBool(state, "checked") {
		s.healthCheck(p, patch)
		return nil
	}
	if crop.Type == "HESPORI" {
		s.harvestHespori(p, patch)
		return nil
	}
	if crop.Produce < 0 || woodTreeTypes[crop.Type] || stInt(state, "lives") <= 0 {
		return nil
	}
	switch crop.Type {
	case "ALLOTMENT", "HERB", "HOPS", "BELLADONNA":
		if !s.requireTool(p, "Spade") {
			return nil
		}
	}
	if crop.Type == "BELLADONNA" && !s.tables.BelladonnaHandwear[p.Equipment().ForSlot(game.HandsSlot).ID()] {
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(2, game.HitMaskGreen)})
		}
		p.SendMessage("Your hands are not protected from the poisonous nightshade.")
		return nil
	}
	if !s.hasSpaceFor(p, state) {
		spam(p, "You have run out of inventory space.")
		return nil
	}
	if crop.Type == "CRYSTAL_TREE" || crop.Type == "CELASTRUS" {
		axe := s.requireAxe(p, patch)
		if axe == nil {
			return nil
		}
		// Crystal tree capture (recording 819): the swing line
		// at once, the shatter four ticks later.
		if crop.Type == "CRYSTAL_TREE" {
			return &pickSpec{anim: axe.AnimationID, pickSound: soundCrystalShatter, delay: 4,
				swing: "You swing your axe at the tree.", each: "You shatter the crystal tree into crystal shards."}
		}
	}
	if spec, ok := picks[crop.Type]; ok {
		out := spec
		return &out
	}
	return &pickSpec{anim: animPickLow, delay: 1}
}

// requireAxe returns the axe Woodcutting would use (one the
// player has the level for), or nil after the captured refusal.
func (s *shared) requireAxe(p *game.Player, patch *Patch) *woodcutting.Axe {
	req := &woodcutting.AxeRequest{Player: p}
	s.ask("woodcutting:axe", req)
	if req.Axe != nil {
		return req.Axe
	}
	// Captures word it two ways: tree patches "which ...
	// woodcutting", fruit and crystal trees "that ...
	// Woodcutting".
	if woodTreeTypes[patch.Type] {
		p.SendMessage("You need an axe to chop down this tree.<br>You do not have an axe which you have the woodcutting level to use.")
	} else {
		p.SendMessage("You need an axe to chop down this tree.<br>You do not have an axe that you have the Woodcutting level to use.")
	}
	return nil
}

// harvest picks one produce from a grown patch (Patches
// harvest). It returns false when the patch is empty afterwards.
func (s *shared) harvest(p *game.Player, patch *Patch) bool {
	state := s.stateFor(p, patch)
	if state == nil {
		return false
	}
	crop := s.tables.Crops[stString(state, "crop")]
	if crop == nil || stString(state, "status") != "grown" || crop.Produce < 0 || stInt(state, "lives") <= 0 {
		return false
	}
	pickLine := ""
	if spec, ok := picks[crop.Type]; ok {
		pickLine = spec.each
	}
	if crop.Type == "CRYSTAL_TREE" {
		pickLine = "You shatter the crystal tree into crystal shards."
	}
	level := p.Skills().CurrentLevel(game.SkillFarming)
	attas := activeAnima(s.tables, s.farmFor(p), s.now()) == "ATTAS"
	var amount int
	switch {
	case crop.Key == "WOAD":
		amount = 3
	case crop.Key == "LIMPWURT":
		mult := 1.0
		if s.hasTool(p, "Magic secateurs") {
			mult = 1.1
		}
		if attas {
			mult *= 1.05
		}
		amount = 3 + int(math.Floor(float64(int(math.Floor(mathRandFloat64()*float64(level))))*mult/10))
	case crop.Type == "BELLADONNA":
		amount = belladonnaBase + int(mathRandFloat64()*float64(level/belladonnaLevelStep+1))
	case crop.Type == "CRYSTAL_TREE":
		amount = 16 + stInt(state, "compost")*4 + int(mathRandFloat64()*5)
	default:
		amount = 1
	}
	produce := crop.Produce
	blessing := crop.Type == "GRAPES" && p.Inventory().Contains(s.tables.ItemID("Bologa's blessing"))
	if blessing {
		produce = s.tables.ItemID("Zamorak's grapes")
	}
	// Content may change what one pick yields and its XP
	// ("farming:pick", a league relic's triple, noted harvests),
	// or take some of it itself (`stored`, a league fragment's
	// banked harvests).
	experience := crop.HarvestXP
	if crop.Type != "FLOWER" && crop.Type != "BELLADONNA" {
		experience = crop.HarvestXP * amount
	}
	pick := &pickRequest{Player: p, Crop: crop.Key, Patch: patch, ItemID: produce, Amount: amount, Experience: experience}
	s.ask("farming:pick", pick)
	picked := produce
	if pick.ItemID > 0 {
		picked = pick.ItemID
	}
	pickedAmount := amount
	if pick.Amount > 0 {
		pickedAmount = pick.Amount
	}
	left := pickedAmount - pick.Stored
	if left < 0 {
		left = 0
	}
	sack := crop.Type == "HERB" && picked == produce && s.openHerbSack(p)
	if left > 0 && !(sack && s.storeCrop(p, crop, produce, left)) && !s.give(p, picked, left) {
		return false
	}
	s.ask("farming:harvested", map[string]any{"player": p, "crop": crop.Key, "patch": patch, "itemId": picked, "amount": pickedAmount})
	if blessing {
		p.Inventory().DeleteNumber(s.tables.ItemID("Bologa's blessing"), 1)
	}
	if pickLine != "" {
		if pickLine == "generic" {
			spam(p, fmt.Sprintf("You pick %s.", article(strings.ToLower(s.itemName(picked)))))
		} else if strings.HasPrefix(pickLine, "You ") {
			spam(p, pickLine)
		} else {
			spam(p, fmt.Sprintf("You pick %s.", pickLine))
		}
	}
	xp := experience
	if pick.Experience >= 0 {
		xp = pick.Experience
	}
	s.award(p, xp, crop)
	variable := compostableYieldTypes[crop.Type] || crop.Type == "BUSH" || crop.Type == "CACTUS" || crop.Type == "GRAPES" || crop.Type == "CORAL"
	chance := s.saveLifeChance(p, patch, crop, level, attas)
	if !variable || mathRandFloat64() >= chance {
		state["lives"] = stInt(state, "lives") - 1
	}
	if crop.Type == "FLOWER" || crop.Type == "BELLADONNA" || crop.Type == "CRYSTAL_TREE" {
		state["lives"] = 0
	}
	if stInt(state, "lives") == 0 {
		if spec, ok := picks[crop.Type]; ok && spec.begin {
			p.SendMessage(fmt.Sprintf("The %s is now empty.", patchNoun(patch)))
		}
		s.awardPendingPlantExperience(p, patch, state)
		if crop.CheckXP == 0 {
			s.cropRewards(p, crop)
		}
		s.ask("farming:harvest", map[string]any{"player": p, "crop": crop.Key, "patch": patch})
		if crop.Type == "GRAPES" {
			state["status"] = "dead"
		} else if crop.Regrow == 0 && crop.Type != "CELASTRUS" {
			s.clearPatch(p, patch)
		}
		return false
	}
	return true
}

// saveLifeChance is the per-harvest life-save probability for a
// patch (Patches saveLifeChance): the Farming cape perk, the
// Falador diary bonuses on the Falador herb patch, and the
// magic secateurs.
func (s *shared) saveLifeChance(p *game.Player, patch *Patch, crop *Crop, level int, attas bool) float64 {
	capeReq := &game.SkillcapePerkRequest{Player: p, Skill: "FARMING"}
	s.ask(game.SkillcapeHasPerkEventName, capeReq)
	diary := 0
	if crop.Type == "HERB" {
		if patch.X == 2813 && patch.Y == 3463 {
			switch {
			case getVarbit(p, 4478) != 0:
				diary = 25
			case getVarbit(p, 4477) != 0:
				diary = 17
			case getVarbit(p, 4476) != 0:
				diary = 10
			}
		} else if (patch.X == 1738 || patch.X == 1238) && getVarbit(p, 7927) != 0 {
			diary = 10
		}
	}
	return saveLifeChance(crop, level, s.hasTool(p, "Magic secateurs"), capeReq.Result, diary, attas)
}

// dig digs a patch up (Patches dig): a scarecrow is lifted, a
// dead crop or stump is cleared, a growing single-crop patch
// refuses, a grown wood/fruit tree must be chopped first.
func (s *shared) dig(p *game.Player, patch *Patch) {
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	if stBool(state, "scarecrow") {
		if s.requireTool(p, "Spade") && s.give(p, s.tables.ItemID("Scarecrow"), 1) {
			state["scarecrow"] = false
			s.syncPatchFull(p, patch)
		}
		return
	}
	if stString(state, "crop") == "" {
		return
	}
	crop := s.tables.Crops[stString(state, "crop")]
	if crop == nil {
		return
	}
	if crop.Type == "REDWOOD" && stString(state, "status") == "grown" {
		p.SendMessage("Ask Alexandra to remove the redwood tree.")
		return
	}
	if stString(state, "status") == "dead" || stBool(state, "stump") {
		s.clearCrop(p, patch, state, crop)
		return
	}
	if stString(state, "status") == "growing" && s.onlyOneCropFits(patch) {
		p.SendMessage("You cannot dig up a healthy crop while it is growing in this patch.")
		return
	}
	if (woodTreeTypes[crop.Type] || crop.Type == "FRUIT_TREE") && stString(state, "status") == "grown" {
		p.SendMessage("Chop the tree down before digging out the stump, or pay a gardener to remove it.")
		return
	}
	if !s.requireTool(p, "Spade", "You need a spade to clear a farming patch.") {
		return
	}
	if getVarbit(p, digWarningDisabledVarbit) == 1 {
		s.clearCrop(p, patch, state, crop)
		return
	}
	s.choose(p, []choiceEntry{
		{"Yes, I want to clear it for new crops.", func() {
			if nearPatch(p, patch) && sameMap(s.stateFor(p, patch), state) {
				s.clearCrop(p, patch, state, crop)
			}
		}},
		{"No, I want to leave it as it is.", func() {}},
	}, "Are you sure you want to dig up this patch?")
}

// clearCrop digs out a crop or stump with the captured start
// and finish lines.
func (s *shared) clearCrop(p *game.Player, patch *Patch, state map[string]any, crop *Crop) {
	if !s.requireTool(p, "Spade", "You need a spade to clear a farming patch.") {
		return
	}
	stump := ""
	if stBool(state, "stump") {
		if crop.Type == "FRUIT_TREE" {
			stump = "fruit tree stump"
		} else {
			stump = "tree stump"
		}
	}
	start := "You start digging the farming patch..."
	if stump != "" {
		start = fmt.Sprintf("You start digging up the %s.", stump)
	}
	s.startClear(p, patch, start, func() {
		if !sameMap(s.stateFor(p, patch), state) {
			return
		}
		if stBool(state, "stump") && crop.Type == "TREE" {
			// Wiki Tree_roots_(Farming): one more root every
			// eight levels above planting, capped at four;
			// temporary boosts apply when the stump is dug.
			roots := 1 + minInt(3, (p.Skills().CurrentLevel(game.SkillFarming)-crop.Level)/8)
			amount := maxInt(1, roots)
			itemID := s.tables.ItemID(crop.Name + " roots")
			if !s.give(p, itemID, amount) {
				return
			}
			s.ask("farming:roots", map[string]any{"player": p, "crop": crop.Key, "patch": patch, "itemId": itemID, "amount": amount})
		}
		s.clearPatch(p, patch)
		if stump != "" {
			spam(p, fmt.Sprintf("You dig up the %s.", stump))
		} else {
			spam(p, "You have successfully cleared this patch for new crops.")
		}
	})
}

// clearPatch empties a patch (Patches clearPatch): the pending
// planting XP is paid when the crop was dead.
func (s *shared) clearPatch(p *game.Player, patch *Patch) {
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	if stString(state, "status") == "dead" {
		s.awardPendingPlantExperience(p, patch, state)
	}
	farm := s.farmFor(p)
	farmPatches(farm)[patch.Key()] = emptyPatch(s.now(), farm, 0)
	s.syncPatchFull(p, patch)
}

// onlyOneCropFits reports whether a patch type grows only one
// crop species (the June 2026 early-clear rule).
func (s *shared) onlyOneCropFits(patch *Patch) bool {
	if s == nil || s.tables == nil || patch == nil {
		return false
	}
	keys := map[string]bool{}
	for _, crop := range s.tables.Crops {
		if crop.Type == patch.Type {
			keys[crop.Key] = true
		}
	}
	return len(keys) == 1
}

// inspect says the captured one-paragraph inspect line, and
// the gardener's when one protects the patch.
func (s *shared) inspect(p *game.Player, patch *Patch) {
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	crop := s.tables.Crops[stString(state, "crop")]
	soil := "The soil has not been treated."
	if compost := stInt(state, "compost"); compost != 0 {
		soil = fmt.Sprintf("The soil has been treated with %s.", compostWords[compost])
	}
	var name string
	if crop != nil {
		if woodTreeTypes[crop.Type] || crop.Type == "FRUIT_TREE" || crop.Type == "SPIRIT_TREE" || crop.Type == "CALQUAT" || crop.Type == "CELASTRUS" || crop.Type == "REDWOOD" || crop.Type == "CRYSTAL_TREE" || crop.Type == "HARDWOOD_TREE" {
			if strings.HasSuffix(strings.ToLower(crop.Name), " tree") {
				name = crop.Name
			} else {
				name = crop.Name + " tree"
			}
		} else {
			name = strings.ToLower(crop.Name)
		}
	}
	var growth string
	switch {
	case crop != nil && stString(state, "status") == "grown":
		growth = fmt.Sprintf("The patch (%s) is fully grown.", name)
	case crop != nil:
		growth = fmt.Sprintf("The patch has %s growing in it and is at state %d/%d.", name, stInt(state, "stage"), crop.Stages)
	case stBool(state, "scarecrow"):
		growth = "A scarecrow protects nearby sweetcorn."
	case stInt(state, "weeds") != 0:
		growth = "The patch needs weeding."
	default:
		growth = "The patch is empty and weeded."
	}
	p.SendMessage(fmt.Sprintf("This is %s. %s %s", article(patchNoun(patch)), soil, growth))
	if stBool(state, "protected") {
		p.SendMessage("A nearby gardener is looking after this patch for you.")
	}
}

// fillPlantPot fills a plant pot from an empty patch: the short
// trowel dig, then the pot is filled two ticks later.
func (s *shared) fillPlantPot(p *game.Player, patch *Patch, state map[string]any, id int) {
	if stString(state, "crop") != "" || stBool(state, "scarecrow") {
		p.SendMessage("You can only fill a plantpot from an empty farming patch.")
		return
	}
	if stInt(state, "weeds") != 0 {
		p.SendMessage("This patch needs weeding first.")
		return
	}
	if !s.requireTool(p, "Gardening trowel") {
		return
	}
	p.PerformAnimation(animFillPot, 0)
	s.after(p, 2, func() {
		if !p.Inventory().Contains(id) {
			return
		}
		p.Inventory().DeleteNumber(id, 1)
		p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Filled plant pot"), 1))
	})
}

// canUsePatch reports whether the player may use a patch (the
// Troll herb quest, the Lletya fruit quest, the Harmony elite
// diary — all fail closed, as the quest/diary systems are
// unported — and the "farming:can-use-patch" event).
func (s *shared) canUsePatch(p *game.Player, patch *Patch) bool {
	if patch == s.trollHerbPatch() {
		req := &questStateRequest{Player: p, Key: "my_arms_big_adventure"}
		s.ask("quest:is-complete", req)
		if !req.Complete {
			p.SendMessage("You must complete My Arm's Big Adventure to use this herb patch.")
			return false
		}
	}
	req := &canUsePatchRequest{Player: p, Patch: patch, Allow: true}
	if patch == s.lletyaFruitPatch() {
		q := &questStateRequest{Player: p, Key: "mournings_end_part_i"}
		s.ask("quest:is-started", q)
		if !q.Started {
			p.SendMessage("You must start Mourning's End Part I to use this fruit tree patch.")
			return false
		}
	}
	s.ask("farming:can-use-patch", req)
	if req.Allow && patch == s.harmonyHerbPatch() {
		d := &diaryCompleteRequest{Player: p, Diary: "morytania", Tier: "elite"}
		s.ask("diary:is-complete", d)
		if !d.Complete {
			p.SendMessage("You must complete the elite Morytania Diary to use this herb patch.")
			return false
		}
	}
	return req.Allow
}

// lletyaFruitPatch is the Lletya fruit tree patch (2346, 3161).
func (s *shared) lletyaFruitPatch() *Patch {
	if s == nil || s.tables == nil {
		return nil
	}
	for _, p := range s.tables.Patches {
		if p.Type == "FRUIT_TREE" && p.X == 2346 && p.Y == 3161 && p.Z == 0 {
			return p
		}
	}
	return nil
}

// harmonyHerbPatch is the Harmony Island herb patch (3789, 2837).
func (s *shared) harmonyHerbPatch() *Patch {
	if s == nil || s.tables == nil {
		return nil
	}
	for _, p := range s.tables.Patches {
		if p.Type == "HERB" && p.X == 3789 && p.Y == 2837 && p.Z == 0 {
			return p
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Routing
// ---------------------------------------------------------------------------

// onObjectInteraction is the patch router (Patches
// objectInteraction): Hespori cave / Tithe / Guild first, then
// the redwood ladder, then the patch actions by cache action name.
func (s *shared) onObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	delete(s.work, p)
	s.hesporiCave(event)
	if !event.Handled {
		s.titheObject(event)
	}
	if !event.Handled {
		s.guildObject(event)
	}
	if event.Handled {
		return
	}
	loc := event.Location
	if loc.X == 1224 && loc.Y == 3755 && event.Definition != nil && event.Definition.Name() == "Rope ladder" {
		event.Handled = true
		redwood := s.redwoodPatch()
		if loc.Z == 0 && redwood != nil && !stBool(s.stateFor(p, redwood), "checked") {
			p.SendMessage("The redwood tree must be fully grown and health-checked first.")
			return
		}
		destZ := 0
		if loc.Z == 0 {
			destZ = 1
		}
		game.MovePlayerTo(p, game.Location{X: 1225, Y: 3755, Z: destZ})
		return
	}
	patch := s.findPatch(event.ObjectID, loc)
	if patch == nil {
		return
	}
	event.Handled = true
	if !s.canUsePatch(p, patch) {
		return
	}
	s.advanceFarmPlayer(p)
	if !s.clickGate(p) {
		return
	}
	action := strings.ToLower(event.Option)
	if strings.Contains(patch.Type, "COMPOST") {
		s.binAction(p, patch, action)
		s.syncPatchFull(p, patch)
		return
	}
	state := s.stateFor(p, patch)
	switch action {
	case "rake":
		s.startWork(p, patch, "rake")
	case "inspect":
		s.inspect(p, patch)
	case "guide":
		var parts []string
		for _, crop := range s.tables.Crops {
			if crop.Type == patch.Type {
				parts = append(parts, fmt.Sprintf("%s (%d)", crop.Name, crop.Level))
			}
		}
		p.SendMessage(fmt.Sprintf("This patch grows: %s.", strings.Join(parts, ", ")))
	case "check-health":
		s.healthCheck(p, patch)
	case "water":
		s.waterPatch(p, patch, -1, -1)
	case "cure", "prune":
		s.cure(p, patch, true, -1)
	case "clear":
		if state != nil && state["hesporiLoot"] != nil {
			s.harvestHespori(p, patch)
		} else {
			s.dig(p, patch)
		}
	case "dig-up", "dig", "remove":
		s.dig(p, patch)
	case "travel":
		if state != nil && stBool(state, "checked") {
			s.spiritTravel(p, patch)
		}
	case "chop-down":
		if patch.Type == "CRYSTAL_TREE" {
			s.startWork(p, patch, "harvest")
		} else if state != nil && stString(state, "status") == "grown" && stBool(state, "checked") {
			s.chopTree(p, patch, event)
		}
	case "chop":
		if patch.Type == "CELASTRUS" && state != nil && stString(state, "status") == "grown" && stInt(state, "lives") == 0 && s.requireAxe(p, patch) != nil {
			state["stump"] = true
			state["nextAt"] = int64(math.MaxInt64)
			p.PerformAnimation(animChop, 0)
		} else if state != nil && stString(state, "status") == "grown" && stBool(state, "checked") {
			s.chopTree(p, patch, event)
		}
	case "cut":
		if patch.Type == "REDWOOD" && state != nil && stString(state, "status") == "grown" && stBool(state, "checked") {
			s.chopTree(p, patch, event)
		} else {
			s.startWork(p, patch, "harvest")
		}
	case "harvest", "pick", "pick-from", "collect", "pick-fruit", "pick-apple", "pick-banana", "pick-orange", "pick-leaf", "pick-pineapple", "pick-papaya", "pick-coconut", "pick-dragonfruit", "pick-spine", "pick-cactus", "take":
		s.startWork(p, patch, "harvest")
	default:
		s.inspect(p, patch)
	}
	s.syncPatchFull(p, patch)
}

// chopTree emits the woodcutting:chop request for a grown,
// checked tree (Patches objectInteraction chop-down).
func (s *shared) chopTree(p *game.Player, patch *Patch, event *plugins.ObjectInteractionEvent) {
	if s.requireAxe(p, patch) == nil {
		return
	}
	state := s.stateFor(p, patch)
	crop := s.tables.Crops[stString(state, "crop")]
	logID := s.tables.ItemID("Logs")
	if crop != nil && woodTreeTypes[patch.Type] {
		logID = crop.Produce
	}
	req := &woodcutting.ChopRequest{Player: p, Object: event.Object, LogID: logID, RemoveOnly: patch.Type == "FRUIT_TREE"}
	s.ask("woodcutting:chop", req)
}

// onItemOnObject routes item-on-patch uses (Patches
// itemOnObject): Tithe first, then the patch uses.
func (s *shared) onItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	delete(s.work, p)
	s.titheItem(event)
	if event.Handled {
		return
	}
	id := event.ItemID
	patch := s.findPatch(event.ObjectID, event.Location)
	if patch == nil {
		name := ""
		if def := s.tables.defs.GetObject(event.ObjectID); def != nil {
			name = strings.ToLower(def.Name)
		}
		// Hay sack filling on a hay bale/stack.
		if (strings.Contains(name, "hay bale") || strings.Contains(name, "hay stack") || name == "hay") && id == s.tables.ItemID("Empty sack") {
			event.Handled = true
			p.Inventory().DeleteAtSlot(event.ItemSlot, 1, true)
			p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Hay sack"), 1))
			return
		}
		// Water-source filling for watering cans.
		if isWaterSourceName(name) && isWateringCanName(s.itemName(id)) {
			event.Handled = true
			// 15938 is the damaged water pump (brew_water_pump_damaged).
			if event.ObjectID == 15938 {
				p.SendMessage("This water pump is damaged.")
				return
			}
			if slot := p.Inventory().ForSlot(event.ItemSlot); slot.ID() == id {
				can := slot
				if s.itemName(id) == "Gricoller's can" {
					setMetaInt(&can, gricollerWaterMeta, 1000)
				} else {
					can.SetID(s.tables.ItemID("Watering can(8)"))
				}
				p.Inventory().SetItem(event.ItemSlot, can)
				p.Inventory().RefreshItems()
			}
		}
		return
	}
	event.Handled = true
	if !s.canUsePatch(p, patch) {
		return
	}
	if !s.clickGate(p) || !p.Inventory().Contains(id) {
		return
	}
	s.advanceFarmPlayer(p)
	state := s.stateFor(p, patch)
	if strings.Contains(patch.Type, "COMPOST") {
		s.binAction(p, patch, "", id, event.ItemSlot)
		s.syncPatchFull(p, patch)
		return
	}
	itemName := s.itemName(id)
	compostTier := 0
	for i, name := range []string{"Compost", "Supercompost", "Ultracompost"} {
		if id == s.tables.ItemID(name) {
			compostTier = i + 1
		}
	}
	switch {
	case itemName == "Seed box" || itemName == "Open seed box":
		s.plantFromBox(p, patch, p.Inventory().ForSlot(event.ItemSlot), id, event.ItemSlot)
	case s.tables.Seeds[id] != nil:
		s.plant(p, patch, id, inventorySeeds(p, id))
	case id == s.tables.ItemID("Rake"):
		s.startWork(p, patch, "rake")
	case id == s.tables.ItemID("Spade") && patch.Type == "HESPORI" && state != nil && stString(state, "status") == "grown":
		s.harvestHespori(p, patch)
	case id == s.tables.ItemID("Spade"):
		s.dig(p, patch)
	case id == s.tables.ItemID("Plant cure") || id == s.tables.ItemID("Secateurs") || id == s.tables.ItemID("Magic secateurs"):
		s.cure(p, patch, true, id)
	case isWateringCanName(itemName):
		s.waterPatch(p, patch, id, event.ItemSlot)
	case itemName == "Bottomless compost bucket":
		s.useBottomless(p, patch, id, event.ItemSlot)
	case id == s.tables.ItemID("Amulet of Nature"):
		farm := s.farmFor(p)
		farm["boundPatch"] = patch.Key()
		if stString(state, "crop") != "" {
			farm["boundStatus"] = stString(state, "status")
		} else {
			farm["boundStatus"] = "empty"
		}
		p.SendMessage("You bind the amulet to this patch.")
	case compostTier != 0:
		tier := compostTier
		s.pourCompost(p, patch, tier, func() bool { return s.swapForBucket(p, id) })
	case id == s.tables.ItemID("Saltpetre") && patch.Type == "GRAPES" && state != nil && stString(state, "crop") == "" && stInt(state, "compost") == 0 && s.requireTool(p, "Gardening trowel"):
		p.Inventory().DeleteNumber(id, 1)
		state["compost"] = 1
	case id == s.tables.ItemID("Scarecrow") && patch.Type == "FLOWER" && state != nil && stString(state, "crop") == "" && stInt(state, "weeds") == 0 && !stBool(state, "scarecrow"):
		if !s.hasLevel(p, scarecrowLevel, "scarecrow") {
			return
		}
		p.Inventory().DeleteNumber(id, 1)
		state["scarecrow"] = true
		s.ask("farming:scarecrow", map[string]any{"player": p, "patch": patch})
	case id == s.tables.ItemID("Plant pot"):
		s.fillPlantPot(p, patch, state, id)
	default:
		p.SendMessage("Nothing interesting happens.")
	}
	s.syncPatchFull(p, patch)
}

// scarecrowLevel is the Farming level to place a scarecrow
// (Wiki, Scarecrow).
const scarecrowLevel = 23

// isWaterSourceName reports whether an object name is a water
// source a watering can fills from.
func isWaterSourceName(name string) bool {
	switch name {
	case "fountain", "sink", "gold sink", "waterpump", "water pump",
		"pump and drain", "pump and tub", "water barrel", "well":
		return true
	}
	return false
}

// onItemOnItem routes item-on-item uses (Patches itemOnItem):
// notes are accepted only for bottomless filling, never other
// Farming recipes/storage.
func (s *shared) onItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	delete(s.work, event.Player)
	used := event.UsedItemID
	with := event.UsedWithItemID
	usedNoted := s.isNoted(used)
	withNoted := s.isNoted(with)
	if usedNoted || withNoted {
		// Notes are accepted only for bottomless filling.
		if !usedNoted && s.itemName(with) == "Bottomless compost bucket" ||
			!withNoted && s.itemName(used) == "Bottomless compost bucket" {
			s.farmingItemPair(event)
		}
		return
	}
	s.storagePair(event)
	if !event.Handled {
		s.farmingItemPair(event)
	}
}

// isNoted reports whether an item id is a noted item.
func (s *shared) isNoted(id int) bool {
	if s == nil || s.tables == nil || s.tables.defs == nil {
		return false
	}
	obj := s.tables.defs.GetItem(id)
	return obj != nil && obj.NoteTemplate >= 0
}

// onNpcInteraction routes NPC clicks (Patches npcInteraction).
func (s *shared) onNpcInteraction(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	delete(s.work, event.Player)
	s.hesporiNpc(event)
	if !event.Handled {
		s.titheNpc(event)
	}
	if !event.Handled {
		s.guildNpc(event)
	}
	if !event.Handled {
		s.farmingNpc(event)
	}
}

// onItemOnNpc routes item-on-NPC uses (Patches itemOnNpc).
func (s *shared) onItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	delete(s.work, event.Player)
	s.titheItemOnNpc(event)
	if !event.Handled {
		s.guildItemOnNpc(event)
	}
	if !event.Handled {
		s.farmingItemOnNpc(event)
	}
}

// onSpellOnObject routes spell-on-patch casts (Patches
// spellOnObject).
func (s *shared) onSpellOnObject(event *plugins.SpellOnObjectEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	delete(s.work, event.Player)
	patch := s.findPatch(event.ObjectID, event.Location)
	if patch != nil && !s.canUsePatch(event.Player, patch) {
		event.Handled = true
		return
	}
	s.farmingSpell(event, patch)
}

// spiritTravel opens the spirit tree network's menu
// (SpiritTrees) for a grown, checked spirit tree.
func (s *shared) spiritTravel(p *game.Player, patch *Patch) {
	s.ask("spirit-trees:open", map[string]any{"player": p, "x": patch.X, "y": patch.Y, "z": patch.Z})
}

// grownSpiritTrees answers which spirit tree patches the
// player has grown and checked (SpiritTrees asks).
func (s *shared) grownSpiritTrees(payload any) {
	req, ok := payload.(*SpiritTreesGrownRequest)
	if !ok || req == nil || req.Player == nil || !s.tablesOK() {
		return
	}
	farm := s.farmFor(req.Player)
	for _, p := range s.tables.Patches {
		if p.Type != "SPIRIT_TREE" {
			continue
		}
		if state := stateFor(farm, p); state != nil && stBool(state, "checked") {
			req.Patches = append(req.Patches, SpiritTreePatch{X: p.X, Y: p.Y, Z: p.Z})
		}
	}
}

// onValidateTree answers the woodcutting:validate-tree query
// for a patch tree.
func (s *shared) onValidateTree(payload any) {
	req, ok := payload.(*woodcutting.ValidateTreeRequest)
	if !ok || req == nil || req.Player == nil || req.Object == nil || !s.tablesOK() {
		return
	}
	pos := req.Object.Location()
	patch := s.findPatch(req.Object.ID(), pos)
	if patch == nil {
		return
	}
	state := s.stateFor(req.Player, patch)
	req.Allow = state != nil && stString(state, "status") == "grown" && stBool(state, "checked") && !stBool(state, "stump")
	if patch.Type == "REDWOOD" {
		redwoodAdvance(state, s.now())
		branch := s.redwoodBranchIndex(patch, req.Object)
		req.Allow = state != nil && stString(state, "status") == "grown" && stBool(state, "checked") && branch >= 0 && !redwoodBranchCut(state, branch)
	}
}

// onDepleteTree handles the woodcutting:deplete-tree event for
// a patch tree: a redwood branch is cut (and regrows), any
// other tree becomes a stump until the respawn. The payload is
// woodcutting's DepleteTreeRequest — the event carries the
// producer's type, not a farming-local twin.
func (s *shared) onDepleteTree(payload any) {
	req, ok := payload.(*woodcutting.DepleteTreeRequest)
	if !ok || req == nil || req.Player == nil || req.Object == nil || !s.tablesOK() {
		return
	}
	pos := req.Object.Location()
	patch := s.findPatch(req.Object.ID(), pos)
	if patch == nil {
		return
	}
	req.Handled = true
	state := s.stateFor(req.Player, patch)
	if state == nil {
		return
	}
	if patch.Type == "REDWOOD" {
		branch := s.redwoodBranchIndex(patch, req.Object)
		if branch < 0 || stString(state, "status") != "grown" || !stBool(state, "checked") {
			return
		}
		redwoodAdvance(state, s.now())
		if redwoodBranchCut(state, branch) {
			return
		}
		redwoodCutBranch(state, branch, s.now())
		s.nextRefresh[req.Player] = redwoodNextDue(state)
		s.syncPatchFull(req.Player, patch)
		return
	}
	state["stump"] = true
	state["nextAt"] = s.now() + int64(req.RespawnTicks*600)
	s.syncPatchFull(req.Player, patch)
}

// ---------------------------------------------------------------------------
// Growth, tick, login/logout
// ---------------------------------------------------------------------------

// advanceFarmPlayer advances one player's farm (Patches
// advanceFarm): offline growth applies in time order; the
// automatic herb harvest never runs (no
// "farming:auto-harvest-rules" emitter in Go), so onMature is
// nil.
func (s *shared) advanceFarmPlayer(p *game.Player) {
	if s == nil || p == nil || !s.tablesOK() {
		return
	}
	farm := s.farmFor(p)
	advanceFarm(s.tables, farm, s.now(), mathRandFloat64, nil)
}

// grow advances a player's farm and refreshes the seedling
// clock and the amulet of nature (Patches grow).
func (s *shared) grow(p *game.Player, allowAuto bool) {
	if s == nil || p == nil || !s.tablesOK() {
		return
	}
	farm := s.farmFor(p)
	now := s.now()
	if getVarbit(p, 7925) != 0 {
		farm["hosidiusProtected"] = true
	}
	if getVarbit(p, 4465) != 0 {
		farm["faladorProtected"] = true
	}
	if getVarp(p, 4130) >= 16000 {
		farm["fortisProtected"] = true
	}
	if allowAuto {
		s.advanceFarmPlayer(p)
	} else {
		advanceFarm(s.tables, farm, now, mathRandFloat64, nil)
	}
	s.seedlingDue[p] = s.growSeedlings(p, now)
	bound := farmPatches(farm)[stString(farm, "boundPatch")]
	boundState, _ := bound.(map[string]any)
	status := "empty"
	if boundState != nil && stString(boundState, "crop") != "" {
		status = stString(boundState, "status")
	}
	if stString(farm, "boundStatus") != status && (status == "diseased" || status == "dead" || status == "grown") && s.hasTool(p, "Amulet of Nature") {
		p.SendMessage(fmt.Sprintf("Your amulet of nature hums: the crop in your bound patch is %s.", status))
	}
	farm["boundStatus"] = status
}

// refresh grows a player, syncs the nearby patches and
// schedules the next refresh (Patches refresh).
func (s *shared) refresh(p *game.Player, allowAuto bool) {
	if s == nil || p == nil {
		return
	}
	s.grow(p, allowAuto)
	s.syncNearby(p)
	s.schedule(p)
	delete(s.dirty, p)
	redwood := s.redwoodPatch()
	if redwood != nil {
		if state := stateFor(s.farmFor(p), redwood); state != nil {
			if due := redwoodNextDue(state); due < math.MaxInt64 {
				s.nextRefresh[p] = due
			} else {
				delete(s.nextRefresh, p)
			}
		}
	}
}

// schedule sets a player's next refresh due (Patches schedule):
// the next patch growth, seedling growth, or the five-minute
// sweep, whichever is first.
func (s *shared) schedule(p *game.Player) {
	if s == nil || p == nil {
		return
	}
	farm := s.farmFor(p)
	now := s.now()
	due := nextDue(s.tables, farm)
	if seedling, ok := s.seedlingDue[p]; ok && seedling < due {
		due = seedling
	}
	if now+sweepMillis < due {
		due = now + sweepMillis
	}
	s.nextRefresh[p] = due
}

// redwoodPatch returns the Redwood patch (there is one).
func (s *shared) redwoodPatch() *Patch {
	if s == nil || s.tables == nil {
		return nil
	}
	for _, p := range s.tables.Patches {
		if p.Type == "REDWOOD" {
			return p
		}
	}
	return nil
}

// farmingTick is the 1-tick farming task (Patches farmingTick):
// WORK steps, PENDING runs, near-patch sync on tile change,
// and refreshes for players whose growth is due.
func (s *shared) farmingTick() {
	if s == nil {
		return
	}
	s.tick++
	s.geomancyTick()
	now := s.now()
	for p := range s.pending {
		s.runPending(p, false)
	}
	for p, work := range s.work {
		s.workStep(p, work)
	}
	for p := range s.dirty {
		s.schedule(p)
	}
	for p := range s.dirty {
		delete(s.dirty, p)
	}
	for p := range s.tracked {
		if p == nil {
			continue
		}
		loc := p.Location()
		tile := (int64(loc.Z) << 28) | (int64(loc.X) << 14) | int64(loc.Y)
		if s.lastTile[p] != tile {
			s.lastTile[p] = tile
			s.syncNearby(p)
		}
		if due, ok := s.nextRefresh[p]; ok && due <= now {
			s.refresh(p, true)
		}
	}
}

// onServerStartup starts the farming tick (Patches
// startTicking): a repeating 1-tick task on the world's task
// manager. It is a no-op until the tables load.
func (s *shared) onServerStartup(event *plugins.ServerLifecycleEvent) {
	if s == nil {
		return
	}
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		s.farmingTick()
		return false
	})
	task.Name = "FarmingTick"
	tm.Schedule(task)
}

// onPlayerLogin advances offline growth first, then tracks the
// player and refreshes (Patches login).
func (s *shared) onPlayerLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	farm := s.farmFor(p)
	for _, raw := range farmPatches(farm) {
		if state, ok := raw.(map[string]any); ok {
			state["hesporiFight"] = false
		}
	}
	delete(s.rendered, p)
	delete(s.tracked, p)
	s.tracked[p] = true
	s.lastTile[p] = -1
	s.refresh(p, false)
	s.titheLogin(p)
	s.rewardsLogin(p)
	s.settingsLogin(p)
}

// onPlayerLogout cancels work, runs pending at once, and
// untracks the player (Patches logout).
func (s *shared) onPlayerLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	delete(s.tracked, p)
	s.hesporiLogout(p)
	s.runPending(p, true)
	delete(s.work, p)
	delete(s.rendered, p)
	delete(s.nextRefresh, p)
	delete(s.lastTile, p)
	delete(s.seedlingDue, p)
	delete(s.dirty, p)
	s.titheLogout(p)
	s.rewardsLogout(p)
	s.toolsLogout(p)
	s.vaultLogout(p)
	s.seedBoxLogout(p)
	s.geomancyLogout(p)
}

// onPlayerDisconnect cancels automatic harvesting (a no-op in
// Go: auto-harvest never runs).
func (s *shared) onPlayerDisconnect(event *plugins.PlayerDisconnectEvent) {
	// Patches disconnect: cancelAuto + AUTO_DISCONNECTED. Both
	// are no-ops here — automatic herb harvesting never runs
	// without a "farming:auto-harvest-rules" emitter.
}

// onAdvanceTime is the agent:advance-time test hook (Patches
// advanceTime): moves this player's farming clock `ms`
// forward, then grows as normal.
func (s *shared) onAdvanceTime(payload any) {
	req, ok := payload.(*AdvanceTimeRequest)
	if !ok || req == nil || req.Player == nil || !s.tracked[req.Player] {
		return
	}
	p := req.Player
	farm := s.farmFor(p)
	for _, raw := range farmPatches(farm) {
		state, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if v := stInt64(state, "nextAt"); v != 0 {
			state["nextAt"] = v - req.Ms
		}
		if v := stInt64(state, "plantedAt"); v != 0 {
			state["plantedAt"] = v - req.Ms
		}
		if branches, ok := state["redwoodBranches"].([]any); ok {
			for i, b := range branches {
				if at := numInt64(b); at > 0 {
					branches[i] = at - req.Ms
				}
			}
		}
	}
	s.shiftSaplingMeta(p, req.Ms)
	delete(s.seedlingDue, p)
	s.refresh(p, true)
	req.HandledBy = append(req.HandledBy, "Farming")
}

// shiftSaplingMeta moves every "farming:sapling-at" item meta
// in the inventory and banks `ms` forward (Patches
// advanceTime).
func (s *shared) shiftSaplingMeta(p *game.Player, ms int64) {
	s.shiftSaplingMetaIn(p, ms)
}

// onLevelUpPopup pauses WORK through a level-up pop-up
// (Patches pauseWork).
func (s *shared) onLevelUpPopup(payload any) {
	event, ok := payload.(*skillactions.LevelUpPopupOpenedPayload)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	work, ok := s.work[p]
	if !ok || work == nil {
		return
	}
	skillactions.PauseForLevelUp(event, map[*game.Player]skillactions.Session{p: work}, func(player *game.Player) {
		delete(s.work, player)
	}, nil)
}

// onWorldInput cancels WORK on world input (Patches cancelWork).
func (s *shared) onWorldInput(payload any) {
	req, ok := payload.(*worldInputRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	delete(s.work, req.Player)
	s.hesporiInput(req)
}

// ---------------------------------------------------------------------------
// Option dialogue (Patches choose)
// ---------------------------------------------------------------------------

// choiceEntry is one option-dialogue entry.
type choiceEntry struct {
	text   string
	action func()
}

// choose shows an option dialogue, four entries per page with
// a "More options" fifth, and a "Cancel" when only one entry
// is shown (Patches choose). The Go dialogue callback is
// per-dialogue, so no separate button handler is needed (the
// TS farmingOptionClick exists because generic legacy dialogue
// callbacks do not identify the widget that sent them).
func (s *shared) choose(p *game.Player, entries []choiceEntry, title string) {
	s.choosePage(p, entries, 0, title)
}

func (s *shared) choosePage(p *game.Player, entries []choiceEntry, page int, title string) {
	if p == nil || len(entries) == 0 {
		return
	}
	start := page * 4
	if start >= len(entries) {
		start = 0
		page = 0
	}
	end := start + 4
	if end > len(entries) {
		end = len(entries)
	}
	shown := append([]choiceEntry{}, entries[start:end]...)
	if len(entries) > 4 {
		next := page + 1
		if (page+1)*4 >= len(entries) {
			next = 0
		}
		shown = append(shown, choiceEntry{"More options", func() { s.choosePage(p, entries, next, title) }})
	}
	if len(shown) == 1 {
		shown = append(shown, choiceEntry{"Cancel", func() {}})
	}
	texts := make([]string, len(shown))
	for i, entry := range shown {
		texts[i] = entry.text
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	dialogue := game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
		if dm := p.GetDialogueManager(); dm != nil {
			dm.Advance()
		}
		number := int(option)
		if number < 1 || number > len(shown) {
			return
		}
		if action := shown[number-1].action; action != nil {
			action()
		}
	}), texts...)
	if title != "" {
		dialogue.SetTitle(title)
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(dialogue))
}
