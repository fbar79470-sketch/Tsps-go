package slayer

// Slayer (Phase 54): the Slayer entry plugin in full (Slayer.plugin.js,
// 18 units, 3,604 lines, members: true).
//
// Shape follows Prayer/Firemaking: a shared struct, package-level
// Set* seam installers, a plugins.Plugin value registered in
// init(), errors logged never fatal.
//
// XP is WHOLE XP (Phase 53 correction): Slayer XP is the monster's
// hitpoints, a superior's is hitpoints x 10, and every fractional
// boost (Mortimer's XP modifier, the Morytania diary tower boost)
// TRUNCATES to whole XP (the Prayer bury.go +1e-6 epsilon is
// applied before truncating). Go has no tenths store; TS does.
// That truncation is a gap-37 residual, not a rounding choice.
//
// Load order (recorded, because Tasks relies on it): the plugin
// hub registers content packages in blank-import order, and
// npcdrops registers its OnNpcDeath handler before slayer's.
// The drops roll (tertiary chance, npc-drops:add) therefore
// runs BEFORE Slayer's npcKilled handler, while the current
// task is still live — which is what lets killBoost compute
// from the live task instead of a TS killModifiers WeakMap
// (not ported). If a future reordering clears the task first,
// the modifier would be lost; see tasks.go killBoost.
//
// Deviations recorded here (full list in the final report):
//   - The Slayer cape perk (skillcape:has-perk) has NO handlers
//     in Go (SkillCapes is not ported), so hasSlayerCape is
//     always false: the cape combat-bypass and the 10% task
//     repeat never fire until SkillCapes is ported.
//   - The tertiary-chance clue rule carries a multiplier in TS
//     (Tasks.clueChance); Go's TertiaryChanceRule has no
//     multiplier field. The clue boost is applied by computing
//     the boosted rate from the table rate is impossible at
//     emit time (the rate is not known), so the rule is emitted
//     with OutOf 0 (no replacement) and the Mortimer clue
//     modifier is NOT applied to clue scrolls. See tasks.go.
//   - Assignment is registered per master name with the
//     "Assignment" option; masters whose definition drops the
//     label (TS: "forms whose definition drops the label still
//     work") are not covered by that registration.
//   - Masters dialogue playSteps only plays when the transcript
//     catalogue has the master variant; Select is only called
//     when resolved.StepsPresent (transcript_steps.go).
//   - onCombatHitDamage fires at hit-roll time only; StatusDamage
//     hits never fire it, so kurask/turoth immunity (wired
//     through it in equipment.go) does not apply to StatusDamage
//     (no production caller today).
//   - The taskLevel scan's Slayer levels come from the
//     definition Store, not the cache, so they are computed
//     lazily on first use through the SetNpcSlayerLevel seam;
//     without the seam every monster reads 1.

import (
	"log"
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// pluginName is the plugin id (Slayer.plugin.js: name).
	pluginName = "slayer"
	// rewardsInterface is the Slayer Rewards interface group.
	rewardsInterface = 426
	// taskChoiceInterface is the Mortimer choice interface group.
	taskChoiceInterface = 236
	// taskListInterface is the task list interface group.
	taskListInterface = 924
	// slayerPointsCap is the points cap (17 bits, State.Slayer.js).
	slayerPointsCap = 131071
	// questPointsVarp is the quest points varp (Rewards.Slayer.js:
	// QP_VARP, a literal 101 in TS).
	questPointsVarp = 101
	// lumbridgeEliteVarbit is the Lumbridge & Draynor elite diary
	// varbit (Rewards.Slayer.js: LUMBRIDGE_ELITE_VARBIT, a
	// literal 4538 in TS).
	lumbridgeEliteVarbit = 4538
	// wildernessSlayerCave bounds for Larran's key boost
	// (Keys.Slayer.js: WILDERNESS_SLAYER_CAVE).
	wildernessCaveMinX, wildernessCaveMaxX = 3328, 3455
	wildernessCaveMinY, wildernessCaveMaxY = 10048, 10175
)

// Custom-event payloads. Names are the TS event names; payloads
// follow the fletching SlayerUnlockRequest / QuestStateRequest
// precedent (a plain struct per event, answered in place).

// SlayerTaskEvent is the payload for slayer:on-task,
// slayer:target-eligible and slayer:always-on-task.
// HasNpcID marks an id-query (a form the NPC isn't in yet);
// without it the live NPC is the subject.
type SlayerTaskEvent struct {
	Player   *game.Player
	NPC      *game.NPC
	NpcID    int
	HasNpcID bool
	Name     string
	Location game.Location
	OnTask   bool
	Eligible bool
}

// SlayerCurrentTaskEvent is the payload for slayer:current-task.
// HasTask marks a live task; Current is the task row, Count
// the remaining kills, Area the Konar area text ("" when
// none), MasterID the master, Points the Slayer points.
type SlayerCurrentTaskEvent struct {
	Player   *game.Player
	Current  Task
	HasTask  bool
	Count    int
	MasterID int
	Area     string
	Points   int
}

// SlayerUnlockEvent is the payload for slayer:has-unlock and
// slayer:unlocked (fletching's SlayerUnlockRequest shape).
// Bit is the unlock bit (slayer:unlocked only).
type SlayerUnlockEvent struct {
	Player   *game.Player
	Name     string
	Bit      int
	Unlocked bool
}

// SlayerGrantPointsEvent is the payload for slayer:grant-points.
type SlayerGrantPointsEvent struct {
	Player *game.Player
	Points int
}

// SlayerCancelTaskEvent is the payload for slayer:cancel-task.
type SlayerCancelTaskEvent struct {
	Player    *game.Player
	Quiet     bool
	Cancelled bool
}

// SlayerOpenRewardsEvent is the payload for slayer:open-rewards.
// Master is the master id in focus.
type SlayerOpenRewardsEvent struct {
	Player   *game.Player
	MasterID int
}

// SlayerCheckEvent is the payload for slayer:check.
type SlayerCheckEvent struct {
	Player  *game.Player
	Handled bool
}

// SlayerTaskOfferEvent is the payload for slayer:task-offer
// (Offer.Slayer.js): content may offer a choice of tasks in
// place of a master's assignment (a league relic). An answer
// sets Choices (how many tasks), Amount (the kill-count
// range the player types) and, with Boss, one of the choices
// is a boss task where the master could assign one;
// BossAllowed, when set, filters the boss tasks (the relic:
// in an unlocked area). Wilderness marks Krystilia, whose
// kills count only in the Wilderness. No Go producer exists
// yet; unanswered stays no offer.
type SlayerTaskOfferEvent struct {
	Player      *game.Player
	MasterID    int
	Wilderness  bool
	Choices     int
	Amount      *OfferAmount
	Boss        bool
	BossAllowed func(*TaskRow) bool
}

// OfferAmount is the kill-count range of a task offer.
type OfferAmount struct {
	Min int
	Max int
}

// SlayerTaskAssignedEvent is the payload for slayer:task-assigned.
type SlayerTaskAssignedEvent struct {
	Player *game.Player
	Task   Task
	// Master is the assigning master's id (the diary's Chaeldar
	// check reads it; Phase 75).
	Master int
}

// SlayerTaskKillEvent is the payload for slayer:task-kill
// (Tasks.Slayer.js: slayer:task-kill; XP is the task XP of the
// kill — Superiors multiplies it by 10 for superiors).
type SlayerTaskKillEvent struct {
	Player  *game.Player
	NPC     *game.NPC
	XP      int
	TaskXP  int
	OffTask bool
}

// SlayerTaskCompletedEvent is the payload for
// slayer:task-completed.
type SlayerTaskCompletedEvent struct {
	Player *game.Player
	Task   Task
}

// SlayerTaskAreaMatchEvent is the payload for
// slayer:task-area-match.
type SlayerTaskAreaMatchEvent struct {
	Player   *game.Player
	NPC      *game.NPC
	Area     *AreaRow
	Location game.Location
	Allowed  bool
}

// SlayerSuperiorSpawnEvent is the payload for
// slayer:superior-spawn.
type SlayerSuperiorSpawnEvent struct {
	Player   *game.Player
	NPC      *game.NPC
	Unlocked bool
	Chance   int
}

// SlayerSuperiorSpawnedEvent is the payload for
// slayer:superior-spawned / slayer:superior-killed.
// Superior is the spawned superior (spawned only); NPC is
// the normal monster killed (killed only, where it died).
type SlayerSuperiorSpawnedEvent struct {
	Player   *game.Player
	NPC      *game.NPC
	Superior *game.NPC
}

// SlayerSuperiorAgainEvent is the payload for
// slayer:superior-again.
type SlayerSuperiorAgainEvent struct {
	Player *game.Player
	NPC    *game.NPC
	Chance int
}

// SlayerSuperiorRewardsEvent is the payload for
// slayer:superior-rewards.
type SlayerSuperiorRewardsEvent struct {
	Player      *game.Player
	NPC         *game.NPC
	NormalID    int
	Drops       []any
	UniqueBoost int
	ExtraRolls  int
}

// SlayerIsSuperiorEvent is the payload for slayer:is-superior.
type SlayerIsSuperiorEvent struct {
	NPC      *game.NPC
	Superior bool
}

// SlayerHelmetEvent is the payload for slayer:helmet.
// Worn is "imbued" or "plain" when content gives the player
// a Slayer helmet's effects without one (a league relic);
// "" otherwise.
type SlayerHelmetEvent struct {
	Player *game.Player
	Worn   string
}

// SlayerBraceletEvent is the payload for slayer:bracelet.
// Chance is the proc probability (0.25 by default); a
// producer may raise or lower it, and ConsumeCharge whether
// the proc spends a charge.
type SlayerBraceletEvent struct {
	Player        *game.Player
	NPC           *game.NPC
	Bracelet      string
	Chance        float64
	ConsumeCharge bool
}

// SlayerRemoteTaskEvent is the payload for slayer:remote-task.
type SlayerRemoteTaskEvent struct {
	Player  *game.Player
	Allowed bool
}

// SlayerRewardCostEvent is the payload for slayer:reward-cost.
// Bit is the unlock bit (kind "unlock"), ItemID the bought
// item (kind "buy"); both 0 otherwise.
type SlayerRewardCostEvent struct {
	Player *game.Player
	Kind   string
	Cost   int
	Bit    int
	ItemID int
}

// SlayerTaskRewardEvent is the payload for slayer:task-reward.
// Multiplier is a float (a league fragment's +10% is 1.1);
// FreeTasks is the tasks before points start (freeTasks).
type SlayerTaskRewardEvent struct {
	Player     *game.Player
	Master     string
	FreeTasks  int
	Multiplier float64
}

// SlayerTaskChosenEvent is the payload for slayer:task-chosen
// (Choice.pick): the Mortimer task just picked, its master
// and the NPC the player talked to.
type SlayerTaskChosenEvent struct {
	Player   *game.Player
	Task     Task
	MasterID int
	NPCID    int
}

// SlayerLeaveTaskAreaEvent is the payload for
// slayer:leave-task-area: the player left a place where
// NpcID is fought for good (Message names the place, e.g.
// "the fight cave"); the task is cleared without resetting
// the streak. Emitted only by content; no Go emitter exists
// yet — see gap 37.
type SlayerLeaveTaskAreaEvent struct {
	Player  *game.Player
	NpcID   int
	Message string
}

// shared is the package state, following Prayer/Firemaking.
type shared struct {
	api        *plugins.Api
	emit       func(name string, payload any)
	tables     *Tables
	members    bool
	wilderness *game.Wilderness
	rand       func() float64
	// spawnedFrom tracks which normal NPC id each spawned
	// superior came from (Superiors.Slayer.js:
	// spawnedFrom WeakMap). Entries are deleted when the
	// superior dies (npcKilled), so only live superiors
	// are tracked.
	spawnedFrom map[*game.NPC]int
	// onTaskKills tracks superiors killed while on task
	// (Superiors.Slayer.js: onTaskKills WeakMap). Same
	// lifetime as spawnedFrom.
	onTaskKills map[*game.NPC]bool
	// superiorCache is the memoized superior id resolution
	// (Superiors.Slayer.js: resolve).
	superiorCache *superiorResolve
	// objNames is the lazily loaded cache obj-names map
	// (superiors.go objNameByID).
	objNames map[int]string
	// taskChoiceRoll is the per-player Mortimer choice roll
	// held in the player's attributes (Choice.Slayer.js
	// persisted it in varbits); kept here only as the
	// attribute key, not as state.
}

// newShared builds a fresh shared with defaults.
func newShared(api *plugins.Api) *shared {
	s := &shared{
		api:         api,
		members:     true,
		spawnedFrom: make(map[*game.NPC]int),
		onTaskKills: make(map[*game.NPC]bool),
	}
	if api != nil {
		s.emit = func(name string, payload any) { api.EmitCustomEvent(name, payload) }
	}
	return s
}

// float returns a uniform [0,1) draw (rand/v2 by default,
// injectable for tests).
func (s *shared) float() float64 {
	if s.rand != nil {
		return s.rand()
	}
	return rand.Float64()
}

// rollChance is a 1-in-n roll (TS: Math.random() < 1 / n).
func (s *shared) rollChance(n int) bool {
	if n <= 0 {
		return false
	}
	return s.float() < 1/float64(n)
}

// Tables returns the loaded tables (nil before SetTables).
func (s *shared) Tables() *Tables { return s.tables }

// SetTables installs the loaded tables (called by
// installSlayerTables; the Firemaking SetTables precedent).
func (s *shared) SetTables(t *Tables) { s.tables = t }

// SetMembersWorld records whether this is a members world
// (Prayer/Firemaking precedent).
func (s *shared) SetMembersWorld(members bool) { s.members = members }

// SetWilderness installs the Wilderness checker (the fishing
// SetWilderness precedent).
func (s *shared) SetWilderness(w *game.Wilderness) { s.wilderness = w }

// inWilderness reports whether a location is in the Wilderness.
func (s *shared) inWilderness(loc game.Location) bool {
	if s.wilderness == nil {
		return false
	}
	return s.wilderness.IsInLocation(loc)
}

// membersWorld reports whether the world is members-only.
// With no seam installed the default is members (the
// plugin's members: true), matching Firemaking's fallback.
func (s *shared) membersWorld() bool { return s.members }

// plugin is the package singleton, initialized at package
// load so the Set* installers work before hub Load
// (installSlayerTables runs before Load, as Firemaking's
// wiring comment explains).
var plugin = newShared(nil)

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Slayer plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Slayer",
		Description: "Slayer tasks, masters, rewards, superiors and the Slayer equipment rules, with events other plugins use to check tasks, unlocks and points.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register()
		},
	}
}

// SetTables installs the loaded tables on the package plugin
// (the Firemaking SetTables precedent; cmd/server calls it
// from installSlayerTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.SetTables(t)
	}
}

// SetWilderness installs the Wilderness checker on the package
// plugin (the fishing SetWilderness precedent).
func SetWilderness(w *game.Wilderness) {
	if plugin != nil {
		plugin.SetWilderness(w)
	}
}

// SetMembersWorld installs the members-world flag on the
// package plugin (the Firemaking SetMembersWorld precedent).
func SetMembersWorld(members bool) { plugin.SetMembersWorld(members) }

// register wires every handler (the 18 units, in upstream
// order: Data, State, Tasks, Choice, Offer, Masters, Combat,
// Checks, Rewards, Equipment, CaveHorror, Bracelets,
// Finishers, Superiors, Keys, MorytaniaDiary, Dev).
func (s *shared) register() {
	s.registerState()
	s.registerTasks()
	s.registerChoice()
	s.registerOffer()
	s.registerMasters()
	s.registerCombat()
	s.registerChecks()
	s.registerRewards()
	s.registerEquipment()
	s.registerCaveHorror()
	s.registerBracelets()
	s.registerFinishers()
	s.registerSuperiors()
	s.registerKeys()
	s.registerDiary()
	s.registerDev()
}

// --- varp / varbit access ------------------------------------
// (the Fletching shared.go varp/varbit seam: the session's
// GetVarbit/SendVarbit/GetVarp/SendVarp, no-op without one).

type varpReader interface{ GetVarp(id int) int }
type varpSender interface{ SendVarp(id, value int) }
type varbitReader interface{ GetVarbit(id int) int }
type varbitSender interface{ SendVarbit(id, value int) }

func (s *shared) getVarp(p *game.Player, id int) int {
	if p == nil || p.Session == nil || id < 0 {
		return 0
	}
	if r, ok := p.Session.(varpReader); ok {
		return r.GetVarp(id)
	}
	return 0
}

func (s *shared) setVarp(p *game.Player, id, value int) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varpSender); ok {
		w.SendVarp(id, value)
	}
}

func (s *shared) getVarbit(p *game.Player, id int) int {
	if p == nil || p.Session == nil {
		return 0
	}
	if r, ok := p.Session.(varbitReader); ok {
		return r.GetVarbit(id)
	}
	return 0
}

func (s *shared) setVarbit(p *game.Player, id, value int) {
	if p == nil || p.Session == nil {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

// varp returns a named varp's value (0 when unresolvable).
func (s *shared) varp(p *game.Player, name string) int {
	if s.tables == nil {
		return 0
	}
	id, ok := s.tables.VarpID(name)
	if !ok {
		return 0
	}
	return s.getVarp(p, id)
}

// setVarpNamed sends a named varp and snapshots state.
func (s *shared) setVarpNamed(p *game.Player, name string, value int) {
	if s.tables == nil {
		return
	}
	id, ok := s.tables.VarpID(name)
	if !ok {
		return
	}
	s.setVarp(p, id, value)
	s.save(p)
}

// varbit returns a named varbit's value (0 when unresolvable).
func (s *shared) varbit(p *game.Player, name string) int {
	if s.tables == nil {
		return 0
	}
	id, ok := s.tables.VarbitID(name)
	if !ok {
		return 0
	}
	return s.getVarbit(p, id)
}

// setVarbitNamed sends a named varbit and snapshots state.
func (s *shared) setVarbitNamed(p *game.Player, name string, value int) {
	if s.tables == nil {
		return
	}
	id, ok := s.tables.VarbitID(name)
	if !ok {
		return
	}
	s.setVarbit(p, id, value)
	s.save(p)
}

// varpID returns a resolved varp id, or -1.
func (s *shared) varpID(name string) int {
	if s.tables == nil {
		return -1
	}
	id, ok := s.tables.VarpID(name)
	if !ok {
		return -1
	}
	return id
}

// varbitID returns a resolved varbit id, or -1.
func (s *shared) varbitID(name string) int {
	if s.tables == nil {
		return -1
	}
	id, ok := s.tables.VarbitID(name)
	if !ok {
		return -1
	}
	return id
}

// --- player helpers ------------------------------------------

// message sends a game message (player.SendMessage).
func (s *shared) message(p *game.Player, text string) {
	if p == nil {
		return
	}
	p.SendMessage(text)
}

// skillLevel returns the player's current level in a skill.
func skillLevel(p *game.Player, skill int) int {
	if p == nil {
		return 1
	}
	return p.Skills().CurrentLevel(skill)
}

// maxSkillLevel returns the player's max level in a skill.
func maxSkillLevel(p *game.Player, skill int) int {
	if p == nil {
		return 1
	}
	return p.Skills().MaxLevel(skill)
}

// combatLevel returns the player's combat level (or 3).
func combatLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 3
	}
	return p.Skills().CombatLevel()
}

// addXP grants whole XP to a skill (TS stores tenths; Go
// truncates — see the package header).
func (s *shared) addXP(p *game.Player, skill, xp int) {
	if p == nil || xp <= 0 {
		return
	}
	p.Skills().AddExperiences(skill, xp)
}

// addXPFloat grants whole XP from a fractional amount,
// truncating toward zero with the Firemaking +1e-6 epsilon
// (the Prayer bury.go precedent).
func (s *shared) addXPFloat(p *game.Player, skill int, xp float64) {
	s.addXP(p, skill, int(xp+1e-6))
}

// hasItem reports whether the player carries an item id
// (inventory or equipment, as TS hasItem checks both).
func hasItem(p *game.Player, id int) bool {
	if p == nil {
		return false
	}
	if p.Inventory() != nil && p.Inventory().Contains(id) {
		return true
	}
	if p.Equipment() != nil {
		for slot := 0; slot < 14; slot++ {
			item := p.Equipment().ItemAt(slot)
			if item.IsValid() && item.ID() == id {
				return true
			}
		}
	}
	return false
}

// wornItem reports whether the player wears an item id.
func wornItem(p *game.Player, id int) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot < 14; slot++ {
		item := p.Equipment().ItemAt(slot)
		if item.IsValid() && item.ID() == id {
			return true
		}
	}
	return false
}

// wornItemName reports whether the player wears an item whose
// name matches (case-insensitive).
func wornItemName(p *game.Player, name string) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot < 14; slot++ {
		item := p.Equipment().ItemAt(slot)
		if item.IsValid() && strings.EqualFold(p.ItemName(item.ID()), name) {
			return true
		}
	}
	return false
}

// wornItemNames reports whether the player wears any item
// whose name is in the list.
func wornItemNames(p *game.Player, names []string) bool {
	for _, name := range names {
		if wornItemName(p, name) {
			return true
		}
	}
	return false
}

// npcName returns a live NPC's display name: its definition
// name first (the *definition.NpcDefinition surface), else
// the cache name by id, else "".
func (s *shared) npcName(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if def := npc.Definition(); def != nil {
		if named, ok := def.(interface{ Name() string }); ok {
			if name := named.Name(); name != "" {
				return name
			}
		}
	}
	if s.tables != nil {
		return s.tables.NPCName(npc.ContentID())
	}
	return ""
}

// npcSlayerLevel returns a live NPC's Slayer level: its
// definition's SlayerLevel when present and positive, else
// the seam/table lookup (Data.Slayer.js: slayerLevel). A
// definition level of 0 means "unknown", not "level 0": it
// falls through so the transcribed table can answer.
func (s *shared) npcSlayerLevel(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	if def := npc.Definition(); def != nil {
		if level, ok := npcDefinitionSlayerLevel(def); ok && level > 0 {
			return level
		}
	}
	return npcSlayerLevel(npc.ContentID())
}

// npcHitpoints returns a live NPC's max hitpoints from its
// definition (TS: getCurrentDefinition().getHitpoints()).
func (s *shared) npcHitpoints(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	if def := npc.Definition(); def != nil {
		if hp, ok := def.(interface{ Hitpoints() int }); ok {
			return hp.Hitpoints()
		}
	}
	return 0
}

// npcCombatLevel returns a live NPC's combat level from its
// definition.
func (s *shared) npcCombatLevel(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	if def := npc.Definition(); def != nil {
		if level, ok := def.(interface{ CombatLevel() int }); ok {
			return level.CombatLevel()
		}
	}
	return 0
}

// attr returns a player's attribute, or nil.
func attr(p *game.Player, key string) any {
	if p == nil {
		return nil
	}
	return p.GetAttribute(key)
}

// attrString returns a player's string attribute, or "".
func attrString(p *game.Player, key string) string {
	if s, ok := attr(p, key).(string); ok {
		return s
	}
	return ""
}

// attrInt returns a player's integer attribute. A loaded
// value is float64 (the save JSON decoded to `any`); an
// in-memory value is int. Both are accepted, so persistent
// integer attributes (task XP, the previous task, the
// bracelet charges) survive a relogin instead of reading 0.
func attrInt(p *game.Player, key string) (int, bool) {
	switch v := attr(p, key).(type) {
	case int:
		return v, true
	case float64:
		if v == float64(int(v)) {
			return int(v), true
		}
	}
	return 0, false
}

// setAttr sets a player's attribute.
func setAttr(p *game.Player, key string, value any) {
	if p == nil {
		return
	}
	p.SetAttribute(key, value)
}

// delAttr clears a player's attribute (SetAttribute with
// nil deletes the key — attributes.go).
func delAttr(p *game.Player, key string) {
	if p == nil {
		return
	}
	p.SetAttribute(key, nil)
}

// ask emits a custom event with a request payload and returns
// the request (answered in place by handlers, per the hub
// convention; no handlers means the zero value — fail-closed).
func (s *shared) ask(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// openRewards asks for the Rewards interface to open
// (Rewards.Slayer.js: openRewards via slayer:open-rewards).
func (s *shared) openRewards(p *game.Player, masterID int) {
	s.ask("slayer:open-rewards", &SlayerOpenRewardsEvent{Player: p, MasterID: masterID})
}

// errLog logs a non-fatal error with the Slayer prefix.
func errLog(format string, args ...any) {
	log.Printf("slayer: "+format, args...)
}
