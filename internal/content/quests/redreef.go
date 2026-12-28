package quests

import (
	"reflect"
	"strings"
	"sync"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Red Reef (members), ported from RedReef.Quest.js
// (1,446 lines).
//
// Stages (varbit 18335): 2 started, 4 Grove known, 6 Grove
// access, 8 Floopa found, 10 Red Rock, 12 meeting ready, 14
// meeting arranged, 16 displays inspected, 18 Paxton's task,
// 20 pirate ships sunk, 22 island pirates, 24 pirates dead,
// 26 Bethel dead, 28 Zenith known, 30 aboard, 32 diving, 34
// dredger again, 36 report east, 38 surface plan, 40 return
// to Floopa, 42 complete. Rewards: 2 QP, 15,000 Sailing XP,
// 5,000 Smithing XP, Bosun's workbench schematic, Sacred
// Grove access.
//
// Gaps: upstream's (camphor-tree shout and freeing the
// parrot not implemented; diving is a teleport). Go-side
// fail-closed seams: sailing has no quest-facing static-ship
// spawn/leave/deck seam, so ensureSpawns emits
// "sailing:red-reef-ships" {player, ships, accepted} and
// nothing answers it yet — the Zenith and the two pirate
// ships do not spawn, Spencer's deck meeting falls back to
// his surface tile, the disembark choice emits
// "sailing:leave-static-ship" unanswered, and the surface
// return lands at the surface tile. Sinking is still
// consumed from "sailing:ship-sunk" (reflection over the
// sailing payload, plus the map form), so the naval stage
// advances the moment sailing answers the spawn request.
// The Last Light doorway crossing walks through the closed
// leaf without the agility obstacle runner (no quest seam).

const (
	reefPage      = "The Red Reef"
	reefStartHook = "quest:the-red-reef:start"

	reefVarp            = 4962
	reefVarbit          = 18335
	reefPirateShipsBit  = 13219
	reefDivingVarbit    = 19526
	reefStageStarted    = 2
	reefStageGroveKnown = 4
	reefStageGroveIn    = 6
	reefStageFloopa     = 8
	reefStageRedRock    = 10
	reefStageMeetReady  = 12
	reefStageMeetSet    = 14
	reefStageDisplays   = 16
	reefStageTasked     = 18
	reefStageShipsSunk  = 20
	reefStageKillCrew   = 22
	reefStageCrewDead   = 24
	reefStageBethelDead = 26
	reefStageZenith     = 28
	reefStageAboard     = 30
	reefStageDiving     = 32
	reefStageDredger2   = 34
	reefStageReportEast = 36
	reefStageSurface    = 38
	reefStageReturn     = 40
	reefStageComplete   = 42

	reefRaleyNPC        = 15002
	reefKattNPC         = 14846
	reefGuppaNPC        = 15064
	reefFloopaGroveNPC  = 15012
	reefFloopaHouseNPC  = 14994
	reefReceptionistNPC = 15013
	reefPaxtonNPC       = 15015
	reefSpencerNPC      = 15017
	reefSpencerDiveANPC = 15018
	reefSpencerDiveBNPC = 15020
	reefBethelNPC       = 15025
	reefLobsterNPC      = 15034

	reefHelmetItem     = 31401
	reefApparatusItem  = 31403
	reefMedallionItem  = 32386
	reefSchematicItem  = 33423
	reefScrollItem     = 31405
	reefDragonScimItem = 4587

	reefDredgerRepairObj = 58500
	reefDredgerBaseObj   = 58497
	reefDoorObj          = 60018
	reefDoorOpenObj      = 60019
	reefInviswallObj     = 38848

	reefSailingReq   = 52
	reefSmithingReq  = 48
	reefSailingXP    = 15000
	reefSmithingXP   = 5000
	reefVersion      = 2
	reefDisplayAttr  = "the-red-reef:display-cases"
	reefShipsAttr    = "the-red-reef:pirate-ships"
	reefSunkAttr     = "the-red-reef:pirate-sunks"
	reefNavalAttr    = "the-red-reef:naval-started"
	reefVersionAttr  = "the-red-reef:version"
	reefZenithShip   = "the_zenith"
	reefApproachVar  = "the-pirates-of-last-light-when-approaching-the-island"
	reefShipsSunkVar = "the-pirates-of-last-light-after-sinking-the-pirate-ships"
	reefRepairVar    = "underwater-repairing-the-dredger"
	reefSurfaceLine  = "Thank you. I'd best be on my way."
	reefGiftLine     = "Now, before you go I had something to give you that you might find useful."
	reefDiveOption   = "Let's go."
	reefLeaveOption  = "Actually, I'd like to disembark."

	reefBethelChargeAnim  = 13131
	reefBethelRampageAnim = 1056
	reefBethelSpecialAnim = 1872
	reefBethelSpecialGfx  = 347
	reefBethelRuneGlow    = 3495
	reefBethelDragonGlow  = 246
)

var (
	reefPirateNPCs    = []int{15021, 15022, 15023, 15024}
	reefPirateShipIDs = []string{"red_reef_pirate_1", "red_reef_pirate_2"}
	reefDivingItems   = map[int]bool{
		reefHelmetItem: true, reefApparatusItem: true, reefMedallionItem: true,
	}
	reefSearchVariants = map[int]string{
		14828: "the-search-for-floopa-talking-to-elder-coco",
		14829: "the-search-for-floopa-talking-to-elder-coco",
		14831: "the-search-for-floopa-talking-to-elder-strom",
		14832: "the-search-for-floopa-talking-to-elder-strom",
		14834: "the-search-for-floopa-talking-to-elder-krill",
		14835: "the-search-for-floopa-talking-to-elder-krill",
		14837: "the-search-for-floopa-talking-to-elder-blunn",
		14838: "the-search-for-floopa-talking-to-elder-blunn",
		14840: "the-search-for-floopa-talking-to-mag",
		14841: "the-search-for-floopa-talking-to-mag",
		14845: "the-search-for-floopa-talking-to-elder-torgan",
		14848: "the-search-for-floopa-talking-to-leff",
		14849: "the-search-for-floopa-talking-to-dalna",
		14850: "the-search-for-floopa-talking-to-finn",
		14851: "the-search-for-floopa-talking-to-amma",
		15064: "the-search-for-floopa-talking-to-guppa",
	}
	reefOldStageMap = map[int]int{
		16: 18, 20: 22, 22: 24, 24: 26, 26: 28, 28: 30, 30: 32,
	}
	reefSweepLines   = []string{"Dodge this!", "It's slashin' time!", "You're done!"}
	reefSpecialLines = []string{
		"No god can save you from me!",
		"Fight me properly, coward!",
		"Even praying won't help you now!",
	}
	reefRedRockZone   = k132aZone{minX: 2780, maxX: 2815, minY: 2497, maxY: 2535, levels: []int{0}}
	reefLastLightZone = k132aZone{minX: 2845, maxX: 2872, minY: 2316, maxY: 2336, levels: []int{0, 1, 2}}
	reefSeabedZone    = k132aZone{minX: 2820, maxX: 2900, minY: 8880, maxY: 8980, levels: []int{1}}

	reefFloopaGroveTile = game.Location{X: 3194, Y: 2490, Z: 0}
	reefFloopaHouseTile = game.Location{X: 3186, Y: 2405, Z: 0}
	reefSpencerSurfTile = game.Location{X: 2878, Y: 2505, Z: 0}
	reefSpencerDiveTile = game.Location{X: 2857, Y: 8915, Z: 1}
	reefSeabedTile      = game.Location{X: 2837, Y: 8922, Z: 1}
	reefBethelTile      = game.Location{X: 2865, Y: 2324, Z: 2}
	reefLobsterTile     = game.Location{X: 2847, Y: 8938, Z: 1}
	reefDoorTile        = game.Location{X: 2858, Y: 2323, Z: 0}
	reefPirateTiles     = []game.Location{
		{X: 2849, Y: 2324, Z: 0}, {X: 2852, Y: 2321, Z: 0},
		{X: 2852, Y: 2325, Z: 0}, {X: 2856, Y: 2321, Z: 0},
		{X: 2852, Y: 2328, Z: 0}, {X: 2858, Y: 2322, Z: 0},
	}
	reefNoGearCond    = map[string]bool{"x3HLXd": true, "BOlODW": true, "VE5dY_": true}
	reefHasGearCond   = map[string]bool{"tBtk3j": true, "_LVHD3": true}
	reefNoSpaceCond   = map[string]bool{"wBzwEY": true, "SPJpPe": true}
	reefGiveGearSteps = map[string]bool{"Wq1UDW": true, "pHjCEB": true}
)

type reefDisplayCase struct {
	objectID int
	varbit   int
	title    string
	model    int
	height   int
	prose    string
}

var reefDisplayCases = []reefDisplayCase{
	{58491, 18338, "The Brentwood Trading Company", 58824, 150,
		"In the year 144 of the Fifth Age, the young Spencer Brentwood set out to redefine the relationship between humans and the sea. With nothing to his name apart from an unparalleled drive for success, along with a small loan of one million gold from his father, he founded the Brentwood Trading Company, the first step in a journey to greatness."},
	{58492, 18339, "Brentwood Diving Bell", 58825, 140,
		"As an innovator, Spencer Brentwood has been personally responsible for the development of many new seafaring technologies, with the Brentwood Diving Bell being his defining achievement. This creation unlocked the exploration of the depths in a way never before seen, bringing new benefits to all of humanity."},
	{58493, 18340, "Red Coral", 58826, 150,
		"In the year 152 of the Fifth Age, Spencer Brentwood was personally responsible for a discovery that changed everything. While engaging in a philanthropic research dive, Brentwood discovered red coral. Testing quickly showed that when refined correctly, burning this coral granted powerful divinational abilities. Red coral quickly became the most important substance traded by the Brentwood Trading Company, leading to a new name for the organisation: The Red Reef Trading Company."},
	{58494, 18341, "The Red Reef", 58827, 130,
		"Under the guidance of Spencer Brentwood, the Red Reef Trading Company has grown to become one of the largest seafaring organisations around. Brentwood's approach sees profits come second to innovation and discovery, with the company's work in the Red Reef being the finest example of this. There, red coral is sustainably gathered and refined before being distributed across the world, with its divinational properties benefiting humanity in new ways each and every day."},
}

type reefSpawns struct {
	floopa  *game.NPC
	spencer *game.NPC
	pirates []*game.NPC
	bethel  *game.NPC
	lobster *game.NPC
}

type reefBethelFight struct {
	ticks       int
	phase       int
	specialUsed bool
	sweepAt     int
}

type redReef struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu          sync.Mutex
	spawns      map[*game.Player]*reefSpawns
	fights      map[*game.Player]*reefBethelFight
	finaleReady map[*game.Player]bool
	doorBusy    map[*game.Player]bool
}

func (r *redReef) stage(p *game.Player) int { return r.quest.GetStage(p) }

func (r *redReef) sendDiving(p *game.Player, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(reefDivingVarbit, value)
	}
}

func (r *redReef) syncDiving(p *game.Player) {
	stage := r.stage(p)
	switch {
	case stage >= reefStageDiving && stage < reefStageSurface:
		if reefSeabedZone.contains(p.Location()) {
			r.sendDiving(p, 1)
		} else {
			r.sendDiving(p, 0)
		}
	case stage == reefStageSurface || stage == reefStageReturn:
		r.sendDiving(p, 0)
	}
}

func reefWearing(p *game.Player, items map[int]bool) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot <= 13; slot++ {
		if items[p.Equipment().ItemAt(slot).ID()] {
			return true
		}
	}
	return false
}

func reefCarryingGear(p *game.Player) bool {
	for id := range reefDivingItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func reefHasGear(p *game.Player) bool {
	return reefWearing(p, reefDivingItems) || reefCarryingGear(p)
}

func reefWearingDragonScim(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == reefDragonScimItem
}

func (r *redReef) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillSailing) >= reefSailingReq &&
		p.Skills().MaxLevel(game.SkillSmithing) >= reefSmithingReq &&
		k132aQuestComplete(r.rt, p, "troubled_tortugans")
}

func reefGrantGear(p *game.Player) {
	if p81FreeSlots(p) < 2 {
		return
	}
	p81Give(p, reefHelmetItem, 1)
	p81Give(p, reefApparatusItem, 1)
}

func (r *redReef) displayMask(p *game.Player) int { return p81Attr(p, reefDisplayAttr) }

func (r *redReef) displaysDone(p *game.Player) bool {
	return r.displayMask(p) == (1<<len(reefDisplayCases))-1
}

func (r *redReef) sendDisplayVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	complete := r.stage(p) >= reefStageDisplays
	for i, display := range reefDisplayCases {
		if complete || r.displayMask(p)&(1<<i) != 0 {
			sender.SendVarbit(display.varbit, 1)
		}
	}
}

func reefPopcount(value int) int {
	count := 0
	for bits := value; bits != 0; bits &= bits - 1 {
		count++
	}
	return count
}

func (r *redReef) sunkMask(p *game.Player) int { return p81Attr(p, reefSunkAttr) }

func (r *redReef) setSunkMask(p *game.Player, mask int) {
	p.SetAttribute(reefSunkAttr, mask)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(reefPirateShipsBit, reefPopcount(mask))
	}
}

// ---- spawns ----

func (r *redReef) spawnState(p *game.Player) *reefSpawns {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.spawns[p]
	if state == nil {
		state = &reefSpawns{}
		r.spawns[p] = state
	}
	return state
}

func (r *redReef) syncSpawn(p *game.Player, current **game.NPC, id int, tile game.Location, wanted bool) {
	if !wanted {
		if *current != nil {
			r.api.RemoveNpc(*current)
			*current = nil
		}
		return
	}
	if *current != nil && (*current).ID == id && (*current).Location() == tile &&
		(*current).IsRegistered() {
		return
	}
	if *current != nil {
		r.api.RemoveNpc(*current)
	}
	*current = p81SpawnOwner(r.api, id, tile, p)
}

// requestShips is the fail-closed sailing seam (see header):
// the ships this stage wants, answered by nobody yet.
func (r *redReef) requestShips(p *game.Player, stage int) {
	var ships []string
	if stage == reefStageTasked {
		for i, id := range reefPirateShipIDs {
			if r.sunkMask(p)&(1<<i) == 0 {
				ships = append(ships, id)
			}
		}
	}
	if stage >= reefStageZenith && stage < reefStageComplete {
		ships = append(ships, reefZenithShip)
	}
	if len(ships) == 0 {
		return
	}
	r.rt.emitEvent("sailing:red-reef-ships", map[string]any{
		"player": p, "ships": ships, "accepted": false,
	})
}

func (r *redReef) ensureSpawns(p *game.Player) {
	if p == nil || p.IsPlayerBot() || r.quest == nil {
		return
	}
	stage := r.stage(p)
	state := r.spawnState(p)
	r.requestShips(p, stage)

	floopaID, floopaTile, floopaWanted := 0, game.Location{}, false
	switch {
	case stage >= reefStageFloopa && stage < reefStageRedRock:
		floopaID, floopaTile, floopaWanted = reefFloopaGroveNPC, reefFloopaGroveTile, true
	case stage >= reefStageReturn && stage < reefStageComplete:
		floopaID, floopaTile, floopaWanted = reefFloopaHouseNPC, reefFloopaHouseTile, true
	}
	r.syncSpawn(p, &state.floopa, floopaID, floopaTile, floopaWanted)

	// Spencer: diving B on the seabed; otherwise the deck
	// meeting falls back to the surface tile (header gap).
	spencerID, spencerTile, spencerWanted := 0, game.Location{}, false
	switch {
	case stage >= reefStageDredger2 && stage < reefStageSurface:
		spencerID, spencerTile, spencerWanted = reefSpencerDiveBNPC, reefSpencerDiveTile, true
	case (stage >= reefStageZenith && stage < reefStageDiving) ||
		(stage >= reefStageSurface && stage < reefStageComplete):
		spencerID, spencerTile, spencerWanted = reefSpencerNPC, reefSpencerSurfTile, true
	}
	r.syncSpawn(p, &state.spencer, spencerID, spencerTile, spencerWanted)

	if stage >= reefStageKillCrew && stage < reefStageCrewDead {
		if len(state.pirates) != len(reefPirateTiles) {
			for _, npc := range state.pirates {
				r.api.RemoveNpc(npc)
			}
			state.pirates = nil
			for i, tile := range reefPirateTiles {
				if npc := p81SpawnOwner(r.api,
					reefPirateNPCs[i%len(reefPirateNPCs)], tile, p); npc != nil {
					state.pirates = append(state.pirates, npc)
				}
			}
		}
	} else {
		for _, npc := range state.pirates {
			r.api.RemoveNpc(npc)
		}
		state.pirates = nil
	}

	r.syncSpawn(p, &state.bethel, reefBethelNPC, reefBethelTile,
		stage >= reefStageCrewDead && stage < reefStageBethelDead)
}

func (r *redReef) spawnLobster(p *game.Player) {
	state := r.spawnState(p)
	if state.lobster != nil {
		return
	}
	state.lobster = p81SpawnOwner(r.api, reefLobsterNPC, reefLobsterTile, p)
}

func (r *redReef) clearSpawns(p *game.Player) {
	r.mu.Lock()
	state := r.spawns[p]
	delete(r.spawns, p)
	delete(r.fights, p)
	delete(r.finaleReady, p)
	delete(r.doorBusy, p)
	r.mu.Unlock()
	if state == nil {
		return
	}
	for _, npc := range []*game.NPC{state.floopa, state.spencer, state.bethel, state.lobster} {
		if npc != nil {
			r.api.RemoveNpc(npc)
		}
	}
	for _, npc := range state.pirates {
		r.api.RemoveNpc(npc)
	}
}

// ---- variants ----

func (r *redReef) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, stage := ctx.Player, r.stage(ctx.Player)
	variant := func(name string) *plugins.NpcDialogueVariantChoice {
		return p81Variant(reefPage, name)
	}
	switch ctx.NpcID {
	case reefRaleyNPC:
		switch {
		case stage <= 0:
			if r.meetsRequirements(p) {
				return variant("starting-out-talking-to-elder-raley")
			}
			return nil
		case stage < reefStageFloopa:
			return variant("the-search-for-floopa-talking-to-elder-raley-again")
		case stage >= reefStageReturn && stage < reefStageComplete:
			return variant("back-on-the-great-conch-talking-to-floopa-and-elder-raley")
		case stage < reefStageComplete:
			return variant("the-search-for-floopa-talking-to-elder-raley-after-finding-floopa")
		}
		return nil
	case reefKattNPC:
		if stage >= reefStageGroveKnown && stage < reefStageFloopa {
			if stage == reefStageGroveKnown {
				r.quest.SetStage(p, reefStageGroveIn)
			}
			return variant("the-search-for-floopa-talking-to-elder-katt")
		}
		return nil
	case reefFloopaGroveNPC, reefFloopaHouseNPC:
		switch {
		case stage >= reefStageFloopa && stage < reefStageRedRock:
			return variant("the-search-for-floopa-talking-to-floopa")
		case stage >= reefStageRedRock && stage < reefStageMeetReady:
			return variant("the-search-for-floopa-talking-to-floopa-again")
		case stage >= reefStageReturn && stage < reefStageComplete:
			return variant("back-on-the-great-conch-talking-to-floopa-and-elder-raley")
		}
		return nil
	case reefReceptionistNPC:
		switch {
		case stage < reefStageMeetSet:
			if stage < reefStageMeetReady {
				r.quest.SetStage(p, reefStageMeetReady)
			}
			r.quest.SetStage(p, reefStageMeetSet)
			return variant("on-red-rock-talking-to-the-receptionist")
		case stage < reefStageDisplays:
			return variant("on-red-rock-before-looking-at-all-four-display-cases")
		case stage < reefStageComplete:
			return variant("on-red-rock-after-looking-at-all-four-display-cases")
		}
		return nil
	case reefPaxtonNPC:
		switch {
		case stage < reefStageDisplays || stage >= reefStageComplete:
			return variant("on-red-rock-talking-to-theodore-paxton-before-talking-to-the-receptionist")
		case stage == reefStageDisplays:
			r.quest.SetStage(p, reefStageTasked)
			return variant("on-red-rock-talking-to-theodore-paxton")
		case stage < reefStageBethelDead:
			return variant("on-red-rock-talking-to-theodore-paxton-again")
		case stage < reefStageZenith:
			r.quest.SetStage(p, reefStageZenith)
			return variant("back-on-red-rock-talking-to-theodore-paxton")
		case stage < reefStageAboard:
			return variant("back-on-red-rock-talking-to-theodore-paxton-again")
		}
		return nil
	case reefSpencerNPC:
		switch {
		case stage >= reefStageZenith && stage < reefStageAboard:
			r.quest.SetStage(p, reefStageAboard)
			return variant("aboard-the-zenith-talking-to-spencer-brentwood")
		case stage == reefStageAboard, stage == reefStageReturn:
			return variant("aboard-the-zenith-talking-to-spencer-again")
		case stage >= reefStageSurface && stage < reefStageReturn:
			return variant("back-on-the-surface-talking-to-spencer")
		}
		return nil
	case reefSpencerDiveANPC, reefSpencerDiveBNPC:
		switch {
		case stage < reefStageDiving || stage >= reefStageSurface:
			return nil
		case stage < reefStageDredger2:
			return variant("underwater-talking-to-spencer")
		case stage < reefStageReportEast:
			return variant("underwater-talking-to-spencer-again-before-fixing-the-dredger")
		default:
			return variant("underwater-returning-to-spencer")
		}
	}
	if name, ok := reefSearchVariants[ctx.NpcID]; ok {
		if stage >= reefStageStarted && stage < reefStageGroveKnown {
			if stage == reefStageStarted {
				r.quest.SetStage(p, reefStageGroveKnown)
			}
			return variant(name)
		}
		return nil
	}
	return nil
}

func (r *redReef) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if len(event.Pages) > 0 {
		onPage := false
		for _, page := range event.Pages {
			onPage = onPage || page.Page == reefPage
		}
		if !onPage {
			return nil
		}
	}
	p := event.Player
	switch {
	case reefNoGearCond[event.StepID]:
		if event.StepID == "x3HLXd" {
			return p81Answer(!reefHasGear(p))
		}
		return p81Answer(!reefHasGear(p) && p81FreeSlots(p) >= 2)
	case reefHasGearCond[event.StepID]:
		return p81Answer(reefHasGear(p))
	case event.StepID == "UAR3gf":
		return p81Answer(reefCarryingGear(p) && !reefWearing(p, reefDivingItems))
	case event.StepID == "x_TGNS":
		return p81Answer(reefWearing(p, reefDivingItems))
	case reefNoSpaceCond[event.StepID]:
		if !reefHasGear(p) && p81FreeSlots(p) < 2 {
			p.SendMessage("You need two free inventory slots to take the diving equipment.")
		}
		return p81Answer(false)
	case event.StepID == "HJgzIM":
		return p81Answer(p81FreeSlots(p) < 1)
	case event.StepID == "OkLA-m":
		return p81Answer(!reefWearingDragonScim(p))
	case event.StepID == "cfTVSP":
		return p81Answer(reefWearingDragonScim(p))
	}
	return nil
}

// ---- dialogue events ----

func (r *redReef) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Player == nil || event.NPCID != reefRaleyNPC ||
		event.Hook != reefStartHook || r.stage(event.Player) != 0 {
		return
	}
	if !r.meetsRequirements(event.Player) {
		event.Player.SendMessage(
			"You need level 52 Sailing, level 48 Smithing and completion of Troubled Tortugans to start this quest.")
		return
	}
	r.quest.SetStage(event.Player, reefStageStarted)
	event.Player.SendMessage("You've started a new quest: <col=081190>The Red Reef</col>")
}

func (r *redReef) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil || event.NPCID != reefSpencerNPC {
		return
	}
	p := event.Player
	switch strings.TrimSpace(event.Option) {
	case reefLeaveOption:
		if stage := r.stage(p); stage < reefStageZenith || stage >= reefStageComplete {
			return
		}
		r.sendDiving(p, 0)
		r.rt.emitEvent("sailing:leave-static-ship", map[string]any{
			"player": p, "ship": reefZenithShip,
		})
	case reefDiveOption:
		if stage := r.stage(p); stage < reefStageAboard || stage >= reefStageDiving {
			return
		}
		p81Move(p, reefSeabedTile)
		r.quest.SetStage(p, reefStageDiving)
		r.sendDiving(p, 1)
	}
}

func (r *redReef) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	switch event.NPCID {
	case reefSpencerNPC:
		if event.Text == reefSurfaceLine && r.stage(p) == reefStageSurface {
			r.quest.SetStage(p, reefStageReturn)
		}
	case reefKattNPC:
		if r.stage(p) == reefStageGroveIn &&
			strings.Contains(event.Text, "you may head on in") {
			r.quest.SetStage(p, reefStageFloopa)
			r.ensureSpawns(p)
		}
	case reefFloopaGroveNPC:
		if r.stage(p) == reefStageFloopa && strings.Contains(event.Text, "Good luck") {
			r.quest.SetStage(p, reefStageRedRock)
		}
	case reefRaleyNPC, reefFloopaHouseNPC:
		if event.Text == reefGiftLine && r.stage(p) == reefStageReturn &&
			p81FreeSlots(p) >= 1 {
			r.mu.Lock()
			r.finaleReady[p] = true
			r.mu.Unlock()
		}
	}
}

func (r *redReef) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	r.mu.Lock()
	finale := r.finaleReady[p]
	r.mu.Unlock()
	if event.Step.Type == "end" && finale && r.stage(p) == reefStageReturn &&
		(event.NPCID == reefRaleyNPC || event.NPCID == reefFloopaHouseNPC) {
		r.mu.Lock()
		delete(r.finaleReady, p)
		r.mu.Unlock()
		event.Handled = true
		event.End = true
		if !r.quest.IsComplete(p) {
			r.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	switch {
	case reefGiveGearSteps[event.StepID]:
		if event.NPCID == reefSpencerNPC {
			reefGrantGear(p)
		}
	case event.StepID == "58k-ri":
		if stage := r.stage(p); stage >= reefStageTasked && stage < reefStageShipsSunk {
			r.quest.SetStage(p, reefStageShipsSunk)
		}
	case event.StepID == "A1Ua7w":
		if r.stage(p) != reefStageDredger2 {
			return
		}
		state := r.spawnState(p)
		if state.lobster != nil {
			r.api.RemoveNpc(state.lobster)
			state.lobster = nil
		}
		r.quest.SetStage(p, reefStageReportEast)
	case event.StepID == "NpiI3y":
		if r.stage(p) != reefStageReportEast {
			return
		}
		p81Move(p, reefSpencerSurfTile)
		r.quest.SetStage(p, reefStageSurface)
		r.sendDiving(p, 0)
		r.ensureSpawns(p)
	case event.StepID == "vNjARR":
		if event.NPCID != reefRaleyNPC && event.NPCID != reefFloopaHouseNPC {
			return
		}
		event.Handled = true
		event.End = true
		if !r.quest.IsComplete(p) {
			r.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- world interactions ----

type reefObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(id, x, y, z, typ, face int)
}

func (r *redReef) sendDoorState(p *game.Player, open bool) {
	sender, _ := p.Session.(reefObjectSender)
	if sender == nil {
		return
	}
	x, y, z := reefDoorTile.X, reefDoorTile.Y, reefDoorTile.Z
	if open {
		sender.SendObjectRemoval(reefDoorObj, x, y, z, 0, 0)
		sender.SendObject(reefInviswallObj, x, y, z, 0, 0)
		sender.SendObject(reefDoorOpenObj, x, y, z, 0, 0)
		return
	}
	sender.SendObjectRemoval(reefInviswallObj, x, y, z, 0, 0)
	sender.SendObjectRemoval(reefDoorOpenObj, x, y, z, 0, 0)
	sender.SendObject(reefDoorObj, x, y, z, 0, 0)
}

func (r *redReef) crossDoor(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.Location != reefDoorTile || p.Location().Z != reefDoorTile.Z {
		return false
	}
	from := p.Location()
	if reefAbsInt(from.X-reefDoorTile.X) > 1 || reefAbsInt(from.Y-reefDoorTile.Y) > 1 {
		return false
	}
	r.mu.Lock()
	busy := r.doorBusy[p]
	r.mu.Unlock()
	if busy {
		return true
	}
	objType, face := 0, 0
	if event.Object != nil {
		objType, face = event.Object.Type(), event.Object.Face()
	}
	_, destination, ok := doors.CrossingFor(objType, face, reefDoorTile, from)
	if !ok {
		return false
	}
	event.Handled = true
	r.mu.Lock()
	r.doorBusy[p] = true
	r.mu.Unlock()
	r.sendDoorState(p, true)
	r.rt.p81Later(p, 2, func() {
		r.sendDoorState(p, false)
		r.mu.Lock()
		delete(r.doorBusy, p)
		r.mu.Unlock()
	})
	r.rt.p81Later(p, 1, func() { p81WalkTo(p, destination, nil) })
	return true
}

func reefAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (r *redReef) openDisplayCase(p *game.Player, display reefDisplayCase) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterfaceScriptWithArgs(2524,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(400)
	sender.SendClientScript(8565,
		game.ClientScriptString(display.title),
		game.ClientScriptInt(display.model),
		game.ClientScriptString(display.prose),
		game.ClientScriptInt(-5), game.ClientScriptInt(display.height),
		game.ClientScriptInt(57), game.ClientScriptInt(1938),
		game.ClientScriptInt(0), game.ClientScriptInt(320),
		game.ClientScriptInt(0))
}

func (r *redReef) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == reefDoorObj && r.crossDoor(event) {
		return
	}
	for i, display := range reefDisplayCases {
		if event.ObjectID != display.objectID {
			continue
		}
		event.Handled = true
		if stage := r.stage(p); stage < reefStageMeetSet || stage >= reefStageDisplays {
			return
		}
		p.SetAttribute(reefDisplayAttr, r.displayMask(p)|(1<<i))
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(display.varbit, 1)
		}
		r.openDisplayCase(p, display)
		if r.displaysDone(p) {
			r.quest.SetStage(p, reefStageDisplays)
		}
		return
	}
	if event.ObjectID != reefDredgerRepairObj && event.ObjectID != reefDredgerBaseObj {
		return
	}
	event.Handled = true
	switch stage := r.stage(p); {
	case stage < reefStageDiving || stage > reefStageDredger2:
	case stage == reefStageDiving:
		p.SendMessage("A giant lobster attacks you!")
		r.spawnLobster(p)
	default:
		r.rt.startTranscript(p, reefSpencerNPC, reefPage, reefRepairVar, nil)
	}
}

func (r *redReef) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	state := r.spawnState(p)
	switch {
	case state.bethel != nil && state.bethel == event.NPC:
		state.bethel = nil
		r.mu.Lock()
		delete(r.fights, p)
		r.mu.Unlock()
		if r.stage(p) == reefStageCrewDead {
			r.quest.SetStage(p, reefStageBethelDead)
		}
	case state.lobster != nil && state.lobster == event.NPC:
		state.lobster = nil
		if r.stage(p) == reefStageDiving {
			r.quest.SetStage(p, reefStageDredger2)
			r.ensureSpawns(p)
		}
	default:
		for i, npc := range state.pirates {
			if npc != event.NPC {
				continue
			}
			state.pirates = append(state.pirates[:i], state.pirates[i+1:]...)
			if len(state.pirates) == 0 && r.stage(p) == reefStageKillCrew {
				r.quest.SetStage(p, reefStageCrewDead)
				r.ensureSpawns(p)
			}
			return
		}
	}
}

// handleShipSunk consumes sailing:ship-sunk. The sailing
// payload is an unexported struct {Player, Ship}; the ship
// id and owner are read by reflection (definition.ID,
// boat.OwnerPlayerID). The map form {player, ship:"id"} is
// accepted for tests and any future producer.
func (r *redReef) handleShipSunk(payload any) {
	var p *game.Player
	shipID := ""
	ownerID, hasOwner := 0, false
	if request, ok := payload.(map[string]any); ok {
		p, _ = request["player"].(*game.Player)
		shipID, _ = request["ship"].(string)
	} else if payload != nil {
		value := reflect.ValueOf(payload)
		if value.Kind() == reflect.Pointer && !value.IsNil() {
			value = value.Elem()
		}
		if value.Kind() == reflect.Struct {
			if field := value.FieldByName("Player"); field.IsValid() {
				p, _ = field.Interface().(*game.Player)
			}
			if field := value.FieldByName("Ship"); field.IsValid() &&
				field.Kind() == reflect.Pointer && !field.IsNil() {
				ship := field.Elem()
				if def := ship.FieldByName("definition"); def.IsValid() {
					if id := def.FieldByName("ID"); id.IsValid() {
						shipID = id.String()
					}
				}
				if boat := ship.FieldByName("boat"); boat.IsValid() &&
					boat.Kind() == reflect.Pointer && !boat.IsNil() {
					if owner := boat.Elem().FieldByName("OwnerPlayerID"); owner.IsValid() {
						ownerID, hasOwner = int(owner.Int()), true
					}
				}
			}
		}
	}
	if p == nil || r.stage(p) != reefStageTasked {
		return
	}
	index := -1
	for i, id := range reefPirateShipIDs {
		if id == shipID {
			index = i
		}
	}
	if index < 0 || (hasOwner && ownerID != p.GetIndex()) {
		return
	}
	mask := r.sunkMask(p)
	if mask&(1<<index) != 0 {
		return
	}
	mask |= 1 << index
	r.setSunkMask(p, mask)
	if mask == (1<<len(reefPirateShipIDs))-1 {
		r.rt.startTranscript(p, reefBethelNPC, reefPage, reefShipsSunkVar, nil)
		if r.stage(p) < reefStageShipsSunk {
			r.quest.SetStage(p, reefStageShipsSunk)
		}
	}
	r.ensureSpawns(p)
}

func (r *redReef) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	r.clearSpawns(p)
	r.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			r.ensureSpawns(p)
		}
	})
}

// ---- Bethel ----

func (r *redReef) bethelProcess(actor game.AreaActor) {
	p, ok := actor.(*game.Player)
	if !ok || p == nil || r.stage(p) != reefStageCrewDead {
		return
	}
	state := r.spawnState(p)
	npc := state.bethel
	if npc == nil || !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
		return
	}
	r.mu.Lock()
	fight := r.fights[p]
	if fight == nil {
		fight = &reefBethelFight{}
		r.fights[p] = fight
	}
	r.mu.Unlock()
	fight.ticks++
	maxHP := npc.Definition().Hitpoints()
	if maxHP <= 0 {
		maxHP = 180
	}
	ratio := float64(npc.CurrentHitpoints()) / float64(maxHP)
	switch {
	case fight.phase == 0 && ratio <= 0.66:
		fight.phase = 1
		npc.ForceChat("Let's see if you can handle this!")
		npc.PerformAnimation(reefBethelRampageAnim, 0)
		npc.PerformGraphicInSlot(2, reefBethelRuneGlow, 0, 0)
		return
	case fight.phase == 1 && ratio <= 0.33:
		fight.phase = 2
		if reefWearingDragonScim(p) {
			npc.ForceChat("Nice scimitar! I've got one too!")
		} else {
			npc.ForceChat("I stole this one from a monkey!")
		}
		npc.PerformAnimation(reefBethelRampageAnim, 0)
		npc.PerformGraphicInSlot(2, reefBethelDragonGlow, 0, 0)
		return
	case fight.phase == 2 && !fight.specialUsed && ratio <= 0.2:
		fight.specialUsed = true
		npc.ForceChat(reefSpecialLines[p81RandInt(len(reefSpecialLines))])
		npc.PerformAnimation(reefBethelSpecialAnim, 0)
		npc.PerformGraphicInSlot(2, reefBethelSpecialGfx, 0, 0)
		for _, prayer := range []int{
			game.PrayerProtectFromMagic, game.PrayerProtectFromMissiles,
			game.PrayerProtectFromMelee,
		} {
			game.DeactivatePrayer(p, prayer)
		}
		p.SendMessage("<col=ff3045>Your protection prayers have been disabled!</col>")
		return
	}
	if fight.sweepAt != 0 || fight.ticks%9 != 0 {
		return
	}
	fight.sweepAt = fight.ticks
	npc.ForceChat(reefSweepLines[p81RandInt(len(reefSweepLines))])
	npc.PerformAnimation(reefBethelChargeAnim, 0)
	target := p.Location()
	r.rt.p81Later(p, 2, func() {
		fight.sweepAt = 0
		if !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
			return
		}
		dx, dy := p.Location().X-target.X, p.Location().Y-target.Y
		if dx*dx+dy*dy > 1 {
			p.SendMessage("You dodge out of the way of Bethel's sweep.")
			return
		}
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{
				game.NewHitDamage(18+p81RandInt(10), game.HitMaskRed).SetSource(&npc.Mobile),
				game.NewHitDamage(18+p81RandInt(10), game.HitMaskRed).SetSource(&npc.Mobile),
			})
		}
	})
}

// ---- zones / login ----

func (r *redReef) handleRedRockEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil || r.quest.IsComplete(event.Player) {
		return
	}
	p := event.Player
	if stage := r.stage(p); stage >= reefStageFloopa && stage < reefStageMeetReady {
		r.quest.SetStage(p, reefStageMeetReady)
		r.ensureSpawns(p)
	}
}

func (r *redReef) handleLastLightEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil || r.quest.IsComplete(event.Player) {
		return
	}
	p := event.Player
	if r.stage(p) == reefStageTasked && !p81Flag(p, reefNavalAttr) {
		p81SetFlag(p, reefNavalAttr, true)
		r.rt.startTranscript(p, reefBethelNPC, reefPage, reefApproachVar, nil)
	}
	if r.stage(p) == reefStageShipsSunk {
		r.quest.SetStage(p, reefStageKillCrew)
		p.SendMessage("You disembark at Last Light.")
	}
	r.ensureSpawns(p)
}

func (r *redReef) handleMapSquareChange(event *plugins.PlayerMapSquareChangeEvent) {
	if event == nil || event.Player == nil || r.quest.IsComplete(event.Player) {
		return
	}
	p := event.Player
	if r.stage(p) == reefStageShipsSunk && reefLastLightZone.contains(p.Location()) {
		r.quest.SetStage(p, reefStageKillCrew)
		p.SendMessage("You disembark at Last Light.")
		r.ensureSpawns(p)
	}
}

func (r *redReef) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event.Player == nil || event.Key != "the_red_reef" {
		return
	}
	event.Player.SetAttribute(reefVersionAttr, reefVersion)
	r.ensureSpawns(event.Player)
}

func (r *redReef) migrate(p *game.Player) {
	if p81Attr(p, reefVersionAttr) >= reefVersion {
		return
	}
	if mapped, ok := reefOldStageMap[r.stage(p)]; ok {
		r.quest.SetStage(p, mapped)
	}
	p.SetAttribute(reefVersionAttr, reefVersion)
}

func (r *redReef) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	r.migrate(p)
	if r.sunkMask(p) == 0 {
		if old := p81Attr(p, reefShipsAttr); old > 0 {
			if old >= 2 {
				p.SetAttribute(reefSunkAttr, 3)
			} else {
				p.SetAttribute(reefSunkAttr, 1)
			}
		}
	}
	if r.stage(p) == reefStageTasked && reefPopcount(r.sunkMask(p)) >= 2 {
		r.quest.SetStage(p, reefStageShipsSunk)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(reefPirateShipsBit, reefPopcount(r.sunkMask(p)))
	}
	if r.stage(p) >= reefStageMeetSet {
		r.sendDisplayVarbits(p)
	}
	r.ensureSpawns(p)
	r.rt.refreshQuestList(p, false)
	r.syncDiving(p)
}

// ---- journal ----

func (r *redReef) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= reefStageComplete:
		return []string{
			"<str>Floopa had wandered off from the Great Conch and I found her in the Sacred Grove.</str>",
			"<str>I infiltrated the Red Reef Trading Company and dealt with Black Eye Bethel.</str>",
			"<str>I helped Spencer Brentwood repair his coral dredgers and learned of his plans for the Pearl Bank.</str>",
			"<str>I told Floopa and Elder Raley what I had learned so we can plan our next move.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= reefStageReturn:
		return []string{
			"Spencer wants the Tortugans off the Little Pearl so he can harvest a reef in the Pearl Bank.",
			"I should return to the <col=800000>Great Conch</col> and tell <col=800000>Floopa</col> and",
			"<col=800000>Elder Raley</col> what I have learned.",
		}
	case stage >= reefStageSurface:
		return []string{
			"Spencer revealed that the Red Reef is running out of red coral and that he plans to",
			"harvest a reef in the <col=800000>Pearl Bank</col> near the Little Pearl.",
			"I should report back to <col=800000>Red Rock</col> once I have a plan.",
		}
	case stage >= reefStageDiving:
		if stage == reefStageDiving {
			return []string{
				"<str>I sailed to the Zenith and met Spencer Brentwood.</str>",
				"I am diving on the seabed with <col=800000>Spencer</col>.",
				"I should listen to what he has to say.",
			}
		}
		last := "I should repair the northern <col=800000>coral dredger</col>."
		if stage >= reefStageReportEast {
			last = "I should speak to <col=800000>Spencer</col> at the eastern dredger."
		}
		return []string{
			"I dived to the seabed with <col=800000>Spencer</col> and helped repair the coral dredgers.",
			"A <col=800000>giant lobster</col> appeared while I worked on the northern dredger.",
			last,
		}
	case stage >= reefStageZenith:
		return []string{
			"<str>I dealt with Black Eye Bethel for Theodore Paxton.</str>",
			"Paxton's boss, <col=800000>Spencer Brentwood</col>, has work for me aboard his ship,",
			"the <col=800000>Zenith</col>, somewhere in the middle of the Red Reef.",
		}
	case stage >= reefStageBethelDead:
		return []string{
			"<str>I defeated the pirates and Black Eye Bethel at Last Light.</str>",
			"I should return to <col=800000>Theodore Paxton</col> on <col=800000>Red Rock</col>.",
		}
	case stage >= reefStageCrewDead:
		return []string{
			"<str>I docked at Last Light and defeated the pirates.</str>",
			"I should climb the lighthouse and deal with <col=800000>Black Eye Bethel</col>.",
		}
	case stage >= reefStageKillCrew:
		return []string{
			"<str>The pirate ships were destroyed when I approached Last Light.</str>",
			"I should defeat the <col=800000>pirates</col> on the island.",
		}
	case stage >= reefStageShipsSunk:
		return []string{
			"<str>Theodore Paxton asked me to deal with Black Eye Bethel.</str>",
			"<str>The pirate ships were destroyed when I approached Last Light.</str>",
			"I should dock at <col=800000>Last Light</col> and defeat the pirates.",
		}
	case stage >= reefStageTasked:
		return []string{
			"<str>I infiltrated the Red Reef Trading Company on Red Rock.</str>",
			"I spoke to <col=800000>Theodore Paxton</col>, who asked me to sail to",
			"<col=800000>Last Light</col> to deal with the pirate <col=800000>Black Eye Bethel</col>.",
		}
	case stage >= reefStageMeetSet:
		return []string{
			"<str>The receptionist inspected my credentials and arranged a meeting with Theodore Paxton.</str>",
			"While I wait, I should inspect the <col=800000>display cases</col> around the room.",
			"Then I should speak to <col=800000>Theodore Paxton</col> in his office.",
		}
	case stage >= reefStageMeetReady:
		return []string{
			"<str>Floopa asked me to investigate the Red Reef Trading Company.</str>",
			"I have arrived at <col=800000>Red Rock</col>. I should talk to the",
			"<col=800000>receptionist</col> and offer my services to the company.",
		}
	case stage >= reefStageRedRock, stage >= reefStageFloopa:
		first := "<str>Floopa asked me to investigate the Red Reef Trading Company.</str>"
		if stage >= reefStageFloopa && stage < reefStageRedRock {
			first = "<str>I found Floopa in the Sacred Grove and learned of her past with the Red Reef Trading Company.</str>"
		}
		return []string{
			first,
			"I should sail to <col=800000>Red Rock</col>, west of the Great Conch, and investigate the company.",
		}
	case stage >= reefStageGroveIn:
		return []string{
			"<str>I asked around town and learned Floopa was heading to the Sacred Grove.</str>",
			"<str>Elder Katt let me into the Grove to look for her.</str>",
			"I should find <col=800000>Floopa</col> inside the <col=800000>Sacred Grove</col>.",
		}
	case stage >= reefStageGroveKnown:
		return []string{
			"<str>Elder Raley asked me to find Floopa, who has wandered off.</str>",
			"I asked around town and was told she was heading towards the",
			"<col=800000>Sacred Grove</col> in the middle of the island.",
		}
	case stage >= reefStageStarted:
		return []string{
			"<str>Elder Raley asked me to find Floopa, who has wandered off.</str>",
			"I should ask around town and see if anyone has seen her.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Elder Raley</col>",
		"at his home on the <col=800000>Great Conch</col>.",
		"",
		"I will need level 52 Sailing, level 48 Smithing and to have",
		"completed <col=800000>Troubled Tortugans</col>.",
	}
}

func registerRedReef(rt *runtime, api *plugins.Api) *redReef {
	r := &redReef{
		rt: rt, api: api,
		spawns:      map[*game.Player]*reefSpawns{},
		fights:      map[*game.Player]*reefBethelFight{},
		finaleReady: map[*game.Player]bool{},
		doorBusy:    map[*game.Player]bool{},
	}
	schematic, scroll := reefSchematicItem, reefScrollItem
	r.quest = rt.registerQuest(api, QuestDef{
		Key: "the_red_reef", Name: reefPage,
		VarpID: reefVarp, HasVarp: true,
		VarbitID: reefVarbit, HasVarbit: true,
		StartedValue:       intPtr(reefStageStarted),
		CompletionValue:    intPtr(reefStageComplete),
		QuestPoints:        2,
		CompletionJingleID: intPtr(154),
		ScrollItemID:       &scroll,
		XPRewards: []XPReward{
			{SkillID: game.SkillSailing, Amount: reefSailingXP, Label: "Sailing"},
			{SkillID: game.SkillSmithing, Amount: reefSmithingXP, Label: "Smithing"},
		},
		RewardItemID:    &schematic,
		RewardItemLabel: "Bosun's Workbench Schematic",
		OtherRewards:    []string{"Great Conch Sacred Grove", "Access"},
		RewardOrder:     []string{"other", "item", "xp"},
		BuildJournal:    r.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillSailing, reefSailingXP)
			p.Skills().AddExperiences(game.SkillSmithing, reefSmithingXP)
		},
	})
	api.PersistAttribute(reefDisplayAttr, 0)
	api.PersistAttribute(reefShipsAttr, 0)
	api.PersistAttribute(reefSunkAttr, 0)
	api.PersistAttribute(reefNavalAttr, false)
	api.PersistAttribute(reefVersionAttr, 0)
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", r.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", r.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", r.handleLine)
	api.OnCustomEvent("quest:stage-changed", r.handleStageChanged)
	api.OnObjectInteraction(r.handleObjectInteraction)
	api.OnNpcDeath(r.handleNpcDeath)
	api.OnPlayerDeath(r.handlePlayerDeath)
	api.OnCustomEvent("sailing:ship-sunk", r.handleShipSunk)
	api.OnZoneEnter(reefRedRockZone.pluginZone(), r.handleRedRockEnter)
	api.OnZoneEnter(reefLastLightZone.pluginZone(), r.handleLastLightEnter)
	api.OnPlayerMapSquareChange(r.handleMapSquareChange)
	area := game.NewArea("RedReefBethelArea", []game.Boundary{
		game.NewBoundary(2855, 2870, 2318, 2332, 2),
	})
	area.ProcessHook = r.bethelProcess
	api.RegisterArea(area)
	api.OnPlayerLogin(r.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			r.clearSpawns(event.Player)
		}
	})
	return r
}
