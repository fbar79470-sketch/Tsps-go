// Herblore (Phase 55): the Herblore entry plugin in full
// (Herblore.plugin.js + herblore/: Common 252, Mixing 218,
// Grinding 115, Coconut 61, GuthixBalance 41, Cleaning 39,
// Events 16 — 761 lines, members: true).
//
// Shape follows Prayer/Firemaking/Slayer: a shared struct,
// package-level Set* seam installers, a plugins.Plugin value
// registered in init(), errors logged never fatal.
//
// XP is WHOLE XP (Phase 53 correction): Herblore XP is stored
// in tenths in TS and whole XP in Go, so every grant truncates
// to whole XP with the firemaking +1e-6 epsilon (see grantXp).
// That truncation is a gap-38 residual, not a rounding choice:
// cleaning a guam pays 2 XP (2.5 in TS), a divine potion pays
// 0 XP (0.5 in TS).
//
// Deviations recorded here (full list in PHASE55_PLAN.md §5):
//   - Quest gates fail OPEN for "quest:is-complete" (TS's
//     "world without the quest system" behaviour — Herblore is
//     usable without Druidic Ritual) and fail CLOSED for
//     "quest:get-stage" (Guthix balance recipes need stage
//     280 of In Aid of the Myreque, which no quest system
//     answers, so they can never be chosen).
//   - "herblore:unlocked" has no producer (Barbarian Training
//     is unported), so barbarian mixes are allowed.
//   - "diary:is-complete" has no producer (Diaries are
//     unported), so the lava-scale grind never gets the 1.5x.
//   - "skillcape:has-perk" has no producer (SkillCapes is
//     unported), so the Herblore-cape grimy-herb path is dead.
//   - "skills:level-boost" / "skills:actions-per-cycle" have
//     no producers (Skills are unported), so the boost is 0
//     and one action runs per cycle.
//   - "herblore:mix" / "herblore:made" / "skills:produced"
//     are emitted and never answered; "mix.stop" is never
//     set, so a started batch runs to the requested amount
//     unless the player stops it.
//   - The "restricted" item meta (preset / untradeable /
//     unbankable) has no Go equivalent; the answerers report
//     every held herb as cleanable (the Ectofuntus "restricted"
//     case degenerates to the plain one).
//   - Relicym's balm is NOT in herblore.json and is not
//     hand-added (it needs a Herblore plugin patch upstream);
//     Zahur is not ported (the only external consumer of the
//     answerers).
//   - The crystal-shard prompt is the raw entered amount;
//     TS's amountValidator (clamps to the 28 slots and rounds
//     down to a multiple of the 10-shard batch) is unported
//     in Go, so the prompt's amount is used as entered.
//   - The CreationMenu seam has no "last amount" in Go
//     (player.CreationMenuLastItem is the item only); the
//     menu opens on the computed maximum, as TS does for a
//     first open.
package herblore

import (
	"math"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// spamChatType is the chat channel for recipe lines: the spam
// channel (protocol.ChatTypeSpam, 105 — the game package cannot
// import protocol, so the value is spelled out with its
// provenance, as cooking/fletching spell it out).
const spamChatType = 105

const (
	// pluginName is the plugin id (Herblore.plugin.js: name).
	pluginName = "herblore"
	// herbloreSkill is the Herblore skill index.
	herbloreSkill = game.SkillHerblore
	// creationAllSentinel is the menu maximum (28), the
	// CreationMenu's own maximum (the fletching sentinel).
	creationAllSentinel = 28
	// maxGrindAmount is the enter-amount prompt's maximum
	// (Grinding.ts:50, enterAmount "1-28").
	maxGrindAmount = 28
	// crystalShardBatch is the shards per crystal-shard grind
	// batch (Grinding.ts:67, 10 shards).
	crystalShardBatch = 10
)

// herblore is the package plugin: the tables, the hub/api,
// the emit seam and the installed world seams.
type herblore struct {
	tables *Tables
	api    *plugins.Api
	emit   func(name string, payload any)
	// tasks is the TaskManager fallback when the api has none
	// (the cooking tasks field; tests in this package set it
	// directly).
	tasks *game.TaskManager
	// members is the members-world flag (default true: the
	// plugin is members: true; cmd/server installs the real
	// flag before Load).
	members bool
	// questIsComplete / questIsStarted / questGetStage /
	// diaryIsComplete / skillcapeHasPerk / levelBoost /
	// actionsPerCycle are the answerers' query seams (see
	// events.go); nil means unanswered, which the callers
	// treat as TS's null.
	questIsComplete   func(player *game.Player, key string) (bool, bool)
	questIsStarted    func(player *game.Player, key string) (bool, bool)
	questGetStage     func(player *game.Player, key string) (int, bool)
	diaryIsComplete   func(player *game.Player, diary, tier string) (bool, bool)
	skillcapeHasPerk  func(player *game.Player, skill string) (bool, bool)
	levelBoost        func(player *game.Player, skill int) (int, bool)
	actionsPerCycleFn func(player *game.Player, skill int, kind string) (int, bool)
}

// plugin is the package singleton, initialized at package load
// so the Set* installers work before hub Load
// (installHerbloreTables runs before Load, as Firemaking's
// wiring comment explains).
var plugin = newHerblore(nil)

func newHerblore(tables *Tables) *herblore {
	return &herblore{tables: tables, members: true}
}

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Herblore plugin value.
var Plugin = plugin.plugin()

func (h *herblore) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Herblore",
		Description: "Herb identification, potion making, secondary grinding, coconut preparation and the Ectofuntus grinder, with events other plugins use to clean and mix herbs.",
		Members:     true,
		Register: func(api *plugins.Api) {
			h.api = api
			h.emit = api.EmitCustomEvent
			h.register()
		},
	}
}

// SetTables installs the loaded tables on the package plugin
// (the Firemaking SetTables precedent; cmd/server calls it
// from installHerbloreTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.tables = t
	}
}

// SetMembersWorld installs the members-world flag on the
// package plugin (the Firemaking SetMembersWorld precedent).
func SetMembersWorld(members bool) { plugin.members = members }

// SetQuestIsComplete installs the quest:is-complete answerer
// (a test seam; production answers through the hub emit).
func SetQuestIsComplete(f func(player *game.Player, key string) (bool, bool)) {
	plugin.questIsComplete = f
}

// SetQuestIsStarted installs the quest:is-started answerer
// (a test seam; production answers through the hub emit).
func SetQuestIsStarted(f func(player *game.Player, key string) (bool, bool)) {
	plugin.questIsStarted = f
}

// SetQuestGetStage installs the quest:get-stage answerer
// (a test seam; production answers through the hub emit).
func SetQuestGetStage(f func(player *game.Player, key string) (int, bool)) {
	plugin.questGetStage = f
}

// SetDiaryIsComplete installs the diary:is-complete answerer
// (a test seam; production answers through the hub emit).
func SetDiaryIsComplete(f func(player *game.Player, diary, tier string) (bool, bool)) {
	plugin.diaryIsComplete = f
}

// SetSkillcapeHasPerk installs the skillcape:has-perk
// answerer (a test seam; production answers through the hub
// emit).
func SetSkillcapeHasPerk(f func(player *game.Player, skill string) (bool, bool)) {
	plugin.skillcapeHasPerk = f
}

// SetLevelBoost installs the skills:level-boost answerer
// (a test seam; production answers through the hub emit).
func SetLevelBoost(f func(player *game.Player, skill int) (int, bool)) {
	plugin.levelBoost = f
}

// SetActionsPerCycle installs the skills:actions-per-cycle
// answerer (a test seam; production answers through the hub
// emit).
func SetActionsPerCycle(f func(player *game.Player, skill int, kind string) (int, bool)) {
	plugin.actionsPerCycleFn = f
}

// SetTablesForTest installs tables on a fresh plugin value
// for unit tests (the slayer test seam shape).
func SetTablesForTest(t *Tables) *herblore {
	return newHerblore(t)
}

// register wires every handler (in upstream unit order:
// Common, Cleaning, Mixing, Grinding, Coconut,
// GuthixBalance, Events).
func (h *herblore) register() {
	if h.api == nil {
		return
	}
	api := h.api
	unnoted := &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)}
	api.OnItemFirstAction(h.cleanHerb)
	api.OnItemOnItem(h.useItems, unnoted)
	api.OnItemOnItem(h.grind, unnoted)
	api.OnItemOnItem(h.coconutUse, unnoted)
	api.OnItemOnObject(h.useOnGrinder, unnoted)
	h.registerAnswerers(api)
}

// tablesOrNil returns the tables or nil when unloaded.
func (h *herblore) tablesOrNil() *Tables {
	if h == nil {
		return nil
	}
	return h.tables
}

// membersWorld reports whether the world is members-only.
// With no seam installed the default is members (the
// plugin's members: true), matching Firemaking's fallback.
func (h *herblore) membersWorld() bool {
	if h == nil {
		return true
	}
	return h.members
}

// ask emits a custom event through the emit seam (nil-safe:
// a plugin without an api emits nowhere).
func (h *herblore) ask(name string, payload any) {
	if h == nil || h.emit == nil {
		return
	}
	h.emit(name, payload)
}

// spam sends a recipe line on the spam channel
// (Common.Herblore.js spamMessage, :30-32: ChatType.SPAM).
func (h *herblore) spam(player *game.Player, text string) {
	if player == nil {
		return
	}
	player.SendTypedMessage(spamChatType, text, "")
}

// message sends a plain game message (the TS sendMessage).
func (h *herblore) message(player *game.Player, text string) {
	if player == nil {
		return
	}
	player.SendMessage(text)
}

// mesbox shows a statement dialogue (the TS mesbox /
// Cooking mesbox precedent: a single-statement chain).
func (h *herblore) mesbox(player *game.Player, text string) {
	if player == nil {
		return
	}
	if dm := player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
	}
}

// grantXp grants whole XP with the firemaking +1e-6 epsilon
// (Phase 53 correction): TS stores tenths, Go stores whole
// XP, so a multiplied tenths value that reads 409.999...
// must pay 41, not 40. The bare int() cast (prayer/bury.go)
// is the gap-36(m) bug class; never use it here.
func (h *herblore) grantXp(player *game.Player, xpTenths int) {
	if player == nil || xpTenths <= 0 {
		return
	}
	whole := int(math.Floor(float64(xpTenths)+1e-6) / 10)
	if whole <= 0 {
		return
	}
	player.Skills().AddExperience(herbloreSkill, whole)
}

// baseLevel returns the player's base Herblore level, or 0
// for a nil player (the nonBoostable level check in
// chooseRecipe).
func (h *herblore) baseLevel(player *game.Player) int {
	if player == nil {
		return 0
	}
	return player.Skills().GetMaxLevels(herbloreSkill)
}

// canUseHerblore reports whether the player may use
// Herblore at all (Common.Herblore.js canUseHerblore,
// :163): Herblore needs Druidic Ritual; without it the
// message is sent and the use refused. A world without the
// quest system (no answer) does not lock Herblore away, so
// an unanswered quest:is-complete passes.
func (h *herblore) canUseHerblore(player *game.Player) bool {
	if h.questCompleted(player, "druidic_ritual") {
		return true
	}
	h.message(player, "You must complete the Druidic Ritual quest to unlock the Herblore skill.")
	return false
}

// maxInt returns the larger of a and b.
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// minInt returns the smaller of a and b.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// level returns the Herblore level the skill checks: the
// current level, raised by content (Common.Herblore.js
// level, :119: skills:level-boost, a league relic's
// invisible +12). An unanswered boost is 0; a negative
// boost is clamped to 0.
func (h *herblore) level(player *game.Player) int {
	if player == nil {
		return 0
	}
	current := player.Skills().CurrentLevel(herbloreSkill)
	return current + maxInt(0, h.boost(player))
}

// boost returns the Herblore level boost from
// skills:level-boost, or 0 when unanswered (Skills is
// unported; TS defaults the boost to 0, :119).
func (h *herblore) boost(player *game.Player) int {
	if h.levelBoost != nil {
		if v, ok := h.levelBoost(player, herbloreSkill); ok {
			return v
		}
	}
	req := &levelBoostRequest{Player: player, Skill: herbloreSkill}
	h.ask("skills:level-boost", req)
	return req.Boost
}

// actionsPerCycle returns how many potions (or herbs) one
// cycle makes, from skills:actions-per-cycle, or 1 when
// unanswered (Common.Herblore.js actionsPerCycle, :126:
// a league relic's all at once; 1 unless content says
// more). kind is "clean", "mix" or "grind"; recipe is the
// recipe being made, or nil.
func (h *herblore) actionsPerCycle(player *game.Player, kind string, recipe *RecipeRow) int {
	if h.actionsPerCycleFn != nil {
		if v, ok := h.actionsPerCycleFn(player, herbloreSkill, kind); ok {
			return maxInt(1, v)
		}
	}
	req := &actionsPerCycleRequest{Player: player, Skill: herbloreSkill, Kind: kind, Recipe: recipe, Actions: 1}
	h.ask("skills:actions-per-cycle", req)
	return maxInt(1, req.Actions)
}

// hasSkillcapePerk reports whether the player has the
// Herblore skillcape perk (skillcape:has-perk, with skill
// "HERBLORE"). No producer exists (SkillCapes is
// unported), so this is always false until SkillCapes is
// ported.
func (h *herblore) hasSkillcapePerk(player *game.Player) bool {
	if h.skillcapeHasPerk != nil {
		if v, ok := h.skillcapeHasPerk(player, "HERBLORE"); ok {
			return v
		}
	}
	req := &skillcapePerkRequest{Player: player, Skill: "HERBLORE"}
	h.ask("skillcape:has-perk", req)
	return req.Result
}

// questCompleted reports whether the quest key is complete.
// TS's meetsQuest treats an UNANSWERED quest:is-complete as
// null, which does not block (Common.Herblore.js questDone, :136:
// the "world without the quest system" behaviour), so an
// unanswered query returns true here.
func (h *herblore) questCompleted(player *game.Player, key string) bool {
	if h.questIsComplete != nil {
		if v, ok := h.questIsComplete(player, key); ok {
			return v
		}
		return true
	}
	req := &questStateRequest{Player: player, Key: key}
	h.ask("quest:is-complete", req)
	if !req.Answered {
		return true
	}
	return req.Complete
}

// questStarted reports whether the quest key is started.
// An unanswered quest:is-started is null, which does not
// block (Common.Herblore.js questDone, :136).
func (h *herblore) questStarted(player *game.Player, key string) bool {
	if h.questIsStarted != nil {
		if v, ok := h.questIsStarted(player, key); ok {
			return v
		}
		return true
	}
	req := &questStateRequest{Player: player, Key: key}
	h.ask("quest:is-started", req)
	if !req.Answered {
		return true
	}
	return req.Started
}

// questStage returns the quest stage, or (0, false) when
// unanswered (Common.Herblore.js questStage, :156: null -> 0).
func (h *herblore) questStage(player *game.Player, key string) (int, bool) {
	if h.questGetStage != nil {
		return h.questGetStage(player, key)
	}
	req := &questStageRequest{Player: player, Key: key}
	h.ask("quest:get-stage", req)
	if !req.Answered {
		return 0, false
	}
	return req.Stage, true
}

// diaryComplete reports whether the diary tier is complete.
// An unanswered diary:is-complete is null, which does not
// boost (Grinding.Herblore.js amount, :16).
func (h *herblore) diaryComplete(player *game.Player, diary, tier string) bool {
	if h.diaryIsComplete != nil {
		if v, ok := h.diaryIsComplete(player, diary, tier); ok {
			return v
		}
		return false
	}
	req := &diaryCompleteRequest{Player: player, Diary: diary, Tier: tier}
	h.ask("diary:is-complete", req)
	return req.Answered && req.Complete
}

// hasUnlock reports whether the herblore:unlocked
// requirement is met. The full unlock string is asked
// ("barbarian_herblore:started" stays whole;
// Common.Herblore.js unlocked, :159-164). An unanswered
// herblore:unlocked is null, which allows the mix
// (Barbarian Training is unported).
func (h *herblore) hasUnlock(player *game.Player, unlock string) bool {
	if unlock == "" {
		return true
	}
	if h == nil {
		return true
	}
	req := &herbloreUnlockRequest{Player: player, Unlock: unlock}
	h.ask("herblore:unlocked", req)
	if !req.Answered {
		return true
	}
	return req.Allowed
}

// formatMessage replaces the {count} and {doses} placeholders
// in a recipe message (Common.Herblore.js formatMessage,
// Mixing.Herblore.js message, :30): String.replace with a
// string pattern replaces the FIRST occurrence only, for
// both placeholders.
func formatMessage(message string, count, doses int) string {
	out := strings.Replace(message, "{count}", itoa(count), 1)
	out = strings.Replace(out, "{doses}", itoa(doses), 1)
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// doses returns the dose count of a product name ("Sanfew
// serum(4)" -> 4), or 1 when the name carries no dose
// (Mixing.Herblore.js doses, :25): the regex /\((\d)\)$/
// — one digit in parens at the very end.
func doses(player *game.Player, productID int) int {
	if player == nil {
		return 1
	}
	name := player.ItemName(productID)
	if len(name) < 3 || name[len(name)-1] != ')' {
		return 1
	}
	digit := name[len(name)-2]
	if digit < '0' || digit > '9' {
		return 1
	}
	if name[len(name)-3] != '(' {
		return 1
	}
	return int(digit - '0')
}

// sound plays a synth sound at volume 1, delay 0
// (Common.Herblore.js sound, :188:
// sendSound(id, 1, 0)).
func sound(player *game.Player, id int) {
	if player == nil {
		return
	}
	game.SendSound(player, game.NewSound(id, 1, 0, 0))
}

// animate plays a seq animation on the player
// (Common.Herblore.js animate, :184).
func animate(player *game.Player, seqID int) {
	if player == nil {
		return
	}
	player.PerformAnimation(seqID, 0)
}

// taskManager returns the hub task manager, or the test
// seam's manager (the cooking taskManager precedent).
func (h *herblore) taskManager() *game.TaskManager {
	if h == nil {
		return nil
	}
	if h.api != nil {
		if tm := h.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return h.tasks
}

// run runs step every tick, as a task keyed to the player
// so a walk or a click cancels it (Common.Herblore.js run,
// :202, the cooking run precedent). step receives the
// tick count (1 on the first execution, the cycle after the
// click) and returns false to stop. The run stops when the
// player unregisters or dies, as TS does. A nil TaskManager
// schedules nothing (the caller retries on the next click).
func (h *herblore) run(player *game.Player, step func(tick int64) bool) {
	if player == nil || step == nil {
		return
	}
	tm := h.taskManager()
	if tm == nil {
		return
	}
	var tick int64
	task := game.NewTask(1, func(cycle int64) bool {
		if !player.IsRegistered() || hitpoints(player) <= 0 {
			return true
		}
		tick++
		return !step(tick)
	})
	task.Name = "HerbloreTask"
	task.Key = player.Index
	tm.Schedule(task)
}

// cancelTasks cancels every task keyed to the player
// (TaskManager.cancelTasks(player.getIndex())).
func (h *herblore) cancelTasks(player *game.Player) {
	if player == nil {
		return
	}
	if tm := h.taskManager(); tm != nil {
		tm.CancelTasks(player.Index)
	}
}

// hitpoints reads the player's current Hitpoints, or 0
// without a skill manager (the cooking hitpoints helper).
func hitpoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

// stackableOf reports whether an item stacks, or false
// without a definition source (the cooking stackableOf
// precedent).
func stackableOf(player *game.Player, id int) bool {
	if player == nil {
		return false
	}
	if src := player.ItemDefinitions(); src != nil {
		return src.IsStackable(id)
	}
	return false
}

// varbitReader / varbitSender are the session-side varbit
// surfaces, reached through a type assertion on the player's
// Session (the crafting/fletching precedent).
type varbitReader interface {
	GetVarbit(id int) int
}

type varbitSender interface {
	SendVarbit(id, value int)
}

func getVarbit(player *game.Player, id int) int {
	if player == nil || player.Session == nil {
		return 0
	}
	if reader, ok := player.Session.(varbitReader); ok {
		return reader.GetVarbit(id)
	}
	return 0
}

func sendVarbit(player *game.Player, id, value int) {
	if player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}
