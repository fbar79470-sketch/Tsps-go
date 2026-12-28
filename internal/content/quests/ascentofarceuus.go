package quests

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Ascent of Arceuus (AscentOfArceuus.Quest.js, 857
// lines, members). The words come from the "The Ascent of
// Arceuus" transcript page; this file supplies the variant
// selectors for Mori, Councillor Andrews, the Tower Mages,
// Asteros Arceuus, the three Tasakaal and Lord Trobin
// Arceuus, the requirements gate, the Tower of Magic soul
// fight, the ancient-grave tracking trail, the trapped
// soul, the Dark Altar device and the completion.
//
// Stages (varbit 7856 "arcquest" of varp 2071): 1 accepted
// the search from Mori, 2 told Councillor Andrews, 3 Mori
// sent me to Lord Arceuus in the Tower of Magic, 4 entered
// the Tower (5 Tormented Souls), 5 souls dealt with,
// Asteros upstairs, 6 Asteros sent me to the Tasakaal at
// Mount Karuulm, 7 the Tasakaal are talking (transient),
// 8 task given: free the trapped soul, 9 grave inspected,
// tracks found, 10 the trapped soul has jumped out, 11
// trapped soul freed, 12 Tasakaal revealed the device
// (its rock in varbit 7865), 13 device smashed, 14
// complete. Requirements: Client of Kourend and 12 Hunter
// (not boostable). Rewards: 1 QP, 2,000 coins, 1,500
// Hunter XP, 500 Runecraft XP and the A Dark Disposition
// page for Kharedst's memoirs.
//
// Gaps/approximations (upstream's, kept): the tracking
// segment is six Inspect clicks on the trail's Tree stump
// / Bush / Plant multi-locs (34621-34625) in path order,
// each revealing the next footprint varbit (7859-7864);
// the per-stop search messages are not in the transcript,
// so a short neutral line is sent. The device rock is
// picked at random (varbit 7865); inspecting the other
// three rocks finds nothing. The Tormented Soul fight is
// five owner-only spawns placed in the tower when the
// Tower Mage lets you in; the kill count is persisted so
// a relog resumes rather than resets. The tower doors
// (33570/33572) pass the player through once inside the
// quest (stage >= 4); at stage 3 the door click starts
// the Tower Mage's entry prompt, earlier stages are
// refused. Lord Trobin is only owner-spawned at stage
// >= 13 (his talkable id 8505); Andrews and Asteros use
// their canonical world transforms. Mount Karuulm travel
// uses the shared elevator/cave-exit loc-teleport rows;
// this quest does not move the player there. A lost A
// Dark Disposition page is replaced by Lord Trobin's
// lost-page branch only before varbit 7917 records it in
// the memoir. The "ghost busting" overhead shouts are not
// played; a Tower Mage talked to during the fight says
// the one-line ghost-busting variant instead.

const (
	aoaPage      = "The Ascent of Arceuus"
	aoaStartHook = "quest:the-ascent-of-arceuus:start"
	aoaCoKKey    = "client_of_kourend"
	aoaAKDKey    = "a_kingdom_divided"
	// A Kingdom Divided's Lord Arceuus favour window owns
	// the shared Tasakaal.
	aoaAKDStageMeeting = 122
	aoaAKDStageAccord  = 138

	aoaVarpID             = 2071 // arcquest_main
	aoaStageVarbit        = 7856 // arcquest, bits 0-5
	aoaDeviceVarbit       = 7865 // arcquest_device_location
	aoaMemoirArcVarbit    = 7917 // kourend_diary_arc_teleport
	aoaHunterReq          = 12
	aoaSoulCount          = 5
	aoaNoReqConditionID   = "N4RBsP"
	aoaHasReqConditionID  = "1lc8lO"
	aoaEnterTowerActionID = "l8anSu"
	aoaEnterTowerVariant  = "a-death-entering-the-tower-of-magic"
	aoaDeviceSmashMsgID   = "mMumh3"
	aoaCompleteActionID   = "vkpouM"
	aoaNonQuestActionID   = "3FLk-6"
	aoaLostPageVariant    = "if-the-player-lost-the-memoir-page-before-using-it-on-the-memoir"
	aoaLostPageGiftLine   = "Thank you for helping our people. Please accept these gifts, they are the least you deserve."

	aoaStageStarted         = 1
	aoaStageAndrews         = 2
	aoaStageMoriReturned    = 3
	aoaStageTower           = 4
	aoaStageSoulsCleared    = 5
	aoaStageAsteros         = 6
	aoaStageTasakaal        = 7
	aoaStageGrave           = 8
	aoaStageTracking        = 9
	aoaStageSoulFound       = 10
	aoaStageSoulFreed       = 11
	aoaStageDevice          = 12
	aoaStageDeviceDestroyed = 13
	aoaStageComplete        = 14

	aoaMoriID          = 8501 // NpcIdentifiers.MORI
	aoaMoriPostID      = 8502 // NpcIdentifiers.MORI_2
	aoaTowerMageID     = 7052 // guards the tower doors
	aoaKaalXilDarID    = 8604
	aoaTrobinID        = 8505 // LORD_TROBIN_ARCEUUS_2, talkable
	aoaTrappedSoulID   = 8514
	aoaCoinsID         = 995
	aoaDarkDispositID  = 21770 // A_DARK_DISPOSITION
	aoaMemoirsID       = 21760
	aoaGraveMultilocID = 34602

	aoaTrailAttr      = "quest.the_ascent_of_arceuus.trail"
	aoaSoulsAttr      = "quest.the_ascent_of_arceuus.souls"
	aoaDeviceAttr     = "quest.the_ascent_of_arceuus.device"
	aoaMemoirPageAttr = "quest.the_ascent_of_arceuus.memoir-page"
)

var aoaTrailVarbits = []int{7859, 7860, 7861, 7862, 7863, 7864}

var aoaMoriIDs = map[int]bool{aoaMoriID: true, aoaMoriPostID: true}
var aoaAndrewsIDs = map[int]bool{10926: true, 11152: true}
var aoaTowerMageIDs = map[int]bool{
	7052: true, 8507: true, 8508: true, 8509: true, 8510: true, 8511: true,
}
var aoaAsterosIDs = map[int]bool{10889: true, 10978: true, 10979: true}
var aoaTasakaalIDs = map[int]bool{8602: true, 8603: true, 8604: true}
var aoaTrobinIDs = map[int]bool{8504: true, 8505: true, 10961: true, 10962: true}
var aoaTormentedSoulIDs = map[int]bool{8512: true, 8513: true}
var aoaMemoirsIDs = map[int]bool{21760: true, 21761: true}
var aoaTowerDoorIDs = map[int]bool{33570: true, 33572: true}
var aoaTrailMultilocIDs = map[int]bool{
	34621: true, 34622: true, 34623: true, 34624: true, 34625: true,
}
var aoaRocksMultilocIDs = map[int]bool{34626: true, 34627: true}

type aoaTrailStop struct {
	id, x, y int
}

// The QH inspectTrack1..6 route tiles, using the 2x2
// objects' cache origins.
var aoaTrailStops = []aoaTrailStop{
	{34622, 1335, 3743}, // track 1 bush
	{34623, 1317, 3750}, // track 2 plant
	{34623, 1305, 3750}, // track 3 plant
	{34621, 1287, 3750}, // track 4 tree stump
	{34624, 1285, 3737}, // track 5 plant2
	{34625, 1281, 3725}, // track 6 final plant
}

var aoaTowerInterior = game.Location{X: 1589, Y: 3819, Z: 0}
var aoaTrobinTile = game.Location{X: 1577, Y: 3821, Z: 1}
var aoaTrappedSoulTile = game.Location{X: 1281, Y: 3724, Z: 0}

var aoaSoulSpawns = []game.Location{
	{X: 1580, Y: 3815, Z: 0},
	{X: 1582, Y: 3825, Z: 0},
	{X: 1585, Y: 3812, Z: 0},
	{X: 1587, Y: 3827, Z: 0},
	{X: 1590, Y: 3816, Z: 0},
}

// The four placed Dark Altar rocks; varbit 7865 picks
// which holds the device.
var aoaDeviceRockTiles = []game.Location{
	{X: 1706, Y: 3888, Z: 0}, // 34626
	{X: 1713, Y: 3892, Z: 0}, // 34626
	{X: 1713, Y: 3875, Z: 0}, // 34627
	{X: 1722, Y: 3881, Z: 0}, // 34627
}

type ascentOfArceuus struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// tracked holds the owner-only quest NPCs by key
	// ("trobin", "soul-<n>", "trapped").
	tracked map[*game.Player]map[string]*game.NPC
}

func (a *ascentOfArceuus) meetsRequirements(p *game.Player) bool {
	return k132aQuestComplete(a.rt, p, aoaCoKKey) &&
		p.Skills().MaxLevel(game.SkillHunter) >= aoaHunterReq
}

func (a *ascentOfArceuus) trailProgress(p *game.Player) int {
	return p81Attr(p, aoaTrailAttr)
}

func (a *ascentOfArceuus) soulsKilled(p *game.Player) int {
	return p81Attr(p, aoaSoulsAttr)
}

func (a *ascentOfArceuus) deviceLocation(p *game.Player) int {
	value := p81Attr(p, aoaDeviceAttr)
	if value < 0 || value >= len(aoaDeviceRockTiles) {
		return 0
	}
	return value
}

func (a *ascentOfArceuus) pageAddedToMemoir(p *game.Player) bool {
	if p81Attr(p, aoaMemoirPageAttr) == 1 {
		return true
	}
	sender := questSenderOf(p)
	return sender != nil && sender.GetVarbit(aoaMemoirArcVarbit) != 0
}

func (a *ascentOfArceuus) pageAwaitingPickup(p *game.Player) bool {
	manager := a.api.GetItemOnGroundManager()
	if manager == nil {
		return false
	}
	for _, ground := range manager.Items() {
		if ground != nil && !ground.PendingRemoval &&
			ground.Owner == p.Username && ground.ItemID == aoaDarkDispositID {
			return true
		}
	}
	return false
}

// lostPagePending: the canonical lost-page branch applies
// only before the page is added to the memoir.
func (a *ascentOfArceuus) lostPagePending(p *game.Player) bool {
	return a.quest.GetStage(p) >= aoaStageComplete &&
		!k132aOwns(p, aoaDarkDispositID) &&
		!a.pageAwaitingPickup(p) &&
		k132aOwns(p, aoaMemoirsID) &&
		!a.pageAddedToMemoir(p)
}

func (a *ascentOfArceuus) setTrailVarbits(p *game.Player, progress int) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	for index, varbit := range aoaTrailVarbits {
		value := 0
		if index < progress {
			value = 1
		}
		sender.SendVarbit(varbit, value)
	}
}

func (a *ascentOfArceuus) trailVarbitCount(p *game.Player) int {
	if a.quest.IsComplete(p) || a.quest.GetStage(p) < aoaStageTracking {
		return 0
	}
	count := a.trailProgress(p) + 1
	if count > len(aoaTrailVarbits) {
		count = len(aoaTrailVarbits)
	}
	return count
}

func (a *ascentOfArceuus) syncVarbits(p *game.Player) {
	a.setTrailVarbits(p, a.trailVarbitCount(p))
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	if a.quest.GetStage(p) >= aoaStageDevice {
		sender.SendVarbit(aoaDeviceVarbit, a.deviceLocation(p))
	}
	if p81Attr(p, aoaMemoirPageAttr) == 1 {
		sender.SendVarbit(aoaMemoirArcVarbit, 1)
	}
}

// ---- owner-only NPCs ----

func (a *ascentOfArceuus) ensureTracked(p *game.Player, key string, id int, loc game.Location) *game.NPC {
	tracked := a.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		a.tracked[p] = tracked
	}
	if npc := tracked[key]; npc != nil {
		return npc
	}
	npc := k132aSpawnOwner(a.api, id, loc, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (a *ascentOfArceuus) removeTracked(p *game.Player, key string) {
	tracked := a.tracked[p]
	npc := tracked[key]
	if npc == nil {
		return
	}
	a.api.RemoveNpc(npc)
	delete(tracked, key)
}

func (a *ascentOfArceuus) removeSouls(p *game.Player) {
	for key := range a.tracked[p] {
		if len(key) > 5 && key[:5] == "soul-" {
			a.removeTracked(p, key)
		}
	}
}

func (a *ascentOfArceuus) clearNpcs(p *game.Player) {
	for _, npc := range a.tracked[p] {
		a.api.RemoveNpc(npc)
	}
	delete(a.tracked, p)
}

func (a *ascentOfArceuus) spawnSouls(p *game.Player) {
	for index := a.soulsKilled(p); index < aoaSoulCount; index++ {
		id := 8512
		if index%2 == 1 {
			id = 8513
		}
		a.ensureTracked(p, "soul-"+string(rune('0'+index)), id, aoaSoulSpawns[index])
	}
}

// syncNpcs keeps the owner-only quest NPCs in step with
// the stage. The placed 7375 parent becomes canonical
// post-quest Mori 8502 at stage 14, so Mori is never
// spawned here.
func (a *ascentOfArceuus) syncNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	stage := a.quest.GetStage(p)
	if stage >= aoaStageDeviceDestroyed {
		a.ensureTracked(p, "trobin", aoaTrobinID, aoaTrobinTile)
	} else {
		a.removeTracked(p, "trobin")
	}
	if stage == aoaStageTower {
		a.spawnSouls(p)
	} else {
		a.removeSouls(p)
	}
	if stage == aoaStageSoulFound {
		a.ensureTracked(p, "trapped", aoaTrappedSoulID, aoaTrappedSoulTile)
	} else {
		a.removeTracked(p, "trapped")
	}
}

// ---- dialogue ----

func (a *ascentOfArceuus) selectMoriVariant(stage int, p *game.Player) string {
	switch {
	case stage <= 0:
		return "a-death-talking-to-mori"
	case stage == aoaStageStarted:
		return "a-death-talking-to-mori-talking-to-mori-again"
	case stage == aoaStageAndrews:
		return "a-death-returning-to-mori"
	case stage >= aoaStageComplete:
		if k132aQuestComplete(a.rt, p, aoaAKDKey) {
			return "standard-dialogue-after-a-kingdom-divided"
		}
		return "standard-dialogue-after-the-ascent-of-arceuus"
	default:
		return "a-death-returning-to-mori-talking-to-mori-again"
	}
}

func aoaTowerMageVariant(stage int) string {
	switch {
	case stage == aoaStageMoriReturned:
		return aoaEnterTowerVariant
	case stage == aoaStageTower:
		return "a-death-entering-the-tower-of-magic-ghost-busting"
	case stage == aoaStageSoulsCleared:
		return "a-death-entering-the-tower-of-magic-post-ghost-bust"
	case stage >= aoaStageAsteros:
		return "after-the-ascent-of-arceuus"
	}
	return ""
}

func (a *ascentOfArceuus) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, npcID := ctx.Player, ctx.NpcID
	stage := a.quest.GetStage(player)
	switch {
	case aoaMoriIDs[npcID]:
		return plugins.DialogueVariant(a.selectMoriVariant(stage, player))
	case aoaAndrewsIDs[npcID]:
		switch stage {
		case aoaStageStarted:
			return plugins.DialogueVariant("a-death-talking-to-councillor-andrews")
		case aoaStageAndrews:
			return plugins.DialogueVariant("a-death-talking-to-councillor-andrews-talking-to-councillor-andrews-again")
		}
		return nil
	case aoaTowerMageIDs[npcID]:
		return plugins.DialogueVariant(aoaTowerMageVariant(stage))
	case aoaAsterosIDs[npcID]:
		switch {
		case stage == aoaStageSoulsCleared:
			return plugins.DialogueVariant("a-death-talking-to-asteros-arceuus")
		case stage >= aoaStageAsteros && stage <= aoaStageDevice:
			return plugins.DialogueVariant("a-death-talking-to-asteros-arceuus-talking-to-asteros-again")
		case stage == aoaStageDeviceDestroyed:
			return plugins.DialogueVariant("finishing-up-talking-to-asteros")
		}
		return nil
	case aoaTasakaalIDs[npcID]:
		// A Kingdom Divided's meeting-to-accord window owns
		// the shared Tasakaal.
		akdStage := k132aQuestStage(a.rt, player, aoaAKDKey)
		if stage >= aoaStageDevice && akdStage >= aoaAKDStageMeeting && akdStage < aoaAKDStageAccord {
			return nil
		}
		switch {
		case stage == aoaStageAsteros || stage == aoaStageTasakaal:
			return plugins.DialogueVariant("the-tasakaal-first-encounter")
		case stage > aoaStageTasakaal && stage <= aoaStageSoulFound:
			return plugins.DialogueVariant("the-tasakaal-first-encounter-talking-to-the-tasakaal-again")
		case stage == aoaStageSoulFreed:
			return plugins.DialogueVariant("the-tasakaal-returning-to-the-tasakaal-after-freeing-the-trapped-soul")
		case stage >= aoaStageDevice && stage < aoaStageComplete:
			return plugins.DialogueVariant("the-tasakaal-returning-to-the-tasakaal-after-freeing-the-trapped-soul-talking-to-the-tasakaal-again")
		case stage >= aoaStageComplete:
			if npcID == aoaKaalXilDarID {
				// A Kingdom Divided has its own post-quest line
				// for Kaal-Xil-Dar and owns him only in its
				// 122-137 window, so the Ascent yields it there.
				if k132aQuestComplete(a.rt, player, aoaAKDKey) {
					return plugins.DialogueVariant("after-a-kingdom-divided")
				}
				return plugins.DialogueVariant("after-the-ascent-of-arceuus")
			}
			return plugins.DialogueVariant("the-tasakaal-returning-to-the-tasakaal-after-freeing-the-trapped-soul-talking-to-the-tasakaal-again")
		}
		return nil
	case aoaTrobinIDs[npcID]:
		if stage == aoaStageDeviceDestroyed {
			return plugins.DialogueVariant("finishing-up-talking-to-lord-arceuus")
		}
		if a.lostPagePending(player) {
			return plugins.DialogueVariant(aoaLostPageVariant)
		}
		return nil
	}
	return nil
}

func (a *ascentOfArceuus) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !aoaMoriIDs[event.NpcID] {
		return nil
	}
	switch event.StepID {
	case aoaNoReqConditionID:
		return p81Answer(!a.meetsRequirements(event.Player))
	case aoaHasReqConditionID:
		return p81Answer(a.meetsRequirements(event.Player))
	}
	return nil
}

func (a *ascentOfArceuus) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != aoaStartHook || !aoaMoriIDs[event.NPCID] {
		return
	}
	if a.quest.GetStage(event.Player) == 0 && a.meetsRequirements(event.Player) {
		a.quest.SetStage(event.Player, aoaStageStarted)
	}
}

func (a *ascentOfArceuus) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !aoaAndrewsIDs[event.NPCID] {
		return
	}
	if event.Option == "There's been a death in Arceuus." &&
		a.quest.GetStage(event.Player) == aoaStageStarted {
		a.quest.SetStage(event.Player, aoaStageAndrews)
	}
}

// handleLine: stage hops that are only scripted as
// dialogue lines, keyed off the wiki text.
func (a *ascentOfArceuus) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, text := event.Player, event.NPCID, event.Text
	stage := a.quest.GetStage(player)
	switch {
	case aoaMoriIDs[npcID] && stage == aoaStageAndrews &&
		text == "He'll be in the Tower of Magic, north west of here.":
		a.quest.SetStage(player, aoaStageMoriReturned)
	case aoaAsterosIDs[npcID] && stage == aoaStageSoulsCleared &&
		text == "Thank you friend. You'll find Mount Karuulm on the other side of Lovakengj. Please hurry.":
		a.quest.SetStage(player, aoaStageAsteros)
		a.syncNpcs(player)
	case aoaTrobinIDs[npcID] && text == aoaLostPageGiftLine && a.lostPagePending(player):
		giveReward(player, aoaDarkDispositID, 1)
	case aoaTasakaalIDs[npcID] && stage == aoaStageAsteros && text == "Human.":
		a.quest.SetStage(player, aoaStageTasakaal)
	case aoaTasakaalIDs[npcID] && stage == aoaStageTasakaal &&
		text == "Free this soul. In return, we will provide our help.":
		a.quest.SetStage(player, aoaStageGrave)
	case aoaTasakaalIDs[npcID] && stage == aoaStageSoulFreed && text == "Find it. Destroy it.":
		player.SetAttribute(aoaDeviceAttr, p81RandInt(len(aoaDeviceRockTiles)))
		a.quest.SetStage(player, aoaStageDevice)
		a.syncVarbits(player)
		a.syncNpcs(player)
	}
}

func (a *ascentOfArceuus) enterTower(p *game.Player) {
	if a.quest.GetStage(p) != aoaStageMoriReturned {
		return
	}
	p.SetAttribute(aoaSoulsAttr, 0)
	p81Move(p, aoaTowerInterior)
	a.quest.SetStage(p, aoaStageTower)
	a.syncNpcs(p)
}

func (a *ascentOfArceuus) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch {
	case event.StepID == aoaEnterTowerActionID && aoaTowerMageIDs[event.NPCID]:
		event.Handled = true
		a.enterTower(player)
	case event.StepID == aoaDeviceSmashMsgID && aoaTasakaalIDs[event.NPCID]:
		// Leave the event unhandled so the wiki smash
		// message plays.
		if a.quest.GetStage(player) == aoaStageDevice {
			a.quest.SetStage(player, aoaStageDeviceDestroyed)
			a.syncNpcs(player)
		}
	case event.StepID == aoaCompleteActionID && aoaTrobinIDs[event.NPCID]:
		event.Handled = true
		if a.quest.GetStage(player) == aoaStageDeviceDestroyed && !a.quest.IsComplete(player) {
			a.quest.Complete(player, CompleteOptions{})
			a.syncNpcs(player)
			a.syncVarbits(player) // clears the trail varbits at 14
		}
	case event.StepID == aoaNonQuestActionID && aoaTrobinIDs[event.NPCID]:
		event.Handled = true
		event.End = true
	}
}

// ---- objects ----

// stepThrough mirrors the player to the tile past a door
// tile (the object blocks walking).
func aoaStepThrough(p *game.Player, location game.Location) {
	current := p.Location()
	dx := current.X - location.X
	dy := current.Y - location.Y
	destination := current
	if absInt(dx) >= absInt(dy) {
		step := 1
		if dx < 0 {
			step = -1
		}
		destination = game.Location{X: location.X - step, Y: location.Y, Z: current.Z}
	} else {
		step := 1
		if dy < 0 {
			step = -1
		}
		destination = game.Location{X: location.X, Y: location.Y - step, Z: current.Z}
	}
	p81Move(p, destination)
}

func (a *ascentOfArceuus) inspectGrave(event *plugins.ObjectInteractionEvent) {
	player := event.Player
	event.Handled = true
	if a.quest.GetStage(player) != aoaStageGrave {
		return
	}
	player.SetAttribute(aoaTrailAttr, 0)
	a.setTrailVarbits(player, 1) // the grave reveals the first footprints
	a.quest.SetStage(player, aoaStageTracking)
	player.SendMessage("You inspect the grave and find tracks leading away.")
}

func (a *ascentOfArceuus) inspectTrail(event *plugins.ObjectInteractionEvent) {
	player := event.Player
	event.Handled = true
	if a.quest.GetStage(player) != aoaStageTracking {
		return
	}
	progress := a.trailProgress(player)
	if progress >= len(aoaTrailStops) {
		return
	}
	expected := aoaTrailStops[progress]
	if event.ObjectID != expected.id ||
		event.Location.X != expected.x || event.Location.Y != expected.y {
		return
	}
	next := progress + 1
	player.SetAttribute(aoaTrailAttr, next)
	count := next + 1
	if count > len(aoaTrailVarbits) {
		count = len(aoaTrailVarbits)
	}
	a.setTrailVarbits(player, count)
	if next < len(aoaTrailStops) {
		player.SendMessage("You search around and spot more tracks.")
		return
	}
	a.quest.SetStage(player, aoaStageSoulFound)
	a.syncNpcs(player)
	player.SendMessage("A trapped soul that was lurking in the plants jumps out and attacks you!")
}

func (a *ascentOfArceuus) inspectRocks(event *plugins.ObjectInteractionEvent) {
	player := event.Player
	event.Handled = true
	if a.quest.GetStage(player) != aoaStageDevice {
		return
	}
	target := aoaDeviceRockTiles[a.deviceLocation(player)]
	if event.Location.X == target.X && event.Location.Y == target.Y {
		a.rt.startTranscript(player, aoaKaalXilDarID, aoaPage,
			"the-tasakaal-smashing-the-device", nil)
		return
	}
	player.SendMessage("You inspect the rocks but find nothing unusual.")
}

func (a *ascentOfArceuus) passDoor(event *plugins.ObjectInteractionEvent) {
	player := event.Player
	event.Handled = true
	stage := a.quest.GetStage(player)
	switch {
	case stage >= aoaStageTower:
		aoaStepThrough(player, event.Location)
	case stage == aoaStageMoriReturned:
		// The Tower Mage guards the door; clicking it starts
		// their entry prompt.
		a.rt.startTranscript(player, aoaTowerMageID, aoaPage, aoaEnterTowerVariant, nil)
	default:
		player.SendMessage("The Tower of Magic is off limits.")
	}
}

func (a *ascentOfArceuus) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	switch {
	case event.ObjectID == aoaGraveMultilocID:
		a.inspectGrave(event)
	case aoaTrailMultilocIDs[event.ObjectID]:
		a.inspectTrail(event)
	case aoaRocksMultilocIDs[event.ObjectID]:
		a.inspectRocks(event)
	case aoaTowerDoorIDs[event.ObjectID]:
		a.passDoor(event)
	}
}

func (a *ascentOfArceuus) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[aoaDarkDispositID] ||
		!(aoaMemoirsIDs[event.UsedItemID] || aoaMemoirsIDs[event.UsedWithItemID]) {
		return
	}
	player := event.Player
	if a.pageAddedToMemoir(player) {
		return
	}
	event.Handled = true
	p81Delete(player, aoaDarkDispositID, 1)
	player.SetAttribute(aoaMemoirPageAttr, 1)
	if sender := questSenderOf(player); sender != nil {
		sender.SendVarbit(aoaMemoirArcVarbit, 1)
	}
	player.SendMessage("You add an entry to Kharedst's Memoirs.")
}

// ---- deaths, login, journal ----

func (a *ascentOfArceuus) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	player := event.Killer
	if event.NpcID == aoaTrappedSoulID {
		if a.quest.GetStage(player) != aoaStageSoulFound {
			return
		}
		a.removeTracked(player, "trapped")
		a.quest.SetStage(player, aoaStageSoulFreed)
		a.syncNpcs(player)
		return
	}
	if !aoaTormentedSoulIDs[event.NpcID] || a.quest.GetStage(player) != aoaStageTower {
		return
	}
	tracked := a.tracked[player]
	matched := false
	for key, npc := range tracked {
		if npc == event.NPC {
			delete(tracked, key)
			matched = true
			break
		}
	}
	if !matched {
		for key := range tracked {
			if len(key) > 5 && key[:5] == "soul-" {
				delete(tracked, key)
				break
			}
		}
	}
	killed := a.soulsKilled(player) + 1
	player.SetAttribute(aoaSoulsAttr, killed)
	if killed >= aoaSoulCount {
		a.removeSouls(player)
		a.quest.SetStage(player, aoaStageSoulsCleared)
		a.syncNpcs(player)
	}
}

func (a *ascentOfArceuus) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= aoaStageComplete {
		return []string{
			"<str>Thana, a citizen of Arceuus, died when the Dark Altar</str>",
			"<str>failed. I helped the Tasakaal free a trapped soul and they</str>",
			"<str>revealed a device was redirecting the Altar's power.</str>",
			"<str>I destroyed it and saved the people of Arceuus.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Mori</col> in",
			"<col=800000>Arceuus</col>.",
			"",
			"I must have completed <col=800000>Client of Kourend</col> and",
			"have level 12 <col=800000>Hunter</col>.",
		}
	}
	lines := []string{
		"<str>Mori's friend Thana has died in Arceuus, something that</str>",
		"<str>should be impossible for her immortal people.</str>",
		"",
	}
	switch {
	case stage == aoaStageStarted:
		lines = append(lines, "I should let <col=800000>Councillor Andrews</col> in",
			"<col=800000>Kourend Castle</col> know what has happened.")
	case stage == aoaStageAndrews:
		lines = append(lines, "<str>The Council won't help. I should tell Mori.</str>",
			"", "I should speak to <col=800000>Mori</col> again.")
	case stage == aoaStageMoriReturned:
		lines = append(lines, "<str>The Council won't help.</str>",
			"", "Mori suggested speaking to <col=800000>Lord Arceuus</col>",
			"in the <col=800000>Tower of Magic</col>.")
	case stage == aoaStageTower:
		lines = append(lines, "I entered the <col=800000>Tower of Magic</col>. I should",
			"deal with the <col=800000>tormented souls</col> and head upstairs.")
	case stage == aoaStageSoulsCleared:
		lines = append(lines, "The tormented souls are dealt with. I should speak to",
			"<col=800000>Asteros Arceuus</col> upstairs.")
	case stage == aoaStageAsteros:
		lines = append(lines, "Asteros asked me to find the <col=800000>Tasakaal</col> at",
			"<col=800000>Mount Karuulm</col>.")
	case stage <= aoaStageGrave:
		lines = append(lines, "The <col=800000>Tasakaal</col> will help Arceuus if I free a",
			"<col=800000>trapped soul</col> from a grave by the Battlefront.")
	case stage == aoaStageTracking:
		lines = append(lines, "I found tracks at the <col=800000>ancient grave</col>.",
			"I should follow them.")
	case stage == aoaStageSoulFound:
		lines = append(lines, "A <col=800000>trapped soul</col> jumped out of the plants.",
			"I should free it.")
	case stage == aoaStageSoulFreed:
		lines = append(lines, "I freed the trapped soul. I should return to the",
			"<col=800000>Tasakaal</col>.")
	case stage == aoaStageDevice:
		lines = append(lines, "The <col=800000>Tasakaal</col> found that a device is",
			"redirecting the <col=800000>Dark Altar's</col> power. I should",
			"find and destroy it.")
	default:
		lines = append(lines, "I destroyed the device. I should tell <col=800000>Asteros</col>,",
			"then speak to <col=800000>Lord Trobin Arceuus</col>.")
	}
	return lines
}

func aoaReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillHunter, 1500)
	p.Skills().AddExperiences(game.SkillRunecrafting, 500)
	giveReward(p, aoaCoinsID, 2000)
}

func (a *ascentOfArceuus) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	a.syncNpcs(event.Player)
	a.syncVarbits(event.Player)
	a.rt.refreshQuestList(event.Player, false)
}

func (a *ascentOfArceuus) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	a.clearNpcs(event.Player)
}

func (a *ascentOfArceuus) handleZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	a.syncNpcs(event.Player)
}

func (a *ascentOfArceuus) handleBootstrap(payload any) {
	if player := bootstrapPlayer(payload); player != nil {
		a.syncVarbits(player)
	}
}

func registerAscentOfArceuus(rt *runtime, api *plugins.Api) *ascentOfArceuus {
	a := &ascentOfArceuus{
		rt: rt, api: api,
		tracked: map[*game.Player]map[string]*game.NPC{},
	}
	api.PersistAttribute(aoaTrailAttr)
	api.PersistAttribute(aoaSoulsAttr)
	api.PersistAttribute(aoaDeviceAttr)
	api.PersistAttribute(aoaMemoirPageAttr)
	a.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_ascent_of_arceuus",
		Name:            aoaPage,
		VarpID:          aoaVarpID,
		HasVarp:         true,
		VarbitID:        aoaStageVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(aoaStageStarted),
		CompletionValue: intPtr(aoaStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillHunter, Amount: 1500, Label: "Hunter"},
			{SkillID: game.SkillRunecrafting, Amount: 500, Label: "Runecraft"},
		},
		RewardItemID:    intPtr(aoaDarkDispositID),
		RewardItemLabel: "A Dark Disposition",
		OtherRewards: []string{
			"2,000 Coins",
			"Ability to recolour the graceful outfit in Arceuus colours",
			"Access to the Trapped Soul in the Nightmare Zone",
		},
		BuildJournal: a.journal,
		OnReward:     aoaReward,
	})
	api.OnNpcDialogueVariant(a.selectVariant)
	api.OnNpcDialogueCondition(a.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", a.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", a.handleChoice)
	api.OnCustomEvent("npc-dialogue:hook", a.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", a.handleAction)
	api.OnCustomEvent("player:bootstrap-complete", a.handleBootstrap)
	api.OnObjectInteraction(a.handleObject)
	api.OnItemOnItem(a.handleItemOnItem, nil)
	api.OnNpcDeath(a.handleNpcDeath)
	api.OnZoneEnter((&k132aZone{
		minX: 1568, maxX: 1600, minY: 3804, maxY: 3840, levels: []int{0, 1},
	}).pluginZone(), a.handleZoneEnter)
	api.OnPlayerLogin(a.handleLogin)
	api.OnPlayerLogout(a.handleLogout)
	return a
}
