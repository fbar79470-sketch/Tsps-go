package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Biohazard (Biohazard.Quest.js, 1,515 lines, members).
// The words come from the "Biohazard" transcript page.
// Elena, Jerico, Omart, Kilron, King Lathas, the Chemist,
// Julie, Guidor, the three couriers, Nurse Sarah and the
// mourners are all indexed, so this plugin selects the
// variant by stage, answers the prose conditions and
// completes the quest through the transcript's own action
// on King Lathas. Elena is arbitrated with Plague City:
// until that quest is complete her conversation is Plague
// City's; Biohazard's start hook likewise requires it.
//
// Stages (varp 68): 1 started, 2 spoken to Jerico, 3 used
// bird feed, 4 released pigeons, 5 climbed the wall, 6
// poisoned the stew, 7 found the distillator, 10 given the
// distillator, 12 spoken to the chemist, 14 found Guidor's
// secret, 15 reported to Elena, 16 complete. 3 quest
// points, 1,250 Thieving XP, Combat Training Camp access
// and free passage through West Ardougne's gate (which
// also flips the Arceuus West Ardougne Teleport lock).
//
// Quest-local world edits: Jerico's and Sarah's cupboards,
// the watchtower distraction, the pigeon cage, the Mourner
// fence/cauldron, the HQ doors and crate, the Varrock
// bedroom door and guard search, the courier vial
// hand-offs and the Omart/Kilron wall crossings. Every
// object action plays the transcript's own scene; its
// message-box lines show as boxes (with the Wiki's item
// pictures) while its chat lines stay chat.

const (
	biohazardPage           = "Biohazard"
	biohazardVarp           = 68
	bioStageStarted         = 1
	bioStageJerico          = 2
	bioStageFeed            = 3
	bioStagePigeons         = 4
	bioStageClimbed         = 5
	bioStageStew            = 6
	bioStageDistillator     = 7
	bioStageGiven           = 10
	bioStageChemist         = 12
	bioStageSecret          = 14
	bioStageReported        = 15
	bioStageComplete        = 16
	biohazardStartHook      = "quest:biohazard:start"
	biohazardCompleteAction = "vxKtyO"
	varbitFreeClothes       = 9106
	varbitMetJulie          = 9105
	bioFreeGownAttr         = "biohazard:free-gown-given"
	bioMetJulieAttr         = "biohazard:met-julie"
	bioGivenVialsAttr       = "biohazard:given-vials"
	bioChancyRefundsAttr    = "biohazard:chancy-refunds"
	bioElenaCapacityMessage = "Elena tries to give you some items but you don't have enough room for them."
	bioGasMaskMessage       = "You should leave your gas mask on while you're in West Ardougne."
	bioCampLockedMessage    = "The gates are locked."
	jericoCupboardShutID    = 2056
	jericoCupboardOpenID    = 2057
	sarahCupboardShutID     = 2062
	sarahCupboardOpenID     = 2063
	watchtowerObjectID      = 37328
	cauldronObjectID        = 37327
	mournerFenceObjectID    = 2068
	mournerHQDoorID         = 2036
	hqTrapdoorObjectID      = 8783
	mournerCrateObjectID    = 2064
	bedroomDoorShutID       = 2032
	bedroomDoorOpenID       = 2033
	ropeLadderObjectID      = 2065
	ladderWallObjectID      = 2066
	pigeonLaunchSpotanim    = 72
	pigeonBoxTicks          = 5
	ladderBoxTicks          = 3
	climbLadderAnim         = 828
	squeezeAnim             = 1237
	squeezeCycles           = 76
	squeezeTicks            = 3
	openCupboardAnim        = 536
	closeCupboardAnim       = 535
	nurseCupboardCloseSound = 60
	southEastVarrockGateX   = 3264
	distillatorItemID       = 420
	birdFeedItemID          = 422
	pigeonCageItemID        = 424
	pigeonCageEmptyItemID   = 425
	rottenAppleItemID       = 1984
	priestGownTopItemID     = 426
	priestGownBottomItemID  = 428
	mournerKeyItemID        = 423
	medicalGownItemID       = 430
	plagueSampleItemID      = 418
	touchPaperItemID        = 419
	etheneaItemID           = 415
	liquidHoneyItemID       = 416
	sulphuricBrolineItemID  = 417
	mournerTopItemID        = 6065
	mournerTrousersItemID   = 6067
	mournerGlovesItemID     = 6068
	mournerBootsItemID      = 6069
	mournerCloakItemID      = 6070
	jericoNPCID             = 1145
	chemistNPCID            = 1146
	julieNPCID              = 1109
	guidorNPCID             = 1110
	nurseSarahNPCID         = 1152
	asyffNPCID              = 2887
	guardNPCID              = 1147
	sickestMournerNPCID     = 9008
	hqDoorMournerNPCID      = 9004
)

var (
	bioElenaNPCIDs = map[int]bool{
		1102: true, 4257: true, 8791: true, 8792: true, 8793: true,
		8794: true, 8795: true, 8797: true, 8798: true, 8838: true,
		9148: true,
	}
	omartNPCIDs       = map[int]bool{8804: true, 8836: true, 8840: true, 9002: true}
	kilronNPCIDs      = map[int]bool{8805: true, 8837: true, 9001: true}
	kingLathasNPCIDs  = map[int]bool{8046: true, 8842: true, 9005: true, 11022: true}
	mournerNPCIDs     = map[int]bool{8999: true, 9000: true, 9003: true, 9004: true, 9007: true, 9009: true, 9010: true}
	ardougneWallDoors = map[int]bool{8738: true, 8739: true, 8740: true, 8741: true}
	mournerCageGates  = map[int]bool{2058: true, 2060: true}
	campGuardNPCIDs   = map[int]bool{1111: true, 1112: true, 1113: true}
	campGateIDs       = map[int]bool{2039: true, 2041: true}
	campGateTiles     = map[string]bool{"2517,3356": true, "2518,3356": true}
	varrockGateIDs    = map[int]bool{2050: true, 2051: true}
	bioKeyConditionID = map[string]bool{"21-b0A": true, "3MJwAD": true}
	sickestAttackIDs  = map[string]bool{"DQWtoR": true, "MoUbVk": true, "PmbGHX": true}
	guardVialMessages = map[string]int{
		"FXDpRm": etheneaItemID,
		"vIH9dQ": liquidHoneyItemID,
		"A8JLmw": sulphuricBrolineItemID,
	}
)

var (
	bioWestLanding = game.Location{X: 2556, Y: 3267, Z: 0}
	bioEastLanding = game.Location{X: 2559, Y: 3267, Z: 0}
	bioHQBackDoor  = game.Location{X: 2551, Y: 3328, Z: 0}
	bioHQTrapdoor  = game.Location{X: 2542, Y: 3327, Z: 0}
	ladderTiles    = [][3]int{{2558, 3267, 1}, {2557, 3267, 3}}
)

type bioCourier struct {
	role   string
	vial   int
	suffix string
}

var rimmingtonCouriers = map[int]bioCourier{
	1103: {"da-vinci", etheneaItemID, "ethenea"},
	1105: {"chancy", liquidHoneyItemID, "honey"},
	1107: {"hops", sulphuricBrolineItemID, "broline"},
}

var varrockCouriers = map[int]bioCourier{
	1104: {"da-vinci", etheneaItemID, "ethenea"},
	1106: {"chancy", liquidHoneyItemID, "honey"},
	1108: {"hops", sulphuricBrolineItemID, "broline"},
}

var mournerOutfit = []struct {
	slot, itemID int
}{
	{game.HeadSlot, gasMaskItemID},
	{game.BodySlot, mournerTopItemID},
	{game.LegSlot, mournerTrousersItemID},
	{game.HandsSlot, mournerGlovesItemID},
	{game.FeetSlot, mournerBootsItemID},
	{game.CapeSlot, mournerCloakItemID},
}

// Message steps sent as chat; every other Biohazard message
// step is a message box.
var bioChatMessageIDs = map[string]bool{
	"ObjHDu": true, "GvIvgu": true, "pJP40N": true,
	"Nidx7g": true, "qBP3ae": true, "m1Ysdw": true,
}

var bioBoxItems = map[string][]int{
	"4g3EY1": {spadeItemID},
	"tahENM": {birdFeedItemID},
	"MfnHaX": {birdFeedItemID},
	"s19b5i": {medicalGownItemID},
	"sjfA7d": {medicalGownItemID},
	"MDhZ7U": {mournerKeyItemID},
	"I3WJuP": {distillatorItemID},
	"A6Q5pT": {distillatorItemID},
	"Vpxjql": {plagueSampleItemID, sulphuricBrolineItemID},
	"EYYSjv": {plagueSampleItemID, sulphuricBrolineItemID},
	"iL_fQb": {plagueSampleItemID, sulphuricBrolineItemID},
	"CQkuOd": {touchPaperItemID},
	"9S8xcG": {touchPaperItemID},
	"K6WP1U": {priestGownTopItemID},
}

var bioHeldBoxes = func() map[string]game.NpcDialogueBox {
	out := map[string]game.NpcDialogueBox{
		"NoNFvc": {Statement: true, HoldTicks: pigeonBoxTicks},
	}
	for _, id := range []string{"9oMhpG", "vosgpt", "ROff35", "Op62O1", "FlwWvG", "jQrUuy"} {
		out[id] = game.NpcDialogueBox{
			Statement: true, HoldTicks: ladderBoxTicks, Advance: true,
		}
	}
	return out
}()

var (
	ladderThrows = map[string]bool{
		"9oMhpG": true, "ROff35": true, "FlwWvG": false,
	}
	ladderClimbs = map[string]bool{
		"vosgpt": true, "Op62O1": true, "jQrUuy": false,
	}
	ladderDrops = map[string]bool{
		"v1MvBF": true, "3Xl8ZM": true, "PIRzeQ": true,
	}
	vialOfPattern = regexp.MustCompile(`(?i)the vial of`)
	giveVialPat   = regexp.MustCompile(`(?i)you give him the vial of`)
	getVialPat    = regexp.MustCompile(`(?i)he gives you the vial of`)
)

type bioPendingDoor struct {
	object  plugins.GameObject
	kind    string
	variant string
}

type bioLadderScene struct {
	shown bool
	ended bool
}

type biohazard struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	pendingDoors    map[*game.Player]*bioPendingDoor
	passingDoors    map[*game.Player]bool
	ladderScenes    map[*game.Player]*bioLadderScene
	ladderCrossings int
	squeezing       map[*game.Player]bool
}

func bioHasAllVials(p *game.Player) bool {
	return p81Has(p, etheneaItemID, 1) && p81Has(p, liquidHoneyItemID, 1) &&
		p81Has(p, sulphuricBrolineItemID, 1)
}

func bioHasAllItems(p *game.Player) bool {
	return bioHasAllVials(p) && p81Has(p, touchPaperItemID, 1) &&
		p81Has(p, plagueSampleItemID, 1)
}

func bioWearingMournerOutfit(p *game.Player) bool {
	for _, piece := range mournerOutfit {
		if wornItemID(p, piece.slot) != piece.itemID {
			return false
		}
	}
	return true
}

func bioWearingMedicalGown(p *game.Player) bool {
	return wornItemID(p, game.BodySlot) == medicalGownItemID
}

func bioWearingPriestGown(p *game.Player) bool {
	return wornItemID(p, game.BodySlot) == priestGownTopItemID &&
		wornItemID(p, game.LegSlot) == priestGownBottomItemID
}

func (b *biohazard) plagueCityComplete(p *game.Player) bool {
	return questCompleteVia(b.api, p, "plague_city")
}

func (b *biohazard) givenVials(p *game.Player) map[string]int {
	out := map[string]int{}
	raw, _ := p.GetAttribute(bioGivenVialsAttr).(string)
	for _, part := range strings.Split(raw, ",") {
		role, value, found := strings.Cut(part, ":")
		if !found || role == "" {
			continue
		}
		vial := 0
		for _, r := range value {
			if r < '0' || r > '9' {
				vial = 0
				break
			}
			vial = vial*10 + int(r-'0')
		}
		if vial > 0 {
			out[role] = vial
		}
	}
	return out
}

func (b *biohazard) saveGivenVials(p *game.Player, given map[string]int) {
	parts := make([]string, 0, len(given))
	for _, courier := range []bioCourier{
		rimmingtonCouriers[1103], rimmingtonCouriers[1105], rimmingtonCouriers[1107],
	} {
		if vial, ok := given[courier.role]; ok {
			parts = append(parts, courier.role+":"+itoa(vial))
		}
	}
	p.SetAttribute(bioGivenVialsAttr, strings.Join(parts, ","))
}

func (b *biohazard) courierHeldVials(p *game.Player) map[int]bool {
	held := map[int]bool{}
	for role, vial := range b.givenVials(p) {
		for _, courier := range rimmingtonCouriers {
			if courier.role == role && courier.vial == vial {
				held[vial] = true
			}
		}
	}
	return held
}

func (b *biohazard) hasElenaLoan(p *game.Player) bool {
	courierVials := b.courierHeldVials(p)
	if !p81Has(p, plagueSampleItemID, 1) {
		return false
	}
	for _, vial := range []int{etheneaItemID, liquidHoneyItemID, sulphuricBrolineItemID} {
		if !p81Has(p, vial, 1) && !courierVials[vial] {
			return false
		}
	}
	return true
}

func (b *biohazard) elenaMissingItems(p *game.Player) []int {
	courierVials := b.courierHeldVials(p)
	var missing []int
	for _, itemID := range []int{
		plagueSampleItemID, etheneaItemID, liquidHoneyItemID, sulphuricBrolineItemID,
	} {
		if !p81Has(p, itemID, 1) && !courierVials[itemID] {
			missing = append(missing, itemID)
		}
	}
	return missing
}

func bioGiveMissingItems(p *game.Player, itemIDs []int, fullMessage string) bool {
	var missing []int
	for _, itemID := range itemIDs {
		if !p81Has(p, itemID, 1) {
			missing = append(missing, itemID)
		}
	}
	if len(missing) == 0 {
		return true
	}
	if p81FreeSlots(p) < len(missing) {
		if fullMessage != "" {
			p.SendMessage(fullMessage)
		}
		return false
	}
	for _, itemID := range missing {
		p81Give(p, itemID, 1)
	}
	return true
}

func (b *biohazard) givePriestGown(p *game.Player) bool {
	if p81Attr(p, bioFreeGownAttr) == 1 {
		return false
	}
	var missing []int
	for _, itemID := range []int{priestGownTopItemID, priestGownBottomItemID} {
		if !p81Has(p, itemID, 1) {
			missing = append(missing, itemID)
		}
	}
	if p81FreeSlots(p) < len(missing) {
		return false
	}
	for _, itemID := range missing {
		p81Give(p, itemID, 1)
	}
	p.SetAttribute(bioFreeGownAttr, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbitFreeClothes, 1)
	}
	return true
}

func (b *biohazard) refundedTransactions(p *game.Player) map[string]bool {
	out := map[string]bool{}
	raw, _ := p.GetAttribute(bioChancyRefundsAttr).(string)
	for _, part := range strings.Split(raw, ",") {
		if part != "" {
			out[part] = true
		}
	}
	return out
}

func (b *biohazard) saveRefundedTransactions(p *game.Player, refunds map[string]bool) {
	parts := make([]string, 0, len(refunds))
	for part := range refunds {
		parts = append(parts, part)
	}
	// Stable order is not load-bearing; sort for saves.
	for i := 1; i < len(parts); i++ {
		for j := i; j > 0 && parts[j] < parts[j-1]; j-- {
			parts[j], parts[j-1] = parts[j-1], parts[j]
		}
	}
	p.SetAttribute(bioChancyRefundsAttr, strings.Join(parts, ","))
}

func (b *biohazard) clearResolvedFailedReservations(p *game.Player) {
	given := b.givenVials(p)
	refunds := b.refundedTransactions(p)
	changed := false
	for role, vial := range given {
		for _, courier := range rimmingtonCouriers {
			if courier.role == role && vial != courier.vial &&
				p81Has(p, courier.vial, 1) {
				delete(given, role)
				delete(refunds, role+":"+itoa(vial))
				changed = true
			}
		}
	}
	if changed {
		b.saveGivenVials(p, given)
		b.saveRefundedTransactions(p, refunds)
	}
}

func bioGiveCoins(p *game.Player, amount int) bool {
	inv := p.Inventory()
	if inv == nil || inv.GetAddableAmount(game.NewItem(coinsItemID, amount)) < amount {
		p.SendMessage("You need a free inventory space to take the coins.")
		return false
	}
	inv.Adds(coinsItemID, amount)
	return true
}

func bioVialFromText(text string) int {
	value := strings.ToLower(text)
	switch {
	case strings.Contains(value, "ethenea"):
		return etheneaItemID
	case strings.Contains(value, "liquid honey"):
		return liquidHoneyItemID
	case strings.Contains(value, "sulphuric broline"):
		return sulphuricBrolineItemID
	}
	return 0
}

func replaceObjectFace(api *plugins.Api, object plugins.GameObject, newID, face int) {
	if api == nil || object == nil {
		return
	}
	manager := api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(newID, object.Location(),
		object.Type(), face, nil), true)
}

func (b *biohazard) messageBox(stepID, text string) *game.NpcDialogueBox {
	if bioChatMessageIDs[stepID] {
		return nil
	}
	if items, ok := bioBoxItems[stepID]; ok {
		return &game.NpcDialogueBox{Items: items}
	}
	if vialOfPattern.MatchString(text) {
		if vial := bioVialFromText(text); vial != 0 {
			return &game.NpcDialogueBox{Items: []int{vial}}
		}
	}
	if held, ok := bioHeldBoxes[stepID]; ok {
		box := held
		return &box
	}
	return &game.NpcDialogueBox{Statement: true}
}

func (b *biohazard) later(p *game.Player, ticks int, fn func()) {
	scheduleLater(b.rt, ticks, fn)
}

// ---- rope ladder ----

func (b *biohazard) showRopeLadder(shown bool) {
	from, to := ladderWallObjectID, ropeLadderObjectID
	if !shown {
		from, to = ropeLadderObjectID, ladderWallObjectID
	}
	if b.api == nil {
		return
	}
	manager := b.api.GetObjectManager()
	if manager == nil {
		return
	}
	for _, tile := range ladderTiles {
		loc := game.Location{X: tile[0], Y: tile[1], Z: 0}
		current := manager.Get(from, loc)
		if current == nil {
			continue
		}
		manager.Deregister(current, true)
		manager.Register(game.NewGameObject(to, loc, 10, tile[2], nil), true)
	}
}

func (b *biohazard) endLadderScene(p *game.Player) {
	scene := b.ladderScenes[p]
	if scene == nil || scene.ended {
		return
	}
	scene.ended = true
	delete(b.ladderScenes, p)
	if scene.shown {
		b.ladderCrossings--
		if b.ladderCrossings == 0 {
			b.showRopeLadder(false)
		}
	}
}

func (b *biohazard) throwRopeLadder(p *game.Player, westbound bool) {
	b.endLadderScene(p)
	scene := &bioLadderScene{}
	if b.ladderScenes == nil {
		b.ladderScenes = map[*game.Player]*bioLadderScene{}
	}
	b.ladderScenes[p] = scene
	b.later(p, 1, func() {
		if scene.ended {
			return
		}
		scene.shown = true
		if b.ladderCrossings == 0 {
			b.showRopeLadder(true)
		}
		b.ladderCrossings++
	})
	tile := ladderTiles[1]
	if westbound {
		tile = ladderTiles[0]
	}
	b.later(p, 2, func() {
		loc := game.Location{X: tile[0], Y: tile[1], Z: 0}
		p.SetPositionToFace(&loc)
	})
	b.later(p, ladderBoxTicks*2, func() {
		if b.ladderScenes[p] == scene {
			b.endLadderScene(p)
		}
	})
}

func (b *biohazard) climbRopeLadder(p *game.Player, westbound bool) {
	p.PerformAnimation(climbLadderAnim, 0)
	b.later(p, 1, func() {
		if westbound && b.quest.GetStage(p) == bioStagePigeons {
			b.quest.SetStage(p, bioStageClimbed)
		}
		if westbound {
			p81Move(p, bioWestLanding)
		} else {
			p81Move(p, bioEastLanding)
		}
	})
}

func (b *biohazard) dropDownFromLadder(p *game.Player, npc *game.NPC) {
	b.endLadderScene(p)
	if npc != nil {
		at := npc.Location()
		loc := game.Location{X: at.X, Y: at.Y + 1, Z: at.Z}
		npc.SetPositionToFace(&loc)
	}
}

func (b *biohazard) launchPigeons(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	from := p.Location()
	flights := []struct {
		x, y, start, end, endHeight int
	}{
		{2560, 3304, 5, 126, 500},
		{2561, 3305, 15, 146, 480},
		{2559, 3303, 25, 106, 520},
	}
	for _, flight := range flights {
		to := game.Location{X: flight.x, Y: flight.y, Z: from.Z}
		sender.SendProjectile(from, to, flight.start, flight.end,
			pigeonLaunchSpotanim, 16, float64(flight.endHeight)/4,
			-1, 0, 20, 10, -1)
	}
}

func bioInWestArdougne(p *game.Player) bool {
	at := p.Location()
	return at.Z == 0 && at.X >= 2460 && at.X <= 2556 &&
		at.Y >= 3264 && at.Y <= 3337
}

func bioInMournerHQ(p *game.Player) bool {
	at := p.Location()
	return at.Z <= 1 && at.X >= 2542 && at.X <= 2557 &&
		at.Y >= 3321 && at.Y <= 3327
}

func bioInMournerYard(loc game.Location) bool {
	return loc.X >= 2542 && loc.X <= 2555 && loc.Y >= 3328 && loc.Y <= 3333
}

func bioNearWatchtower(p *game.Player) bool {
	at := p.Location()
	return at.Z == 0 && maxInt(absInt(at.X-2562), absInt(at.Y-3301)) <= 5
}

// ---- journal / reward ----

func biohazardJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= bioStageComplete:
		return []string{"<str>I uncovered the Ardougne plague hoax.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= bioStageReported:
		return []string{"Elena told me to report the conspiracy to <col=800000>King Lathas</col>."}
	case stage >= bioStageSecret:
		return []string{"Guidor proved there is no plague.", "I should tell <col=800000>Elena</col> immediately."}
	case stage >= bioStageChemist:
		return []string{
			"The three couriers can smuggle Elena's reagents to Varrock.",
			"I must collect them at the <col=800000>Dancing Donkey Inn</col> and see Guidor.",
		}
	case stage >= bioStageGiven:
		return []string{"Take Elena's plague sample to the <col=800000>Chemist</col> in Rimmington."}
	case stage >= bioStageDistillator:
		return []string{"I found Elena's distillator and should return it to her."}
	case stage >= bioStageStew:
		return []string{
			"The mourners are ill. I need a <col=800000>medical gown</col>",
			"and must search their upstairs crates for the distillator.",
		}
	case stage >= bioStageClimbed:
		return []string{"I crossed into West Ardougne.", "A rotten apple might spoil the mourners' stew."}
	case stage >= bioStagePigeons:
		return []string{"The watchtower guards are distracted. Speak to <col=800000>Omart</col> now."}
	case stage >= bioStageFeed:
		return []string{"Release Jerico's <col=800000>pigeons</col> beside the watchtower."}
	case stage >= bioStageJerico:
		return []string{"Use <col=800000>bird feed</col> and pigeons to distract the watchtower."}
	case stage >= bioStageStarted:
		return []string{"Speak to <col=800000>Jerico</col> near the East Ardougne chapel."}
	default:
		return []string{"I can start this quest by talking to <col=800000>Elena</col> in her house in <col=800000>East Ardougne</col>."}
	}
}

func biohazardReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillThieving, 1250)
	}
	if keys := p.Inventory().GetAmount(mournerKeyItemID); keys > 0 {
		p.Inventory().DeleteNumber(mournerKeyItemID, keys)
	}
}

// ---- dialogue variants ----

func (b *biohazard) elenaVariant(stage int, p *game.Player) string {
	switch {
	case stage >= bioStageComplete:
		return "return-to-ardougne-talking-to-elena-after-finishing-the-quest"
	case stage == bioStageReported:
		return "return-to-ardougne-talking-to-elena-after-talking-to-guidor-talking-to-elena-again-before-talking-to-the-king"
	case stage == bioStageSecret:
		b.quest.SetStage(p, bioStageReported)
		return "return-to-ardougne-talking-to-elena-after-talking-to-guidor"
	case stage >= bioStageGiven:
		return "delivering-the-samples-talking-to-elena-again-before-visiting-the-chemist"
	case stage >= bioStageDistillator:
		if p81Has(p, distillatorItemID, 1) {
			return "delivering-the-samples-talking-to-elena-with-the-distillator"
		}
		return "infiltrating-the-mourner-hq-talking-to-elena-without-the-distillator"
	case stage >= bioStageStarted && stage < bioStageClimbed:
		return "getting-started-talking-to-elena-again"
	case stage >= bioStageStarted:
		return "infiltrating-the-mourner-hq-talking-to-elena-without-the-distillator"
	default:
		return "getting-started-talking-to-elena"
	}
}

func bioJericoVariant(stage int) string {
	switch {
	case stage >= bioStageClimbed:
		return "infiltrating-the-mourner-hq-talking-to-jerico-after-entering-west-ardougne"
	case stage >= bioStagePigeons:
		return "getting-started-talking-to-jerico-after-freeing-the-birds"
	case stage >= bioStageFeed:
		return "getting-started-talking-to-jerico-after-talking-to-omart"
	case stage >= bioStageJerico:
		return "getting-started-talking-to-jerico-again"
	default:
		return "getting-started-talking-to-jerico"
	}
}

func bioOmartVariant(stage int) string {
	switch {
	case stage >= bioStageGiven:
		return "delivering-the-samples-talking-to-omart-after-returning-the-distillator"
	case stage >= bioStageClimbed:
		return "getting-started-talking-to-omart-after-entering-west-ardougne"
	case stage >= bioStagePigeons:
		return "getting-started-talking-to-omart-after-freeing-the-birds"
	case stage >= bioStageFeed:
		return "getting-started-talking-to-omart-talking-to-omart-again"
	default:
		return "getting-started-talking-to-omart"
	}
}

func (b *biohazard) rimmingtonCourierVariant(stage int, p *game.Player, courier bioCourier) string {
	base := "visiting-the-chemist-house-in-rimmington-talking-to-" + courier.role + "-in-rimmington"
	if _, ok := b.givenVials(p)[courier.role]; ok {
		return base + "-after-giving-him-a-vial"
	}
	if stage >= bioStageChemist {
		return base + "-after-talking-to-the-chemist"
	}
	return base + "-before-talking-to-the-chemist"
}

func (b *biohazard) varrockCourierVariant(stage int, p *game.Player, courier bioCourier) string {
	base := "visiting-south-east-varrock-talking-to-" + courier.role + "-in-varrock"
	if stage < bioStageChemist {
		return base + "-before-talking-to-the-chemist"
	}
	vial, ok := b.givenVials(p)[courier.role]
	if !ok {
		return base + "-before-talking-to-the-chemist"
	}
	if vial == courier.vial {
		return base + "-after-giving-him-" + courier.suffix
	}
	return base + "-after-giving-him-the-wrong-vial"
}

func (b *biohazard) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	delete(b.pendingDoors, p)
	stage := b.quest.GetStage(p)
	variant := ""
	page := biohazardPage
	switch {
	case bioElenaNPCIDs[npcID]:
		if stage < bioStageStarted && !b.plagueCityComplete(p) {
			return nil
		}
		variant = b.elenaVariant(stage, p)
	case npcID == jericoNPCID:
		if stage == bioStageStarted {
			b.quest.SetStage(p, bioStageJerico)
		}
		variant = bioJericoVariant(stage)
	case omartNPCIDs[npcID]:
		variant = bioOmartVariant(stage)
	case kilronNPCIDs[npcID]:
		if stage < bioStageClimbed {
			return nil
		}
		variant = "infiltrating-the-mourner-hq-talking-to-kilron"
	case kingLathasNPCIDs[npcID]:
		if stage >= bioStageComplete {
			return nil
		}
		if stage >= bioStageReported {
			variant = "return-to-ardougne-talking-to-king-lathas-after-talking-to-elena-about-the-plague"
		}
	case npcID == chemistNPCID:
		if p81Attr(p, "quest.regicide.stage") >= 1 {
			return nil
		}
		if stage < bioStageGiven {
			return nil
		}
		if stage == bioStageGiven {
			b.quest.SetStage(p, bioStageChemist)
			variant = "visiting-the-chemist-house-in-rimmington-talking-to-chemist"
		} else {
			variant = "visiting-the-chemist-house-in-rimmington-talking-to-the-chemist-again"
		}
	case npcID == julieNPCID:
		switch {
		case stage >= bioStageComplete:
			variant = "return-to-ardougne-talking-to-julie-after-finishing-the-quest"
		case stage >= bioStageSecret:
			variant = "visiting-south-east-varrock-talking-to-julie-after-talking-to-guido"
		case stage >= bioStageChemist:
			if bioWearingPriestGown(p) {
				variant = "visiting-south-east-varrock-talking-to-julie-while-wearing-priest-gown-top-and-bottom"
			} else {
				variant = "visiting-south-east-varrock-talking-to-julie-after-talking-to-the-chemist"
			}
		default:
			variant = "visiting-south-east-varrock-talking-to-julie-before-talking-to-the-chemist"
		}
	case npcID == guidorNPCID:
		switch {
		case stage >= bioStageComplete:
			variant = "return-to-ardougne-talking-to-guidor-after-finishing-the-quest"
		case stage >= bioStageSecret:
			variant = "visiting-south-east-varrock-talking-to-guidor-again"
		case stage < bioStageChemist || !bioWearingPriestGown(p):
			return nil
		default:
			variant = "visiting-south-east-varrock-talking-to-guidor"
		}
	case npcID == asyffNPCID:
		if stage < bioStageChemist || stage >= bioStageSecret {
			return nil
		}
		if eagles := questStageVia(b.api, p, "eagles_peak"); eagles == 4 || eagles == 5 {
			return nil
		}
		if p81Attr(p, bioFreeGownAttr) == 1 {
			return nil
		}
		variant = "visiting-south-east-varrock-talking-to-asyff"
	case npcID == nurseSarahNPCID:
		if stage < bioStageClimbed {
			return nil
		}
		variant = "infiltrating-the-mourner-hq-talking-to-nurse-sarah"
	case rimmingtonCouriers[npcID].role != "":
		variant = b.rimmingtonCourierVariant(stage, p, rimmingtonCouriers[npcID])
	case varrockCouriers[npcID].role != "":
		variant = b.varrockCourierVariant(stage, p, varrockCouriers[npcID])
	case npcID == sickestMournerNPCID:
		if stage < bioStageStew {
			return nil
		}
		if p81Has(p, mournerKeyItemID, 1) || stage >= bioStageDistillator {
			variant = "infiltrating-the-mourner-hq-talking-to-sickest-mourner-upstairs-talking-to-sickest-mourner-again-while-holding-the-key"
		} else {
			variant = "infiltrating-the-mourner-hq-talking-to-sickest-mourner-upstairs"
		}
	case mournerNPCIDs[npcID]:
		if stage < bioStageClimbed {
			return nil
		}
		switch {
		case stage >= bioStageStew && bioInMournerHQ(p):
			if stage >= bioStageDistillator || p81Has(p, distillatorItemID, 1) {
				variant = "infiltrating-the-mourner-hq-talking-to-mourner-inside-mourner-headquarters-after-getting-distillator"
			} else {
				variant = "infiltrating-the-mourner-hq-talking-to-mourner-inside-mourner-headquarters"
			}
		case stage == bioStageStew && bioWearingMedicalGown(p):
			variant = "infiltrating-the-mourner-hq-talking-to-mourner-outside-mourner-headquarters-while-wearing-gown"
		case stage == bioStageStew:
			variant = "infiltrating-the-mourner-hq-talking-to-mourner-outside-mourner-headquarters-after-poisoning-the-stew"
		default:
			variant = "infiltrating-the-mourner-hq-talking-to-mourner-outside-mourner-headquarters"
		}
	case campGuardNPCIDs[npcID]:
		if b.quest.IsComplete(p) {
			return nil
		}
		page = "Combat Training Camp guard"
		variant = "standard-dialogue-attempting-to-enter-the-camp-before-biohazard"
	}
	if variant == "" {
		return nil
	}
	return p81Variant(page, variant)
}

func (b *biohazard) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if !conditionPagesHas(event.Pages, biohazardPage) {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	stage := b.quest.GetStage(p)
	switch {
	case strings.Contains(value, "no inventory space"):
		if event.StepID == "uk2LGd" {
			return p81Answer(p81FreeSlots(p) < len(b.elenaMissingItems(p)))
		}
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	case strings.Contains(value, "already has bird feed"):
		return p81Answer(p81Has(p, birdFeedItemID, 1))
	case strings.Contains(value, "in the wrong place or has not thrown the bird feed"):
		return p81Answer(stage != bioStageFeed || !bioNearWatchtower(p))
	case strings.Contains(value, "has thrown the bird feed and is near the watchtower fence"):
		return p81Answer(stage == bioStageFeed && bioNearWatchtower(p))
	case strings.Contains(value, "is not near the watchtower fence"):
		return p81Answer(!bioNearWatchtower(p))
	case strings.Contains(value, "is near the fence"):
		return p81Answer(bioNearWatchtower(p))
	case strings.Contains(value, "is not wearing a gas mask"):
		return p81Answer(!plagueWearingGasMask(p))
	case strings.Contains(value, "not yet poisoned the stew or already has a medical gown"):
		return p81Answer(stage < bioStageStew || p81Has(p, medicalGownItemID, 1))
	case strings.Contains(value, "has the key"), strings.Contains(value, "does not have the key"):
		if !bioKeyConditionID[event.StepID] {
			return nil
		}
		hasKey := p81Has(p, mournerKeyItemID, 1)
		if strings.Contains(value, "does not have") {
			return p81Answer(!hasKey)
		}
		return p81Answer(hasKey)
	case strings.Contains(value, "already has the distillator"):
		return p81Answer(p81Has(p, distillatorItemID, 1))
	case strings.Contains(value, "has all the items"):
		return p81Answer(b.hasElenaLoan(p))
	case strings.Contains(value, "missing items"):
		return p81Answer(!b.hasElenaLoan(p))
	case strings.Contains(value, "still has the touch paper"):
		return p81Answer(p81Has(p, touchPaperItemID, 1))
	case strings.Contains(value, "does not have the touch paper"):
		return p81Answer(!p81Has(p, touchPaperItemID, 1))
	case strings.Contains(value, "does not have ethenea"):
		return p81Answer(!p81Has(p, etheneaItemID, 1))
	case strings.Contains(value, "has ethenea"):
		return p81Answer(p81Has(p, etheneaItemID, 1))
	case strings.Contains(value, "does not have liquid honey"):
		return p81Answer(!p81Has(p, liquidHoneyItemID, 1))
	case strings.Contains(value, "has liquid honey"):
		return p81Answer(p81Has(p, liquidHoneyItemID, 1))
	case strings.Contains(value, "does not have sulphuric broline"):
		return p81Answer(!p81Has(p, sulphuricBrolineItemID, 1))
	case strings.Contains(value, "has sulphuric broline"):
		return p81Answer(p81Has(p, sulphuricBrolineItemID, 1))
	case strings.Contains(value, "does not have all three vials"):
		return p81Answer(!bioHasAllVials(p))
	case strings.Contains(value, "does not have touch paper"):
		return p81Answer(!p81Has(p, touchPaperItemID, 1))
	case strings.Contains(value, "does not have the plague sample"):
		return p81Answer(!p81Has(p, plagueSampleItemID, 1))
	}
	return nil
}

func (b *biohazard) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !bioElenaNPCIDs[event.NPCID] || event.Hook != biohazardStartHook {
		return
	}
	if !b.plagueCityComplete(event.Player) {
		return
	}
	if b.quest.GetStage(event.Player) < bioStageStarted {
		b.quest.SetStage(event.Player, bioStageStarted)
	}
}

func (b *biohazard) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !dialoguePagesHas(event.Pages, biohazardPage, "") {
		return
	}
	p, text := event.Player, event.Text
	if text == "Mmm, bird feed! Now what could I do with that?" {
		if !p81Has(p, birdFeedItemID, 1) && p81FreeSlots(p) > 0 {
			p81Give(p, birdFeedItemID, 1)
		}
		return
	}
	if text == "Thank you, but I just want him to see a priest." {
		p.SetAttribute(bioMetJulieAttr, 1)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(varbitMetJulie, 1)
		}
		return
	}
	if text == "You may now pass." ||
		text == "You heard right. Head on in and see what you can do." {
		pending := b.pendingDoors[p]
		if pending != nil && pending.kind == "line" &&
			dialoguePagesHas(event.Pages, biohazardPage, pending.variant) {
			event.After = func() { b.openPendingDoor(p) }
		}
		return
	}
	b.handleGuidorLine(event)
}

func (b *biohazard) handleGuidorLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	if event.NPCID != guidorNPCID {
		return
	}
	stage := b.quest.GetStage(p)
	if stage < bioStageChemist || stage >= bioStageSecret {
		return
	}
	if !bioWearingPriestGown(p) || !bioHasAllItems(p) {
		return
	}
	value := strings.ToLower(event.Text)
	if strings.Contains(value, "this result can only mean one thing") &&
		strings.Contains(value, "there is no plague") {
		for _, itemID := range []int{
			plagueSampleItemID, etheneaItemID, liquidHoneyItemID,
			sulphuricBrolineItemID, touchPaperItemID,
		} {
			p81Delete(p, itemID, 1)
		}
		b.quest.SetStage(p, bioStageSecret)
	}
}

func (b *biohazard) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	message := event.Kind == "message" &&
		dialoguePagesHas(event.Pages, biohazardPage, "")
	if !(message && b.handleMessageStep(event)) {
		b.handleQuestAction(event)
	}
	if !message || event.End || event.Handled {
		return
	}
	if box := b.messageBox(event.StepID, event.Text); box != nil {
		event.Box = box
	}
}

func (b *biohazard) handleQuestAction(event *game.NpcDialogueActionEvent) {
	p, npcID, stepID, text := event.Player, event.NPCID, event.StepID, event.Text
	if npcID == sickestMournerNPCID && sickestAttackIDs[stepID] {
		if event.NPC != nil && event.NPC.GetCombat() != nil {
			event.NPC.GetCombat().Attack(&p.Mobile)
		}
		return
	}
	if stepID == biohazardCompleteAction && kingLathasNPCIDs[npcID] {
		if b.quest.GetStage(p) >= bioStageReported && !b.quest.IsComplete(p) {
			b.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	if bioElenaNPCIDs[npcID] && stepID == "iL_fQb" {
		missing := b.elenaMissingItems(p)
		if len(missing) == 0 {
			b.clearResolvedFailedReservations(p)
			event.Handled = true
			event.End = true
			return
		}
		if !bioGiveMissingItems(p, missing, bioElenaCapacityMessage) {
			event.Handled = true
			event.End = true
			return
		}
		b.clearResolvedFailedReservations(p)
		return
	}
	if npcID == chemistNPCID && (stepID == "CQkuOd" || stepID == "9S8xcG") {
		if !bioGiveMissingItems(p, []int{touchPaperItemID}, "") {
			event.Handled = true
			event.End = true
		}
		return
	}
	if npcID == asyffNPCID && stepID == "K6WP1U" {
		if !b.givePriestGown(p) {
			event.Handled = true
			event.End = true
		}
		return
	}
	if npcID == guardNPCID {
		if vial, ok := guardVialMessages[stepID]; ok {
			if p81Has(p, vial, 1) {
				p81Delete(p, vial, 1)
			}
			return
		}
	}
	if stepID == "dzf0rc" || stepID == "D3bNsS" {
		event.Handled = true
		role := "chancy"
		if courier, ok := varrockCouriers[npcID]; ok {
			role = courier.role
		}
		transaction := role + ":" + itoa(b.givenVials(p)[role])
		refunds := b.refundedTransactions(p)
		if refunds[transaction] {
			return
		}
		if bioGiveCoins(p, 10) {
			refunds[transaction] = true
			b.saveRefundedTransactions(p, refunds)
			p.SendMessage("You receive 10 coins.")
		}
		return
	}
	if courier, ok := rimmingtonCouriers[npcID]; ok && giveVialPat.MatchString(text) {
		vial := bioVialFromText(text)
		if vial != 0 && p81Has(p, vial, 1) {
			p81Delete(p, vial, 1)
			given := b.givenVials(p)
			given[courier.role] = vial
			b.saveGivenVials(p, given)
		}
		return
	}
	if courier, ok := varrockCouriers[npcID]; ok && getVialPat.MatchString(text) {
		vial := bioVialFromText(text)
		given := b.givenVials(p)
		if vial != 0 && given[courier.role] == vial && p81FreeSlots(p) > 0 {
			p81Give(p, vial, 1)
			delete(given, courier.role)
			b.saveGivenVials(p, given)
		}
	}
}

// handleMessageStep acts on the scene message steps; true
// when the step was one of them.
func (b *biohazard) handleMessageStep(event *game.NpcDialogueActionEvent) bool {
	p, stepID := event.Player, event.StepID
	stage := b.quest.GetStage(p)
	stop := func() bool {
		event.Handled = true
		event.End = true
		return true
	}
	if westbound, ok := ladderThrows[stepID]; ok {
		b.throwRopeLadder(p, westbound)
		return true
	}
	if westbound, ok := ladderClimbs[stepID]; ok {
		b.climbRopeLadder(p, westbound)
		return true
	}
	if ladderDrops[stepID] {
		b.dropDownFromLadder(p, event.NPC)
		return true
	}
	switch stepID {
	case "K9XBDO":
		if stage != bioStageJerico || !p81Has(p, birdFeedItemID, 1) {
			return stop()
		}
		p81Delete(p, birdFeedItemID, 1)
		b.quest.SetStage(p, bioStageFeed)
		return true
	case "NoNFvc":
		if stage != bioStageFeed || !p81Has(p, pigeonCageItemID, 1) {
			return stop()
		}
		p81Delete(p, pigeonCageItemID, 1)
		p81Give(p, pigeonCageEmptyItemID, 1)
		b.quest.SetStage(p, bioStagePigeons)
		b.launchPigeons(p)
		return true
	case "fCdVDF":
		if stage != bioStageClimbed || !p81Has(p, rottenAppleItemID, 1) {
			return stop()
		}
		p81Delete(p, rottenAppleItemID, 1)
		b.quest.SetStage(p, bioStageStew)
		return true
	case "sjfA7d":
		if p81FreeSlots(p) < 1 {
			return stop()
		}
		p81Give(p, medicalGownItemID, 1)
		return true
	case "A6Q5pT":
		if p81FreeSlots(p) < 1 {
			return stop()
		}
		p81Give(p, distillatorItemID, 1)
		if stage == bioStageStew {
			b.quest.SetStage(p, bioStageDistillator)
		}
		return true
	case "Vpxjql":
		if !bioElenaNPCIDs[event.NPCID] {
			return false
		}
		if stage == bioStageDistillator && !p81Has(p, distillatorItemID, 1) {
			return stop()
		}
		takes := stage == bioStageDistillator
		if takes {
			p81Delete(p, distillatorItemID, 1)
		}
		if !bioGiveMissingItems(p, []int{
			plagueSampleItemID, etheneaItemID, liquidHoneyItemID,
			sulphuricBrolineItemID,
		}, bioElenaCapacityMessage) {
			if takes {
				p81Give(p, distillatorItemID, 1)
			}
			return stop()
		}
		if takes {
			b.quest.SetStage(p, bioStageGiven)
		}
		return true
	}
	return false
}

// ---- objects ----

func (b *biohazard) openCupboard(event *plugins.ObjectInteractionEvent) bool {
	openID := 0
	switch event.ObjectID {
	case jericoCupboardShutID:
		openID = jericoCupboardOpenID
	case sarahCupboardShutID:
		openID = sarahCupboardOpenID
	default:
		return false
	}
	p := event.Player
	p.SendMessage("You open the cupboard.")
	object := event.Object
	b.later(p, 1, func() {
		p.PerformAnimation(openCupboardAnim, 0)
		questSound(p, cupboardOpenSound)
	})
	b.later(p, 2, func() {
		if b.api != nil {
			if manager := b.api.GetObjectManager(); manager != nil &&
				manager.Get(event.ObjectID, object.Location()) != nil {
				replaceObjectVia(b.api, object, openID)
			}
		}
	})
	return true
}

func (b *biohazard) shutCupboard(event *plugins.ObjectInteractionEvent) bool {
	shutID := 0
	switch event.ObjectID {
	case jericoCupboardOpenID:
		shutID = jericoCupboardShutID
	case sarahCupboardOpenID:
		shutID = sarahCupboardShutID
	default:
		return false
	}
	p := event.Player
	p.SendMessage("You close the cupboard.")
	p.PerformAnimation(closeCupboardAnim, 0)
	soundID := cupboardOpenSound
	if shutID == sarahCupboardShutID {
		soundID = nurseCupboardCloseSound
	}
	questSound(p, soundID)
	object := event.Object
	b.later(p, 1, func() {
		if b.api != nil {
			if manager := b.api.GetObjectManager(); manager != nil &&
				manager.Get(event.ObjectID, object.Location()) != nil {
				replaceObjectVia(b.api, object, shutID)
			}
		}
	})
	return true
}

func (b *biohazard) searchCupboard(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID == jericoCupboardOpenID {
		early := b.quest.GetStage(p) < bioStageJerico
		var selectFn func([]definition.DialogueStep) []definition.DialogueStep
		if early {
			selectFn = func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) == 0 {
					return steps
				}
				return steps[:1]
			}
		}
		b.rt.startTranscriptSelect(p, jericoNPCID, biohazardPage,
			"getting-started-searching-the-cupboard", nil, selectFn)
		return true
	}
	if event.ObjectID == sarahCupboardOpenID {
		b.rt.startTranscript(p, nurseSarahNPCID, biohazardPage,
			"infiltrating-the-mourner-hq-searching-cupboard-by-nurse-sarah", nil)
		return true
	}
	return false
}

func (b *biohazard) investigateWatchtower(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != watchtowerObjectID {
		return false
	}
	p := event.Player
	if b.quest.GetStage(p) != bioStageJerico || !p81Has(p, birdFeedItemID, 1) {
		return true
	}
	b.rt.startTranscript(p, jericoNPCID, biohazardPage,
		"getting-started-throwing-bird-feed", nil)
	return true
}

func (b *biohazard) openPigeonCage(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != pigeonCageItemID {
		return false
	}
	b.rt.startTranscript(event.Player, jericoNPCID, biohazardPage,
		"getting-started-opening-pigeon-cage", nil)
	return true
}

// squeezeFence crosses the Mourner HQ yard fence with the
// captured exact move.
func (b *biohazard) squeezeFence(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != mournerFenceObjectID ||
		!plagueAt(event.Location, 2541, 3331, 0) {
		return false
	}
	p := event.Player
	if b.squeezing[p] {
		return true
	}
	if b.quest.GetStage(p) < bioStageClimbed {
		p.SendMessage("You have no reason to enter the Mourner HQ yard yet.")
		return true
	}
	inside := bioInMournerYard(p.Location())
	destination := game.Location{X: 2542, Y: 3331, Z: 0}
	if inside {
		destination.X = 2541
	}
	if b.squeezing == nil {
		b.squeezing = map[*game.Player]bool{}
	}
	b.squeezing[p] = true
	p.SendMessage("You squeeze through the fence.")
	start := p.Location()
	direction := 1
	if destination.X < start.X {
		direction = 3
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.SetForceMovement(&game.ForceMovement{
		Start:        start,
		Delta:        game.Location{X: destination.X - start.X, Y: destination.Y - start.Y, Z: 0},
		Speed:        0,
		ReverseSpeed: squeezeCycles,
		Direction:    direction,
		Animation:    squeezeAnim,
	})
	p.PerformAnimation(squeezeAnim, 0)
	b.later(p, squeezeTicks, func() {
		delete(b.squeezing, p)
		p.SetForceMovement(nil)
		p81Move(p, destination)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
	})
	return true
}

func (b *biohazard) inspectCauldron(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != cauldronObjectID {
		return false
	}
	p := event.Player
	if b.quest.GetStage(p) != bioStageClimbed {
		return true
	}
	variant := "infiltrating-the-mourner-hq-inspecting-cauldron"
	if p81Has(p, rottenAppleItemID, 1) {
		variant = "infiltrating-the-mourner-hq-using-rotten-apple-on-cauldron"
	}
	b.rt.startTranscript(p, hqDoorMournerNPCID, biohazardPage, variant, nil)
	return true
}

func (b *biohazard) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == birdFeedItemID && event.ObjectID == watchtowerObjectID {
		if b.quest.GetStage(p) != bioStageJerico {
			return
		}
		event.Handled = true
		b.investigateWatchtower(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: event.ObjectID, Location: event.Location,
		})
		return
	}
	if event.ItemID != rottenAppleItemID || event.ObjectID != cauldronObjectID {
		return
	}
	event.Handled = true
	if b.quest.GetStage(p) != bioStageClimbed || !p81Has(p, rottenAppleItemID, 1) {
		return
	}
	b.rt.startTranscript(p, hqDoorMournerNPCID, biohazardPage,
		"infiltrating-the-mourner-hq-using-rotten-apple-on-cauldron", nil)
}

func (b *biohazard) openPendingDoor(p *game.Player) {
	pending := b.pendingDoors[p]
	delete(b.pendingDoors, p)
	if pending == nil || pending.object == nil || !p.IsRegistered() {
		return
	}
	if b.passingDoors == nil {
		b.passingDoors = map[*game.Player]bool{}
	}
	b.passingDoors[p] = true
	if b.api != nil {
		b.api.EmitCustomEvent("door:open",
			&doors.DoorOpenEvent{Player: p, Object: pending.object})
	}
	delete(b.passingDoors, p)
}

// openMournerDoor is the headquarters' front (and back)
// door guard conversation.
func (b *biohazard) openMournerDoor(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != mournerHQDoorID || event.Location.Z != 0 {
		return false
	}
	p := event.Player
	if b.passingDoors[p] {
		return false
	}
	if event.Location == bioHQBackDoor {
		fromInside := p.Location().Y < bioHQBackDoor.Y
		variant := "infiltrating-the-mourner-hq-opening-back-door-of-the-mourner-headquarters"
		if fromInside {
			variant += "-from-the-inside"
		}
		b.rt.startTranscript(p, hqDoorMournerNPCID, biohazardPage, variant, nil)
		return true
	}
	if bioInMournerHQ(p) {
		return false
	}
	if b.quest.IsComplete(p) {
		if bioWearingMournerOutfit(p) {
			return false
		}
		b.rt.startTranscript(p, hqDoorMournerNPCID,
			"Mourner (Biohazard)", "mourner-headquarters-guard", nil)
		return true
	}
	stage := b.quest.GetStage(p)
	if stage >= bioStageDistillator && bioWearingMedicalGown(p) {
		return false
	}
	variant := "infiltrating-the-mourner-hq-talking-to-mourner-outside-mourner-headquarters"
	if stage >= bioStageStew {
		if bioWearingMedicalGown(p) {
			variant += "-while-wearing-gown"
		} else {
			variant += "-after-poisoning-the-stew"
		}
	}
	if event.Object != nil && bioWearingMedicalGown(p) && stage >= bioStageStew {
		if b.pendingDoors == nil {
			b.pendingDoors = map[*game.Player]*bioPendingDoor{}
		}
		b.pendingDoors[p] = &bioPendingDoor{
			object: event.Object, kind: "line", variant: variant,
		}
	} else {
		delete(b.pendingDoors, p)
	}
	b.rt.startTranscript(p, hqDoorMournerNPCID, biohazardPage, variant, nil)
	return true
}

func (b *biohazard) openCageGate(event *plugins.ObjectInteractionEvent) bool {
	if !mournerCageGates[event.ObjectID] {
		return false
	}
	p := event.Player
	if b.quest.GetStage(p) < bioStageStew {
		p.SendMessage("The gate is locked.")
		return true
	}
	if !p81Has(p, mournerKeyItemID, 1) {
		p.SendMessage("The gate is locked. You need a key.")
		return true
	}
	if p.Location().X <= 2551 {
		b.rt.startTranscriptSelect(p, sickestMournerNPCID, biohazardPage,
			"infiltrating-the-mourner-hq-opening-the-gate-when-entering", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) == 0 {
					return steps
				}
				return steps[:1]
			})
	}
	return false
}

func (b *biohazard) searchMournerCrate(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != mournerCrateObjectID {
		return false
	}
	p := event.Player
	stage := b.quest.GetStage(p)
	if stage < bioStageStew || stage >= bioStageGiven {
		p.SendMessage("You search the crate but find nothing of interest.")
		return true
	}
	b.rt.startTranscript(p, sickestMournerNPCID, biohazardPage,
		"infiltrating-the-mourner-hq-searching-the-distillator-crate", nil)
	return true
}

func (b *biohazard) openBedroomDoor(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != bedroomDoorShutID {
		return false
	}
	p := event.Player
	stage := b.quest.GetStage(p)
	if stage < bioStageChemist {
		b.rt.startTranscript(p, julieNPCID, biohazardPage,
			"visiting-south-east-varrock-entering-guidor-s-room-before-talking-to-the-chemist", nil)
		return true
	}
	if !bioWearingPriestGown(p) {
		if stage < bioStageSecret {
			b.rt.startTranscript(p, julieNPCID, biohazardPage,
				"visiting-south-east-varrock-entering-guidor-s-room-after-talking-to-the-chemist", nil)
		} else {
			b.rt.startTranscript(p, julieNPCID, "Julie",
				"opening-bedroom-door-without-priest-gown-equipped", nil)
		}
		return true
	}
	if event.Object != nil {
		replaceObjectFace(b.api, event.Object, bedroomDoorOpenID,
			(event.Object.Face()+1)&3)
	}
	return true
}

func (b *biohazard) openHqTrapdoor(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != hqTrapdoorObjectID || event.Location != bioHQTrapdoor {
		return false
	}
	p := event.Player
	stage := b.quest.GetStage(p)
	if stage < bioStageStew || b.quest.IsComplete(p) {
		return false
	}
	b.rt.startTranscript(p, hqDoorMournerNPCID, biohazardPage,
		"infiltrating-the-mourner-hq-attempting-to-open-trapdoor-inside-mourner-headquarters", nil)
	return true
}

func bioAtVarrockGate(objectID int, loc game.Location) bool {
	return varrockGateIDs[objectID] && loc.X == southEastVarrockGateX &&
		(loc.Y == 3405 || loc.Y == 3406) && loc.Z == 0
}

func (b *biohazard) openSouthEastVarrockGate(event *plugins.ObjectInteractionEvent) bool {
	if !bioAtVarrockGate(event.ObjectID, event.Location) ||
		b.passingDoors[event.Player] {
		return false
	}
	p := event.Player
	stage := b.quest.GetStage(p)
	if stage < bioStageChemist || stage >= bioStageSecret {
		return false
	}
	entering := p.Location().X < southEastVarrockGateX
	if !entering && !p81Has(p, etheneaItemID, 1) &&
		!p81Has(p, liquidHoneyItemID, 1) &&
		!p81Has(p, sulphuricBrolineItemID, 1) {
		return false
	}
	variant := "visiting-south-east-varrock-exiting-south-east-varrock-while-holding-the-vials"
	kind := "choice"
	if entering {
		variant = "visiting-south-east-varrock-entering-south-east-varrock"
		kind = "line"
	}
	if b.pendingDoors == nil {
		b.pendingDoors = map[*game.Player]*bioPendingDoor{}
	}
	b.pendingDoors[p] = &bioPendingDoor{
		object: event.Object, kind: kind, variant: variant,
	}
	b.rt.startTranscript(p, guardNPCID, biohazardPage, variant, nil)
	return true
}

func (b *biohazard) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	pending := b.pendingDoors[event.Player]
	if pending == nil || pending.kind != "choice" ||
		!dialoguePagesHas(event.Pages, biohazardPage, pending.variant) {
		return
	}
	if event.Option == "Yes." {
		b.openPendingDoor(event.Player)
	} else if event.Option == "No." {
		delete(b.pendingDoors, event.Player)
	}
}

// keepKeyForQuest removes the drop table's key; the quest
// hands it straight to the backpack on death.
func (b *biohazard) keepKeyForQuest(payload any) {
	event, ok := payload.(*npcdrops.RollEvent)
	if !ok || event == nil || event.Killer == nil ||
		event.NpcID != sickestMournerNPCID {
		return
	}
	stage := b.quest.GetStage(event.Killer)
	if stage < bioStageStew || stage >= bioStageComplete {
		return
	}
	kept := event.Drops[:0]
	for _, drop := range event.Drops {
		if drop.ItemID != mournerKeyItemID {
			kept = append(kept, drop)
		}
	}
	event.Drops = kept
}

func (b *biohazard) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NpcID != sickestMournerNPCID {
		return
	}
	p := event.Killer
	stage := b.quest.GetStage(p)
	if stage < bioStageStew || stage >= bioStageComplete {
		return
	}
	if p81FreeSlots(p) > 0 {
		p81Give(p, mournerKeyItemID, 1)
	} else if b.api != nil {
		if manager := b.api.GetItemOnGroundManager(); manager != nil {
			at := p.Location()
			if event.NPC != nil {
				at = event.NPC.Location()
			}
			manager.Register(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, p.Username, at,
				mournerKeyItemID, 1, nil, false, -1, false, nil))
		}
	}
	b.rt.startTranscript(p, sickestMournerNPCID, biohazardPage,
		"infiltrating-the-mourner-hq-talking-to-sickest-mourner-upstairs-when-the-sickest-mourner-dies", nil)
}

// keepQuestGearOn: in West Ardougne the gas mask stays on,
// and in the HQ the medical gown.
func (b *biohazard) keepQuestGearOn(p *game.Player, slot int) bool {
	stage := b.quest.GetStage(p)
	if stage < bioStageClimbed || stage >= bioStageComplete {
		return true
	}
	if slot == game.HeadSlot && plagueWearingGasMask(p) && bioInWestArdougne(p) {
		p.SendMessage(bioGasMaskMessage)
		return false
	}
	if slot == game.BodySlot && stage >= bioStageStew &&
		bioWearingMedicalGown(p) && bioInMournerHQ(p) {
		b.rt.startTranscript(p, hqDoorMournerNPCID, biohazardPage,
			"infiltrating-the-mourner-hq-attempting-to-remove-gown-while-inside-mourner-headquarters", nil)
		return false
	}
	return true
}

func (b *biohazard) refuseUnequip(event *plugins.CanUnequipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !b.keepQuestGearOn(event.Player, event.Slot) {
		allow := false
		event.Allow = &allow
	}
}

func (b *biohazard) refuseEquipOver(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !b.keepQuestGearOn(event.Player, event.Slot) {
		allow := false
		event.Allow = &allow
	}
}

func (b *biohazard) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	b.rt.refreshQuestList(p, false)
	if sender := p81SenderOf(p); sender != nil {
		free := 0
		if p81Attr(p, bioFreeGownAttr) == 1 {
			free = 1
		}
		met := 0
		if p81Attr(p, bioMetJulieAttr) == 1 {
			met = 1
		}
		sender.SendVarbit(varbitFreeClothes, free)
		sender.SendVarbit(varbitMetJulie, met)
	}
}

func (b *biohazard) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p, loc := event.Player, event.Location
	if ardougneWallDoors[event.ObjectID] {
		if loc.X >= 2557 && loc.X <= 2558 && loc.Y >= 3299 && loc.Y <= 3300 &&
			loc.Z == 0 && !b.quest.IsComplete(p) {
			event.Handled = true
			p.SendMessage("The guards will not let you into West Ardougne until you have exposed the plague plot.")
			return
		}
	}
	objectEvent := &plugins.ObjectInteractionEvent{
		Player: p, Object: event.Object, ObjectID: event.ObjectID,
		Location: loc, ClickType: event.ClickType,
	}
	if b.openSouthEastVarrockGate(objectEvent) ||
		b.openMournerDoor(objectEvent) ||
		b.openCageGate(objectEvent) {
		event.Handled = true
		return
	}
	if campGateIDs[event.ObjectID] && loc.Z == 0 &&
		campGateTiles[itoa(loc.X)+","+itoa(loc.Y)] && !b.quest.IsComplete(p) {
		event.Handled = true
		p.SendMessage(bioCampLockedMessage)
	}
}

func registerBiohazard(rt *runtime, api *plugins.Api) *biohazard {
	b := &biohazard{
		rt: rt, api: api,
		pendingDoors: map[*game.Player]*bioPendingDoor{},
		passingDoors: map[*game.Player]bool{},
		ladderScenes: map[*game.Player]*bioLadderScene{},
		squeezing:    map[*game.Player]bool{},
	}
	b.quest = rt.registerQuest(api, QuestDef{
		Key:             "biohazard",
		Name:            "Biohazard",
		VarpID:          biohazardVarp,
		HasVarp:         true,
		StartedValue:    intPtr(bioStageStarted),
		CompletionValue: intPtr(bioStageComplete),
		QuestPoints:     3,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 1250, Label: "Thieving"},
		},
		OtherRewards: []string{
			"Access to the Combat Training Camp",
			"Free passage through West Ardougne's gate",
		},
		BuildJournal: biohazardJournal,
		OnReward:     biohazardReward,
	})
	api.PersistAttribute(bioFreeGownAttr, 0)
	api.PersistAttribute(bioMetJulieAttr, 0)
	api.PersistAttribute(bioGivenVialsAttr, "")
	api.PersistAttribute(bioChancyRefundsAttr, "")
	api.OnNpcDialogueVariant(b.selectVariant)
	api.OnNpcDialogueCondition(b.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", b.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", b.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", b.handleChoice)
	api.OnCustomEvent("npc-drops:roll", b.keepKeyForQuest)
	api.OnCustomEvent("npc-dialogue:action", b.handleAction)
	api.OnCustomEvent("door:toggle", b.handleDoorToggle)
	api.OnNpcDeath(b.handleNpcDeath)
	api.OnObjectInteractionNamed("Cupboard", map[string]plugins.ObjectInteractionHandler{
		"Open": b.openCupboard, "Search": b.searchCupboard, "Close": b.shutCupboard,
	})
	api.OnObjectInteractionNamed("Watchtower", map[string]plugins.ObjectInteractionHandler{
		"Investigate": b.investigateWatchtower,
	})
	api.OnObjectInteractionNamed("Cauldron", map[string]plugins.ObjectInteractionHandler{
		"Inspect": b.inspectCauldron,
	})
	api.OnObjectInteractionNamed("Fence", map[string]plugins.ObjectInteractionHandler{
		"Squeeze-through": b.squeezeFence,
	})
	api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
		"Open": b.openMournerDoor,
	})
	api.OnObjectInteractionNamed("Gate", map[string]plugins.ObjectInteractionHandler{
		"Open": b.openCageGate,
	})
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Search": b.searchMournerCrate,
	})
	api.OnObjectInteractionNamed("Bedroom door", map[string]plugins.ObjectInteractionHandler{
		"Open": b.openBedroomDoor,
	})
	api.OnObjectInteractionNamed("Trapdoor", map[string]plugins.ObjectInteractionHandler{
		"Open": b.openHqTrapdoor,
	})
	noted := false
	api.OnItemOnObject(b.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Pigeon cage",
		map[string]plugins.ItemActionHandler{"Open": b.openPigeonCage}, nil)
	api.OnCanUnequip(b.refuseUnequip)
	api.OnCanEquip(b.refuseEquipOver)
	api.OnPlayerLogin(b.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			b.endLadderScene(event.Player)
		}
	})
	return b
}
