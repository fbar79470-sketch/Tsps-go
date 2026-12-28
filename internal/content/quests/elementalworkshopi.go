package quests

import (
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Elemental Workshop I (ElementalWorkshopI.Quest.js, 538
// lines, members). The transcript page has no NPC index
// entry, so the quest is entirely object/item driven: the
// bit-field stage, journal, book/key/bookcase, water and
// bellows levers, crates, lava/furnace smelting and the
// workbench shield live here.
//
// Stage is a durable bitfield laid out like the cache's
// elemental_workshop_* varbits on varp 299 (book bit 1, key
// bit 2, gate1 bit 3, gate2 bit 4, switch bit 5, bellows
// bit 6, fire bit 7, bellows switch bit 9, stairs bit 13,
// leather bit 14, finished bit 20). Private needle bit 15
// and entered-wall bit 16 map to the client's entered-wall
// bit 15; needle history is never sent as wall progress.
// Legacy workshop entry proves an earlier wall crossing.
// Unmodelled machine fields are preserved. The cache reads
// quest completion from a separate status varbit, 13718, so
// the durable bitfield maps to that wire: started 1,
// complete 2.
//
// The elemental rock releases a private earth elemental for
// the mining player; killing it drops the elemental ore on
// the death tile for normal pickup (NpcDrops owns that).
// Gaps (upstream's, plus the plan's stored-key decision):
// the odd-wall shape change and the level-requirement gates
// on the levers are simplified; the book interface is not
// implemented; the battered key is answered held-or-banked
// only — upstream also counts a keyring-stored key
// (KeyAvailability.ownsStoredKey), but no keyring exists in
// Go to put it there.

const (
	ewMachineVarp      = 299
	ewStatusVarbit     = 13718
	ewBitReadBook      = 1 << 1
	ewBitSlashedBook   = 1 << 2
	ewBitWaterLeft     = 1 << 3
	ewBitWaterRight    = 1 << 4
	ewBitWaterFlowing  = 1 << 5
	ewBitBellowsFixed  = 1 << 6
	ewBitFurnaceLit    = 1 << 7
	ewBitAirBlowing    = 1 << 9
	ewBitEnteredShop   = 1 << 13
	ewBitLeatherFound  = 1 << 14
	ewBitNeedleFound   = 1 << 15
	ewBitEnteredWall   = 1 << 16
	ewBitComplete      = 1 << 20
	ewStageStarted     = ewBitReadBook
	ewStageComplete    = ewBitComplete
	ewWaterWheelX      = 2720
	ewElementalRockNPC = 1368
	ewEarthElemental   = 1367
)

const (
	ewBookcaseLoc      = 26113
	ewOddWallLoc       = 26114
	ewOddWallLoc2      = 26115
	ewBowlCrateLoc     = 3397
	ewNeedleCrateLoc   = 3395
	ewLeatherCrateLoc  = 3394
	ewWorkbenchLoc     = 3402
	ewWaterControlEast = 3403
	ewWaterControlWest = 3404
	ewWaterControlsLoc = 18509
	ewWaterControls2   = 18510
	ewWaterLeverLoc    = 3406
	ewBellowsBaseLoc   = 3407
	ewBellowsLoc       = 18515
	ewBellowsLoc2      = 18516
	ewAirLeverLoc      = 3409
	ewFurnaceBaseLoc   = 3410
	ewFurnaceLoc       = 18525
	ewFurnaceLoc2      = 18526
	ewSurfaceStairsLoc = 3415
	ewShopStairsLoc    = 3416
)

var ewLavaTroughLocs = []int{18519, 18520, 18521, 18522, 18523}

const (
	ewBatteredBookItem  = 2886
	ewBatteredKeyItem   = 2887
	ewStoneBowlItem     = 2888
	ewStoneBowlLavaItem = 2889
	ewElementalShield   = 2890
	ewElementalOreItem  = 2892
	ewElementalMetal    = 2893
	ewSlashedBookItem   = 9715
	ewNeedleItem        = 1733
	ewThreadItem        = 1734
	ewLeatherItem       = 1741
	ewCoalItem          = 453
	ewHammerItem        = 2347
	ewKnifeItem         = 946
	ewCraneClawItem     = 9720
)

type elementalWorkshopI struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// The rocks are shared scenery; each player's mined
	// earth elemental is a private spawn.
	elementalByPlayer map[*game.Player]*game.NPC
	ownerByElemental  map[*game.NPC]*game.Player
}

func (e *elementalWorkshopI) raw(p *game.Player) int { return e.quest.GetStage(p) }

func (e *elementalWorkshopI) hasBit(p *game.Player, bit int) bool {
	return e.raw(p)&bit != 0
}

func (e *elementalWorkshopI) write(p *game.Player, value int) {
	e.quest.SetStage(p, value)
	// Mirror the machine bits the client renders
	// (bellows/furnace/wheel transforms).
	e.syncMachine(p)
}

// syncMachine sends varp 299 with only the machine mask
// replaced, preserving unmodelled fields.
func (e *elementalWorkshopI) syncMachine(p *game.Player) {
	value := e.raw(p)
	enteredWall := value&(ewBitEnteredWall|ewBitEnteredShop) != 0
	mask := ewBitReadBook | ewBitSlashedBook | ewBitWaterLeft | ewBitWaterRight |
		ewBitWaterFlowing | ewBitBellowsFixed | ewBitFurnaceLit | ewBitAirBlowing |
		ewBitEnteredShop | ewBitLeatherFound | ewBitComplete | (1 << 15)
	machine := value &^ (ewBitNeedleFound | ewBitEnteredWall)
	if enteredWall {
		machine |= 1 << 15
	}
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarp(ewMachineVarp, (sender.GetVarp(ewMachineVarp)&^mask)|(machine&mask))
}

func (e *elementalWorkshopI) setBit(p *game.Player, bit int, enabled bool) {
	if enabled {
		e.write(p, e.raw(p)|bit)
	} else {
		e.write(p, e.raw(p)&^bit)
	}
}

// ew2NeedsCraneClaw reports EW II's crane-claw leg: its
// workbench must win the metal bar handoff. EW II is
// unported, so the registry lookup answers false until it
// lands (stage 6 = both schematics taken).
func (e *elementalWorkshopI) ew2NeedsCraneClaw(p *game.Player) bool {
	ew2 := e.rt.questByKey("elemental_workshop_ii")
	if ew2 == nil || ew2.GetStage(p) != 6 {
		return false
	}
	if p81Has(p, ewCraneClawItem, 1) {
		return false
	}
	jig := attrInt(p.GetAttribute("quest.elemental_workshop_ii.jig"))
	return (jig>>7)&3 == 0
}

func elementalWorkshopJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= ewBitComplete {
		return []string{"<str>I restored the workshop and made an elemental shield.",
			"", "<col=ff0000>QUEST COMPLETE!</col>"}
	}
	if stage&ewBitReadBook == 0 {
		return []string{
			"I can start this quest by reading a battered book",
			"found in a house in Seers' Village.",
			"",
			"Minimum requirements: 20 Mining, Smithing and Crafting.",
		}
	}
	lines := []string{"I found a battered book describing elemental metal."}
	if stage&ewBitSlashedBook == 0 {
		return append(lines, "There may be something hidden inside its binding.")
	}
	lines = append(lines, "I cut open the book and found a battered key.")
	if stage&ewBitEnteredShop == 0 {
		return append(lines, "I should use it on the odd wall in the Seers' Village smithy.")
	}
	lines = append(lines, "I discovered the Elemental Workshop beneath the village.")
	if stage&ewBitWaterFlowing == 0 {
		lines = append(lines, "The eastern then western water controls should power the wheel.")
	}
	if stage&ewBitBellowsFixed == 0 {
		lines = append(lines, "The bellows need leather, thread and a needle.")
	}
	if stage&ewBitFurnaceLit == 0 {
		lines = append(lines, "A stone bowl of lava will light the furnace.")
	}
	switch {
	case p81Has(p, ewElementalMetal, 1):
		lines = append(lines, "I should use the elemental metal on a workbench with a hammer.")
	case stage&ewBitAirBlowing != 0:
		lines = append(lines, "The furnace is ready for elemental ore and four coal.")
	default:
		lines = append(lines, "Once the wheel and bellows work, I can heat the furnace properly.")
	}
	return lines
}

func elementalWorkshopReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillCrafting, 5000)
		skills.AddExperiences(game.SkillSmithing, 5000)
	}
}

// ewHasKey is the held-or-banked battered-key answer (see
// the file header for the stored-key gap).
func ewHasKey(p *game.Player) bool {
	return p83Owned(p, ewBatteredKeyItem)
}

func (e *elementalWorkshopI) crossOddWall(p *game.Player, keySupplied bool) {
	if !keySupplied && !ewHasKey(p) {
		p.SendMessage("You see a keyhole, but have no key that fits.")
		return
	}
	e.setBit(p, ewBitEnteredWall, true)
	p.SendMessage("You unlock the odd wall and step through.")
	p81Move(p, game.Location{X: 2710, Y: 3496, Z: 0})
}

func (e *elementalWorkshopI) fixBellows(p *game.Player) {
	if e.hasBit(p, ewBitBellowsFixed) {
		p.SendMessage("The bellows are already repaired.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < 20 {
		p.SendMessage("You need level 20 Crafting to repair the bellows.")
		return
	}
	if !p81Has(p, ewLeatherItem, 1) || !p81Has(p, ewThreadItem, 1) || !p81Has(p, ewNeedleItem, 1) {
		p.SendMessage("You need leather, thread and a needle to fix this.")
		return
	}
	p81Delete(p, ewLeatherItem, 1)
	p81Delete(p, ewThreadItem, 1)
	e.setBit(p, ewBitBellowsFixed, true)
	p.SendMessage("You stitch the leather over the hole in the bellows.")
}

func ewIsOddWall(objectID int) bool {
	return objectID == ewOddWallLoc || objectID == ewOddWallLoc2
}

func ewIsWaterControl(objectID int) bool {
	switch objectID {
	case ewWaterControlsLoc, ewWaterControls2, ewWaterControlEast, ewWaterControlWest:
		return true
	}
	return false
}

func ewIsBellows(objectID int) bool {
	switch objectID {
	case ewBellowsLoc, ewBellowsLoc2, ewBellowsBaseLoc:
		return true
	}
	return false
}

func ewIsFurnace(objectID int) bool {
	switch objectID {
	case ewFurnaceLoc, ewFurnaceLoc2, ewFurnaceBaseLoc:
		return true
	}
	return false
}

func ewIsLavaTrough(objectID int) bool {
	for _, id := range ewLavaTroughLocs {
		if id == objectID {
			return true
		}
	}
	return false
}

func (e *elementalWorkshopI) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := p81OptionOf(event)
	objectID := event.ObjectID
	switch {
	case objectID == ewBookcaseLoc && strings.Contains(option, "search"):
		book := ewBatteredBookItem
		if e.hasBit(p, ewBitSlashedBook) {
			book = ewSlashedBookItem
		}
		if !p81Has(p, book, 1) {
			p81Give(p, book, 1)
			if p81Has(p, book, 1) {
				p.SendMessage("You find a book titled 'The Elemental Shield'.")
			}
		}
		if e.hasBit(p, ewBitSlashedBook) && !p81Has(p, ewBatteredKeyItem, 1) && !ewHasKey(p) {
			p81Give(p, ewBatteredKeyItem, 1)
			if p81Has(p, ewBatteredKeyItem, 1) {
				p.SendMessage("You recover the hidden key.")
			}
		}
		event.Handled = true
	case ewIsOddWall(objectID) && strings.Contains(option, "open"):
		e.crossOddWall(p, false)
		event.Handled = true
	case objectID == ewSurfaceStairsLoc && strings.Contains(option, "climb"):
		e.setBit(p, ewBitEnteredShop, true)
		p.SendMessage("You climb down into the Elemental Workshop.")
		p81Move(p, game.Location{X: 2716, Y: 9888, Z: 0})
		event.Handled = true
	case objectID == ewShopStairsLoc && strings.Contains(option, "climb"):
		p.SendMessage("You climb back up to the smithy.")
		p81Move(p, game.Location{X: 2709, Y: 3498, Z: 0})
		event.Handled = true
	case objectID == ewBowlCrateLoc && strings.Contains(option, "search"):
		if !p81Has(p, ewStoneBowlItem, 1) && !p81Has(p, ewStoneBowlLavaItem, 1) {
			p81Give(p, ewStoneBowlItem, 1)
		}
		p.SendMessage("You search the crate.")
		event.Handled = true
	case objectID == ewNeedleCrateLoc && strings.Contains(option, "search"):
		if !p81Has(p, ewNeedleItem, 1) {
			p81Give(p, ewNeedleItem, 1)
			if p81Has(p, ewNeedleItem, 1) {
				e.setBit(p, ewBitNeedleFound, true)
			}
		} else {
			p.SendMessage("The crate is empty.")
		}
		event.Handled = true
	case objectID == ewLeatherCrateLoc && strings.Contains(option, "search"):
		if !e.hasBit(p, ewBitLeatherFound) && !p81Has(p, ewLeatherItem, 1) {
			p81Give(p, ewLeatherItem, 1)
			if p81Has(p, ewLeatherItem, 1) {
				e.setBit(p, ewBitLeatherFound, true)
			}
		} else {
			p.SendMessage("The boxes are empty.")
		}
		event.Handled = true
	case ewIsWaterControl(objectID) && strings.Contains(option, "turn"):
		if e.hasBit(p, ewBitWaterFlowing) {
			p.SendMessage("The controls are locked while the water wheel is running.")
		} else {
			east := event.Location.X > ewWaterWheelX
			if event.Location == (game.Location{}) {
				east = objectID == ewWaterControls2
			}
			if east {
				e.setBit(p, ewBitWaterRight, !e.hasBit(p, ewBitWaterRight))
			} else {
				e.setBit(p, ewBitWaterLeft, !e.hasBit(p, ewBitWaterLeft))
			}
			p.SendMessage("You turn the water control.")
		}
		event.Handled = true
	case objectID == ewWaterLeverLoc && strings.Contains(option, "pull"):
		switch {
		case e.hasBit(p, ewBitWaterFlowing):
			e.setBit(p, ewBitWaterFlowing, false)
			e.setBit(p, ewBitAirBlowing, false)
			p.SendMessage("The water wheel comes to a standstill.")
		case e.hasBit(p, ewBitWaterLeft) && e.hasBit(p, ewBitWaterRight):
			e.setBit(p, ewBitWaterFlowing, true)
			p.SendMessage("The water wheel starts turning.")
		default:
			e.setBit(p, ewBitWaterLeft, false)
			e.setBit(p, ewBitWaterRight, false)
			p.SendMessage("The flow gates reset; the wheel remains still.")
		}
		event.Handled = true
	case ewIsBellows(objectID) && strings.Contains(option, "fix"):
		e.fixBellows(p)
		event.Handled = true
	case objectID == ewAirLeverLoc && strings.Contains(option, "pull"):
		switch {
		case e.hasBit(p, ewBitAirBlowing):
			e.setBit(p, ewBitAirBlowing, false)
			p.SendMessage("The bellows stop pumping.")
		case e.hasBit(p, ewBitWaterFlowing) && e.hasBit(p, ewBitBellowsFixed):
			e.setBit(p, ewBitAirBlowing, true)
			p.SendMessage("The bellows pump air down the pipe.")
		default:
			p.SendMessage("Nothing happens; the lever resets itself.")
		}
		event.Handled = true
	}
}

func (e *elementalWorkshopI) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case ewIsOddWall(event.ObjectID) && event.ItemID == ewBatteredKeyItem:
		e.crossOddWall(p, true)
		event.Handled = true
	case ewIsLavaTrough(event.ObjectID) && event.ItemID == ewStoneBowlItem:
		p81Delete(p, ewStoneBowlItem, 1)
		p81Give(p, ewStoneBowlLavaItem, 1)
		p.SendMessage("You fill the bowl with hot lava.")
		event.Handled = true
	case ewIsFurnace(event.ObjectID):
		e.handleFurnace(event)
	case event.ObjectID == ewWorkbenchLoc && event.ItemID == ewElementalMetal:
		e.handleWorkbench(event)
	}
}

func (e *elementalWorkshopI) handleFurnace(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	switch event.ItemID {
	case ewStoneBowlLavaItem:
		p81Delete(p, ewStoneBowlLavaItem, 1)
		p81Give(p, ewStoneBowlItem, 1)
		if !e.hasBit(p, ewBitFurnaceLit) {
			e.setBit(p, ewBitFurnaceLit, true)
			p.SendMessage("The furnace bursts to life.")
		} else {
			p.SendMessage("The extra lava makes little difference.")
		}
		event.Handled = true
	case ewElementalOreItem:
		switch {
		case !e.hasBit(p, ewBitFurnaceLit) || !e.hasBit(p, ewBitAirBlowing):
			p.SendMessage("The furnace is not hot enough to refine the ore.")
		case !p81Has(p, ewCoalItem, 4):
			p.SendMessage("You need four heaps of coal to smelt elemental ore.")
		case p.Skills().CurrentLevel(game.SkillSmithing) < 20:
			p.SendMessage("You need level 20 Smithing to smelt elemental metal.")
		default:
			p81Delete(p, ewElementalOreItem, 1)
			p81Delete(p, ewCoalItem, 4)
			p81Give(p, ewElementalMetal, 1)
			p.SendMessage("You retrieve a bar of elemental metal.")
		}
		event.Handled = true
	}
}

func (e *elementalWorkshopI) handleWorkbench(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	// EW II's crane claw is made from the same bar on the
	// same workbench; yield while it needs the claw.
	if e.ew2NeedsCraneClaw(p) {
		return
	}
	switch {
	case p.Skills().CurrentLevel(game.SkillSmithing) < 20:
		p.SendMessage("You need level 20 Smithing to work elemental metal.")
	case !p81Has(p, ewHammerItem, 1):
		p.SendMessage("You need a hammer to work the metal.")
	case !p81Has(p, ewSlashedBookItem, 1):
		p.SendMessage("You need the slashed book's instructions.")
	default:
		p81Delete(p, ewElementalMetal, 1)
		p.SendMessage("Following the instructions in the book, you make an elemental shield.")
		if !e.hasBit(p, ewBitComplete) {
			machine := e.raw(p)
			// Complete awards the shield and XP exactly
			// once; do not add a second shield. The bitfield
			// is then restored with the complete bit set
			// (Complete set the stage to the bare bit).
			if e.quest.Complete(p, CompleteOptions{}) {
				e.write(p, machine|ewBitComplete)
			}
		} else {
			p81Give(p, ewElementalShield, 1)
		}
	}
	event.Handled = true
}

func (e *elementalWorkshopI) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	ids := []int{event.UsedItemID, event.UsedWithItemID}
	if ids[0] != ewBatteredBookItem && ids[1] != ewBatteredBookItem {
		return
	}
	other := ids[0]
	if other == ewBatteredBookItem {
		other = ids[1]
	}
	p := event.Player
	if !e.hasBit(p, ewBitReadBook) {
		p.SendMessage("You should read the book before cutting it.")
		event.Handled = true
		return
	}
	if other == ewKnifeItem && p81Has(p, ewBatteredBookItem, 1) {
		event.Handled = true
		if !p81Has(p, ewBatteredKeyItem, 1) && p81FreeSlots(p) < 1 {
			p.Inventory().Full()
			return
		}
		p81Delete(p, ewBatteredBookItem, 1)
		p81Give(p, ewSlashedBookItem, 1)
		if !p81Has(p, ewBatteredKeyItem, 1) {
			p81Give(p, ewBatteredKeyItem, 1)
		}
		if p81Has(p, ewSlashedBookItem, 1) && p81Has(p, ewBatteredKeyItem, 1) {
			e.setBit(p, ewBitSlashedBook, true)
			p.SendMessage("You cut the spine and find a battered key hidden inside.")
		}
	}
}

func (e *elementalWorkshopI) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID != ewBatteredBookItem && event.ItemID != ewSlashedBookItem {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "read") {
		return
	}
	event.Player.SendMessage("The book describes a hidden workshop and the manufacture of elemental shields.")
	if !e.hasBit(event.Player, ewBitReadBook) {
		e.setBit(event.Player, ewBitReadBook, true)
	}
	event.Handled = true
}

// handleRockMine releases the private earth elemental.
func (e *elementalWorkshopI) handleRockMine(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != ewElementalRockNPC {
		return false
	}
	p := event.Player
	if p.Skills().CurrentLevel(game.SkillMining) < 20 {
		p.SendMessage("You need level 20 Mining to mine elemental ore.")
		return true
	}
	request := &mining.BestPickaxeRequest{Player: p}
	e.rt.emitEvent("mining:best-pickaxe", request)
	if request.Pickaxe == nil {
		p.SendMessage("You need a pickaxe to mine this rock.")
		return true
	}
	if e.elementalByPlayer[p] != nil {
		p.SendMessage("The rock is already disturbed; deal with the earth elemental first.")
		return true
	}
	at := event.Location
	if event.NPC != nil {
		at = event.NPC.Location()
	}
	elemental := p81SpawnOwner(e.api, ewEarthElemental, at, p)
	if elemental == nil {
		p.SendMessage("The rock shifts, but nothing answers your pickaxe.")
		return true
	}
	e.elementalByPlayer[p] = elemental
	e.ownerByElemental[elemental] = p
	p.SendMessage("The rock cracks open and an earth elemental rises!")
	return true
}

func (e *elementalWorkshopI) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	owner := e.ownerByElemental[event.NPC]
	if owner == nil || e.elementalByPlayer[owner] != event.NPC {
		return
	}
	delete(e.elementalByPlayer, owner)
	delete(e.ownerByElemental, event.NPC)
	// NpcDrops owns NPC 1367's canonical floor loot
	// (elemental ore and Rock).
}

func (e *elementalWorkshopI) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	elemental := e.elementalByPlayer[event.Player]
	if elemental == nil {
		return
	}
	delete(e.elementalByPlayer, event.Player)
	delete(e.ownerByElemental, elemental)
	e.api.RemoveNpc(elemental)
}

func (e *elementalWorkshopI) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != "quest:elemental-workshop-i:start" {
		return
	}
	if !e.hasBit(event.Player, ewBitReadBook) {
		e.setBit(event.Player, ewBitReadBook, true)
	}
}

func registerElementalWorkshopI(rt *runtime, api *plugins.Api) *elementalWorkshopI {
	e := &elementalWorkshopI{
		rt: rt, api: api,
		elementalByPlayer: make(map[*game.Player]*game.NPC),
		ownerByElemental:  make(map[*game.NPC]*game.Player),
	}
	e.quest = rt.registerQuest(api, QuestDef{
		Key:       "elemental_workshop_i",
		Name:      "Elemental Workshop I",
		VarbitID:  ewStatusVarbit,
		HasVarbit: true,
		// Existing durable bitfield saves keep their
		// meaning; only the wire is mapped.
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= ewBitComplete {
				return 2
			}
			if stage != 0 {
				return 1
			}
			return 0
		},
		StartedValue:    intPtr(ewStageStarted),
		CompletionValue: intPtr(ewStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 5000, Label: "Crafting"},
			{SkillID: game.SkillSmithing, Amount: 5000, Label: "Smithing"},
		},
		RewardItemID:    intPtr(ewElementalShield),
		RewardItemLabel: "An elemental shield",
		OtherRewards:    []string{"The ability to make elemental shields"},
		BuildJournal:    elementalWorkshopJournal,
		OnReward:        elementalWorkshopReward,
	})
	api.OnCustomEvent("npc-dialogue:hook", e.handleStartHook)
	api.OnObjectInteraction(e.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(e.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(e.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(e.handleItemAction)
	api.OnNpcInteraction("Elemental rock", map[string]plugins.NpcInteractionHandler{
		"Mine": e.handleRockMine,
	})
	api.OnNpcDeath(e.handleNpcDeath)
	api.OnPlayerLogout(e.handleLogout)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			// Login replay of the machine bits; the status
			// varbit is re-sent by the runtime on
			// bootstrap-complete.
			e.syncMachine(event.Player)
			rt.refreshQuestList(event.Player, false)
		}
	})
	return e
}
