package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Prying Times (members), ported from
// PryingTimes.Quest.js (953 lines).
//
// The words come from the "Prying Times" transcript page;
// this supplies the variant selector for 'Squawking' Steve
// Beanie, the prose-condition answers, the ledger-table
// and crate interactions, the crowbar hand-out from
// Thurgo, the drink troll, the journal and the rewards.
//
// Stages (varbit 18317 "quest_pry", varp 4960 bits 0-6):
// 5 courier task accepted (Steve writes it into the
// captain's log), 10 looty delivered, 15 Steve asks for a
// 'special key', 20 crowbar made by Thurgo, 25 'key'
// shown to Steve (test the grog), 30 told Steve the key
// works / open the crate, 35 complete. Sibling bits 18318
// quest_pry_steve_log / 18319 quest_pry_thurgo_met /
// 18320 quest_pry_reward are mirrored client-side as the
// stage reaches them.
//
// Thurgo is shared with The Knight's Sword (a Prying
// Times requirement), whose variant hook answers for him
// once it is complete. This takes his Talk-to over only
// while the quest needs the crowbar and replays the
// "making-a-key-talking-to-thurgo" variant itself; every
// other time it falls through.
//
// Objects missing from this world's maps are placed at
// their quest-helper tiles on first login/startup: the
// floating grog crate north-west of The Pandemonium
// (3013,2998) and Steve's locked crate behind the bar
// (3048,2965). Steve Beanie (base 14967, shown as
// 14968/14969) is owner-spawned at (3050,2966).
//
// The delivery is port task 600 ("Pandemonium pirate
// looty delivery"): Steve writes that real task row into
// a free slot of the sailing port-tasks state
// ("port-tasks:slots") and the ordinary ledger tables
// take and deposit its crate; delivery is confirmed by
// the completed-task counter rising, as upstream.
//
// Rewards: 1 Quest point, 1,000 Smithing XP, 800 Sailing
// XP, 25 sawmill coupon (oak plank), ability to chart
// forgotten drinks and unlimited crowbars from the crate
// of crowbars.
//
// Gaps/seams:
// - Pandemonium is unported, so the start requirement
//   and Steve's ownership read through the registry and
//   fail closed (not complete): Steve keeps his standard
//   dialogue and the quest cannot start until Pandemonium
//   lands, as upstream with that plugin absent.
// - The floating crate sits on the north-west shore so it
//   is reachable; "on deck" is aboard (varbit 19136 or
//   an at-sea boat) within 12 tiles of the crate tile.
// - The drink confirmation is wrapped in an "unavailable"
//   marker in the dump; the variant is replayed with that
//   wrapper expanded, as upstream.
// - The drink troll is owner-spawned at the player's
//   tile; there is no deck-enter seam for quests, so on a
//   boat he may not stand on the virtual deck. He stays
//   until killed or logout.
// - Steve has no post-quest variant, so a completed
//   player yields back to Pandemonium's post-quest page
//   (upstream's subsequent-variant note does not apply
//   while that quest is absent).

const (
	pryPage = "Prying Times"

	pryVarp           = 4960 // quest_pry_main
	pryVarbitStage    = 18317
	pryVarbitSteveLog = 18318
	pryVarbitThurgo   = 18319
	pryVarbitReward   = 18320
	pryVarbitBoarded  = 19136 // sailing_boarded_boat

	pryStageAccepted   = 5
	pryStageDelivered  = 10
	pryStageToldSteve  = 15
	pryStageHasCrowbar = 20
	pryStageTestKey    = 25
	pryStageOpenCrate  = 30
	pryStageComplete   = 35

	prySteveBaseNPC = 14967
	prySteveNPC     = 14968
	prySteveNPC2    = 14969
	pryThurgoNPC    = 4733
	pryDrinkTroll   = 15164

	pryCaptainsLog     = 31985
	pryCaptainsLogFull = 31986
	pryCrateOfLooty    = 32808
	pryCrowbarItem     = 31807
	pryStoutItem       = 31833
	prySawmillCoupon   = 32085
	pryHammerItem      = 2347
	pryImcandoHammer   = 25644
	prySteelBarItem    = 2353
	pryRedberryPie     = 2325

	pryPortSarimLedger   = 60320
	pryPandemoniumLedger = 60321
	pryGrogCrateObject   = 58405
	prySteveCrateObject  = 59283
	pryCrowbarCrateObj   = 58406

	pryDeliveryTaskID    = 600
	prySmithingLevel     = 30
	prySailingLevel      = 12
	pryRecommendedCombat = 10
	prySmithingXP        = 1000
	prySailingXP         = 800
	prySawmillCoupons    = 25
	pryChartedDrink      = "drink_crate_prying_times"
	pryGrogDeckRange     = 12
	pryFineUnitsPerTile  = 128

	prySteveLogAttribute    = "prying-times:steve-log"
	pryDeliveryAssignedAttr = "prying-times:delivery-assigned"
	pryDeliveryBaselineAttr = "prying-times:delivery-baseline"
	pryStageVersionAttr     = "prying-times:stage-v2"
	pryThurgoMetAttr        = "prying-times:thurgo-met"
	pryDrankStoutAttr       = "prying-times:drank-stout"
	pryToldSteveAttr        = "prying-times:told-steve"

	// The sailing port-tasks state this writes through.
	pryPortSlotsAttr     = "port-tasks:slots"
	pryPortCompletedAttr = "port-tasks:completed"
	pryPortSlotVarbit0   = 19574 // +3 a slot: id, taken, delivered
	pryPortMaxSlots      = 5
)

var (
	pryGrogCrateTile  = game.Location{X: 3013, Y: 2998, Z: 0}
	prySteveCrateTile = game.Location{X: 3048, Y: 2965, Z: 0}
	prySteveSpawn     = game.Location{X: 3050, Y: 2966, Z: 0}
)

func pryIsSteve(npcID int) bool {
	return npcID == prySteveNPC || npcID == prySteveNPC2
}

type pryingTimes struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	objectsInstalled bool
	finalCrateObject plugins.GameObject
	steveByPlayer    map[*game.Player]*game.NPC
	trollByPlayer    map[*game.Player]*game.NPC
}

func (q *pryingTimes) holdsCaptainsLog(p *game.Player) bool {
	return p81Has(p, pryCaptainsLog, 1) || p81Has(p, pryCaptainsLogFull, 1)
}

// pandemoniumComplete reads the prerequisite through the
// registry; unported reads false (fail closed).
func (q *pryingTimes) pandemoniumComplete(p *game.Player) bool {
	return k132aQuestComplete(q.rt, p, "pandemonium")
}

func (q *pryingTimes) questActive(p *game.Player) bool {
	return q.quest.IsStarted(p) && !q.quest.IsComplete(p)
}

func (q *pryingTimes) steveLogWritten(p *game.Player) bool {
	return p81Flag(p, prySteveLogAttribute)
}

func (q *pryingTimes) drankStout(p *game.Player) bool {
	return p81Flag(p, pryDrankStoutAttr)
}

func (q *pryingTimes) toldSteve(p *game.Player) bool {
	return p81Flag(p, pryToldSteveAttr)
}

func (q *pryingTimes) hasOpenPortTaskSlot(p *game.Player) bool {
	request := map[string]any{"player": p, "available": false}
	q.rt.emitEvent("sailing:has-port-task-slot", request)
	available, _ := request["available"].(bool)
	return available
}

func (q *pryingTimes) meetsStartRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillSmithing) >= prySmithingLevel &&
		p.Skills().MaxLevel(game.SkillSailing) >= prySailingLevel &&
		k132aQuestComplete(q.rt, p, "the_knights_sword") &&
		q.pandemoniumComplete(p)
}

func (q *pryingTimes) hasCrowbarMaterials(p *game.Player) bool {
	hammer := p81Has(p, pryHammerItem, 1) || p81Has(p, pryImcandoHammer, 1) ||
		(p.Equipment() != nil &&
			p.Equipment().ItemAt(game.WeaponSlot).ID() == pryImcandoHammer)
	return hammer && p81Has(p, prySteelBarItem, 1) && p81Has(p, pryRedberryPie, 1)
}

// aboard reports whether the player is on their own boat
// (sailing_boarded_boat, or an at-sea active boat).
func (q *pryingTimes) aboard(p *game.Player) bool {
	if reader, ok := p.Session.(interface{ GetVarbit(int) int }); ok &&
		reader.GetVarbit(pryVarbitBoarded) == 1 {
		return true
	}
	boat := pryActiveBoat(p)
	return boat != nil && boat.Location.Kind == game.BoatLocationAtSea
}

func pryActiveBoat(p *game.Player) *game.OwnedBoat {
	state := p.GetSailing()
	if state == nil || state.ActiveBoatSlot == nil {
		return nil
	}
	for i := range state.Boats {
		if state.Boats[i].Slot == *state.ActiveBoatSlot {
			return &state.Boats[i]
		}
	}
	return nil
}

// worldTile is the boat's world tile at sea, or the
// player's tile on foot.
func (q *pryingTimes) worldTile(p *game.Player) (int, int) {
	if q.aboard(p) {
		if boat := pryActiveBoat(p); boat != nil &&
			boat.Location.Kind == game.BoatLocationAtSea {
			return boat.Location.FineX / pryFineUnitsPerTile,
				boat.Location.FineY / pryFineUnitsPerTile
		}
	}
	loc := p.Location()
	return loc.X, loc.Y
}

func (q *pryingTimes) nearGrogCrate(p *game.Player) bool {
	if !q.aboard(p) {
		return false
	}
	x, y := q.worldTile(p)
	return max(pryAbsInt(x-pryGrogCrateTile.X), pryAbsInt(y-pryGrogCrateTile.Y)) <= pryGrogDeckRange
}

func pryAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ---- variant selection and condition answers ----

// selectVariant picks Steve's transcript variant by stage
// and carried items. Pandemonium owns Steve until its
// own quest is complete; once Prying is complete, yield
// back so Pandemonium's post-quest page plays.
func (q *pryingTimes) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if !pryIsSteve(ctx.NpcID) {
		return nil
	}
	p := ctx.Player
	if !q.pandemoniumComplete(p) || q.quest.IsComplete(p) {
		return nil
	}
	stage := q.quest.GetStage(p)
	variant := ""
	switch {
	case stage >= pryStageOpenCrate:
		variant = "starting-off-subsequent-dialogue-with-squawking-steve-beanie"
	case stage >= pryStageTestKey:
		switch {
		case !q.drankStout(p) && p81Has(p, pryStoutItem, 1):
			variant = "the-grog-talking-to-steve-beanie-with-the-grog"
		case !q.drankStout(p):
			variant = "making-a-key-talking-to-steve-beanie-again"
		case q.toldSteve(p):
			variant = "the-grog-subsequent-dialogue-with-steve-beanie"
		default:
			variant = "the-grog-talking-to-steve-beanie-after-drinking-the-grog"
		}
	case stage >= pryStageHasCrowbar:
		variant = "making-a-key-talking-to-steve-beanie-with-the-special-key"
	case stage >= pryStageToldSteve:
		variant = "retrieving-and-depositing-the-pirate-looty-talking-to-squawking-steve-beanie-talking-to-squawking-steve-beanie-again"
	case stage >= pryStageDelivered:
		variant = "retrieving-and-depositing-the-pirate-looty-talking-to-squawking-steve-beanie"
	case stage >= pryStageAccepted:
		switch {
		case !q.steveLogWritten(p):
			variant = "starting-off-talking-to-steave-beanie-again-before-he-writes-in-the-log"
		case q.deliveryDone(p):
			// The ledger cleared the task row, so the
			// conversation is due even before the player
			// picks the line.
			if stage < pryStageDelivered {
				q.quest.SetStage(p, pryStageDelivered)
			}
			variant = "retrieving-and-depositing-the-pirate-looty-talking-to-squawking-steve-beanie"
		case p81Has(p, pryCrateOfLooty, 1):
			variant = "retrieving-and-depositing-the-pirate-looty-talking-to-steve-beanie-while-holding-the-looty"
		default:
			variant = "starting-off-subsequent-dialogue-with-squawking-steve-beanie"
		}
	default:
		variant = "starting-off"
	}
	return p81Variant(pryPage, variant)
}

// answerCondition answers the prose conditions, scoped to
// the NPC that owns each step id.
func (q *pryingTimes) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	switch {
	case event.NpcID == pryThurgoNPC:
		if event.StepID == "yj685s" {
			return p81Answer(!q.hasCrowbarMaterials(p))
		}
	case event.NpcID == pryDrinkTroll:
		switch event.StepID {
		case "jRVn_M":
			return p81Answer(!p81Has(p, pryCrowbarItem, 1))
		case "RUI6jN":
			return p81Answer(p81FreeSlots(p) < 1)
		case "fMx2Sg":
			return p81Answer(p81Has(p, pryStoutItem, 1))
		case "iskMgS":
			return p81Answer(!q.nearGrogCrate(p))
		}
	case pryIsSteve(event.NpcID):
		switch event.StepID {
		case "aifq0J":
			return p81Answer(!q.meetsStartRequirements(p))
		case "iQa-sh":
			return p81Answer(p.Skills().CombatLevel() < pryRecommendedCombat)
		case "KQdAeL", "gOV6qS":
			return p81Answer(!q.holdsCaptainsLog(p))
		case "PSw89b", "RnrmQY":
			return p81Answer(!q.hasOpenPortTaskSlot(p))
		case "SquvVf":
			return p81Answer(!p81Has(p, pryCrowbarItem, 1))
		case "quxPxY":
			return p81Answer(p81FreeSlots(p) >= 1)
		}
	}
	return nil
}

// ---- the delivery port task ----

// pryPortSlot is one held port-task slot in the sailing
// state ({id, taken, delivered}).
type pryPortSlot struct {
	ID        int `json:"id"`
	Taken     int `json:"taken"`
	Delivered int `json:"delivered"`
}

func (q *pryingTimes) portSlots(p *game.Player) []*pryPortSlot {
	slots := make([]*pryPortSlot, pryPortMaxSlots)
	var decoded []*pryPortSlot
	if fmpJSONAttr(p, pryPortSlotsAttr, &decoded) {
		copy(slots, decoded)
	}
	return slots
}

func (q *pryingTimes) setPortSlots(p *game.Player, slots []*pryPortSlot) {
	normalized := make([]*pryPortSlot, pryPortMaxSlots)
	copy(normalized, slots)
	p.SetAttribute(pryPortSlotsAttr, fmpJSONValue(normalized))
	for i, slot := range normalized {
		id, taken, delivered := 0, 0, 0
		if slot != nil {
			id, taken, delivered = slot.ID, slot.Taken, slot.Delivered
		}
		fmpSendVarbit(p, pryPortSlotVarbit0+3*i, id)
		fmpSendVarbit(p, pryPortSlotVarbit0+3*i+1, taken)
		fmpSendVarbit(p, pryPortSlotVarbit0+3*i+2, delivered)
	}
	q.rt.emitEvent("port-tasks:slots-changed", map[string]any{"player": p})
}

func (q *pryingTimes) deliverySlot(p *game.Player) int {
	for i, slot := range q.portSlots(p) {
		if slot != nil && slot.ID == pryDeliveryTaskID {
			return i
		}
	}
	return -1
}

// assignDeliveryTask writes the real task row into a free
// slot (Quest Helper models the delivery as task 600).
func (q *pryingTimes) assignDeliveryTask(p *game.Player) bool {
	if q.deliverySlot(p) >= 0 {
		return true
	}
	slots := q.portSlots(p)
	for i, slot := range slots {
		if slot == nil {
			slots[i] = &pryPortSlot{ID: pryDeliveryTaskID}
			q.setPortSlots(p, slots)
			return true
		}
	}
	return false
}

func (q *pryingTimes) completedTotal(p *game.Player) int {
	var completed struct {
		Total int `json:"total"`
	}
	fmpJSONAttr(p, pryPortCompletedAttr, &completed)
	return completed.Total
}

// deliveryDone: the task row is cleared by the ledger
// table when the looty is delivered. A cancellation
// clears it too, so the completed-task counter must have
// risen since acceptance.
func (q *pryingTimes) deliveryDone(p *game.Player) bool {
	return p81Flag(p, pryDeliveryAssignedAttr) &&
		q.deliverySlot(p) < 0 &&
		q.completedTotal(p) > p81Attr(p, pryDeliveryBaselineAttr)
}

// writeSteveLog: Steve writes the task into the
// captain's log.
func (q *pryingTimes) writeSteveLog(p *game.Player) {
	if !q.assignDeliveryTask(p) {
		p.SendMessage("You can't take on any more port tasks right now.")
		return
	}
	p.SetAttribute(prySteveLogAttribute, true)
	p.SetAttribute(pryDeliveryAssignedAttr, true)
	p.SetAttribute(pryDeliveryBaselineAttr, q.completedTotal(p))
	fmpSendVarbit(p, pryVarbitSteveLog, 1)
	if q.quest.GetStage(p) < pryStageAccepted {
		q.quest.SetStage(p, pryStageAccepted)
	}
}

func (q *pryingTimes) setThurgoMet(p *game.Player) {
	p.SetAttribute(pryThurgoMetAttr, true)
	fmpSendVarbit(p, pryVarbitThurgo, 1)
}

// makeCrowbar consumes the steel bar and pie.
func (q *pryingTimes) makeCrowbar(p *game.Player) {
	if !q.questActive(p) || q.quest.GetStage(p) < pryStageToldSteve {
		return
	}
	if !q.hasCrowbarMaterials(p) {
		return
	}
	p81Delete(p, prySteelBarItem, 1)
	p81Delete(p, pryRedberryPie, 1)
	if !p81Has(p, pryCrowbarItem, 1) {
		p81Give(p, pryCrowbarItem, 1)
	}
	q.setThurgoMet(p)
	if q.quest.GetStage(p) < pryStageHasCrowbar {
		q.quest.SetStage(p, pryStageHasCrowbar)
	}
}

// ---- dialogue side effects ----

func (q *pryingTimes) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == pryThurgoNPC {
		if event.Option == "I need some help with a 'special key'." {
			q.setThurgoMet(p)
		}
		return
	}
	if !pryIsSteve(event.NPCID) {
		return
	}
	stage := q.quest.GetStage(p)
	switch event.Option {
	case "Yes.":
		if stage < pryStageAccepted {
			q.quest.SetStage(p, pryStageAccepted)
		}
	case "I delivered that cargo for you.":
		if stage == pryStageDelivered {
			q.quest.SetStage(p, pryStageToldSteve)
		}
	case "I made that 'special key' you needed.":
		if stage >= pryStageHasCrowbar && stage < pryStageTestKey {
			q.quest.SetStage(p, pryStageTestKey)
		}
	case "About that crate...":
		if stage >= pryStageTestKey && q.drankStout(p) && !q.toldSteve(p) {
			p.SetAttribute(pryToldSteveAttr, true)
			p.SetAttribute(pryStageVersionAttr, true)
			q.quest.SetStage(p, pryStageOpenCrate)
		}
	}
}

func (q *pryingTimes) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "nbTB-L", "g6tGbJ": // Steve writes in the log
		if pryIsSteve(event.NPCID) {
			q.writeSteveLog(p)
		}
	case "e2Ow6O": // Thurgo hammers out the crowbar
		if event.NPCID != pryThurgoNPC {
			return
		}
		event.Handled = true
		q.makeCrowbar(p)
	case "Gyue8X": // take the stout from the grog crate
		if !p81Has(p, pryStoutItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, pryStoutItem, 1)
		}
	case "jR3WLF": // drink the stout
		if p81Has(p, pryStoutItem, 1) {
			p81Delete(p, pryStoutItem, 1)
		}
		p.SetAttribute(pryDrankStoutAttr, true)
	case "0OeEX0": // the drink troll appears
		q.spawnDrinkTroll(p)
	case "IygfmJ": // the drink is charted
		q.rt.emitEvent("charting:chart",
			map[string]any{"player": p, "spot": pryChartedDrink})
	case "eoE1Ay": // a crowbar from Steve's crate
		if p81FreeSlots(p) >= 1 {
			p81Give(p, pryCrowbarItem, 1)
		}
	case "rP9tMj": // completion action
		event.Handled = true
		q.completeQuest(p)
	}
}

// portTaskCompleted is the optional shared hook from the
// ledger deposit; the one-tick re-check below covers its
// absence.
func (q *pryingTimes) portTaskCompleted(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	if p == nil {
		return
	}
	taskID := 0
	if req, ok := payload.(map[string]any); ok {
		if task, ok := req["task"].(map[string]any); ok {
			taskID = attrInt(task["id"])
		}
	}
	if taskID == pryDeliveryTaskID && q.quest.GetStage(p) == pryStageAccepted {
		q.quest.SetStage(p, pryStageDelivered)
	}
}

// thurgoTalkTo replays the crowbar variant while the
// quest needs it; false hands Thurgo back to the normal
// transcript (The Knight's Sword's hook owns him).
func (q *pryingTimes) thurgoTalkTo(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != pryThurgoNPC || !q.questActive(p) {
		return false
	}
	if q.quest.GetStage(p) < pryStageToldSteve {
		return false
	}
	q.rt.startTranscript(p, pryThurgoNPC, pryPage, "making-a-key-talking-to-thurgo", event.NPC)
	return true
}

// ---- objects ----

func (q *pryingTimes) registerQuestObject(objectID int, tile game.Location) plugins.GameObject {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return nil
	}
	object := game.NewGameObject(objectID, tile, 10, 0, nil)
	manager.Register(object, true)
	return object
}

func (q *pryingTimes) installQuestObjects() {
	if q.objectsInstalled {
		return
	}
	q.objectsInstalled = true
	q.registerQuestObject(pryGrogCrateObject, pryGrogCrateTile)
	q.finalCrateObject = q.registerQuestObject(prySteveCrateObject, prySteveCrateTile)
}

// replaceFinalCrate: Steve's locked crate becomes the
// crate of crowbars once the quest completes.
func (q *pryingTimes) replaceFinalCrate() {
	if q.finalCrateObject != nil {
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(q.finalCrateObject, true)
		}
	}
	q.finalCrateObject = q.registerQuestObject(pryCrowbarCrateObj, prySteveCrateTile)
}

func (q *pryingTimes) openGrogCrate(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if q.quest.GetStage(p) < pryStageTestKey || q.quest.IsComplete(p) {
		return
	}
	if !q.nearGrogCrate(p) {
		p.SendMessage("You need to be on your boat at the crate to reach it.")
		return
	}
	q.rt.startTranscript(p, pryDrinkTroll, pryPage, "the-grog-reaching-the-sealed-crate", nil)
}

func (q *pryingTimes) openFinalCrate(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if q.quest.GetStage(p) < pryStageOpenCrate {
		if q.quest.IsStarted(p) && !q.quest.IsComplete(p) {
			q.rt.startTranscript(p, prySteveNPC, pryPage,
				"making-a-key-attempting-to-open-the-crate-before-talking-with-steve", nil)
		}
		return
	}
	if q.quest.IsComplete(p) {
		return
	}
	q.rt.startTranscript(p, prySteveNPC, pryPage,
		"finishing-up-opening-the-crate-next-to-steve-beanie", nil)
}

func (q *pryingTimes) takeCrowbar(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p81Give(p, pryCrowbarItem, 1)
	p.SendMessage("You take a crowbar from the crate.")
}

// heldLootyCrate reports the delivery crate in the
// player's hands (weapon slot).
func (q *pryingTimes) heldLootyCrate(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == pryCrateOfLooty
}

func (q *pryingTimes) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	objectID := event.ObjectID
	if event.Definition != nil {
		if id := event.Definition.ID(); id == pryPortSarimLedger || id == pryPandemoniumLedger {
			objectID = id
		}
	}
	switch objectID {
	case pryPortSarimLedger, pryPandemoniumLedger:
		// The ledger tables are ordinary port-task
		// ledgers: the sailing plugin's hooks take and
		// deposit the crate. This generic hook runs
		// before them, so a deposit is confirmed a tick
		// later.
		if q.quest.GetStage(p) != pryStageAccepted || !q.heldLootyCrate(p) {
			return
		}
		q.rt.p81Later(p, 1, func() {
			if q.quest.GetStage(p) == pryStageAccepted && q.deliveryDone(p) {
				q.quest.SetStage(p, pryStageDelivered)
			}
		})
	case pryGrogCrateObject:
		q.openGrogCrate(event)
	case prySteveCrateObject:
		// Sea charting's drink crates are this loc too;
		// only Steve's is the quest's.
		if event.Location.X != prySteveCrateTile.X ||
			event.Location.Y != prySteveCrateTile.Y {
			return
		}
		q.openFinalCrate(event)
	case pryCrowbarCrateObj:
		q.takeCrowbar(event)
	}
}

// ---- the stout, the drink troll and the item options ----

// pryExpandUnavailable replaces wiki "unavailable"
// wrappers with their contents (the runtime closes on
// them).
func pryExpandUnavailable(steps []definition.DialogueStep) []definition.DialogueStep {
	var out []definition.DialogueStep
	for _, step := range steps {
		if step.Type == "unavailable" && step.HasSteps {
			out = append(out, pryExpandUnavailable(step.Steps)...)
			continue
		}
		copyStep := step
		if copyStep.HasSteps {
			copyStep.Steps = pryExpandUnavailable(copyStep.Steps)
		}
		if len(copyStep.Options) > 0 {
			options := append([]definition.DialogueOptionStep(nil), copyStep.Options...)
			for i := range options {
				options[i].Steps = pryExpandUnavailable(options[i].Steps)
			}
			copyStep.Options = options
		}
		out = append(out, copyStep)
	}
	return out
}

// playDrinkTranscript replays the drink variant with the
// unavailable wrapper expanded; the "on land" condition
// still resolves through answerCondition.
func (q *pryingTimes) playDrinkTranscript(p *game.Player) {
	q.rt.startTranscriptSelect(p, pryDrinkTroll, pryPage,
		"the-grog-drinking-the-bottle-of-fish-bladder-stout", nil,
		pryExpandUnavailable)
}

func (q *pryingTimes) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	option := strings.ToLower(event.Option)
	switch {
	case event.ItemID == pryCrowbarItem && option == "inspect":
		event.Handled = true
		if q.questActive(p) {
			q.rt.startTranscript(p, prySteveNPC, pryPage,
				"making-a-key-inspecting-the-crowbar", nil)
		}
	case event.ItemID == pryStoutItem && option == "drink":
		// During the quest the stout plays the quest's
		// drinking; afterwards it is sea charting's drink.
		if !q.questActive(p) {
			return
		}
		event.Handled = true
		if p81Has(p, pryStoutItem, 1) {
			q.playDrinkTranscript(p)
		}
	}
}

func (q *pryingTimes) spawnDrinkTroll(p *game.Player) *game.NPC {
	if existing := q.trollByPlayer[p]; existing != nil && existing.IsRegistered() {
		return existing
	}
	delete(q.trollByPlayer, p)
	npc := p81SpawnOwner(q.api, pryDrinkTroll, p.Location(), p)
	if npc != nil {
		q.trollByPlayer[p] = npc
	}
	return npc
}

func (q *pryingTimes) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NpcID != pryDrinkTroll || event.NPC == nil {
		return
	}
	for p, troll := range q.trollByPlayer {
		if troll == event.NPC {
			delete(q.trollByPlayer, p)
			return
		}
	}
}

// ---- completion, spawns and session lifecycle ----

func (q *pryingTimes) completeQuest(p *game.Player) {
	if !q.quest.Complete(p, CompleteOptions{}) {
		return
	}
	fmpSendVarbit(p, pryVarbitReward, 1)
	q.replaceFinalCrate()
}

func (q *pryingTimes) ensureSteve(p *game.Player) {
	if existing := q.steveByPlayer[p]; existing != nil && existing.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(q.api, prySteveBaseNPC, prySteveSpawn, p); npc != nil {
		q.steveByPlayer[p] = npc
	}
}

// migrateStage: old completion was stage 30; the captured
// completion is 35.
func (q *pryingTimes) migrateStage(p *game.Player) {
	if p81Flag(p, pryStageVersionAttr) {
		return
	}
	p.SetAttribute(pryStageVersionAttr, true)
	if q.quest.GetStage(p) == pryStageOpenCrate {
		q.quest.SetStage(p, pryStageComplete)
		fmpSendVarbit(p, pryVarbitReward, 1)
	}
}

func (q *pryingTimes) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.migrateStage(p)
	q.rt.refreshQuestList(p, false)
	q.installQuestObjects()
	q.ensureSteve(p)
	reward := 0
	if q.quest.IsComplete(p) {
		reward = 1
	}
	fmpSendVarbit(p, pryVarbitReward, reward)
	// Drunk before sea charting kept the charts: the task
	// counts as charted there too.
	if q.drankStout(p) {
		q.rt.emitEvent("charting:mark",
			map[string]any{"player": p, "spot": pryChartedDrink})
	}
	stage := q.quest.GetStage(p)
	if q.drankStout(p) && stage >= pryStageTestKey && stage < pryStageOpenCrate {
		q.spawnDrinkTroll(p)
	}
}

func (q *pryingTimes) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if steve := q.steveByPlayer[p]; steve != nil {
		q.api.RemoveNpc(steve)
	}
	delete(q.steveByPlayer, p)
	if troll := q.trollByPlayer[p]; troll != nil {
		q.api.RemoveNpc(troll)
	}
	delete(q.trollByPlayer, p)
}

// ---- journal and rewards ----

func (q *pryingTimes) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= pryStageComplete:
		return []string{
			"<str>Steve Beanie sent me to collect a crate of 'pirate looty'</str>",
			"<str>from Port Sarim, then had Thurgo forge me a crowbar.</str>",
			"<str>I tested it on a crate of grog (and met a drink troll),</str>",
			"<str>told Steve, and opened his crate full of crowbars.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= pryStageOpenCrate:
		return []string{
			"<str>Steve said I can take as many crowbars as I like.</str>",
			"",
			"I should open the <col=800000>crate</col> next to Steve.",
		}
	case stage >= pryStageTestKey:
		switch {
		case q.drankStout(p):
			return []string{
				"<str>I sampled the fish bladder stout from the sealed crate</str>",
				"<str>north-west of The Pandemonium and a drink troll attacked.</str>",
				"",
				"I should tell <col=800000>Steve Beanie</col> the 'key' works, then open",
				"the crate next to him.",
			}
		case p81Has(p, pryStoutItem, 1):
			return []string{
				"<str>The sealed crate held a bottle of fish bladder stout.</str>",
				"",
				"I should drink it back at the crate on deck, then tell",
				"<col=800000>Steve Beanie</col> on The Pandemonium.",
			}
		default:
			return []string{
				"<str>Steve wants the crowbar tested before it is used on his looty.</str>",
				"",
				"I should find the <col=800000>sealed crate</col> north-west of The",
				"<col=800000>Pandemonium</col> and pry it open with the crowbar.",
			}
		}
	case stage >= pryStageHasCrowbar:
		return []string{
			"<str>Thurgo made me a crowbar out of my steel bar.</str>",
			"",
			"I should show the <col=800000>crowbar</col> to <col=800000>Steve Beanie</col>",
			"on The Pandemonium.",
		}
	case stage >= pryStageToldSteve:
		return []string{
			"<str>Steve wants a 'special key' to open his crate of looty.</str>",
			"",
			"I should ask <col=800000>Thurgo</col> near Mudskipper Point to make",
			"a crowbar. He needs a <col=800000>hammer</col>, a <col=800000>steel bar</col>",
			"and a <col=800000>redberry pie</col>.",
		}
	case stage >= pryStageDelivered:
		return []string{
			"<str>I delivered the crate of looty to The Pandemonium.</str>",
			"",
			"I should let <col=800000>Steve Beanie</col> know.",
		}
	case stage >= pryStageAccepted:
		if !q.steveLogWritten(p) {
			return []string{
				"<str>Steve wants to write his courier task in my captain's log.</str>",
				"",
				"I need my <col=800000>captain's log</col> for him.",
			}
		}
		return []string{
			"<str>Steve Beanie gave me a pirate looty delivery task.</str>",
			"",
			"I should collect the <col=800000>crate of looty</col> from the ledger",
			"table in <col=800000>Port Sarim</col> and deposit it at the ledger",
			"table on <col=800000>The Pandemonium</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>'Squawking' Steve",
		"Beanie</col> in <col=800000>The Pandemonium</col> pub.",
		"",
		"I need level 30 Smithing, level 12 Sailing and to have completed",
		"<col=800000>The Knight's Sword</col>.",
	}
}

func (q *pryingTimes) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillSmithing, prySmithingXP)
	p.Skills().AddExperiences(game.SkillSailing, prySailingXP)
	// The runtime adds the first coupon; the other 24 go
	// through forceAdd overflow.
	giveReward(p, prySawmillCoupon, prySawmillCoupons-1)
}

func registerPryingTimes(rt *runtime, api *plugins.Api) *pryingTimes {
	q := &pryingTimes{
		rt: rt, api: api,
		steveByPlayer: map[*game.Player]*game.NPC{},
		trollByPlayer: map[*game.Player]*game.NPC{},
	}
	api.PersistAttribute(prySteveLogAttribute)
	api.PersistAttribute(pryDeliveryAssignedAttr, false)
	api.PersistAttribute(pryDeliveryBaselineAttr, 0)
	api.PersistAttribute(pryStageVersionAttr, false)
	api.PersistAttribute(pryThurgoMetAttr)
	api.PersistAttribute(pryDrankStoutAttr)
	api.PersistAttribute(pryToldSteveAttr)

	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "prying_times",
		Name:            pryPage,
		VarpID:          pryVarp,
		HasVarp:         true,
		VarbitID:        pryVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(pryStageAccepted),
		CompletionValue: intPtr(pryStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillSailing, Amount: prySailingXP, Label: "Sailing"},
			{SkillID: game.SkillSmithing, Amount: prySmithingXP, Label: "Smithing"},
		},
		RewardItemID:    intPtr(prySawmillCoupon),
		RewardItemLabel: "25 Sawmill coupons (oak)",
		OtherRewards:    []string{"Access to charting forgotten drinks"},
		BuildJournal:    q.buildJournal,
		OnReward:        q.grantReward,
	})

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.thurgoTalkTo,
	})
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("sailing:port-task-completed", q.portTaskCompleted)
	api.OnItemAction(q.handleItemAction)
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		q.installQuestObjects()
	})
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	return q
}
