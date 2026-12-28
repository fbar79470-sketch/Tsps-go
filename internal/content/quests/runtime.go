package quests

import (
	"math"
	"sync"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The quest runtime (QuestRuntime.js): the registry of
// ported quests, the per-quest handle (stage, completion,
// rewards), the three query answerers, the login
// varp/list flow, and the transcript starter quest NPCs
// play through. The book reader is books.go (phase 78);
// the startDialogue step runner is deferred (gap 51).

const (
	// questPointsVarp is the player's quest points
	// (QUEST_POINTS_VARP).
	questPointsVarp = 101
	// questCompleteJingle is the default completion
	// jingle (QUEST_COMPLETE_JINGLE).
	questCompleteJingle = 238
	// questPointsAttribute saves the quest points total.
	questPointsAttribute = "quest.points"
	// experienceWithheldAttribute saves the keys of
	// quests completed with experience withheld.
	experienceWithheldAttribute = "quest.experience-withheld"
)

// stageAttribute is a quest's saved stage key.
func stageAttribute(key string) string { return "quest." + key + ".stage" }

// XPReward is one scroll XP line (def.xpRewards).
type XPReward struct {
	SkillID int
	Amount  int
	Label   string
}

// CompleteOptions tunes a completion the quest was not
// played through (complete's options): a nil pointer
// keeps the default (true). Experience false withholds
// post-quest XP claims; Scroll false skips the jingle
// and the scroll; Announce false skips the chat line.
type CompleteOptions struct {
	Experience *bool
	Scroll     *bool
	Announce   *bool
}

func (o CompleteOptions) experience() bool { return o.Experience == nil || *o.Experience }
func (o CompleteOptions) scroll() bool     { return o.Scroll == nil || *o.Scroll }
func (o CompleteOptions) announce() bool   { return o.Announce == nil || *o.Announce }

// QuestDef is a quest definition (registerQuest's def).
type QuestDef struct {
	Key  string
	Name string
	// VarpID mirrors the stage to the client; HasVarp
	// false sends nothing (a varbit quest sets VarbitID
	// instead: bitfield stages write their varbit so
	// sibling bits in the shared varp survive).
	VarpID    int
	HasVarp   bool
	VarbitID  int
	HasVarbit bool
	// VarpValue maps a stage to the varp value the
	// client sees; nil is the identity. VarbitValue
	// defaults to VarpValue.
	VarpValue   func(stage int, p *game.Player) int
	VarbitValue func(stage int, p *game.Player) int
	// StartedValue / CompletionValue are the stage
	// thresholds; nil means 1 / 2.
	StartedValue    *int
	CompletionValue *int
	QuestPoints     int
	// CompletionJingleID nil means the default jingle.
	CompletionJingleID *int
	// CompletionMessageColor "" means "081190".
	CompletionMessageColor string
	XPRewards              []XPReward
	// RewardItemID is given (forceAdd) on completion.
	RewardItemID    *int
	RewardItemLabel string
	OtherRewards    []string
	// RewardOrder is the scroll's group order after the
	// points ("xp", "item", "other"); nil is the default.
	RewardOrder []string
	// ScrollItemID / ScrollItemFunc pick the scroll's
	// reward picture; the func wins. Neither set falls
	// back to RewardItemID.
	ScrollItemID   *int
	ScrollItemFunc func(p *game.Player) (int, bool)
	// BuildJournal renders the journal lines for a
	// stage (the runtime resolves the stage, including
	// the quest list's stage-0 view). Nil renders none.
	BuildJournal func(p *game.Player, q *Quest, stage int, row *Row) []string
	// OnReward hands out the quest's rewards inside
	// complete(), after the points land.
	OnReward func(p *game.Player, q *Quest, opts CompleteOptions)
}

func (d *QuestDef) startedValue() int {
	if d.StartedValue != nil {
		return *d.StartedValue
	}
	return 1
}

func (d *QuestDef) completionValue() int {
	if d.CompletionValue != nil {
		return *d.CompletionValue
	}
	return 2
}

func (d *QuestDef) jingleID() int {
	if d.CompletionJingleID != nil {
		return *d.CompletionJingleID
	}
	return questCompleteJingle
}

func (d *QuestDef) messageColor() string {
	if d.CompletionMessageColor != "" {
		return d.CompletionMessageColor
	}
	return "081190"
}

// Quest is a registered quest's handle.
type Quest struct {
	def QuestDef
	rt  *runtime
}

// Key is the quest key ("dorics_quest").
func (q *Quest) Key() string { return q.def.Key }

// Name is the quest's display name.
func (q *Quest) Name() string { return q.def.Name }

// Def is the quest definition.
func (q *Quest) Def() *QuestDef { return &q.def }

// VarpValue is the varp value the client sees for a
// stage.
func (q *Quest) VarpValue(stage int, p *game.Player) int {
	if q.def.VarpValue != nil {
		return q.def.VarpValue(stage, p)
	}
	return stage
}

// VarbitValue is the varbit value for a stage.
func (q *Quest) VarbitValue(stage int, p *game.Player) int {
	if q.def.VarbitValue != nil {
		return q.def.VarbitValue(stage, p)
	}
	return q.VarpValue(stage, p)
}

// GetStage is the player's saved stage.
func (q *Quest) GetStage(p *game.Player) int {
	if p == nil {
		return 0
	}
	return attrInt(p.GetAttribute(stageAttribute(q.def.Key)))
}

// SetStage saves a stage, mirrors it to the client,
// emits quest:stage-changed, and refreshes the quest
// list.
func (q *Quest) SetStage(p *game.Player, value int) {
	if p == nil {
		return
	}
	p.SetAttribute(stageAttribute(q.def.Key), value)
	if sender := questSenderOf(p); sender != nil {
		if q.def.HasVarbit {
			sender.SendVarbit(q.def.VarbitID, q.VarbitValue(value, p))
		} else if q.def.HasVarp {
			sender.SendVarp(q.def.VarpID, q.VarpValue(value, p))
		}
	}
	q.rt.emitEvent("quest:stage-changed", &game.QuestStageChangedEvent{
		Player: p, Key: q.def.Key, Stage: value,
	})
	q.rt.refreshQuestList(p, false)
}

// IsStartedStage reports whether a stage counts as
// started.
func (q *Quest) IsStartedStage(stage int) bool { return stage >= q.def.startedValue() }

// IsCompleteStage reports whether a stage counts as
// complete.
func (q *Quest) IsCompleteStage(stage int) bool { return stage >= q.def.completionValue() }

// IsStarted reports whether the player has started.
func (q *Quest) IsStarted(p *game.Player) bool { return q.IsStartedStage(q.GetStage(p)) }

// IsComplete reports whether the player has completed.
func (q *Quest) IsComplete(p *game.Player) bool { return q.IsCompleteStage(q.GetStage(p)) }

// ExperienceWithheld reports whether the quest was
// completed with experience withheld: a post-quest XP
// claim pays nothing.
func (q *Quest) ExperienceWithheld(p *game.Player) bool {
	if p == nil {
		return false
	}
	for _, key := range withheldKeys(p) {
		if key == q.def.Key {
			return true
		}
	}
	return false
}

// Complete finishes the quest: stage, points, rewards,
// jingle, announcement, scroll, quest:completed — in TS
// order. Completing an already-complete quest is a
// no-op returning false.
func (q *Quest) Complete(p *game.Player, opts CompleteOptions) bool {
	if p == nil || q.IsComplete(p) {
		return false
	}
	if !opts.experience() && !q.ExperienceWithheld(p) {
		keys := append(withheldKeys(p), q.def.Key)
		value := make([]any, len(keys))
		for i, key := range keys {
			value[i] = key
		}
		p.SetAttribute(experienceWithheldAttribute, value)
	}
	q.SetStage(p, q.def.completionValue())

	points := attrInt(p.GetAttribute(questPointsAttribute)) + q.def.QuestPoints
	p.SetAttribute(questPointsAttribute, points)
	sender := questSenderOf(p)
	if sender != nil {
		sender.SendVarp(questPointsVarp, points)
	}

	if q.def.OnReward != nil {
		q.def.OnReward(p, q, opts)
	}
	if q.def.RewardItemID != nil {
		giveReward(p, *q.def.RewardItemID, 1)
	}
	if opts.scroll() && sender != nil {
		sender.SendJingle(q.def.jingleID(), 0)
	}
	if opts.announce() {
		p.SendMessage("Congratulations, you've completed a quest: <col=" +
			q.def.messageColor() + ">" + q.def.Name + "</col>")
	}
	if opts.scroll() {
		q.rt.showCompletedScroll(p, q, points)
	}
	q.rt.emitEvent("quest:completed", &game.QuestCompletedEvent{Player: p, Key: q.def.Key})
	return true
}

// withheldKeys reads the experience-withheld attribute
// ([]any after a save round-trip, []string in tests).
func withheldKeys(p *game.Player) []string {
	switch keys := p.GetAttribute(experienceWithheldAttribute).(type) {
	case []any:
		out := make([]string, 0, len(keys))
		for _, key := range keys {
			if s, ok := key.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return append([]string(nil), keys...)
	}
	return nil
}

// attrInt reads an attribute as an int (TS Number()|0:
// non-numeric and non-finite read 0).
func attrInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		return int(v)
	case uint:
		return int(v)
	case uint8:
		return int(v)
	case uint16:
		return int(v)
	case uint32:
		return int(v)
	case uint64:
		return int(v)
	case float32:
		return floatAttrInt(float64(v))
	case float64:
		return floatAttrInt(v)
	}
	return 0
}

func floatAttrInt(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return int(v)
}

// giveReward hands out a quest reward item: what fits
// goes in the inventory, the rest onto the floor under
// the player (forceAdd).
func giveReward(p *game.Player, itemID, amount int) {
	if p == nil || amount <= 0 {
		return
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	fit := inv.GetAddableAmount(game.NewItem(itemID, amount))
	if fit > 0 {
		inv.Add(game.NewItem(itemID, fit), true)
	}
	if fit < amount && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, amount-fit), p.Location(), p)
	}
}

// runtime is the quest system's shared state.
type runtime struct {
	api  *plugins.Api
	emit func(name string, payload any)

	quests []*Quest
	byKey  map[string]*Quest

	// Scene-quest content instances (their factories and
	// per-player scene state live on the instance).
	imp              *impCatcher
	goblin           *goblinDiplomacy
	xMarks           *xMarks
	princeAli        *princeAli
	restlessGhost    *restlessGhost
	romeoJuliet      *romeoJuliet
	blackKnights     *blackKnights
	ernest           *ernest
	pirates          *pirates
	shield           *shield
	ides             *idesOfMilk
	corsair          *corsairCurse
	demonSlayer      *demonSlayer
	misthalin        *misthalinMystery
	dragonSlayer     *dragonSlayer
	belowIceMountain *belowIceMountain
	treeGnomeVillage *treeGnomeVillage
	grandTree        *grandTree
	monkeyMadness    *monkeyMadness
	lostCity         *lostCity
	inAid            *inAidOfTheMyreque
	recruitment      *recruitmentDrive
	lostTribe        *lostTribe
	wanted           *wanted
	witchsHouse      *witchsHouse
	holyGrail        *holyGrail
	seaSlug          *seaSlug
	ragAndBoneManI   *ragAndBoneManI
	priestInPeril    *priestInPeril
	waterfallQuest   *waterfallQuest
	digSite          *digSite
	templeOfIkov     *templeOfIkov
	deathPlateau     *deathPlateau
	trollStronghold  *trollStronghold
	touristTrap      *touristTrap
	desertTreasure   *desertTreasure
	dwarfCannon      *dwarfCannonQuest

	// Seams, resolved at call time (installed by
	// cmd/server before Load / at world build).
	metadata *Metadata
	npcsFunc func() []*game.NPC
	npcName  func(id int, p *game.Player) string
	tasks    *game.TaskManager
	// transcripts reads one transcript page's record
	// (loadTranscripts(api)[page]); Goblin Diplomacy
	// builds its mid-quest menu from the start variant
	// and the page branches. Nil reads as no page.
	transcripts func(page string) *definition.TranscriptRecord
	// gamevals resolves a cache gameval name to its id
	// (CacheDefinitions.getNpcId/getLocId/getSeqId/
	// getVarbitId/getVarpId); kind is "npc", "loc",
	// "seq", "varbit" or "varp". Nil resolves nothing.
	gamevals func(kind, name string) (int, bool)
	// membersWorld is the world-definition members flag
	// (WorldDefinition.isMembersWorld()); defaults true
	// (the TS no-world fixture path).
	membersWorld bool
	// clipping reads one tile's clipping mask
	// (RegionManager.getClipping); Witch's House's Nora
	// sight rule reads the projectile-blocked bit. Nil
	// reads every tile as open, as getClipping does for
	// an unloaded region.
	clipping func(x, y, z int) int32

	mu        sync.Mutex
	loginHold map[*game.Player]bool // held -> refresh requested
	openBooks map[*game.Player]*openBookState
	sentMax   map[*game.Player]int
	overviews map[*game.Player]*Row
}

func newRuntime() *runtime {
	return &runtime{
		byKey:        make(map[string]*Quest),
		loginHold:    make(map[*game.Player]bool),
		sentMax:      make(map[*game.Player]int),
		overviews:    make(map[*game.Player]*Row),
		membersWorld: true,
	}
}

func (rt *runtime) emitEvent(name string, payload any) {
	if rt == nil || rt.emit == nil {
		return
	}
	rt.emit(name, payload)
}

// registerQuest registers one quest (registerQuest):
// persisted stage/points/withheld attributes and the
// handle. Widgets register once, before the quests.
func (rt *runtime) registerQuest(api *plugins.Api, def QuestDef) *Quest {
	if def.Key == "" || def.Name == "" {
		panic("registerQuest requires a key and name")
	}
	api.PersistAttribute(stageAttribute(def.Key), 0)
	api.PersistAttribute(questPointsAttribute, 0)
	api.PersistAttribute(experienceWithheldAttribute, []any{})
	quest := &Quest{def: def, rt: rt}
	rt.quests = append(rt.quests, quest)
	rt.byKey[def.Key] = quest
	return quest
}

// registeredQuests returns the registered quests in
// registration order.
func (rt *runtime) registeredQuests() []*Quest { return rt.quests }

// questByKey returns the quest registered under key.
func (rt *runtime) questByKey(key string) *Quest { return rt.byKey[key] }

// questNamed finds a quest by display name, ignoring
// case, a leading "The" and punctuation (questNamed).
func (rt *runtime) questNamed(name string) *Quest {
	wanted := plainQuestName(name)
	for _, quest := range rt.quests {
		if plainQuestName(quest.def.Name) == wanted {
			return quest
		}
	}
	return nil
}

// requestedQuest resolves a query's quest: an exact key
// when the query carries one, else the fuzzy name
// (requestedQuest). Unknown resolves nil: unanswered.
func (rt *runtime) requestedQuest(key string, hasKey bool, name string) *Quest {
	if hasKey {
		return rt.byKey[key]
	}
	if name == "" {
		return nil
	}
	return rt.questNamed(name)
}

// ---- answerers ----

func (rt *runtime) answerIsComplete(payload any) {
	switch req := payload.(type) {
	case *game.QuestStateRequest:
		if req == nil || req.Player == nil || req.Answered {
			return
		}
		if quest := rt.requestedQuest(req.Key, true, ""); quest != nil {
			req.Answered = true
			req.Complete = quest.IsComplete(req.Player)
		}
	case map[string]any:
		player, quest := rt.mapRequestQuest(req)
		if quest != nil && player != nil {
			req["complete"] = quest.IsComplete(player)
		}
	}
}

func (rt *runtime) answerIsStarted(payload any) {
	switch req := payload.(type) {
	case *game.QuestStateRequest:
		if req == nil || req.Player == nil || req.Answered {
			return
		}
		if quest := rt.requestedQuest(req.Key, true, ""); quest != nil {
			req.Answered = true
			req.Started = quest.IsStarted(req.Player)
		}
	case map[string]any:
		player, quest := rt.mapRequestQuest(req)
		if quest != nil && player != nil {
			req["started"] = quest.IsStarted(player)
		}
	}
}

func (rt *runtime) answerGetStage(payload any) {
	switch req := payload.(type) {
	case *game.QuestStageRequest:
		if req == nil || req.Player == nil || req.Answered {
			return
		}
		if quest := rt.requestedQuest(req.Key, true, ""); quest != nil {
			req.Answered = true
			req.Stage = quest.GetStage(req.Player)
		}
	case map[string]any:
		player, quest := rt.mapRequestQuest(req)
		if quest != nil && player != nil {
			req["stage"] = quest.GetStage(player)
		}
	}
}

// mapRequestQuest resolves a map payload's player and
// quest (the TS event shape: { player, key | name }).
func (rt *runtime) mapRequestQuest(req map[string]any) (*game.Player, *Quest) {
	player, _ := req["player"].(*game.Player)
	if rawKey, hasKey := req["key"]; hasKey {
		key, _ := rawKey.(string)
		return player, rt.requestedQuest(key, true, "")
	}
	name, _ := req["name"].(string)
	return player, rt.requestedQuest("", false, name)
}

// questShopVersionApplies reports whether a shop version
// named after a quest applies to the player
// (questShopVersionApplies): "(After X)" needs X
// complete, "(During X)" started-not-complete, "(Before
// X)" not complete, "(X)" complete.
func (rt *runtime) questShopVersionApplies(name string, p *game.Player) bool {
	match := questShopVersion.FindStringSubmatch(name)
	if match == nil {
		return false
	}
	quest := rt.questNamed(match[2])
	if quest == nil {
		return false
	}
	switch match[1] {
	case "Before":
		return !quest.IsComplete(p)
	case "During":
		return quest.IsStarted(p) && !quest.IsComplete(p)
	}
	return quest.IsComplete(p)
}

// pickQuestShopVersion answers npc-dialogue:shop: the
// first shop version the player's quest progress unlocks
// (pickQuestShopVersion).
func (rt *runtime) pickQuestShopVersion(payload any) {
	event, ok := payload.(*game.NpcDialogueShopEvent)
	if !ok || event == nil || event.Shop != nil || event.Player == nil {
		return
	}
	for _, name := range event.Shops {
		if rt.questShopVersionApplies(name, event.Player) {
			picked := name
			event.Shop = &picked
			return
		}
	}
}

// ---- login flow ----

// holdLoginQuestList holds quest list refreshes until
// the login bootstrap completes.
func (rt *runtime) holdLoginQuestList(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	rt.mu.Lock()
	rt.loginHold[event.Player] = false
	rt.mu.Unlock()
}

// loginHeaderStats sends the quest header stats at login
// (the character summary shows them without the list).
func (rt *runtime) loginHeaderStats(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	rt.sendQuestHeaderStats(event.Player)
}

// loginQuestVarps sends the quest varps at login.
func (rt *runtime) loginQuestVarps(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	rt.sendQuestVarps(event.Player)
}

// sendLoginQuestList runs at bootstrap-complete: restore
// the quest varps the bootstrap clobbered, then send the
// held quest list once if anything asked for it.
func (rt *runtime) sendLoginQuestList(payload any) {
	player := bootstrapPlayer(payload)
	if player == nil || player.IsBot {
		return
	}
	rt.mu.Lock()
	requested, held := rt.loginHold[player]
	delete(rt.loginHold, player)
	rt.mu.Unlock()
	rt.sendQuestVarps(player)
	if held && requested {
		rt.sendQuestList(player, true)
	}
}

// releaseLoginQuestList drops a login's hold and sent
// state at logout.
func (rt *runtime) releaseLoginQuestList(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	rt.mu.Lock()
	delete(rt.loginHold, event.Player)
	delete(rt.sentMax, event.Player)
	delete(rt.overviews, event.Player)
	rt.mu.Unlock()
}

// refreshQuestRequirements refreshes the list on level
// up (requirement colours re-render).
func (rt *runtime) refreshQuestRequirements(event *plugins.PlayerLevelUpEvent) {
	if event == nil || event.Player == nil {
		return
	}
	rt.refreshQuestList(event.Player, false)
}

// listRefresh answers quest:list-refresh (the side
// journal asks when the quest tab mounts).
func (rt *runtime) listRefresh(payload any) {
	player := bootstrapPlayer(payload)
	if player == nil {
		if req, ok := payload.(map[string]any); ok {
			player, _ = req["player"].(*game.Player)
		}
	}
	if player != nil {
		rt.refreshQuestList(player, true)
	}
}

// bootstrapPlayer reads the player:bootstrap-complete
// payload (*game.Player; the sailing precedent).
func bootstrapPlayer(payload any) *game.Player {
	switch event := payload.(type) {
	case *game.Player:
		return event
	case game.Player:
		return &event
	}
	return nil
}

// sendQuestVarps sends each quest's saved stage in its
// varp/varbit (sendQuestVarps): stage 0 is sent too,
// because the login bootstrap clobbers shared varps.
func (rt *runtime) sendQuestVarps(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	for _, quest := range rt.quests {
		if quest.def.HasVarbit {
			sender.SendVarbit(quest.def.VarbitID, quest.VarbitValue(quest.GetStage(p), p))
			continue
		}
		if !quest.def.HasVarp || quest.def.VarpID < 0 {
			continue
		}
		sender.SendVarp(quest.def.VarpID, quest.VarpValue(quest.GetStage(p), p))
	}
}

// ---- transcripts ----

// startTranscript plays one variant of a transcript page
// for the player (startTranscript): false when the
// page/variant is missing. The NPC definition name
// resolves through the installed seam (TS
// NpcDefinition.forId(npcId).getName()).
func (rt *runtime) startTranscript(p *game.Player, npcID int, page, variant string, npc *game.NPC) bool {
	return rt.startTranscriptSelect(p, npcID, page, variant, npc, nil)
}

// startTranscriptSelect is startTranscript with a step
// transform (startTranscript's steps argument): selectFn
// narrows the resolved variant's steps before playback
// (Rune Mysteries resumes a conversation after a
// hand-over step). DefinitionID carries the NPC id so
// bare NPC steps speak with the right chathead.
func (rt *runtime) startTranscriptSelect(p *game.Player, npcID int, page, variant string, npc *game.NPC, selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	if p == nil {
		return false
	}
	request := &game.StartNamedRequest{
		Player:          p,
		NPC:             npc,
		NPCID:           npcID,
		HasNPCID:        true,
		DefinitionName:  rt.npcDefinitionName(npcID, p),
		DefinitionID:    npcID,
		Variant:         variant,
		VariantPage:     page,
		HasVariant:      true,
		VariantIsObject: true,
		Select:          selectFn,
		Exact:           true,
	}
	rt.emitEvent("npc-dialogue:start", request)
	return request.Handled
}

// npcDefinitionName resolves an NPC id's definition name
// through the seam; "" when unresolved.
func (rt *runtime) npcDefinitionName(id int, p *game.Player) string {
	if rt.npcName == nil {
		return ""
	}
	return rt.npcName(id, p)
}

// findNPC finds a live NPC by id within distance tiles
// of the player (the Doric animation scan).
func (rt *runtime) findNPC(p *game.Player, id, distance int) *game.NPC {
	if rt.npcsFunc == nil || p == nil {
		return nil
	}
	for _, npc := range rt.npcsFunc() {
		if npc != nil && npc.ID == id && npc.Location().IsWithinDistance(p.Location(), distance) {
			return npc
		}
	}
	return nil
}

// transcriptRecord returns one transcript page's
// record through the installed seam, or nil.
func (rt *runtime) transcriptRecord(page string) *definition.TranscriptRecord {
	if rt == nil || rt.transcripts == nil {
		return nil
	}
	return rt.transcripts(page)
}

// gamevalID resolves a cache gameval name to its id
// through the installed seam; false when unresolved.
func (rt *runtime) gamevalID(kind, name string) (int, bool) {
	if rt == nil || rt.gamevals == nil {
		return 0, false
	}
	return rt.gamevals(kind, name)
}

// taskManager returns the task manager to schedule on:
// the hub's first, else the installed fallback.
func (rt *runtime) taskManager() *game.TaskManager {
	if rt.api != nil {
		if tm := rt.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return rt.tasks
}
