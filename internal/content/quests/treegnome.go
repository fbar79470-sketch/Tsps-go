package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tree Gnome Village (TreeGnomeVillage.Quest.js, 913
// lines). Words come from the "Tree Gnome Village"
// transcript page; this file supplies the variant selector
// for King Bolren, Commander Montai, Elkoy, the trackers,
// the Khazard warlord and the villagers, the prose-
// condition answers, the start hook, the six-log hand-in,
// the ballista/chest/door interactions and the orb hand-in
// that completes the quest.
//
// Stages (varp 111): 1 started, 2 told Montai, 3 given
// logs, 4 finding trackers, 5 ballista fired, 6 first orb
// retrieved, 7 returned first orb, 8 warlord defeated,
// 9 complete. Varbits 598-602 share varp 279: orbs handed
// in, the three trackers, and the random x coordinate the
// trackers' riddle and the ballista read.
//
// Named gaps: the ceremony chorus binding reads the
// player's local NPCs (Go LocalNPCs) like upstream; the
// warlord fighter's home tile is picked by the same
// walkable-step order, with the movement queue's canWalkTo
// approximated by its route check where available.

const (
	tgvPage = "Tree Gnome Village"
	tgvVarp = 111

	tgvStageStarted          = 1
	tgvStageSpokenMontai     = 2
	tgvStageGivenLogs        = 3
	tgvStageFindingTrackers  = 4
	tgvStageBallistaFired    = 5
	tgvStageRetrievedOrb     = 6
	tgvStageReturnedFirstOrb = 7
	tgvStageDefeatedWarlord  = 8
	tgvStageComplete         = 9

	tgvVarbitBolrenGotOrbs   = 598
	tgvVarbitTrackerH        = 599
	tgvVarbitTrackerY        = 600
	tgvVarbitTrackerX        = 601
	tgvVarbitBallista        = 602
	tgvVarbitWarlordFighting = 3460

	tgvTrackerAttr      = "tree-gnome-village:trackers"
	tgvBallistaAttr     = "tree-gnome-village:ballista-coordinate"
	tgvStartHook        = "quest:tree-gnome-village:start"
	tgvLogsHandIn       = "cu5-py"
	tgvCompleteStep     = "51Oq7J"
	tgvLogsRequired     = 6
	tgvBolrenOrbsPlaced = 2

	tgvBallistaObject  = 2181
	tgvBallistaSeq     = 730
	tgvSpearSpotanim   = 182
	tgvImpactSpotanim  = 183
	tgvStrongholdDoor  = 2184 // DOOR_67
	tgvClosedChest     = 2183
	tgvOpenChest       = 2182
	tgvWarlordSpawnID  = 4971
	tgvWarlordCombatID = 7622 // KHAZARD_WARLORD_3
	tgvElkoyOutsideID  = 6265
	tgvElkoyInsideID   = 6266

	kingBolrenNPC       = 4963
	commanderMontaiNPC  = 4964
	bolkoyNPC           = 4965
	remsaiNPC           = 4966
	elkoyNPC            = 4967
	elkoy2NPC           = 4968
	khazardCommanderNPC = 4972
	tracker1NPC         = 4975
	tracker2NPC         = 4976
	tracker3NPC         = 4977
	localGnome2NPC      = 4979
	kalronNPC           = 4980
	warlord2NPC         = 7621
	warlord3NPC         = 7622

	logsItemID             = 1511
	orbOfProtectionItemID  = 587
	orbsOfProtectionItemID = 588
	gnomeAmuletItemID      = 589
)

var (
	tgvBallistaTarget   = game.Location{X: 2502, Y: 3250, Z: 0}
	tgvStrongholdDoorAt = game.Location{X: 2502, Y: 3250, Z: 0}
	tgvVillageEntrance  = game.Location{X: 2504, Y: 3191, Z: 0}
	tgvInnerMazeExit    = game.Location{X: 2515, Y: 3159, Z: 0}

	tgvElkoyIDs = map[int]bool{
		elkoyNPC: true, elkoy2NPC: true,
		tgvElkoyOutsideID: true, tgvElkoyInsideID: true,
	}
	tgvWarlordIDs = map[int]bool{
		tgvWarlordSpawnID: true, warlord2NPC: true, warlord3NPC: true,
	}
	tgvUnindexedTalkIDs = map[int]bool{
		tgvElkoyOutsideID: true, tgvElkoyInsideID: true,
		tgvWarlordSpawnID: true,
	}
	tgvPostQuestAmuletConditions = map[string]bool{
		"jhUV9W": true, "khpxfY": true, "a0UQ7j": true,
	}
	tgvPostQuestAmuletReceive = map[string]bool{"LUAm8Y": true, "wWnJYI": true}
	tgvBolrenGuideOutSteps    = map[string]bool{"GnZ1Sn": true, "dJzhSl": true}
	tgvElkoyGuideSteps        = map[string]bool{"ciSH8i": true}
	tgvElkoyGuideActionSteps  = map[string]bool{
		"BeeQDX": true, "DoDThh": true, "VDxtPz": true, "62M3zx": true,
	}
	tgvElkoyGuideOptions = map[string]bool{
		"Yes please.": true, "Can you show me out of the village?": true,
	}
	tgvTrackerXSteps = map[string]bool{
		"FBaYjB": true, "cLo8NW": true, "RDXbKP": true, "TPAWlA": true,
	}
	tgvWarlordHomeSteps = [][2]int{
		{-1, 0}, {1, 0}, {0, -1}, {0, 1},
		{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
	}
	tgvCoordinateWords = map[string]int{
		"one": 0, "two": 1, "three": 2, "four": 3,
	}
	tgvCoordinateRe     = regexp.MustCompile(`(?i)coordinate is (one|two|three|four)`)
	tgvBallistaChoiceRe = regexp.MustCompile(`^000[1-4]$`)
)

type tgvTrackerVariants struct {
	postQuestPage, battlefield, coords, fired, orb, returned string
}

var tgvTrackers = map[int]tgvTrackerVariants{
	tracker1NPC: {
		postQuestPage: "Tracker gnome 1",
		battlefield:   "battlefield-talking-to-tracker-gnome-1",
		coords:        "battlefield-tracker-gnomes-tracker-gnome-1",
		fired:         "using-the-ballista-talking-to-tracker-gnome-1-after-successfully-firing-the-ballista",
		orb:           "into-the-stronghold-tracker-gnome-1-after-getting-the-orb",
		returned:      "bringing-bolren-the-orb-tracker-gnome-1",
	},
	tracker2NPC: {
		postQuestPage: "Tracker gnome 2",
		battlefield:   "battlefield-talking-to-tracker-gnome-2",
		coords:        "battlefield-tracker-gnomes-tracker-gnome-2",
		fired:         "using-the-ballista-talking-to-tracker-gnome-2-after-successfully-firing-the-ballista",
		orb:           "into-the-stronghold-tracker-gnome-2-after-getting-the-orb",
		returned:      "bringing-bolren-the-orb-tracker-gnome-2",
	},
	tracker3NPC: {
		postQuestPage: "Tracker gnome 3",
		battlefield:   "battlefield-talking-to-tracker-gnome-3",
		coords:        "battlefield-tracker-gnomes-tracker-gnome-3",
		fired:         "using-the-ballista-talking-to-tracker-gnome-3-after-successfully-firing-the-ballista",
		orb:           "into-the-stronghold-tracker-gnome-3-after-getting-the-orb",
		returned:      "bringing-bolren-the-orb-tracker-gnome-3",
	},
}

// treeGnomeVillage is the quest content state; the maps
// are the TS WeakMaps/WeakSets.
type treeGnomeVillage struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	ballistaChoices map[*game.Player]int
	ballistaLocs    map[*game.Player]plugins.GameObject
	warlords        map[*game.Player]*game.NPC
	pendingGuides   map[*game.Player]game.Location
	guiding         map[*game.Player]bool
	// randCoordinate overrides the ballista x roll in tests.
	randCoordinate func() int
}

func (t *treeGnomeVillage) stage(p *game.Player) int { return t.quest.GetStage(p) }

func (t *treeGnomeVillage) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= tgvStageComplete:
		return []string{
			"<str>I restored all three orbs of protection.</str>",
			"<str>The Spirit Tree keeps the gnomes safe once more.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= tgvStageDefeatedWarlord:
		return []string{"I should return the <col=800000>orbs of protection</col> to King Bolren."}
	case stage >= tgvStageReturnedFirstOrb:
		return []string{"I must defeat the <col=800000>Khazard warlord</col> and take back the remaining orbs."}
	case stage >= tgvStageRetrievedOrb:
		return []string{"I should return the first orb to <col=800000>King Bolren</col>."}
	case stage >= tgvStageBallistaFired:
		return []string{"The stronghold is breached. I need the orb from its chest."}
	case stage >= tgvStageFindingTrackers:
		return []string{"I should find the three trackers, then fire the <col=800000>ballista</col>."}
	case stage >= tgvStageGivenLogs:
		return []string{"I should speak to <col=800000>Commander Montai</col> about the attack."}
	case stage >= tgvStageSpokenMontai:
		return []string{"Montai needs <col=800000>six normal logs</col>."}
	case stage >= tgvStageStarted:
		return []string{"I should report to <col=800000>Commander Montai</col> on the battlefield."}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>King Bolren</col>",
			"in the Tree Gnome Village maze.",
		}
	}
}

func (t *treeGnomeVillage) trackerMask(p *game.Player) int {
	return p81Attr(p, tgvTrackerAttr)
}

func (t *treeGnomeVillage) allTrackersFound(p *game.Player) bool {
	return t.trackerMask(p)&0b111 == 0b111
}

func (t *treeGnomeVillage) ballistaCoordinate(p *game.Player) int {
	value := p81Attr(p, tgvBallistaAttr)
	if value < 0 || value > 3 {
		return 0
	}
	return value
}

func tgvInsideVillage(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 2514 && loc.X <= 2542 &&
		loc.Y >= 3158 && loc.Y <= 3175
}

func (t *treeGnomeVillage) guideDestination(p *game.Player) game.Location {
	if tgvInsideVillage(p) {
		return tgvVillageEntrance
	}
	return tgvInnerMazeExit
}

// guideThroughMaze is Elkoy's walk: fade out, move while
// dark, fade back in.
func (t *treeGnomeVillage) guideThroughMaze(p *game.Player, destination game.Location) {
	delete(t.pendingGuides, p)
	if t.guiding[p] {
		return
	}
	t.guiding[p] = true
	t.scenes.Controls(p, true, false)
	t.scenes.Fade(p, true)
	t.scenes.Later(p, 2, func() {
		delete(t.guiding, p)
		t.scenes.Controls(p, false, false)
		if !p.IsRegistered() {
			return
		}
		p81Move(p, destination)
		t.scenes.Fade(p, false)
	})
}

func (t *treeGnomeVillage) guideWithMessage(event *game.NpcDialogueActionEvent, p *game.Player, destination game.Location) {
	event.Box = &game.NpcDialogueBox{Statement: true, HoldTicks: 4, Advance: true}
	t.guideThroughMaze(p, destination)
}

// guideOnElkoyLine plays the walk as Elkoy's next line shows.
func (t *treeGnomeVillage) guideOnElkoyLine(event *game.NpcDialogueLineEvent) {
	destination, pending := t.pendingGuides[event.Player]
	if !pending || event.Step.Speaker != "Elkoy" {
		return
	}
	delete(t.pendingGuides, event.Player)
	event.HoldTicks = 4
	previous := event.Before
	player := event.Player
	event.Before = func() {
		if previous != nil {
			previous()
		}
		t.guideThroughMaze(player, destination)
	}
}

// launchBallistaSpear plays the launch and the spear onto
// the entrance, or wide of it by the coordinate's error.
func (t *treeGnomeVillage) launchBallistaSpear(p *game.Player, hit bool) {
	ballista := t.ballistaLocs[p]
	if ballista == nil {
		return
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	corner := ballista.Location()
	sender.SendObjectAnimation(ballista.ID(), corner.X, corner.Y, corner.Z,
		ballista.Type(), ballista.Face(), tgvBallistaSeq)
	from := game.Location{X: corner.X + 1, Y: corner.Y + 1, Z: corner.Z}
	errorSteps := 0
	if !hit {
		errorSteps = t.ballistaChoices[p] - (t.ballistaCoordinate(p) + 1)
	}
	to := game.Location{
		X: tgvBallistaTarget.X + errorSteps*3,
		Y: tgvBallistaTarget.Y, Z: tgvBallistaTarget.Z,
	}
	distance := from.Distance(to)
	if distance < 1 {
		distance = 1
	}
	flight := 15 + 5*distance
	sender.SendProjectile(from, to, 0, flight, tgvSpearSpotanim, 50, 0, -1, 15, 20, 0, -1)
	sender.SendGraphic(tgvImpactSpotanim, 0, flight, to.X, to.Y, to.Z)
}

func (t *treeGnomeVillage) beginTrackerSearch(p *game.Player) {
	p.SetAttribute(tgvTrackerAttr, 0)
	coordinate := p81RandInt(4)
	if t.randCoordinate != nil {
		coordinate = t.randCoordinate()
	}
	p.SetAttribute(tgvBallistaAttr, coordinate)
	t.quest.SetStage(p, tgvStageFindingTrackers)
}

func (t *treeGnomeVillage) bolrenVariant(p *game.Player, stage int) string {
	switch {
	case stage >= tgvStageDefeatedWarlord:
		if p81Has(p, orbsOfProtectionItemID, 1) {
			return "return-of-the-orb"
		}
		return "the-khazard-warlord-talking-to-king-bolren-without-the-orbs-after-getting-them"
	case stage >= tgvStageReturnedFirstOrb:
		return "into-the-stronghold-talking-to-bolren-without-the-orb-after-finding-it"
	case stage >= tgvStageRetrievedOrb:
		if p81Has(p, orbOfProtectionItemID, 1) {
			return "bringing-bolren-the-orb"
		}
		return "into-the-stronghold-talking-to-bolren-without-the-orb-after-finding-it"
	case stage >= tgvStageSpokenMontai:
		return "tree-gnome-king-talking-to-king-bolren-again-after-agreeing-to-bring-logs-to-montai"
	case stage >= tgvStageStarted:
		return "tree-gnome-king-talking-to-king-bolren-again-before-agreeing-to-bring-logs-to-montai"
	default:
		return "tree-gnome-king"
	}
}

func tgvMontaiVariant(stage int) string {
	switch {
	case stage >= tgvStageRetrievedOrb:
		return "into-the-stronghold-commander-montai-after-getting-the-orb"
	case stage >= tgvStageBallistaFired:
		return "using-the-ballista-commander-montai-after-shooting-the-ballista"
	case stage >= tgvStageFindingTrackers:
		return "battlefield-commander-montai-while-getting-the-coordinates"
	case stage >= tgvStageGivenLogs:
		return "battlefield-talking-to-commander-montai-afterwards"
	case stage >= tgvStageSpokenMontai:
		return "battlefield-commander-montai-again"
	case stage >= tgvStageStarted:
		return "battlefield-commander-montai"
	default:
		return ""
	}
}

func tgvTrackerVariant(v tgvTrackerVariants, stage int) string {
	switch {
	case stage >= tgvStageReturnedFirstOrb:
		return v.returned
	case stage >= tgvStageRetrievedOrb:
		return v.orb
	case stage >= tgvStageBallistaFired:
		return v.fired
	case stage >= tgvStageFindingTrackers:
		return v.coords
	default:
		return v.battlefield
	}
}

func tgvElkoyVariant(stage int, inside bool) string {
	switch {
	case stage >= tgvStageDefeatedWarlord:
		if inside {
			return "the-khazard-warlord-elkoy-after-defeating-the-warlord-inside-the-maze"
		}
		return "the-khazard-warlord-elkoy-after-defeating-the-warlord"
	case stage >= tgvStageReturnedFirstOrb:
		if inside {
			return "bringing-bolren-the-orb-talking-to-elkoy-after-giving-bolren-the-orb-of-protection-inside-the-maze"
		}
		return "bringing-bolren-the-orb-talking-to-elkoy-after-giving-bolren-the-orb-of-protection-outside-the-maze"
	case stage >= tgvStageRetrievedOrb:
		if inside {
			return "into-the-stronghold-elkoy-after-getting-the-orb-inside-the-maze"
		}
		return "into-the-stronghold-elkoy-after-getting-the-orb"
	case stage >= tgvStageFindingTrackers:
		return "battlefield-talking-to-elkoy-after-agreeing-to-help-montai"
	case stage >= tgvStageStarted:
		if inside {
			return "tree-gnome-king-talking-to-elkoy-after-starting-the-quest-inside-the-maze"
		}
		return "tree-gnome-king-talking-to-elkoy-after-starting-the-quest-outside-the-maze"
	default:
		return ""
	}
}

// selectVariant picks the transcript variant the clicked
// NPC plays (selectVariant).
func (t *treeGnomeVillage) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	stage := t.stage(p)
	inside := tgvInsideVillage(p)
	if tgvElkoyIDs[npcID] {
		if stage >= tgvStageComplete {
			variant := "after-the-completion-of-tree-gnome-village-while-at-the-maze-entrance"
			if inside {
				variant = "after-the-completion-of-tree-gnome-village-while-inside-the-village"
			}
			return p81Variant("Elkoy", variant)
		}
		if stage < tgvStageStarted {
			variant := "before-starting-tree-gnome-village-while-outside-the-maze"
			if inside {
				variant = "before-starting-tree-gnome-village-while-at-the-village"
			}
			return p81Variant("Elkoy", variant)
		}
		if variant := tgvElkoyVariant(stage, inside); variant != "" {
			return p81Variant(tgvPage, variant)
		}
		return nil
	}
	if stage >= tgvStageComplete {
		if npcID == commanderMontaiNPC {
			return p81Variant("Commander Montai", "after-returning-the-orb-of-protection-to-king-bolren")
		}
		if trackers, ok := tgvTrackers[npcID]; ok {
			return p81Variant(trackers.postQuestPage, "after-returning-the-orb-of-protection-to-king-bolren")
		}
		if tgvWarlordIDs[npcID] {
			return p81Variant("Khazard warlord", "after-killing-him-in-tree-gnome-village")
		}
		return nil
	}
	switch {
	case npcID == kingBolrenNPC:
		return p81Variant(tgvPage, t.bolrenVariant(p, stage))
	case npcID == commanderMontaiNPC:
		if variant := tgvMontaiVariant(stage); variant != "" {
			return p81Variant(tgvPage, variant)
		}
		return nil
	case tgvWarlordIDs[npcID]:
		switch {
		case stage < tgvStageStarted:
			if npcID == tgvWarlordSpawnID {
				return p81Variant("Khazard warlord", "dialogue-before-taking-the-orb-of-protection")
			}
			return nil
		case stage >= tgvStageDefeatedWarlord:
			return p81Variant(tgvPage, "the-khazard-warlord-talking-to-the-khazard-warlord-again-after-defeating-him")
		case stage >= tgvStageReturnedFirstOrb:
			return p81Variant(tgvPage, "the-khazard-warlord")
		default:
			return p81Variant(tgvPage, "battlefield-talking-to-the-khazard-warlord")
		}
	}
	if trackers, ok := tgvTrackers[npcID]; ok {
		if stage >= tgvStageStarted {
			return p81Variant(tgvPage, tgvTrackerVariant(trackers, stage))
		}
		return nil
	}
	if stage < tgvStageStarted {
		return nil
	}
	switch npcID {
	case khazardCommanderNPC:
		if stage >= tgvStageBallistaFired && stage <= tgvStageRetrievedOrb {
			return p81Variant(tgvPage, "into-the-stronghold")
		}
	case bolkoyNPC:
		return p81Variant(tgvPage, "into-the-stronghold-bolkoy-after-getting-the-orb")
	case remsaiNPC:
		return p81Variant(tgvPage, "tree-gnome-king-talking-to-remsai")
	case kalronNPC:
		return p81Variant(tgvPage, "tree-gnome-king-talking-to-kalron")
	}
	return nil
}

// answerCondition answers the page's prose conditions.
func (t *treeGnomeVillage) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p, npcID := event.Player, event.NpcID
	if npcID == kingBolrenNPC && t.stage(p) >= tgvStageComplete &&
		tgvPostQuestAmuletConditions[event.StepID] {
		return p81Answer(!p81Has(p, gnomeAmuletItemID, 1))
	}
	if npcID == commanderMontaiNPC {
		value := strings.ToLower(event.Text)
		logs := 0
		if p.Inventory() != nil {
			logs = p.Inventory().GetAmount(logsItemID)
		}
		if strings.Contains(value, "doesn't have 6 logs") ||
			strings.Contains(value, "does not have 6 logs") {
			return p81Answer(logs < tgvLogsRequired)
		}
		if strings.Contains(value, "has 6 logs") {
			return p81Answer(logs >= tgvLogsRequired)
		}
	}
	if tgvTrackerXSteps[event.StepID] {
		match := tgvCoordinateRe.FindStringSubmatch(event.Text)
		if match == nil {
			return nil
		}
		return p81Answer(t.ballistaCoordinate(p) == tgvCoordinateWords[strings.ToLower(match[1])])
	}
	if event.StepID == "1G3SE7" || event.StepID == "wwt4fB" {
		chosen, ok := t.ballistaChoices[p]
		if !ok {
			return nil
		}
		correct := chosen == t.ballistaCoordinate(p)+1
		if event.StepID == "1G3SE7" {
			return p81Answer(correct)
		}
		return p81Answer(!correct)
	}
	return nil
}

func (t *treeGnomeVillage) markTracker(p *game.Player, bit int) {
	mask := t.trackerMask(p)
	if mask&(1<<bit) != 0 {
		return
	}
	p.SetAttribute(tgvTrackerAttr, mask|(1<<bit))
	t.sendProgressVarbits(p)
}

func (t *treeGnomeVillage) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.NPCID != kingBolrenNPC || event.Hook != tgvStartHook {
		return
	}
	if t.stage(event.Player) >= tgvStageStarted {
		return
	}
	t.quest.SetStage(event.Player, tgvStageStarted)
}

// talkToUnindexed starts the quest page itself for Elkoy's
// and the warlord's unindexed map spawns.
func (t *treeGnomeVillage) talkToUnindexed(event *plugins.NpcInteractionEvent) bool {
	spawnID := event.NpcID
	if event.NPC != nil {
		spawnID = event.NPC.ID
	}
	if !tgvUnindexedTalkIDs[spawnID] && !tgvUnindexedTalkIDs[event.NpcID] {
		return false
	}
	choice := t.selectVariant(&plugins.NpcDialogueContext{
		Player: event.Player, NPC: event.NPC, NpcID: event.NpcID,
	})
	if choice == nil || choice.Page != tgvPage {
		return false
	}
	return t.rt.startTranscript(event.Player, event.NpcID, tgvPage, choice.Variant, event.NPC)
}

func (t *treeGnomeVillage) followElkoy(event *plugins.NpcInteractionEvent) bool {
	if !tgvElkoyIDs[event.NpcID] || t.stage(event.Player) < tgvStageStarted {
		return false
	}
	t.guideThroughMaze(event.Player, t.guideDestination(event.Player))
	return true
}

// handleChoice: Montai's offer and the first-orb hand-in;
// tracker acceptance starts the riddle.
func (t *treeGnomeVillage) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	stage := t.stage(p)
	if npcID == commanderMontaiNPC {
		if option == "Ok, I'll gather some wood." && stage == tgvStageStarted {
			t.quest.SetStage(p, tgvStageSpokenMontai)
			return
		}
		if option == "I'll try my best." && stage == tgvStageGivenLogs {
			t.beginTrackerSearch(p)
			return
		}
	}
	if npcID == kingBolrenNPC &&
		option == "I will find the warlord and bring back the orbs." &&
		stage == tgvStageRetrievedOrb && p81Has(p, orbOfProtectionItemID, 1) {
		p81Delete(p, orbOfProtectionItemID, 1)
		t.quest.SetStage(p, tgvStageReturnedFirstOrb)
		return
	}
	if tgvElkoyIDs[npcID] {
		if tgvElkoyGuideOptions[option] && stage >= tgvStageStarted {
			destination := t.guideDestination(p)
			if option == "Can you show me out of the village?" {
				destination = tgvVillageEntrance
			}
			t.pendingGuides[p] = destination
		} else {
			delete(t.pendingGuides, p)
		}
		return
	}
	if tgvBallistaChoiceRe.MatchString(option) && stage == tgvStageFindingTrackers {
		choice, _ := strconv.Atoi(option)
		t.ballistaChoices[p] = choice
	}
}

// handleConditionStep: the chosen "has 6 logs" branch
// hands them over; tracker/ballista branches advance.
func (t *treeGnomeVillage) handleConditionStep(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	stage := t.stage(p)
	if npcID == commanderMontaiNPC && stepID == tgvLogsHandIn {
		if stage != tgvStageSpokenMontai || !p81Has(p, logsItemID, tgvLogsRequired) {
			return
		}
		p81Delete(p, logsItemID, tgvLogsRequired)
		p.SendMessage("You give six loads of logs to Commander Montai.")
		t.quest.SetStage(p, tgvStageGivenLogs)
		return
	}
	if tgvTrackerXSteps[stepID] {
		t.markTracker(p, 2)
		return
	}
	if stepID == "1G3SE7" && stage == tgvStageFindingTrackers {
		t.quest.SetStage(p, tgvStageBallistaFired)
	}
}

// handleAction: transcript message actions carrying
// item/state changes.
func (t *treeGnomeVillage) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	if npcID == kingBolrenNPC && tgvBolrenGuideOutSteps[stepID] {
		stage := t.stage(p)
		if event.Kind == "message" &&
			(stage == tgvStageStarted || stage == tgvStageReturnedFirstOrb) {
			t.guideWithMessage(event, p, tgvVillageEntrance)
		}
		return
	}
	if tgvElkoyIDs[npcID] &&
		(tgvElkoyGuideSteps[stepID] || tgvElkoyGuideActionSteps[stepID]) {
		if event.Kind != "message" {
			if event.Step.Type == "action" {
				event.Handled = true
				event.Steps = []definition.DialogueStep{
					{Type: "message", Text: event.Text, ID: stepID},
				}
			}
			return
		}
		if t.stage(p) >= tgvStageStarted {
			destination, pending := t.pendingGuides[p]
			if !pending {
				destination = t.guideDestination(p)
			}
			t.guideWithMessage(event, p, destination)
		}
		return
	}
	if stepID == "8Wc7CR" || stepID == "B_5n9I" {
		t.launchBallistaSpear(p, stepID == "8Wc7CR")
		return
	}
	if npcID == kingBolrenNPC && t.stage(p) >= tgvStageComplete &&
		(stepID == "SoVY4z" || tgvPostQuestAmuletReceive[stepID]) {
		p81GiveOrDrop(p, gnomeAmuletItemID)
		return
	}
	if stepID == "eBZQ_A" {
		if t.stage(p) == tgvStageFindingTrackers {
			t.markTracker(p, 0)
		}
		return
	}
	if stepID == "8H1UCb" {
		if t.stage(p) == tgvStageFindingTrackers {
			t.markTracker(p, 1)
		}
		return
	}
	if npcID == kingBolrenNPC && stepID == "C0ryYx" {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(tgvVarbitBolrenGotOrbs, tgvBolrenOrbsPlaced)
		}
		return
	}
	if stepID == "PatYnA" {
		stage := t.stage(p)
		if stage < tgvStageBallistaFired || stage >= tgvStageReturnedFirstOrb {
			return
		}
		p81GiveOrDrop(p, orbOfProtectionItemID)
		if stage == tgvStageBallistaFired {
			t.quest.SetStage(p, tgvStageRetrievedOrb)
		}
		return
	}
	if npcID != kingBolrenNPC || stepID != tgvCompleteStep {
		return
	}
	if t.quest.IsComplete(p) || t.stage(p) < tgvStageDefeatedWarlord {
		return
	}
	if !p81Has(p, orbsOfProtectionItemID, 1) {
		return
	}
	p81Delete(p, orbsOfProtectionItemID, p.Inventory().GetAmount(orbsOfProtectionItemID))
	t.quest.Complete(p, CompleteOptions{})
}

func (t *treeGnomeVillage) fireBallista(p *game.Player) {
	stage := t.stage(p)
	delete(t.ballistaChoices, p)
	switch {
	case stage < tgvStageFindingTrackers:
		t.rt.startTranscript(p, commanderMontaiNPC, tgvPage,
			"battlefield-attempting-to-fire-the-ballista-before-the-repairs", nil)
	case stage >= tgvStageBallistaFired:
		t.rt.startTranscript(p, commanderMontaiNPC, tgvPage,
			"using-the-ballista-using-the-ballista-again", nil)
	case !t.allTrackersFound(p):
		p.SendMessage("You need the coordinates from all three tracker gnomes first.")
	default:
		t.rt.startTranscript(p, commanderMontaiNPC, tgvPage, "using-the-ballista", nil)
	}
}

func (t *treeGnomeVillage) openChest(p *game.Player) {
	stage := t.stage(p)
	switch {
	case stage < tgvStageBallistaFired:
		p.SendMessage("The door is locked from the inside.")
	case stage >= tgvStageReturnedFirstOrb || p81Has(p, orbOfProtectionItemID, 1):
		p.SendMessage("The chest is empty.")
	default:
		t.rt.startTranscript(p, khazardCommanderNPC, tgvPage,
			"into-the-stronghold-upon-opening-the-chest-containing-the-orb-of-protection", nil)
	}
}

func (t *treeGnomeVillage) guardStrongholdDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	if event.ObjectID != tgvStrongholdDoor || event.Object == nil ||
		event.Object.Face() != 1 {
		return
	}
	location := event.Object.Location()
	if location != tgvStrongholdDoorAt || event.Player.Location().Y > location.Y {
		return
	}
	t.rt.startTranscript(event.Player, khazardCommanderNPC, tgvPage,
		"into-the-stronghold-opening-the-stronghold-door-from-the-outside", nil)
	event.Handled = true
}

func (t *treeGnomeVillage) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p, objectID := event.Player, event.ObjectID
	option := p81OptionOf(event)
	if objectID == tgvBallistaObject && option == "fire" {
		if event.Object != nil {
			t.ballistaLocs[p] = event.Object
		}
		t.fireBallista(p)
		event.Handled = true
		return
	}
	// The shared Chests plugin opens the loc first; only
	// Search awards the orb.
	if objectID == tgvClosedChest && option == "open" &&
		t.stage(p) >= tgvStageBallistaFired {
		return
	}
	if (objectID == tgvClosedChest && option == "open") ||
		(objectID == tgvOpenChest && option == "search") {
		t.openChest(p)
		event.Handled = true
	}
}

func (t *treeGnomeVillage) syncWarlord(p *game.Player) {
	registered := false
	if npc := t.warlords[p]; npc != nil && npc.IsRegistered() {
		registered = true
	}
	if sender := p81SenderOf(p); sender != nil {
		value := 0
		if registered {
			value = 1
		}
		sender.SendVarbit(tgvVarbitWarlordFighting, value)
	}
}

func (t *treeGnomeVillage) clearWarlord(p *game.Player) {
	if npc := t.warlords[p]; npc != nil {
		if combat := npc.GetCombat(); combat != nil {
			combat.Reset()
		}
		t.api.RemoveNpc(npc)
		delete(t.warlords, p)
	}
	t.syncWarlord(p)
}

// bindCeremonyChorus names the actual village cohorts for
// the transcript's directional chorus labels.
func (t *treeGnomeVillage) bindCeremonyChorus(event *game.NpcDialogueLineEvent) {
	p := event.Player
	if event.NPCID != kingBolrenNPC || event.Step.Presentation != "overhead" ||
		(event.Step.Speaker != "[Northern Local Gnomes]" &&
			event.Step.Speaker != "[Southern Local Gnomes]") ||
		t.stage(p) != tgvStageDefeatedWarlord ||
		!p81Has(p, orbsOfProtectionItemID, 1) {
		return
	}
	locals := p.LocalNPCs()
	var centre *game.Location
	for _, npc := range locals {
		if npc.ContentID() == kingBolrenNPC {
			spawn := npc.Spawn
			centre = &spawn
			break
		}
	}
	north := event.Step.Speaker == "[Northern Local Gnomes]"
	event.Actors = nil
	if centre == nil {
		return
	}
	for _, npc := range locals {
		if npc.ContentID() != localGnome2NPC {
			continue
		}
		home := npc.Spawn
		if home.Z == centre.Z &&
			((north && home.Y > centre.Y) || (!north && home.Y < centre.Y)) {
			event.Actors = append(event.Actors, npc)
		}
	}
}

// handleWarlordThreat spawns the fighting warlord beside
// the talking one after his threat line.
func (t *treeGnomeVillage) handleWarlordThreat(event *game.NpcDialogueLineEvent) {
	p, npc, npcID := event.Player, event.NPC, event.NPCID
	if !tgvWarlordIDs[npcID] || npc == nil {
		return
	}
	if owner := npc.Owner(); owner != nil && owner != p {
		return
	}
	stage := t.stage(p)
	if stage < tgvStageReturnedFirstOrb || stage > tgvStageDefeatedWarlord {
		return
	}
	if event.Text != "Ha, you really think you stand a chance? I'll crush you." &&
		event.Text != "Fool, warriors blessed by Khazard don't die. You can't kill that which is already dead. However I can kill you!" {
		return
	}
	previous := event.After
	event.After = func() {
		if previous != nil {
			previous()
		}
		if existing := t.warlords[p]; existing != nil && existing.IsRegistered() {
			return
		}
		if !p.IsRegistered() || t.stage(p) != stage || !npc.IsRegistered() {
			return
		}
		home := tgvFreeTileBeside(npc)
		fighter := p81SpawnOwner(t.api, tgvWarlordCombatID, home, p)
		if fighter == nil {
			return
		}
		t.warlords[p] = fighter
		t.syncWarlord(p)
		t.warlordFightTask(p, fighter, home)
		if combat := fighter.GetCombat(); combat != nil {
			combat.Attack(&p.Mobile)
		}
	}
}

// tgvFreeTileBeside picks the fighter's home beside the
// talking warlord: west, east, south, north, then corners.
func tgvFreeTileBeside(npc *game.NPC) game.Location {
	at := npc.Location()
	queue := npc.MovementQueue()
	for _, step := range tgvWarlordHomeSteps {
		tile := game.Location{X: at.X + step[0], Y: at.Y + step[1], Z: at.Z}
		if queue == nil || queue.CanWalkTo(tile, at) {
			return tile
		}
	}
	return at
}

// warlordFightTask is the chase leash: past his follow
// distance from home, or with his challenger out of
// aggression range, he gives up and walks home; back home
// he takes the fight up again while in range.
func (t *treeGnomeVillage) warlordFightTask(p *game.Player, fighter *game.NPC, home game.Location) {
	returning := false
	walkHome := func() {
		if queue := fighter.MovementQueue(); queue != nil && queue.Size() == 0 {
			queue.WalkToTile(home, nil, nil, false, 0)
		}
	}
	t.rt.p81Every(fighter, func() bool {
		if t.warlords[p] != fighter || !fighter.IsRegistered() {
			return false
		}
		if fighter.Hitpoints <= 0 {
			return true
		}
		followDistance := 7
		if definition := fighter.Definition(); definition != nil {
			followDistance = definition.CombatFollowDistance()
		}
		at := p.Location()
		inRange := at.Z == home.Z && at.Distance(home) <= followDistance+1
		isHome := fighter.Location() == home
		combat := fighter.GetCombat()
		if combat != nil && combat.Target() != nil {
			if returning || fighter.Location().Distance(home) > followDistance || !inRange {
				combat.Reset()
				returning = true
				walkHome()
			}
			return true
		}
		if !isHome {
			returning = true
			walkHome()
			return true
		}
		returning = false
		if inRange && combat != nil {
			combat.Attack(&p.Mobile)
		}
		return true
	})
}

func (t *treeGnomeVillage) handleWarlordLogout(p *game.Player) {
	t.clearWarlord(p)
}

// dropOrbs lands the orbs among the warlord's remains.
func (t *treeGnomeVillage) dropOrbs(p *game.Player, location game.Location) bool {
	if p81Has(p, orbsOfProtectionItemID, 1) {
		return false
	}
	p81Drop(p, orbsOfProtectionItemID, 1, location)
	return true
}

func (t *treeGnomeVillage) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if !tgvWarlordIDs[event.NpcID] {
		return
	}
	p := event.Killer
	if p == nil && len(event.Damagers) > 0 {
		p = event.Damagers[0]
	}
	if p == nil || event.NPC == nil || event.NPC != t.warlords[p] {
		return
	}
	delete(t.warlords, p)
	t.syncWarlord(p)
	stage := t.stage(p)
	if stage < tgvStageReturnedFirstOrb || stage > tgvStageDefeatedWarlord {
		return
	}
	if stage == tgvStageReturnedFirstOrb {
		t.quest.SetStage(p, tgvStageDefeatedWarlord)
	}
	if t.dropOrbs(p, event.NPC.Location()) {
		t.rt.startTranscript(p, tgvWarlordCombatID, tgvPage,
			"the-khazard-warlord-when-defeated", nil)
	}
}

// sendProgressVarbits sends varbits 598-602 per-varbit,
// never the parent varp 279.
func (t *treeGnomeVillage) sendProgressVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := t.stage(p)
	mask := t.trackerMask(p)
	orbs := 0
	if stage >= tgvStageComplete {
		orbs = tgvBolrenOrbsPlaced
	} else if stage >= tgvStageReturnedFirstOrb {
		orbs = 1
	}
	bit := func(value int) int {
		if value != 0 {
			return 1
		}
		return 0
	}
	sender.SendVarbit(tgvVarbitBolrenGotOrbs, orbs)
	sender.SendVarbit(tgvVarbitTrackerH, bit(mask&1))
	sender.SendVarbit(tgvVarbitTrackerY, bit(mask&2))
	sender.SendVarbit(tgvVarbitTrackerX, bit(mask&4))
	sender.SendVarbit(tgvVarbitBallista, t.ballistaCoordinate(p))
}

func (t *treeGnomeVillage) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if ok && event != nil && event.Key == "tree_gnome_village" {
		t.sendProgressVarbits(event.Player)
	}
}

func (t *treeGnomeVillage) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	t.syncWarlord(event.Player)
	t.rt.refreshQuestList(event.Player, false)
	t.sendProgressVarbits(event.Player)
}

func (t *treeGnomeVillage) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	t.handleWarlordThreat(event)
	t.bindCeremonyChorus(event)
	t.guideOnElkoyLine(event)
}

func registerTreeGnomeVillage(rt *runtime, api *plugins.Api) *treeGnomeVillage {
	t := &treeGnomeVillage{
		rt: rt, api: api,
		scenes:          NewQuestScenes(api, SceneOptions{}),
		ballistaChoices: make(map[*game.Player]int),
		ballistaLocs:    make(map[*game.Player]plugins.GameObject),
		warlords:        make(map[*game.Player]*game.NPC),
		pendingGuides:   make(map[*game.Player]game.Location),
		guiding:         make(map[*game.Player]bool),
	}
	rt.treeGnomeVillage = t
	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "tree_gnome_village",
		Name:            "Tree Gnome Village",
		VarpID:          tgvVarp,
		HasVarp:         true,
		StartedValue:    intPtr(tgvStageStarted),
		CompletionValue: intPtr(tgvStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: 11450, Label: "Attack"},
		},
		RewardItemID:    intPtr(gnomeAmuletItemID),
		RewardItemLabel: "A gnome amulet",
		OtherRewards:    []string{"Use of the Spirit Tree network"},
		BuildJournal:    t.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillAttack, 11450)
		},
	})
	api.PersistAttribute(tgvTrackerAttr, 0)
	api.PersistAttribute(tgvBallistaAttr, -1)

	api.OnNpcInteraction("Elkoy", map[string]plugins.NpcInteractionHandler{
		"Follow":  t.followElkoy,
		"Talk-to": t.talkToUnindexed,
	})
	api.OnNpcInteraction("Khazard warlord", map[string]plugins.NpcInteractionHandler{
		"Talk-to": t.talkToUnindexed,
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("door:toggle", t.guardStrongholdDoor)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", t.handleConditionStep)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnObjectInteraction(t.handleObjectInteraction)
	api.OnCustomEvent("npc-dialogue:line", t.handleLine)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			t.syncWarlord(p)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			t.handleWarlordLogout(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil && event.Player != nil {
			t.handleWarlordLogout(event.Player)
		}
	})
	api.OnNpcDeath(t.handleNpcDeath)
	api.OnPlayerLogin(t.handleLogin)
	api.OnCustomEvent("quest:stage-changed", t.handleStageChanged)
	return t
}
