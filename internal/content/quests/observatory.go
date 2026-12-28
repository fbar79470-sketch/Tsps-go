package quests

import (
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Observatory Quest (ObservatoryQuest.Quest.js, 924
// lines, members).
//
// The words come from the "Observatory Quest" transcript
// page. The professor, his assistant and the sleeping
// goblin guard are indexed, so this plugin supplies the
// by-stage variant selector, the prose-condition
// answers, the start hook and the "Quest complete!"
// actions from after-viewing-the-telescope. Stage machine
// (varp 112): 1 planks, 2 bronze, 3 glass, 4 mould, 5
// lens, 6 telescope, 7 complete, 8 wine claimed.
//
// What the player sees follows live OSRS (RSProx capture
// 20261110T110141-5ab63b4, rev 242,
// docs/quests/observatory-quest/README.md has the facts
// and ticks):
//   - the start rolls the star sign (observatory_starsign
//     3828), the glass hand-in which marked dungeon chest
//     holds the kitchen key (observatory_chestchoice
//     3827);
//   - the surface stairs warn first (cws_warning_9,
//     interface 560);
//   - the three marked chests open, are searched and
//     close; the sleeping guard sleeps until prodded,
//     when a goblin guard takes his place and attacks;
//   - the kitchen gate stays shut while that guard is
//     awake (unless he is trapped north of it), unlocks
//     once with the key and lets the player through like
//     any gate;
//   - the goblin stove gives the mould in two message
//     boxes, the mould and glass make the lens;
//   - the first climb into the Observatory with the lens
//     handed over plays the professor's cutscene
//     (observatory_cutscene.go);
//   - the telescope shows the player's constellation in
//     its own interface (552).
//
// Named gaps: the session has no sendInterfaceRawModel,
// so the telescope's stars go out as the widget-set-model
// packet (the misthalin/dwarf-cannon precedent); the
// fade's mountSubInterface postScripts ride
// MountSubInterfaceWithOptions, and its close is
// CloseSubInterfaceMount on the returned mount.

const (
	obsPage = "Observatory Quest"

	obsVarp               = 112
	obsVarbitGateUnlocked = 3826 // observatory_gatelock
	obsVarbitChestChoice  = 3827 // observatory_chestchoice
	obsVarbitStarSign     = 3828 // observatory_starsign
	obsVarbitScopeLooked  = 3836 // observatory_scopelooked
	obsVarbitMouldPresent = 3837 // observatory_mould_pres
	obsVarbitCutsceneSeen = 3838 // observatory_cutscene_seen
	obsVarbitWarnings     = 3859 // cws_warning_9

	obsStagePlanks      = 1
	obsStageBronze      = 2
	obsStageGlass       = 3
	obsStageMould       = 4
	obsStageLens        = 5
	obsStageTelescope   = 6
	obsStageComplete    = 7
	obsStageClaimedWine = 8

	obsViewedKey        = "quest.observatory_quest.viewed"
	obsConstellationKey = "quest.observatory_quest.constellation"
	obsGateUnlockedKey  = "observatory-quest:gate-unlocked"
	obsProfessorNameKey = "observatory-quest:professor-name-known"
	obsChestChoiceKey   = "observatory-quest:chest-choice"
	obsCutsceneSeenKey  = "observatory-quest:cutscene-seen"
	obsWarningsKey      = "observatory-quest:dungeon-warnings"

	obsStartHook = "quest:observatory-quest:start"

	// Item hand-in actions in the returning-with-*
	// branches (stages 1-6).
	obsPlankHandInAction  = "p1dp6a"
	obsBronzeHandInAction = "7a36YD"
	obsGlassHandInAction  = "Y5Z4-D"
	obsGlassReturnAction  = "JH15Z2"
	obsLensHandInAction   = "HgpGGr"
	// "The professor has gone ahead to the Observatory
	// dome...": live takes the lens here.
	obsGoneAheadMessage = "vj7Nry"
	// "The professor gives you back the molten glass.":
	// an item box with the glass (tick 1023).
	obsGlassBackMessage = "URgSXm"
	// "The professor carries on with his studies.": a
	// message box (tick 84).
	obsCarriesOnMessage = "Lmq76H"
	obsWineMessage      = "3f2Vz2"

	// NPC ids (NpcIdentifiers in the cache dump).
	obsProfessorNPCID     = 5366
	obsProfessor2NPCID    = 5367
	obsAssistantNPCID     = 5365
	obsSleepingGuardNPCID = 5368
	obsGoblinGuardNPCID   = 5369

	// Object ids (ObjectIdentifiers in the cache dump).
	obsKitchenGateID   = 2199
	obsKitchenGate2ID  = 2200
	obsGoblinStoveID   = 25440
	obsGoblinStove2ID  = 25441
	obsGoblinStovePar  = 25442 // cache transform parent
	obsTelescopeID     = 2210
	obsTelescope8ID    = 25438
	obsTelescope9ID    = 25439
	obsTelescopeParent = 25591 // cache transform parent
	obsSurfaceStairsID = 25432 // STAIRS_129, east hill
	obsDungeonStairsID = 25429 // STAIRS_127, north + south

	// Item ids (ItemIdentifiers in the cache dump).
	obsPlankID         = 960
	obsBronzeBarID     = 2349
	obsMoltenGlassID   = 1775
	obsKitchenKeyID    = 601
	obsLensMouldID     = 602
	obsLensID          = 603
	obsJugOfWineID     = 1993
	obsUncutSapphireID = 1623

	obsAnimHandOver    = 6291 // dream_player_feed_cyrisus_standing, the hand-ins
	obsAnimOpenChest   = 536  // human_openchest (also the stove's second box)
	obsAnimCloseChest  = 535  // human_closechest
	obsAnimSearch      = 6840 // generic_look_and_search
	obsAnimChestOpens  = 6851 // chest_kicked_open (loc)
	obsAnimChestCloses = 6850 // chest_closes (loc)
	obsAnimProd        = 6839 // qip_observatory_human_wakes_up_goblin
	obsAnimGuardWakes  = 6827 // qip_observatory_goblin_wake_up
	obsAnimLookScope   = 6849 // look_through_scope

	obsSoundChestOpen  = 52
	obsSoundChestClose = 51

	obsTelescopeInterface = 552 // qip_obs_telescope
	obsMainModalScript    = 2524
	obsDungeonWarning     = 560 // cws_warning_9
	obsWarningProceed     = 17  // warn1, "Proceed regardless"
	obsWarningStayOut     = 18  // warn2
	obsWarningClose       = 12  // cws_close
	// Ours: the count stops below 7, the value the box's
	// script draws as "Don't ask me this again".
	obsWarningCountMax = 6

	// The tile north of the gate that traps the woken
	// guard (Quest Helper; capture tick 856).
	obsGuardTrapX = 2327
	obsGuardTrapY = 9399
	// The gate's south side, inside the kitchen.
	obsKitchenSideMaxY = 9393
	// Ours: an awake guard nobody fights for this long
	// goes back to sleep.
	obsGuardIdleTicks  = 100
	obsGuardCheckTicks = 5
	// Ours: when the goblin guard's definition has no
	// respawn time.
	obsGuardRespawnTicks = 25

	obsRewardCrafting = 2250
)

var (
	obsProfessorIDs   = map[int]bool{obsProfessorNPCID: true, obsProfessor2NPCID: true}
	obsKitchenGateIDs = map[int]bool{obsKitchenGateID: true, obsKitchenGate2ID: true}
	obsGoblinStoveIDs = map[int]bool{obsGoblinStoveID: true, obsGoblinStove2ID: true, obsGoblinStovePar: true}
	obsTelescopeIDs   = map[int]bool{obsTelescopeID: true, obsTelescope8ID: true, obsTelescope9ID: true, obsTelescopeParent: true}

	// 2335,9351 is the south end (y is lower); 2355,9395
	// is the north end.
	obsDungeonStairsSouth  = game.Location{X: 2335, Y: 9351, Z: 0}
	obsDungeonStairsNorth  = game.Location{X: 2355, Y: 9395, Z: 0}
	obsSurfaceStairsLand   = game.Location{X: 2458, Y: 3185, Z: 0}
	obsDungeonNorthLanding = game.Location{X: 2355, Y: 9394, Z: 0}
	obsObservatoryLanding  = game.Location{X: 2443, Y: 3158, Z: 0}
)

// The signs in observatory_starsign order, which is also
// the professor's menu order (capture tick 1626:
// Aquarius|Capricorn|Sagittarius|Scorpio, then
// Libra|Virgo|Leo, Cancer|Gemini|Taurus; Quest Helper's
// ObservatoryQuest maps 0-11 the same way). model is the
// telescope view (qip_obs_telescope:stars): 27059 is
// Taurus in the capture, the rest are matched against
// the Wiki's star chart images by their stars.
type obsSign struct {
	name   string
	model  int
	action string
	items  [][2]int
	skill  int
	xp     int
	hasXP  bool
}

var obsSigns = []obsSign{
	{name: "Aquarius", model: 27064, action: "RZIxJd", items: [][2]int{{555, 25}}},
	{name: "Capricorn", model: 27061, action: "42iZjm", skill: game.SkillStrength, xp: 875, hasXP: true},
	{name: "Sagittarius", model: 27056, action: "az5TSU", items: [][2]int{{851, 1}}},
	{name: "Scorpio", model: 27055, action: "jFQCJj", items: [][2]int{{187, 1}}},
	{name: "Libra", model: 27057, action: "JTTGjU", items: [][2]int{{563, 3}}},
	{name: "Virgo", model: 27060, action: "3JvMiY", skill: game.SkillDefence, xp: 875, hasXP: true},
	{name: "Leo", model: 27058, action: "uJHYgt", skill: game.SkillHitpoints, xp: 875, hasXP: true},
	{name: "Cancer", model: 27067, action: "5ogiFw", items: [][2]int{{1729, 1}}},
	{name: "Gemini", model: 27068, action: "OX2wkW", items: [][2]int{{1313, 1}}},
	{name: "Taurus", model: 27059, action: "b-a96m", items: [][2]int{{161, 1}}},
	{name: "Aries", model: 27066, action: "AlVBZ2", skill: game.SkillAttack, xp: 875, hasXP: true},
	{name: "Pisces", model: 27062, action: "hHQ5V3", items: [][2]int{{361, 3}}},
}

func obsSignByName(name string) *obsSign {
	for i := range obsSigns {
		if obsSigns[i].name == name {
			return &obsSigns[i]
		}
	}
	return nil
}

func obsSignByAction(action string) *obsSign {
	for i := range obsSigns {
		if obsSigns[i].action == action {
			return &obsSigns[i]
		}
	}
	return nil
}

func obsSignIndex(sign *obsSign) int {
	for i := range obsSigns {
		if &obsSigns[i] == sign {
			return i
		}
	}
	return -1
}

// The three marked dungeon chests
// (qip_obs_dungeon_chest_closed, 2 and 3) and their open
// forms, in observatory_chestchoice order: 0 is
// 2364,9355 (the capture's key chest), 2 is 2351,9361
// (Quest Helper's note on chestchoice 2), so 1 is
// 2360,9366.
type obsChest struct {
	closed, open, choice int
}

var obsDungeonChests = []obsChest{
	{closed: 25385, open: 25386, choice: 0},
	{closed: 25387, open: 25388, choice: 1},
	{closed: 25389, open: 25390, choice: 2},
}

func obsChestByClosed(id int) *obsChest {
	for i := range obsDungeonChests {
		if obsDungeonChests[i].closed == id {
			return &obsDungeonChests[i]
		}
	}
	return nil
}

func obsChestByOpen(id int) *obsChest {
	for i := range obsDungeonChests {
		if obsDungeonChests[i].open == id {
			return &obsDungeonChests[i]
		}
	}
	return nil
}

// Live wording where the Wiki transcript differs or has
// none (capture ticks in the docs).
const (
	obsMsgOpenChest     = "You open the chest."
	obsMsgCloseChest    = "You close the chest."
	obsMsgEmptyChest    = "The chest is empty."
	obsMsgFindKey       = "You find a kitchen key."
	obsMsgGuardAwake    = "You need to get rid of that goblin guard first."
	obsMsgGuardAsleep   = "If you open the gate, the guard will hear you. You need to get rid of him."
	obsMsgStoveMould    = "The goblins appear to have been using the lens mould to cook their stew!"
	obsMsgStoveShake    = "You shake out its contents and take it with you."
	obsMsgStoveEmpty    = "Just a plain stove. Nothing there."
	obsMsgLensPour      = "You pour the molten glass into the mould and clasp it together..."
	obsMsgLensDone      = "You pour the molten glass into the mould and clasp it together...<br>It has produced a small, convex glass disc."
	obsMsgLookScope     = "You look through the telescope."
	obsMsgGateLocked    = "The kitchen gate is locked."
	obsMsgNeedFreeSpace = "You need a free inventory space."
	obsMsgHaveKey1      = "You already have a kitchen key."
	obsMsgHaveKey2      = "Another one will be of no use."
	obsMsgGateUnlocks1  = "The gate unlocks."
	obsMsgGateUnlocks2  = "The key is useless now. You discard it."
)

// obsSender is the session surface the quest sends
// through (PacketSender).
type obsSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendInterface(id int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendString(text string, uid int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendChatboxInterface(id int, unclamp bool)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendSound(soundID, volume, delay int)
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
	SendPacket(packet []byte)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterfaceMount(mount *session.SubInterfaceMount) bool
}

func obsSenderOf(p *game.Player) obsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(obsSender)
	return sender
}

// obsAwakeGuard is the woken guard, while one is about.
type obsAwakeGuard struct {
	guard   *game.NPC
	sleeper *game.NPC
	idle    int
	dead    bool
}

type observatoryQuest struct {
	rt       *runtime
	api      *plugins.Api
	quest    *Quest
	cutscene *obsCutscene

	mu             sync.Mutex
	awake          *obsAwakeGuard
	pendingDescent map[*game.Player]bool
}

func (o *observatoryQuest) later(key any, ticks int, fn func()) {
	o.rt.p81Later(key, ticks, fn)
}

func (o *observatoryQuest) transcriptLine(variant string, index int) (string, bool) {
	record := o.rt.transcriptRecord(obsPage)
	if record == nil {
		return "", false
	}
	steps := record.Variants[variant]
	if index < 0 || index >= len(steps) {
		return "", false
	}
	step := steps[index]
	if step.HasPlayer {
		return step.PlayerText, true
	}
	if step.HasText {
		return step.Text, true
	}
	return "", false
}

func obsOwnsMould(p *game.Player) bool {
	if p81Has(p, obsLensMouldID, 1) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(obsLensMouldID) > 0 {
			return true
		}
	}
	return false
}

func (o *observatoryQuest) syncMouldPresence(p *game.Player) {
	if sender := obsSenderOf(p); sender != nil {
		value := 0
		if obsOwnsMould(p) {
			value = 1
		}
		sender.SendVarbit(obsVarbitMouldPresent, value)
	}
}

func (o *observatoryQuest) handleMouldDiscarded(payload any) {
	event, ok := payload.(*game.ItemDiscardedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Item.ID() == obsLensMouldID {
		o.syncMouldPresence(event.Player)
	}
}

func (o *observatoryQuest) handleMouldAfterDeath(event *plugins.PlayerDefeatedEvent) {
	if event == nil || event.Victim == nil {
		return
	}
	// PlayerDeathTask has already removed losses and
	// restored kept items here.
	if sender := obsSenderOf(event.Victim); sender != nil &&
		sender.GetVarbit(obsVarbitMouldPresent) == 1 {
		o.syncMouldPresence(event.Victim)
	}
}

func (o *observatoryQuest) signOf(p *game.Player) *obsSign {
	name, _ := p.GetAttribute(obsConstellationKey).(string)
	return obsSignByName(name)
}

func (o *observatoryQuest) chestChoice(p *game.Player) int {
	value := p81Attr(p, obsChestChoiceKey)
	if value >= 0 && value < len(obsDungeonChests) {
		return value
	}
	return 0
}

func (o *observatoryQuest) syncHelperState(p *game.Player) {
	sender := obsSenderOf(p)
	if sender == nil {
		return
	}
	bit := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	sender.SendVarbit(obsVarbitGateUnlocked, bit(p81Flag(p, obsGateUnlockedKey)))
	sender.SendVarbit(obsVarbitScopeLooked, bit(p.GetAttribute(obsViewedKey) != nil &&
		p.GetAttribute(obsViewedKey) != false))
	sender.SendVarbit(obsVarbitCutsceneSeen, bit(p81Flag(p, obsCutsceneSeenKey)))
	index := obsSignIndex(o.signOf(p))
	if index < 0 {
		index = 0
	}
	sender.SendVarbit(obsVarbitStarSign, index)
	sender.SendVarbit(obsVarbitChestChoice, o.chestChoice(p))
	sender.SendVarbit(obsVarbitWarnings, p81Attr(p, obsWarningsKey))
	o.syncMouldPresence(p)
}

func (o *observatoryQuest) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= obsStageComplete:
		return []string{"<str>I repaired the Observatory telescope.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case stage == 0:
		return []string{"I can start this quest by speaking to the", "<col=800000>Observatory professor</col> south-west of Ardougne."}
	case stage == obsStagePlanks:
		return []string{"The professor needs <col=800000>three wooden planks</col> for a new tripod."}
	case stage == obsStageBronze:
		return []string{"The professor needs a <col=800000>bronze bar</col> for the telescope tube."}
	case stage == obsStageGlass:
		return []string{"The professor needs <col=800000>molten glass</col> for a replacement lens."}
	case stage == obsStageMould:
		return []string{"The goblins hid the professor's <col=800000>lens mould</col> in the Observatory dungeon."}
	case stage == obsStageLens:
		return []string{"I should use the <col=800000>lens mould</col> with <col=800000>molten glass</col>."}
	default:
		return []string{"The telescope is repaired. I should meet the professor", "at the Observatory and <col=800000>look through the telescope</col>."}
	}
}

func obsReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillCrafting, obsRewardCrafting)
}

func (o *observatoryQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := o.quest.GetStage(p)

	if obsProfessorIDs[ctx.NpcID] {
		switch {
		case stage >= obsStageComplete:
			return p81Variant("Observatory professor", "standard-dialogue-after-observatory-quest")
		case stage == obsStageTelescope:
			if p.GetAttribute(obsViewedKey) != nil && p.GetAttribute(obsViewedKey) != false {
				return p81Variant(obsPage, "after-viewing-the-telescope")
			}
			return p81Variant(obsPage, "entering-the-observatory-talking-to-the-professor")
		case stage == obsStageLens:
			if p81Has(p, obsLensID, 1) {
				return p81Variant(obsPage, "returning-with-the-observatory-lens")
			}
			return p81Variant(obsPage, "returning-with-the-lens-mould-returning-without-the-observatory-lens")
		case stage == obsStageMould:
			if p81Has(p, obsLensMouldID, 1) {
				return p81Variant(obsPage, "returning-with-the-lens-mould")
			}
			return p81Variant(obsPage, "returning-with-molten-glass-returning-without-the-lens-mould")
		case stage == obsStageGlass:
			if p81Has(p, obsMoltenGlassID, 1) {
				return p81Variant(obsPage, "returning-with-molten-glass")
			}
			return p81Variant(obsPage, "returning-with-a-bronze-bar-returning-without-molten-glass")
		case stage == obsStageBronze:
			if p81Has(p, obsBronzeBarID, 1) {
				return p81Variant(obsPage, "returning-with-a-bronze-bar")
			}
			return p81Variant(obsPage, "returning-with-three-planks-returning-without-a-bronze-bar")
		case stage == obsStagePlanks:
			planks := p.Inventory().GetAmount(obsPlankID)
			switch {
			case planks >= 3:
				return p81Variant(obsPage, "returning-with-three-planks")
			case planks > 0:
				return p81Variant(obsPage, "starting-off-returning-without-enough-planks")
			default:
				return p81Variant(obsPage, "starting-off-returning-with-no-planks")
			}
		default:
			return p81Variant(obsPage, "starting-off")
		}
	}

	if ctx.NpcID == obsAssistantNPCID {
		switch {
		case stage >= obsStageClaimedWine:
			return p81Variant("Observatory assistant", "after-observatory-quest-subsequent-dialogue")
		case stage >= obsStageComplete:
			return p81Variant("Observatory assistant", "after-observatory-quest-initial-dialogue")
		case stage == obsStageTelescope:
			return p81Variant(obsPage, "returning-with-the-observatory-lens-talking-to-the-assistant-before-going-up-to-the-observatory")
		case stage == obsStageLens:
			if p81Has(p, obsLensID, 1) {
				return p81Variant(obsPage, "making-the-observatory-lens-talking-to-the-assistant-with-the-observatory-lens")
			}
			return p81Variant(obsPage, "returning-with-the-lens-mould-talking-to-the-assistant-without-the-observatory-lens")
		case stage == obsStageMould:
			if p81Has(p, obsKitchenKeyID, 1) {
				return p81Variant(obsPage, "searching-for-the-lens-mould-speaking-to-the-observatory-assistant-with-the-goblin-kitchen-key")
			}
			return p81Variant(obsPage, "returning-with-molten-glass-talking-to-the-assistant-without-the-lens-mould")
		case stage == obsStageGlass:
			if p81Has(p, obsMoltenGlassID, 1) {
				return p81Variant(obsPage, "returning-with-a-bronze-bar-talking-to-the-assistant-with-molten-glass")
			}
			return p81Variant(obsPage, "returning-with-a-bronze-bar-talking-to-the-assistant-without-molten-glass")
		case stage == obsStageBronze:
			if p81Has(p, obsBronzeBarID, 1) {
				return p81Variant(obsPage, "returning-with-three-planks-talking-to-the-assistant-with-a-bronze-bar")
			}
			return p81Variant(obsPage, "returning-with-three-planks-talking-to-the-assistant-without-a-bronze-bar")
		case stage == obsStagePlanks:
			planks := p.Inventory().GetAmount(obsPlankID)
			switch {
			case planks >= 3:
				return p81Variant(obsPage, "starting-off-talking-to-the-assistant-with-three-planks")
			case planks > 0:
				return p81Variant(obsPage, "starting-off-talking-to-the-assistant-with-less-than-three-planks")
			default:
				return p81Variant(obsPage, "starting-off-talking-to-the-assistant-without-any-planks")
			}
		default:
			return p81Variant("Observatory assistant", "before-observatory-quest")
		}
	}
	return nil
}

var obsSeenSignPattern = regexp.MustCompile(`did see ([a-z]+)`)

// Answers the page's prose conditions; scoped so other
// quests' handlers are not shadowed.
func (o *observatoryQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if !obsProfessorIDs[event.NpcID] && event.NpcID != obsAssistantNPCID {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "has asked the observatory assistant about his real name"):
		return p81Answer(p81Flag(p, obsProfessorNameKey))
	case strings.Contains(value, "no free inventory space") ||
		strings.Contains(value, "does not have inventory space"):
		return p81Answer(p81FreeSlots(p) <= 0)
	case strings.Contains(value, "has inventory space"):
		return p81Answer(p81FreeSlots(p) > 0)
	case strings.Contains(value, "did not see this sign"):
		return p81Answer(true)
	}
	if seen := obsSeenSignPattern.FindStringSubmatch(value); seen != nil {
		sign := o.signOf(p)
		return p81Answer(sign != nil && strings.ToLower(sign.name) == seen[1])
	}
	return nil
}

// The sign the telescope shows, rolled as the quest
// starts (capture tick 131 sends observatory_starsign
// with the stage). Live reads the player's birth sign;
// with none here, one is rolled, keeping OSRS's pure
// protection: no combat-XP sign for a level-1 skill.
func (o *observatoryQuest) rollSign(p *game.Player) *obsSign {
	var fair []*obsSign
	for i := range obsSigns {
		sign := &obsSigns[i]
		if !sign.hasXP || p.Skills().MaxLevel(sign.skill) > 1 {
			fair = append(fair, sign)
		}
	}
	pool := fair
	if len(pool) == 0 {
		for i := range obsSigns {
			pool = append(pool, &obsSigns[i])
		}
	}
	return pool[p81RandInt(len(pool))]
}

func (o *observatoryQuest) ensureSign(p *game.Player) *obsSign {
	if existing := o.signOf(p); existing != nil {
		return existing
	}
	sign := o.rollSign(p)
	p.SetAttribute(obsConstellationKey, sign.name)
	if sender := obsSenderOf(p); sender != nil {
		sender.SendVarbit(obsVarbitStarSign, obsSignIndex(sign))
	}
	return sign
}

func (o *observatoryQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !obsProfessorIDs[event.NPCID] || event.Hook != obsStartHook {
		return
	}
	if o.quest.GetStage(event.Player) >= obsStagePlanks {
		return
	}
	o.ensureSign(event.Player)
	o.quest.SetStage(event.Player, obsStagePlanks)
}

func (o *observatoryQuest) grantConstellationReward(p *game.Player, sign *obsSign) {
	for _, item := range sign.items {
		giveReward(p, item[0], item[1])
	}
	if sign.hasXP {
		p.Skills().AddExperiences(sign.skill, sign.xp)
	}
}

// Ours (when): the key's chest is picked as the
// professor asks for the mould.
func (o *observatoryQuest) rollChestChoice(p *game.Player) {
	choice := p81RandInt(len(obsDungeonChests))
	p.SetAttribute(obsChestChoiceKey, choice)
	if sender := obsSenderOf(p); sender != nil {
		sender.SendVarbit(obsVarbitChestChoice, choice)
	}
}

func obsHandOver(p *game.Player) { p.PerformAnimation(obsAnimHandOver, 0) }

func (o *observatoryQuest) fadeAround(p *game.Player) {
	sender := obsSenderOf(p)
	if sender == nil {
		return
	}
	uid := (161 << 16) | 1
	fade := func(out bool) *session.SubInterfaceMount {
		args := []protocol.ScriptArg{
			protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
			protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
			protocol.ScriptArgInt(50),
		}
		if out {
			args[1] = protocol.ScriptArgInt(255)
			args[3] = protocol.ScriptArgInt(0)
		}
		return sender.MountSubInterfaceWithOptions(uid, 174, 1,
			protocol.WidgetOpenSubOptions{
				PostScripts: []protocol.WidgetScript{
					{ScriptID: 948, Args: args},
				},
			})
	}
	fade(true)
	o.later(p, 2, func() {
		mount := fade(false)
		o.later(p, 3, func() { sender.CloseSubInterfaceMount(mount) })
	})
}

// Item hand-ins, the assistant's wine and the
// after-viewing completion action.
func (o *observatoryQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == obsAssistantNPCID {
		// The initial post-quest chat's "The assistant
		// gives you some wine." hands it over.
		if event.Kind == "message" && event.StepID == obsWineMessage &&
			o.quest.GetStage(p) == obsStageComplete {
			if p81FreeSlots(p) <= 0 {
				return
			}
			p81Give(p, obsJugOfWineID, 1)
			o.quest.SetStage(p, obsStageClaimedWine)
		}
		return
	}
	if !obsProfessorIDs[event.NPCID] {
		return
	}
	stage := o.quest.GetStage(p)
	switch event.StepID {
	case obsPlankHandInAction:
		if stage != obsStagePlanks || !p81Has(p, obsPlankID, 3) {
			return
		}
		obsHandOver(p)
		p81Delete(p, obsPlankID, 3)
		o.quest.SetStage(p, obsStageBronze)
		return
	case obsBronzeHandInAction:
		if stage != obsStageBronze || !p81Has(p, obsBronzeBarID, 1) {
			return
		}
		obsHandOver(p)
		p81Delete(p, obsBronzeBarID, 1)
		o.quest.SetStage(p, obsStageGlass)
		return
	case obsGlassHandInAction:
		if stage != obsStageGlass || !p81Has(p, obsMoltenGlassID, 1) {
			return
		}
		obsHandOver(p)
		p81Delete(p, obsMoltenGlassID, 1)
		o.rollChestChoice(p)
		o.quest.SetStage(p, obsStageMould)
		return
	case obsGlassReturnAction:
		if stage != obsStageMould || !p81Has(p, obsLensMouldID, 1) {
			return
		}
		obsHandOver(p)
		if !p81Has(p, obsMoltenGlassID, 1) {
			p81Give(p, obsMoltenGlassID, 1)
		}
		o.quest.SetStage(p, obsStageLens)
		return
	case obsLensHandInAction:
		// Live hands it over here but takes it at the
		// closing message (tick 1047).
		if stage == obsStageLens && p81Has(p, obsLensID, 1) {
			obsHandOver(p)
		}
		return
	case obsCarriesOnMessage:
		if event.Kind == "message" {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
		return
	case obsGlassBackMessage:
		if event.Kind == "message" {
			event.Box = &game.NpcDialogueBox{Items: []int{obsMoltenGlassID}}
		}
		return
	case obsGoneAheadMessage:
		// A message box, as live shows it (tick 1047).
		if event.Kind == "message" {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
		if stage != obsStageLens || !p81Has(p, obsLensID, 1) {
			return
		}
		p81Delete(p, obsLensID, 1)
		p81Delete(p, obsLensMouldID, 1)
		o.syncMouldPresence(p)
		o.quest.SetStage(p, obsStageTelescope)
		o.fadeAround(p)
		return
	}
	sign := obsSignByAction(event.StepID)
	if sign == nil || stage < obsStageTelescope || o.quest.IsComplete(p) {
		return
	}
	o.quest.Complete(p, CompleteOptions{})
	o.grantConstellationReward(p, sign)
}

// Fill player names and record the assistant's actual
// name revelation.
func (o *observatoryQuest) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !obsProfessorIDs[event.NPCID] && event.NPCID != obsAssistantNPCID {
		return
	}
	if event.NPCID == obsAssistantNPCID &&
		strings.Contains(event.Text, "his name is Mambo-duna") {
		previous := event.Before
		player := event.Player
		event.Before = func() {
			if previous != nil {
				previous()
			}
			p81SetFlag(player, obsProfessorNameKey, true)
		}
	}
	if !strings.Contains(event.Text, "[player name]") {
		return
	}
	event.Text = strings.ReplaceAll(
		strings.ReplaceAll(event.Text, "[player name]", event.Player.GetDisplayName()),
		"[Player name]", event.Player.GetDisplayName())
}

// ---- the dungeon ----

func obsStatement(p *game.Player, text string, then func()) {
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, text))
	if then != nil {
		chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			if sender := obsSenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
			then()
		})))
	}
	manager.StartDialogues(chain)
}

func obsItemBox(p *game.Player, itemID int, text string, then func()) {
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, text))
	if then != nil {
		chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			if sender := obsSenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
			then()
		})))
	}
	manager.StartDialogues(chain)
}

// Swaps a chest loc for its other form, for everyone, as
// live's loc_add_change does.
func (o *observatoryQuest) swapChest(object plugins.GameObject, nextID int) {
	manager := o.api.GetObjectManager()
	if manager == nil || object == nil {
		return
	}
	location := object.Location()
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(nextID, location,
		object.Type(), object.Face(), nil), true)
}

// Open: the message, animation and sound on arrival, the
// open loc a tick later (ticks 466-467).
func (o *observatoryQuest) openChest(p *game.Player, object plugins.GameObject, chest *obsChest) {
	p.SendMessage(obsMsgOpenChest)
	p.PerformAnimation(obsAnimOpenChest, 0)
	if sender := obsSenderOf(p); sender != nil && object != nil {
		loc := object.Location()
		sender.SendObjectAnimation(object.ID(), loc.X, loc.Y, loc.Z,
			object.Type(), object.Face(), obsAnimChestOpens)
		sender.SendSound(obsSoundChestOpen, 1, 0)
	}
	o.later(object, 1, func() { o.swapChest(object, chest.open) })
}

func (o *observatoryQuest) closeChest(p *game.Player, object plugins.GameObject, chest *obsChest) {
	p.SendMessage(obsMsgCloseChest)
	p.PerformAnimation(obsAnimCloseChest, 0)
	if sender := obsSenderOf(p); sender != nil && object != nil {
		loc := object.Location()
		sender.SendObjectAnimation(object.ID(), loc.X, loc.Y, loc.Z,
			object.Type(), object.Face(), obsAnimChestCloses)
		sender.SendSound(obsSoundChestClose, 1, 0)
	}
	o.later(object, 1, func() { o.swapChest(object, chest.closed) })
}

// Search: the look animation, then two ticks later the
// key's box or an empty chest (703-705).
func (o *observatoryQuest) searchChest(p *game.Player, chest *obsChest) {
	p.PerformAnimation(obsAnimSearch, 0)
	o.later(p, 2, func() {
		stage := o.quest.GetStage(p)
		holdsKey := stage >= obsStageMould && stage <= obsStageLens &&
			chest.choice == o.chestChoice(p)
		if !holdsKey {
			p.SendMessage(obsMsgEmptyChest)
			return
		}
		if p81Has(p, obsKitchenKeyID, 1) {
			p.SendMessage(obsMsgHaveKey1)
			p.SendMessage(obsMsgHaveKey2)
			return
		}
		// The key arrives as the box is continued
		// (tick 707).
		obsItemBox(p, obsKitchenKeyID, obsMsgFindKey, func() {
			if !p81Has(p, obsKitchenKeyID, 1) {
				p81Give(p, obsKitchenKeyID, 1)
			}
		})
	})
}

func (o *observatoryQuest) handleChest(event *plugins.ObjectInteractionEvent, option string) bool {
	closed := obsChestByClosed(event.ObjectID)
	open := obsChestByOpen(event.ObjectID)
	switch {
	case closed != nil && option == "open":
		o.openChest(event.Player, event.Object, closed)
	case open != nil && option == "search":
		o.searchChest(event.Player, open)
	case open != nil && option == "close":
		o.closeChest(event.Player, event.Object, open)
	default:
		return false
	}
	event.Handled = true
	return true
}

// The woken guard is up and free: waking, fighting or
// wandering, but not dead or trapped.
func (o *observatoryQuest) guardStillAwake() bool {
	o.mu.Lock()
	awake := o.awake
	o.mu.Unlock()
	if awake == nil || awake.dead {
		return false
	}
	guard := awake.guard
	if guard == nil {
		return true
	}
	if !guard.IsRegistered() || guard.CurrentHitpoints() <= 0 || guard.Dying {
		return false
	}
	at := guard.Location()
	return !(at.X == obsGuardTrapX && at.Y == obsGuardTrapY)
}

// The kitchen gate (door:toggle, before Doors swings
// it): locked without the key, shut while the guard
// sleeps beside it or is awake and free, unlocked once
// by the key, then a gate the player passes through
// (Doors' kitchen gate entry). Going in, the player says
// to be quick.
func (o *observatoryQuest) handleKitchenGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil ||
		!obsKitchenGateIDs[request.ObjectID] {
		return
	}
	p := request.Player
	unlocked := p81Flag(p, obsGateUnlockedKey)
	// Leaving the kitchen is never stopped (live leaves
	// it at tick 888; nothing shows a refusal).
	if p.Location().Y <= obsKitchenSideMaxY {
		return
	}
	refuse := func(message string) {
		p.SendMessage(message)
		request.Handled = true
	}
	if !unlocked && (o.quest.GetStage(p) < obsStageMould ||
		!p81Has(p, obsKitchenKeyID, 1)) {
		// Ours: no capture or Wiki line for trying the
		// gate without its key.
		refuse(obsMsgGateLocked)
		return
	}
	o.mu.Lock()
	awake := o.awake
	o.mu.Unlock()
	// Nobody has woken the sleeping guard at his post
	// beside the gate.
	if awake == nil {
		if unlocked {
			refuse(obsMsgGuardAwake)
		} else {
			refuse(obsMsgGuardAsleep)
		}
		return
	}
	if o.guardStillAwake() {
		refuse(obsMsgGuardAwake)
		return
	}
	if !unlocked {
		p81Delete(p, obsKitchenKeyID, 1)
		p81SetFlag(p, obsGateUnlockedKey, true)
		if sender := obsSenderOf(p); sender != nil {
			sender.SendVarbit(obsVarbitGateUnlocked, 1)
		}
		p.SendMessage(obsMsgGateUnlocks1)
		p.SendMessage(obsMsgGateUnlocks2)
	}
	o.rt.startTranscript(p, obsProfessorNPCID, obsPage, "unlocking-the-kitchen-gate", nil)
}

// Prod: the player prods and the guard stirs on arrival;
// two ticks later the goblin guard is up in his place,
// shouts and attacks (ticks 806-808). He's a real fight;
// killed, or once nobody has fought him for a while, the
// sleeping guard is back at his post. Ours: he can be
// prodded at any stage (the capture prods him at stage 4
// only).
func (o *observatoryQuest) prodSleepingGuard(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	o.mu.Lock()
	if o.awake != nil || !npc.Visible {
		o.mu.Unlock()
		return true
	}
	entry := &obsAwakeGuard{sleeper: npc}
	o.awake = entry
	o.mu.Unlock()
	p.PerformAnimation(obsAnimProd, 0)
	npc.PerformAnimation(obsAnimGuardWakes, 0)
	// Keyed to the wake, not the player: a logout cancels
	// the player's tasks, and a wake left half done would
	// hold the gate shut for everyone.
	o.later(entry, 2, func() {
		o.mu.Lock()
		current := o.awake == entry
		o.mu.Unlock()
		if !current {
			return
		}
		npc.Visible = false
		at := npc.Location()
		guard := o.api.SpawnNpc(obsGoblinGuardNPCID, at, nil)
		if guard == nil {
			o.wakeEnds(entry)
			return
		}
		guard.SetSkipDefaultRespawn(true)
		face := game.Location{X: at.X, Y: at.Y + 1, Z: at.Z}
		guard.SetPositionToFace(&face)
		o.mu.Lock()
		entry.guard = guard
		o.mu.Unlock()
		if shout, ok := o.transcriptLine("prodding-the-goblin-guard", 0); ok {
			guard.ForceChat(shout)
		}
		if p.IsRegistered() && guard.GetCombat() != nil {
			guard.GetCombat().Attack(&p.Mobile)
		}
		o.watchGuard(entry)
	})
	return true
}

func (o *observatoryQuest) wakeEnds(entry *obsAwakeGuard) {
	o.mu.Lock()
	if o.awake != entry {
		o.mu.Unlock()
		return
	}
	o.awake = nil
	o.mu.Unlock()
	if entry.guard != nil && entry.guard.IsRegistered() {
		o.api.RemoveNpc(entry.guard)
	}
	if entry.sleeper != nil {
		entry.sleeper.Visible = true
	}
}

func (o *observatoryQuest) watchGuard(entry *obsAwakeGuard) {
	var check func() bool
	check = func() bool {
		o.mu.Lock()
		current := o.awake == entry
		o.mu.Unlock()
		if !current || entry.dead {
			return false
		}
		guard := entry.guard
		if guard == nil || (!guard.IsRegistered() && !guard.Dying) {
			o.wakeEnds(entry)
			return false
		}
		fighting := false
		if combat := guard.GetCombat(); combat != nil {
			fighting = combat.Target() != nil || combat.Attacker() != nil
		}
		if fighting {
			entry.idle = 0
		} else {
			entry.idle += obsGuardCheckTicks
		}
		if entry.idle >= obsGuardIdleTicks {
			o.wakeEnds(entry)
			return false
		}
		// Re-arm: p81Every ticks every tick; the check
		// cadence is obsGuardCheckTicks via later.
		o.later(entry, obsGuardCheckTicks, func() { check() })
		return false
	}
	o.later(entry, obsGuardCheckTicks, func() { check() })
}

// Killed, the goblin guard no longer stops the gate
// (live opens it as he falls, tick 914); the sleeping
// guard is back at his post once the goblin guard would
// respawn. Ours: no capture shows the sleeper's return,
// so his definition's respawn time stands in.
func (o *observatoryQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	o.mu.Lock()
	entry := o.awake
	o.mu.Unlock()
	if entry == nil || entry.guard != event.NPC {
		return
	}
	entry.dead = true
	respawn := obsGuardRespawnTicks
	if definition := event.NPC.Definition(); definition != nil {
		if ticks := definition.Respawn(); ticks > 0 {
			respawn = ticks
		}
	}
	if respawn < 1 {
		respawn = 1
	}
	o.later(entry, respawn, func() { o.wakeEnds(entry) })
}

// Goblin stove: two message boxes, then the mould two
// ticks after the player's remark (871-876).
func (o *observatoryQuest) inspectStove(p *game.Player) {
	o.syncMouldPresence(p)
	if obsOwnsMould(p) {
		obsStatement(p, obsMsgStoveEmpty, nil)
		return
	}
	if p81FreeSlots(p) <= 0 {
		// Ours: no capture or Wiki line for a full
		// inventory here.
		p.SendMessage(obsMsgNeedFreeSpace)
		return
	}
	obsStatement(p, obsMsgStoveMould, func() {
		p.PerformAnimation(obsAnimOpenChest, 0)
		obsStatement(p, obsMsgStoveShake, func() {
			if remark, ok := o.transcriptLine("inspecting-the-goblin-stove-2", 2); ok {
				p.ForceChat(remark)
			}
			o.later(p, 2, func() {
				if obsOwnsMould(p) || p81FreeSlots(p) <= 0 {
					return
				}
				p81Give(p, obsLensMouldID, 1)
				o.syncMouldPresence(p)
			})
		})
	})
}

// Cast the lens from the mould and molten glass: two
// item boxes two ticks apart (1029-1031).
func (o *observatoryQuest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	if !(ids[0] == obsLensMouldID && ids[1] == obsMoltenGlassID) &&
		!(ids[0] == obsMoltenGlassID && ids[1] == obsLensMouldID) {
		return
	}
	p := event.Player
	if o.quest.GetStage(p) != obsStageLens {
		return
	}
	event.Handled = true
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().Add(
		game.NewActionDialogue(0, game.DialogueActionFunc(func() {
			if sender := obsSenderOf(p); sender != nil {
				sender.SendChatboxInterface(193, false)
				sender.SendClientScript(2868, game.ClientScriptString(""))
				sender.SendInterfaceFlagsRange((193<<16)|0, -1, -1, 0)
				sender.SendItemOnInterfaces((193<<16)|1, obsLensMouldID, 400)
				sender.SendString(obsMsgLensPour, (193<<16)|2)
			}
			o.later(p, 2, func() {
				if !p81Has(p, obsMoltenGlassID, 1) || !p81Has(p, obsLensMouldID, 1) {
					if sender := obsSenderOf(p); sender != nil {
						sender.SendInterfaceRemoval()
					}
					return
				}
				p81Delete(p, obsMoltenGlassID, 1)
				p81Give(p, obsLensID, 1)
				obsItemBox(p, obsLensMouldID, obsMsgLensDone, nil)
			})
		})).WithSelfAdvancing(true))
	manager.StartDialogues(chain)
}

// ---- stairs, the Observatory and its telescope ----

// The surface stairs' "Low level players beware" box; it
// counts each showing (227-236).
func (o *observatoryQuest) warnBeforeDungeon(p *game.Player) {
	shown := p81Attr(p, obsWarningsKey) + 1
	if shown > obsWarningCountMax {
		shown = obsWarningCountMax
	}
	p.SetAttribute(obsWarningsKey, shown)
	o.mu.Lock()
	o.pendingDescent[p] = true
	o.mu.Unlock()
	sender := obsSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(obsVarbitWarnings, shown)
	sender.SendInterfaceScriptWithArgs(obsMainModalScript,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(obsDungeonWarning)
}

// Proceed closes the box and the player is below two
// ticks later (237-239).
func (o *observatoryQuest) dungeonWarningClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	groupID := event.GroupID
	if !event.HasGroupID {
		groupID = event.ButtonID >> 16
	}
	if groupID != obsDungeonWarning {
		return
	}
	child := event.ChildID
	if !event.HasChildID {
		child = event.ButtonID & 0xffff
	}
	if child != obsWarningProceed && child != obsWarningStayOut &&
		child != obsWarningClose {
		return
	}
	p := event.Player
	event.Handled = true
	o.mu.Lock()
	pending := o.pendingDescent[p]
	delete(o.pendingDescent, p)
	o.mu.Unlock()
	if sender := obsSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if child != obsWarningProceed || !pending {
		return
	}
	o.later(p, 2, func() { p81Move(p, obsDungeonNorthLanding) })
}

func (o *observatoryQuest) cutsceneSeen(p *game.Player) {
	p81SetFlag(p, obsCutsceneSeenKey, true)
	if sender := obsSenderOf(p); sender != nil {
		sender.SendVarbit(obsVarbitCutsceneSeen, 1)
	}
}

// The two dungeon stair runs are far from anything
// ClimbLinks can pair, so give them explicit
// destinations: the north stairs lead out to the east
// hill, the south stairs lead up into the Observatory,
// and the surface stairs lead down.
func (o *observatoryQuest) claimObservatoryClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.Player == nil ||
		request.Object == nil {
		return
	}
	p := request.Player
	location := request.Object.Location()
	if request.ObjectID == obsSurfaceStairsID {
		o.warnBeforeDungeon(p)
		request.Handled = true
		return
	}
	if request.ObjectID != obsDungeonStairsID {
		return
	}
	switch {
	case location.X == obsDungeonStairsSouth.X && location.Y == obsDungeonStairsSouth.Y:
		firstVisit := o.quest.GetStage(p) == obsStageTelescope &&
			!p81Flag(p, obsCutsceneSeenKey)
		if !firstVisit || !o.cutscene.start(p) {
			p81Move(p, obsObservatoryLanding)
		}
	case location.X == obsDungeonStairsNorth.X && location.Y == obsDungeonStairsNorth.Y:
		p81Move(p, obsSurfaceStairsLand)
	default:
		return
	}
	request.Handled = true
}

// View: the message and animation on arrival; two ticks
// later the telescope's interface with the player's
// constellation (ticks 1604-1606), and
// observatory_scopelooked the first time.
func (o *observatoryQuest) viewTelescope(p *game.Player) bool {
	stage := o.quest.GetStage(p)
	if stage < obsStageTelescope {
		return false
	}
	sign := o.ensureSign(p)
	p.SendMessage(obsMsgLookScope)
	p.PerformAnimation(obsAnimLookScope, 0)
	o.later(p, 2, func() {
		sender := obsSenderOf(p)
		if stage == obsStageTelescope {
			p.SetAttribute(obsViewedKey, true)
			if sender != nil {
				sender.SendVarbit(obsVarbitScopeLooked, 1)
			}
		}
		if sender == nil {
			return
		}
		// sendInterfaceRawModel has no Go session surface;
		// the widget-set-model packet stands in (the
		// misthalin precedent).
		sender.SendPacket(protocol.EncodeWidgetSetModel(
			(obsTelescopeInterface<<16)|7, sign.model))
		sender.SendInterfaceScriptWithArgs(obsMainModalScript,
			game.ClientScriptInt(0), game.ClientScriptInt(0))
		sender.SendInterface(obsTelescopeInterface)
	})
	return true
}

func (o *observatoryQuest) telescopeClose(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	groupID := event.GroupID
	if !event.HasGroupID {
		groupID = event.ButtonID >> 16
	}
	if groupID != obsTelescopeInterface {
		return
	}
	event.Handled = true
	if sender := obsSenderOf(event.Player); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

// The marked chests, the kitchen stove and the
// telescope.
func (o *observatoryQuest) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := p81OptionOf(event)
	if obsChestByClosed(event.ObjectID) != nil || obsChestByOpen(event.ObjectID) != nil {
		o.handleChest(event, option)
		return
	}
	if obsGoblinStoveIDs[event.ObjectID] && strings.Contains(option, "inspect") {
		if o.quest.GetStage(p) < obsStageMould {
			return
		}
		event.Handled = true
		o.inspectStove(p)
		return
	}
	if obsTelescopeIDs[event.ObjectID] &&
		(strings.Contains(option, "look") || strings.Contains(option, "view")) {
		if o.viewTelescope(p) {
			event.Handled = true
		}
	}
}

func (o *observatoryQuest) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		o.syncHelperState(p)
	}
}

func (o *observatoryQuest) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	o.syncHelperState(event.Player)
	o.rt.refreshQuestList(event.Player, false)
}

func registerObservatoryQuest(rt *runtime, api *plugins.Api) *observatoryQuest {
	o := &observatoryQuest{
		rt: rt, api: api,
		pendingDescent: map[*game.Player]bool{},
	}
	o.cutscene = newObsCutscene(o, api)
	o.quest = rt.registerQuest(api, QuestDef{
		Key:     "observatory_quest",
		Name:    "Observatory Quest",
		VarpID:  obsVarp,
		HasVarp: true,
		// Wine is a post-quest assistant reward; the cache
		// varp completes at 7.
		VarpValue: func(stage int, p *game.Player) int {
			if stage >= obsStageComplete {
				return obsStageComplete
			}
			return stage
		},
		StartedValue:    intPtr(obsStagePlanks),
		CompletionValue: intPtr(obsStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: obsRewardCrafting, Label: "Crafting"},
		},
		RewardItemID:    intPtr(obsUncutSapphireID),
		RewardItemLabel: "An uncut sapphire",
		OtherRewards: []string{
			"A random reward based on the observed constellation",
		},
		BuildJournal: o.journal,
		OnReward:     obsReward,
	})
	api.PersistAttribute(obsViewedKey)
	api.PersistAttribute(obsConstellationKey)
	api.PersistAttribute(obsGateUnlockedKey, false)
	api.PersistAttribute(obsProfessorNameKey, false)
	api.PersistAttribute(obsChestChoiceKey, 0)
	api.PersistAttribute(obsCutsceneSeenKey, false)
	api.PersistAttribute(obsWarningsKey, 0)
	api.OnCustomEvent("player:bootstrap-complete", o.handleBootstrap)
	api.OnCustomEvent("item:discarded", o.handleMouldDiscarded)
	api.OnPlayerDefeated(o.handleMouldAfterDeath)
	api.OnNpcDialogueVariant(o.selectVariant)
	api.OnNpcDialogueCondition(o.answerCondition)
	api.OnNpcInteraction("Sleeping guard", map[string]plugins.NpcInteractionHandler{
		"Prod": o.prodSleepingGuard,
	})
	api.OnNpcDeath(o.handleNpcDeath)
	api.OnCustomEvent("npc-dialogue:hook", o.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", o.handleAction)
	api.OnCustomEvent("npc-dialogue:line", o.handleDialogueLine)
	api.OnCustomEvent("ladders:climb", o.claimObservatoryClimb)
	api.OnCustomEvent("door:toggle", o.handleKitchenGate)
	api.OnInterfaceActionClick(o.dungeonWarningClick)
	api.OnInterfaceActionClick(o.telescopeClose)
	noted := false
	api.OnItemOnItem(o.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(o.handleObjectInteraction)
	api.OnPlayerLogin(o.handleLogin)
	return o
}
