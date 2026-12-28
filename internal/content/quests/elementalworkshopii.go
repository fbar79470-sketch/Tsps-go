package quests

import (
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Elemental Workshop II (members), ported from
// ElementalWorkshopII.Quest.js (1,367 lines).
//
// Every word comes from the "Elemental Workshop II"
// transcript page; the quest has no NPC index entry, so
// object/item interactions start the variants through
// startTranscript with the jig cart (5221) as a
// chatheadless sentinel — none of the variants speak NPC
// lines.
//
// Stages (varbit 2639 "elemental_quest_2_main" on varp
// 896 "elemental_quest_2_bits"): 0 not started, 1 beaten
// book taken, 2 book read, 3 scroll read (key revealed),
// 4 key taken, 5 hatch open, 6 schematics taken, 7 crane
// claw repaired, 8 junction pipes connected, 9 workshop
// repairs complete, 10 primed bar, 11 mind bar, 12
// complete. The stage values 1-4 follow OSRS; 5-12 split
// the reference's single "making the helm" range. The
// cache's QUEST_STATUS_GET completes varbit 2639 at 11
// (DB column 19), so the durable mind-bar stage 11 is
// sent as 10 and the completed stage 12 as 11. Sub-state
// is persisted in attributes and mirrored to the real
// varbits on varps 896/897 with the values the OSRS quest
// helper reads (verified against Jagex gamevals):
// jig_state 1 placed / 2 hot / 3 flat hot / 4 cool flat /
// 5 dry; jig_pos 0 crane / 1 press / 2 tank / 3 wind
// tunnel; fire_pos 0 raised / 1 lowered / 2 above lava /
// 3 in lava; fire_state 1 repaired, 2 holding bar, 3
// holding hot bar; pipe states 5/6/13 = junction box
// solved; water_door 0-8 grabber/door combinations;
// air_cog1 small / air_cog2 medium / air_cog3 large;
// mind_jig 1 placed / 2 mind bar.
//
// Object ids were confirmed against the cache loc dump
// (elem2_* gamevals) and ObjectIdentifiers. The multiloc
// parents the cache leaves nameless (3413 hatch, 18593
// boiler, 3414 broken piping, 3429/18721/18722 wind pins,
// 18725 extractor gun) are named constants here, as
// ElementalWorkshopI does for its unnamed ids.
//
// Source: OSRS Wiki "Elemental Workshop II", its quick
// guide and transcript. Rewards per the wiki: 1 Quest
// point, 7,500 Crafting and 7,500 Smithing XP, and the
// ability to make elemental mind equipment.
//
// Gaps / approximations (upstream's own, kept):
//   - The junction box's pipe interface is client-side in
//     OSRS; this server cannot read it, so each "Open" of
//     the box connects the next correct pair (pipe states
//     5, 6, 13) and the third open plays the transcript's
//     "I hope I got that right."
//   - Elemental metal on the workbench is claimed first
//     by ElementalWorkshopI's handler (registered
//     earlier), which yields while this quest needs the
//     crane claw (its ew2NeedsCraneClaw reads stage 6 and
//     the jig attribute below); making the claw also
//     hangs off using the crane schematic on the
//     workbench. The metal-on-workbench path is handled
//     too, defensively.
//   - The wind tunnel pins and the old crane sit in
//     blocking scenery, so a route assist sends the use
//     to the player's own tile when they are already
//     beside the footprint (the walk-to reach check
//     rejects every adjacent tile); the workshop stairs
//     are claimed through the ladders:climb event so the
//     generic mapper cannot guess wrong.
//   - The beaten book interface and the extractor
//     cutscene/models are not shown; reading the
//     book/scroll has no transcript of its own, so the
//     search variant's own message lines are reused and
//     the stage advances. The fan dries the bar instantly
//     instead of on a timer. Random crate contents are
//     rolled once per player.
//   - Mind shield smithing is supported only for item
//     use after completion with the slashed book alone.
//
// Go seams named: the jig cart is a plain onNpcInteraction
// upstream; Go has no plain form, so the cart ids are
// claimed by OnNpcClick for click types 1-5 and the
// handler re-checks the clicked option. The mind-shield
// session's teleport-serial guard has no Go equivalent;
// location, movement queue and force-movement stand in
// for it. The startup cart spawn reads the online NPC
// list through the runtime seam (nil = spawn blindly,
// upstream's no-world reading).

const (
	ew2Page      = "Elemental Workshop II"
	ew2StartHook = "quest:elemental-workshop-ii:start"
	ew2Varp      = 896 // elemental_quest_2_bits

	// Sub-state varbits (varp 896/897, element/machine
	// states the client renders from).
	ew2VarbitMain       = 2639 // elemental_quest_2_main (5 bits)
	ew2VarbitHideKey    = 2640
	ew2VarbitHatch      = 2641
	ew2VarbitJigPos     = 2642
	ew2VarbitJigState   = 2643
	ew2VarbitFireState  = 2644
	ew2VarbitFirePos    = 2645
	ew2VarbitPipe1      = 2646
	ew2VarbitPipe2      = 2647
	ew2VarbitPipe3      = 2648
	ew2VarbitWaterState = 2650
	ew2VarbitValve1     = 2651
	ew2VarbitValve2     = 2652
	ew2VarbitWaterDoor  = 2653
	ew2VarbitWaterLevel = 2654
	ew2VarbitCog1       = 2655
	ew2VarbitCog2       = 2656
	ew2VarbitCog3       = 2657
	ew2VarbitAirState   = 2659
	ew2VarbitFanState   = 2660
	ew2VarbitMindJig    = 2662
	ew2VarbitEarthFixed = 2663
	ew2VarbitBoxState   = 2664

	ew2StageStarted    = 1
	ew2StageBookRead   = 2
	ew2StageScrollRead = 3
	ew2StageKeyTaken   = 4
	ew2StageHatchOpen  = 5
	ew2StageSchematics = 6
	ew2StageCrane      = 7
	ew2StageJunction   = 8
	ew2StageRepairs    = 9
	ew2StagePrimedBar  = 10
	ew2StageMindBar    = 11
	ew2StageComplete   = 12
	ew2WireComplete    = 11 // the cache's completion threshold for varbit 2639

	ew2BeatenBook      = 9717
	ew2Scroll          = 9721
	ew2Key             = 9722
	ew2CraneSchematic  = 9718
	ew2LeverSchematic  = 9719
	ew2CraneClaw       = 9720
	ew2Pipe            = 9723
	ew2LargeCog        = 9724
	ew2MediumCog       = 9725
	ew2SmallCog        = 9726
	ew2PrimedBar       = 9727
	ew2PrimedMindBar   = 9728
	ew2SlashedBook     = 9715
	ew2MindShield      = 9731
	ew2MindHelmet      = 9733
	ew2ElementalMetal  = 2893
	ew2Hammer          = 2347
	ew2MindSmithTicks  = 4
	ew2MindSmithLevel  = 30
	ew2SmithingAnim    = 898  // seq human_smithing
	ew2SmithingSound   = 3790 // Sound.SMITHING
	ew2TranscriptNPC   = 5221 // JIG_CART, chathead sentinel
	ew2Bookcase        = 17382
	ew2Workbench       = 3402
	ew2SchematicCrate  = 18711
	ew2Boiler          = 18593 // elemental_workshop_2_boiler_multi (nameless parent)
	ew2BoilerForKey    = 18594 // MACHINERY_4, the Search version
	ew2Hatch           = 3413  // elem2_stairs_door (nameless parent -> 18595/18596/18597)
	ew2PipeRepair      = 3414  // elemental_piping_blue_broken_multi (nameless parent)
	ew2Piping          = 18650
	ew2OldCrane        = 18638 // the placed crane base
	ew2FireLeverRotate = 18621 // south-east
	ew2FireLeverRaise  = 18622 // south-west
	ew2CartLever       = 18620 // by the yellow sign
	ew2PressLever      = 18640
	ew2JunctionBox     = 18641
	ew2ValveWest       = 18646
	ew2ValveEast       = 18647
	ew2TankDoorLever   = 18648
	ew2Corkscrew       = 18649
	ew2FanLever        = 18663
	ew2PinHigh         = 18722 // elem2_wind_pin_high_multi, small cog (nameless parent)
	ew2PinLow          = 3429  // elem2_wind_pin_low_multi, medium cog (nameless parent)
	ew2PinLeft         = 18721 // elem2_wind_pin_left_multi, large cog (nameless parent)
	ew2Pin             = 18664
	ew2Pin2            = 18665
	ew2Pin3            = 18666
	ew2ExtractorHat    = 18690
	ew2ExtractorHat2   = 18691
	ew2ExtractorGun    = 18725 // elem_extractor_gun, the placed nameless parent
	ew2ExtractorGun2   = 18693
	ew2ExtractorGun3   = 18694
	ew2ExtractorGun4   = 18695
	ew2StairsUpMachine = 18598
	ew2StairwellDown   = 18597
	ew2StairsUpBase    = 18599
	ew2GantryStairs    = 18610
	ew2GantryStairsTop = 18611

	ew2FlagsAttr  = "quest.elemental_workshop_ii.flags"
	ew2JigAttr    = "quest.elemental_workshop_ii.jig"
	ew2WaterAttr  = "quest.elemental_workshop_ii.water"
	ew2AirAttr    = "quest.elemental_workshop_ii.air"
	ew2PipesAttr  = "quest.elemental_workshop_ii.pipes"
	ew2MindAttr   = "quest.elemental_workshop_ii.mind"
	ew2CratesAttr = "quest.elemental_workshop_ii.crates"

	ew2FlagKeyRevealed     = 1 << 0
	ew2FlagHatchOpen       = 1 << 1
	ew2FlagPipeRepaired    = 1 << 2
	ew2FlagMachineFixed    = 1 << 3
	ew2FlagBookTaken       = 1 << 4
	ew2FlagCraneSchemTaken = 1 << 5
	ew2FlagLeverSchemTaken = 1 << 6
	ew2FlagCraneSchemRead  = 1 << 7
	ew2FlagLeverSchemRead  = 1 << 8
	ew2CrateVariant        = "into-the-workshop-searching-crates"
)

// Cache tile facts from the loc dump: the hatch sits at
// 2719,9890 (2x2); the stairs back up from the machine
// floor at 1953,5154 (2x2); the stairwell down at
// 1948,5158.
var (
	ew2HatchArrival    = game.Location{X: 2719, Y: 9892, Z: 0}
	ew2MachineArrival  = game.Location{X: 1954, Y: 5156, Z: 2}
	ew2BasementArrival = game.Location{X: 1948, Y: 5161, Z: 0}
	ew2CartTile        = game.Location{X: 1954, Y: 5147, Z: 2}

	ew2CartNPCs = map[int]bool{
		5221: true, // empty
		5222: true, // bar
		5223: true, // hot bar
		5224: true, // flat hot bar
		5225: true, // flat bar
		5226: true, // flat dry bar
	}
	ew2CrateIDs      = []int{18612, 18613, 18614, 18615, 18616, 18617, 18618, 18619}
	ew2BoilerIDs     = map[int]bool{ew2Boiler: true, ew2BoilerForKey: true}
	ew2HatchIDs      = map[int]bool{ew2Hatch: true, 18595: true, 18596: true}
	ew2PipeRepairIDs = map[int]bool{ew2PipeRepair: true, ew2Piping: true}
	ew2PinIDs        = map[int]bool{
		ew2PinHigh: true, ew2PinLow: true, ew2PinLeft: true,
		ew2Pin: true, ew2Pin2: true, ew2Pin3: true,
	}
	// The wind tunnel pins and the crane's 5x5 base have
	// no walkable tile of their own, and every adjacent
	// tile fails the walk-to reach check for item use
	// ("I can't reach that!").
	ew2RouteAssistIDs = func() map[int]bool {
		ids := map[int]bool{ew2OldCrane: true, ew2PipeRepair: true}
		for id := range ew2PinIDs {
			ids[id] = true
		}
		return ids
	}()
	ew2ExtractorHatIDs = map[int]bool{ew2ExtractorHat: true, ew2ExtractorHat2: true}
	ew2ExtractorGunIDs = map[int]bool{
		ew2ExtractorGun: true, ew2ExtractorGun2: true,
		ew2ExtractorGun3: true, ew2ExtractorGun4: true,
	}
	ew2PipeSolved    = [3]int{5, 6, 13}
	ew2CrateKinds    = [4]string{"small", "medium", "large", "pipe"}
	ew2CrateItemKind = map[string]int{
		"small": ew2SmallCog, "medium": ew2MediumCog,
		"large": ew2LargeCog, "pipe": ew2Pipe,
	}
	ew2CrateConditionKind = map[string]string{
		"e_gMjZ": "empty", "HYdl-l": "small", "ZfYdtR": "medium",
		"joNrup": "large", "nKU0jz": "pipe",
	}
	ew2FullConditions  = map[string]bool{"dYjmbW": true, "jD15zv": true, "RmGHpD": true}
	ew2SpaceConditions = map[string]bool{"aUvF_N": true, "Dm7-Ht": true, "aGHkSR": true}
)

type ew2PinLayout struct {
	field   int // 0 cog1, 1 cog2, 2 cog3
	value   int
	itemID  int
	variant string
}

var ew2PinLayouts = map[int]ew2PinLayout{
	ew2PinHigh: {0, 1, ew2SmallCog, "into-the-workshop-placing-cogs-on-the-shafts-small"},
	ew2Pin2:    {0, 1, ew2SmallCog, "into-the-workshop-placing-cogs-on-the-shafts-small"},
	ew2PinLow:  {1, 2, ew2MediumCog, "into-the-workshop-placing-cogs-on-the-shafts-medium"},
	ew2Pin:     {1, 2, ew2MediumCog, "into-the-workshop-placing-cogs-on-the-shafts-medium"},
	ew2PinLeft: {2, 3, ew2LargeCog, "into-the-workshop-placing-cogs-on-the-shafts-large"},
	ew2Pin3:    {2, 3, ew2LargeCog, "into-the-workshop-placing-cogs-on-the-shafts-large"},
}

// ew2WireStage maps a durable stage to the wire value:
// durable stages 11/12 are the post-bar split; the wire
// completes at 11.
func ew2WireStage(value int) int {
	if value >= ew2StageComplete {
		return ew2WireComplete
	}
	if value >= ew2StageMindBar {
		return ew2StageMindBar - 1
	}
	return value
}

type elementalWorkshopII struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// crateSearch is the search-in-progress branch for
	// the crate conditions (never persisted).
	crateSearch map[*game.Player]string
	// shieldSmithing marks a running mind-shield session.
	shieldSmithing map[*game.Player]bool
}

func (e *elementalWorkshopII) flags(p *game.Player) int { return p81Attr(p, ew2FlagsAttr) }

func (e *elementalWorkshopII) hasFlag(p *game.Player, bit int) bool {
	return e.flags(p)&bit != 0
}

func (e *elementalWorkshopII) setFlag(p *game.Player, bit int) {
	p.SetAttribute(ew2FlagsAttr, e.flags(p)|bit)
}

func (e *elementalWorkshopII) stage(p *game.Player) int { return e.quest.GetStage(p) }

func (e *elementalWorkshopII) setStageAtLeast(p *game.Player, value int) {
	if e.stage(p) < value {
		e.quest.SetStage(p, value)
	}
}

type ew2Jig struct{ position, state, firePos, fireState int }

func (e *elementalWorkshopII) jigState(p *game.Player) ew2Jig {
	value := p81Attr(p, ew2JigAttr)
	return ew2Jig{
		position: value & 3, state: (value >> 2) & 7,
		firePos: (value >> 5) & 3, fireState: (value >> 7) & 3,
	}
}

func (e *elementalWorkshopII) setJigState(p *game.Player, next ew2Jig) {
	p.SetAttribute(ew2JigAttr,
		(next.position&3)|((next.state&7)<<2)|((next.firePos&3)<<5)|((next.fireState&3)<<7))
	e.syncVarbits(p)
}

type ew2Water struct{ door, level, valveWest, valveEast int }

func (e *elementalWorkshopII) waterState(p *game.Player) ew2Water {
	value := p81Attr(p, ew2WaterAttr)
	return ew2Water{
		door: value & 15, level: (value >> 4) & 1,
		valveWest: (value >> 5) & 1, valveEast: (value >> 6) & 1,
	}
}

func (e *elementalWorkshopII) setWaterState(p *game.Player, next ew2Water) {
	p.SetAttribute(ew2WaterAttr,
		(next.door&15)|((next.level&1)<<4)|((next.valveWest&1)<<5)|((next.valveEast&1)<<6))
	e.syncVarbits(p)
}

type ew2Air struct{ cog1, cog2, cog3, machine, fan int }

func (e *elementalWorkshopII) airState(p *game.Player) ew2Air {
	value := p81Attr(p, ew2AirAttr)
	return ew2Air{
		cog1: value & 3, cog2: (value >> 2) & 3, cog3: (value >> 4) & 3,
		machine: (value >> 6) & 1, fan: (value >> 7) & 3,
	}
}

func (e *elementalWorkshopII) setAirState(p *game.Player, next ew2Air) {
	p.SetAttribute(ew2AirAttr,
		(next.cog1&3)|((next.cog2&3)<<2)|((next.cog3&3)<<4)|
			((next.machine&1)<<6)|((next.fan&3)<<7))
	e.syncVarbits(p)
}

type ew2Pipes struct{ p1, p2, p3 int }

func (e *elementalWorkshopII) pipeState(p *game.Player) ew2Pipes {
	value := p81Attr(p, ew2PipesAttr)
	return ew2Pipes{p1: value & 15, p2: (value >> 4) & 15, p3: (value >> 8) & 15}
}

func (e *elementalWorkshopII) setPipeState(p *game.Player, next ew2Pipes) {
	p.SetAttribute(ew2PipesAttr, (next.p1&15)|((next.p2&15)<<4)|((next.p3&15)<<8))
	e.syncVarbits(p)
}

func (e *elementalWorkshopII) mindState(p *game.Player) int { return p81Attr(p, ew2MindAttr) }

func (e *elementalWorkshopII) setMindState(p *game.Player, value int) {
	p.SetAttribute(ew2MindAttr, value&3)
	e.syncVarbits(p)
}

func ew2CogsCorrect(air ew2Air) bool {
	return air.cog1 == 1 && air.cog2 == 2 && air.cog3 == 3
}

func (e *elementalWorkshopII) pipesSorted(p *game.Player) bool {
	pipes := e.pipeState(p)
	return pipes.p1 == ew2PipeSolved[0] && pipes.p2 == ew2PipeSolved[1] &&
		pipes.p3 == ew2PipeSolved[2]
}

func (e *elementalWorkshopII) repairsComplete(p *game.Player) bool {
	return e.jigState(p).fireState >= 1 && e.pipesSorted(p) &&
		e.hasFlag(p, ew2FlagPipeRepaired) && ew2CogsCorrect(e.airState(p))
}

// syncVarbits mirrors every persisted sub-state to its
// cache varbit (also used on login).
func (e *elementalWorkshopII) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	f := e.flags(p)
	jig := e.jigState(p)
	water := e.waterState(p)
	air := e.airState(p)
	pipes := e.pipeState(p)
	send := func(id, value int) { sender.SendVarbit(id, value) }
	bit := func(cond bool) int {
		if cond {
			return 1
		}
		return 0
	}
	send(ew2VarbitMain, ew2WireStage(e.stage(p)))
	send(ew2VarbitHideKey, bit(e.hasFlag(p, ew2FlagKeyRevealed)))
	send(ew2VarbitHatch, bit(e.hasFlag(p, ew2FlagHatchOpen)))
	send(ew2VarbitWaterState, bit(e.hasFlag(p, ew2FlagPipeRepaired)))
	send(ew2VarbitEarthFixed, bit(e.hasFlag(p, ew2FlagMachineFixed)))
	box := 0
	if f&ew2FlagBookTaken != 0 {
		box = 2
	}
	send(ew2VarbitBoxState, box)
	send(ew2VarbitJigPos, jig.position)
	send(ew2VarbitJigState, jig.state)
	send(ew2VarbitFireState, jig.fireState)
	send(ew2VarbitFirePos, jig.firePos)
	send(ew2VarbitWaterDoor, water.door)
	send(ew2VarbitWaterLevel, water.level)
	send(ew2VarbitValve1, water.valveWest)
	send(ew2VarbitValve2, water.valveEast)
	send(ew2VarbitCog1, air.cog1)
	send(ew2VarbitCog2, air.cog2)
	send(ew2VarbitCog3, air.cog3)
	send(ew2VarbitAirState, air.machine)
	send(ew2VarbitFanState, air.fan)
	send(ew2VarbitPipe1, pipes.p1)
	send(ew2VarbitPipe2, pipes.p2)
	send(ew2VarbitPipe3, pipes.p3)
	send(ew2VarbitMindJig, e.mindState(p))
}

// play plays a wiki variant of this quest's page; the
// cart is only a chathead placeholder.
func (e *elementalWorkshopII) play(p *game.Player, variant string) bool {
	return e.rt.startTranscript(p, ew2TranscriptNPC, ew2Page, variant, nil)
}

func ew2RequireSpace(p *game.Player, slots int) bool {
	if p81FreeSlots(p) >= slots {
		return true
	}
	p.SendMessage("You don't have enough space in your inventory.")
	return false
}

// ---- starting off ----

func (e *elementalWorkshopII) searchBookcase(p *game.Player) {
	if e.stage(p) >= ew2StageStarted {
		if !p81Has(p, ew2BeatenBook, 1) {
			if !ew2RequireSpace(p, 1) {
				return
			}
			p81Give(p, ew2BeatenBook, 1)
			p.SendMessage("You find an old-looking book.") // transcript step 0RUHhz
			return
		}
		p.SendMessage("You search the bookcase but find nothing of interest.")
		return
	}
	if !k132aQuestComplete(e.rt, p, "elemental_workshop_i") {
		p.SendMessage("You must have completed Elemental Workshop I before you can start this quest.")
		return
	}
	if !ew2RequireSpace(p, 2) {
		return
	}
	e.play(p, "starting-out-searching-the-bookcase")
}

func (e *elementalWorkshopII) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ew2TranscriptNPC || event.Hook != ew2StartHook {
		return
	}
	p := event.Player
	if e.stage(p) != 0 {
		return
	}
	p81Give(p, ew2BeatenBook, 1)
	p81Give(p, ew2Scroll, 1)
	e.setFlag(p, ew2FlagBookTaken)
	e.setStageAtLeast(p, ew2StageStarted)
	e.syncVarbits(p)
}

func (e *elementalWorkshopII) readBeatenBook(p *game.Player) {
	if e.stage(p) == 0 {
		return
	}
	if e.stage(p) == ew2StageStarted {
		p.SendMessage("The book has two parts: an introduction and an instruction section.") // 7UpB8g
		p.SendMessage("You flip the book open to the introduction and start reading.")       // zmWbaO
		e.setStageAtLeast(p, ew2StageBookRead)
	}
	if e.stage(p) <= ew2StageBookRead && !p81Has(p, ew2Scroll, 1) && ew2RequireSpace(p, 1) {
		p81Give(p, ew2Scroll, 1)
		p.SendMessage("You find a slip of paper that has been used for a bookmark. You put it in your pack to study later.") // AKqEG4
	}
}

func (e *elementalWorkshopII) readScroll(p *game.Player) {
	if e.stage(p) != ew2StageBookRead {
		return
	}
	e.setFlag(p, ew2FlagKeyRevealed)
	e.setStageAtLeast(p, ew2StageScrollRead)
	e.syncVarbits(p)
}

func (e *elementalWorkshopII) readCraneSchematic(p *game.Player) {
	if !p81Has(p, ew2CraneSchematic, 1) && !e.hasFlag(p, ew2FlagCraneSchemTaken) {
		return
	}
	e.setFlag(p, ew2FlagCraneSchemRead)
	e.play(p, "into-the-workshop-reading-the-crane-schematic")
}

func (e *elementalWorkshopII) readLeverSchematic(p *game.Player) {
	if !p81Has(p, ew2LeverSchematic, 1) && !e.hasFlag(p, ew2FlagLeverSchemTaken) {
		return
	}
	e.setFlag(p, ew2FlagLeverSchemRead)
}

// ---- the second key and the hatch (EW1 first sublevel) ----

func (e *elementalWorkshopII) searchMachinery(p *game.Player) {
	if e.stage(p) < ew2StageScrollRead {
		return
	}
	if p81Has(p, ew2Key, 1) || e.hasFlag(p, ew2FlagHatchOpen) {
		return
	}
	if !ew2RequireSpace(p, 1) {
		return
	}
	p81Give(p, ew2Key, 1)
	e.setStageAtLeast(p, ew2StageKeyTaken)
	e.play(p, "into-the-workshop-searching-machinery-for-the-key")
}

func (e *elementalWorkshopII) unlockHatch(p *game.Player) bool {
	if e.hasFlag(p, ew2FlagHatchOpen) {
		return false
	}
	if !p81Has(p, ew2Key, 1) {
		return false
	}
	e.setFlag(p, ew2FlagHatchOpen)
	e.setStageAtLeast(p, ew2StageHatchOpen)
	e.syncVarbits(p)
	e.play(p, "into-the-workshop-unlocking-the-hatch")
	return true
}

func (e *elementalWorkshopII) climbStairs(p *game.Player, destination game.Location, message string) {
	p.SendMessage(message)
	p81Move(p, destination)
}

// climbTile is the gantry stairs' clicked tile one plane
// up/down (they are placed twice: 1949,5149 and
// 1958,5159).
func ew2ClimbTile(object plugins.GameObject, fallbackX, fallbackY, z int) game.Location {
	if object != nil {
		loc := object.Location()
		return game.Location{X: loc.X, Y: loc.Y, Z: z}
	}
	return game.Location{X: fallbackX, Y: fallbackY, Z: z}
}

// claimClimb answers ladders:climb: the workshop's stairs
// are all two-way dungeon connections, so the generic
// Ladders mapper guesses wrong. Claim the click and hand
// it the explicit destination instead.
func (e *elementalWorkshopII) claimClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	var eventName string
	var destination game.Location
	switch request.ObjectID {
	case ew2StairsUpMachine:
		eventName, destination = "ladders:climbUp", ew2HatchArrival
	case ew2StairwellDown:
		eventName, destination = "ladders:climbDown", ew2BasementArrival
	case ew2StairsUpBase:
		eventName, destination = "ladders:climbUp", game.Location{X: 1948, Y: 5157, Z: 2}
	case ew2GantryStairs:
		eventName, destination = "ladders:climbUp", ew2ClimbTile(request.Object, 1949, 5149, 3)
	case ew2GantryStairsTop:
		eventName, destination = "ladders:climbDown", ew2ClimbTile(request.Object, 1949, 5149, 2)
	default:
		return
	}
	request.Handled = true
	e.api.EmitCustomEvent(eventName, &ladders.ClimbEvent{
		Player: request.Player, Object: request.Object, Destination: &destination,
	})
}

// ---- schematics, the crane and the claw ----

func (e *elementalWorkshopII) takeSchematicChoice(p *game.Player) {
	if !ew2RequireSpace(p, 1) {
		return
	}
	e.play(p, "into-the-workshop-schematic-crate")
}

func (e *elementalWorkshopII) grantSchematic(p *game.Player, itemID, takenFlag int) {
	if !p81Has(p, itemID, 1) && ew2RequireSpace(p, 1) {
		p81Give(p, itemID, 1)
	}
	if p81Has(p, itemID, 1) {
		e.setFlag(p, takenFlag)
	}
	if e.hasFlag(p, ew2FlagCraneSchemTaken) && e.hasFlag(p, ew2FlagLeverSchemTaken) {
		e.setStageAtLeast(p, ew2StageSchematics)
	}
}

func (e *elementalWorkshopII) startClawChoice(p *game.Player) {
	if p81Has(p, ew2CraneClaw, 1) || e.jigState(p).fireState >= 1 {
		return
	}
	if !p81Has(p, ew2ElementalMetal, 1) {
		p.SendMessage("You need an elemental metal bar to make a crane claw.")
		return
	}
	if !p81Has(p, ew2Hammer, 1) {
		p.SendMessage("You need a hammer to work the metal.")
		return
	}
	e.play(p, "into-the-workshop-making-an-elemental-claw")
}

func (e *elementalWorkshopII) craftCraneClaw(p *game.Player) {
	if !p81Has(p, ew2ElementalMetal, 1) {
		return
	}
	p81Delete(p, ew2ElementalMetal, 1)
	p81Give(p, ew2CraneClaw, 1)
}

func (e *elementalWorkshopII) repairCrane(p *game.Player) {
	jig := e.jigState(p)
	if jig.fireState >= 1 || !p81Has(p, ew2CraneClaw, 1) {
		return
	}
	if jig.firePos != 1 {
		return // the wiki says lower the crane before replacing the claw
	}
	p81Delete(p, ew2CraneClaw, 1)
	jig.fireState = 1
	e.setJigState(p, jig)
	e.setStageAtLeast(p, ew2StageCrane)
	e.play(p, "into-the-workshop-repairing-the-claw")
}

func (e *elementalWorkshopII) moveCrane(p *game.Player) {
	jig := e.jigState(p)
	switch jig.firePos {
	case 0:
		jig.firePos = 1
	case 1:
		jig.firePos = 0
		if jig.fireState == 1 && jig.state == 1 {
			jig.fireState = 2 // picked the cold bar off the jig
			jig.state = 0
		} else if jig.fireState == 3 {
			jig.fireState = 1 // deposited the hot bar back on the jig
			jig.state = 2
		}
	case 2:
		jig.firePos = 3
	case 3:
		jig.firePos = 2
		if jig.fireState == 2 {
			jig.fireState = 3 // heated in the lava
		}
	}
	e.setJigState(p, jig)
}

func (e *elementalWorkshopII) rotateCrane(p *game.Player) {
	jig := e.jigState(p)
	if jig.firePos == 1 || jig.firePos == 3 {
		e.play(p, "into-the-workshop-rotating-the-claw-while-the-arm-is-down")
		return
	}
	if jig.firePos == 0 {
		jig.firePos = 2
	} else {
		jig.firePos = 0
	}
	e.setJigState(p, jig)
}

// ---- junction box, piping and cogs ----

func (e *elementalWorkshopII) openJunctionBox(p *game.Player) {
	if e.pipesSorted(p) {
		return
	}
	pipes := e.pipeState(p)
	switch {
	case pipes.p1 != ew2PipeSolved[0]:
		pipes.p1 = ew2PipeSolved[0]
	case pipes.p2 != ew2PipeSolved[1]:
		pipes.p2 = ew2PipeSolved[1]
	default:
		pipes.p3 = ew2PipeSolved[2]
	}
	e.setPipeState(p, pipes)
	if e.pipesSorted(p) {
		e.setStageAtLeast(p, ew2StageJunction)
		e.play(p, "into-the-workshop-connecting-the-junction-box-pipes")
	}
}

func ew2CrateIndex(objectID int) (int, bool) {
	for i, id := range ew2CrateIDs {
		if id == objectID {
			return i, true
		}
	}
	return 0, false
}

func (e *elementalWorkshopII) searchCrate(p *game.Player, objectID int) {
	index, ok := ew2CrateIndex(objectID)
	if !ok {
		return
	}
	schematicsTaken := (e.hasFlag(p, ew2FlagCraneSchemTaken) || p81Has(p, ew2CraneSchematic, 1)) &&
		(e.hasFlag(p, ew2FlagLeverSchemTaken) || p81Has(p, ew2LeverSchematic, 1))
	kind := "empty"
	if schematicsTaken {
		crateMap := e.crateMap(p)
		for slot := 0; slot < len(ew2CrateKinds); slot++ {
			if crateMap[slot] != index {
				continue
			}
			if candidate := ew2CrateKinds[slot]; e.canGiveCrateItem(p, candidate) {
				kind = candidate
			}
			break
		}
	}
	if kind != "empty" {
		if !ew2RequireSpace(p, 1) {
			return
		}
		p81Give(p, ew2CrateItemKind[kind], 1)
	}
	e.crateSearch[p] = kind
	e.play(p, ew2CrateVariant)
}

func (e *elementalWorkshopII) canGiveCrateItem(p *game.Player, kind string) bool {
	air := e.airState(p)
	switch kind {
	case "small":
		return !p81Has(p, ew2SmallCog, 1) && air.cog1 != 1
	case "medium":
		return !p81Has(p, ew2MediumCog, 1) && air.cog2 != 2
	case "large":
		return !p81Has(p, ew2LargeCog, 1) && air.cog3 != 3
	}
	return !p81Has(p, ew2Pipe, 1) && !e.hasFlag(p, ew2FlagPipeRepaired)
}

func (e *elementalWorkshopII) crateMap(p *game.Player) [4]int {
	packed := p81Attr(p, ew2CratesAttr)
	if packed == 0 {
		order := make([]int, len(ew2CrateIDs))
		for i := range order {
			order[i] = i
		}
		for i := len(order) - 1; i > 0; i-- {
			j := p81RandInt(i + 1)
			order[i], order[j] = order[j], order[i]
		}
		packed = order[0] | (order[1] << 3) | (order[2] << 6) | (order[3] << 9)
		p.SetAttribute(ew2CratesAttr, packed)
	}
	return [4]int{packed & 7, (packed >> 3) & 7, (packed >> 6) & 7, (packed >> 9) & 7}
}

func (e *elementalWorkshopII) repairPiping(p *game.Player) {
	if e.hasFlag(p, ew2FlagPipeRepaired) || !p81Has(p, ew2Pipe, 1) {
		return
	}
	p81Delete(p, ew2Pipe, 1)
	e.setFlag(p, ew2FlagPipeRepaired)
	e.syncVarbits(p)
	e.play(p, "into-the-workshop-repairing-piping")
	if e.repairsComplete(p) {
		e.setFlag(p, ew2FlagMachineFixed)
		e.setStageAtLeast(p, ew2StageRepairs)
		e.syncVarbits(p)
	}
}

func (e *elementalWorkshopII) placeCog(p *game.Player, objectID, itemID int) {
	layout, ok := ew2PinLayouts[objectID]
	if !ok {
		return
	}
	air := e.airState(p)
	if air.machine != 0 {
		e.play(p, "into-the-workshop-trying-to-remove-a-cog-while-the-fan-is-on")
		return
	}
	if itemID != layout.itemID {
		p.SendMessage("The cog doesn't seem to fit.")
		return
	}
	cogs := [3]int{air.cog1, air.cog2, air.cog3}
	if cogs[layout.field] == layout.value {
		p.SendMessage("You have already placed a cog here.")
		return
	}
	p81Delete(p, itemID, 1)
	cogs[layout.field] = layout.value
	air.cog1, air.cog2, air.cog3 = cogs[0], cogs[1], cogs[2]
	e.setAirState(p, air)
	e.play(p, layout.variant)
	if e.repairsComplete(p) {
		e.setFlag(p, ew2FlagMachineFixed)
		e.setStageAtLeast(p, ew2StageRepairs)
		e.syncVarbits(p)
	}
}

// ---- priming a bar (jig cart, press, water tank, fan) ----

func (e *elementalWorkshopII) placeBarOnCart(p *game.Player) {
	jig := e.jigState(p)
	if jig.position != 0 || jig.state != 0 {
		return
	}
	p81Delete(p, ew2ElementalMetal, 1)
	jig.state = 1
	e.setJigState(p, jig)
}

func (e *elementalWorkshopII) advanceJig(p *game.Player) {
	jig := e.jigState(p)
	if jig.position == 2 && e.waterState(p).door != 0 {
		return // rack extended into the tank
	}
	if jig.position == 3 && e.airState(p).machine != 0 {
		return // fan still running
	}
	jig.position = (jig.position + 1) % 4
	e.setJigState(p, jig)
}

func (e *elementalWorkshopII) pullPress(p *game.Player) {
	jig := e.jigState(p)
	if jig.fireState < 1 {
		e.play(p, "into-the-workshop-puling-the-press-lever-while-it-is-broken")
		return
	}
	if !e.pipesSorted(p) {
		e.play(p, "into-the-workshop-pulling-the-press-lever-with-the-junction-pipes-not-correctly-connected")
		return
	}
	if jig.position != 1 {
		e.play(p, "into-the-workshop-pulling-the-press-lever-at-the-wrong-time")
		return
	}
	if jig.state == 0 {
		e.play(p, "into-the-workshop-pulling-the-press-lever-without-a-bar-in-position")
		return
	}
	if jig.state == 2 {
		jig.state = 3
		e.setJigState(p, jig)
		e.play(p, "into-the-workshop-flattening-an-elemental-bar-after-heating-it")
	}
}

func (e *elementalWorkshopII) pullTankDoor(p *game.Player) {
	water := e.waterState(p)
	if water.level == 1 {
		e.play(p, "into-the-workshop-pulling-the-lever-while-the-tank-is-full")
		return
	}
	transitions := map[int]int{0: 1, 1: 0, 2: 0, 3: 4, 4: 3, 5: 3, 6: 7, 7: 6, 8: 6}
	if next, ok := transitions[water.door]; ok {
		water.door = next
	}
	e.setWaterState(p, water)
}

func (e *elementalWorkshopII) turnCorkscrew(p *game.Player) {
	water := e.waterState(p)
	if water.door == 0 || water.door == 3 || water.door == 6 {
		e.play(p, "into-the-workshop-turning-the-corkscrew-while-the-door-is-closer")
		return
	}
	jig := e.jigState(p)
	switch water.door {
	case 1:
		water.door = 2
	case 2:
		if jig.state >= 4 {
			water.door = 7
		} else {
			water.door = 4
		}
	case 7:
		water.door = 8
	case 8:
		water.door = 2
	}
	e.setWaterState(p, water)
}

func (e *elementalWorkshopII) turnValve(p *game.Player, west bool) {
	water := e.waterState(p)
	open := water.valveEast == 0
	if west {
		open = water.valveWest == 0
	}
	if open && !e.hasFlag(p, ew2FlagPipeRepaired) {
		e.play(p, "into-the-workshop-turning-the-water-valve-before-repairing-the-pipe")
		return
	}
	if west {
		if water.valveWest != 0 {
			water.valveWest = 0
		} else {
			water.valveWest = 1
		}
		if water.valveWest == 1 {
			water.level = 1
			if water.door >= 3 && water.door <= 5 {
				water.door += 3 // the hot bar cools: 3->6, 4->7, 5->8
				jig := e.jigState(p)
				if jig.state == 3 {
					jig.state = 4
					e.setJigState(p, jig)
				}
			}
		}
	} else {
		if water.valveEast != 0 {
			water.valveEast = 0
		} else {
			water.valveEast = 1
		}
		if water.valveEast == 1 {
			water.level = 0
		}
	}
	e.setWaterState(p, water)
	if open {
		e.play(p, "into-the-workshop-opening-the-water-valve")
	} else {
		e.play(p, "into-the-workshop-closing-the-water-valve")
	}
}

func (e *elementalWorkshopII) pullFanLever(p *game.Player) {
	air := e.airState(p)
	if air.machine != 0 {
		air.machine = 0
		air.fan = 0
		e.setAirState(p, air)
		e.play(p, "into-the-workshop-turning-off-the-fan")
		return
	}
	air.machine = 1
	if ew2CogsCorrect(air) {
		air.fan = 1
	} else {
		air.fan = 2
	}
	e.setAirState(p, air)
	if !ew2CogsCorrect(air) {
		e.play(p, "into-the-workshop-trying-to-turn-on-the-fan-with-the-cogs-placed-incorrectly")
		return
	}
	e.play(p, "into-the-workshop-turning-on-the-fan")
	jig := e.jigState(p)
	if jig.position == 3 && jig.state == 4 {
		jig.state = 5 // dried by the fan
		e.setJigState(p, jig)
	}
	if e.repairsComplete(p) {
		e.setFlag(p, ew2FlagMachineFixed)
		e.setStageAtLeast(p, ew2StageRepairs)
		e.syncVarbits(p)
	}
}

func (e *elementalWorkshopII) takePrimedBar(p *game.Player) {
	jig := e.jigState(p)
	if jig.state != 5 || jig.position != 0 {
		return
	}
	if !ew2RequireSpace(p, 1) {
		return
	}
	p81Give(p, ew2PrimedBar, 1)
	jig.state = 0
	e.setJigState(p, jig)
	e.setStageAtLeast(p, ew2StagePrimedBar)
	e.play(p, "into-the-workshop-taking-the-primed-bar")
}

// ---- the extractor and the mind helm ----

func (e *elementalWorkshopII) placePrimedBar(p *game.Player) {
	if e.mindState(p) != 0 || !p81Has(p, ew2PrimedBar, 1) {
		return
	}
	p81Delete(p, ew2PrimedBar, 1)
	e.setMindState(p, 1)
	e.play(p, "into-the-workshop-placing-the-primed-bar")
}

func (e *elementalWorkshopII) operateExtractor(p *game.Player) {
	if e.mindState(p) != 1 {
		return
	}
	if p.Skills().CurrentLevel(game.SkillMagic) < 20 {
		p.SendMessage("You need level 20 Magic to use the extractor.")
		return
	}
	magic := p.Skills().CurrentLevel(game.SkillMagic)
	level := magic - 20
	if level < 0 {
		level = 0
	}
	p.Skills().SetCurrentLevel(game.SkillMagic, level, true)
	e.setMindState(p, 2)
	e.play(p, "into-the-workshop-making-the-mind-bar")
}

func (e *elementalWorkshopII) takeMindBar(p *game.Player) {
	if e.mindState(p) != 2 {
		return
	}
	if !ew2RequireSpace(p, 1) {
		return
	}
	p81Give(p, ew2PrimedMindBar, 1)
	e.setMindState(p, 0)
	e.setStageAtLeast(p, ew2StageMindBar)
	e.play(p, "into-the-workshop-taking-the-mind-bar")
}

func (e *elementalWorkshopII) canWorkMindMetal(p *game.Player) bool {
	if p.Skills().CurrentLevel(game.SkillSmithing) < ew2MindSmithLevel {
		p.SendMessage("You need level " + itoa(ew2MindSmithLevel) + " Smithing to work this metal.")
		return false
	}
	if !p81Has(p, ew2Hammer, 1) {
		e.play(p, "into-the-workshop-crafting-the-mind-helm-using-the-workbench-without-a-hammer")
		return false
	}
	return true
}

func (e *elementalWorkshopII) makeMindHelm(p *game.Player) {
	if !e.canWorkMindMetal(p) {
		return
	}
	if !p81Has(p, ew2BeatenBook, 1) {
		e.play(p, "into-the-workshop-crafting-the-mind-helm-using-the-workbench-without-the-beaten-book")
		return
	}
	if !p81Has(p, ew2PrimedMindBar, 1) {
		return
	}
	p81Delete(p, ew2PrimedMindBar, 1)
	p81Give(p, ew2MindHelmet, 1)
	e.api.EmitCustomEvent("diary:task", map[string]any{
		"player": p, "diary": "kandarin", "task": "create-a-mind-helmet",
	})
	e.play(p, "into-the-workshop-crafting-the-mind-helm-using-the-workbench-with-the-proper-items")
	e.quest.Complete(p, CompleteOptions{})
}

func (e *elementalWorkshopII) makeMindShield(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	// Walking to the bench and smithing both defer the
	// click. Only replace the original plain bar.
	holdsSelectedBar := func() bool {
		if event.ItemSlot < 0 || p.Inventory() == nil {
			return false
		}
		items := p.Inventory().Items()
		if event.ItemSlot >= len(items) {
			return false
		}
		item := items[event.ItemSlot]
		return item.Equals(event.Item) && item.ID() == ew2PrimedMindBar &&
			item.Amount() == 1 && item.Meta() == nil
	}
	if !holdsSelectedBar() || !e.canWorkMindMetal(p) {
		return
	}
	start := p.Location()
	staysAtWorkbench := func() bool {
		queue := p.MovementQueue()
		return p.IsRegistered() &&
			p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
			p.Location() == start &&
			(queue == nil || queue.Size() == 0) &&
			p.ForceMovement() == nil
	}
	e.shieldSmithing[p] = true
	p.PerformAnimation(ew2SmithingAnim, 0)
	game.SendSoundEffect(p, ew2SmithingSound, 1, 0, 1)
	e.rt.p81Later(p, ew2MindSmithTicks, func() {
		delete(e.shieldSmithing, p)
		if !staysAtWorkbench() || !holdsSelectedBar() || !e.quest.IsComplete(p) ||
			!p81Has(p, ew2SlashedBook, 1) || p81Has(p, ew2BeatenBook, 1) ||
			!e.canWorkMindMetal(p) {
			return
		}
		p.Inventory().SetItem(event.ItemSlot, game.NewItem(ew2MindShield, 1))
		p.Inventory().RefreshItems()
		p.Skills().AddExperiences(game.SkillSmithing, 30)
		p.SendMessage("Following the instructions in the book, you make a mind shield.")
	})
}

func (e *elementalWorkshopII) smithWorkbench(p *game.Player) {
	if p81Has(p, ew2ElementalMetal, 1) || p81Has(p, ew2PrimedMindBar, 1) ||
		p81Has(p, ew2PrimedBar, 1) {
		return
	}
	e.play(p, "into-the-workshop-crafting-the-mind-helm-using-the-workbench-without-elemental-metal")
}

// ---- event routing ----

// routeAdjacentObjectUse: the pins and the old crane are
// set into blocking scenery, so the closest walkable tile
// is beside them and walk-to-object rejects every
// adjacent tile ("I can't reach that!"). When the player
// is already at the object's footprint, route the use to
// the player's own tile so the interaction runs (the
// CurrentAffairs aquarium / Underground Pass guide-rope
// pattern). Covers both option clicks and item-on-object
// uses.
func (e *elementalWorkshopII) routeAdjacentObjectUse(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || !ew2RouteAssistIDs[event.ObjectID] {
		return
	}
	if event.Object == nil {
		return
	}
	playerLoc := event.Player.Location()
	objectLoc := event.Object.Location()
	size := 1
	if event.Definition != nil {
		if event.Definition.SizeX() > size {
			size = event.Definition.SizeX()
		}
		if event.Definition.SizeY() > size {
			size = event.Definition.SizeY()
		}
	}
	reach := objectLoc.X - playerLoc.X
	if v := playerLoc.X - (objectLoc.X + size - 1); v > reach {
		reach = v
	}
	if v := objectLoc.Y - playerLoc.Y; v > reach {
		reach = v
	}
	if v := playerLoc.Y - (objectLoc.Y + size - 1); v > reach {
		reach = v
	}
	if reach < 0 {
		reach = 0
	}
	if reach > 2 {
		return
	}
	destination := playerLoc
	event.Destination = &destination
}

func (e *elementalWorkshopII) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	option := p81OptionOf(event)
	claim := func() { event.Handled = true }
	switch {
	case objectID == ew2Bookcase && strings.Contains(option, "search"):
		claim()
		e.searchBookcase(p)
	case ew2BoilerIDs[objectID] && (strings.Contains(option, "search") || option == ""):
		claim()
		e.searchMachinery(p)
	case ew2HatchIDs[objectID] && (option == "" || strings.Contains(option, "open") ||
		strings.Contains(option, "unlock") || strings.Contains(option, "climb")):
		claim()
		if e.hasFlag(p, ew2FlagHatchOpen) && (option == "" || strings.Contains(option, "climb")) {
			p81Move(p, ew2MachineArrival)
		} else {
			e.unlockHatch(p)
		}
	case objectID == ew2SchematicCrate && strings.Contains(option, "take"):
		claim()
		e.takeSchematicChoice(p)
	case isEW2Crate(objectID) && strings.Contains(option, "search"):
		claim()
		e.searchCrate(p, objectID)
	case objectID == ew2FireLeverRaise && strings.Contains(option, "pull"):
		claim()
		e.moveCrane(p)
	case objectID == ew2FireLeverRotate && strings.Contains(option, "pull"):
		claim()
		e.rotateCrane(p)
	case objectID == ew2CartLever && strings.Contains(option, "pull"):
		claim()
		e.advanceJig(p)
	case objectID == ew2PressLever && strings.Contains(option, "pull"):
		claim()
		e.pullPress(p)
	case objectID == ew2JunctionBox && strings.Contains(option, "open"):
		claim()
		e.openJunctionBox(p)
	case (objectID == ew2ValveWest || objectID == ew2ValveEast) && strings.Contains(option, "turn"):
		claim()
		e.turnValve(p, objectID == ew2ValveWest)
	case objectID == ew2TankDoorLever && strings.Contains(option, "pull"):
		claim()
		e.pullTankDoor(p)
	case objectID == ew2Corkscrew && strings.Contains(option, "turn"):
		claim()
		e.turnCorkscrew(p)
	case objectID == ew2FanLever && strings.Contains(option, "pull"):
		claim()
		e.pullFanLever(p)
	case ew2ExtractorHatIDs[objectID] && strings.Contains(option, "operate"):
		claim()
		e.operateExtractor(p)
	case ew2ExtractorGunIDs[objectID] && (strings.Contains(option, "take") || option == ""):
		claim()
		e.takeMindBar(p)
	case objectID == ew2StairsUpMachine && strings.Contains(option, "climb"):
		claim()
		e.climbStairs(p, ew2HatchArrival, "You climb back up to the workshop.")
	case objectID == ew2StairwellDown && strings.Contains(option, "climb"):
		claim()
		p.SendMessage("You climb down to the extractor room.")
		p81Move(p, ew2BasementArrival)
	case objectID == ew2StairsUpBase && strings.Contains(option, "climb"):
		claim()
		p.SendMessage("You climb back up to the machine room.")
		p81Move(p, game.Location{X: 1948, Y: 5157, Z: 2})
	case objectID == ew2GantryStairs && strings.Contains(option, "climb"):
		claim()
		p81Move(p, ew2ClimbTile(event.Object, 1949, 5149, 3))
	case objectID == ew2GantryStairsTop && strings.Contains(option, "climb"):
		claim()
		p81Move(p, ew2ClimbTile(event.Object, 1949, 5149, 2))
	case objectID == ew2Workbench && strings.Contains(option, "smith"):
		claim()
		e.smithWorkbench(p)
	}
}

func isEW2Crate(objectID int) bool {
	_, ok := ew2CrateIndex(objectID)
	return ok
}

func (e *elementalWorkshopII) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID, itemID := event.Player, event.ObjectID, event.ItemID
	switch {
	case itemID == ew2Key && ew2HatchIDs[objectID]:
		event.Handled = true
		e.unlockHatch(p)
	case itemID == ew2Pipe && ew2PipeRepairIDs[objectID]:
		event.Handled = true
		e.repairPiping(p)
	case ew2PinIDs[objectID] && (itemID == ew2SmallCog || itemID == ew2MediumCog || itemID == ew2LargeCog):
		event.Handled = true
		e.placeCog(p, objectID, itemID)
	case objectID == ew2OldCrane && itemID == ew2CraneClaw:
		event.Handled = true
		e.repairCrane(p)
	case objectID == ew2OldCrane && itemID == ew2ElementalMetal:
		event.Handled = true
		p.SendMessage("The crane needs a new claw, not a bar.")
	case objectID == ew2Workbench && (itemID == ew2CraneSchematic || itemID == ew2ElementalMetal):
		if !e.hasFlag(p, ew2FlagCraneSchemTaken) && !p81Has(p, ew2CraneSchematic, 1) {
			return
		}
		event.Handled = true
		e.startClawChoice(p)
	case objectID == ew2Workbench && itemID == ew2PrimedMindBar:
		event.Handled = true
		if e.shieldSmithing[p] {
			return
		}
		if e.quest.IsComplete(p) && p81Has(p, ew2SlashedBook, 1) && !p81Has(p, ew2BeatenBook, 1) {
			e.makeMindShield(event)
		} else {
			e.makeMindHelm(p)
		}
	case itemID == ew2PrimedBar && ew2ExtractorGunIDs[objectID]:
		event.Handled = true
		e.placePrimedBar(p)
	}
}

func (e *elementalWorkshopII) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !ew2CartNPCs[event.NpcID] || event.ItemID != ew2ElementalMetal {
		return
	}
	event.Handled = true
	e.placeBarOnCart(event.Player)
}

func (e *elementalWorkshopII) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ew2CartNPCs[event.NpcID] {
		return false
	}
	option := strings.ToLower(p81NpcOptionOf(event))
	if option != "" && !strings.Contains(option, "take") {
		return false
	}
	event.Handled = true
	e.takePrimedBar(event.Player)
	return true
}

func (e *elementalWorkshopII) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "read") {
		return
	}
	p := event.Player
	switch event.ItemID {
	case ew2BeatenBook:
		event.Handled = true
		e.readBeatenBook(p)
	case ew2Scroll:
		event.Handled = true
		e.readScroll(p)
	case ew2CraneSchematic:
		event.Handled = true
		e.readCraneSchematic(p)
	case ew2LeverSchematic:
		event.Handled = true
		e.readLeverSchematic(p)
	}
}

func (e *elementalWorkshopII) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != ew2TranscriptNPC {
		return
	}
	switch event.Option {
	case "Crane schematic":
		e.grantSchematic(event.Player, ew2CraneSchematic, ew2FlagCraneSchemTaken)
	case "Lever schematic":
		e.grantSchematic(event.Player, ew2LeverSchematic, ew2FlagLeverSchemTaken)
	case "An elemental claw.":
		e.craftCraneClaw(event.Player)
	}
}

func (e *elementalWorkshopII) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != ew2TranscriptNPC {
		return nil
	}
	p := event.Player
	if kind, ok := ew2CrateConditionKind[event.StepID]; ok {
		return p81Answer(e.crateSearch[p] == kind)
	}
	if ew2FullConditions[event.StepID] {
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	}
	if ew2SpaceConditions[event.StepID] {
		return p81Answer(p.Inventory() == nil || !p.Inventory().IsFull())
	}
	return nil
}

func (e *elementalWorkshopII) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e.syncVarbits(event.Player)
	e.rt.refreshQuestList(event.Player, false)
}

func (e *elementalWorkshopII) spawnJigCart(event *plugins.ServerLifecycleEvent) {
	if e.rt.npcsFunc != nil {
		for _, npc := range e.rt.npcsFunc() {
			if npc != nil && ew2CartNPCs[npc.ID] {
				return
			}
		}
	}
	if npc := e.api.SpawnNpc(ew2TranscriptNPC, ew2CartTile, nil); npc != nil {
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
	}
}

// ---- journal and rewards ----

func (e *elementalWorkshopII) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= ew2StageComplete {
		return []string{
			"<str>I found a beaten book and scroll in the Exam Centre.</str>",
			"<str>I repaired the machinery in the deeper Elemental Workshop.</str>",
			"<str>I made a primed mind bar and smithed an elemental mind helm.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage == 0 {
		return []string{
			"I can start this quest by searching the bookcase in the Exam Centre",
			"south of the Digsite.",
			"",
			"Minimum requirements: 20 Magic, 30 Smithing and Elemental Workshop I.",
		}
	}
	lines := []string{"<str>I found a beaten book in the Exam Centre.</str>"}
	if stage == ew2StageStarted {
		return append(lines, "I should read the <col=800000>beaten book</col>.")
	}
	lines = append(lines, "<str>I read the beaten book and found a scroll used as a bookmark.</str>")
	if stage == ew2StageBookRead {
		return append(lines, "I should read the <col=800000>scroll</col>.")
	}
	lines = append(lines, "<str>I read the scroll, which mentions a deeper workshop.</str>")
	if stage == ew2StageScrollRead {
		return append(lines, "I should search the <col=800000>machinery</col> in the north of the workshop for a key.")
	}
	lines = append(lines, "<str>I found a key hidden in the machinery.</str>")
	if stage == ew2StageKeyTaken {
		return append(lines, "I should use the key on the <col=800000>hatch</col> in the middle of the workshop.")
	}
	lines = append(lines, "<str>I unlocked the hatch and climbed down into the deeper workshop.</str>")
	if !e.hasFlag(p, ew2FlagCraneSchemTaken) || !e.hasFlag(p, ew2FlagLeverSchemTaken) {
		return append(lines, "I should take the <col=800000>schematics</col> from the crate by the crane.")
	}
	if e.jigState(p).fireState < 1 {
		return append(lines, "I should make a <col=800000>crane claw</col> and use it on the old crane.")
	}
	if !e.pipesSorted(p) {
		return append(lines, "I should connect the pipes in the <col=800000>junction box</col> on the catwalk.")
	}
	if !e.hasFlag(p, ew2FlagPipeRepaired) || !ew2CogsCorrect(e.airState(p)) {
		lines = append(lines, "I should search the crates for a <col=800000>pipe</col> and three <col=800000>cogs</col>,")
		return append(lines, "then repair the broken piping and place the cogs on the wind tunnel pins.")
	}
	if e.jigState(p).state < 5 {
		lines = append(lines, "I should prime an <col=800000>elemental bar</col> on the jig cart:")
		return append(lines, "heat it in the lava, press it, cool it in the water tank and dry it at the fan.")
	}
	if stage < ew2StageMindBar && !p81Has(p, ew2PrimedBar, 1) {
		return append(lines, "I should take the <col=800000>primed bar</col> from the jig cart.")
	}
	if stage < ew2StageMindBar {
		return append(lines, "I should use the bar on the <col=800000>extractor gun</col> and operate the hat.")
	}
	return append(lines, "I should smith the <col=800000>primed mind bar</col> into a mind helmet at a workbench.")
}

func registerElementalWorkshopII(rt *runtime, api *plugins.Api) *elementalWorkshopII {
	e := &elementalWorkshopII{
		rt: rt, api: api,
		crateSearch:    map[*game.Player]string{},
		shieldSmithing: map[*game.Player]bool{},
	}
	for _, attr := range []string{
		ew2FlagsAttr, ew2JigAttr, ew2WaterAttr, ew2AirAttr,
		ew2PipesAttr, ew2MindAttr, ew2CratesAttr,
	} {
		api.PersistAttribute(attr)
	}
	e.quest = rt.registerQuest(api, QuestDef{
		Key:             "elemental_workshop_ii",
		Name:            ew2Page,
		VarpID:          ew2Varp,
		HasVarp:         true,
		VarbitID:        ew2VarbitMain,
		HasVarbit:       true,
		StartedValue:    intPtr(ew2StageStarted),
		CompletionValue: intPtr(ew2StageComplete),
		VarbitValue: func(stage int, p *game.Player) int {
			return ew2WireStage(stage)
		},
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 7500, Label: "Crafting"},
			{SkillID: game.SkillSmithing, Amount: 7500, Label: "Smithing"},
		},
		RewardItemLabel: "A mind helmet",
		OtherRewards:    []string{"The ability to make and use elemental mind equipment"},
		BuildJournal:    e.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillCrafting, 7500)
			p.Skills().AddExperiences(game.SkillSmithing, 7500)
		},
	})

	api.OnServerStartup(e.spawnJigCart)
	api.OnNpcDialogueCondition(e.answerCondition)
	api.OnCustomEvent("ladders:climb", e.claimClimb)
	api.OnObjectRoute(e.routeAdjacentObjectUse)
	api.OnCustomEvent("npc-dialogue:hook", e.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", e.handleChoice)
	api.OnObjectInteraction(e.handleObjectInteraction)
	api.OnItemOnObject(e.handleItemOnObject, nil)
	api.OnItemOnNpc(e.handleItemOnNpc, nil)
	cartIDs := make([]int, 0, len(ew2CartNPCs))
	for id := range ew2CartNPCs {
		cartIDs = append(cartIDs, id)
	}
	for clickType := 1; clickType <= 5; clickType++ {
		api.OnNpcClick(cartIDs, clickType, e.handleNpcInteraction)
	}
	api.OnItemAction(e.handleItemAction)
	api.OnPlayerLogin(e.handleLogin)
	return e
}
