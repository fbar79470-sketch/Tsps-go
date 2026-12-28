package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Holy Grail (HolyGrail.Quest.js, 728 lines, members).
// Every speaking NPC is indexed on the "Holy Grail"
// transcript page, so the ask King Arthur -> Merlin ->
// High Priest chain, Galahad's napkin, the Fisher King
// and Sir Percival's whistle hand-over are all
// transcript-driven. This plugin selects the variant by
// stage, answers the page's prose conditions, gives the
// quest items on the dump's receive actions and runs
// the world mechanics the transcript only describes.
//
// Stages (varp 5): 2 started, 3 spoken to Merlin, 4
// spoken to the High Priest, 7 defeated the Black
// Knight Titan, 8 spoken to the Fisher King, 9 gave
// Percival the whistle, 10 complete. (There is no
// "quest:holy-grail:start" hook in the dump; the quest
// starts on King Arthur's "Yes." choice.) 2 quest
// points, 11,000 Prayer and 15,300 Defence XP.
//
// World mechanics:
//   - The two magic whistles on the top floor of
//     Draynor Manor appear (privately) only while the
//     player carries Galahad's napkin, topped up on
//     entering the room.
//   - A whistle blown under the tower north-west of
//     Brimhaven crosses into the Fisher Realm: the
//     withered realm until Percival is king (stage 9),
//     the restored one (the same map, 128 tiles west)
//     after. Blown in either realm it returns to the
//     tower.
//   - The Black Knight Titan holds the one-tile bridge
//     (his tile is cache-blocked). He regenerates
//     unless the killing blow lands while Excalibur is
//     wielded; a valid kill carries the player past
//     him. Every crossing needs a kill until the realm
//     is restored.
//   - Asking the fisherman how to get into the castle
//     leaves a Grail bell by the dismantled bricks;
//     ringing it there takes the player inside.
//   - The feather points to Sir Percival's sacks in
//     Goblin Village, and opening them with the feather
//     frees him.
//   - The fairy ring BJR opens once the crone has been
//     spoken to and lands in whichever realm the
//     whistle would; the fairy-ring system itself is
//     unported (the arc is deferred), so the destination
//     answer is registered for when it lands.
//
// Gaps (upstream's own): the crone is a chathead only
// (she does not appear beside the High Priest), and Sir
// Percival's "Your father wishes to speak to you."
// option is unreachable because the wiki transcript
// indents the whistle conditions between his two
// options. The last-hitter tracking rides
// OnCombatHitDamage; upstream's onNpcHitModify is
// unported in Go (the Horror from the Deep precedent).

const (
	hgPage              = "Holy Grail"
	hgVarp              = 5
	hgStageStarted      = 2
	hgStageSpokenMerlin = 3
	hgStageSpokenCrone  = 4
	hgStageDefeated     = 7
	hgStageFinding      = 8
	hgStageGivenWhistle = 9
	hgStageComplete     = 10

	hgNapkinItemID      = 15 // HOLY_TABLE_NAPKIN
	hgWhistleItemID     = 16 // MAGIC_WHISTLE
	hgBellItemID        = 17 // GRAIL_BELL
	hgFeatherItemID     = 18 // MAGIC_GOLD_FEATHER
	hgGrailItemID       = 19 // HOLY_GRAIL
	hgCupOfTeaItemID    = 1978
	hgAttackRequirement = 20

	hgSirPercivalNPCID  = 4057
	hgKingPercivalNPCID = 4058
	hgGalahadNPCID      = 4064
	hgFishermanNPCID    = 4065 // FISHERMAN_2
	hgFisherKingNPCID   = 4066
	hgGrailMaidenNPCID  = 4056
	hgTitanNPCID        = 4067
	hgWitheredPeasantID = 4060
	hgRestoredPeasantID = 4061

	hgNapkinActionID    = "IWEKeT"
	hgFeatherActionID   = "QFSQAR"
	hgCompleteActionID  = "MtgzHp"
	hgTeleportActionID  = "jbdCvp"
	hgSackOpenedMsgID   = "VHDHnK"
	hgInsideCastleMsgID = "TXKuhf"
	hgFeatherGivenMsgID = "Vfcrb6"

	hgTitanChallengeOption = "Okay, have at ye oh evil knight!"
	hgFishermanBellOption  = "Any idea how to get into the castle?"
	hgFisherKingSonOption  = "You don't look too well."

	hgPercivalRevealedAttr = "holy-grail:percival-revealed"
	hgRewardPrayerXP       = 11000
	hgRewardDefenceXP      = 15300

	// The withered realm is the restored realm's map 128
	// tiles east.
	hgRealmOffsetX    = 128
	hgWhistlesOnTable = 2
	hgBellRadius      = 4
	hgFeatherNearby   = 5
	hgDungeonMinY     = 6400 // underground maps start here
)

var hgArthurNPCIDs = map[int]bool{3531: true, 4340: true, 5871: true, 8047: true}
var hgMerlinNPCIDs = map[int]bool{3529: true, 4059: true}
var hgHighPriestNPCIDs = map[int]bool{4062: true, 4063: true, 4565: true}

// hgKnightVariants are the round-table knights' Grail
// talk variants.
var hgKnightVariants = map[int]string{
	3519: "asking-the-other-knights-talking-to-sir-lancelot",
	3520: "asking-the-other-knights-talking-to-sir-gawain",
	3521: "asking-the-other-knights-talking-to-sir-kay",
	3522: "asking-the-other-knights-talking-to-sir-bedivere",
	3524: "asking-the-other-knights-talking-to-sir-pellas",
	3525: "asking-the-other-knights-talking-to-sir-lucan",
	4350: "asking-the-other-knights-talking-to-sir-pellas",
	4351: "asking-the-other-knights-talking-to-sir-gawain",
	4352: "asking-the-other-knights-talking-to-sir-kay",
}

// hgDialogueNPCIDs are the NPCs whose transcripts this
// plugin owns; dialogue conditions from anyone else are
// not ours.
var hgDialogueNPCIDs = func() map[int]bool {
	out := map[int]bool{}
	for id := range hgArthurNPCIDs {
		out[id] = true
	}
	for id := range hgMerlinNPCIDs {
		out[id] = true
	}
	for id := range hgHighPriestNPCIDs {
		out[id] = true
	}
	for id := range hgKnightVariants {
		out[id] = true
	}
	for _, id := range []int{
		hgSirPercivalNPCID, hgKingPercivalNPCID, hgWitheredPeasantID,
		hgGalahadNPCID, hgFishermanNPCID, hgFisherKingNPCID,
		hgGrailMaidenNPCID, hgTitanNPCID,
	} {
		out[id] = true
	}
	return out
}()

var (
	// Under the tower north of the Brimhaven gold rocks,
	// where the six heads point; blowing in the realm
	// comes back to its middle.
	hgWhistleArea   = hgBounds{minX: 2740, maxX: 2743, minY: 3234, maxY: 3237}
	hgBrimhavenTile = game.Location{X: 2742, Y: 3236, Z: 0}
	// Both realm arrivals are on the east bank, before
	// the Titan's bridge.
	hgWitheredBounds   = hgBounds{minX: 2740, maxX: 2815, minY: 4665, maxY: 4740}
	hgRestoredBounds   = hgBounds{minX: 2600, maxX: 2700, minY: 4665, maxY: 4740}
	hgWitheredArrival  = game.Location{X: 2793, Y: 4724, Z: 0}
	hgRestoredArrival  = game.Location{X: 2793 - hgRealmOffsetX, Y: 4724, Z: 0}
	hgTitanTile        = game.Location{X: 2791, Y: 4722, Z: 0}
	hgBridgeEastTile   = game.Location{X: 2792, Y: 4722, Z: 0}
	hgBridgeWestTile   = game.Location{X: 2790, Y: 4722, Z: 0}
	hgBellTile         = game.Location{X: 2762, Y: 4694, Z: 0}
	hgBrickTiles       = []game.Location{{X: 2761, Y: 4693, Z: 0}, {X: 2762, Y: 4693, Z: 0}}
	hgCastleInsideTile = game.Location{X: 2762, Y: 4691, Z: 0}
	hgWhistleTableTile = game.Location{X: 3107, Y: 3359, Z: 2}
	hgSacksTile        = game.Location{X: 2962, Y: 3506, Z: 0}
	hgPercivalTile     = game.Location{X: 2960, Y: 3506, Z: 0}
	hgPercivalHouse    = hgBounds{minX: 2958, maxX: 2963, minY: 3504, maxY: 3508}
)

var hgWhistleActionIDs = map[string]bool{"xUC5cW": true, "RwrmfE": true}
var hgTeaReceiveActionIDs = map[string]bool{"7SPxqF": true, "rAfHgn": true}

// hgTeaMessageIDs are "Sir Galahad gives you a cup of
// tea." on each of his four paths.
var hgTeaMessageIDs = map[string]bool{
	"UM_Nt9": true, "B7B2V7": true, "y1Y3N3": true, "lIuD4R": true,
}

// hgStatementMessageIDs are the transcript's boxed lines
// ({{tbox}}); its other messages are chat ({{mes}}).
var hgStatementMessageIDs = func() map[string]bool {
	out := map[string]bool{
		"Nf9LIy": true,                 // Arthur: the combat level warning
		"J6t5U2": true,                 // Galahad hangs a kettle over the fire
		"TCOaoy": true,                 // Galahad passes you a small cloth
		"rp1SrY": true,                 // I am the Black Knight Titan!
		"Afwqnt": true, "d7cNoK": true, // Ting-a-ling-a-ling!
		hgInsideCastleMsgID: true,
		"UgU-C8":            true, hgSackOpenedMsgID: true,
	}
	for id := range hgTeaMessageIDs {
		out[id] = true
	}
	for id := range hgWhistleActionIDs {
		out[id] = true
	}
	return out
}()

type hgBounds struct{ minX, maxX, minY, maxY int }

func (b hgBounds) contains(loc game.Location) bool {
	return loc.X >= b.minX && loc.X <= b.maxX && loc.Y >= b.minY && loc.Y <= b.maxY
}

// FairyRingDestinationEvent is the
// "fairy-rings:destination" payload: the player, the
// ring code and the destination the ring system picked,
// rewritten in place by answerers. No Go fairy-ring
// producer emits it yet (the fairy ring arc is
// deferred); the consumer is registered so the BJR leg
// is live the moment one does (named limit).
type FairyRingDestinationEvent struct {
	Player      *game.Player
	Code        string
	Destination *game.Location
}

type holyGrail struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu sync.Mutex
	// lastTitanHitter is the player whose hit last landed
	// on each Titan: Excalibur must be wielded for the
	// killing blow.
	lastTitanHitter map[*game.NPC]*game.Player
	// percivalBy is the owner-only Percival each player
	// freed from the sacks.
	percivalBy map[*game.Player]*game.NPC
	// openingSack marks players opening the sack: the
	// transcript's "attempts to open the sack" branch is
	// theirs.
	openingSack map[*game.Player]bool
}

func (h *holyGrail) hasItem(p *game.Player, itemID int) bool {
	return p81Has(p, itemID, 1)
}

func (h *holyGrail) ownsGrail(p *game.Player) bool {
	return h.hasItem(p, hgGrailItemID)
}

func (h *holyGrail) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= hgStageComplete:
		return []string{
			"<str>I returned the Holy Grail to Camelot.</str>",
			"<str>Percival took his father's place in the Fisher Realm.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= hgStageGivenWhistle:
		return []string{"Percival has returned to the Fisher Realm. I should take", "the <col=800000>Holy Grail</col> back to <col=800000>King Arthur</col>."}
	case stage >= hgStageFinding:
		return []string{"The Fisher King wants his son <col=800000>Percival</col>, a Knight", "of the Round Table, to return to his castle."}
	case stage >= hgStageSpokenCrone:
		return []string{"A crone told me to blow a whistle where the six stone", "heads face to reach the <col=800000>Fisher King</col>."}
	case stage >= hgStageSpokenMerlin:
		return []string{"<str>King Arthur sent me to recover the Holy Grail.</str>", "Merlin suggested a holy island, or <col=800000>Sir Galahad</col>."}
	case stage >= hgStageStarted:
		return []string{"<str>King Arthur sent me to recover the Holy Grail.</str>", "I should speak to <col=800000>Merlin</col> in his Camelot workshop."}
	default:
		return []string{"I can start this quest by talking to <col=800000>King Arthur</col> in <col=800000>Camelot</col>."}
	}
}

func hgReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	p.Skills().AddExperiences(game.SkillPrayer, hgRewardPrayerXP)
	p.Skills().AddExperiences(game.SkillDefence, hgRewardDefenceXP)
}

func (h *holyGrail) questComplete(p *game.Player, key string) bool {
	quest := h.rt.questByKey(key)
	return quest != nil && quest.IsComplete(p)
}

func (h *holyGrail) merlinsCrystalIncomplete(p *game.Player) bool {
	quest := h.rt.questByKey("merlins_crystal")
	return quest != nil && !quest.IsComplete(p)
}

func (h *holyGrail) arthurVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= hgStageComplete:
		// King's Ransom has its own after-quest lines.
		if h.questComplete(p, "kings_ransom") {
			return nil
		}
		return p81Variant("King Arthur", "standard-dialogue-after-completing-holy-grail")
	case stage >= hgStageGivenWhistle:
		if h.ownsGrail(p) {
			return p81Variant(hgPage, "talking-to-king-arthur-2")
		}
		return p81Variant(hgPage, "talking-to-merlin-updating-king-arthur")
	case stage >= hgStageFinding:
		return p81Variant(hgPage, "talking-to-king-arthur")
	case stage >= hgStageSpokenMerlin:
		return p81Variant(hgPage, "talking-to-merlin-updating-king-arthur")
	case stage >= hgStageStarted:
		return p81Variant(hgPage, "starting-off-subsequent-dialogue-with-king-arthur")
	default:
		return p81Variant(hgPage, "starting-off")
	}
}

func (h *holyGrail) merlinVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	if stage >= hgStageComplete {
		if h.questComplete(p, "kings_ransom") {
			return nil
		}
		return p81Variant("Merlin", "after-holy-grail")
	}
	if stage < hgStageStarted {
		return nil
	}
	if stage == hgStageStarted {
		h.quest.SetStage(p, hgStageSpokenMerlin)
	}
	return p81Variant(hgPage, "talking-to-merlin")
}

func (h *holyGrail) percivalVariant(stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= hgStageComplete:
		return p81Variant("Sir Percival", "standard-dialogue-after-holy-grail-in-the-goblin-village")
	case stage >= hgStageGivenWhistle:
		return p81Variant(hgPage, "talking-to-sir-percival-subsequent-dialogue-with-sir-percival")
	case stage >= hgStageFinding:
		return p81Variant(hgPage, "talking-to-sir-percival")
	default:
		return nil
	}
}

func (h *holyGrail) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := h.quest.GetStage(p)
	during := stage >= hgStageStarted && stage < hgStageComplete
	switch {
	case hgArthurNPCIDs[npcID]:
		// Arthur's Merlin's Crystal start comes first;
		// Holy Grail only opens once it is done.
		if h.merlinsCrystalIncomplete(p) {
			return nil
		}
		return h.arthurVariant(p, stage)
	case hgMerlinNPCIDs[npcID]:
		// Merlin's Crystal owns Merlin until it is
		// finished; Holy Grail's chain only starts after
		// Arthur.
		if h.merlinsCrystalIncomplete(p) {
			return nil
		}
		return h.merlinVariant(p, stage)
	case hgHighPriestNPCIDs[npcID]:
		// The player opens with "I am in search of the
		// Holy Grail", so only once Merlin has sent them.
		if stage < hgStageSpokenMerlin || stage >= hgStageComplete {
			return nil
		}
		if stage == hgStageSpokenMerlin {
			h.quest.SetStage(p, hgStageSpokenCrone)
		}
		return p81Variant(hgPage, "talking-to-the-high-priest-of-entrana")
	case npcID == hgGalahadNPCID:
		if during {
			return p81Variant(hgPage, "talking-to-sir-galahad")
		}
		return nil
	case npcID == hgFishermanNPCID:
		return p81Variant(hgPage, "talking-to-the-fisherman")
	case npcID == hgFisherKingNPCID:
		return p81Variant(hgPage, "talking-to-the-fisher-king")
	case npcID == hgGrailMaidenNPCID:
		place := p.Location()
		if ctx.NPC != nil {
			place = ctx.NPC.Location()
		}
		if hgRestoredBounds.contains(place) {
			return p81Variant("Grail Maiden", "talking-to-them-inside-the-castle")
		}
		return p81Variant(hgPage, "ringing-the-grail-bell-talking-to-a-grail-maiden")
	case npcID == hgSirPercivalNPCID:
		return h.percivalVariant(stage)
	case hgKnightVariants[npcID] != "":
		// The Grail round-table talk is only Holy Grail's
		// after Merlin's Crystal and its own start.
		if h.merlinsCrystalIncomplete(p) || !during {
			return nil
		}
		return p81Variant(hgPage, hgKnightVariants[npcID])
	case npcID == hgWitheredPeasantID:
		return p81Variant(hgPage, "talking-to-the-fisherman-peasant")
	case npcID == hgRestoredPeasantID:
		return p81Variant("Peasant", "standard-dialogue-after-holy-grail")
	}
	return nil
}

func (h *holyGrail) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !hgDialogueNPCIDs[event.NpcID] {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	combat := p.Skills().CombatLevel()
	switch {
	case strings.Contains(value, "combat level is less than 50"):
		return p81Answer(combat < 50)
	case strings.Contains(value, "combat level is more than 50"):
		return p81Answer(combat >= 50)
	case strings.Contains(value, "talked to the high priest of entrana first"):
		return p81Answer(h.quest.GetStage(p) >= hgStageSpokenCrone)
	case strings.Contains(value, "defeats the black knight titan") ||
		strings.Contains(value, "uses the excalibur"):
		// The Titan's defeat lines play when he dies, not
		// when he is challenged.
		return p81Answer(false)
	case strings.Contains(value, "does not have the whistle"):
		return p81Answer(!h.hasItem(p, hgWhistleItemID))
	case strings.Contains(value, "has the magic whistle"):
		return p81Answer(h.hasItem(p, hgWhistleItemID))
	case strings.Contains(value, "loses the feather"):
		return p81Answer(!h.hasItem(p, hgFeatherItemID))
	case strings.Contains(value, "does not have enough inventory space"):
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	case strings.Contains(value, "has one free inventory space"):
		return p81Answer(p.Inventory() == nil || !p.Inventory().IsFull())
	case strings.Contains(value, "talks to him again"):
		return p81Answer(false)
	case strings.Contains(value, "rings the grail bell but is not by"):
		return p81Answer(!hgByTheBricks(p.Location()))
	case strings.Contains(value, "at least four tiles by the dismantled bricks"):
		return p81Answer(hgByTheBricks(p.Location()))
	case strings.Contains(value, "prods at the sacks"):
		// The sack prose belongs to opening the sack, not
		// to talking to Percival after.
		return p81Answer(false)
	case strings.Contains(value, "attempts to open the sack"):
		h.mu.Lock()
		opening := h.openingSack[p]
		h.mu.Unlock()
		return p81Answer(opening)
	}
	return nil
}

func (h *holyGrail) meetsSkillRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAttack) >= hgAttackRequirement
}

// startQuest: King Arthur's "Yes." starts the quest. The
// same NPC and choice text accept Merlin's Crystal's
// start while that quest is incomplete, and that choice
// is not ours, so defer until the prerequisite is done.
func (h *holyGrail) startQuest(p *game.Player, option string) {
	if h.quest.GetStage(p) != 0 {
		return
	}
	if h.merlinsCrystalIncomplete(p) {
		return
	}
	letters := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return r
		}
		return -1
	}, option)
	if strings.ToLower(letters) != "yes" {
		return
	}
	if !h.meetsSkillRequirements(p) {
		p.SendMessage("You need an Attack level of at least 20 to start this quest.")
		return
	}
	h.quest.SetStage(p, hgStageStarted)
}

func (h *holyGrail) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	switch {
	case hgArthurNPCIDs[npcID]:
		h.startQuest(p, option)
	case npcID == hgTitanNPCID && option == hgTitanChallengeOption:
		// Not aggressive until spoken to.
		if event.NPC != nil && event.NPC.GetCombat() != nil {
			event.NPC.GetCombat().Attack(&p.Mobile)
		}
	case npcID == hgFishermanNPCID && option == hgFishermanBellOption:
		h.leaveBell(p)
	case npcID == hgFisherKingNPCID && option == hgFisherKingSonOption:
		stage := h.quest.GetStage(p)
		if stage == hgStageSpokenCrone || stage == hgStageDefeated {
			h.quest.SetStage(p, hgStageFinding)
		}
	}
}

func (h *holyGrail) giveOnce(p *game.Player, itemID int) {
	if h.hasItem(p, itemID) || (p.Inventory() != nil && p.Inventory().IsFull()) {
		return
	}
	p81Give(p, itemID, 1)
}

func hgWithin(loc, tile game.Location, radius int) bool {
	return loc.Z == tile.Z &&
		absInt(loc.X-tile.X) <= radius && absInt(loc.Y-tile.Y) <= radius
}

func hgInFisherRealm(loc game.Location) bool {
	// The Grail castles' upper floors are planes 1 and 2,
	// so ignore the plane.
	return hgWitheredBounds.contains(loc) || hgRestoredBounds.contains(loc)
}

func hgInWhistleArea(loc game.Location) bool {
	return loc.Z == 0 && hgWhistleArea.contains(loc)
}

func hgByTheBricks(loc game.Location) bool {
	for _, tile := range hgBrickTiles {
		if hgWithin(loc, tile, hgBellRadius) {
			return true
		}
	}
	return false
}

func hgStatement(p *game.Player, text string, after func()) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewStatementDialogue(0, text))
	if after != nil {
		builder.Add(game.NewActionDialogue(1, game.DialogueActionFunc(after)))
	}
	p.GetDialogueManager().StartDialogues(builder)
}

// whistleTo: the whistle's travel follows the usual
// teleport rules (busy, Tele Block, areas that forbid
// it).
func (h *holyGrail) whistleTo(p *game.Player, tile game.Location) {
	if !game.CheckTeleportReqs(p, tile, 20, "") {
		return
	}
	game.ConfirmTeleport(p, tile, func(item *game.Item) {
		game.Teleport(p, tile, game.TeleportTypeNormal, nil, nil)
	}, 20, game.TeleportConfirmOptions{})
}

func (h *holyGrail) blowWhistle(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	location := p.Location()
	if hgInFisherRealm(location) {
		h.whistleTo(p, hgBrimhavenTile)
		return true
	}
	if !hgInWhistleArea(location) {
		hgStatement(p, "The whistle makes no noise. It will not work in this location.", nil)
		return true
	}
	if h.quest.GetStage(p) >= hgStageGivenWhistle {
		h.whistleTo(p, hgRestoredArrival)
	} else {
		h.whistleTo(p, hgWitheredArrival)
	}
	return true
}

// resolveFairyRingDestination: BJR's cache tile is in
// the restored realm; before Percival is king the ring
// there is the withered realm's, 128 tiles east (as the
// whistle).
func (h *holyGrail) resolveFairyRingDestination(payload any) {
	request, ok := payload.(*FairyRingDestinationEvent)
	if !ok || request == nil || request.Player == nil || request.Destination == nil {
		return
	}
	if request.Code != "BJR" || h.quest.GetStage(request.Player) >= hgStageGivenWhistle {
		return
	}
	destination := *request.Destination
	destination.X += hgRealmOffsetX
	request.Destination = &destination
}

// ringGrailBell: ringing the bell by the dismantled
// bricks — the transcript's two conditions pick the
// outcome.
func (h *holyGrail) ringGrailBell(event *plugins.PluginItemActionEvent) bool {
	h.rt.startTranscript(event.Player, hgGrailMaidenNPCID, hgPage, "ringing-the-grail-bell", nil)
	return true
}

// blowFeather: the feather points to Percival's sacks —
// in his house, near them, or a compass direction.
func (h *holyGrail) blowFeather(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	location := p.Location()
	if location.Z != 0 || location.Y >= hgDungeonMinY {
		p.SendMessage("The feather doesn't seem to work here...")
		return true
	}
	if hgPercivalHouse.contains(location) {
		p.SendMessage("The feather points at the sacks.")
		return true
	}
	dx := hgSacksTile.X - location.X
	dy := hgSacksTile.Y - location.Y
	if absInt(dx) <= hgFeatherNearby && absInt(dy) <= hgFeatherNearby {
		p.SendMessage("The feather points to somewhere nearby.")
		return true
	}
	northSouth := "south"
	if dy > 0 {
		northSouth = "north"
	}
	eastWest := "west"
	if dx > 0 {
		eastWest = "east"
	}
	switch {
	case absInt(dx) == absInt(dy):
		p.SendMessage("The feather points to the " + northSouth + eastWest + ".")
	case absInt(dx) > absInt(dy):
		p.SendMessage("The feather points to the " + eastWest + ".")
	default:
		p.SendMessage("The feather points to the " + northSouth + ".")
	}
	return true
}

// leaveForPlayer tops the player's private ground items
// of itemID on tile up to count (never goes global).
func (h *holyGrail) leaveForPlayer(p *game.Player, itemID int, tile game.Location, count int) {
	manager := h.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	lying := 0
	for _, ground := range manager.Items() {
		if ground != nil && ground.ItemID == itemID &&
			ground.Position == tile && ground.Owner == p.Username {
			lying++
		}
	}
	for ; lying < count; lying++ {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, tile,
			itemID, 1, nil, false, -1, false, nil))
	}
}

// enterWhistleRoom: the two whistles are only perceived
// while carrying the napkin; re-entering the room
// respawns them.
func (h *holyGrail) enterWhistleRoom(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !h.hasItem(event.Player, hgNapkinItemID) {
		return
	}
	h.leaveForPlayer(event.Player, hgWhistleItemID, hgWhistleTableTile, hgWhistlesOnTable)
}

// leaveBell: one bell at a time, and none once the
// quest is done.
func (h *holyGrail) leaveBell(p *game.Player) {
	if h.quest.GetStage(p) >= hgStageComplete || h.hasItem(p, hgBellItemID) {
		return
	}
	h.leaveForPlayer(p, hgBellItemID, hgBellTile, 1)
}

// pickUpGrail: the Grail can't be taken before Percival
// is king, nor twice.
func (h *holyGrail) pickUpGrail(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != hgGrailItemID {
		return
	}
	p := event.Player
	if h.ownsGrail(p) {
		hgStatement(p, "You feel that taking more than one Holy Grail might be greedy...", nil)
		event.Handled = true
		return
	}
	if h.quest.GetStage(p) < hgStageGivenWhistle {
		hgStatement(p, "You feel that the Grail shouldn't be moved. You must complete some task here before you are worthy.", nil)
		event.Handled = true
	}
}

// trackTitanHit records the player whose hit last landed
// on the Titan (upstream onNpcHitModify, unported; the
// damage hook carries the same facts).
func (h *holyGrail) trackTitanHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	attacker := event.Attacker.AsPlayer()
	if npc == nil || attacker == nil || npc.ContentID() != hgTitanNPCID {
		return
	}
	h.mu.Lock()
	h.lastTitanHitter[npc] = attacker
	h.mu.Unlock()
}

func hgWieldsExcalibur(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().GetWeapon().ID() == excaliburItemID
}

// handleTitanDeath: without Excalibur he regenerates to
// full; with it the player may pass.
func (h *holyGrail) handleTitanDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil || event.NPC.ContentID() != hgTitanNPCID {
		return
	}
	npc := event.NPC
	h.mu.Lock()
	player := h.lastTitanHitter[npc]
	delete(h.lastTitanHitter, npc)
	h.mu.Unlock()
	if player == nil && npc.GetCombat() != nil {
		player = npc.GetCombat().GetKiller(false)
	}
	if player == nil {
		return
	}
	if !hgWieldsExcalibur(player) {
		event.PreventDeath = true
		npc.SetHitpoints(npc.Definition().Hitpoints())
		if npc.GetCombat() != nil {
			npc.GetCombat().Reset()
		}
		hgStatement(player, "Puny mortal... You cannot defeat me...", nil)
		player.SendMessage("Maybe you need something more to beat the titan?")
		return
	}
	player.SendMessage("Well done! You have defeated the Black Knight Titan!")
	if h.quest.GetStage(player) == hgStageSpokenCrone {
		h.quest.SetStage(player, hgStageDefeated)
	}
	east := player.Location().X > hgTitanTile.X
	if player.GetCombat() != nil {
		player.GetCombat().Reset()
	}
	if east {
		p81Move(player, hgBridgeWestTile)
	} else {
		p81Move(player, hgBridgeEastTile)
	}
}

// talkToTitan: the dialogue index binds neither the
// Titan (his lines are boxes, not speech) nor King
// Percival (only his own page) to the Holy Grail page,
// so their Talk-to starts it here.
func (h *holyGrail) talkToTitan(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hgTitanNPCID ||
		h.quest.GetStage(event.Player) < hgStageStarted {
		return false
	}
	return h.rt.startTranscript(event.Player, event.NpcID, hgPage,
		"encountering-the-black-knight-titan", event.NPC)
}

func (h *holyGrail) talkToKingPercival(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		h.quest.GetStage(event.Player) < hgStageGivenWhistle {
		return false
	}
	return h.rt.startTranscript(event.Player, event.NpcID, hgPage,
		"talking-to-sir-percival-talking-to-sir-percival-at-the-fisher-realm", event.NPC)
}

func (h *holyGrail) percivalRevealed(p *game.Player) bool {
	return p.GetAttribute(hgPercivalRevealedAttr) == true
}

// revealPercival: owner-only Percival spawns when his
// sack is opened.
func (h *holyGrail) revealPercival(p *game.Player) *game.NPC {
	p.SetAttribute(hgPercivalRevealedAttr, true)
	h.mu.Lock()
	existing := h.percivalBy[p]
	h.mu.Unlock()
	if existing != nil {
		return existing
	}
	npc := p81SpawnOwner(h.api, hgSirPercivalNPCID, hgPercivalTile, p)
	if npc != nil {
		npc.SetOwner(p)
		h.mu.Lock()
		h.percivalBy[p] = npc
		h.mu.Unlock()
	}
	return npc
}

func (h *holyGrail) clearPercival(p *game.Player) {
	h.mu.Lock()
	npc := h.percivalBy[p]
	delete(h.percivalBy, p)
	h.mu.Unlock()
	if npc != nil && h.api != nil {
		h.api.RemoveNpc(npc)
	}
}

// percivalsSacks: other "Sacks" locs share the name;
// Percival's are the pair in the east house.
func hgPercivalsSacks(event *plugins.ObjectInteractionEvent) bool {
	return hgWithin(event.Location, hgSacksTile, 1)
}

func (h *holyGrail) prodSacks(event *plugins.ObjectInteractionEvent) bool {
	if !hgPercivalsSacks(event) {
		return false
	}
	hgStatement(event.Player, "You hear a muffled groan. The sack wriggles slightly.", nil)
	event.Handled = true
	return true
}

// openSacks: open (not prod) with the feather in the
// inventory, and Percival comes out.
func (h *holyGrail) openSacks(event *plugins.ObjectInteractionEvent) bool {
	if !hgPercivalsSacks(event) {
		return false
	}
	p := event.Player
	ready := h.quest.GetStage(p) == hgStageFinding &&
		h.hasItem(p, hgFeatherItemID) && !h.percivalRevealed(p)
	if !ready {
		return h.prodSacks(event)
	}
	percival := h.revealPercival(p)
	h.mu.Lock()
	h.openingSack[p] = true
	h.mu.Unlock()
	h.rt.startTranscript(p, hgSirPercivalNPCID, hgPage,
		"talking-to-sir-percival", percival)
	event.Handled = true
	return true
}

// handleMessage boxes the transcript's {{tbox}} lines,
// and runs the ones that move or give something.
func (h *holyGrail) handleMessage(event *game.NpcDialogueActionEvent) {
	p, stepID := event.Player, event.StepID
	if hgStatementMessageIDs[stepID] {
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
	if stepID == hgFeatherGivenMsgID {
		event.Box = &game.NpcDialogueBox{Items: []int{hgFeatherItemID}}
	}
	if hgTeaMessageIDs[stepID] {
		h.giveOnce(p, hgCupOfTeaItemID)
		if h.api != nil {
			h.api.EmitCustomEvent("diary:task", map[string]any{
				"player": p,
				"diary":  "kandarin",
				"task":   "have-galahad-make-you-a-cup-of-tea",
			})
		}
	}
	if stepID == hgSackOpenedMsgID {
		h.mu.Lock()
		delete(h.openingSack, p)
		h.mu.Unlock()
	}
	if stepID == hgInsideCastleMsgID {
		event.After = func() { p81Move(p, hgCastleInsideTile) }
	}
	if hgWhistleActionIDs[stepID] {
		p81Delete(p, hgWhistleItemID, 1)
		if h.quest.GetStage(p) < hgStageGivenWhistle {
			h.quest.SetStage(p, hgStageGivenWhistle)
		}
	}
}

func (h *holyGrail) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Kind == "message" {
		h.handleMessage(event)
		return
	}
	p, stepID := event.Player, event.StepID
	switch {
	case stepID == hgCompleteActionID:
		if !h.quest.IsComplete(p) && h.quest.GetStage(p) >= hgStageGivenWhistle &&
			h.ownsGrail(p) {
			h.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	case stepID == hgNapkinActionID:
		h.giveOnce(p, hgNapkinItemID)
		event.Handled = true
	case stepID == hgFeatherActionID:
		h.giveOnce(p, hgFeatherItemID)
		event.Handled = true
	case hgTeaReceiveActionIDs[stepID]:
		// The tea is handed over on Galahad's message
		// line; the receive marker repeats it.
		event.Handled = true
	case stepID == hgTeleportActionID:
		p81Move(p, hgBrimhavenTile)
		event.Handled = true
	}
}

func registerHolyGrail(rt *runtime, api *plugins.Api) *holyGrail {
	h := &holyGrail{
		rt: rt, api: api,
		lastTitanHitter: map[*game.NPC]*game.Player{},
		percivalBy:      map[*game.Player]*game.NPC{},
		openingSack:     map[*game.Player]bool{},
	}
	h.quest = rt.registerQuest(api, QuestDef{
		Key:             "holy_grail",
		Name:            hgPage,
		VarpID:          hgVarp,
		HasVarp:         true,
		StartedValue:    intPtr(hgStageStarted),
		CompletionValue: intPtr(hgStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: hgRewardPrayerXP, Label: "Prayer"},
			{SkillID: game.SkillDefence, Amount: hgRewardDefenceXP, Label: "Defence"},
		},
		// The player already holds the Grail; it is only
		// the scroll's picture, not a second one.
		ScrollItemID: intPtr(hgGrailItemID),
		OtherRewards: []string{"Access to the Fisher Realm"},
		BuildJournal: h.journal,
		OnReward:     hgReward,
	})
	rt.holyGrail = h
	api.PersistAttribute(hgPercivalRevealedAttr, false)
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", h.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", h.handleAction)
	api.OnItemActionNamed("Magic whistle", map[string]plugins.ItemActionHandler{
		"Blow": h.blowWhistle,
	}, nil)
	api.OnItemActionNamed("Grail bell", map[string]plugins.ItemActionHandler{
		"Ring": h.ringGrailBell,
	}, nil)
	api.OnItemActionNamed("Magic gold feather", map[string]plugins.ItemActionHandler{
		"Blow-on": h.blowFeather,
	}, nil)
	api.OnNpcInteraction("Black Knight Titan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.talkToTitan,
	})
	api.OnNpcInteraction("King Percival", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.talkToKingPercival,
	})
	api.OnObjectInteractionNamed("Sacks", map[string]plugins.ObjectInteractionHandler{
		"Prod": h.prodSacks,
		"Open": h.openSacks,
	})
	// The whistle room south of Professor Oddenstein, top
	// floor of Draynor Manor; the door at 3106,3361 lands
	// on its north row.
	api.OnZoneEnter(&plugins.Zone{
		MinX: 3104, MaxX: 3112, MinY: 3357, MaxY: 3361, Levels: []int{2},
	}, h.enterWhistleRoom)
	api.OnGroundItemPickup(h.pickUpGrail)
	api.OnCombatHitDamage(h.trackTitanHit)
	api.OnNpcBeforeDeath(h.handleTitanDeath)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			h.clearPercival(event.Player)
		}
	})
	api.OnCustomEvent("fairy-rings:destination", h.resolveFairyRingDestination)
	return h
}
