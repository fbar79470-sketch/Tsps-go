package quests

import (
	"reflect"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Pandemonium (members), ported from Pandemonium.Quest.js
// (2,004 lines).
//
// The words come from the "Pandemonium" transcript page;
// this supplies the variant selector for 'Squawking' Steve
// Beanie, Ribs, Junior Jim and the port masters, the
// Talk-to takeover for Will and Anne (their spawned cache
// ids are not the indexed ones, so the dialogue id lookup
// cannot reach the quest page), the prose-condition
// answers, the dialogue line/action stage edges, the
// shipyard crates/schematics and ledger interactions, the
// journal and the rewards.
//
// Stages (varbit 18314 "sailing_intro", varp 4959 bits
// 0-5), exactly as live sends them: 2 accepted the
// interview, 4 interview finished, 6 boarded Will and
// Anne's ship, 8 briefed, 10 took the helm, 12 stopped at
// the wreck, 14 salvaging explained, 16 washed ashore at
// the Pandemonium (Steve greets the player), 18
// mid-welcome, 20 sent to Ribs, 22 Ribs's tale done, 24
// sent to Junior Jim, 26 cup offered, 28 cup given and
// the raft granted, 30 cargo hold built, 32 log given, 34
// Jim's cargo request logged, 36 boarded the raft, 38
// docked at Port Sarim, 40 boarded again with the crate,
// 42 docked at the Pandemonium, 44 crate delivered, 46
// told Jim, 48 Old Grog departs, 50 complete. Sibling
// bits re-sent on login: 18315 reached-wreck, 18316
// received-repair-kits.
//
// Rewards: 1 Quest point, 300 Sailing XP (plus 100 on
// delivering the cargo, in the ledger dialogue), access
// to Sailing and The Pandemonium, a raft, 25 sawmill
// coupon (wood plank), 2 repair kits (in the raft's
// cargo hold) and a spyglass (live has Chartin' Charles
// hand it out; that hand-out is not implemented, so
// onReward grants it until it is).
//
// Gaps/seams (the sailing-owned pieces have no quest-
// facing Go API yet, so they are named custom events and
// fail closed when unanswered, as upstream with the
// sailing plugin absent):
// - Will and Anne's tutorial ship is the shared
//   pandemonium_tutorial_ship static ship upstream; here
//   boarding emits "sailing:pandemonium-tutorial-ship"
//   ({player, atWreck, accepted}) and, unanswered, the
//   boarding/sail-off/arrival dialogue still plays in
//   order at the dock so the stage edges (6/8/12/14) are
//   reachable; the real voyage (helm/sails steering,
//   gust/trim/lull crew lines, wreck-zone stop) is
//   answered through the sailing:gust/trimmed/lull/
//   sail-mode-changed events when a tutorial scene is
//   marked aboard by that seam. Exact journey timing is
//   not reproduced.
// - Deploy uses the captured private ship/shore maps
//   upstream; here the salvaging hook plays the deploy
//   variant and the push-overboard/walk actions move the
//   player to the Pandemonium landing/pub and set stage
//   16, without the instanced scene, cameras or actor
//   sequences.
// - The raft grant, Jim's cargo port task (599), the
//   shipyard visit and the cargo-hold material cover are
//   sailing-owned: this emits "sailing:grant-boat",
//   "port-tasks:assign" and "sailing:shipyard-visit"
//   requests and answers sailing:facility-cost/built,
//   sailing:shipyard-exited/visit-ended, sailing:boarded/
//   left and port-tasks:hold-warning when sailing emits
//   them. Unanswered, the shipyard action falls back to
//   the shipyard tile teleport (upstream's own fallback)
//   and the ledger delivery still advances on its
//   dialogue action.
// - Old Grog has no transcript page of his own: his
//   Talk-to and Steve's both play the finale variant; he
//   is owner-spawned from the delivery and removed on
//   "Old Grog departs".
// - Will and Anne have no post-quest variant, so a
//   completed player falls through to their standard
//   page. Their short "after starting" variants lost
//   their jump targets, so the full interview is replayed
//   at stage 2 or 4.
// - Steve's pub shop opens through the npc-dialogue:action
//   open_interface seam (shop 1415); no Go handler opens
//   it by id yet.

const (
	panPage      = "Pandemonium"
	panStartHook = "quest:pandemonium:start"

	panVarp            = 4959
	panVarbit          = 18314
	panVarbitWreck     = 18315
	panVarbitKits      = 18316
	panHintArrowVarbit = 14192
	panShopPub         = 1415

	panStageStarted        = 2
	panStageInterviewDone  = 4
	panStageBoarded        = 6
	panStageSailing        = 8
	panStageSailAccepted   = 10
	panStageArrived        = 12
	panStageSalvageReady   = 14
	panStageSalvaged       = 16
	panStageWelcomed       = 18
	panStageSentToRibs     = 20
	panStageRibsDone       = 22
	panStageSentToJim      = 24
	panStageCupOffered     = 26
	panStageCupGiven       = 28
	panStageHoldBuilt      = 30
	panStageLogGiven       = 32
	panStageJobAccepted    = 34
	panStageRaftBoarded    = 36
	panStagePortSarim      = 38
	panStageCargoBoarded   = 40
	panStagePandemonium    = 42
	panStageCargoDelivered = 44
	panStageJimDone        = 46
	panStageGrogDone       = 48
	panStageComplete       = 50

	panWillNPC        = 14959
	panAnneNPC        = 14964
	panWillDockRaw    = 14957
	panWillBoatRaw    = 14958
	panAnneDockRaw    = 14962
	panAnneBoatRaw    = 14963
	panSteveRaw       = 14967
	panRibsRaw        = 14970
	panRibsNPC        = 14971
	panJimShipyardRaw = 14973
	panOldGrogRaw     = 14976
	panOldGrogNPC     = 14977
	panPortSarimNPC   = 15459
	panPortPanNPC     = 15461

	panOldCupItem      = 31338
	panHammerItem      = 2347
	panSawItem         = 8794
	panCaptainsLogItem = 31985
	panSailingLogItem  = 31986
	panCrateItem       = 32807
	panCouponItem      = 32083
	panRepairKitItem   = 31964
	panSpyglassItem    = 31803
	panShipwrightIcon  = 32916
	panPortTaskIcon    = 32913
	panDockIcon        = 32914

	panHookObj       = 60482 // salvaging hook (visible child)
	panCrateHammers  = 59732
	panCrateSaws     = 59733
	panSchematicsObj = 59718
	panLedgerObj2    = 60320
	panLedgerObj3    = 60321

	panSailingXP       = 300
	panCargoXP         = 100
	panCoupons         = 25
	panRepairKits      = 2
	panQuestPortTaskID = 599
	panDockID          = "the_pandemonium"
	panRaftHoldRow     = 8462 // raft cargo hold facility row

	panStageVersionAttr = "pandemonium:stage-version"
	panStageVersion     = 3
	panCargoGiftsAttr   = "pandemonium:cargo-hold-gifts"
	panTutorialHelmAttr = "pandemonium:tutorial-helm"
	panTutorialSailAttr = "pandemonium:tutorial-sails"

	panOverlayHUDUID = (161 << 16) | 8
	panIntroHUD      = 345
	panHintScript    = 627
)

// Intro HUD hint steps (clientscript 627; 0 or less hides).
const (
	panHintHidden    = 0
	panHintHelm      = 1
	panHintHeading   = 2
	panHintStop      = 3
	panHintRestart   = 4
	panHintTrim      = 5
	panHintBoost     = 6
	panHintHook      = 7
	panHintSaw       = 8
	panHintHammer    = 9
	panHintGangplank = 10
	panHintHotspot   = 11
	panHintStopHere  = 12
	panHintDone      = -1
)

var (
	panSteveIDs = map[int]bool{14968: true, 14969: true}
	panJimIDs   = map[int]bool{14974: true, 14975: true, 15238: true}

	panPortSarimTile  = game.Location{X: 3025, Y: 3209, Z: 0}
	panLandingTile    = game.Location{X: 3069, Y: 2987, Z: 0}
	panPubTile        = game.Location{X: 3050, Y: 2967, Z: 0}
	panShipyardTile   = game.Location{X: 2084, Y: 2730, Z: 0}
	panSteveTile      = game.Location{X: 3050, Y: 2966, Z: 0}
	panRibsTile       = game.Location{X: 3051, Y: 2974, Z: 0}
	panOldGrogTile    = game.Location{X: 3049, Y: 2968, Z: 0}
	panJimYardTile    = game.Location{X: 2083, Y: 2724, Z: 0}
	panSarimLedgerAt  = game.Location{X: 3028, Y: 3194, Z: 0}
	panPanLedgerAt    = game.Location{X: 3061, Y: 2985, Z: 0}
	panWreckZone      = [4]int{3018, 3040, 3030, 3050}
	panArrowSaws      = panArrow{x: 2082, y: 2720, height: 60, position: 2}
	panArrowHammers   = panArrow{x: 2082, y: 2721, height: 60, position: 2}
	panArrowGangplank = panArrow{x: 2087, y: 2724, height: 30, position: 5}
)

type panArrow struct {
	x, y, height, position int
}

// panTutorial is the tutorial-voyage scene state this
// quest tracks; the ship itself is sailing-owned (see
// the header seam).
type panTutorial struct {
	aboard       bool // the sailing seam accepted the ship
	helmTaken    bool
	sailsRaised  bool
	voyage       bool
	arrived      bool
	toldToStop   bool
	will, anne   *game.NPC
	boat         any
	southSaidAt  int
	ticks        int
	southPending bool
}

type pandemonium struct {
	rt             *runtime
	api            *plugins.Api
	quest          *Quest
	objectsDone    bool
	steveByPlayer  map[*game.Player]*game.NPC
	ribsByPlayer   map[*game.Player]*game.NPC
	grogByPlayer   map[*game.Player]*game.NPC
	shipJimByPlay  map[*game.Player]*game.NPC
	tutorialByPlay map[*game.Player]*panTutorial
	shipyardByPlay map[*game.Player]bool
}

func (q *pandemonium) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *pandemonium) questRaft(p *game.Player) *game.OwnedBoat {
	if p == nil || p.GetSailing() == nil {
		return nil
	}
	for i := range p.GetSailing().Boats {
		if p.GetSailing().Boats[i].Type == "raft" {
			return &p.GetSailing().Boats[i]
		}
	}
	return nil
}

// grantRaft: Jim gives the cup's new owner a raft in
// their next free boat slot. Sailing-owned; the request
// seam is named in the header.
func (q *pandemonium) grantRaft(p *game.Player) {
	if q.questRaft(p) != nil {
		return
	}
	q.rt.emitEvent("sailing:grant-boat", map[string]any{
		"player": p, "type": "raft", "dock": panDockID,
		"bare": true, // cargo hold is built at the shipyard
	})
}

// assignCargoTask puts Jim's cargo task in the player's
// first port-task slot. Sailing-owned seam; unanswered
// reads as assigned so the dialogue stage edge is not
// blocked by the missing producer (the crate hand-out
// and delivery are dialogue actions either way).
func (q *pandemonium) assignCargoTask(p *game.Player) bool {
	req := map[string]any{
		"player": p, "id": panQuestPortTaskID, "accepted": true,
	}
	q.rt.emitEvent("port-tasks:assign", req)
	accepted, _ := req["accepted"].(bool)
	return accepted
}

// resetCargo: ::quest pandemonium reset starts over, so
// the crate and task slot go with it.
func (q *pandemonium) resetCargo(p *game.Player) {
	q.rt.emitEvent("port-tasks:release", map[string]any{
		"player": p, "id": panQuestPortTaskID,
	})
	if state := p.GetSailing(); state != nil {
		for i := range state.Boats {
			for j, slot := range state.Boats[i].Cargo {
				if slot != nil && slot.ID == panCrateItem {
					state.Boats[i].Cargo[j] = nil
				}
			}
		}
	}
}

// questCargoWarning words the hold warning for Jim's
// crate itself, with two answers.
func (q *pandemonium) questCargoWarning(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	if p == nil || q.quest.IsComplete(p) {
		return
	}
	raft := q.questRaft(p)
	if raft == nil {
		return
	}
	crates := 0
	for _, slot := range raft.Cargo {
		if slot != nil && slot.ID == panCrateItem {
			crates += slot.Amount
		}
	}
	if crates < 1 {
		return
	}
	// The prompt's Boat must be this raft; a payload
	// without one is left alone.
	if boat := panPayloadBoat(payload); boat != nil && boat.Slot != raft.Slot {
		return
	}
	panSetPayloadField(payload, "Title", "Jim's cargo is still in the cargo hold.")
	if options := panPayloadOptions(payload); len(options) > 1 {
		panSetPayloadOptions(payload,
			[]string{options[0], options[len(options)-1]})
	}
}

// ---- cross-package payload readers (sailing events) ----

func panPayloadValue(payload any) (reflect.Value, bool) {
	if payload == nil {
		return reflect.Value{}, false
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false
		}
		value = value.Elem()
	}
	return value, value.Kind() == reflect.Struct
}

func panPayloadInt(payload any, field string) (int, bool) {
	if req, ok := payload.(map[string]any); ok {
		switch v := req[strings.ToLower(field[:1])+field[1:]].(type) {
		case int:
			return v, true
		}
		return 0, false
	}
	value, ok := panPayloadValue(payload)
	if !ok {
		return 0, false
	}
	f := value.FieldByName(field)
	if !f.IsValid() || f.Kind() != reflect.Int {
		return 0, false
	}
	return int(f.Int()), true
}

func panPayloadBoat(payload any) *game.OwnedBoat {
	value, ok := panPayloadValue(payload)
	if !ok {
		return nil
	}
	f := value.FieldByName("Boat")
	if !f.IsValid() {
		return nil
	}
	boat, _ := f.Interface().(*game.OwnedBoat)
	return boat
}

func panPayloadOptions(payload any) []string {
	value, ok := panPayloadValue(payload)
	if !ok {
		return nil
	}
	f := value.FieldByName("Options")
	if !f.IsValid() {
		return nil
	}
	options, _ := f.Interface().([]string)
	return options
}

func panSetPayloadField(payload any, field, text string) {
	value, ok := panPayloadValue(payload)
	if !ok {
		return
	}
	if f := value.FieldByName(field); f.IsValid() && f.CanSet() &&
		f.Kind() == reflect.String {
		f.SetString(text)
	}
}

func panSetPayloadOptions(payload any, options []string) {
	value, ok := panPayloadValue(payload)
	if !ok {
		return
	}
	if f := value.FieldByName("Options"); f.IsValid() && f.CanSet() {
		f.Set(reflect.ValueOf(options))
	}
}

func panSetPayloadBool(payload any, field string, v bool) {
	value, ok := panPayloadValue(payload)
	if !ok {
		return
	}
	if f := value.FieldByName(field); f.IsValid() && f.CanSet() &&
		f.Kind() == reflect.Bool {
		f.SetBool(v)
	}
}

// panEventPlayerReason reads a sailing boarded/left
// payload: a map {player, reason} or a struct.
func panEventPlayerReason(payload any) (*game.Player, string) {
	if req, ok := payload.(map[string]any); ok {
		p, _ := req["player"].(*game.Player)
		reason, _ := req["reason"].(string)
		return p, reason
	}
	p, _, _ := fmpPayloadFields(payload)
	reason := ""
	if value, ok := panPayloadValue(payload); ok {
		if f := value.FieldByName("Reason"); f.IsValid() &&
			f.Kind() == reflect.String {
			reason = f.String()
		}
	}
	return p, reason
}

// handleBoarded: sailing's board/leave events carry the
// quest's boat legs.
func (q *pandemonium) handleBoarded(payload any) {
	p, _ := panEventPlayerReason(payload)
	if p == nil {
		return
	}
	q.shipyardHint(p)
	switch q.stage(p) {
	case panStageJobAccepted:
		q.quest.SetStage(p, panStageRaftBoarded)
	case panStagePortSarim:
		q.quest.SetStage(p, panStageCargoBoarded)
	}
}

func (q *pandemonium) handleLeft(payload any) {
	p, reason := panEventPlayerReason(payload)
	if p == nil || (reason != "" && reason != "disembark") {
		return
	}
	q.shipyardHint(p)
	switch q.stage(p) {
	case panStageRaftBoarded:
		q.quest.SetStage(p, panStagePortSarim)
	case panStageCargoBoarded:
		q.quest.SetStage(p, panStagePandemonium)
	}
}

// teleportAfterDialogue moves the player once the
// dialogue has closed: a step's teleport would cut off
// the lines that follow it in the transcript.
func (q *pandemonium) teleportAfterDialogue(p *game.Player, tile game.Location, onArrival func()) {
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			q.teleportAfterDialogue(p, tile, onArrival)
			return
		}
		p81Move(p, tile)
		if onArrival != nil {
			onArrival()
		}
	})
}

func (q *pandemonium) removeTracked(p *game.Player, m map[*game.Player]*game.NPC) {
	if npc := m[p]; npc != nil && npc.IsRegistered() {
		q.api.RemoveNpc(npc)
	}
	delete(m, p)
}

func (q *pandemonium) hasNpcNear(p *game.Player, npcID int, tile game.Location, rng int) bool {
	if q.rt.npcsFunc == nil {
		return false
	}
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || npc.ID != npcID {
			continue
		}
		if npc.IsOwnerOnly() && npc.Owner() != p {
			continue
		}
		at := npc.Location()
		if at.Z != tile.Z {
			continue
		}
		if max(feudAbs(at.X-tile.X), feudAbs(at.Y-tile.Y)) <= rng {
			return true
		}
	}
	return false
}

// ---- intro HUD, step text and hint arrows ----

func (q *pandemonium) openIntroHud(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSubInterface(panOverlayHUDUID, panIntroHUD, 1)
	}
}

func (q *pandemonium) closeIntroHud(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.CloseSubInterface(panOverlayHUDUID)
	}
}

// pointAt: live resets the arrow and its varbit before
// each new one.
func (q *pandemonium) pointAt(p *game.Player, arrow panArrow) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(panHintArrowVarbit, 0)
	sender.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
	sender.SendVarbit(panHintArrowVarbit, 1)
	sender.SendPacket(protocol.EncodeHintArrow(2, arrow.x, arrow.y,
		arrow.position, arrow.height))
}

func (q *pandemonium) clearArrow(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(panHintArrowVarbit, 0)
	sender.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
}

// introHint is the HUD's step text, and the arrow live
// shows with it (none clears it).
func (q *pandemonium) introHint(p *game.Player, step int, arrow *panArrow) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendClientScript(panHintScript, game.ClientScriptInt(step))
	}
	if arrow != nil {
		q.pointAt(p, *arrow)
	} else {
		q.clearArrow(p)
	}
}

// ---- the tutorial voyage (sailing seam, see header) ----

func (q *pandemonium) tutorial(p *game.Player) *panTutorial {
	return q.tutorialByPlay[p]
}

// startTutorialShip asks sailing for the tutorial ship;
// unanswered, the scene is tracked here and the dialogue
// plays at the dock (header gap).
func (q *pandemonium) startTutorialShip(p *game.Player, atWreck bool) bool {
	q.endTutorialShip(p, "")
	stage := q.stage(p)
	req := map[string]any{
		"player": p, "ship": "pandemonium_tutorial_ship",
		"atWreck": atWreck, "accepted": false,
	}
	q.rt.emitEvent("sailing:pandemonium-tutorial-ship", req)
	accepted, _ := req["accepted"].(bool)
	helmTaken := atWreck ||
		(stage >= panStageSailAccepted && p81Flag(p, panTutorialHelmAttr))
	sailsRaised := atWreck ||
		(stage >= panStageSailAccepted && p81Flag(p, panTutorialSailAttr))
	scene := &panTutorial{
		aboard: accepted, helmTaken: helmTaken,
		sailsRaised: sailsRaised, arrived: atWreck,
		boat: req["boat"],
	}
	q.tutorialByPlay[p] = scene
	q.openIntroHud(p)
	switch stage {
	case panStageSailing:
		q.introHint(p, panHintHelm, nil)
	case panStageSailAccepted:
		if helmTaken && sailsRaised {
			q.introHint(p, panHintStop, nil)
		} else {
			q.introHint(p, panHintHeading, nil)
		}
	case panStageSalvageReady:
		q.introHint(p, panHintHook, nil)
	}
	return true
}

func (q *pandemonium) endTutorialShip(p *game.Player, reason string) {
	scene := q.tutorial(p)
	if scene == nil {
		return
	}
	delete(q.tutorialByPlay, p)
	q.closeIntroHud(p)
	q.clearArrow(p)
	q.rt.emitEvent("sailing:leave-helm", map[string]any{
		"player": p, "boat": scene.boat,
	})
	q.rt.emitEvent("sailing:leave-supplied-panel", map[string]any{
		"player": p, "boat": scene.boat, "reason": reason,
	})
}

// crewSays is a crewmate's overhead line, also in the
// chatbox as theirs.
func (q *pandemonium) crewSays(p *game.Player, npc *game.NPC, name, text string) {
	line := strings.ReplaceAll(text, "[player name]", p.GetDisplayName())
	if npc != nil && npc.IsRegistered() {
		npc.ForceChat(line)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendTypedGameMessage(protocol.ChatTypeNPCSay, line, name)
	}
}

const (
	panSouthLine     = "We need to be going south."
	panTrimLine      = "[player name]! The sails need trimming! Don't miss out on that wind!"
	panTrimmedLine   = "Very good!"
	panStopHereLine  = "Stop here, [player name]! This is where we want to be!"
	panSouthRepeat   = 35
	panSouthMaxY     = 3140
	panBoardDoneLine = "Take the helm when ready."
	panInterviewLine = "Just let us know when you're ready, and we'll hop aboard!"
)

func (q *pandemonium) voyageScene(p *game.Player, boat any) *panTutorial {
	scene := q.tutorial(p)
	if scene != nil && !scene.arrived && q.stage(p) == panStageSailAccepted &&
		(boat == nil || scene.boat == nil || scene.boat == boat) {
		return scene
	}
	return nil
}

func panEventBoat(payload any) any {
	if req, ok := payload.(map[string]any); ok {
		return req["boat"]
	}
	return nil
}

func (q *pandemonium) handleGust(payload any) {
	p, _ := panEventPlayerReason(payload)
	if p == nil {
		return
	}
	if scene := q.voyageScene(p, panEventBoat(payload)); scene != nil {
		q.crewSays(p, scene.will, "Will", panTrimLine)
		q.introHint(p, panHintTrim, nil)
	}
}

func (q *pandemonium) handleTrimmed(payload any) {
	p, _ := panEventPlayerReason(payload)
	if p == nil {
		return
	}
	if scene := q.voyageScene(p, panEventBoat(payload)); scene != nil {
		q.crewSays(p, scene.anne, "Anne", panTrimmedLine)
		q.introHint(p, panHintBoost, nil)
	}
}

func (q *pandemonium) handleLull(payload any) {
	p, _ := panEventPlayerReason(payload)
	if p == nil {
		return
	}
	if q.voyageScene(p, panEventBoat(payload)) != nil {
		q.introHint(p, panHintStop, nil)
	}
}

// handleSailModeChanged observes an accepted canonical
// mode change; repeated inputs never restart a voyage.
// Live arrives when the player stops the boat at the
// wreck.
func (q *pandemonium) handleSailModeChanged(payload any) {
	p, _ := panEventPlayerReason(payload)
	if p == nil {
		return
	}
	mode := ""
	if req, ok := payload.(map[string]any); ok {
		mode, _ = req["mode"].(string)
	}
	scene := q.voyageScene(p, panEventBoat(payload))
	if scene == nil {
		return
	}
	switch mode {
	case "stop":
		if scene.voyage && q.inWreckZone(p) {
			q.arriveAtWreck(p, scene)
		} else {
			q.introHint(p, panHintRestart, nil)
		}
	case "full", "half":
		if scene.helmTaken && !scene.voyage {
			scene.sailsRaised = true
			scene.voyage = true
			p81SetFlag(p, panTutorialSailAttr, true)
		}
		if scene.toldToStop {
			q.introHint(p, panHintStopHere, nil)
		} else {
			q.introHint(p, panHintStop, nil)
		}
	}
}

func (q *pandemonium) inWreckZone(p *game.Player) bool {
	at := p.Location()
	return at.X >= panWreckZone[0] && at.X <= panWreckZone[1] &&
		at.Y >= panWreckZone[2] && at.Y <= panWreckZone[3]
}

func (q *pandemonium) arriveAtWreck(p *game.Player, scene *panTutorial) {
	scene.arrived = true
	q.rt.emitEvent("sailing:leave-helm", map[string]any{
		"player": p, "boat": scene.boat,
	})
	q.quest.SetStage(p, panStageArrived)
	fmpSendVarbit(p, panVarbitWreck, 1)
	q.introHint(p, panHintHidden, nil)
	q.rt.startTranscript(p, panWillNPC, panPage,
		"reaching-the-salvaging-point", scene.will)
}

func (q *pandemonium) startBoardingDialogue(p *game.Player, scene *panTutorial) {
	if q.tutorial(p) != scene || !p.IsRegistered() ||
		q.stage(p) != panStageBoarded {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
		return
	}
	q.rt.startTranscript(p, panWillNPC, panPage,
		"at-the-boat-talking-to-anne-or-will", scene.will)
}

// ---- owner-spawned pub/dock NPCs ----

func (q *pandemonium) ensureOldGrog(p *game.Player) {
	if npc := q.grogByPlayer[p]; npc != nil && npc.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(q.api, panOldGrogRaw, panOldGrogTile, p); npc != nil {
		q.grogByPlayer[p] = npc
	}
}

func (q *pandemonium) removeOldGrog(p *game.Player) {
	q.removeTracked(p, q.grogByPlayer)
}

// grogTalkTo: talking to Old Grog himself starts the
// finale, as live's run did.
func (q *pandemonium) grogTalkTo(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if q.quest.IsComplete(p) || q.stage(p) < panStageJimDone ||
		q.stage(p) >= panStageGrogDone {
		return false
	}
	if !q.rt.startTranscript(p, panOldGrogNPC, panPage, "talking-to-steve", event.NPC) {
		return false
	}
	event.Handled = true
	return true
}

func (q *pandemonium) ensureRibs(p *game.Player) {
	if npc := q.ribsByPlayer[p]; npc != nil && npc.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(q.api, panRibsRaw, panRibsTile, p); npc != nil {
		q.ribsByPlayer[p] = npc
	}
}

// scheduleEnsureSteve: Steve is spawned one tick late:
// Prying Times owner-spawns him at the same tile in its
// own login hook, so waiting a tick lets this plugin find
// and keep that one instead of doubling him.
func (q *pandemonium) scheduleEnsureSteve(p *game.Player) {
	q.rt.p81Later(p, 1, func() { q.ensureSteve(p) })
}

func (q *pandemonium) ensureSteve(p *game.Player) {
	if npc := q.steveByPlayer[p]; npc != nil && npc.IsRegistered() {
		return
	}
	if q.hasNpcNear(p, panSteveRaw, panSteveTile, 10) {
		return
	}
	if npc := p81SpawnOwner(q.api, panSteveRaw, panSteveTile, p); npc != nil {
		q.steveByPlayer[p] = npc
	}
}

// steveNear is the Steve this player sees in the pub:
// ours, or Prying Times' owner spawn.
func (q *pandemonium) steveNear(p *game.Player) *game.NPC {
	if npc := q.steveByPlayer[p]; npc != nil && npc.IsRegistered() {
		return npc
	}
	if q.rt.npcsFunc == nil {
		return nil
	}
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || npc.ID != panSteveRaw {
			continue
		}
		if npc.IsOwnerOnly() && npc.Owner() != p {
			continue
		}
		at := npc.Location()
		if feudAbs(at.X-panSteveTile.X) <= 10 && feudAbs(at.Y-panSteveTile.Y) <= 10 {
			return npc
		}
	}
	return nil
}

func (q *pandemonium) greetWashedUp(p *game.Player) {
	if !p.IsRegistered() || q.stage(p) != panStageSalvaged {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
		return
	}
	steve := q.steveNear(p)
	if steve != nil {
		face := p.Location()
		steve.SetPositionToFace(&face)
	}
	q.rt.startTranscript(p, 14968, panPage,
		"at-the-pandemonium-talking-to-squawking-steve-beanie", steve)
}

func (q *pandemonium) openPandemoniumShop(p *game.Player) {
	q.rt.p81Later(p, 1, func() {
		// The open_interface seam; no Go handler opens the
		// pub shop by id yet (header gap).
		q.rt.emitEvent("npc-dialogue:action", &game.NpcDialogueActionEvent{
			Player: p, NPCID: 14968, StepID: "pan:shop",
			Action: "open_interface", Target: "The Pandemonium (pub)",
		})
	})
}

// ---- variant selection and condition answers ----

func (q *pandemonium) jimVariant(p *game.Player, stage int) string {
	if q.quest.IsComplete(p) {
		return "" // his standard page takes over
	}
	atShipyard := q.shipyardByPlay[p]
	switch stage {
	case panStageSentToJim:
		return "talking-to-junior-jim"
	case panStageCupOffered:
		return "talking-to-junior-jim-talking-to-junior-jim-again-before-showing-him-the-cup-or-using-the-cup-on-him"
	case panStageCupGiven:
		if atShipyard {
			return "the-shipyard-talking-to-junior-jim-again"
		}
		return "talking-to-junior-jim-talking-to-junior-jim-after-giving-him-the-cup"
	case panStageHoldBuilt:
		return "the-shipyard-talking-to-junior-jim-again-2"
	case panStageLogGiven:
		return "the-shipyard-talking-to-junior-jim-after-he-gives-you-the-captain-s-log"
	case panStageJobAccepted:
		return "at-the-pandemonium-talking-to-junior-jim-after-he-asks-for-the-cargo"
	case panStageCargoDelivered:
		return "at-the-pandemonium-talking-to-junior-jim-after-depositing-the-cargo"
	}
	return ""
}

func (q *pandemonium) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	complete := q.quest.IsComplete(p)
	stage := q.stage(p)
	variant := ""
	switch {
	case panSteveIDs[npcID]:
		switch {
		case complete || stage >= panStageGrogDone:
			q.removeOldGrog(p)
			variant = "talking-to-steve-talking-to-steve-again-after-old-grog-departs"
		case stage >= panStageJimDone:
			q.ensureOldGrog(p)
			variant = "talking-to-steve"
		case stage >= panStageSentToJim:
			variant = "at-the-pandemonium-subsequent-dialogue-with-squawking-steve-beanie"
		case stage >= panStageRibsDone:
			variant = "at-the-pandemonium-talking-to-squawking-steve-beanie-again"
		case stage >= panStageWelcomed:
			variant = "at-the-pandemonium-talking-to-squaking-steve-beanie-again"
		case stage >= panStageSalvaged:
			variant = "at-the-pandemonium-talking-to-squawking-steve-beanie"
		default:
			return nil
		}
		if stage < panStageCargoDelivered && !complete && stage < panStageJimDone {
			q.removeOldGrog(p)
		}
	case npcID == panRibsNPC:
		switch {
		case complete || stage >= panStageRibsDone:
			variant = "at-the-pandemonium-talking-to-ribs-again"
		case stage >= panStageSentToRibs:
			variant = "at-the-pandemonium-talking-to-ribs"
		default:
			return nil
		}
	case npcID == panOldGrogNPC:
		if !complete && stage >= panStageJimDone && stage < panStageGrogDone {
			variant = "talking-to-steve"
		} else {
			return nil
		}
	case panJimIDs[npcID]:
		variant = q.jimVariant(p, stage)
		if variant == "" {
			return nil
		}
	case npcID == panPortSarimNPC:
		if stage >= panStageLogGiven && stage < panStagePortSarim {
			variant = "at-port-sarim-talking-to-the-port-master"
		} else {
			return nil
		}
	case npcID == panPortPanNPC:
		switch {
		case stage == panStagePandemonium:
			variant = "at-the-pandemonium-talking-to-the-port-master"
		case stage >= panStageCargoDelivered && stage < panStageJimDone:
			variant = "at-the-pandemonium-talking-to-the-port-master-after-dropping-off-the-cargo"
		default:
			return nil
		}
	default:
		return nil
	}
	return p81Variant(panPage, variant)
}

func (q *pandemonium) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	held := func(itemID int) bool { return p81Has(p, itemID, 1) }
	switch event.StepID {
	case "W3C3C9": // cannot start: no requirements
		return p81Answer(false)
	case "CCJ1aq", "jS98T4", "43Ms0-", "K30w8b", "JFe9GO":
		return p81Answer(p81FreeSlots(p) < 1)
	case "XUpDAq":
		return p81Answer(!held(panOldCupItem) && p81FreeSlots(p) < 1)
	case "CNjUL8":
		// The question comes after the welcome's 18 line;
		// 20 is set once it's answered.
		return p81Answer(q.stage(p) < panStageSentToRibs)
	case "A7s0Gf", "hf2_5G":
		return p81Answer(!held(panOldCupItem))
	case "a8695u":
		return p81Answer(held(panOldCupItem))
	case "WjitRI":
		return p81Answer(!(held(panHammerItem) && held(panSawItem)))
	case "3rjK-a":
		return p81Answer(held(panHammerItem) && held(panSawItem))
	case "Q7H8oK":
		return p81Answer(!held(panHammerItem))
	case "xuFc3_":
		return p81Answer(held(panHammerItem))
	case "N0YXhs":
		return p81Answer(!held(panSawItem))
	case "VWaptx":
		return p81Answer(held(panSawItem))
	case "abPgqO", "p6q3K5", "TpqvDF":
		return p81Answer(held(panCrateItem))
	case "dnoJFg", "ypYvbi":
		return p81Answer(!held(panCrateItem))
	}
	return nil
}

// willAnneTalkTo: Will and Anne are not in the dialogue
// index under their spawned ids, so their whole
// conversation is replayed through startTranscript.
func (q *pandemonium) willAnneTalkTo(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.DefinitionName != "Will" && event.DefinitionName != "Anne" &&
		event.NpcID != panWillNPC && event.NpcID != panAnneNPC &&
		event.NpcID != panWillDockRaw && event.NpcID != panWillBoatRaw &&
		event.NpcID != panAnneDockRaw && event.NpcID != panAnneBoatRaw {
		return false
	}
	if q.quest.IsComplete(p) {
		return false // no post-quest variant in the dump
	}
	stage := q.stage(p)
	talk := func(variant string) bool {
		if !q.rt.startTranscript(p, event.NpcID, panPage, variant, event.NPC) {
			return false
		}
		event.Handled = true
		return true
	}
	switch {
	case stage >= panStageBoarded && stage <= panStageSalvageReady &&
		(q.tutorial(p) == nil || !q.tutorial(p).aboard):
		// Back at port without the ship: upstream ends the
		// tutorial ship and plays the back-at-port variant.
		// With the seam unanswered the tracked scene is
		// the only ship, so only a missing scene counts.
		if q.tutorial(p) == nil {
			return talk("at-the-boat-talking-to-will-or-anne-back-at-port-sarim")
		}
		fallthrough
	case stage == 0 || stage == panStageStarted || stage == panStageInterviewDone:
		// The short "after starting" variants lose their
		// jump targets, so the full interview is replayed.
		return talk("starting-off-talking-to-anne-or-will")
	case stage == panStageBoarded:
		return talk("at-the-boat-talking-to-anne-or-will")
	case stage == panStageSailing || stage == panStageSailAccepted:
		return talk("at-the-boat-talking-to-will-or-anne-before-sailing-off")
	case stage == panStageArrived:
		return talk("reaching-the-salvaging-point")
	case stage == panStageSalvageReady:
		return talk("reaching-the-salvaging-point-talking-to-anne-or-will-after-they-explain-salvaging-or-interacting-with-the-helm-or-sails")
	}
	return false
}

// ---- dialogue side effects ----

func (q *pandemonium) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != panStartHook {
		return
	}
	p := event.Player
	p.SetAttribute(panStageVersionAttr, panStageVersion)
	if q.stage(p) == 0 {
		q.quest.SetStage(p, panStageStarted)
	}
}

func panVariantsOf(event *game.NpcDialogueLineEvent) []string {
	var out []string
	for _, page := range event.Pages {
		if page.Page == panPage {
			out = append(out, page.Variants...)
		}
	}
	return out
}

func panHasVariant(event *game.NpcDialogueLineEvent, variant string) bool {
	for _, name := range panVariantsOf(event) {
		if name == variant {
			return true
		}
	}
	return false
}

// handleDialogueLine: the transcript has no end-of-branch
// action for these; their lines carry the stage. A line's
// event comes when its chain is built, ahead of the line;
// live changes the stage as the line shows, so each
// change runs from Before and checks the stage then.
func (q *pandemonium) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := q.stage(p)
	speaker := event.Step.Speaker
	setSpeaker := func(id int) { event.SpeakerID = &id }
	switch speaker {
	case "Will":
		if stage >= panStageBoarded && stage <= panStageSalvaged {
			setSpeaker(panWillBoatRaw)
		} else {
			setSpeaker(panWillDockRaw)
		}
	case "Anne":
		if stage >= panStageBoarded && stage <= panStageSalvaged {
			setSpeaker(panAnneBoatRaw)
		} else {
			setSpeaker(panAnneDockRaw)
		}
	case "Old Grog":
		setSpeaker(panOldGrogRaw)
	}
	advance := func(from []int, to int, also func()) {
		previous := event.Before
		event.Before = func() {
			if previous != nil {
				previous()
			}
			for _, want := range from {
				if q.stage(p) == want {
					q.quest.SetStage(p, to)
					if also != nil {
						also()
					}
					return
				}
			}
		}
	}
	text := event.Text
	switch {
	case (event.NPCID == panWillNPC || event.NPCID == panAnneNPC) &&
		strings.Contains(text, panInterviewLine):
		advance([]int{panStageStarted}, panStageInterviewDone, nil)
	case speaker == "Anne" && strings.HasSuffix(text, panBoardDoneLine) &&
		panHasVariant(event, "at-the-boat-talking-to-anne-or-will"):
		// The boarding brief ends at stage 8 (the tutorial
		// scene's own line handler upstream).
		advance([]int{panStageBoarded}, panStageSailing, func() {
			if scene := q.tutorial(p); scene != nil && !scene.helmTaken {
				q.introHint(p, panHintHelm, nil)
			}
		})
	case text == "*sigh*" && stage == panStageArrived &&
		panHasVariant(event, "reaching-the-salvaging-point"):
		advance([]int{panStageArrived}, panStageSalvageReady, func() {
			if q.tutorial(p) != nil {
				q.introHint(p, panHintHook, nil)
			}
		})
	case panSteveIDs[event.NPCID] &&
		strings.HasPrefix(text, "Aye! To be sure! This here is the finest establishment"):
		advance([]int{panStageSalvaged}, panStageWelcomed, nil)
	case panSteveIDs[event.NPCID] && strings.Contains(text, "speak to Ribs"):
		advance([]int{panStageSalvaged, panStageWelcomed}, panStageSentToRibs, nil)
	case event.NPCID == panRibsNPC &&
		strings.HasPrefix(text, "You should talk to Steve. He already put out a bounty"):
		advance([]int{panStageSentToRibs}, panStageRibsDone, nil)
	case panSteveIDs[event.NPCID] && text == "Jolly Roger!" &&
		panHasVariant(event, "at-the-pandemonium-talking-to-squawking-steve-beanie-again"):
		advance([]int{panStageRibsDone}, panStageSentToJim, nil)
	case panJimIDs[event.NPCID] &&
		strings.HasPrefix(text, "Er... I do have this cup I found."):
		advance([]int{panStageSentToJim}, panStageCupOffered, nil)
	case panJimIDs[event.NPCID] &&
		strings.Contains(text, "I've also chucked some useful bits and bobs in your cargo hold."):
		previous := event.Before
		event.Before = func() {
			if previous != nil {
				previous()
			}
			if q.stage(p) == panStageCargoDelivered {
				q.stowCargoHoldGifts(p)
			}
		}
	case panJimIDs[event.NPCID] && text == "Don't mention it, mate.":
		advance([]int{panStageCargoDelivered}, panStageJimDone, func() {
			q.upgradeCaptainsLog(p)
		})
	}
}

// stowCargoHoldGifts: Jim's repair kits go in the raft's
// cargo hold, with varbit 18316, when he says so. What
// the hold can't take goes to the player.
func (q *pandemonium) stowCargoHoldGifts(p *game.Player) {
	if p81Flag(p, panCargoGiftsAttr) {
		return
	}
	p81SetFlag(p, panCargoGiftsAttr, true)
	fmpSendVarbit(p, panVarbitKits, 1)
	stored := 0
	if raft := q.questRaft(p); raft != nil {
		for _, slot := range raft.Cargo {
			if slot != nil && slot.ID == panRepairKitItem {
				slot.Amount += panRepairKits
				stored = panRepairKits
				break
			}
		}
		if stored == 0 {
			for i, slot := range raft.Cargo {
				if slot == nil {
					raft.Cargo[i] = &game.CargoSlot{
						ID: panRepairKitItem, Amount: panRepairKits,
					}
					stored = panRepairKits
					break
				}
			}
		}
	}
	for i := stored; i < panRepairKits; i++ {
		giveReward(p, panRepairKitItem, 1)
	}
}

// upgradeCaptainsLog: stage 46 replaces the starter log
// with the full captain's log in its slot.
func (q *pandemonium) upgradeCaptainsLog(p *game.Player) {
	inv := p.Inventory()
	if inv == nil {
		return
	}
	for slot, item := range inv.Items() {
		if item.ID() == panCaptainsLogItem {
			inv.SetItem(slot, game.NewItem(panSailingLogItem, 1))
			inv.RefreshItems()
			return
		}
	}
}

func (q *pandemonium) boardShip(p *game.Player) {
	p.SetAttribute(panStageVersionAttr, panStageVersion)
	stage := q.stage(p)
	if !q.startTutorialShip(p, stage >= panStageArrived && stage <= panStageSalvageReady) {
		return
	}
	if q.stage(p) < panStageBoarded {
		q.quest.SetStage(p, panStageBoarded)
	}
	if stage <= panStageBoarded {
		scene := q.tutorial(p)
		q.rt.p81Later(p, 2, func() { q.startBoardingDialogue(p, scene) })
	}
}

// dropJumps drops a trailing wiki "the conversation
// continues below" jump (the cutscene tail).
func panDropJumps(steps []definition.DialogueStep) []definition.DialogueStep {
	out := steps[:0]
	for _, step := range steps {
		if step.Type != "jump" {
			out = append(out, step)
		}
	}
	return out
}

func (q *pandemonium) pushOverboard(p *game.Player) {
	q.endTutorialShip(p, "")
	p81Move(p, panLandingTile)
	q.rt.startTranscriptSelect(p, 14968, panPage,
		"reaching-the-salvaging-point-swimming-to-shore", nil, panDropJumps)
}

func (q *pandemonium) completeQuest(p *game.Player) {
	if !q.quest.IsComplete(p) && q.stage(p) >= panStageJimDone {
		q.quest.Complete(p, CompleteOptions{})
	}
	q.removeOldGrog(p)
}

// panMessageBoxes are the item boxes live shows for the
// quest's hand-outs and tutorials, some with a camera
// and a hint arrow on what they describe.
type panMessageBox struct {
	item   int
	arrow  *panArrow
	camera *[2][3]int
}

var panMessageBoxes = map[string]panMessageBox{
	"LXQu-W": {item: panOldCupItem},
	"jkS3Ej": {item: panOldCupItem},
	"P7HYtI": {item: panOldCupItem},
	"CnlEDp": {item: panSawItem},
	"OgmTuK": {item: panSawItem},
	"niwCRR": {item: panHammerItem},
	"aWG1rA": {item: panHammerItem},
	"7jgwOg": {item: panCaptainsLogItem},
	"g4CUrq": {item: panCaptainsLogItem},
	"DgYchr": {item: panCaptainsLogItem},
	"8bdD6i": {item: panCrateItem},
	"Bvs9Sf": {item: panCrateItem},
	"LhIFh_": {item: panDockIcon,
		arrow: &panArrow{x: 3070, y: 2987, height: 30, position: 3}},
	"_mDPVw": {item: panDockIcon,
		arrow: &panArrow{x: 3070, y: 2987, height: 30, position: 3}},
	"teg4gz": {item: panDockIcon,
		arrow: &panArrow{x: 3070, y: 2987, height: 30, position: 3}},
	"EIOEfn": {item: panShipwrightIcon},
	"VOIS_P": {item: panPortTaskIcon,
		arrow:  &panArrow{x: 3058, y: 2986, height: 140, position: 2},
		camera: &[2][3]int{{3063, 2985, 640}, {3058, 2986, 280}}},
	"mBygf3": {item: panSailingLogItem,
		arrow:  &panArrow{x: 3046, y: 2997, height: 110, position: 6},
		camera: &[2][3]int{{3042, 2991, 720}, {3046, 2998, 120}}},
}

type panCameraSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func (q *pandemonium) showMessageBox(event *game.NpcDialogueActionEvent) {
	if event.Kind != "message" {
		return
	}
	box, ok := panMessageBoxes[event.StepID]
	if !ok {
		return
	}
	p := event.Player
	event.Box = &game.NpcDialogueBox{Items: []int{box.item}}
	camera, _ := p.Session.(panCameraSender)
	if box.camera != nil && camera != nil {
		motion := protocol.CameraMotionRates(232, 100, false)
		camera.SendCameraMoveTo(box.camera[0][0], box.camera[0][1],
			box.camera[0][2], motion)
		camera.SendCameraLookAt(box.camera[1][0], box.camera[1][1],
			box.camera[1][2], motion)
	}
	if box.arrow != nil {
		q.pointAt(p, *box.arrow)
	}
	if box.arrow != nil || box.camera != nil {
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			if box.arrow != nil {
				q.clearArrow(p)
			}
			if box.camera != nil && camera != nil {
				camera.SendCameraReset()
			}
		}
	}
}

func (q *pandemonium) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.showMessageBox(event)
	switch event.StepID {
	case "BDfVg8": // board ship
		event.Handled = true
		event.End = true
		q.boardShip(p)
	case "VuZpfc": // go back to port
		event.Handled = true
		q.endTutorialShip(p, "")
		p81Move(p, panPortSarimTile)
	case "Nm7LVw": // go back to ship
		event.Handled = true
		event.End = true
		q.boardShip(p)
	case "hQBGdU": // push overboard
		event.Handled = true
		event.End = true
		q.pushOverboard(p)
	case "dpOs4I": // walk to the Pandemonium
		event.Handled = true
		if q.stage(p) == panStageSalvageReady || q.stage(p) == panStageArrived {
			// The salvage scene's finish (header gap): stage
			// 16 lands with the pub, Steve greets unprompted.
			event.End = true
			q.quest.SetStage(p, panStageSalvaged)
			q.endTutorialShip(p, "")
			p81Move(p, game.Location{X: 3049, Y: 2970, Z: 0})
			q.ensureSteve(p)
			q.rt.p81Later(p, 4, func() { q.greetWashedUp(p) })
			return
		}
		q.teleportAfterDialogue(p, panPubTile, nil)
	case "TIfJ86": // go to shipyard
		event.Handled = true
		raft := q.questRaft(p)
		req := map[string]any{
			"player": p, "dock": panDockID, "questVisit": true,
			"accepted": false,
		}
		if raft != nil {
			req["slot"] = raft.Slot
		}
		q.rt.emitEvent("sailing:shipyard-visit", req)
		if accepted, _ := req["accepted"].(bool); accepted {
			q.beginShipyardTutorial(p)
		} else {
			q.shipyardByPlay[p] = true
			q.beginShipyardTutorial(p)
			q.teleportAfterDialogue(p, panShipyardTile, nil)
		}
	case "HrNl3J": // back to the Pandemonium
		event.Handled = true
		if !q.shipyardByPlay[p] {
			q.endShipyardTutorial(p)
			return
		}
		q.teleportAfterDialogue(p, panLandingTile, func() {
			q.endShipyardTutorial(p)
		})
	case "n-AhO0": // open Steve's shop
		if !panSteveIDs[event.NPCID] {
			return
		}
		event.Handled = true
		event.End = true
		q.openPandemoniumShop(p)
	case "SJ3WVd": // quest complete
		event.Handled = true
		event.End = true
		q.completeQuest(p)
	case "p40qKY": // salvage message: the cup (and medallion box)
		if !p81Has(p, panOldCupItem, 1) {
			p81Give(p, panOldCupItem, 1)
		}
	case "tHqfi7": // show salvage message
		// Box only in the instanced scene upstream.
	case "P7HYtI": // cup recovery
		if !p81Has(p, panOldCupItem, 1) {
			p81Give(p, panOldCupItem, 1)
		}
	case "jkS3Ej": // give cup: raft granted
		if p81Has(p, panOldCupItem, 1) {
			p81Delete(p, panOldCupItem, 1)
		}
		if q.stage(p) < panStageCupOffered {
			q.quest.SetStage(p, panStageCupOffered)
		}
		q.grantRaft(p)
		if q.stage(p) < panStageCupGiven {
			q.quest.SetStage(p, panStageCupGiven)
		}
	case "niwCRR": // take hammer
		if !p81Has(p, panHammerItem, 1) {
			p81Give(p, panHammerItem, 1)
		}
		q.shipyardHint(p)
	case "CnlEDp": // take saw
		if !p81Has(p, panSawItem, 1) {
			p81Give(p, panSawItem, 1)
		}
		q.shipyardHint(p)
	case "7jgwOg": // log given
		if !p81Has(p, panCaptainsLogItem, 1) {
			p81Give(p, panCaptainsLogItem, 1)
		}
		if q.stage(p) < panStageLogGiven {
			q.quest.SetStage(p, panStageLogGiven)
		}
	case "g4CUrq": // log again given
		if !p81Has(p, panCaptainsLogItem, 1) {
			p81Give(p, panCaptainsLogItem, 1)
		}
		if q.assignCargoTask(p) && q.stage(p) < panStageJobAccepted {
			q.quest.SetStage(p, panStageJobAccepted)
		}
	case "DgYchr": // cargo request
		if q.stage(p) == panStageLogGiven && q.assignCargoTask(p) {
			q.quest.SetStage(p, panStageJobAccepted)
		}
	case "8bdD6i": // take cargo
		if !p81Has(p, panCrateItem, 1) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You don't have enough inventory space.")
				return
			}
			p81Give(p, panCrateItem, 1)
		}
	case "Bvs9Sf": // deliver cargo
		if p81Has(p, panCrateItem, 1) {
			p81Delete(p, panCrateItem, 1)
		}
		if q.stage(p) < panStageCargoDelivered {
			q.quest.SetStage(p, panStageCargoDelivered)
			p.Skills().AddExperiences(game.SkillSailing, panCargoXP)
		}
		q.ensureOldGrog(p)
	case "C5l2Ww": // Old Grog departs
		event.Box = &game.NpcDialogueBox{Statement: true, HoldTicks: 4}
		q.rt.p81Later(p, 3, func() { q.removeOldGrog(p) })
		event.After = func() { q.removeOldGrog(p) }
		if q.stage(p) < panStageGrogDone {
			q.quest.SetStage(p, panStageGrogDone)
		}
	}
}

// ---- objects: hook, shipyard crates/schematics, ledgers ----
// Each case no-ops (leaving Handled false) when the quest
// is not in the stage that owns it, so PortTasks/Prying
// Times still see the click.

func (q *pandemonium) deploySalvagingHook(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	scene := q.tutorial(p)
	if scene == nil {
		return
	}
	event.Handled = true
	switch stage := q.stage(p); {
	case stage == panStageSalvageReady:
		// The instanced salvage scene is sailing/scene-owned
		// (header gap); the deploy dialogue plays here and
		// its push/walk actions carry the stage edges.
		q.rt.startTranscript(p, panWillNPC, panPage,
			"reaching-the-salvaging-point-deploying-the-salvaging-hook", scene.will)
	case stage >= panStageBoarded && stage < panStageSalvageReady:
		q.rt.startTranscript(p, panWillNPC, panPage,
			"at-the-boat-deploying-the-salvaging-hook-before-sailing-off", scene.will)
	}
}

func (q *pandemonium) takeFromCrate(event *plugins.ObjectInteractionEvent, variant string) {
	stage := q.stage(event.Player)
	if stage < panStageCupGiven || stage >= panStageHoldBuilt {
		return
	}
	event.Handled = true
	q.rt.startTranscript(event.Player, 14975, panPage, variant, nil)
}

func (q *pandemonium) modifySchematics(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := q.stage(p)
	switch {
	case stage >= panStageCupGiven && stage < panStageHoldBuilt:
		event.Handled = true
		q.rt.startTranscript(p, 14975, panPage,
			"the-shipyard-modify-boat-schematics-before-building-the-cargo-hold", nil)
	case stage >= panStageHoldBuilt && !q.quest.IsComplete(p):
		event.Handled = true
		q.rt.startTranscript(p, 14975, panPage,
			"the-shipyard-attempting-to-modify-the-cargo-hold", nil)
	}
}

// ---- the quest's shipyard visit ----

func (q *pandemonium) isQuestRaftHold(p *game.Player, boat *game.OwnedBoat, hotspot, facility int) bool {
	raft := q.questRaft(p)
	return q.stage(p) == panStageCupGiven && hotspot == 0 &&
		facility == panRaftHoldRow && raft != nil &&
		(boat == nil || raft.Slot == boat.Slot)
}

func (q *pandemonium) beginShipyardTutorial(p *game.Player) {
	q.ensureShipyardJim(p)
	q.openIntroHud(p)
	q.shipyardHint(p)
}

func (q *pandemonium) ensureShipyardJim(p *game.Player) {
	if npc := q.shipJimByPlay[p]; npc != nil && npc.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(q.api, panJimShipyardRaw, panJimYardTile, p); npc != nil {
		q.shipJimByPlay[p] = npc
	}
}

// shipyardHint: tools first (the saws, then the hammers),
// then the gangplank, then the raft's hotspot.
func (q *pandemonium) shipyardHint(p *game.Player) {
	if q.stage(p) != panStageCupGiven || !q.shipyardByPlay[p] {
		return
	}
	switch {
	case !p81Has(p, panSawItem, 1):
		q.introHint(p, panHintSaw, &panArrowSaws)
	case !p81Has(p, panHammerItem, 1):
		q.introHint(p, panHintHammer, &panArrowHammers)
	default:
		q.introHint(p, panHintGangplank, &panArrowGangplank)
	}
}

// handleFacilityCost: Jim covers the raft cargo hold's
// materials at stage 28.
func (q *pandemonium) handleFacilityCost(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	if p == nil {
		return
	}
	hotspot, _ := panPayloadInt(payload, "Hotspot")
	facility, _ := panPayloadInt(payload, "Facility")
	if q.isQuestRaftHold(p, panPayloadBoat(payload), hotspot, facility) {
		panSetPayloadBool(payload, "Provided", true)
		if req, ok := payload.(map[string]any); ok {
			req["provided"] = true
		}
	}
}

// handleFacilityBuilt: the shipyard UI's completed
// facility build advances the quest exactly once.
func (q *pandemonium) handleFacilityBuilt(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	if p == nil {
		return
	}
	hotspot, _ := panPayloadInt(payload, "Hotspot")
	facility, _ := panPayloadInt(payload, "Facility")
	if !q.isQuestRaftHold(p, panPayloadBoat(payload), hotspot, facility) {
		return
	}
	q.quest.SetStage(p, panStageHoldBuilt)
	q.introHint(p, panHintDone, nil)
	q.rt.startTranscript(p, 14975, panPage,
		"the-shipyard-building-the-cargo-hold", q.shipJimByPlay[p])
}

func (q *pandemonium) endShipyardTutorial(p *game.Player) {
	if _, ok := q.shipJimByPlay[p]; !ok && !q.shipyardByPlay[p] {
		return
	}
	delete(q.shipyardByPlay, p)
	q.closeIntroHud(p)
	q.clearArrow(p)
	q.removeTracked(p, q.shipJimByPlay)
}

func (q *pandemonium) handleShipyardExited(payload any) {
	p, _ := panEventPlayerReason(payload)
	if p == nil {
		return
	}
	q.endShipyardTutorial(p)
	if q.stage(p) != panStageHoldBuilt {
		return
	}
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() || q.stage(p) != panStageHoldBuilt {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			return
		}
		q.rt.startTranscriptSelect(p, 14975, panPage,
			"the-shipyard-talking-to-junior-jim-again-2", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for i, step := range steps {
					if step.ID == "HrNl3J" {
						return steps[i+1:]
					}
				}
				return steps
			})
	})
}

func (q *pandemonium) handleShipyardVisitEnded(payload any) {
	if p, _ := panEventPlayerReason(payload); p != nil {
		q.endShipyardTutorial(p)
	}
}

// ledgerActionID: native clicks keep the physical
// multiloc base separate from its resolved ledger action.
func (q *pandemonium) ledgerActionID(event *plugins.ObjectInteractionEvent) int {
	if event.Definition != nil {
		if id := event.Definition.ID(); id == panLedgerObj2 || id == panLedgerObj3 {
			return id
		}
	}
	return event.ObjectID
}

// handleLedgerInteraction: PortTasks deposits the crate;
// the quest advances once its task slot is complete.
// The dialogue delivery action (Bvs9Sf) is the other edge.
func (q *pandemonium) handleLedgerInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if q.ledgerActionID(event) != panLedgerObj3 || q.stage(p) != panStagePandemonium {
		return
	}
	q.rt.p81Later(p, 1, func() {
		if q.stage(p) != panStagePandemonium {
			return
		}
		// Still holding the crate: the deposit did not land.
		if p81Has(p, panCrateItem, 1) {
			return
		}
		q.quest.SetStage(p, panStageCargoDelivered)
		q.ensureOldGrog(p)
	})
}

// handleTutorialHelm/Sails: the tutorial voyage requires
// taking the helm, raising the sails, then sailing south.
// The deck locs are sailing-owned; named Helm/Sails clicks
// during the tracked scene carry the same edges.
func (q *pandemonium) handleTutorialHelm(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := q.stage(p)
	if stage != panStageSailing && stage != panStageSailAccepted {
		return false
	}
	scene := q.tutorial(p)
	if scene == nil {
		return false
	}
	name, option := "", p81OptionOf(event)
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	if name != "Helm" || (option != "" && option != "navigate") {
		return false
	}
	event.Handled = true
	req := map[string]any{"player": p, "boat": scene.boat, "accepted": true}
	q.rt.emitEvent("sailing:take-helm", req)
	if accepted, _ := req["accepted"].(bool); !accepted {
		return true
	}
	if scene.helmTaken {
		return true
	}
	scene.helmTaken = true
	p81SetFlag(p, panTutorialHelmAttr, true)
	if stage == panStageSailing {
		q.quest.SetStage(p, panStageSailAccepted)
	}
	q.crewSays(p, scene.anne, "Anne", panSouthLine)
	scene.southSaidAt = scene.ticks
	scene.southPending = true
	q.introHint(p, panHintHeading, nil)
	return true
}

func (q *pandemonium) handleTutorialSails(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stage(p) != panStageSailAccepted {
		return false
	}
	scene := q.tutorial(p)
	if scene == nil {
		return false
	}
	name, option := "", p81OptionOf(event)
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	if name != "Sails" || (option != "" && option != "set") {
		return false
	}
	event.Handled = true
	if !scene.helmTaken {
		p.SendMessage("You need to take the helm before raising the sails.")
		return true
	}
	q.rt.emitEvent("sailing:set-supplied-sails", map[string]any{
		"player": p, "boat": scene.boat, "mode": "full", "accepted": false,
	})
	return true
}

func (q *pandemonium) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if q.handleTutorialHelm(event) {
		return
	}
	if q.handleTutorialSails(event) {
		return
	}
	if event.ClickType != 1 {
		return
	}
	hookBase, _ := q.rt.gamevalID("loc", "sailing_intro_salvaging_hook")
	switch id := q.ledgerActionID(event); {
	case id == panHookObj || (hookBase != 0 && id == hookBase):
		q.deploySalvagingHook(event)
	case id == panCrateHammers:
		q.takeFromCrate(event, "the-shipyard-taking-from-the-crate-of-hammers")
	case id == panCrateSaws:
		q.takeFromCrate(event, "the-shipyard-taking-from-the-crate-of-saws")
	case id == panSchematicsObj:
		q.modifySchematics(event)
	case id == panLedgerObj3:
		q.handleLedgerInteraction(event)
	}
}

// installQuestObjects registers the ledger tables the
// world's maps lack at the two ports the quest uses.
func (q *pandemonium) installQuestObjects() {
	if q.objectsDone {
		return
	}
	q.objectsDone = true
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	if id, ok := q.rt.gamevalID("loc", "dock_loading_bay_ledger_table_port_sarim"); ok {
		manager.Register(game.NewGameObject(id, panSarimLedgerAt, 10, 0, nil), true)
	}
	if id, ok := q.rt.gamevalID("loc", "dock_loading_bay_ledger_table_pandemonium"); ok {
		manager.Register(game.NewGameObject(id, panPanLedgerAt, 10, 0, nil), true)
	}
}

// sendIntroVarbits re-sends the sibling varbits in varp
// 4959 (not stage-writable).
func (q *pandemonium) sendIntroVarbits(p *game.Player) {
	if q.stage(p) >= panStageArrived {
		fmpSendVarbit(p, panVarbitWreck, 1)
	}
	if p81Flag(p, panCargoGiftsAttr) || q.stage(p) >= panStageComplete {
		fmpSendVarbit(p, panVarbitKits, 1)
	}
}

func (q *pandemonium) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		q.sendIntroVarbits(p)
	}
}

// ---- session lifecycle ----

// Legacy stage ladders (see upstream migrateStage).
var panLegacyStages = map[int]int{
	1: 2, 2: 6, 3: 8, 4: 8, 5: 10, 6: 12, 7: 16, 8: 18,
	9: 20, 10: 22, 11: 26, 12: 30, 13: 32, 14: 38, 15: 44, 16: 46,
}
var panV2Stages = map[int]int{18: 20, 20: 22, 22: 24}

func (q *pandemonium) migrateStage(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	version := p81Attr(p, panStageVersionAttr)
	if version == panStageVersion {
		return
	}
	stage := q.stage(p)
	if version < 2 {
		if mapped, ok := panLegacyStages[stage]; ok {
			stage = mapped
		}
	}
	if version < 3 {
		if mapped, ok := panV2Stages[stage]; ok {
			stage = mapped
		}
	}
	if stage != q.stage(p) {
		q.quest.SetStage(p, stage)
	}
	p.SetAttribute(panStageVersionAttr, panStageVersion)
}

func (q *pandemonium) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.rt.refreshQuestList(p, false)
	q.installQuestObjects()
	q.ensureRibs(p)
	q.scheduleEnsureSteve(p)
	stage := q.stage(p)
	if stage >= panStageBoarded && stage <= panStageSalvageReady {
		if q.startTutorialShip(p, stage >= panStageArrived) &&
			stage == panStageBoarded {
			scene := q.tutorial(p)
			q.rt.p81Later(p, 2, func() { q.startBoardingDialogue(p, scene) })
		}
	}
	if stage >= panStageCargoDelivered && stage < panStageGrogDone {
		q.ensureOldGrog(p)
	}
	q.sendIntroVarbits(p)
}

func (q *pandemonium) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.endTutorialShip(p, "logout")
	q.removeTracked(p, q.shipJimByPlay)
	delete(q.shipyardByPlay, p)
	q.removeOldGrog(p)
	q.removeTracked(p, q.steveByPlayer)
	q.removeTracked(p, q.ribsByPlayer)
}

func (q *pandemonium) handleDeath(event *plugins.PlayerDeathEvent) {
	if event != nil && event.Player != nil {
		q.endTutorialShip(event.Player, "")
	}
}

// handleStageChanged carries the reset edge (upstream
// onReset; the Go runtime has no reset hook).
func (q *pandemonium) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Key != "pandemonium" || event.Stage != 0 {
		return
	}
	q.resetCargo(event.Player)
}

// ---- journal and rewards ----

func (q *pandemonium) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= panStageComplete:
		return []string{
			"<str>I returned to Steve and he introduced me to Old Grog, a</str>",
			"<str>privateer hunting Will and Anne. Old Grog agreed to let me</str>",
			"<str>join him once I get more experience out at sea.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= panStageJimDone:
		return []string{
			"<str>I sailed to Port Sarim and collected Jim's Cargo before</str>",
			"<str>delivering it to The Pandemonium. I should now check back in</str>",
			"with <col=800000>Steve</col> and see if he has an update on Will and Anne.",
		}
	case stage >= panStageCargoDelivered:
		return []string{
			"<str>I sailed to Port Sarim and collected Jim's Cargo before</str>",
			"<str>delivering it to The Pandemonium.</str>",
			"", "I should let <col=800000>Jim</col> know.",
		}
	case stage >= panStagePandemonium:
		return []string{
			"<str>For my first adventure on my new Raft, Junior Jim</str>",
			"<str>suggested I pick up some Cargo from Port Sarim for him.</str>",
			"<str>I sailed there and collected the Cargo.</str>",
			"", "I should now deliver it to the <col=800000>Port Master</col> on",
			"<col=800000>The Pandemonium</col>.",
		}
	case stage >= panStageLogGiven:
		return []string{
			"<str>Junior Jim traded the Cup I found for a Raft, helped me</str>",
			"<str>build a Cargo Hold on it and gave me a Captain's Log.</str>",
			"", "I should board my <col=800000>Raft</col> at The Pandemonium and sail",
			"to <col=800000>Port Sarim</col> to collect Jim's Cargo.",
		}
	case stage >= panStageHoldBuilt:
		return []string{
			"<str>Junior Jim traded the Cup I found for a Raft and helped me</str>",
			"<str>build a Cargo Hold on it.</str>",
			"", "I should speak to <col=800000>Jim</col> again about heading out to sea.",
		}
	case stage >= panStageCupGiven:
		return []string{
			"<str>I traded the Cup I found in exchange for a Raft.</str>",
			"", "I should gather a <col=800000>hammer</col> and a <col=800000>saw</col>,",
			"board my Raft and build a <col=800000>Cargo Hold</col>.",
		}
	case stage >= panStageSentToJim:
		return []string{
			"<str>Steve told me I'd need a Boat of my own and directed me to</str>",
			"<str>Junior Jim on the docks of The Pandemonium.</str>",
			"", "I should speak to <col=800000>Junior Jim</col>.",
		}
	case stage >= panStageRibsDone:
		return []string{
			"<str>At Steve's suggestion I spoke with Ribs, the previous owner</str>",
			"<str>of the Map. He believed the Medallion taken by Will and Anne</str>",
			"<str>to be cursed.</str>",
			"", "I should discuss this with <col=800000>Steve</col>.",
		}
	case stage >= panStageSentToRibs:
		return []string{
			"<str>I spoke to Steve Beanie, who told me Will and Anne stole a</str>",
			"<str>Map from The Pandemonium and it led them to the Medallion.</str>",
			"", "He suggested I discuss the Map with <col=800000>Ribs</col>.",
		}
	case stage >= panStageSalvaged:
		return []string{
			"<str>I manned the Salvaging Hook and collected a Cup and a</str>",
			"<str>Medallion. Will and Anne betrayed me and pushed me overboard,</str>",
			"<str>but I washed up on a nearby island.</str>",
			"", "I should discuss my situation with <col=800000>Steve Beanie</col>.",
		}
	case stage >= panStageArrived:
		return []string{
			"<str>I joined Will and Anne on their Boat and sailed them to a</str>",
			"<str>spot east of the Karamja Shipyard to gather some salvage.</str>",
			"", "I should man the <col=800000>Salvaging Hook</col> when ready.",
		}
	case stage >= panStageSailing:
		return []string{
			"<str>I joined Will and Anne on their Boat and they asked me to</str>",
			"<str>sail them to a spot east of the Karamja Shipyard to gather</str>",
			"<str>some salvage.</str>",
		}
	case stage >= panStageStarted:
		return []string{
			"<str>I spoke to Will and Anne on the Port Sarim docks. They</str>",
			"<str>offered me a job and asked me to join them on their Boat to</str>",
			"<str>discuss the details.</str>",
			"", "I should let them know when I'm ready to board the Boat.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Will</col> and",
		"<col=800000>Anne</col> on the docks of <col=800000>Port Sarim</col>.",
	}
}

func (q *pandemonium) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillSailing, panSailingXP)
	// registerQuest adds the first coupon; top the stack
	// up to 25 (overflow drops instead of being lost).
	giveReward(p, panCouponItem, panCoupons-1)
	// Jim stows the kits first (stage 44's dialogue); a
	// completion that never went through it still gets them.
	q.stowCargoHoldGifts(p)
	giveReward(p, panSpyglassItem, 1)
	fmpSendVarbit(p, panVarbitKits, 1)
}

func registerPandemonium(rt *runtime, api *plugins.Api) *pandemonium {
	q := &pandemonium{
		rt: rt, api: api,
		steveByPlayer:  map[*game.Player]*game.NPC{},
		ribsByPlayer:   map[*game.Player]*game.NPC{},
		grogByPlayer:   map[*game.Player]*game.NPC{},
		shipJimByPlay:  map[*game.Player]*game.NPC{},
		tutorialByPlay: map[*game.Player]*panTutorial{},
		shipyardByPlay: map[*game.Player]bool{},
	}
	api.PersistAttribute(panStageVersionAttr, 0)
	api.PersistAttribute(panCargoGiftsAttr, false)
	api.PersistAttribute(panTutorialHelmAttr, false)
	api.PersistAttribute(panTutorialSailAttr, false)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "pandemonium",
		Name:            panPage,
		VarpID:          panVarp,
		HasVarp:         true,
		VarbitID:        panVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(panStageStarted),
		CompletionValue: intPtr(panStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillSailing, Amount: panSailingXP, Label: "Sailing"},
		},
		RewardItemID:    intPtr(panCouponItem),
		RewardItemLabel: "25 x Sawmill coupon (wood plank)",
		OtherRewards: []string{
			"Access to the Sailing skill",
			"Access to The Pandemonium", "A raft",
		},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantReward,
	})

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnNpcInteraction("Will", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.willAnneTalkTo,
	})
	api.OnNpcInteraction("Anne", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.willAnneTalkTo,
	})
	api.OnNpcInteraction("Old Grog", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.grogTalkTo,
	})
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", q.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnCustomEvent("sailing:facility-cost", q.handleFacilityCost)
	api.OnCustomEvent("sailing:facility-built", q.handleFacilityBuilt)
	api.OnCustomEvent("sailing:shipyard-exited", q.handleShipyardExited)
	api.OnCustomEvent("sailing:shipyard-visit-ended", q.handleShipyardVisitEnded)
	api.OnCustomEvent("port-tasks:hold-warning", q.questCargoWarning)
	api.OnCustomEvent("sailing:gust", q.handleGust)
	api.OnCustomEvent("sailing:trimmed", q.handleTrimmed)
	api.OnCustomEvent("sailing:lull", q.handleLull)
	api.OnCustomEvent("sailing:sail-mode-changed", q.handleSailModeChanged)
	api.OnCustomEvent("sailing:boarded", q.handleBoarded)
	api.OnCustomEvent("sailing:left", q.handleLeft)
	api.OnCustomEvent("quest:stage-changed", q.handleStageChanged)
	api.OnPlayerLogin(q.migrateStage)
	api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		q.installQuestObjects()
	})
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	api.OnPlayerDeath(q.handleDeath)
	api.OnCustomEvent("player:bootstrap-complete", q.handleBootstrap)
	return q
}
