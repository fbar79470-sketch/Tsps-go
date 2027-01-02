package quests

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Mourning's End Part II (members), ported from
// MourningsEndPartII.Quest.js (1,052 lines). The words
// come from the "Mourning's End Part II" transcript page
// (plus the "Arianwyn" page's post-quest chat); this
// supplies the variant selection for Arianwyn, Essyllt
// and Thorgel, the prose-condition answers, the
// key/journal/colour-wheel hand-outs, the crystal
// chisel/charge/reseal steps, the altar light-door pass
// and Thorgel's item-list hand-in.
//
// Stage varbit 1103 "mourning_quest_main" (base varp 574,
// bits 0-7): 1 started, 2 tunnel access (Essyllt's key),
// 3 temple found, 4 blackened crystal sample, 5 newly
// made crystal, 6 dispenser reset / altar door opens,
// 7 Thorgel met, 8 item list, 9 death talisman, 10
// crystal powered, 11 resealed, 60 complete (cache DB
// completion value). Rewards: 2 QP, 60,000 Agility XP,
// crystal trinket, Death Altar access.
//
// Gaps (upstream's, kept): the light-mirror puzzle is
// not simulated — resetting the dispenser sends two
// original messages and opens the altar door via varbit
// 1158; Pillar of Light searches/uses replay the wiki
// crystal lines for flavour. The cache has no interactive
// Death Altar loc, so charging binds to the 3x3
// altar-chamber loc 34823. No desk object exists at the
// mourner HQ, so lost keys come from Essyllt. Mourner
// gear/agility/food/quest prerequisites are not
// enforced. Thorgel's one-of-three tickets/books/keys
// roll per player into persisted attributes; hand-ins
// span several trips. Song of the Elves claims
// Arianwyn while in progress (Phase 207 fallthrough);
// song-of-the-elves:claims-light-pillar is answered by
// Song of the Elves while it is in progress (Phase 219).

const (
	me2Page      = "Mourning's End Part II"
	me2StartHook = "quest:mourning-s-end-part-ii:start"

	me2Varp             = 574
	me2VarbitStage      = 1103
	me2VarbitAltarDoor  = 1158
	me2VarbitThorgel    = 8467
	me2ArianwynChathead = 3432
	me2ThorgelNPC       = 4010
	me2ElunedLletyaNPC  = 6286

	me2StageStarted      = 1
	me2StageTunnelAccess = 2
	me2StageTempleFound  = 3
	me2StageSample       = 4
	me2StageCrystalMade  = 5
	me2StagePuzzle       = 6
	me2StageAltar        = 7
	me2StageList         = 8
	me2StageTalisman     = 9
	me2StagePowered      = 10
	me2StageResealed     = 11
	me2StageComplete     = 60

	me2NewKeyItem          = 6104
	me2EdernsJournalItem   = 6649
	me2ColourWheelItem     = 6638
	me2ScrawledNotesItem   = 23773
	me2BlackenedCrystal    = 6650
	me2NewlyMadeCrystal    = 6651
	me2PoweredCrystal      = 6652
	me2ItemListItem        = 6648
	me2DeathTalismanItem   = 1456
	me2ChiselItem          = 1755
	me2CrystalTrinketItem  = 6653
	me2BlackenedCrystalLoc = 10014
	me2TempleDeathAltarLoc = 34823
	me2PillarOfLightLoc    = 9973
	me2GuardInsideLoc      = 9763
	me2AltarLightDoorLoc   = 9788
	me2AltarDoorX          = 1865
	me2AltarDoorOffset     = 4

	me2ThorgelListAttr     = "quest.mournings_end_part_ii.thorgel-list"
	me2ThorgelTurnedInAttr = "quest.mournings_end_part_ii.thorgel-turned-in"
)

var (
	me2ArianwynNPCs = map[int]bool{3432: true, 8866: true, 8867: true, 8868: true, 9014: true}
	me2EssylltNPCs  = map[int]bool{3415: true, 9016: true}

	me2FracturedCrystals = map[int]bool{6646: true, 6647: true}
	me2GreenCrystals     = []int{23778, 23783}
	me2CrystalDispensers = map[int]bool{9748: true, 9749: true}
	me2GuardsOutside     = map[int]bool{9764: true, 9765: true}
	me2Slaves            = map[int]bool{9766: true, 9767: true}
	me2AltarDoorYs       = map[int]bool{4638: true, 4639: true, 4640: true}

	// Thorgel's shopping list: 47 fixed items plus one of
	// each trio (OSRS Wiki).
	me2ThorgelFixedItems = []int{
		534, 1759, 2349, 1139, 1927, 1887, 1985, me2ChiselItem, 2142, 1944,
		4164, 307, 1779, 1635, 2347, 1349, 4820, 1267, 1993, 1971,
		946, 1061, 1059, 301, 1523, 1597, 1733, 1521, 2313, 960,
		1933, 3138, 5438, 7936, 1951, 954, 2518, 1735, 964, 952,
		1941, 1734, 590, 235, 227, 1005, 239,
	}
	me2ThorgelTickets = []int{2996, 1464, 4067}
	me2ThorgelBooks   = []int{4707, 2886, 6073}
	me2ThorgelKeys    = []int{1590, 1591, 2409}
	// "What about/why do you want X?" option ids -> item.
	me2ThorgelOptionItems = map[string]int{
		"XncX8h": 2996, "LRqv-S": 1464, "S6g98s": 4707, "Lm7ZwZ": 2886,
		"6UEFn2": 6073, "KjxesV": 1590, "ch3K7N": 1591, "dcgLeO": 2409,
	}
	me2ActionStepIDs = map[string]bool{
		"_RGtoi": true, "8y9fFM": true, "hI2ckG": true, "vIeP1X": true,
		"whXSmi": true, "sbwN7P": true, "uE8R1r": true, "GOaSlo": true,
		"w-k6Vo": true, "Vm3Uax": true, "RkA8UR": true, "oF2-c3": true,
		"vExKj3": true, "IvFJds": true,
	}
	me2ConditionStepIDs = map[string]bool{
		"Dd-_Wd": true, "YLGj-v": true, "iQOpYQ": true, "mQu-Pn": true,
		"nKELKC": true, "EKz9kc": true, "PMOAnI": true, "CtRddU": true,
		"HMxi_o": true, "XK9eNO": true, "4mvfGW": true, "D9BEmz": true,
		"ax9rpu": true, "yACKOx": true, "yt4j4P": true,
	}
)

type mourningsEndPartII struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// Only the Eluned copy this quest spawns when the
	// static Lletya spawn is absent, and its watchers.
	elunedCopies   map[*game.Player]*game.NPC
	elunedWatchers map[*game.Player]bool
	random         func(int) int
}

func (m *mourningsEndPartII) stage(p *game.Player) int { return m.quest.GetStage(p) }

func (m *mourningsEndPartII) advance(p *game.Player, stage int) {
	if m.stage(p) < stage {
		m.quest.SetStage(p, stage)
	}
}

func (m *mourningsEndPartII) giveItem(p *game.Player, itemID int) bool {
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func (m *mourningsEndPartII) grantKey(p *game.Player) {
	if !p81Has(p, me2NewKeyItem, 1) && p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space.")
		return
	}
	p81Grant(p, me2NewKeyItem)
	m.advance(p, me2StageTunnelAccess)
}

func (m *mourningsEndPartII) giveNewCrystal(p *game.Player) {
	if p81Has(p, me2BlackenedCrystal, 1) {
		p81Delete(p, me2BlackenedCrystal, 1)
	}
	if !p81Has(p, me2NewlyMadeCrystal, 1) && !m.giveItem(p, me2NewlyMadeCrystal) {
		return
	}
	m.advance(p, me2StageCrystalMade)
}

func (m *mourningsEndPartII) chargeCrystal(p *game.Player) {
	if !p81Has(p, me2NewlyMadeCrystal, 1) {
		return
	}
	p81Delete(p, me2NewlyMadeCrystal, 1)
	p81Give(p, me2PoweredCrystal, 1)
	m.advance(p, me2StagePowered)
}

func (m *mourningsEndPartII) resealTemple(p *game.Player) {
	if !p81Has(p, me2PoweredCrystal, 1) {
		return
	}
	p81Delete(p, me2PoweredCrystal, 1)
	m.advance(p, me2StageResealed)
}

func (m *mourningsEndPartII) syncAltarDoor(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(me2VarbitAltarDoor, boolInt(m.stage(p) >= me2StagePuzzle))
	}
}

// The altar dwarf only transforms to Thorgel on the
// client while varbit 8467 is 1; set on the door pass
// and re-sent on login/bootstrap, never cleared.
func (m *mourningsEndPartII) syncThorgelAppearance(p *game.Player) {
	if m.stage(p) >= me2StagePuzzle {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(me2VarbitThorgel, 1)
		}
	}
}

// --- Thorgel's item list ---

func me2ParseIDs(raw any) []int {
	text, _ := raw.(string)
	var out []int
	for _, part := range strings.Split(text, ",") {
		if id, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func me2JoinIDs(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

func (m *mourningsEndPartII) requiredIDs(p *game.Player) []int {
	if parsed := me2ParseIDs(p.GetAttribute(me2ThorgelListAttr)); len(parsed) > 0 {
		return parsed
	}
	roll := func(items []int) int { return items[m.random(len(items))] }
	picks := append(append([]int{}, me2ThorgelFixedItems...),
		roll(me2ThorgelTickets), roll(me2ThorgelBooks), roll(me2ThorgelKeys))
	p.SetAttribute(me2ThorgelListAttr, me2JoinIDs(picks))
	return picks
}

func (m *mourningsEndPartII) turnedInSet(p *game.Player) map[int]bool {
	done := map[int]bool{}
	for _, id := range me2ParseIDs(p.GetAttribute(me2ThorgelTurnedInAttr)) {
		done[id] = true
	}
	return done
}

func (m *mourningsEndPartII) outstandingIDs(p *game.Player) []int {
	done := m.turnedInSet(p)
	var out []int
	for _, id := range m.requiredIDs(p) {
		if !done[id] {
			out = append(out, id)
		}
	}
	return out
}

func (m *mourningsEndPartII) hasAnyOutstanding(p *game.Player) bool {
	for _, id := range m.outstandingIDs(p) {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (m *mourningsEndPartII) hasAllOutstanding(p *game.Player) bool {
	outstanding := m.outstandingIDs(p)
	if len(outstanding) == 0 {
		return false
	}
	for _, id := range outstanding {
		if !p81Has(p, id, 1) {
			return false
		}
	}
	return true
}

func (m *mourningsEndPartII) deleteHeldOutstanding(p *game.Player) {
	done := m.turnedInSet(p)
	for _, id := range m.outstandingIDs(p) {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			done[id] = true
		}
	}
	ids := make([]int, 0, len(done))
	for _, id := range m.requiredIDs(p) {
		if done[id] {
			ids = append(ids, id)
		}
	}
	p.SetAttribute(me2ThorgelTurnedInAttr, me2JoinIDs(ids))
}

func (m *mourningsEndPartII) issueList(p *game.Player) {
	m.requiredIDs(p)
	if !p81Has(p, me2ItemListItem, 1) && p81FreeSlots(p) >= 1 {
		p81Give(p, me2ItemListItem, 1)
	}
}

// --- transcript helpers ---

func (m *mourningsEndPartII) play(p *game.Player, npcID int, variant string, npc *game.NPC) {
	m.rt.startTranscript(p, npcID, me2Page, variant, npc)
}

// Lletya already places Eluned beside Arianwyn; only add
// her when that spawn is absent.
func (m *mourningsEndPartII) elunedNear(p *game.Player, npc *game.NPC) bool {
	if npc == nil || m.rt.npcsFunc == nil {
		return false
	}
	at := npc.Location()
	for _, other := range m.rt.npcsFunc() {
		if other == nil {
			continue
		}
		if owner := other.Owner(); owner != nil && owner != p {
			continue
		}
		if other.ID != me2ElunedLletyaNPC && other.ContentID() != me2ElunedLletyaNPC &&
			m.rt.npcDefinitionName(other.ID, p) != "Eluned" {
			continue
		}
		there := other.Location()
		if there.Z == at.Z && absInt(there.X-at.X) <= 1 && absInt(there.Y-at.Y) <= 1 {
			return true
		}
	}
	return false
}

func (m *mourningsEndPartII) clearEluned(p *game.Player) {
	if npc := m.elunedCopies[p]; npc != nil && npc.IsRegistered() {
		m.api.RemoveNpc(npc)
	}
	delete(m.elunedCopies, p)
	delete(m.elunedWatchers, p)
}

// The "Eluned appears next to Arianwyn" stage direction:
// an owned copy stands in until the conversation closes.
func (m *mourningsEndPartII) showEluned(p *game.Player, arianwyn *game.NPC) {
	m.clearEluned(p)
	if arianwyn == nil || m.elunedNear(p, arianwyn) {
		return
	}
	at := arianwyn.Location()
	for _, offset := range [][2]int{{0, 1}, {1, 0}, {-1, 0}, {0, -1}, {1, 1}, {-1, 1}, {1, -1}, {-1, -1}} {
		tile := game.Location{X: at.X + offset[0], Y: at.Y + offset[1], Z: at.Z}
		if m.rt.clipping != nil && m.rt.clipping(tile.X, tile.Y, tile.Z) != 0 {
			continue
		}
		if npc := p81SpawnOwner(m.api, me2ElunedLletyaNPC, tile, p); npc != nil {
			m.elunedCopies[p] = npc
			m.watchElunedDialogue(p)
			return
		}
	}
}

// Poll the dialogue and clear the copy one tick after it
// closes (closing line, early close or teleport).
func (m *mourningsEndPartII) watchElunedDialogue(p *game.Player) {
	if m.elunedWatchers[p] {
		return
	}
	m.elunedWatchers[p] = true
	m.rt.p81Every(p, func() bool {
		if m.elunedCopies[p] == nil {
			delete(m.elunedWatchers, p)
			return false
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			return true
		}
		m.clearEluned(p)
		return false
	})
}

// --- NPC Talk-to handlers ---

func (m *mourningsEndPartII) talkToArianwyn(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !me2ArianwynNPCs[event.NpcID] {
		return false
	}
	p := event.Player
	m.clearEluned(p)
	stage := m.stage(p)
	switch {
	case stage >= me2StageComplete:
		request := map[string]any{"player": p, "npcId": event.NpcID, "handled": false}
		m.api.EmitCustomEvent("quest-song-of-the-elves:claim-arianwyn", request)
		if handled, _ := request["handled"].(bool); handled {
			return true
		}
		// Phase 207: Song of the Elves claims Arianwyn
		// while it is in progress by asking for
		// fallthrough, so generic dialogue and its
		// chapter variant selection play instead of
		// this quest's after-page.
		if pass, _ := request["fallthrough"].(bool); pass {
			return false
		}
		m.play(p, event.NpcID, "after-mourning-s-end-part-ii", event.NPC)
	case stage >= me2StageResealed:
		m.play(p, event.NpcID, "informing-arianwyn", event.NPC)
	case stage >= me2StageCrystalMade:
		m.rt.startTranscriptSelect(p, event.NpcID, me2Page,
			"returning-to-arianwyn-after-finding-the-mourner-excavation-team", event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for i, step := range steps {
					if step.ID == "sbwN7P" {
						return steps[i+1:]
					}
				}
				return steps
			})
	case stage >= me2StageTempleFound:
		m.play(p, event.NpcID, "returning-to-arianwyn-after-finding-the-mourner-excavation-team", event.NPC)
	case stage >= me2StageTunnelAccess:
		m.play(p, event.NpcID, "returning-to-arianwyn-after-being-given-access-to-the-mourner-tunnels", event.NPC)
	case stage >= me2StageStarted:
		m.play(p, event.NpcID, "starting-the-quest-talking-to-arianwyn-again", event.NPC)
	default:
		m.play(p, event.NpcID, "starting-the-quest", event.NPC)
	}
	return true
}

func (m *mourningsEndPartII) talkToEssyllt(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !me2EssylltNPCs[event.NpcID] {
		return false
	}
	p, stage := event.Player, m.stage(event.Player)
	switch {
	case stage == 0:
		return false
	case stage < me2StageTunnelAccess:
		m.play(p, event.NpcID, "talking-to-essylt", event.NPC)
	case stage < me2StageTempleFound || stage >= me2StageComplete:
		m.play(p, event.NpcID, "talking-to-essylt-talking-to-essylt-again", event.NPC)
	default:
		m.play(p, event.NpcID, "reaching-the-temple-talking-to-essylt-after-finding-the-temple", event.NPC)
	}
	return true
}

func (m *mourningsEndPartII) talkToThorgel(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != me2ThorgelNPC {
		return false
	}
	p, stage := event.Player, m.stage(event.Player)
	if stage < me2StagePuzzle || stage >= me2StageComplete {
		return false
	}
	if stage < me2StageList {
		m.play(p, event.NpcID, "the-temple-of-light-meeting-thorgel", event.NPC)
	} else {
		m.play(p, event.NpcID, "the-temple-of-light-retrieving-items-for-thorgel", event.NPC)
	}
	return true
}

// The "Yes." start option's quest hook.
func (m *mourningsEndPartII) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != me2StartHook ||
		!me2ArianwynNPCs[event.NPCID] {
		return
	}
	if m.stage(event.Player) == 0 {
		m.quest.SetStage(event.Player, me2StageStarted)
	}
}

// --- condition answers ---

func (m *mourningsEndPartII) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if !me2ConditionStepIDs[event.StepID] {
		if _, ok := me2ThorgelOptionItems[event.StepID]; !ok {
			return nil
		}
	}
	p := event.Player
	switch event.StepID {
	case "Dd-_Wd", "YLGj-v":
		return p81Answer(p81FreeSlots(p) <= 0)
	case "iQOpYQ", "mQu-Pn":
		return p81Answer(!p81Has(p, me2NewKeyItem, 1))
	case "nKELKC":
		return p81Answer(p81FreeSlots(p) < 2)
	case "EKz9kc":
		return p81Answer(p81FreeSlots(p) >= 2)
	case "PMOAnI":
		return p81Answer(!p81Has(p, me2BlackenedCrystal, 1))
	case "CtRddU":
		return p81Answer(p81Has(p, me2BlackenedCrystal, 1))
	case "HMxi_o":
		return p81Answer(p81Has(p, me2DeathTalismanItem, 1))
	case "XK9eNO":
		return p81Answer(!p81Has(p, me2DeathTalismanItem, 1))
	case "4mvfGW":
		return p81Answer(m.stage(p) >= me2StageList && m.hasAnyOutstanding(p) && !m.hasAllOutstanding(p))
	case "D9BEmz":
		// True on the final trip and on repeat visits
		// once the list is done.
		return p81Answer(m.stage(p) >= me2StageList &&
			(m.hasAllOutstanding(p) || len(m.outstandingIDs(p)) == 0))
	case "ax9rpu":
		return p81Answer(p81Has(p, me2ItemListItem, 1))
	case "yACKOx":
		return p81Answer(!p81Has(p, me2ItemListItem, 1) && p81FreeSlots(p) >= 1)
	case "yt4j4P":
		return p81Answer(!p81Has(p, me2ItemListItem, 1) && p81FreeSlots(p) < 1)
	}
	if item, ok := me2ThorgelOptionItems[event.StepID]; ok {
		required := false
		for _, id := range m.requiredIDs(p) {
			if id == item {
				required = true
			}
		}
		return p81Answer(m.stage(p) >= me2StageList && required)
	}
	return nil
}

// --- transcript side effects ---

func (m *mourningsEndPartII) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || !me2ConditionStepIDs[event.StepID] {
		return
	}
	p := event.Player
	switch event.StepID {
	case "mQu-Pn":
		m.grantKey(p)
	case "yACKOx":
		p81Grant(p, me2ItemListItem)
	case "4mvfGW":
		m.deleteHeldOutstanding(p)
	case "D9BEmz":
		if m.stage(p) < me2StageList {
			return
		}
		m.deleteHeldOutstanding(p)
		p81Grant(p, me2DeathTalismanItem)
		m.advance(p, me2StageTalisman)
	}
}

func (m *mourningsEndPartII) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !me2ActionStepIDs[event.StepID] {
		return
	}
	p := event.Player
	switch event.StepID {
	case "_RGtoi", "8y9fFM":
		m.grantKey(p)
	case "hI2ckG", "whXSmi":
		event.Handled = true
	case "vIeP1X":
		m.showEluned(p, event.NPC)
		event.Handled = true
	case "sbwN7P":
		m.giveNewCrystal(p)
	case "uE8R1r":
		event.Handled = true
		if m.stage(p) >= me2StageResealed && !m.quest.IsComplete(p) {
			m.quest.Complete(p, CompleteOptions{})
		}
	case "GOaSlo":
		event.Handled = true
		m.advance(p, me2StageAltar)
	case "w-k6Vo":
		m.issueList(p)
		m.advance(p, me2StageList)
	case "Vm3Uax":
		event.Handled = true
		m.advance(p, me2StageTempleFound)
	case "RkA8UR":
		if !p81Has(p, me2EdernsJournalItem, 1) {
			m.giveItem(p, me2EdernsJournalItem)
		}
	case "oF2-c3":
		if !p81Has(p, me2ColourWheelItem, 1) {
			m.giveItem(p, me2ColourWheelItem)
		}
		if !p81Has(p, me2ScrawledNotesItem, 1) {
			m.giveItem(p, me2ScrawledNotesItem)
		}
	case "vExKj3":
		m.chargeCrystal(p)
	case "IvFJds":
		m.resealTemple(p)
	}
}

// --- object + item interactions ---

func (m *mourningsEndPartII) searchGuardOutside(p *game.Player) {
	if m.stage(p) < me2StageTunnelAccess {
		return
	}
	if m.stage(p) < me2StageTempleFound {
		m.play(p, me2ArianwynChathead, "reaching-the-temple", nil)
		return
	}
	if !p81Has(p, me2EdernsJournalItem, 1) {
		m.play(p, me2ArianwynChathead,
			"reaching-the-temple-searching-the-dead-mourner-outside-the-temple", nil)
	}
}

func (m *mourningsEndPartII) searchGuardInside(p *game.Player) {
	if m.stage(p) < me2StageTempleFound {
		return
	}
	if p81Has(p, me2ColourWheelItem, 1) && p81Has(p, me2ScrawledNotesItem, 1) {
		return
	}
	m.play(p, me2ArianwynChathead,
		"reaching-the-temple-searching-the-dead-mourner-inside-the-temple", nil)
}

func (m *mourningsEndPartII) searchSlave(p *game.Player) {
	if m.stage(p) < me2StageTunnelAccess {
		return
	}
	m.play(p, me2ArianwynChathead, "reaching-the-temple-searching-the-slaves", nil)
}

func (m *mourningsEndPartII) searchPillar(p *game.Player) {
	if m.stage(p) < me2StagePuzzle {
		return
	}
	for _, itemID := range me2GreenCrystals {
		if p81Has(p, itemID, 1) {
			m.play(p, me2ArianwynChathead,
				"the-temple-of-light-searching-the-pillar-of-light-with-the-green-crystal", nil)
			return
		}
	}
}

func (m *mourningsEndPartII) collectFromDispenser(p *game.Player) {
	if m.stage(p) < me2StageCrystalMade {
		p.SendMessage("The crystal dispenser hums quietly. Eluned's crystal is not ready yet.")
		return
	}
	p.SendMessage("You reset the light puzzle.")
	if m.stage(p) < me2StagePuzzle {
		p.SendMessage("You collect four mirrors and a yellow crystal.")
		m.quest.SetStage(p, me2StagePuzzle)
		m.syncAltarDoor(p)
	}
}

func me2IsAltarDoor(loc game.Location) bool {
	return loc.Z == 0 && loc.X == me2AltarDoorX && me2AltarDoorYs[loc.Y]
}

func (m *mourningsEndPartII) passAltarDoor(p *game.Player, loc game.Location) {
	if m.stage(p) < me2StagePuzzle {
		p.SendMessage("The light barrier blocks your way.")
		return
	}
	offset := me2AltarDoorOffset
	if p.Location().X >= loc.X {
		offset = -me2AltarDoorOffset
	}
	m.syncThorgelAppearance(p)
	p81Move(p, game.Location{X: loc.X + offset, Y: loc.Y, Z: 0})
}

func (m *mourningsEndPartII) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case me2CrystalDispensers[event.ObjectID]:
		event.Handled = true
		m.collectFromDispenser(p)
	case me2GuardsOutside[event.ObjectID]:
		event.Handled = true
		m.searchGuardOutside(p)
	case event.ObjectID == me2GuardInsideLoc:
		event.Handled = true
		m.searchGuardInside(p)
	case me2Slaves[event.ObjectID]:
		event.Handled = true
		m.searchSlave(p)
	case event.ObjectID == me2PillarOfLightLoc:
		claim := map[string]any{"player": p, "location": event.Location, "claimed": false}
		m.api.EmitCustomEvent("song-of-the-elves:claims-light-pillar", claim)
		if claimed, _ := claim["claimed"].(bool); claimed {
			return
		}
		event.Handled = true
		m.searchPillar(p)
	case event.ObjectID == me2AltarLightDoorLoc || me2IsAltarDoor(event.Location):
		event.Handled = true
		m.passAltarDoor(p, event.Location)
	}
}

func (m *mourningsEndPartII) chipBlackenedCrystal(p *game.Player) {
	if m.stage(p) < me2StageTempleFound || m.quest.IsComplete(p) {
		return
	}
	if p81Has(p, me2BlackenedCrystal, 1) || p81Has(p, me2NewlyMadeCrystal, 1) ||
		p81Has(p, me2PoweredCrystal, 1) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space.")
		return
	}
	p81Give(p, me2BlackenedCrystal, 1)
	m.advance(p, me2StageSample)
	p.SendMessage("You chip off a piece of the blackened crystal.")
}

func (m *mourningsEndPartII) placeFracturedCrystal(event *plugins.ItemOnObjectEvent) bool {
	if !me2FracturedCrystals[event.ItemID] || m.stage(event.Player) < me2StagePuzzle {
		return false
	}
	switch event.Location.Z {
	case 2:
		m.play(event.Player, me2ArianwynChathead,
			"the-temple-of-light-fractured-crystal-placing-the-horizontal-crystal", nil)
	case 0:
		m.play(event.Player, me2ArianwynChathead,
			"the-temple-of-light-fractured-crystal-placing-the-vertical-crystal", nil)
	default:
		m.play(event.Player, me2ArianwynChathead,
			"the-temple-of-light-fractured-crystal-incompatible-pillar", nil)
	}
	return true
}

func (m *mourningsEndPartII) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == me2ChiselItem && event.ObjectID == me2BlackenedCrystalLoc:
		event.Handled = true
		m.chipBlackenedCrystal(p)
	case event.ItemID == me2NewlyMadeCrystal && event.ObjectID == me2TempleDeathAltarLoc:
		event.Handled = true
		if m.stage(p) < me2StageAltar {
			return
		}
		if !p81Has(p, me2DeathTalismanItem, 1) {
			p.SendMessage("You need a death talisman to reach the altar.")
			return
		}
		m.play(p, me2ThorgelNPC,
			"the-temple-of-light-charging-the-newly-made-crystal-on-the-death-altar", nil)
	case event.ItemID == me2PoweredCrystal && event.ObjectID == me2BlackenedCrystalLoc:
		event.Handled = true
		if m.stage(p) < me2StagePowered {
			return
		}
		m.play(p, me2ThorgelNPC, "the-temple-of-light-resealing-the-temple", nil)
	case event.ObjectID == me2PillarOfLightLoc:
		event.Handled = m.placeFracturedCrystal(event)
	}
}

// --- journal + rewards ---

func (m *mourningsEndPartII) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	head := []string{
		"<str>I spoke to Arianwyn in Lletya and agreed to investigate</str>",
		"<str>the Temple of Light for the elves.</str>",
		"",
	}
	switch {
	case stage >= me2StageComplete:
		return append(head,
			"<str>I restored the temple's safeguards and told Arianwyn.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>")
	case stage >= me2StageResealed:
		return append(head,
			"I placed the powered crystal among the shards; the temple",
			"safeguards are restored.", "",
			"I should tell <col=800000>Arianwyn</col> the temple is safe.")
	case stage >= me2StagePowered:
		return append(head,
			"I charged the newly made crystal on the Death Altar.", "",
			"I must place it with the <col=800000>blackened crystal</col>.")
	case stage >= me2StageTalisman:
		return append(head,
			"I have Thorgel's <col=800000>death talisman</col>.",
			"I must charge the newly made crystal on the <col=800000>Death Altar</col>.")
	case stage >= me2StageList:
		return append(head,
			"Thorgel at the Death Altar wants supplies from his list.",
			"Give him the items in exchange for a <col=800000>death talisman</col>.")
	case stage >= me2StagePuzzle:
		return append(head, "I solved the light puzzle and can reach the Death Altar.")
	case stage >= me2StageCrystalMade:
		return append(head,
			"Eluned made me a <col=800000>newly made crystal</col>.",
			"I must take it to the <col=800000>Death Altar</col> at the end of the temple.")
	case stage >= me2StageSample:
		return append(head,
			"I chiselled a sample of the <col=800000>blackened crystal</col>.",
			"I should show it to <col=800000>Arianwyn</col>.")
	case stage >= me2StageTempleFound:
		return append(head,
			"I found the dig team dead outside the temple.",
			"I should search the temple for a black crystal.")
	case stage >= me2StageTunnelAccess:
		return append(head,
			"Essyllt gave me a <col=800000>new key</col> to the mourner tunnels.")
	case stage >= me2StageStarted:
		return []string{
			"<str>Arianwyn asked me to find out how close the Iorwerth</str>",
			"<str>elves are to finding the Temple of Light.</str>", "",
			"I should gain access to the mourners' mine under",
			"<col=800000>West Ardougne</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Arianwyn</col>",
		"in <col=800000>Lletya</col>.",
	}
}

func (m *mourningsEndPartII) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		m.syncAltarDoor(event.Player)
		m.syncThorgelAppearance(event.Player)
	}
}

func (m *mourningsEndPartII) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		m.syncAltarDoor(p)
		m.syncThorgelAppearance(p)
	}
}

func (m *mourningsEndPartII) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != "mournings_end_part_ii" {
		return
	}
	if event.Stage == 0 {
		event.Player.SetAttribute(me2ThorgelListAttr, "")
		event.Player.SetAttribute(me2ThorgelTurnedInAttr, "")
	}
	m.syncAltarDoor(event.Player)
}

func registerMourningsEndPartII(rt *runtime, api *plugins.Api) *mourningsEndPartII {
	m := &mourningsEndPartII{
		rt: rt, api: api,
		elunedCopies:   map[*game.Player]*game.NPC{},
		elunedWatchers: map[*game.Player]bool{},
		random:         p81RandInt,
	}
	api.PersistAttribute(me2ThorgelListAttr)
	api.PersistAttribute(me2ThorgelTurnedInAttr)
	m.quest = rt.registerQuest(api, QuestDef{
		Key: "mournings_end_part_ii", Name: me2Page,
		VarpID: me2Varp, HasVarp: true,
		VarbitID: me2VarbitStage, HasVarbit: true,
		StartedValue: intPtr(me2StageStarted), CompletionValue: intPtr(me2StageComplete),
		QuestPoints:     2,
		XPRewards:       []XPReward{{SkillID: game.SkillAgility, Amount: 60000, Label: "Agility"}},
		RewardItemID:    intPtr(me2CrystalTrinketItem),
		RewardItemLabel: "Crystal trinket",
		OtherRewards:    []string{"Access to the Death Altar"},
		BuildJournal:    m.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillAgility, 60000)
		},
	})
	talk := map[string]plugins.NpcInteractionHandler{"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
		return m.talkToArianwyn(event) || m.talkToEssyllt(event) || m.talkToThorgel(event)
	}}
	api.OnNpcInteraction("Arianwyn", talk)
	api.OnNpcInteraction("Essyllt", talk)
	api.OnNpcInteraction("Thorgel", talk)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", m.handleHook)
	api.OnCustomEvent("npc-dialogue:condition", m.handleCondition)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	noted := false
	api.OnItemOnObject(m.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(m.handleObjectInteraction)
	api.OnPlayerLogin(m.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			m.clearEluned(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", m.handleBootstrap)
	api.OnCustomEvent("quest:stage-changed", m.handleStageChanged)
	return m
}
