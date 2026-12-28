package agility

import (
	"math"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// attempt.go — the entry-plugin attempt flow, ported from
// Agility.plugin.js: findObstacle, usable/unmet, rollSuccess,
// attemptObstacle, finishObstacle, advanceCourse, completeLap,
// skipAhead, and the operate/route/claim/step-on-tile handlers.
// All XP here is in tenths (the Go tables store XPtenths); the
// whole-XP conversion happens at the SkillManager call, where
// fractional XP truncates (the established Go rule).

// Mark constants (Agility.plugin.js:19-44). The cooldown,
// despawn and loot-category values live in constants.go.
const (
	markLapChance           = 2.0 / 6.0
	markOverlevelMultiplier = 0.2
	markOverlevelThreshold  = 20
	rooftopEnergyRestore    = 1.5
	startLapScript          = 5173
	endLapScript            = 5174
	addXpScript             = 5175
	lapClockEpochMS         = 1704067200000 // Date.UTC(2024, 0, 1)
	tickMS                  = 600
)

// yanilleGrappleCrossing is one YANILLE_GRAPPLE_CROSSINGS row
// (Agility.plugin.js:36-39): object tile, start tile, landing.
type yanilleGrappleCrossing struct {
	object, start, landing game.Location
}

var yanilleGrappleCrossings = []yanilleGrappleCrossing{
	{object: loc(2556, 3074, 0), start: loc(2556, 3075, 0), landing: loc(2556, 3074, 1)},
	{object: loc(2556, 3073, 0), start: loc(2556, 3072, 0), landing: loc(2556, 3073, 1)},
}

// resolvedAttempt is one obstacle/shortcut as this player can
// use it: the entry's fields with the chosen requires
// alternative spread over them (Agility.plugin.js usable:
// steps/start/end/method). Courses and shortcuts resolve into
// the same shape so attemptObstacle runs once.
type resolvedAttempt struct {
	course   *course
	object   plugins.GameObject // the clicked object (nil for tile/NPC attempts)
	name     string             // shortcut name; "" for a course obstacle
	method   string
	level    int
	xpTenths int
	xpFn     func(*stepContext) int
	stepsFn  func(*stepContext) ([]step, error)
	startMsg obstacleMessage
	endMsg   obstacleMessage
	render   *int
	fail     *failBranch
	// failStepsFn resolves the failure steps; nil means the
	// fail has no steps (a failed roll then runs nothing).
	failStepsFn   func(*stepContext) ([]step, error)
	failStart     obstacleMessage
	failEnd       obstacleMessage
	failRender    *int
	keepAnimation bool
	gives         []giveTake
	takes         []giveTake
	skipTo        int
	hasSkipTo     bool
	onSuccess     func(*stepContext)
	startsLap     *bool
	startsLapFn   func(*stepContext) bool
	index         int
	diaryXP       int
	precondition  func(*stepContext) string
	forceFail     bool
	option        string
	route         []game.Location
	routeFn       func(*stepContext) *game.Location
}

// emitEvent fires a custom event through the package plugin
// (a no-op with no listeners and no api).
func (s *shared) emitEvent(name string, payload any) {
	if s == nil || s.emit == nil {
		return
	}
	s.emit(name, payload)
}

// agilityLevel is the player's current Agility level
// (Agility.plugin.js agilityLevel).
func agilityLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 1
	}
	return player.Skills().CurrentLevel(game.SkillAgility)
}

// skillingChance is the OSRS skilling success roll the Wiki's
// success charts use (Agility.plugin.js skillingChance).
func skillingChance(low, high, level int) float64 {
	capped := level
	if capped < 1 {
		capped = 1
	}
	if capped > 99 {
		capped = 99
	}
	return (1 + math.Floor(float64(low*(99-capped))/98+float64(high*(capped-1))/98+0.5)) / 256
}

// rollSuccess is whether the obstacle succeeds
// (Agility.plugin.js rollSuccess): a fail block with low/high
// rolls the OSRS chance; the older linear form is baseChance%
// at the requirement, rising to certain success at
// neverFailLevel. Obstacles without a fail block never fail.
func rollSuccess(player *game.Player, fail *failBranch, requirement int) bool {
	if fail == nil {
		return true
	}
	level := agilityLevel(player)
	if fail.Low != 0 && fail.High != 0 {
		return mathRandFloat64() < skillingChance(fail.Low, fail.High, level)
	}
	never := fail.NeverFailLevel
	if never == 0 {
		never = requirement + 20
	}
	if level >= never {
		return true
	}
	base := fail.BaseChance
	if base == 0 {
		base = 75
	}
	from := fail.FromLevel
	if from == 0 {
		from = requirement
	}
	denom := never - from
	if denom < 1 {
		denom = 1
	}
	extra := level - from
	if extra < 0 {
		extra = 0
	}
	chance := base + float64(extra)*(100-base)/float64(denom)
	return mathRandFloat64()*100 < chance
}

// skillMessage is the below-level refusal for a skill gate
// (Agility.plugin.js skillMessage).
func skillMessage(skillName string, level int) string {
	name := skillName
	if len(name) > 0 {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	article := "a"
	if len(name) > 0 && strings.ContainsRune("AEIOU", rune(name[0])) {
		article = "an"
	}
	return "You need " + article + " " + name + " level of at least " + itoa(level) + " to attempt this."
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// diaryTierComplete asks whether a diary tier is done
// (Agility.plugin.js diaryTierComplete): the handler sets
// Complete true; no answer means not done.
func (s *shared) diaryTierComplete(player *game.Player, diary, tier string) bool {
	req := &DiaryCompleteRequest{Player: player, Diary: diary, Tier: tier}
	s.emitEvent(DiaryCompleteEventName, req)
	return req.Complete
}

// diaryBonusChance is the chance of the first of bonuses whose
// diary tier is done, else 0 (Agility.plugin.js
// diaryBonusChance).
func (s *shared) diaryBonusChance(player *game.Player, bonuses []diaryChance) float64 {
	for _, bonus := range bonuses {
		if s.diaryTierComplete(player, bonus.Diary, bonus.Tier) {
			if bonus.Den == 0 {
				return 0
			}
			return float64(bonus.Num) / float64(bonus.Den)
		}
	}
	return 0
}

// unmet is why a requires alternative isn't met, or ""
// (Agility.plugin.js unmet). Quests and diaries this server
// doesn't know are no bar: only an explicit false blocks.
func (s *shared) unmet(player *game.Player, alt *requireAlt) string {
	if alt == nil {
		return ""
	}
	for _, req := range alt.Skills {
		skill := skillID(req.Skill)
		if player == nil || player.Skills() == nil || player.Skills().CurrentLevel(skill) < req.Level {
			return skillMessage(req.Skill, req.Level)
		}
	}
	if player != nil {
		eq := player.Equipment()
		for _, check := range alt.Equipped {
			if !s.equippedMatches(player, eq, check) {
				return check.Message
			}
		}
		inv := player.Inventory()
		for _, item := range alt.Items {
			if inv == nil || !inv.Contains(item.ItemID) {
				return item.Message
			}
		}
	}
	for _, q := range alt.Quests {
		req := &QuestRequest{Player: player, Key: q.Key}
		if q.Started {
			s.emitEvent(QuestStartedEventName, req)
			if req.Answered && !req.Started {
				return q.Message
			}
		} else {
			s.emitEvent(QuestCompleteEventName, req)
			if req.Answered && !req.Complete {
				return q.Message
			}
		}
	}
	if alt.Diary != nil && alt.Diary.Enforce {
		if !s.diaryTierComplete(player, alt.Diary.Key, alt.Diary.Tier) {
			return alt.Diary.Message
		}
	}
	if alt.SlayerTask {
		req := &SlayerTaskRequest{Player: player}
		s.emitEvent(SlayerTaskEventName, req)
		taskName := ""
		if req.Task != nil {
			taskName = strings.ToLower(*req.Task)
		}
		// TS accepts any one of the (single) task names; the
		// transcribed table keeps no name list, so any current
		// task counts as appropriate when one is set.
		if taskName == "" {
			if alt.SlayerTaskMessage != "" {
				return alt.SlayerTaskMessage
			}
			return "You need an appropriate Slayer task to attempt this."
		}
	}
	return ""
}

// skillID maps a TS skill name to the Go skill id (the
// requires alternatives use Agility, Strength and Ranged;
// an unknown name maps to Agility so the gate still reads a
// level rather than skill 0).
func skillID(name string) int {
	switch strings.ToLower(name) {
	case "attack":
		return game.SkillAttack
	case "defence", "defense":
		return game.SkillDefence
	case "strength":
		return game.SkillStrength
	case "hitpoints":
		return game.SkillHitpoints
	case "ranged":
		return game.SkillRanged
	case "prayer":
		return game.SkillPrayer
	case "magic":
		return game.SkillMagic
	case "cooking":
		return game.SkillCooking
	case "woodcutting":
		return game.SkillWoodcutting
	case "fletching":
		return game.SkillFletching
	case "fishing":
		return game.SkillFishing
	case "firemaking":
		return game.SkillFiremaking
	case "crafting":
		return game.SkillCrafting
	case "smithing":
		return game.SkillSmithing
	case "mining":
		return game.SkillMining
	case "herblore":
		return game.SkillHerblore
	case "agility":
		return game.SkillAgility
	case "thieving":
		return game.SkillThieving
	case "slayer":
		return game.SkillSlayer
	case "farming":
		return game.SkillFarming
	case "runecrafting":
		return game.SkillRunecrafting
	case "construction":
		return game.SkillConstruction
	case "hunter":
		return game.SkillHunter
	case "sailing":
		return game.SkillSailing
	default:
		return game.SkillAgility
	}
}

// equippedMatches checks one equipped requirement
// (Agility.plugin.js unmet: ids match any id in the slot, or
// the worn item's name contains the given name). ItemAt
// returns the empty item (id -1) for an empty slot.
func (s *shared) equippedMatches(player *game.Player, eq *game.Equipment, check equippedCheck) bool {
	if player == nil || eq == nil {
		return false
	}
	slot := equipmentSlot(check.Slot)
	heldID := eq.ItemAt(slot).ID()
	if len(check.ItemIDs) > 0 {
		for _, id := range check.ItemIDs {
			if heldID == id {
				return true
			}
		}
		return false
	}
	if check.NameContains != "" {
		name := s.itemName(heldID)
		return strings.Contains(strings.ToLower(name), strings.ToLower(check.NameContains))
	}
	return false
}

// itemName is an item's display name from the loaded cache
// ("" with no definitions facade or no such item).
func (s *shared) itemName(id int) string {
	if s == nil || s.tables == nil || s.tables.defs == nil || id < 0 {
		return ""
	}
	if item := s.tables.defs.GetItem(id); item != nil {
		return item.Name
	}
	return ""
}

// equipmentSlot maps a TS slot name to the Go equipment slot.
func equipmentSlot(name string) int {
	switch strings.ToLower(name) {
	case "head":
		return game.HeadSlot
	case "cape":
		return game.CapeSlot
	case "amulet":
		return game.AmuletSlot
	case "weapon":
		return game.WeaponSlot
	case "body":
		return game.BodySlot
	case "shield":
		return game.ShieldSlot
	case "legs":
		return game.LegSlot
	case "gloves", "hands":
		return game.HandsSlot
	case "boots":
		return game.FeetSlot
	case "feet":
		return game.FeetSlot
	case "ring":
		return game.RingSlot
	case "ammunition", "ammo":
		return game.AmmunitionSlot
	default:
		return game.WeaponSlot
	}
}

// usableCourse resolves a course obstacle for this player
// (Agility.plugin.js usable): with requires, the first met
// alternative wins (spreading its steps/method); without it,
// the Agility level. Returns the resolved attempt, or a
// refusal string.
func (s *shared) usableCourse(player *game.Player, entry *obstacleEntry, ctx *stepContext) (*resolvedAttempt, string) {
	if entry == nil {
		return nil, ""
	}
	res := &resolvedAttempt{
		course: entryCourse(entry), name: "", level: entry.Level,
		xpTenths: entry.XPtenths, xpFn: entry.XPFn,
		startMsg: entry.StartMsg, endMsg: entry.EndMsg,
		render: entry.RenderID, fail: entry.Fail,
		keepAnimation: entry.KeepAnimation,
		gives:         entry.Gives, takes: entry.Takes,
		skipTo: entry.SkipTo, hasSkipTo: entry.SkipTo != 0,
		onSuccess: entry.OnSuccess,
		startsLap: entry.StartsLap, startsLapFn: entry.StartsLapFn,
		index: entry.Index, diaryXP: entry.DiaryXPtenths,
		precondition: entry.Precondition, forceFail: entry.ForceFail,
		option: entry.Option, route: entry.Route,
	}
	res.stepsFn = func(c *stepContext) ([]step, error) {
		if entry.StepsFn != nil {
			return entry.StepsFn(c), nil
		}
		return entry.Steps, nil
	}
	if entry.Fail != nil {
		f := entry.Fail
		res.failStart = f.StartMsg
		res.failEnd = f.EndMsg
		res.failRender = f.RenderID
		res.failStepsFn = func(c *stepContext) ([]step, error) {
			if f.StepsFn != nil {
				return f.StepsFn(c), nil
			}
			return f.Steps, nil
		}
	}
	if len(entry.Requires) == 0 {
		if agilityLevel(player) < entry.Level {
			return nil, "You need an Agility level of at least " + itoa(entry.Level) + " to attempt this."
		}
		return res, ""
	}
	refusal := ""
	for i := range entry.Requires {
		alt := &entry.Requires[i]
		if reason := s.unmet(player, alt); reason != "" {
			if refusal == "" {
				refusal = reason
			}
			continue
		}
		if alt.Method != "" {
			res.method = alt.Method
		}
		if alt.StepsFn != nil {
			res.stepsFn = func(c *stepContext) ([]step, error) {
				return alt.StepsFn(c), nil
			}
		} else if len(alt.Steps) > 0 {
			steps := alt.Steps
			res.stepsFn = func(*stepContext) ([]step, error) { return steps, nil }
		}
		return res, ""
	}
	return nil, refusal
}

// usableShortcut resolves a compiled shortcut for this player
// (Agility.plugin.js usable, over the compiled form): the
// level is LevelFn when set, else the entry level; the level
// message replaces the generic below-level line.
func (s *shared) usableShortcut(player *game.Player, compiled *compiledShortcut, ctx *stepContext) (*resolvedAttempt, string) {
	if compiled == nil || compiled.Entry == nil {
		return nil, ""
	}
	entry := compiled.Entry
	level := entry.Level
	if compiled.LevelFn != nil {
		level = compiled.LevelFn(ctx)
	}
	res := &resolvedAttempt{
		course: nil, name: entry.Name, level: level,
		xpTenths: entry.XPtenths,
		stepsFn:  compiled.StepsFn,
		routeFn:  compiled.RouteFn,
		option:   entry.Option, route: entry.Route,
		keepAnimation: entry.KeepAnimation,
		precondition:  compiled.Precondition,
	}
	if compiled.StartMsg != nil {
		res.startMsg = obstacleMessage{Text: compiled.StartMsg.Text, Kind: compiled.StartMsg.Kind}
	}
	if compiled.EndMsg != nil {
		res.endMsg = obstacleMessage{Text: compiled.EndMsg.Text, Kind: compiled.EndMsg.Kind}
	}
	res.render = entry.RenderID
	if compiled.Fail != nil {
		res.fail = compiled.Fail.Fail
		if compiled.Fail.EndMsg != nil {
			res.failEnd = obstacleMessage{Text: compiled.Fail.EndMsg.Text, Kind: compiled.Fail.EndMsg.Kind}
		}
		res.failRender = compiled.Fail.RenderID
		res.failStepsFn = compiled.Fail.StepsFn
	}
	if len(compiled.Requires) == 0 {
		if agilityLevel(player) < level {
			if compiled.LevelMsg != nil && compiled.LevelMsg.Text != "" {
				return nil, compiled.LevelMsg.Text
			}
			return nil, "You need an Agility level of at least " + itoa(level) + " to attempt this."
		}
		return res, ""
	}
	refusal := ""
	for _, alt := range compiled.Requires {
		if reason := s.unmet(player, alt); reason != "" {
			if refusal == "" {
				refusal = reason
			}
			continue
		}
		if alt.Method != "" {
			res.method = alt.Method
		}
		if alt.StepsFn != nil {
			res.stepsFn = func(c *stepContext) ([]step, error) {
				return alt.StepsFn(c), nil
			}
		} else if len(alt.Steps) > 0 {
			steps := alt.Steps
			res.stepsFn = func(*stepContext) ([]step, error) { return steps, nil }
		}
		return res, ""
	}
	return nil, refusal
}

// entryCourse finds the course owning an obstacle entry.
func entryCourse(entry *obstacleEntry) *course {
	if plugin == nil || plugin.tables == nil {
		return nil
	}
	for _, c := range plugin.tables.Courses {
		if c == nil {
			continue
		}
		for _, o := range c.Obstacles {
			if o == entry {
				return c
			}
		}
	}
	return nil
}

// finalIndex is the course's highest obstacle index
// (Agility.plugin.js buildIndex: course.finalIndex).
func finalIndex(c *course) int {
	max := 0
	if c == nil {
		return 0
	}
	for _, o := range c.Obstacles {
		if o != nil && o.Index > max {
			max = o.Index
		}
	}
	return max
}

// progressState is the lap in progress
// (Agility.plugin.js PROGRESS_ATTRIBUTE { course, index }).
type progressState struct {
	Course string
	Index  int
}

// getProgress reads the player's lap progress (nil = no lap).
// The attribute is a map after a save/load round-trip (JSON
// numbers decode as float64), so both shapes are read.
func getProgress(player *game.Player) *progressState {
	if player == nil {
		return nil
	}
	switch v := player.GetAttribute(attrProgress).(type) {
	case map[string]any:
		course, _ := v["course"].(string)
		if course == "" {
			return nil
		}
		return &progressState{Course: course, Index: attrMapInt(v, "index")}
	case *progressState:
		if v == nil || v.Course == "" {
			return nil
		}
		return v
	}
	return nil
}

func attrMapInt(m map[string]any, key string) int {
	return attrAnyInt(m[key])
}

func setProgress(player *game.Player, course string, index int) {
	if player == nil {
		return
	}
	player.SetAttribute(attrProgress, map[string]any{"course": course, "index": index})
}

func clearProgress(player *game.Player) {
	if player == nil {
		return
	}
	player.SetAttribute(attrProgress, nil)
}

// getLaps reads the persisted lap counts (course key -> count).
func getLaps(player *game.Player) map[string]int {
	out := map[string]int{}
	if player == nil {
		return out
	}
	switch v := player.GetAttribute(attrLaps).(type) {
	case map[string]any:
		for k, n := range v {
			out[k] = attrAnyInt(n)
		}
	case map[string]int:
		for k, n := range v {
			out[k] = n
		}
	}
	return out
}

// attrAnyInt reads an int from a JSON-decoded attribute value.
func attrAnyInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func setLaps(player *game.Player, laps map[string]int) {
	if player == nil {
		return
	}
	m := map[string]any{}
	for k, n := range laps {
		m[k] = n
	}
	player.SetAttribute(attrLaps, m)
}

// continuesLap is whether the obstacle is the next one of the
// lap in progress (Agility.plugin.js continuesLap): the same
// course, or a course sharing its first obstacles with the one
// the lap began on; an anyOrder course only needs the lap to
// have begun.
func continuesLap(progress *progressState, c *course, index int) bool {
	if c == nil {
		return false
	}
	if progress != nil && c.AnyOrder && progress.Course == c.Key {
		return true
	}
	if progress == nil || progress.Index != index-1 {
		return false
	}
	if progress.Course == c.Key {
		return true
	}
	return c.SharesWith == progress.Course && progress.Index <= c.SharesThrough
}

// atMatches is the findObstacle `at` filter
// (Agility.plugin.js: `at[2] ?? location.z` — an omitted plane
// matches any plane; Go encodes it as Z:-1).
func atMatches(at *game.Location, loc game.Location) bool {
	if at == nil {
		return true
	}
	if at.X != loc.X || at.Y != loc.Y {
		return false
	}
	return at.Z < 0 || at.Z == loc.Z
}

// findObstacle is the obstacle on that tile
// (Agility.plugin.js findObstacle): an object in more than one
// course is the entry that continues the player's lap, else
// the first. It searches course obstacles by object id, then
// shortcuts.
func (s *shared) findObstacle(obj plugins.GameObject, objectID int, loc game.Location, player *game.Player) (*resolvedAttempt, *stepContext) {
	if s == nil || s.tables == nil {
		return nil, nil
	}
	// Course obstacles first.
	var candidates []*obstacleEntry
	for _, e := range s.tables.ByObject[objectID] {
		if atMatches(e.At, loc) {
			candidates = append(candidates, e)
		}
	}
	if len(candidates) > 1 && player != nil {
		progress := getProgress(player)
		for _, e := range candidates {
			if continuesLap(progress, entryCourse(e), e.Index) {
				ctx := &stepContext{Player: player, Object: obj, Obstacle: e, Course: entryCourse(e)}
				res, _ := s.usableCourse(player, e, ctx)
				if res != nil {
					res.object = obj
					return res, ctx
				}
				// A continuing entry the player cannot use
				// still wins the choice (TS picks it before
				// usable runs); return it with its refusal.
				return nil, ctx
			}
		}
	}
	if len(candidates) > 0 {
		e := candidates[0]
		ctx := &stepContext{Player: player, Object: obj, Obstacle: e, Course: entryCourse(e)}
		res, _ := s.usableCourse(player, e, ctx)
		if res != nil {
			res.object = obj
			return res, ctx
		}
		return nil, ctx
	}
	// Shortcuts.
	var shorts []*shortcutEntry
	for _, e := range s.tables.ByShortcutObject[objectID] {
		if len(e.AtTiles) == 0 || tileIn(e.AtTiles, loc) {
			shorts = append(shorts, e)
		}
	}
	if len(shorts) > 0 {
		e := shorts[0]
		compiled := s.tables.CompiledShortcuts[e]
		ctx := &stepContext{Player: player, Object: obj, Shortcut: e}
		res, _ := s.usableShortcut(player, compiled, ctx)
		if res != nil {
			res.object = obj
			return res, ctx
		}
		return nil, ctx
	}
	return nil, nil
}

func tileIn(tiles []game.Location, loc game.Location) bool {
	for _, t := range tiles {
		if t.X == loc.X && t.Y == loc.Y && (t.Z < 0 || t.Z == loc.Z) {
			return true
		}
	}
	return false
}

// findTileObstacle is the tile obstacle on a tile (the Pyramid
// stone blocks, ByTile).
func (s *shared) findTileObstacle(loc game.Location) *obstacleEntry {
	if s == nil || s.tables == nil {
		return nil
	}
	entries := s.tables.ByTile[loc]
	if len(entries) == 0 {
		return nil
	}
	return entries[0]
}

// interactionClickType is the configured action's cache slot,
// or the first click for ordinary shortcuts
// (Agility.plugin.js interactionClickType): no option -> 1;
// option not found -> no match.
func interactionClickType(option string, def plugins.ObjectDefinition) (int, bool) {
	if option == "" {
		return 1, true
	}
	if def == nil {
		return 0, false
	}
	actions := def.Interactions()
	if actions == nil {
		return 0, false
	}
	for i, action := range actions {
		if action == option {
			return i + 1, true
		}
	}
	return 0, false
}

// attemptObstacle runs one obstacle/shortcut attempt
// (Agility.plugin.js attemptObstacle). The ctx carries the
// player, the object (or tile), and the entry; objectID is
// the clicked object's id (-1 for tile obstacles); objLoc is
// the object/tile location.
func (s *shared) attemptObstacle(player *game.Player, ctx *stepContext, res *resolvedAttempt, objectID int, objLoc game.Location) {
	if s == nil || player == nil || res == nil || ctx == nil {
		return
	}
	level := res.level
	// The usable check already ran in findObstacle; re-run it
	// here so direct callers (claimLadderObstacle, stepOntoTile)
	// get the refusal too.
	if res.course != nil && ctx.Obstacle != nil {
		if _, refusal := s.usableCourse(player, ctx.Obstacle, ctx); refusal != "" {
			sendMessage(player, refusal, msgPlain, 0)
			return
		}
	}
	if res.course == nil && ctx.Shortcut != nil {
		if _, refusal := s.usableShortcut(player, s.tables.CompiledShortcuts[ctx.Shortcut], ctx); refusal != "" {
			sendMessage(player, refusal, msgPlain, 0)
			return
		}
	}
	blocked := ""
	if res.precondition != nil {
		blocked = res.precondition(ctx)
	}
	if blocked != "" {
		message(player, blocked)
		return
	}
	forced := res.forceFail
	fail := res.fail
	roll := &RollRequest{Player: player, ObjectID: objectID, Success: !forced && rollSuccess(player, fail, level)}
	if !forced {
		s.emitEvent(RollEventName, roll)
	}
	success := roll.Success
	// Resolve the steps: success steps, else the fail steps
	// (nil fail -> no run at all, as in TS).
	var steps []step
	if success {
		if res.stepsFn != nil {
			var err error
			steps, err = res.stepsFn(ctx)
			if err != nil {
				return
			}
		}
	} else {
		if fail == nil || res.failStepsFn == nil {
			return
		}
		var err error
		steps, err = res.failStepsFn(ctx)
		if err != nil {
			return
		}
	}
	if steps == nil {
		return
	}
	actionStart := player.Location()
	actionPrivateArea := player.PrivateArea()
	lapStart := success && s.startsLap(res, ctx)
	if lapStart && res.course != nil && res.course.Helper != 0 {
		steps = withHighlight(steps, res.course.Helper)
	}
	s.emitEvent(ObstacleStartEventName, &ObstacleStartEvent{
		Player: player, ObjectID: objectID, Location: objLoc, Success: success,
	})
	startMsg := res.startMsg
	if !success {
		if res.failStart.Text != "" {
			startMsg = res.failStart
		}
	}
	if startMsg.Text != "" {
		sendMessage(player, startMsg.Text, startMsg.Kind, 0)
	}
	render := res.render
	if !success && res.failRender != nil {
		render = res.failRender
	} else if !success && res.fail != nil {
		// fail?.render ?? obstacle.render: a fail without its
		// own render keeps the obstacle's.
		render = res.render
	}
	s.run(*ctx, steps, runOptions{
		Render:        render,
		BusyVarbit:    res.course != nil,
		Agility:       true,
		KeepAnimation: success && res.keepAnimation,
		OnFinish: func(completed bool) {
			s.finishObstacle(player, res, success, completed, lapStart)
			if completed && success {
				shortcut := ""
				if res.course == nil {
					shortcut = res.name
				}
				s.emitEvent(ObstacleEventName, &ObstacleEvent{
					Player: player, ObjectID: objectID, Location: objLoc,
					Shortcut: shortcut, Method: res.method,
				})
				s.maybeYanilleGrapple(player, res, objectID, objLoc, actionStart, actionPrivateArea)
			}
			if completed && success && res.hasSkipTo {
				s.skipAhead(player, res, ctx)
			}
		},
	})
}

// maybeYanilleGrapple emits agility:yanille-grapple when the
// crossing matches exactly (Agility.plugin.js:694-711): the
// grapple method, the Wall (Yanille) name, one of the three
// object ids, the exact object/start/landing tiles, no private
// area at attempt start or now, HP above 0, and not a
// logout completion.
func (s *shared) maybeYanilleGrapple(player *game.Player, res *resolvedAttempt, objectID int, objLoc, actionStart game.Location, actionPrivateArea *game.PrivateArea) {
	if res == nil || res.method != "grapple" || res.name != "Wall (Yanille)" {
		return
	}
	if objectID != 17047 && objectID != 17049 && objectID != 17050 {
		return
	}
	landing := player.Location()
	matched := false
	var start game.Location
	for _, c := range yanilleGrappleCrossings {
		if objLoc == c.object && actionStart == c.start && landing == c.landing {
			matched = true
			start = c.start
			break
		}
	}
	if !matched {
		return
	}
	if actionPrivateArea != nil || player.PrivateArea() != nil {
		return
	}
	if player.Skills() == nil || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	if s.logoutCompletions[player] {
		return
	}
	s.emitEvent(YanilleGrappleEventName, &YanilleGrappleEvent{
		Player: player, ObjectID: objectID, Location: objLoc,
		Method: res.method, Start: start,
	})
}

// startsLap is whether the obstacle begins a lap
// (Agility.plugin.js startsLap): StartsLapFn wins, else the
// explicit StartsLap, else index 1; shortcuts never start one.
func (s *shared) startsLap(res *resolvedAttempt, ctx *stepContext) bool {
	if res == nil || res.course == nil {
		return false
	}
	if res.startsLapFn != nil {
		return res.startsLapFn(ctx)
	}
	if res.startsLap != nil {
		return *res.startsLap
	}
	return res.index == 1
}

// withHighlight inserts the course-highlight varbit step before
// the first step that isn't a wait/face/faceDir
// (Agility.plugin.js withHighlight).
func withHighlight(steps []step, helper int) []step {
	highlight := step{kind: stepVarbit, varbitID: highlightVarbit, varbitValue: helper}
	at := -1
	for i, st := range steps {
		if st.kind != stepWait && st.kind != stepFace && st.kind != stepFaceDir {
			at = i
			break
		}
	}
	if at < 0 {
		return append(append([]step{}, steps...), highlight)
	}
	out := make([]step, 0, len(steps)+1)
	out = append(out, steps[:at]...)
	out = append(out, highlight)
	out = append(out, steps[at:]...)
	return out
}

// finishObstacle pays the obstacle out when its run ends
// (Agility.plugin.js finishObstacle): lap-start script, XP
// (diary XP when its tier is done — the transcribed tables
// carry no diary key, so the plain XP always pays), end
// message, rooftop energy, onSuccess, gives, takes, lap
// advance.
func (s *shared) finishObstacle(player *game.Player, res *resolvedAttempt, success, completed, lapStart bool) {
	if s == nil || player == nil || res == nil || !completed {
		return
	}
	if success && lapStart && res.course != nil && res.course.Helper != 0 {
		s.sendClientScript(player, startLapScript, game.ClientScriptInt(int(lapClock(s))))
	}
	xpTenths := 0
	if success {
		xpTenths = res.xpTenths
		if res.xpFn != nil {
			xpTenths = res.xpFn(&stepContext{Player: player, Object: res.object, Course: res.course})
		}
		// Diary XP: the transcribed tables carry DiaryXPtenths
		// but no diary/tier key, so the tier can never be
		// proven complete and the plain XP pays (gap 41).
	} else if res.fail != nil {
		xpTenths = res.fail.XPTenths
	}
	if xpTenths > 0 {
		s.addAgilityXp(player, xpTenths, res.course)
	}
	endMsg := res.endMsg
	if !success {
		endMsg = res.failEnd
	}
	if endMsg.Text != "" {
		sendMessage(player, endMsg.Text, endMsg.Kind, 0)
	}
	if !success {
		return
	}
	if res.course != nil && strings.Contains(res.course.Name, "Rooftop") {
		carry := attrFloatValue(player, attrEnergyCarry) + rooftopEnergyRestore
		player.SetAttribute(attrEnergyCarry, carry-math.Floor(carry))
		player.SetRunEnergy(player.GetRunEnergy() + math.Floor(carry))
		player.SendRunEnergy(player.GetRunEnergyUnits(), player.IsRunning(), player.GetWeightKg(), 0)
	}
	if res.onSuccess != nil {
		res.onSuccess(&stepContext{Player: player, Object: res.object, Course: res.course})
	}
	if len(res.gives) > 0 && res.course != nil {
		for _, give := range res.gives {
			s.giveCourseItem(player, res.course, give)
		}
	}
	for _, take := range res.takes {
		s.takeAll(player, take)
	}
	if res.course != nil && res.index != 0 {
		s.advanceCourse(player, res)
	}
}

// addAgilityXp pays Agility XP in whole units (the tenths are
// truncated, the established Go rule) and tells the course
// helper what was actually gained, in tenths
// (Agility.plugin.js addAgilityXp).
func (s *shared) addAgilityXp(player *game.Player, xpTenths int, course *course) {
	if player == nil || player.Skills() == nil {
		return
	}
	whole := xpTenths / 10
	if whole <= 0 {
		return
	}
	before := player.Skills().Experience(game.SkillAgility)
	player.Skills().AddExperiences(game.SkillAgility, whole)
	gained := (player.Skills().Experience(game.SkillAgility) - before) * 10
	if course != nil && course.Helper != 0 && gained > 0 {
		s.sendClientScript(player, addXpScript, game.ClientScriptInt(gained))
	}
}

// giveCourseItem grants an obstacle's own find
// (Agility.plugin.js giveCourseItem): the amount is mutable
// through agility:course-item, the line goes first, the item
// to the inventory, the floor for what has no room.
func (s *shared) giveCourseItem(player *game.Player, course *course, give giveTake) {
	if player == nil {
		return
	}
	key := ""
	if course != nil {
		key = course.Key
	}
	req := &CourseItemRequest{Player: player, Course: key, ItemID: give.ItemID, Amount: give.Amount}
	s.emitEvent(CourseItemEventName, req)
	amount := req.Amount
	if amount < 0 {
		amount = 0
	}
	if amount <= 0 {
		return
	}
	if give.Message != "" {
		message(player, give.Message)
	}
	inv := player.Inventory()
	if inv == nil {
		return
	}
	item := game.NewItem(give.ItemID, amount)
	added := inv.GetAddableAmount(item)
	if added > amount {
		added = amount
	}
	if added > 0 {
		inv.Adds(give.ItemID, added)
	}
	if amount > added {
		if registerGroundItem != nil {
			registerGroundItem(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, player.Username, player.Location(),
				give.ItemID, amount-added, nil, true, -1, false, nil))
		}
	}
}

// takeAll removes every unit the player carries of an item
// (Agility.plugin.js takeAll): Amount 0 means take all.
func (s *shared) takeAll(player *game.Player, take giveTake) {
	if player == nil || player.Inventory() == nil {
		return
	}
	amount := take.Amount
	if amount == 0 {
		amount = player.Inventory().GetAmount(take.ItemID)
	}
	if amount > 0 {
		player.Inventory().Delete(take.ItemID, amount)
	}
}

// advanceCourse tracks lap order (Agility.plugin.js
// advanceCourse): obstacle 1 always starts a lap; any other
// only continues it when it directly follows the last one.
// Reaching the final index completes the lap.
func (s *shared) advanceCourse(player *game.Player, res *resolvedAttempt) {
	if s == nil || player == nil || res == nil || res.course == nil {
		return
	}
	course := res.course
	progress := getProgress(player)
	var next *progressState
	if res.index == 1 {
		next = &progressState{Course: course.Key, Index: 1}
	} else if continuesLap(progress, course, res.index) {
		next = &progressState{Course: course.Key, Index: res.index}
	}
	if next != nil && res.index == finalIndex(course) {
		clearProgress(player)
		s.completeLap(player, course)
		return
	}
	if next != nil {
		setProgress(player, next.Course, next.Index)
		s.setProgressVarbit(player, course, next.Index)
	} else {
		// Not a continuation: the progress is cleared and the
		// varbit reset (TS sets PROGRESS to null and the
		// varbit to 0).
		clearProgress(player)
		s.setProgressVarbit(player, course, 0)
	}
}

// completeLap pays a finished lap out, in TS order
// (Agility.plugin.js completeLap): lap-reward emit, lap count,
// mark roll, bonus XP, lap-skill XP, diary task, lap-count
// message, progress varbits, helper end-lap script, loot
// tracker, agility:lap, agility:success.
func (s *shared) completeLap(player *game.Player, course *course) {
	if s == nil || player == nil || course == nil {
		return
	}
	reward := &LapRewardRequest{Player: player, Course: course.Key, Count: 1, XP: course.LapBonusTenths}
	s.emitEvent(LapRewardEventName, reward)
	count := reward.Count
	if count < 1 {
		count = 1
	}
	laps := getLaps(player)
	laps[course.Key] = laps[course.Key] + count
	setLaps(player, laps)
	found := s.rollMarkOfGrace(player, course)
	if reward.XP > 0 {
		s.addAgilityXp(player, reward.XP, course)
	}
	if course.LapSkill != "" && course.LapSkillXPtenths > 0 {
		if player.Skills() != nil {
			player.Skills().AddExperiences(skillID(course.LapSkill), course.LapSkillXPtenths/10)
		}
	}
	if course.DiaryTask != "" {
		if diary, task, ok := strings.Cut(course.DiaryTask, ":"); ok {
			s.emitEvent(DiaryTaskEventName, &DiaryTaskEvent{Player: player, Diary: diary, Task: task})
		}
	}
	if !attrBoolValue(player, attrLapCounterOff) {
		message(player, "Your "+course.Name+" lap count is: <col=ff0000>"+itoa(laps[course.Key])+"</col>.")
	}
	s.resetProgressVarbits(player, course)
	if course.Helper != 0 {
		s.setVarbit(player, highlightVarbit, 0)
		s.sendClientScript(player, endLapScript,
			game.ClientScriptInt(int(lapClock(s))),
			game.ClientScriptInt(count-1))
	}
	if course.LootSource != 0 {
		s.emitEvent(LootTrackerAddEventName, &LootTrackerAddEvent{
			Player: player, Source: course.LootSource,
			Category: lootTrackerCategory, Items: found,
		})
	}
	s.emitEvent(LapEventName, &LapEvent{Player: player, Course: course.Key, Laps: laps[course.Key], Count: count})
	s.emitEvent(SuccessEventName, &SuccessEvent{Player: player, Skill: game.SkillAgility, PetBase: course.PetBase})
}

// skipAhead continues a lap from a later obstacle
// (Agility.plugin.js skipAhead): portals jump the progress
// index when the lap began on the same course.
func (s *shared) skipAhead(player *game.Player, res *resolvedAttempt, ctx *stepContext) {
	if s == nil || player == nil || res == nil || res.course == nil {
		return
	}
	progress := getProgress(player)
	if progress != nil && progress.Course == res.course.Key {
		setProgress(player, progress.Course, res.skipTo)
		s.setProgressVarbit(player, res.course, res.skipTo)
	}
}

// setProgressVarbit sets a course's progress varbit, and the
// shared course's when they move together
// (Agility.plugin.js setProgressVarbit).
func (s *shared) setProgressVarbit(player *game.Player, course *course, index int) {
	if s == nil || player == nil || course == nil || s.tables == nil {
		return
	}
	if course.ProgressVarbit != 0 {
		s.setVarbit(player, course.ProgressVarbit, index)
	}
	for _, other := range s.tables.Courses {
		if other == nil || other.SharesWith != course.Key || !other.SharesProgress || other.ProgressVarbit == 0 {
			continue
		}
		if index <= other.SharesThrough {
			s.setVarbit(player, other.ProgressVarbit, index)
		}
	}
}

// resetProgressVarbits clears the course's progress varbit and,
// when they move together, the shared course's
// (Agility.plugin.js resetProgressVarbits).
func (s *shared) resetProgressVarbits(player *game.Player, course *course) {
	if s == nil || player == nil || course == nil || s.tables == nil {
		return
	}
	s.setProgressVarbit(player, course, 0)
	if course.SharesProgress {
		for _, other := range s.tables.Courses {
			if other != nil && other.Key == course.SharesWith && other.ProgressVarbit != 0 {
				s.setVarbit(player, other.ProgressVarbit, 0)
			}
		}
	}
}

// lapClock is the lap clock (Agility.plugin.js lapClock):
// (now - 2024-01-01 UTC) in 600ms ticks.
func lapClock(s *shared) int64 {
	now := int64(0)
	if s != nil {
		now = s.now()
	}
	return (now - lapClockEpochMS) / tickMS
}

// clientScriptSender is the session-side client-script send,
// reached through a type assertion on the player's Session
// (the enchantjewellery precedent).
type clientScriptSender interface {
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

// sendClientScript runs a client script on the player's session
// (no-op without one).
func (s *shared) sendClientScript(player *game.Player, scriptID int, args ...game.ClientScriptArg) {
	if s == nil || player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(clientScriptSender); ok {
		sender.SendClientScript(scriptID, args...)
	}
}

// attrFloatValue reads a float64 attribute (0 when absent or
// another shape).
func attrFloatValue(p *game.Player, key string) float64 {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// attrBoolValue reads a bool attribute (false when absent).
func attrBoolValue(p *game.Player, key string) bool {
	if p == nil {
		return false
	}
	b, _ := p.GetAttribute(key).(bool)
	return b
}

// routeToObstacle routes the player to an obstacle's route
// tile (Agility.plugin.js routeToObstacle): only when the
// obstacle has a route and the click type matches.
func (s *shared) routeToObstacle(event *plugins.ObjectRouteEvent) {
	if s == nil || event == nil || event.Player == nil || event.Object == nil {
		return
	}
	loc := event.Object.Location()
	res, ctx := s.findObstacle(event.Object, event.ObjectID, loc, event.Player)
	if res == nil || ctx == nil {
		return
	}
	routeFn := res.routeFn
	if routeFn == nil && len(res.route) > 0 {
		tile := res.route[0]
		routeFn = func(*stepContext) *game.Location { return &tile }
	}
	if routeFn == nil {
		return
	}
	clickType, ok := interactionClickType(res.option, event.Definition)
	if !ok || clickType != event.ClickType {
		return
	}
	if tile := routeFn(ctx); tile != nil {
		dest := *tile
		if dest.Z < 0 {
			dest.Z = loc.Z
		}
		// A route tile that IS the object's own tile (the
		// Falador rough wall, the Slayer Tower ivy) cannot be
		// walked onto — the tile is occupied — and the
		// WalkToTile there never arrives (its exact-arrival
		// check never fires), so the attempt silently never
		// runs (live-found, phase 58). Leave the destination
		// unset: the default object routing approaches the
		// object instead, which is what the attempt needs.
		// (TS sets the destination and its pathfinder settles
		// adjacent; the Go WalkToTile does not — gap 41.)
		if dest.X == loc.X && dest.Y == loc.Y && dest.Z == loc.Z {
			return
		}
		event.Destination = &dest
	}
}

// operateObstacle handles a first click on an indexed object
// (Agility.plugin.js operateObstacle): no obstacle or a
// click-type mismatch leaves the click unhandled; a busy
// player swallows it; otherwise the attempt runs.
func (s *shared) operateObstacle(event *plugins.ObjectInteractionEvent) bool {
	if s == nil || event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	res, ctx := s.findObstacle(event.Object, event.ObjectID, event.Location, event.Player)
	if res == nil {
		// A continuing entry the player cannot use still
		// counts as an obstacle: findObstacle returned its
		// ctx with a nil res. Re-resolve the refusal here.
		if ctx != nil && ctx.Obstacle != nil {
			if _, refusal := s.usableCourse(event.Player, ctx.Obstacle, ctx); refusal != "" {
				sendMessage(event.Player, refusal, msgPlain, 0)
				return true
			}
		}
		if ctx != nil && ctx.Shortcut != nil {
			if _, refusal := s.usableShortcut(event.Player, s.tables.CompiledShortcuts[ctx.Shortcut], ctx); refusal != "" {
				sendMessage(event.Player, refusal, msgPlain, 0)
				return true
			}
		}
		return false
	}
	clickType, ok := interactionClickType(res.option, event.Definition)
	if !ok || clickType != event.ClickType {
		return false
	}
	if s.isBusy(event.Player) {
		return true
	}
	s.attemptObstacle(event.Player, ctx, res, event.ObjectID, event.Location)
	return true
}

// operateNpcObstacle handles the Werewolf stick hand-in
// (Agility.plugin.js operateNpcObstacle): the requirement and
// precondition, then XP, end message and the lap, as for an
// object.
func (s *shared) operateNpcObstacle(event *plugins.NpcInteractionEvent) bool {
	if s == nil || event == nil || event.Player == nil {
		return false
	}
	if s.tables == nil {
		return false
	}
	entries := s.tables.ByNPC[event.DefinitionName]
	if len(entries) == 0 {
		entries = s.tables.ByNPC["Agility Trainer"]
	}
	if len(entries) == 0 {
		return false
	}
	entry := entries[0]
	if s.isBusy(event.Player) {
		return true
	}
	ctx := &stepContext{Player: event.Player, Obstacle: entry, Course: entryCourse(entry)}
	res, refusal := s.usableCourse(event.Player, entry, ctx)
	if res == nil {
		if refusal != "" {
			sendMessage(event.Player, refusal, msgPlain, 0)
		}
		return true
	}
	if blocked := res.precondition(ctx); blocked != "" {
		sendMessage(event.Player, blocked, msgPlain, 0)
		return true
	}
	s.finishObstacle(event.Player, res, true, true, false)
	return true
}

// claimLadderObstacle claims a course's own ladder
// (Agility.plugin.js claimLadderObstacle): a ladder that is
// an obstacle is handled here, not by the Ladders plugin.
func (s *shared) claimLadderObstacle(payload any) {
	if s == nil {
		return
	}
	req, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || req == nil || req.Player == nil || req.Object == nil {
		return
	}
	loc := req.Object.Location()
	res, ctx := s.findObstacle(req.Object, req.ObjectID, loc, req.Player)
	if res == nil && ctx == nil {
		return
	}
	req.Handled = true
	if s.isBusy(req.Player) {
		return
	}
	if res == nil {
		// Unusable continuing entry: its refusal.
		if ctx != nil && ctx.Obstacle != nil {
			if _, refusal := s.usableCourse(req.Player, ctx.Obstacle, ctx); refusal != "" {
				sendMessage(req.Player, refusal, msgPlain, 0)
			}
		}
		return
	}
	s.attemptObstacle(req.Player, ctx, res, req.ObjectID, loc)
}

// stepOntoTile plays a tile obstacle once each time a player
// steps onto one of its tiles (Agility.plugin.js stepOntoTile):
// not while they stand there, nor when an obstacle puts them
// there (the busy check covers runs that land the player on a
// tile).
func (s *shared) stepOntoTile(player *game.Player) {
	if s == nil || player == nil {
		return
	}
	loc := player.Location()
	if s.lastTile[player] == loc {
		return
	}
	s.lastTile[player] = loc
	entry := s.findTileObstacle(loc)
	if entry == nil || s.isBusy(player) {
		return
	}
	ctx := &stepContext{Player: player, Obstacle: entry, Course: entryCourse(entry)}
	res, refusal := s.usableCourse(player, entry, ctx)
	if res == nil {
		if refusal != "" {
			sendMessage(player, refusal, msgPlain, 0)
		}
		return
	}
	s.attemptObstacle(player, ctx, res, -1, loc)
}

// blockTeleportMidObstacle denies teleports mid-obstacle
// (Agility.plugin.js blockTeleportMidObstacle).
func (s *shared) blockTeleportMidObstacle(event *plugins.CanTeleportEvent) {
	if s == nil || event == nil || event.Player == nil {
		return
	}
	if s.isBusy(event.Player) {
		deny := false
		event.Allow = &deny
	}
}

// pauseEnergyRecoveryMidObstacle returns 0 run-energy restore
// units while an Agility obstacle is being crossed
// (Agility.plugin.js pauseEnergyRecoveryMidObstacle).
func (s *shared) pauseEnergyRecoveryMidObstacle(player *game.Player, units float64) float64 {
	if s == nil || player == nil {
		return units
	}
	if s.isCrossingAgilityObstacle(player, s.cycle()) {
		return 0
	}
	return units
}

// finishObstacleOnLogout fast-forwards an in-progress obstacle
// on logout (Agility.plugin.js finishObstacleOnLogout): the
// logout-completions guard keeps the Yanille check from
// firing for a logout-finished run.
func (s *shared) finishObstacleOnLogout(event *plugins.PlayerLogoutEvent) {
	if s == nil || event == nil || event.Player == nil {
		return
	}
	s.logoutCompletions[event.Player] = true
	s.completeNow(event.Player)
	delete(s.logoutCompletions, event.Player)
}

// toggleLapCounter is Grace's Toggle Counter
// (Agility.plugin.js toggleLapCounter): the lap-count message
// off or back on, said with her chathead (expression 569).
func (s *shared) toggleLapCounter(event *plugins.NpcInteractionEvent) bool {
	if s == nil || event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	off := !attrBoolValue(player, attrLapCounterOff)
	player.SetAttribute(attrLapCounterOff, off)
	var text string
	if off {
		text = "I've disabled your lap counter messages, if you want to turn it back on, so you can see your total laps after you finish one, speak to me again."
	} else {
		text = "I've turned on your lap counter, you'll get a message when you complete a lap on a course. To help you keep track."
	}
	graceID := event.NpcID
	if graceID == 0 && s.tables != nil {
		graceID = s.tables.GraceNPC
	}
	dialogue := game.NewNpcDialogue(0, graceID, text)
	dialogue.WithSpeakerName("Grace")
	// TS passes the raw chathead animation id 569
	// (Agility.plugin.js toggleLapCounter); the Go named
	// expressions start at 588, so the id is passed raw.
	dialogue.WithExpression(game.DialogueExpression(569))
	player.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(dialogue))
	return true
}
