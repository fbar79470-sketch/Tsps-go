package runecrafting

import (
	"math"
	"math/rand"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/fletching"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Runecrafting (Runecrafting.plugin.js, 1,165 lines): altars,
// essence, runes, pouches, talismans/tiaras, the Ourania
// altar, the essence mine, the Abyss and the Dark Altar —
// the Runecrafting entry plugin in full, with Pouches,
// Combination and Raiments attached.
//
// The port follows the TS file's structure: one handler per
// TS function, the same messages, the same gates. Where the
// engine cannot do what TS does, the handler fails closed
// and the gap is recorded in PORT_STATUS.md (gap 42).

// spamChatType is the filterable spam chat channel (105), the
// agility precedent (seams.go:30).
const spamChatType = 105

// Attribute keys (Runecrafting.plugin.js:87-112,
// Pouches.Runecrafting.js:31, Combination.Runecrafting.js:19).
const (
	travelAttribute        = "runecrafting:travel"
	essenceMineReturnAttr  = "runecrafting:essence-mine-return"
	essenceMineLeavingAttr = "runecrafting:essence-mine-leaving"
	runeMysteriesStageAttr = "quest.rune_mysteries.stage"
)

// The Rune Mysteries complete stage
// (Runecrafting.plugin.js:47-48).
const runeMysteriesCompleteStage = 6

// The Rune Mysteries stage varp (RuneMysteries.Quest.js:49):
// the quest re-sends its varp on login, and Aubury's
// multiloc resolves to the Teleport variant at stage 6.
const runeMysteriesVarp = 63

// Quest keys the plugin answers from its own state
// (Runecrafting.plugin.js:52-53, 59-60, 65).
const (
	enterTheAbyssKey       = "enter_the_abyss"
	mourningsEndPartIIKey  = "mournings_end_part_ii"
	mourningsEndAltarStage = 6
	sinsOfTheFatherKey     = "sins_of_the_father"
)

// Locations (Runecrafting.plugin.js:163-172).
var (
	runeEssenceMine          = game.Location{X: 2913, Y: 4832, Z: 0}
	abyssInnerRing           = game.Location{X: 3040, Y: 4839, Z: 0}
	abyssOuterRingLanding    = game.Location{X: 3063, Y: 4824, Z: 0}
	essenceMineDefaultReturn = [3]int{3252, 3400, 0}
)

// Timings and visuals (Runecrafting.plugin.js:87-112).
const (
	exitPortalSound         = 200
	craftRunesGraphic       = 186
	craftRunesGraphicHeight = 92
	craftRunesAnimation     = 791
	holdTalismanAnimation   = 827
	holdTalismanTicks       = 2
	essenceTeleportTicks    = 4
	essencePortalProjectile = 109
	essencePortalImpact     = 110
	curseCasting            = 108
	curseSoundCast          = 127
	curseSoundImpact        = 126
	essenceTeleportLine     = "Senventior Disthine Molenko!"
	abyssSkullSeconds       = 10 * 60
	abyssObstacleXP         = 25
	ouraniaXPScale          = 1.7
	daeyaltXPScale          = 1.5
)

// Messages (Runecrafting.plugin.js:52-67, 76-84).
const (
	abyssLockedMessage     = "You need to complete Enter the Abyss before you can enter the Abyss."
	bloodRiftLockedMessage = "You need to complete Sins of the Father before you can use this rift."
	bloodRiftKourendText   = "The rift cannot find the true Blood Altar. However, if you bring a<br>sample of the Dark Altar's power to the rift, the Dark Altar can<br>redirect the rift to the place in Arceuus where it focuses the Blood<br>Altar's energy."
	ouraniaCraftMessage    = "You bind the temple's power into runes."
	ouraniaDiaryMessage    = "Your medium level knowledge of the local area allows you to bind additional runes."
	ouraniaNoEssence       = "You do not have any pure or daeyalt essences to bind."
)

// shared is the package singleton, initialized at package
// load so the Set* installers work before hub Load (the
// farming precedent).
type shared struct {
	tables  *Tables
	api     *plugins.Api
	emit    func(string, any)
	members bool
	tasks   *game.TaskManager
	cycleFn func() int64
	rand    *rand.Rand
}

var plugin = &shared{rand: rand.New(rand.NewSource(1))}

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Runecrafting plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Runecrafting",
		Description: "Runecrafting: entering altars with talismans or tiaras, crafting runes, binding tiaras, the Blood Altar and Dark Altar and exit portals.",
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register()
		},
	}
}

// SetTables installs the loaded tables on the package plugin
// (the Firemaking SetTables precedent; cmd/server calls it
// from installRunecraftingTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.tables = t
	}
}

// SetMembersWorld installs the members-world flag on the
// package plugin (the Firemaking SetMembersWorld precedent).
func SetMembersWorld(members bool) { plugin.members = members }

// SetWorldSeams installs the world seams on the package
// plugin (the farming SetWorldSeams precedent). All may be
// nil: the handlers degrade.
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64) {
	if plugin == nil {
		return
	}
	plugin.tasks = tasks
	plugin.cycleFn = cycle
}

// SetRand installs the random source (tests only; production
// uses the package source).
func SetRand(r *rand.Rand) {
	if plugin != nil && r != nil {
		plugin.rand = r
	}
}

// taskManager returns the TaskManager to schedule on: the
// hub's first (the herblore precedent), else the installed
// fallback. Nil schedules nothing.
func (s *shared) taskManager() *game.TaskManager {
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return s.tasks
}

// cycle returns the current process cycle: the hub core's
// first, else the installed fallback, else 0.
func (s *shared) cycle() int64 {
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	return 0
}

// emitEvent emits a custom event when the api is present.
func (s *shared) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// tablesOrNil returns the loaded tables, or nil.
func (s *shared) tablesOrNil() *Tables {
	if s == nil {
		return nil
	}
	return s.tables
}

// ---------------------------------------------------------------------------
// Session sender helpers (the farming precedent)
// ---------------------------------------------------------------------------

type varpSender interface{ SendVarp(id, value int) }
type varbitSender interface{ SendVarbit(id, value int) }
type varbitGetter interface {
	GetVarbit(id int) int
	GetVarp(id int) int
}

func sendVarbit(p *game.Player, id, value int) {
	if p == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

func getVarbit(p *game.Player, id int) int {
	if p == nil || id < 0 {
		return 0
	}
	if w, ok := p.Session.(varbitGetter); ok {
		return w.GetVarbit(id)
	}
	return 0
}

func sendVarp(p *game.Player, id, value int) {
	if p == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varpSender); ok {
		w.SendVarp(id, value)
	}
}

func sendSound(p *game.Player, sound game.Sound) {
	if p == nil {
		return
	}
	game.SendSound(p, sound)
}

// containsInt reports whether xs holds v.
func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// spam sends a spam-typed chat line.
func spam(p *game.Player, text string) {
	if p == nil || text == "" {
		return
	}
	p.SendTypedMessage(spamChatType, text, "")
}

// mesbox opens a one-line statement dialogue.
func mesbox(p *game.Player, text string) {
	if p == nil || text == "" {
		return
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// attrNumber reads a numeric attribute tolerantly: the
// persist layer decodes JSON numbers as float64, and tests
// may set ints.
func attrNumber(p *game.Player, key string) (float64, bool) {
	if p == nil {
		return 0, false
	}
	switch v := p.GetAttribute(key).(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

// attrInts reads a [3]int-style attribute (the essence-mine
// return tile) tolerantly: a []int, a []any of numbers, or
// nothing.
func attrInts(p *game.Player, key string) ([]int, bool) {
	if p == nil {
		return nil, false
	}
	switch v := p.GetAttribute(key).(type) {
	case []int:
		return v, true
	case []any:
		out := make([]int, 0, len(v))
		for _, e := range v {
			switch n := e.(type) {
			case float64:
				out = append(out, int(n))
			case int:
				out = append(out, n)
			case int64:
				out = append(out, int(n))
			default:
				return nil, false
			}
		}
		return out, true
	default:
		return nil, false
	}
}

// ---------------------------------------------------------------------------
// Quests, diaries and stand-ins
// ---------------------------------------------------------------------------

// questCompleteRequest is the "quest:is-complete" payload
// (Runecrafting.plugin.js:330-334): the quest key and
// whether the player has completed it. The quest runtime
// answers registered quests; Runecrafting still answers
// the rune_mysteries key itself (Rune Mysteries is
// unported), from its own stage attribute — every other
// unported key stays unanswered and fails closed. The
// shared shape (internal/game/quests.go).
type questCompleteRequest = game.QuestStateRequest

// questStageRequest is the "quest:get-stage" payload
// (Runecrafting.plugin.js:342-346): the quest key and its
// stage; Answered distinguishes an answer from silence.
type questStageRequest = game.QuestStageRequest

// diaryCompleteRequest is the "diary:is-complete" payload
// (Runecrafting.plugin.js:401-405). Nothing in Go answers
// it; it fails closed.
type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// essenceStandInRequest is the "runecrafting:essence"
// payload (Runecrafting.plugin.js:479-484): what binds in
// place of pure essence (or, with dark, of Kourend's dark
// essence fragments). Nothing in Go answers it; it fails
// closed.
type essenceStandInRequest struct {
	Player *game.Player
	Dark   bool
	Pure   []int
}

// altarRuneRequest is the "runecrafting:altar-rune" payload
// (Runecrafting.plugin.js:611-620).
type altarRuneRequest struct {
	Player   *game.Player
	ObjectID int
	Rune     *altarRuneAnswer
}

// altarRuneAnswer is the "runecrafting:altar-rune" answer.
type altarRuneAnswer struct {
	RuneID  int
	Level   int
	XP      float64
	Amount  int
	PetBase int
}

// hasCompletedRuneMysteries reads the Rune Mysteries stage
// attribute (Runecrafting.plugin.js:326-329).
func (s *shared) hasCompletedRuneMysteries(p *game.Player) bool {
	stage, ok := attrNumber(p, runeMysteriesStageAttr)
	return ok && stage >= runeMysteriesCompleteStage
}

// answerQuestComplete answers "quest:is-complete" for the
// rune_mysteries key only, from the stage attribute.
func (s *shared) answerQuestComplete(payload any) {
	req, ok := payload.(*questCompleteRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if req.Key != "rune_mysteries" {
		return
	}
	req.Answered = true
	req.Complete = s.hasCompletedRuneMysteries(req.Player)
}

// answerQuestStage answers "quest:get-stage" for the
// rune_mysteries key only, from the stage attribute.
func (s *shared) answerQuestStage(payload any) {
	req, ok := payload.(*questStageRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if req.Key != "rune_mysteries" {
		return
	}
	if stage, ok := attrNumber(req.Player, runeMysteriesStageAttr); ok {
		req.Answered = true
		req.Stage = int(stage)
	}
}

// hasCompletedEnterTheAbyss asks the quest system whether
// Enter the Abyss is complete (Runecrafting.plugin.js:332-336).
// Nothing answers it in Go; it fails closed.
func (s *shared) hasCompletedEnterTheAbyss(p *game.Player) bool {
	req := &questCompleteRequest{Player: p, Key: enterTheAbyssKey}
	s.emitEvent("quest:is-complete", req)
	return req.Complete
}

// hasCompletedMourningsEndPartII asks the quest system
// whether Mourning's End Part II is complete
// (Runecrafting.plugin.js:338-342). Fails closed.
func (s *shared) hasCompletedMourningsEndPartII(p *game.Player) bool {
	req := &questCompleteRequest{Player: p, Key: mourningsEndPartIIKey}
	s.emitEvent("quest:is-complete", req)
	return req.Complete
}

// hasReachedMourningsEndPartIIAltarAccess is the Death
// Altar puzzle access check
// (Runecrafting.plugin.js:344-353): in the quest's stage
// window (6+) and carrying a newly made crystal.
func (s *shared) hasReachedMourningsEndPartIIAltarAccess(p *game.Player) bool {
	req := &questStageRequest{Player: p, Key: mourningsEndPartIIKey}
	s.emitEvent("quest:get-stage", req)
	if !req.Answered || req.Stage < mourningsEndAltarStage || s.hasCompletedMourningsEndPartII(p) {
		return false
	}
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	inv := p.Inventory()
	return inv.Contains(t.NewlyMadeCrystal) || inv.Contains(t.NewlyMadeCrystal2)
}

// canEnterDeathAltar gates entering the Death Altar
// (Runecrafting.plugin.js:355-360).
func (s *shared) canEnterDeathAltar(p *game.Player) bool {
	if s.hasCompletedMourningsEndPartII(p) || s.hasReachedMourningsEndPartIIAltarAccess(p) {
		return true
	}
	p.SendMessage("You must solve the Death Altar puzzle during Mourning's End Part II before entering the Death Altar.")
	return false
}

// canUseDeathAltar gates crafting at (or entering) the Death
// Altar (Runecrafting.plugin.js:362-369).
func (s *shared) canUseDeathAltar(p *game.Player, action string) bool {
	if s.hasCompletedMourningsEndPartII(p) {
		return true
	}
	if action == "enter" {
		p.SendMessage("You must complete Mourning's End Part II before you can enter the Death Altar.")
	} else {
		p.SendMessage("You must complete Mourning's End Part II before you can craft death runes.")
	}
	return false
}

// enteredChaosTemple emits the Wilderness Diary task for
// entering the Chaos temple
// (Runecrafting.plugin.js:376-379).
func (s *shared) enteredChaosTemple(p *game.Player) {
	s.emitEvent("diary:task", &fletching.DiaryTaskEvent{Player: p, Diary: "wilderness", Task: "enter-the-chaos-runecrafting-temple"})
}

// ardougneMediumComplete asks whether the medium Ardougne
// Diary is complete (Runecrafting.plugin.js:401-405).
// Nothing answers it in Go; it fails closed.
func (s *shared) ardougneMediumComplete(p *game.Player) bool {
	req := &diaryCompleteRequest{Player: p, Diary: "ardougne", Tier: "medium"}
	s.emitEvent("diary:is-complete", req)
	return req.Complete
}

// standIns returns what binds in place of pure essence (or,
// with dark, of dark essence fragments)
// (Runecrafting.plugin.js:479-484). Nothing answers the
// event in Go; it returns only the ids passed in.
func (s *shared) standIns(p *game.Player, dark bool) []int {
	req := &essenceStandInRequest{Player: p, Dark: dark}
	s.emitEvent("runecrafting:essence", req)
	out := []int{}
	seen := map[int]bool{}
	for _, id := range req.Pure {
		if id >= 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// bindable returns the essence an altar binds: its own, and
// what binds in place of its pure or dark essence
// (Runecrafting.plugin.js:487-493).
func (s *shared) bindable(p *game.Player, row *AltarRow) []int {
	t := s.tablesOrNil()
	if t == nil {
		return row.EssenceIDs
	}
	dark := false
	for _, id := range row.EssenceIDs {
		if id == t.DarkFragments {
			dark = true
		}
	}
	hasPure := false
	for _, id := range row.EssenceIDs {
		if id == t.PureEssence {
			hasPure = true
		}
	}
	if !dark && !hasPure {
		return row.EssenceIDs
	}
	out := append([]int(nil), row.EssenceIDs...)
	for _, id := range s.standIns(p, dark) {
		found := false
		for _, own := range out {
			if own == id {
				found = true
			}
		}
		if !found {
			out = append(out, id)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Travel
// ---------------------------------------------------------------------------

// travel moves the player to destination after ticks,
// running steps[n] on tick n first, held as the core's
// teleports hold them (Runecrafting.plugin.js:838-891):
// movement blocked, untargetable and teleporting until the
// landing. The token is the start cycle, stored as the
// travel attribute (an int64, JSON-safe — the TS token
// object is not persistable in Go, and the attribute is
// never persisted). A death, a logout or a later travel
// cancels it; onRelease runs whenever the hold ends, landed
// or not. land, when given, replaces the move, its
// "teleport:landed" and onLanded.
func (s *shared) travel(p *game.Player, ticks int, destination game.Location, steps map[int]func(), onRelease, onLanded, land func()) {
	if p == nil {
		return
	}
	tm := s.taskManager()
	if tm == nil {
		return
	}
	token := s.cycle()
	from := p.Location()
	p.SetAttribute(travelAttribute, token)
	p.MovementQueue().Reset(true)
	p.MovementQueue().SetBlockMovement(true)
	p.GetCombat().SetUntargetable(true)
	p.SetTeleporting(true)
	tick := 0
	task := game.NewTask(1, func(cycle int64) bool {
		if cur, ok := p.GetAttribute(travelAttribute).(int64); !ok || cur != token || !p.IsRegistered() {
			if onRelease != nil {
				onRelease()
			}
			return true
		}
		if p.IsDying() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			s.releaseTravel(p, token, false)
			if onRelease != nil {
				onRelease()
			}
			return true
		}
		tick++
		if fn, ok := steps[tick]; ok && fn != nil {
			fn()
		}
		if tick < ticks {
			return false
		}
		s.releaseTravel(p, token, true)
		if onRelease != nil {
			onRelease()
		}
		if land != nil {
			land()
			return true
		}
		game.MovePlayerTo(p, destination)
		landed := p.Location()
		if landed.X == destination.X && landed.Y == destination.Y && landed.Z == destination.Z {
			s.emitEvent("teleport:landed", &teleportLandedEvent{Player: p, From: from, To: destination})
			if onLanded != nil {
				onLanded()
			}
		}
		return true
	})
	task.OnStop = func() { s.releaseTravel(p, token, true) }
	tm.Schedule(task)
}

// teleportLandedEvent is the "teleport:landed" payload the
// core's teleports emit (the travel landing, as the core's
// teleports do — Runecrafting.plugin.js:881).
type teleportLandedEvent struct {
	Player *game.Player
	From   game.Location
	To     game.Location
}

// releaseTravel ends a travel's hold, once, and only while
// it is still the player's current one; restore false (a
// death) leaves movement and targeting to the death sequence
// (Runecrafting.plugin.js:894-904).
func (s *shared) releaseTravel(p *game.Player, token int64, restore bool) {
	if p == nil {
		return
	}
	cur, ok := p.GetAttribute(travelAttribute).(int64)
	if !ok || cur != token {
		return
	}
	p.SetAttribute(travelAttribute, nil)
	p.SetTeleporting(false)
	if restore {
		p.MovementQueue().SetBlockMovement(false)
		p.GetCombat().SetUntargetable(false)
	}
}

// cancelTravelOnDeath cancels a travel in progress: the
// respawned player stays where they respawn
// (Runecrafting.plugin.js:907-911).
func (s *shared) cancelTravelOnDeath(ev *plugins.PlayerDeathEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	if token, ok := ev.Player.GetAttribute(travelAttribute).(int64); ok {
		s.releaseTravel(ev.Player, token, false)
	}
}

// afterTicks runs action after ticks, on the task manager
// (Runecrafting.plugin.js:936-946).
func (s *shared) afterTicks(ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil || action == nil {
		return
	}
	tm.Schedule(game.NewTask(ticks, func(cycle int64) bool {
		action()
		return true
	}))
}

// requestTeleport is the lever:teleport equivalent
// (Runecrafting.plugin.js:383-385): the Go Teleport with
// the lever type, as the spell teleports use it.
func (s *shared) requestTeleport(p *game.Player, destination game.Location, onArrival func()) {
	game.Teleport(p, destination, game.TeleportTypeLever, onArrival, nil)
}

// ---------------------------------------------------------------------------
// Crafting at altars
// ---------------------------------------------------------------------------

// handleCraftRunes crafts runes at an altar
// (Runecrafting.plugin.js:496-606): the Ourania altar goes
// to craftOurania, the Death altar is quest-gated, the level
// is gated, daeyalt binds first at 1.5x XP, and the raiments'
// bonus runes come with the first stack, rolled once.
func (s *shared) handleCraftRunes(ev *plugins.ObjectInteractionEvent) bool {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return false
	}
	if ev.ObjectID == ouraniaAltar {
		s.craftOurania(ev.Player)
		ev.Handled = true
		return true
	}
	row, ok := t.Altars[ev.ObjectID]
	if !ok {
		return false
	}
	p := ev.Player
	// Guardians of the Rift is not ported, so its __gotrTrip
	// flag is never set; the Death altar gate always applies
	// (Runecrafting.plugin.js:508).
	if row.RuneID == t.runeByName("Death rune") && !s.canUseDeathAltar(p, "craft") {
		ev.Handled = true
		return true
	}
	return s.craftAtAltar(p, row, ev)
}

// craftAtAltar is the body of handleCraftRunes after the
// Ourania and Death gates (Runecrafting.plugin.js:508-606).
func (s *shared) craftAtAltar(p *game.Player, row *AltarRow, ev *plugins.ObjectInteractionEvent) bool {
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	level := p.Skills().CurrentLevel(game.SkillRunecrafting)
	if level < row.Level {
		p.SendMessage("You need a Runecrafting level of at least " + strconv.Itoa(row.Level) + " to craft this.")
		ev.Handled = true
		return true
	}
	essenceIDs := s.bindable(p, row)
	// Daeyalt binds first, at 1.5 times the XP; pure essence
	// takes a second click. Kourend's dark essence altars
	// never take it. (Runecrafting.plugin.js:523-526: the
	// gate is on the essence set containing PURE essence —
	// daeyalt is never itself in the set.)
	if containsInt(row.EssenceIDs, t.PureEssence) && p.Inventory().Contains(t.DaeyaltEssence) {
		essenceIDs = []int{t.DaeyaltEssence}
	}
	hasEssence := false
	for _, id := range essenceIDs {
		if p.Inventory().Contains(id) {
			hasEssence = true
		}
	}
	if !hasEssence {
		if row.Mesbox {
			mesbox(p, row.Missing)
		} else {
			p.SendMessage(row.Missing)
		}
		ev.Handled = true
		return true
	}
	amountPerEssence := runeMultiplier(level, row)
	inv := p.Inventory()
	preview := game.NewInventory(p)
	preview.SetItems(inv.Items())
	// The raiments' bonus runes (no XP) come with the first
	// stack, rolled once for the whole craft.
	totalEssence := 0
	for _, id := range essenceIDs {
		totalEssence += preview.GetAmount(id)
	}
	bonus := s.bonusRunes(p, totalEssence*amountPerEssence)
	bonusRunes := bonus
	type planEntry struct {
		essenceID int
		count     int
		output    game.Item
	}
	plan := []planEntry{}
	for _, essenceID := range essenceIDs {
		count := preview.GetAmount(essenceID)
		if count <= 0 {
			continue
		}
		preview.Deleted(essenceID, count, false)
		output := game.NewItem(row.RuneID, count*amountPerEssence+bonus)
		bonus = 0
		if preview.GetAddableAmount(output) < output.Amount() {
			inv.Full()
			ev.Handled = true
			return true
		}
		preview.Add(output, false)
		plan = append(plan, planEntry{essenceID: essenceID, count: count, output: output})
	}
	craftedEssence := 0
	craftedXP := 0.0
	craftedEssenceIDs := []int{}
	for _, entry := range plan {
		inv.DeleteNumber(entry.essenceID, entry.count)
		inv.AddItem(entry.output)
		craftedEssence += entry.count
		if xp, ok := row.EssenceXP[entry.essenceID]; ok {
			craftedXP += float64(entry.count) * xp
		} else if entry.essenceID == t.DaeyaltEssence {
			craftedXP += float64(entry.count) * row.XP * daeyaltXPScale
		} else {
			craftedXP += float64(entry.count) * row.XP
		}
		craftedEssenceIDs = append(craftedEssenceIDs, entry.essenceID)
	}
	if craftedEssence > 0 {
		p.PerformGraphic(craftRunesGraphic, craftRunesGraphicHeight, 0)
		p.PerformAnimation(craftRunesAnimation, 0)
		sendSound(p, game.SoundCraftRunes)
		grantRunecraftXP(p, craftedXP)
		s.emitEvent("runecrafting:success", &runecraftingSuccessEvent{
			Player: p, Skill: game.SkillRunecrafting, PetBase: riftGuardianBase(ev.ObjectID),
			Rolls: craftedEssence, RuneID: row.RuneID, AmountPerEssence: amountPerEssence,
			RuneAmount: craftedEssence*amountPerEssence + bonusRunes, BonusRunes: bonusRunes,
			Source: "altar", AltarID: ev.ObjectID, ObjectID: ev.ObjectID, EssenceIDs: craftedEssenceIDs,
		})
	}
	ev.Handled = true
	return true
}

// runecraftingSuccessEvent is the "runecrafting:success"
// payload (Runecrafting.plugin.js:580-594): the rift
// guardian rolls per essence. No pet system exists in Go;
// it is emit-only.
// RunecraftingSuccessEvent is the exported name of the
// runecrafting:success payload (Phase 75: the diary wiring
// reads it by reflection; the alias names the shape).
type RunecraftingSuccessEvent = runecraftingSuccessEvent

type runecraftingSuccessEvent struct {
	Player           *game.Player
	Skill            int
	PetBase          int
	Rolls            int
	RuneID           int
	AmountPerEssence int
	RuneAmount       int
	BonusRunes       int
	Source           string
	AltarID          int
	ObjectID         int
	EssenceIDs       []int
	Combination      bool
}

// riftGuardianBase is riftGuardianBase
// (Runecrafting.plugin.js:69-74): the Kourend Blood Altar's
// base differs from every other altar's.
func riftGuardianBase(altarID int) int {
	if altarID == bloodAltar {
		return 804984
	}
	return 1795758
}

// ouraniaWeights is ouraniaWeights
// (Runecrafting.plugin.js:388-394): the level bracket's
// weights, the highest bracket the level reaches.
func (s *shared) ouraniaWeights(level int) []int {
	t := s.tablesOrNil()
	if t == nil || t.Ourania == nil {
		return nil
	}
	weights := t.Ourania.Levels[0].Weights
	for _, bracket := range t.Ourania.Levels {
		if level >= bracket.Level {
			weights = bracket.Weights
		}
	}
	return weights
}

// rollOuraniaRune is rollOuraniaRune
// (Runecrafting.plugin.js:396-403): one roll out of
// `rolls` on the bracket's weights.
func (s *shared) rollOuraniaRune(weights []int) OuraniaRune {
	t := s.tablesOrNil()
	roll := 0
	if t != nil && t.Ourania != nil {
		roll = s.rand.Intn(t.Ourania.Rolls)
		for i, w := range weights {
			roll -= w
			if roll < 0 {
				return t.Ourania.Runes[i]
			}
		}
		return t.Ourania.Runes[len(t.Ourania.Runes)-1]
	}
	return OuraniaRune{}
}

// craftOurania binds pure and daeyalt essence into a random
// rune each (Runecrafting.plugin.js:408-473): the XP is 1.7
// times the crafted rune's (1.5 times that for daeyalt),
// the medium Ardougne Diary adds a rune at the rune's
// extraChance, no XP, and the raiments' bonus runes are a
// share of each colour's base runes.
func (s *shared) craftOurania(p *game.Player) {
	t := s.tablesOrNil()
	if t == nil || t.Ourania == nil {
		return
	}
	inv := p.Inventory()
	type essenceKind struct {
		id      int
		xpScale float64
	}
	essences := []essenceKind{
		{id: t.PureEssence, xpScale: ouraniaXPScale},
		{id: t.DaeyaltEssence, xpScale: ouraniaXPScale * daeyaltXPScale},
	}
	// What binds in place of pure essence binds as it does,
	// after it.
	for _, id := range s.standIns(p, false) {
		found := false
		for _, e := range essences {
			if e.id == id {
				found = true
			}
		}
		if !found {
			essences = append(essences, essenceKind{id: id, xpScale: ouraniaXPScale})
		}
	}
	hasEssence := false
	for _, e := range essences {
		if inv.Contains(e.id) {
			hasEssence = true
		}
	}
	if !hasEssence {
		mesbox(p, ouraniaNoEssence)
		return
	}
	weights := s.ouraniaWeights(p.Skills().CurrentLevel(game.SkillRunecrafting))
	diary := s.ardougneMediumComplete(p)
	preview := game.NewInventory(p)
	preview.SetItems(inv.Items())
	type planEntry struct {
		essence essenceKind
		rune    OuraniaRune
		amount  int
	}
	plan := []planEntry{}
	for _, e := range essences {
		for preview.Contains(e.id) {
			preview.Deleted(e.id, 1, false)
			rune := s.rollOuraniaRune(weights)
			amount := 1
			if diary && s.rand.Float64()*100 < rune.ExtraChance {
				amount = 2
			}
			output := game.NewItem(rune.RuneID, amount)
			if preview.GetAddableAmount(output) < amount {
				inv.Full()
				return
			}
			preview.Add(output, false)
			plan = append(plan, planEntry{essence: e, rune: rune, amount: amount})
		}
	}
	type craftedEntry struct {
		essence    int
		runeAmount int
		essenceIDs map[int]bool
		bonus      int
	}
	crafted := map[int]*craftedEntry{}
	xp := 0.0
	for _, entry := range plan {
		inv.DeleteNumber(entry.essence.id, 1)
		inv.AddItem(game.NewItem(entry.rune.RuneID, entry.amount))
		xp += entry.rune.XP * entry.essence.xpScale
		ce, ok := crafted[entry.rune.RuneID]
		if !ok {
			ce = &craftedEntry{essenceIDs: map[int]bool{}}
			crafted[entry.rune.RuneID] = ce
		}
		ce.essence++
		ce.runeAmount += entry.amount
		ce.essenceIDs[entry.essence.id] = true
	}
	for runeID, ce := range crafted {
		bonus := s.bonusRunes(p, ce.essence)
		if bonus <= 0 {
			continue
		}
		inv.AddItem(game.NewItem(runeID, bonus))
		ce.runeAmount += bonus
		ce.bonus = bonus
	}
	p.PerformGraphic(craftRunesGraphic, craftRunesGraphicHeight, 0)
	p.PerformAnimation(craftRunesAnimation, 0)
	sendSound(p, game.SoundCraftRunes)
	spam(p, ouraniaCraftMessage)
	if diary {
		spam(p, ouraniaDiaryMessage)
	}
	grantRunecraftXP(p, xp)
	for runeID, ce := range crafted {
		essenceIDs := []int{}
		for id := range ce.essenceIDs {
			essenceIDs = append(essenceIDs, id)
		}
		s.emitEvent("runecrafting:success", &runecraftingSuccessEvent{
			Player: p, Skill: game.SkillRunecrafting, PetBase: 1487213,
			Rolls: ce.essence, RuneID: runeID, AmountPerEssence: 1,
			RuneAmount: ce.runeAmount, BonusRunes: ce.bonus,
			ObjectID: ouraniaAltar, EssenceIDs: essenceIDs,
		})
	}
}

// answerAltarRune answers "runecrafting:altar-rune"
// (Runecrafting.plugin.js:611-620): what an altar crafts,
// for content that crafts its own essence there.
func (s *shared) answerAltarRune(payload any) {
	req, ok := payload.(*altarRuneRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	row, ok := t.Altars[req.ObjectID]
	if !ok {
		return
	}
	level := req.Player.Skills().CurrentLevel(game.SkillRunecrafting)
	req.Rune = &altarRuneAnswer{
		RuneID: row.RuneID, Level: row.Level, XP: row.XP,
		Amount: runeMultiplier(level, row), PetBase: riftGuardianBase(req.ObjectID),
	}
}

// locateDirection is locateDirection
// (Runecrafting.plugin.js:623-633): the compass direction
// from the player to the ruins, or "" at the ruins.
func locateDirection(p *game.Player, ruinX, ruinY int) string {
	loc := p.Location()
	dx := ruinX - loc.X
	dy := ruinY - loc.Y
	if dx == 0 && dy == 0 {
		return ""
	}
	northSouth := ""
	if dy > 0 {
		northSouth = "North"
	} else if dy < 0 {
		northSouth = "South"
	}
	eastWest := ""
	if dx > 0 {
		eastWest = "East"
	} else if dx < 0 {
		eastWest = "West"
	}
	parts := []string{}
	if northSouth != "" {
		parts = append(parts, northSouth)
	}
	if eastWest != "" {
		parts = append(parts, eastWest)
	}
	return strings.Join(parts, "-")
}

// handleTalismanLocate is the talisman's Locate option
// (Runecrafting.plugin.js:635-651).
func (s *shared) handleTalismanLocate(ev *plugins.PluginItemActionEvent) bool {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return false
	}
	row, ok := t.Talismans[ev.ItemID]
	if !ok {
		return false
	}
	p := ev.Player
	if row.LocateMessage != "" {
		p.SendMessage(row.LocateMessage)
		return true
	}
	direction := locateDirection(p, row.RuinX, row.RuinY)
	if direction != "" {
		p.SendMessage("The talisman pulls to the " + direction + ".")
	} else {
		p.SendMessage("The talisman is having trouble pin-pointing the location.")
	}
	return true
}

// matchesRuins is matchesRuins
// (Runecrafting.plugin.js:654-660): the specific talisman or
// tiara, or the shared elemental/catalytic pair.
func (s *shared) matchesRuins(row *RuinsRow, itemID int, tiara bool) bool {
	t := s.tablesOrNil()
	if t == nil || row == nil {
		return false
	}
	specific := row.TalismanID
	if tiara {
		specific = row.TiaraID
	}
	shared := t.CatalyticTalisman
	if row.Elemental {
		shared = t.ElementalTalisman
	}
	if tiara {
		shared = t.CatalyticTiara
		if row.Elemental {
			shared = t.ElementalTiara
		}
	}
	return itemID == specific || itemID == shared
}

// wearsRunecraftCape asks the skillcape system whether the
// player wears a Runecraft (or max) cape
// (Runecrafting.plugin.js:667-671). Nothing answers it in
// Go; it fails closed.
func (s *shared) wearsRunecraftCape(p *game.Player) bool {
	req := &game.SkillcapePerkRequest{Player: p, Skill: "RUNECRAFTING"}
	s.emitEvent("skillcape:has-perk", req)
	return req.Result
}

// syncTiaraOptions syncs the ruins' tiara varbits on login
// and equipment change (Runecrafting.plugin.js:673-681):
// with a tiara (or the cape) the ruins take the player at
// once, so each ruins varbit (rc_no_tally_required_*) reads
// whether the head slot holds its tiara.
func (s *shared) syncTiaraOptions(payload any) {
	var p *game.Player
	switch ev := payload.(type) {
	case *plugins.PlayerLoginEvent:
		if ev != nil {
			p = ev.Player
		}
	default:
		return
	}
	if p == nil {
		return
	}
	s.syncTiaraOptionsFor(p)
}

// syncTiaraOptionsFor is the body of syncTiaraOptions, also
// called from the equipment:changed event.
func (s *shared) syncTiaraOptionsFor(p *game.Player) {
	t := s.tablesOrNil()
	if t == nil || p == nil {
		return
	}
	head := p.Equipment().ItemAt(game.HeadSlot)
	cape := s.wearsRunecraftCape(p)
	for _, row := range t.Ruins {
		enabled := 0
		if cape || s.matchesRuins(row, head.ID(), true) {
			enabled = 1
		}
		if getVarbit(p, row.Varbit) != enabled {
			sendVarbit(p, row.Varbit, enabled)
		}
	}
}

// onEquipmentChanged syncs the tiara varbits when equipment
// changes (Runecrafting.plugin.js:1120, the
// equipment:changed subscription).
func (s *shared) onEquipmentChanged(payload any) {
	ev, ok := payload.(*game.EquipmentChangedEvent)
	if !ok || ev == nil {
		return
	}
	s.syncTiaraOptionsFor(ev.Player)
}

// enterRuins moves the player into the altar
// (Runecrafting.plugin.js:687-694).
func (s *shared) enterRuins(p *game.Player, row *RuinsRow) {
	game.MovePlayerTo(p, game.Location{X: row.Destination[0], Y: row.Destination[1], Z: row.Destination[2]})
	sendSound(p, game.NewSound(exitPortalSound, 1, 0, 0))
	spam(p, "You feel a powerful force take hold of you...")
	if row.Name == "Chaos" {
		s.enteredChaosTemple(p)
	}
}

// handleTalismanOnRuins is a talisman held to the ruins
// (Runecrafting.plugin.js:702-726): a tick after the click
// the hold animation, the portal sound, the hold line and
// varbit busy; two ticks later the teleport.
func (s *shared) handleTalismanOnRuins(ev *plugins.ItemOnObjectEvent) {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return
	}
	row := t.RuinsByID[ev.ObjectID]
	if row == nil || ev.Handled || !s.matchesRuins(row, ev.ItemID, false) {
		return
	}
	p := ev.Player
	// TS sets handled before the travel and Death gates, so
	// both early returns claim the event and do nothing
	// (Runecrafting.plugin.js:706-713).
	ev.Handled = true
	if _, travelling := p.GetAttribute(travelAttribute).(int64); travelling {
		return
	}
	if row.Name == "Death" && !s.canEnterDeathAltar(p) {
		return
	}
	name := "talisman"
	if tal, ok := t.Talismans[ev.ItemID]; ok {
		if tal.HoldName != "" {
			name = tal.HoldName
		} else {
			name = tal.Name
		}
	} else if def := t.defs.GetItem(ev.ItemID); def != nil && def.Name != "" {
		name = def.Name
	}
	held := false
	s.travel(p, 1+holdTalismanTicks, game.Location{X: row.Destination[0], Y: row.Destination[1], Z: row.Destination[2]}, map[int]func(){
		1: func() {
			held = true
			p.PerformAnimation(holdTalismanAnimation, 0)
			sendSound(p, game.NewSound(exitPortalSound, 1, 0, 0))
			spam(p, "You hold the "+name+" towards the mysterious ruins.<br>You feel a powerful force take hold of you...")
			sendVarbit(p, t.BusyVarbit, 1)
		},
		1 + holdTalismanTicks: func() {
			if row.Name == "Chaos" {
				s.enteredChaosTemple(p)
			}
		},
	}, func() {
		if held {
			sendVarbit(p, t.BusyVarbit, 0)
		}
	}, nil, nil)
	ev.Handled = true
	return
}

// handleBindTiara binds a tiara at its altar
// (Runecrafting.plugin.js:734-750): the talisman (or a
// talisman in the inventory, when a blank tiara is used) and
// a blank tiara go, and the bound tiara comes back with XP.
func (s *shared) handleBindTiara(ev *plugins.ItemOnObjectEvent) {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return
	}
	row := t.Altars[ev.ObjectID]
	if row == nil || ev.Handled {
		return
	}
	// Kourend's Blood Altar binds dark essence, not tiaras.
	for _, id := range row.EssenceIDs {
		if id == t.DarkFragments {
			return
		}
	}
	p := ev.Player
	inv := p.Inventory()
	talismanID := ev.ItemID
	if ev.ItemID == t.Tiara {
		talismanID = 0
		for id, tiara := range t.TiarasByTalisman {
			if tiara.RuneID == row.RuneID && inv.Contains(id) {
				talismanID = id
				break
			}
		}
	}
	tiara := t.TiarasByTalisman[talismanID]
	if tiara == nil || tiara.RuneID != row.RuneID || !inv.Contains(t.Tiara) || !inv.Contains(talismanID) {
		return
	}
	ev.Handled = true
	inv.DeleteNumber(talismanID, 1)
	inv.DeleteNumber(t.Tiara, 1)
	inv.AddItem(game.NewItem(tiara.TiaraID, 1))
	grantRunecraftXP(p, tiara.XP)
	spam(p, "You bind the power of the talisman into your Tiara.")
	s.emitEvent("runecrafting:tiara", &tiaraBoundEvent{Player: p, TiaraID: tiara.TiaraID})
	return
}

// tiaraBoundEvent is the "runecrafting:tiara" payload
// (Runecrafting.plugin.js:749).
type tiaraBoundEvent struct {
	Player  *game.Player
	TiaraID int
}

// handleEnterRuins is the ruins' Enter option
// (Runecrafting.plugin.js:753-762): with the tiara (or the
// cape) the ruins take the player at once.
func (s *shared) handleEnterRuins(ev *plugins.ObjectInteractionEvent) bool {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return false
	}
	row := t.RuinsByID[ev.ObjectID]
	if row == nil {
		return false
	}
	p := ev.Player
	head := p.Equipment().ItemAt(game.HeadSlot)
	if !s.matchesRuins(row, head.ID(), true) && !s.wearsRunecraftCape(p) {
		return false
	}
	if row.Name == "Death" && !s.canEnterDeathAltar(p) {
		return true
	}
	s.enterRuins(p, row)
	return true
}

// ---------------------------------------------------------------------------
// Exit portals and rifts
// ---------------------------------------------------------------------------

// handleExitPortal is an altar's exit portal
// (Runecrafting.plugin.js:1027-1038): outside its ruins,
// with the portal's sound and "You step through the
// portal...". The essence-mine portal (34825) goes to
// handleEssenceMinePortal instead.
func (s *shared) handleExitPortal(ev *plugins.ObjectInteractionEvent) bool {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return false
	}
	if ev.ObjectID == essenceMinePortal {
		return s.handleEssenceMinePortal(ev)
	}
	row, ok := t.ExitPortals[ev.ObjectID]
	if !ok || row.RuinX == 0 && row.RuinY == 0 {
		return false
	}
	p := ev.Player
	game.MovePlayerTo(p, game.Location{X: row.RuinX, Y: row.RuinY, Z: 0})
	sendSound(p, game.NewSound(exitPortalSound, 1, 0, 0))
	spam(p, "You step through the portal...")
	return true
}

// handleBloodRift is the blood rift
// (Runecrafting.plugin.js:1046-1063): Exit-through (Kourend)
// gives a message box (the unlock — dark essence used on
// the rift — isn't implemented, so that side always
// refuses); plain Exit-through needs Sins of the Father and
// lands at (3226, 4831).
func (s *shared) handleBloodRift(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	if strings.Contains(strings.ToLower(ev.Option), "kourend") {
		mesbox(p, bloodRiftKourendText)
		return true
	}
	req := &questCompleteRequest{Player: p, Key: sinsOfTheFatherKey}
	s.emitEvent("quest:is-complete", req)
	if !req.Complete {
		p.SendMessage(bloodRiftLockedMessage)
		return true
	}
	s.requestTeleport(p, game.Location{X: 3226, Y: 4831, Z: 0}, nil)
	return true
}

// handleEnterRift is a rift in the Abyss
// (Runecrafting.plugin.js:1066-1081): the blood rift goes
// to handleBloodRift; the rest teleport to their altar,
// the Death rift gated on the quest, the Chaos rift
// counting the Wilderness Diary task on landing. The rift
// id is the resolved definition's id when the click
// resolved a multiloc variant (the blood rift), else the
// object id — as TS's `event.definition?.id ??
// event.objectId` does.
func (s *shared) handleEnterRift(ev *plugins.ObjectInteractionEvent) bool {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return false
	}
	id := ev.ObjectID
	if ev.Definition != nil {
		id = ev.Definition.ID()
	}
	runeID, ok := t.RiftRunes[id]
	if !ok {
		return false
	}
	if runeID == t.runeByName("Blood rune") {
		return s.handleBloodRift(ev)
	}
	dest := (*TalismanRow)(nil)
	for _, row := range t.Talismans {
		if row.RuneID == runeID {
			dest = row
		}
	}
	if dest == nil {
		return true
	}
	p := ev.Player
	if runeID == t.runeByName("Death rune") && !s.canUseDeathAltar(p, "enter") {
		return true
	}
	var onArrival func()
	if runeID == t.runeByName("Chaos rune") {
		onArrival = func() { s.enteredChaosTemple(p) }
	}
	s.requestTeleport(p, game.Location{X: dest.X, Y: dest.Y, Z: 0}, onArrival)
	return true
}

// ---------------------------------------------------------------------------
// The essence mine
// ---------------------------------------------------------------------------

// handleRuneEssenceTeleport is a wizard's Teleport option
// (Runecrafting.plugin.js:765-773): Rune Mysteries gates
// it; the wizard's Curse carries the player into the mine.
func (s *shared) handleRuneEssenceTeleport(ev *plugins.NpcInteractionEvent) bool {
	p := ev.Player
	if p == nil {
		return false
	}
	if !s.hasCompletedRuneMysteries(p) {
		p.SendMessage("You need to complete Rune Mysteries before using this teleport.")
		return true
	}
	s.teleportToEssenceMine(p, ev.NPC, ev.DefinitionName)
	return true
}

// teleportToEssenceMine carries the player into the mine on
// the wizard's Curse (Runecrafting.plugin.js:780-819):
// the overhead line, graphic 108 on the wizard, the
// projectile from 61 to 100 cycles, 110 on the player after
// 100 cycles, area sounds 127 and 126, and the landing four
// ticks later — remembering where the player stood so the
// portals can send them back.
func (s *shared) teleportToEssenceMine(p *game.Player, wizard *game.NPC, wizardName string) {
	if p == nil {
		return
	}
	if _, travelling := p.GetAttribute(travelAttribute).(int64); travelling {
		return
	}
	if !game.CheckTeleportReqs(p, runeEssenceMine, math.MaxInt, "") {
		return
	}
	at := p.Location()
	p.SetAttribute(essenceMineReturnAttr, []int{at.X, at.Y, at.Z})
	claim := &essenceTeleportClaim{Player: p, Wizard: wizard, From: [3]int{at.X, at.Y, at.Z}}
	s.emitEvent("runecrafting:essence-teleport", claim)
	s.travel(p, essenceTeleportTicks, runeEssenceMine, claim.Steps, nil, func() {
		switch wizardName {
		case "Archmage Sedridor":
			s.emitEvent("diary:task", &fletching.DiaryTaskEvent{Player: p, Diary: "lumbridge", Task: "have-sedridor-teleport-you-to-the-essence-mine"})
		case "Wizard Cromperty":
			s.emitEvent("diary:task", &fletching.DiaryTaskEvent{Player: p, Diary: "ardougne", Task: "have-wizard-cromperty-teleport-you-to-the-rune-e"})
		case "Brimstail":
			s.emitEvent("runecrafting:brimstail-essence", &brimstailEssenceEvent{Player: p})
		case "Aubury":
			s.emitEvent("diary:task", &fletching.DiaryTaskEvent{Player: p, Diary: "varrock", Task: "have-aubury-teleport-you-to-the-essence-mine"})
		}
	}, claim.Land)
	if wizard != nil {
		wizard.ForceChat(essenceTeleportLine)
		wizard.PerformGraphic(curseCasting, 92, 0)
		game.CreateProjectile(wizard, p, essencePortalProjectile, 61, 31, 31, 100).SendProjectile()
	}
	p.PerformGraphic(essencePortalImpact, 124, 100)
	game.PlayAreaSound(game.PlayAreaSoundOptions{SoundID: curseSoundCast, X: at.X, Y: at.Y, Level: at.Z})
	game.PlayAreaSound(game.PlayAreaSoundOptions{SoundID: curseSoundImpact, X: at.X, Y: at.Y, Level: at.Z})
}

// essenceTeleportClaim is the "runecrafting:essence-teleport"
// claim (Runecrafting.plugin.js:778-779): a quest may take
// the arrival over, adding steps for the teleport's ticks
// and a land that replaces the move into the mine. Nothing
// claims it in Go.
type essenceTeleportClaim struct {
	Player *game.Player
	Wizard *game.NPC
	From   [3]int
	Steps  map[int]func()
	Land   func()
}

// brimstailEssenceEvent is the "runecrafting:brimstail-essence"
// payload (Runecrafting.plugin.js:801). Emit-only.
type brimstailEssenceEvent struct {
	Player *game.Player
}

// handleEssenceMinePortal is the mine's exit portal
// (Runecrafting.plugin.js:919-934): on arrival "You step
// through the portal..." with the portal casting Curse at
// the player, then a tick later the teleport, with sound
// 200 — back to the wizard who teleported them in.
func (s *shared) handleEssenceMinePortal(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	if p == nil {
		return true
	}
	if _, leaving := p.GetAttribute(essenceMineLeavingAttr).(bool); leaving {
		return true
	}
	saved, ok := attrInts(p, essenceMineReturnAttr)
	dest := essenceMineDefaultReturn
	if ok && len(saved) == 3 {
		dest = [3]int{saved[0], saved[1], saved[2]}
	}
	here := p.Location()
	loc := ev.Location
	spam(p, "You step through the portal...")
	area := (*game.Area)(nil)
	if pa := p.PrivateArea(); pa != nil {
		area = pa.Area
	}
	game.NewProjectile(
		game.Location{X: loc.X, Y: loc.Y, Z: loc.Z},
		game.Location{X: here.X, Y: here.Y, Z: here.Z},
		nil, essencePortalProjectile, 0, 15, 31, 30, area,
	).SendProjectile()
	p.PerformGraphic(essencePortalImpact, 124, 30)
	p.MovementQueue().Reset(true)
	p.SetAttribute(essenceMineLeavingAttr, true)
	s.afterTicks(1, func() {
		p.SetAttribute(essenceMineLeavingAttr, nil)
		game.MovePlayerTo(p, game.Location{X: dest[0], Y: dest[1], Z: dest[2]})
		sendSound(p, game.NewSound(exitPortalSound, 1, 0, 0))
	})
	return true
}

// ---------------------------------------------------------------------------
// The Abyss
// ---------------------------------------------------------------------------

// hasTool is hasTool (Runecrafting.plugin.js:303-321): any
// pickaxe or axe the player can use, as Mining and
// Woodcutting judge them, or a held/wielded tinderbox.
func (s *shared) hasTool(p *game.Player, tool string) bool {
	switch tool {
	case "pickaxe":
		req := &mining.BestPickaxeRequest{Player: p}
		s.emitEvent("mining:best-pickaxe", req)
		return req.Pickaxe != nil
	case "axe":
		req := &woodcutting.AxeRequest{Player: p}
		s.emitEvent("woodcutting:axe", req)
		return req.Axe != nil
	default:
		return false
	}
}

// hasTinderbox reports whether the player holds or wields a
// tinderbox (Runecrafting.plugin.js:319-321).
func (s *shared) hasTinderbox(p *game.Player) bool {
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	if p.Equipment().ItemAt(game.WeaponSlot).ID() == t.Tinderbox {
		return true
	}
	return p.Inventory().Contains(t.Tinderbox)
}

// abyssalBraceletProtects is abyssalBraceletProtects
// (Runecrafting.plugin.js:952-967): a worn abyssal
// bracelet prevents the Abyss's skull, using 1 charge an
// entry, and crumbles after the last. Already skulled, it
// only keeps the skull's timer from resetting, and uses no
// charge.
func (s *shared) abyssalBraceletProtects(p *game.Player) bool {
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	worn := p.Equipment().ItemAt(game.HandsSlot)
	index := -1
	for i, id := range t.AbyssalBracelets {
		if worn.ID() == id {
			index = i
		}
	}
	if index < 0 {
		return false
	}
	if p.IsSkulled() {
		return true
	}
	if index+1 < len(t.AbyssalBracelets) {
		p.Equipment().Set(game.HandsSlot, game.NewItem(t.AbyssalBracelets[index+1], 1))
	} else {
		p.Equipment().Set(game.HandsSlot, game.NewItem(-1, 0))
		p.SendMessage("Your abyssal bracelet crumbles to dust.")
	}
	p.Equipment().RefreshItems()
	return true
}

// teleportToAbyss is teleportToAbyss
// (Runecrafting.plugin.js:969-986): Enter the Abyss gates
// it; Prayer drains to 0; the Mage skulls the player for
// 10 minutes unless a worn abyssal bracelet prevents it;
// the lever teleport lands on the outer ring.
func (s *shared) teleportToAbyss(p *game.Player) {
	if p == nil {
		return
	}
	if !s.hasCompletedEnterTheAbyss(p) {
		p.SendMessage(abyssLockedMessage)
		return
	}
	if !game.CheckTeleportReqs(p, abyssOuterRingLanding, math.MaxInt, "") {
		return
	}
	p.Skills().SetCurrentLevels(game.SkillPrayer, 0)
	if !s.abyssalBraceletProtects(p) {
		p.ApplySkull(game.SkullTypeWhite, abyssSkullSeconds)
	}
	s.requestTeleport(p, abyssOuterRingLanding, func() {
		s.emitEvent("diary:task", &fletching.DiaryTaskEvent{Player: p, Diary: "wilderness", Task: "have-the-mage-of-zamorak-teleport-you-to-the-aby"})
	})
}

// handleZamorakTeleport is the Mage of Zamorak's Teleport
// option (Runecrafting.plugin.js:988-991).
func (s *shared) handleZamorakTeleport(ev *plugins.NpcInteractionEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	s.teleportToAbyss(ev.Player)
	return true
}

// handleDialogueAction is the dialogue-action hook
// (Runecrafting.plugin.js:994-1024): the Abyss teleport
// step, Cromperty's essence step, and the wizards'
// essence steps. Anything else falls through.
func (s *shared) handleDialogueAction(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.Handled || ev.Action != "teleport" {
		return
	}
	p := ev.Player
	if p == nil {
		return
	}
	switch {
	case ev.StepID == "o8m7y6":
		s.teleportToAbyss(p)
	case ev.StepID == "EkCGKW":
		if ev.NPC == nil || ev.DefinitionName != "Wizard Cromperty" {
			return
		}
		if !s.hasCompletedRuneMysteries(p) {
			p.SendMessage("You need to complete Rune Mysteries before using this teleport.")
		} else {
			s.teleportToEssenceMine(p, ev.NPC, ev.DefinitionName)
		}
	case essenceTeleportStepIDs[ev.StepID]:
		if !s.hasCompletedRuneMysteries(p) {
			p.SendMessage("You need to complete Rune Mysteries before using this teleport.")
		} else {
			s.teleportToEssenceMine(p, ev.NPC, ev.DefinitionName)
		}
	default:
		return
	}
	ev.Handled = true
	ev.End = true
}

// essenceTeleportStepIDs is ESSENCE_TELEPORT_STEPS
// (Runecrafting.plugin.js:80).
var essenceTeleportStepIDs = map[string]bool{
	"ILlRUH": true, "SvUvek": true, "PDYldg": true,
}

// abyssObstacleChance is abyssObstacleChance
// (Runecrafting.plugin.js:1027-1032): min(100, level+1),
// 100 for the Passage.
func (s *shared) abyssObstacleChance(p *game.Player, row *ObstacleRow) int {
	if !row.HasSkill {
		return 100
	}
	chance := p.Skills().CurrentLevel(row.Skill) + 1
	if chance > 100 {
		chance = 100
	}
	return chance
}

// handleAbyssObstacle is an Abyss obstacle
// (Runecrafting.plugin.js:1034-1052): the tool gate, then
// the chance roll — success pays 25 XP and teleports to
// the inner ring, failure sends the fail line. The
// obstacle id is the resolved definition's id when the
// click resolved a multiloc variant, else the object id.
func (s *shared) handleAbyssObstacle(ev *plugins.ObjectInteractionEvent) bool {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return false
	}
	id := ev.ObjectID
	if ev.Definition != nil {
		id = ev.Definition.ID()
	}
	row, ok := t.AbyssObstacles[id]
	if !ok {
		return false
	}
	p := ev.Player
	switch row.Tool {
	case "pickaxe", "axe":
		if !s.hasTool(p, row.Tool) {
			p.SendMessage(row.ToolMessage)
			return true
		}
	case "tinderbox":
		if !s.hasTinderbox(p) {
			p.SendMessage(row.ToolMessage)
			return true
		}
	}
	if s.rand.Intn(100) < s.abyssObstacleChance(p, row) {
		if row.HasSkill {
			grantSkillXP(p, row.Skill, abyssObstacleXP)
		}
		s.requestTeleport(p, abyssInnerRing, nil)
	} else if row.Fail != "" {
		p.SendMessage(row.Fail)
	}
	return true
}

// grantSkillXP grants whole-XP to a skill (the obstacle
// 25 XP; whole already, no epsilon needed).
func grantSkillXP(p *game.Player, skill, xp int) {
	if p == nil || xp <= 0 {
		return
	}
	p.Skills().AddExperiences(skill, xp)
}

// ---------------------------------------------------------------------------
// The Dark Altar
// ---------------------------------------------------------------------------

// convertDenseEssence converts every carried dense block
// into a dark block (Runecrafting.plugin.js:1084-1100):
// members-only, 2.5 Runecraft XP a block, and Prayer
// drained by the block count (even at zero Prayer).
func (s *shared) convertDenseEssence(p *game.Player) {
	if p == nil || !s.members {
		return
	}
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	inv := p.Inventory()
	amount := 0
	for slot, item := range inv.Items() {
		if item.ID() != t.DenseBlock {
			continue
		}
		amount += item.Amount()
		inv.SetItem(slot, game.NewItemWithMeta(t.DarkBlock, item.Amount(), item.Meta()))
	}
	if amount <= 0 {
		return
	}
	inv.RefreshItems()
	p.Skills().DecreaseCurrentLevel(game.SkillPrayer, amount, 0)
	grantRunecraftXP(p, float64(amount)*2.5)
}

// venerateDarkAltar is the "runecrafting:dark-altar-venerate"
// handler (Runecrafting.plugin.js:1102-1104).
func (s *shared) venerateDarkAltar(payload any) {
	ev, ok := payload.(*darkAltarVenerateEvent)
	if !ok || ev == nil {
		return
	}
	s.convertDenseEssence(ev.Player)
}

// darkAltarVenerateEvent is the
// "runecrafting:dark-altar-venerate" payload.
type darkAltarVenerateEvent struct {
	Player *game.Player
}

// useDenseOnDarkAltar is dense essence used on the Dark
// Altar (Runecrafting.plugin.js:1106-1111).
func (s *shared) useDenseOnDarkAltar(ev *plugins.ItemOnObjectEvent) {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil {
		return
	}
	if ev.ObjectID != darkAltar || ev.ItemID != t.DenseBlock {
		return
	}
	ev.Handled = true
	s.convertDenseEssence(ev.Player)
	return
}

// ---------------------------------------------------------------------------
// Login and registration
// ---------------------------------------------------------------------------

// onPlayerLogin syncs the tiara varbits and re-sends the
// Rune Mysteries stage varp (Runecrafting.plugin.js:1119,
// and the quest's own login re-send of varp 63 —
// bootstrap.go:265: a quest plugin re-sends its own varps
// on login; with no quest system in Go, this plugin owns
// the rune_mysteries stage attribute's varp).
func (s *shared) onPlayerLogin(ev *plugins.PlayerLoginEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	p := ev.Player
	s.syncTiaraOptionsFor(p)
	if stage, ok := attrNumber(p, runeMysteriesStageAttr); ok {
		sendVarp(p, runeMysteriesVarp, int(stage))
	}
}

// register wires the plugin's hooks (Runecrafting.plugin.js
// register, :1114-1163).
func (s *shared) register() {
	if s.api == nil {
		return
	}
	api := s.api
	api.PersistAttribute(essenceMineReturnAttr)
	// The Rune Mysteries stage survives relogin: the login
	// handler re-sends it as varp 63 (Aubury's Teleport form
	// resolves on it) and the quest answerers read it. Without
	// this, applySaveAttributes drops the seeded stage at login
	// (live-found in the essence leg: Aubury never resolved to
	// the Teleport form). Default 0: the quest is not started.
	api.PersistAttribute(runeMysteriesStageAttr, 0)
	api.OnPlayerLogin(s.onPlayerLogin)
	api.OnPlayerDeath(s.cancelTravelOnDeath)
	api.OnCustomEvent("equipment:changed", s.onEquipmentChanged)
	api.OnCustomEvent("runecrafting:dark-altar-venerate", s.venerateDarkAltar)
	api.OnCustomEvent("runecrafting:altar-rune", s.answerAltarRune)
	api.OnCustomEvent("quest:is-complete", s.answerQuestComplete)
	api.OnCustomEvent("quest:get-stage", s.answerQuestStage)
	api.OnCustomEvent("npc-dialogue:action", s.handleDialogueAction)
	noted := false
	filter := &plugins.ItemUseFilter{Noted: &noted}
	api.OnItemOnObject(s.handleTalismanOnRuins, filter)
	api.OnItemOnObject(s.handleBindTiara, filter)
	api.OnItemOnObject(s.useDenseOnDarkAltar, filter)
	api.OnObjectInteractionNamed("Mysterious ruins", map[string]plugins.ObjectInteractionHandler{
		"Enter": s.handleEnterRuins,
	})
	api.OnObjectInteractionNamed("Altar", map[string]plugins.ObjectInteractionHandler{
		"Craft-rune": s.handleCraftRunes,
	})
	api.OnObjectInteractionNamed("Blood Altar", map[string]plugins.ObjectInteractionHandler{
		"Bind": s.handleCraftRunes,
	})
	api.OnObjectInteractionNamed("Portal", map[string]plugins.ObjectInteractionHandler{
		"Use": s.handleExitPortal,
	})
	for _, name := range []string{
		"Air rift", "Mind rift", "Water rift", "Earth rift", "Fire rift", "Body rift",
		"Cosmic rift", "Chaos rift", "Nature rift", "Law rift", "Death rift", "Blood rift",
	} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Exit-through":           s.handleEnterRift,
			"Exit-through (Kourend)": s.handleEnterRift,
		})
	}
	// The Abyss obstacles, by their object names and
	// actions (ABYSS_OBSTACLES).
	for _, row := range []struct {
		name, action string
	}{
		{"Rock", "Mine"}, {"Tendrils", "Chop"}, {"Boil", "Burn-down"},
		{"Eyes", "Distract"}, {"Gap", "Squeeze-through"}, {"Passage", "Go-through"},
	} {
		api.OnObjectInteractionNamed(row.name, map[string]plugins.ObjectInteractionHandler{
			row.action: s.handleAbyssObstacle,
		})
	}
	for _, name := range []string{
		"Aubury", "Archmage Sedridor", "Wizard Distentor",
		"Brimstail", "Wizard Cromperty", "Wizard Jalarast",
	} {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Teleport": s.handleRuneEssenceTeleport,
		})
	}
	api.OnNpcInteraction("Mage of Zamorak", map[string]plugins.NpcInteractionHandler{
		"Teleport": s.handleZamorakTeleport,
	})
	// The talismans' Locate options.
	if t := s.tablesOrNil(); t != nil {
		for _, row := range t.Talismans {
			api.OnItemActionNamed(row.Name, map[string]plugins.ItemActionHandler{
				"Locate": s.handleTalismanLocate,
			}, nil)
		}
	}

	s.registerPouches()
	s.registerCombination()
	s.registerRaiments()
}
