package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Spirits of the Elid (members), ported from
// SpiritsOfTheElid.Quest.js (1,377 lines).
//
// The words come from the "Spirits of the Elid"
// transcript page; this supplies the variant selector for
// every Nardah NPC in the quest, the start hook, the
// prose-condition answers (Awusah's 40 Prayer aside, the
// genie's sole check), the shrine cupboard / torn robes /
// ancestral key loop, the Water Ravine Dungeon (rope
// entry, ancestral door, three golem fights, three water
// channels), the genie's crevice and the statuette
// hand-in.
//
// Stages (varbit 1444 "elidquest", varp 616; rev-227
// capture 1788): 10 mayor's plea accepted, 20 Ghaslor's
// ballad/key on table, 25 key telegrabbed, 27 ancestral
// door opened, 30 lake door opened after the three
// channels, 35 spirits told of the statuette, 40 mayor
// named the crevice, 50 genie deal accepted, 55 sole
// traded for the statuette, 60 complete. Lost key/shoes
// are re-placed on login and lost torn robes can be
// searched again from the shrine cupboard.
//
// The seven side bits live in varbit 1445
// "elid_shiratti", 1446-1448 "elid_black/white/greygolem",
// 1449-1451 "elid_mining/thieving/rangingchannel" (all
// bits of varp 616); they are persisted in a player
// attribute and mirrored with SendVarbit because
// registerQuest only owns the stage varbit.
//
// Object ids (cache loc dump, all placed in Nardah / the
// Water Ravine Dungeon at y 9536-9599): 10382/10384
// closed cupboards and 10385-10387 search variants,
// 10399/10396 thieving/mining water-channel multilocs
// transformed by varbits 1450/1449, the 4763/4765 ranging
// target for varbit 1451, 10419-10429 dungeon doors,
// 10416 crevice and 10434 rope, 6382 root above the
// waterfall, 10438 statuette plinth / 10439 Elidinis
// Statuette (both absent from the cache map, so the
// plugin places them itself).
//
// Source: https://oldschool.runescape.wiki/w/Spirits_of_the_Elid
// and its quick guide (requirements 33 Magic / 37 Ranged /
// 37 Mining / 37 Thieving; rewards 2 QP, 8,000 Prayer,
// 1,000 Thieving, 1,000 Magic XP, Robe of Elidinis and
// the Nardah shrine). The golem/NPC ids come from the
// cache.
//
// Gaps/approximations (upstream's own, kept):
//   - The cache map's dungeon pockets are not all
//     walkable-connected, so every door interaction moves
//     the player across the doorway instead of swinging
//     the leaves; the ancestral door needs the key, both
//     robes equipped and (before completion) the ballad,
//     and afterwards leads to the lake. The black golem
//     door has no reachable adjacent tile at all, so
//     quest-door clicks are routed to the player's own
//     tile (handleObjectRoute) and the genie's crevice
//     door crosses from the recorded click side.
//   - Golem damage is filtered by the plugin to the
//     captured stab/slash/crush styles; the monster
//     definitions themselves have no weakness data.
//   - The mining channel needs a usable pickaxe and 37
//     Mining, the thieving channel 37 Thieving and the
//     ranging channel 37 Ranged (base levels).
//   - The rope descent plays the captured camera, fade,
//     landing tile and theme.
//   - The crevice darkness warning uses the shared
//     Darkness light-source check; no light source stops
//     the climb instead of applying bug damage.
//   - The key is telegrabbed as in OSRS; direct pickup
//     says it is out of reach.
//   - The plinth/statuette and the clearable channels
//     are world objects, so a restart restores the cache
//     map until the state is touched again.
//
// Go seams named: onNpcHitModify is OnCombatHitDamage
// here (the horror-from-the-deep precedent); the ranging
// target's CombatRange.canReach has no exported NPC
// combatant form, so reach is the route range (10 tiles,
// same plane) and the shot starts through Combat.Attack;
// the Darkness check reuses the Lost Tribe light-source
// tables (ltHasLightSource, abyssal lanterns/firemaking
// cape unmodelled); key availability is carried-or-steel-
// key-ring via "steel-key-ring:contains" (the
// KeyAvailability shape); the dungeon-exit placement is
// retried on rope use when no object manager was
// installed at registration.

const (
	sotePage      = "Spirits of the Elid"
	soteStartHook = "quest:spirits-of-the-elid:start"

	soteVarp                = 616
	soteVarbitStage         = 1444 // elidquest
	soteVarbitShiratti      = 1445 // elid_shiratti
	soteVarbitBlackGolem    = 1446 // elid_blackgolem
	soteVarbitWhiteGolem    = 1447 // elid_whitegolem
	soteVarbitGreyGolem     = 1448 // elid_greygolem
	soteVarbitMiningChannel = 1449 // elid_miningchannel
	soteVarbitThievingChan  = 1450 // elid_thievingchannel
	soteVarbitRangingChan   = 1451 // elid_rangingchannel

	// Native ELIDQUEST varbit values (Quest Helper
	// loadSteps / cache 1444).
	soteStageNotStarted = 0
	soteStageStarted    = 10
	soteStageBallad     = 20
	soteStageKey        = 25
	soteStageDungeon    = 27
	soteStageChannels   = 30
	soteStageSpirits    = 35
	soteStageMayor      = 40
	soteStageGenieDeal  = 50
	soteStageStatuette  = 55
	soteStageComplete   = 60

	soteAwusahNPC    = 4756
	soteGhaslorNPC   = 4745
	soteShirattiNPC  = 4760
	soteAliCarterNPC = 4746
	soteRokuhNPC     = 4761
	soteGaraiNPC     = 4749
	soteNkukuNPC     = 4748
	soteUsiNPC       = 4747
	soteHabibahNPC   = 4750
	soteMeskhenetNPC = 4751
	soteZahraNPC     = 4752
	soteGenieNPC     = 4738
	soteNirrieNPC    = 4739
	soteTirrieNPC    = 4740
	soteHallakNPC    = 4741
	soteBlackGolem   = 4742
	soteWhiteGolem   = 4743
	soteGreyGolem    = 4744

	soteKnifeItem          = 946
	soteFletchingKnifeItem = 31043
	soteRopeItem           = 954
	soteNeedleItem         = 1733
	soteThreadItem         = 1734
	soteStatuetteItem      = 6785
	soteRobeTopItem        = 6786
	soteRobeBottomItem     = 6787
	soteTornRobeTopItem    = 6788
	soteTornRobeBottomItem = 6789
	soteShoesItem          = 6790
	soteSoleItem           = 6791
	soteAncestralKeyItem   = 6792
	soteBalladItem         = 6793

	soteRootObject        = 6382  // above the waterfall
	soteCreviceObject     = 10416 // west of Nardah
	soteCreviceRopeObj    = 10434 // inside the crevice
	soteCaveExitObject    = 10417
	soteThievingChannel   = 10399 // elid_waterchannel_thieving_multiloc
	soteMiningChannel     = 10396 // elid_waterchannel_mining_multiloc
	sotePlinthMultiloc    = 10389 // elid_statuette_multiloc
	sotePlinthObject      = 10438
	soteStatuetteObject   = 10439
	soteCreviceDoor       = 10431 // genie's door
	soteCupboardClosed    = 10382
	soteCupboardOpen      = 10383
	soteCupboardRobesShut = 10384
	soteCupboardRobesOpen = 10385
	soteCupboardEmptyShut = 10386
	soteCupboardEmptyOpen = 10387

	soteBitsAttr        = "quest.spirits_of_the_elid.bits"
	soteBitShiratti     = 1 << 0
	soteBitBlackGolem   = 1 << 1
	soteBitWhiteGolem   = 1 << 2
	soteBitGreyGolem    = 1 << 3
	soteBitMiningChan   = 1 << 4
	soteBitThievingChan = 1 << 5
	soteBitRangingChan  = 1 << 6
	soteBitDealAccepted = 1 << 7
	soteBitCreviceRoped = 1 << 8
)

var (
	soteSpiritNPCs     = map[int]bool{soteNirrieNPC: true, soteTirrieNPC: true, soteHallakNPC: true}
	soteGolemNPCs      = map[int]bool{soteBlackGolem: true, soteWhiteGolem: true, soteGreyGolem: true}
	soteChatterNPCs    = map[int]bool{soteHabibahNPC: true, soteMeskhenetNPC: true, soteZahraNPC: true}
	soteAskingVariants = map[int]string{
		soteAliCarterNPC: "asking-around-the-town-ali-the-carter",
		soteRokuhNPC:     "asking-around-the-town-rokuh",
		soteGaraiNPC:     "asking-around-the-town-garai",
		soteNkukuNPC:     "asking-around-the-town-nkuku",
		soteUsiNPC:       "asking-around-the-town-usi",
	}
	// Cache gameval elid_ranging_target (not yet in
	// generated identifiers).
	soteRangingTargetNPCs = map[int]bool{4763: true, 4765: true}
	// The map places the multiloc 10389 at (3426,2930);
	// varbit 1444 resolves it to 10438 while the
	// statuette is missing and 10439 once it is returned.
	// The client sends the map parent id; keep the
	// resolved children for direct use.
	sotePlinthIDs         = map[int]bool{sotePlinthMultiloc: true, sotePlinthObject: true}
	soteStatuetteIDs      = map[int]bool{sotePlinthMultiloc: true, soteStatuetteObject: true}
	soteCupboardSearchIDs = map[int]bool{
		soteCupboardOpen:      true, // opened cupboard
		soteCupboardRobesOpen: true, // opened cupboard with robes
		soteCupboardEmptyOpen: true, // opened empty cupboard
	}
	soteLakeDoorIDs      = map[int]bool{10423: true, 10425: true} // + mirror
	soteAncestralDoorIDs = map[int]bool{10427: true, 10429: true} // + mirror
	soteGolemDoorIDs     = map[int]bool{10419: true, 10420: true, 10421: true}

	soteCupboardRobesTile = game.Location{X: 3420, Y: 2930, Z: 0}
	// The ancestral key sits on the shrine's wooden
	// table (elid_wooden_table).
	soteAncestralKeyTile = game.Location{X: 3432, Y: 2928, Z: 0}
	soteShoesTile        = game.Location{X: 3442, Y: 2917, Z: 0}
	// West of the ancestral door, where the rope lands
	// the player.
	soteDungeonEntryTile = game.Location{X: 3349, Y: 9536, Z: 0}
	// Past the ancestral door, at the white golem's door.
	soteGolemCorridorTile = game.Location{X: 3365, Y: 9544, Z: 0}
	// Lake side of the ancestral door, used once the
	// channels are clear.
	soteLakeEntryTile = game.Location{X: 3347, Y: 9563, Z: 0}
	// South side of the lake door, where the last channel
	// sends the player.
	soteLakeDoorApproachTile = game.Location{X: 3354, Y: 9559, Z: 0}
	soteDungeonExitTiles     = []game.Location{
		{X: 3349, Y: 9557, Z: 0},
		{X: 3347, Y: 9563, Z: 0},
	}
	soteWaterfallSurfaceTile = game.Location{X: 3369, Y: 3131, Z: 0}
	soteCreviceSurfaceTile   = game.Location{X: 3374, Y: 2903, Z: 0}
	soteCreviceFloorTile     = game.Location{X: 3373, Y: 9306, Z: 0}
	soteCreviceDoorNorthTile = game.Location{X: 3371, Y: 9316, Z: 0}
	soteCreviceDoorSouthTile = game.Location{X: 3371, Y: 9311, Z: 0}
)

// soteRoom is one golem room of the Water Ravine Dungeon.
type soteRoom struct {
	golemNPCID      int
	doorID          int
	approach        game.Location
	inside          game.Location
	spawn           game.Location
	channelTiles    []game.Location
	channelVariant  string
	channelObjectID int // 0 for the ranging room
	channelNPCs     bool
	channelBit      int
	golemBit        int
	skill           int
	skillLabel      string
}

var soteRooms = []*soteRoom{
	{
		golemNPCID: soteWhiteGolem, doorID: 10420,
		approach:        game.Location{X: 3365, Y: 9544, Z: 0},
		inside:          game.Location{X: 3365, Y: 9539, Z: 0},
		spawn:           game.Location{X: 3364, Y: 9544, Z: 0},
		channelTiles:    []game.Location{{X: 3365, Y: 9538, Z: 0}},
		channelVariant:  "the-waterfall-starting-the-water-flow-southern-room",
		channelObjectID: soteThievingChannel,
		channelBit:      soteBitThievingChan, golemBit: soteBitWhiteGolem,
		skill: game.SkillThieving, skillLabel: "Thieving",
	},
	{
		golemNPCID: soteGreyGolem, doorID: 10421,
		approach:        game.Location{X: 3370, Y: 9547, Z: 0},
		inside:          game.Location{X: 3377, Y: 9546, Z: 0},
		spawn:           game.Location{X: 3371, Y: 9547, Z: 0},
		channelTiles:    []game.Location{{X: 3378, Y: 9547, Z: 0}},
		channelVariant:  "the-waterfall-starting-the-water-flow-eastern-room",
		channelObjectID: soteMiningChannel,
		channelBit:      soteBitMiningChan, golemBit: soteBitGreyGolem,
		skill: game.SkillMining, skillLabel: "Mining",
	},
	{
		golemNPCID: soteBlackGolem, doorID: 10419,
		// The door at (3372,9556) has no reachable
		// neighbour on the cache collision map, so the
		// click is routed from here (3363,9556, verified
		// reachable) and never walks; see
		// handleObjectRoute.
		approach: game.Location{X: 3363, Y: 9556, Z: 0},
		inside:   game.Location{X: 3375, Y: 9555, Z: 0},
		spawn:    game.Location{X: 3362, Y: 9556, Z: 0},
		channelTiles: []game.Location{
			{X: 3376, Y: 9554, Z: 0},
			{X: 3376, Y: 9555, Z: 0},
		},
		channelVariant: "the-waterfall-starting-the-water-flow-northern-room",
		channelNPCs:    true,
		channelBit:     soteBitRangingChan, golemBit: soteBitBlackGolem,
		skill: game.SkillRanged, skillLabel: "Ranged",
	},
}

// OSRS requires stab/slash/crush (southern/eastern/
// northern golem). BonusManager melee bonus types (stab
// 0, slash 1, crush 2).
type soteWeakness struct {
	style int
	name  string
}

var soteGolemWeakness = map[int]soteWeakness{
	soteWhiteGolem: {game.BonusAttackStab, "stab"},
	soteGreyGolem:  {game.BonusAttackSlash, "slash"},
	soteBlackGolem: {game.BonusAttackCrush, "crush"},
}

func soteRoomByDoor(doorID int) *soteRoom {
	for _, room := range soteRooms {
		if room.doorID == doorID {
			return room
		}
	}
	return nil
}

type spiritsOfTheElid struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	dungeonExitPlaced bool
	trackedGolems     map[string]*game.NPC // "<username>:<doorId>" -> npc
	// doorClickSource is where each player clicked a
	// quest door, captured before the walk: the black
	// golem door and the crevice door have no walkable
	// contact tile, and door:toggle fires after the walk
	// (which can leave the player on the door tile
	// itself).
	doorClickSource map[*game.Player]soteDoorClick
}

type soteDoorClick struct {
	loc      game.Location
	objectID int
}

// ---- bits / stage helpers ----

func (s *spiritsOfTheElid) bits(p *game.Player) int { return p81Attr(p, soteBitsAttr) }

func (s *spiritsOfTheElid) hasBit(p *game.Player, bit int) bool {
	return s.bits(p)&bit != 0
}

func (s *spiritsOfTheElid) setBit(p *game.Player, bit int) {
	p.SetAttribute(soteBitsAttr, s.bits(p)|bit)
	s.syncVarbits(p)
}

func (s *spiritsOfTheElid) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	value := s.bits(p)
	send := func(id, bit int) {
		v := 0
		if value&bit != 0 {
			v = 1
		}
		sender.SendVarbit(id, v)
	}
	send(soteVarbitShiratti, soteBitShiratti)
	send(soteVarbitBlackGolem, soteBitBlackGolem)
	send(soteVarbitWhiteGolem, soteBitWhiteGolem)
	send(soteVarbitGreyGolem, soteBitGreyGolem)
	send(soteVarbitMiningChannel, soteBitMiningChan)
	send(soteVarbitThievingChan, soteBitThievingChan)
	send(soteVarbitRangingChan, soteBitRangingChan)
}

func (s *spiritsOfTheElid) questActive(p *game.Player) bool {
	return s.quest.GetStage(p) >= soteStageStarted && !s.quest.IsComplete(p)
}

func soteWearingRobes(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	return p.Equipment().ItemAt(game.BodySlot).ID() == soteRobeTopItem &&
		p.Equipment().ItemAt(game.LegSlot).ID() == soteRobeBottomItem
}

func soteHasRobePiece(p *game.Player) bool {
	return p81Has(p, soteTornRobeTopItem, 1) || p81Has(p, soteTornRobeBottomItem, 1) ||
		p81Has(p, soteRobeTopItem, 1) || p81Has(p, soteRobeBottomItem, 1)
}

func (s *spiritsOfTheElid) allChannelsClear(p *game.Player) bool {
	for _, room := range soteRooms {
		if !s.hasBit(p, room.channelBit) {
			return false
		}
	}
	return true
}

func soteSameTile(loc, tile game.Location) bool {
	return loc.X == tile.X && loc.Y == tile.Y
}

func (s *spiritsOfTheElid) replaceObject(object plugins.GameObject, newID int) {
	if object == nil {
		return
	}
	manager := s.api.GetObjectManager()
	if manager == nil {
		return
	}
	var privateArea *game.PrivateArea
	if concrete, ok := object.(*game.GameObject); ok {
		privateArea = concrete.PrivateArea()
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(newID, object.Location(),
		object.Type(), object.Face(), privateArea), true)
}

func (s *spiritsOfTheElid) placeWorldObject(id int, tile game.Location) {
	manager := s.api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.Register(game.NewGameObject(id, tile, 10, 0, nil), true)
}

func (s *spiritsOfTheElid) ensureDungeonExit() {
	if s.dungeonExitPlaced {
		return
	}
	if s.api.GetObjectManager() == nil {
		return // retried on rope use
	}
	s.dungeonExitPlaced = true
	for _, tile := range soteDungeonExitTiles {
		s.placeWorldObject(soteCaveExitObject, tile)
	}
}

// ---- journal ----

func (s *spiritsOfTheElid) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= soteStageComplete:
		return []string{
			"<str>Awusah the Mayor asked me to lift the curse on Nardah.</str>",
			"<str>I found the ancestral key and robes in the shrine, cleared the</str>",
			"<str>three channels of the Water Ravine Dungeon and spoke with the</str>",
			"<str>spirits of the Elid. I recovered the statuette of Elidinis from</str>",
			"<str>the genie and returned it to the shrine.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= soteStageStatuette:
		return []string{
			"<str>Awusah the Mayor asked me to lift the curse on Nardah.</str>",
			"<str>The spirits of the Elid cursed the town for throwing away their</str>",
			"<str>statuette of Elidinis.</str>",
			"",
			"I traded the mayor's sole to the genie for the statuette.",
			"I should put it back on its <col=800000>plinth</col> in the shrine.",
		}
	case stage >= soteStageMayor:
		return []string{
			"<str>Awusah the Mayor asked me to lift the curse on Nardah.</str>",
			"<str>The spirits of the Elid cursed the town for throwing away their</str>",
			"<str>statuette of Elidinis.</str>",
			"",
			"Awusah says the statuette was thrown into a crevice west of",
			"Nardah. I should take his <col=800000>shoes</col>, cut out a",
			"<col=800000>sole</col> and give it to the <col=800000>genie</col> in the crevice.",
		}
	case stage >= soteStageSpirits:
		return []string{
			"<str>Awusah the Mayor asked me to lift the curse on Nardah.</str>",
			"<str>I spoke with the spirits of the Elid at the source of the river.</str>",
			"",
			"The curse will lift when the statuette of Elidinis is returned to",
			"the shrine. I should ask <col=800000>Awusah</col> where it was thrown.",
		}
	case stage >= soteStageChannels:
		return []string{
			"<str>Awusah the Mayor asked me to lift the curse on Nardah.</str>",
			"<str>I entered the Water Ravine Dungeon and cleared its channels.</str>",
			"",
			"I should talk to the <col=800000>spirits</col> by the lake in the dungeon.",
		}
	case stage >= soteStageKey:
		return []string{
			"<str>Awusah the Mayor asked me to lift the curse on Nardah.</str>",
			"<str>Ghaslor gave me the ballad of Jareesh and I found the torn robes</str>",
			"<str>and ancestral key in the shrine.</str>",
			"",
			"I repaired the robes with a needle and thread.",
			"I must wear the <col=800000>robes of Elidinis</col> and take the",
			"<col=800000>ancestral key</col> and <col=800000>ballad</col> to the",
			"waterfall north of Nardah.",
		}
	case stage >= soteStageBallad:
		return []string{
			"<str>Awusah the Mayor asked me to lift the curse on Nardah.</str>",
			"<str>Ghaslor the Elder gave me the ballad of Jareesh.</str>",
			"",
			"I should search the <col=800000>cupboards</col> in the shrine north",
			"of Nardah's fountain for the robes and key.",
		}
	case stage >= soteStageStarted:
		return []string{
			"Awusah the Mayor has asked me to find out why Nardah is cursed.",
			"I should ask the <col=800000>townsfolk</col> about the curse, starting",
			"with <col=800000>Ghaslor the Elder</col> in the north-east of town.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Awusah the Mayor</col>",
		"in <col=800000>Nardah</col>, in the southern Kharidian Desert.",
	}
}

// ---- dialogue variant selection ----

func (s *spiritsOfTheElid) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	stage := s.quest.GetStage(p)
	variant := ""
	switch {
	case ctx.NpcID == soteAwusahNPC:
		if s.quest.IsComplete(p) {
			return nil // dedicated after-quest page
		}
		switch {
		case stage <= soteStageNotStarted:
			variant = "starting-off"
		case stage < soteStageSpirits:
			variant = "starting-off-talking-to-awusah-after-starting-the-quest"
		case stage < soteStageMayor:
			variant = "the-crevice-talking-to-awusah-the-mayor"
		case stage < soteStageGenieDeal:
			variant = "the-crevice-talking-to-awusah-the-mayor-again"
		case stage < soteStageStatuette:
			variant = "sole-split-talking-to-the-mayor-again"
		default:
			variant = "sole-split-talking-to-the-mayor-with-the-statuette"
		}
	case ctx.NpcID == soteGhaslorNPC:
		if s.quest.IsComplete(p) {
			return nil
		}
		if stage >= soteStageSpirits {
			variant = "the-crevice-talking-to-ghaslor-the-elder"
		} else {
			variant = "starting-off-talking-to-ghaslor-the-elder"
		}
	case ctx.NpcID == soteShirattiNPC:
		if s.quest.IsComplete(p) {
			return nil
		}
		switch {
		case stage >= soteStageStatuette:
			variant = "sole-split-talking-to-shiratti-with-the-statuette"
		case stage >= soteStageSpirits:
			variant = "the-crevice-talking-to-shiratti-the-custodian"
		default:
			variant = "starting-off-talking-to-shiratti-the-custodian"
		}
	case soteAskingVariants[ctx.NpcID] != "":
		if stage >= soteStageStarted && stage < soteStageSpirits {
			variant = soteAskingVariants[ctx.NpcID]
		}
	case ctx.NpcID == soteGenieNPC:
		switch {
		case stage < soteStageMayor:
			return nil
		case stage >= soteStageStatuette:
			if !s.quest.IsComplete(p) && !p81Has(p, soteStatuetteItem, 1) {
				variant = "sole-split-talking-to-the-genie-after-losing-the-statuette"
			}
		case !s.hasBit(p, soteBitDealAccepted):
			variant = "the-crevice-talking-to-the-genie"
		case p81Has(p, soteSoleItem, 1):
			variant = "sole-split-returning-to-the-genie-with-the-mayor-s-sole"
		default:
			variant = "the-crevice-talking-to-the-genie-again-after-accepting-his-deal"
		}
	case soteSpiritNPCs[ctx.NpcID]:
		if s.quest.IsComplete(p) {
			return nil
		}
		if stage > soteStageChannels {
			variant = "the-waterfall-talking-to-the-spirits-of-the-elid-again-after-learning-about-the-statuette"
		} else {
			variant = "the-waterfall-talking-to-the-spirits-of-the-elid"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(sotePage, variant)
}

func (s *spiritsOfTheElid) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	if event.NpcID == soteAwusahNPC && strings.Contains(value, "at least 40 prayer") {
		return p81Answer(p.Skills().CurrentLevel(game.SkillPrayer) >= 40)
	}
	if event.NpcID == soteGenieNPC {
		if strings.Contains(value, "does not have a sole") {
			return p81Answer(!p81Has(p, soteSoleItem, 1))
		}
		if strings.Contains(value, "has a sole") {
			return p81Answer(p81Has(p, soteSoleItem, 1))
		}
	}
	return nil
}

// ---- dialogue side effects ----

func (s *spiritsOfTheElid) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	if npcID == soteGenieNPC {
		s.api.EmitCustomEvent("diary:task", map[string]any{
			"player": p, "diary": "desert", "task": "visit-the-genie",
		})
	}
	if npcID == soteAwusahNPC && s.quest.GetStage(p) == soteStageSpirits {
		if strings.Contains(text, "deep crevice in the desert to the west") {
			s.quest.SetStage(p, soteStageMayor)
			s.ensureShoes(p)
		}
		return
	}
	if soteSpiritNPCs[npcID] && s.quest.GetStage(p) == soteStageChannels {
		if strings.Contains(text, "throw away a statuette of Elidinis") {
			s.quest.SetStage(p, soteStageSpirits)
		}
		return
	}
	if npcID == soteShirattiNPC && s.questActive(p) && !s.hasBit(p, soteBitShiratti) {
		s.setBit(p, soteBitShiratti)
	}
}

func (s *spiritsOfTheElid) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != soteGenieNPC {
		return
	}
	if strings.Contains(strings.ToLower(event.Option), "agree to the deal") {
		s.setBit(event.Player, soteBitDealAccepted)
		stage := s.quest.GetStage(event.Player)
		if stage >= soteStageMayor && stage < soteStageGenieDeal {
			s.quest.SetStage(event.Player, soteStageGenieDeal)
		}
	}
}

func (s *spiritsOfTheElid) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID, text := event.Player, event.NPCID, event.StepID, event.Text
	if stepID == "4JXIDh" && npcID == soteGhaslorNPC {
		// "Ghaslor hands you a scroll."
		event.Handled = true
		if !p81Has(p, soteBalladItem, 1) {
			p81Give(p, soteBalladItem, 1)
		}
		if s.quest.GetStage(p) == soteStageStarted {
			s.quest.SetStage(p, soteStageBallad)
		}
		s.ensureAncestralKey(p)
		if text != "" {
			p.SendMessage(text)
		}
		return
	}
	if stepID == "CqbO1I" || stepID == "UDr1XL" {
		// "You trade the sole for the statuette." The
		// first deal advances to 55; the recorded
		// lost-statuette conversation trades another sole
		// at 55.
		event.Handled = true
		stage := s.quest.GetStage(p)
		firstDeal := stepID == "CqbO1I" && stage == soteStageGenieDeal
		replacement := stepID == "UDr1XL" && stage >= soteStageStatuette &&
			!s.quest.IsComplete(p) && !p81Has(p, soteStatuetteItem, 1) &&
			p81Has(p, soteSoleItem, 1)
		if firstDeal || replacement {
			if p81Has(p, soteSoleItem, 1) {
				p81Delete(p, soteSoleItem, 1)
			}
			if !p81Has(p, soteStatuetteItem, 1) {
				p81Give(p, soteStatuetteItem, 1)
			}
			if firstDeal {
				s.quest.SetStage(p, soteStageStatuette)
			}
		}
		if text != "" {
			p.SendMessage(text)
		}
		return
	}
	if stepID == "G39MGw" {
		// "Congratulations! Quest complete!" - the
		// statuette lands on its plinth.
		event.Handled = true
		event.End = true
		if !s.quest.IsComplete(p) && s.quest.GetStage(p) >= soteStageStatuette {
			s.quest.Complete(p, CompleteOptions{})
		}
	}
}

// Wiki: 37 Thieving, 37 Mining, 37 Ranged and 33 Magic.
var soteRequiredSkills = []struct {
	skill int
	level int
	label string
}{
	{game.SkillThieving, 37, "Thieving"},
	{game.SkillMining, 37, "Mining"},
	{game.SkillRanged, 37, "Ranged"},
	{game.SkillMagic, 33, "Magic"},
}

func (s *spiritsOfTheElid) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != soteAwusahNPC || event.Hook != soteStartHook {
		return
	}
	p := event.Player
	if s.quest.GetStage(p) != soteStageNotStarted {
		return
	}
	missing := false
	for _, req := range soteRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need a " + req.label + " level of at least " +
				itoa(req.level) + " to start this quest.")
			missing = true
		}
	}
	if missing {
		return
	}
	s.quest.SetStage(p, soteStageStarted)
}

// talkToChatter: Habibah, Meskhenet and Zahra share one
// wiki voice ("Habibah/Meskhenet/Zahra") but their
// id-index pages only carry the idle dialogues, so the
// quest lines are played from the shared page directly.
func (s *spiritsOfTheElid) talkToChatter(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !soteChatterNPCs[event.NpcID] {
		return false
	}
	stage := s.quest.GetStage(event.Player)
	if stage < soteStageStarted || stage >= soteStageSpirits {
		return false
	}
	event.Handled = true
	variant := "asking-around-the-town-habibah-meskhenet-and-zahra"
	if stage >= soteStageSpirits {
		variant = "asking-around-the-town-habibah-meskhenet-and-zahra-after-talking-to-nirrie-and-hallak"
	}
	s.rt.startTranscript(event.Player, event.NpcID, sotePage, variant, event.NPC)
	return true
}

// ---- items: robes, shoes, key, crevice, statuette ----

func (s *spiritsOfTheElid) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	contains := func(id int) bool { return ids[0] == id || ids[1] == id }
	if contains(soteNeedleItem) {
		torn := 0
		if contains(soteTornRobeTopItem) {
			torn = soteTornRobeTopItem
		} else if contains(soteTornRobeBottomItem) {
			torn = soteTornRobeBottomItem
		}
		if torn == 0 {
			return
		}
		event.Handled = true
		if !p81Has(p, soteThreadItem, 1) {
			p.SendMessage("You need some thread to repair the robe.")
			return
		}
		p81Delete(p, torn, 1)
		p81Delete(p, soteThreadItem, 1)
		if torn == soteTornRobeTopItem {
			p81Give(p, soteRobeTopItem, 1)
		} else {
			p81Give(p, soteRobeBottomItem, 1)
		}
		p.SendMessage("You repair the torn robe with your needle and thread.")
		return
	}
	if !contains(soteShoesItem) {
		return
	}
	if !contains(soteKnifeItem) && !contains(soteFletchingKnifeItem) {
		return
	}
	event.Handled = true
	if s.nearMayor(p) {
		s.rt.startTranscript(p, soteAwusahNPC, sotePage,
			"sole-split-attempting-to-cut-the-mayor-s-shoes-in-his-presence", nil)
		return
	}
	p81Delete(p, soteShoesItem, 1)
	p81Give(p, soteSoleItem, 2)
	s.rt.startTranscript(p, soteAwusahNPC, sotePage,
		"sole-split-cutting-the-mayor-s-shoes", nil)
}

func (s *spiritsOfTheElid) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.NpcID != soteAwusahNPC || event.ItemID != soteKnifeItem {
		return
	}
	if s.quest.GetStage(event.Player) < soteStageMayor {
		return
	}
	event.Handled = true
	s.rt.startTranscript(event.Player, soteAwusahNPC, sotePage,
		"sole-split-using-a-knife-on-awusah-the-mayor", event.Target)
}

func (s *spiritsOfTheElid) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	switch {
	case itemID == soteRopeItem && objectID == soteRootObject:
		event.Handled = true
		if !p81Has(p, soteRopeItem, 1) {
			p.SendMessage("You need a rope to climb down here.")
			return
		}
		p81Delete(p, soteRopeItem, 1)
		s.ensureDungeonExit()
		s.playRopeDescent(p)
		p.SendMessage("You tie the rope to the root and climb down into the cave.")
	case itemID == soteRopeItem && objectID == soteCreviceObject:
		event.Handled = true
		if !p81Has(p, soteRopeItem, 1) {
			p.SendMessage("You need a rope to climb down here.")
			return
		}
		p81Delete(p, soteRopeItem, 1)
		s.setBit(p, soteBitCreviceRoped)
		p.SendMessage("You tie the rope to the crevice.")
	case itemID == soteStatuetteItem && sotePlinthIDs[objectID]:
		event.Handled = true
		if !s.questActive(p) || s.quest.GetStage(p) < soteStageStatuette {
			return
		}
		p81Delete(p, soteStatuetteItem, 1)
		s.rt.startTranscript(p, soteAwusahNPC, sotePage,
			"sole-split-using-the-statuette-on-the-plinth", nil)
	}
}

// soteSender is the session surface the rope descent
// sends through (camera, song).
type soteSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendSong(trackID int)
}

func soteSenderOf(p *game.Player) soteSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(soteSender)
	return sender
}

// playRopeDescent: capture 1788 descent camera, fade,
// teleport to (3349,9536), reset and theme.
func (s *spiritsOfTheElid) playRopeDescent(p *game.Player) {
	if sender := soteSenderOf(p); sender != nil {
		motion := protocol.CameraMotionRates(1, 200, false)
		sender.SendCameraMoveTo(3368, 3134, 1175, motion)
		sender.SendCameraLookAt(3372, 3130, 25, motion)
	}
	s.scenes.Fade(p, true)
	s.scenes.Later(p, 2, func() {
		p81Move(p, soteDungeonEntryTile)
		if sender := soteSenderOf(p); sender != nil {
			sender.SendCameraReset()
			sender.SendSong(462)
		}
		s.scenes.Fade(p, false)
		s.scenes.Later(p, 2, func() { s.scenes.CloseFade(p) })
	})
}

// handleTransitionInterrupted: logout/death during the
// rope fade cancels pending ticks and leaves no half-open
// transition.
func (s *spiritsOfTheElid) handleTransitionInterrupted(p *game.Player) {
	if p == nil {
		return
	}
	s.scenes.Cancel(p)
	s.scenes.CloseFade(p)
	s.scenes.Controls(p, false, false)
	if sender := soteSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

func (s *spiritsOfTheElid) handleGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != soteAncestralKeyItem {
		return
	}
	// The key sits in the shrine's alcove: OSRS requires
	// Telekinetic Grab.
	event.Handled = true
	event.Player.SendMessage("You can't reach that from here.")
}

// ---- cupboards ----

func (s *spiritsOfTheElid) openCupboard(event *plugins.ObjectInteractionEvent) bool {
	switch event.ObjectID {
	case soteCupboardClosed:
		event.Handled = true
		s.replaceObject(event.Object, soteCupboardOpen)
		return true
	case soteCupboardRobesShut:
		event.Handled = true
		s.replaceObject(event.Object, soteCupboardRobesOpen)
		return true
	case soteCupboardEmptyShut:
		event.Handled = true
		s.replaceObject(event.Object, soteCupboardEmptyOpen)
		return true
	}
	return false
}

func (s *spiritsOfTheElid) searchCupboard(event *plugins.ObjectInteractionEvent) bool {
	if !soteCupboardSearchIDs[event.ObjectID] {
		return false
	}
	p := event.Player
	event.Handled = true
	if !soteSameTile(event.Location, soteCupboardRobesTile) {
		p.SendMessage("You find nothing interesting.")
		return true
	}
	if soteHasRobePiece(p) {
		p.SendMessage("You find nothing interesting.")
		return true
	}
	if p81FreeSlots(p) < 2 {
		p.SendMessage("You need two free inventory spaces.")
		return true
	}
	p81Give(p, soteTornRobeTopItem, 1)
	p81Give(p, soteTornRobeBottomItem, 1)
	s.replaceObject(event.Object, soteCupboardEmptyOpen)
	s.rt.startTranscript(p, soteShirattiNPC, sotePage,
		"starting-off-searching-the-north-western-cupboard", nil)
	if s.quest.GetStage(p) < soteStageBallad {
		s.quest.SetStage(p, soteStageBallad)
	}
	return true
}

func (s *spiritsOfTheElid) shutCupboard(event *plugins.ObjectInteractionEvent) bool {
	switch event.ObjectID {
	case soteCupboardOpen:
		event.Handled = true
		s.replaceObject(event.Object, soteCupboardClosed)
		return true
	case soteCupboardRobesOpen:
		event.Handled = true
		s.replaceObject(event.Object, soteCupboardRobesShut)
		return true
	case soteCupboardEmptyOpen:
		event.Handled = true
		s.replaceObject(event.Object, soteCupboardEmptyShut)
		return true
	}
	return false
}

// ---- doors (the shared Doors plugin exposes door:toggle first) ----

func soteIsQuestDoor(objectID int) bool {
	return soteLakeDoorIDs[objectID] || soteAncestralDoorIDs[objectID] ||
		soteGolemDoorIDs[objectID] || objectID == soteCreviceDoor
}

// handleObjectRoute: none of the black golem door's four
// neighbours is reachable on the cache collision map
// ((3371,9556) and (3373,9556) are standable but walled
// off, the two axis tiles are blocked), so walk-to-object
// never fires the click. Route every quest-door click to
// the tile the player is already on, as CurrentAffairs
// does for its aquariums, and remember that click
// position for door:toggle (which runs after the walk).
func (s *spiritsOfTheElid) handleObjectRoute(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || !soteIsQuestDoor(event.ObjectID) {
		return
	}
	source := event.SourceLocation
	s.doorClickSource[event.Player] = soteDoorClick{loc: source, objectID: event.ObjectID}
	destination := source
	event.Destination = &destination
}

func (s *spiritsOfTheElid) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	switch {
	case soteAncestralDoorIDs[objectID]:
		event.Handled = true
		s.useAncestralDoor(p)
	case soteLakeDoorIDs[objectID]:
		event.Handled = true
		s.openLakeDoor(p)
	case soteGolemDoorIDs[objectID]:
		event.Handled = true
		s.openGolemDoor(p, soteRoomByDoor(objectID))
	case objectID == soteCreviceDoor:
		event.Handled = true
		// The genie's door sits in a one-tile wall gap:
		// crossing depends on the side the player clicked
		// from, and the walk can leave them on the door
		// tile (y=9312), so use the click-time tile, not
		// the post-walk one.
		clickY := p.Location().Y
		if source, ok := s.doorClickSource[p]; ok && source.objectID == objectID {
			clickY = source.loc.Y
		}
		delete(s.doorClickSource, p)
		if clickY > 9312 {
			p81Move(p, soteCreviceDoorSouthTile)
		} else {
			p81Move(p, soteCreviceDoorNorthTile)
		}
	}
}

func (s *spiritsOfTheElid) openLakeDoor(p *game.Player) {
	if !s.allChannelsClear(p) {
		p.SendMessage("The door is locked.")
		return
	}
	p81Move(p, soteLakeEntryTile)
	if s.quest.GetStage(p) < soteStageChannels {
		s.quest.SetStage(p, soteStageChannels)
	}
}

// soteHasKey is KeyAvailability.hasKey: carried, or
// stored in a carried steel key ring.
func (s *spiritsOfTheElid) hasKey(p *game.Player, itemID int) bool {
	if p81Has(p, itemID, 1) {
		return true
	}
	request := map[string]any{"player": p, "itemId": itemID, "available": false}
	s.api.EmitCustomEvent("steel-key-ring:contains", request)
	available, _ := request["available"].(bool)
	return available
}

func (s *spiritsOfTheElid) useAncestralDoor(p *game.Player) {
	if !s.hasKey(p, soteAncestralKeyItem) {
		p.SendMessage("The door is locked.")
		return
	}
	questDone := s.quest.IsComplete(p)
	if !soteWearingRobes(p) || (!questDone && !p81Has(p, soteBalladItem, 1)) {
		s.rt.startTranscript(p, soteAwusahNPC, sotePage,
			"the-waterfall-attempting-to-open-the-door-without-the-robes-of-elidinis-equipped", nil)
		return
	}
	s.rt.startTranscript(p, soteAwusahNPC, sotePage,
		"the-waterfall-opening-the-door-with-the-robes-equipped", nil)
	if s.quest.GetStage(p) >= soteStageChannels {
		p81Move(p, soteLakeEntryTile)
	} else {
		p81Move(p, soteGolemCorridorTile)
	}
	if s.quest.GetStage(p) < soteStageDungeon {
		s.quest.SetStage(p, soteStageDungeon)
	}
}

func soteGolemKeyFor(p *game.Player, room *soteRoom) string {
	return p.Username + ":" + itoa(room.doorID)
}

func (s *spiritsOfTheElid) openGolemDoor(p *game.Player, room *soteRoom) {
	if room == nil {
		return
	}
	if !s.hasBit(p, room.golemBit) {
		key := soteGolemKeyFor(p, room)
		existing := s.trackedGolems[key]
		if existing == nil || existing.CurrentHitpoints() <= 0 {
			if npc := p81SpawnOwner(s.api, room.golemNPCID, room.spawn, p); npc != nil {
				s.trackedGolems[key] = npc
			}
		}
		s.rt.startTranscript(p, room.golemNPCID, sotePage,
			"the-waterfall-guardian-golem-attempting-to-open-a-door-before-defeating-the-golem", nil)
		return
	}
	if sotePlayerInsideRoom(room, p.Location()) {
		p81Move(p, room.approach)
	} else {
		p81Move(p, room.inside)
	}
}

func sotePlayerInsideRoom(room *soteRoom, loc game.Location) bool {
	switch room.doorID {
	case 10420: // white
		return loc.Y <= 9541
	case 10421: // grey
		return loc.X >= 3375
	}
	return loc.X >= 3374
}

// ---- water channels ----

func (s *spiritsOfTheElid) clearChannel(p *game.Player, room *soteRoom) {
	if s.hasBit(p, room.channelBit) {
		p.SendMessage("The channel is already clear.")
		return
	}
	if !s.hasBit(p, room.golemBit) {
		p.SendMessage("You may not pass!")
		return
	}
	if !s.hasChannelSkill(p, room) {
		return
	}
	s.setBit(p, room.channelBit)
	s.rt.startTranscript(p, room.golemNPCID, sotePage, room.channelVariant, nil)
	s.moveToNextChannel(p)
}

func (s *spiritsOfTheElid) handleChannelClear(event *plugins.ObjectInteractionEvent) bool {
	for _, room := range soteRooms {
		if room.channelObjectID == 0 || room.channelObjectID != event.ObjectID {
			continue
		}
		for _, tile := range room.channelTiles {
			if soteSameTile(event.Location, tile) {
				event.Handled = true
				s.clearChannel(event.Player, room)
				return true
			}
		}
	}
	return false
}

// handleRangingTargetRoute: the target is shot across
// the channel; the default walk-to range 1 never reaches
// it.
func (s *spiritsOfTheElid) handleRangingTargetRoute(event *plugins.NpcRouteEvent) {
	if event == nil || event.ClickType == 0 {
		return
	}
	if soteRangingTargetNPCs[event.NpcID] {
		event.Range = 10
	}
}

// handleRangingTarget: the northern room is cleared by
// shooting the ranging target, not an object.
func (s *spiritsOfTheElid) handleRangingTarget(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !soteRangingTargetNPCs[event.NpcID] {
		return false
	}
	var room *soteRoom
	for _, candidate := range soteRooms {
		if candidate.skill == game.SkillRanged && candidate.channelNPCs {
			room = candidate
		}
	}
	if room == nil {
		return false
	}
	if strings.ToLower(p81NpcOptionOf(event)) != "shoot" {
		return false
	}
	p := event.Player
	if !s.questActive(p) || s.quest.GetStage(p) < soteStageDungeon ||
		s.quest.GetStage(p) >= soteStageChannels {
		return false
	}
	if event.NPC != nil && event.NPC.Owner() != nil && event.NPC.Owner() != p {
		return false
	}
	weapon, ammo := game.ResolveRangedData(p)
	if weapon == nil {
		p.SendMessage("You need a ranged weapon to shoot the target.")
		return false
	}
	p.GetCombat().SetRangedWeapon(weapon)
	p.GetCombat().SetAmmunition(ammo)
	// One arrow is enough, even for a dark bow
	// (RangedCombatMethod.arrowsPerShot).
	if !game.CheckAmmo(p, 1, true) {
		return false
	}
	if event.NPC != nil {
		loc, target := p.Location(), event.NPC.Location()
		dx, dy := loc.X-target.X, loc.Y-target.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if loc.Z != target.Z || dx > 10 || dy > 10 {
			p.SendMessage("You can't reach the target.")
			return false
		}
	}
	event.Handled = true
	if event.NPC != nil {
		p.GetCombat().Attack(&event.NPC.Mobile)
	}
	s.clearChannel(p, room)
	return true
}

// moveToNextChannel: the cache map's dungeon is a set of
// disconnected pockets, so clearing a channel walks the
// player onward to the next door (or the lake door) as
// the wiki's "go through the remaining door" would.
func (s *spiritsOfTheElid) moveToNextChannel(p *game.Player) {
	for _, room := range soteRooms {
		if !s.hasBit(p, room.channelBit) {
			p81Move(p, room.approach)
			return
		}
	}
	p81Move(p, soteLakeDoorApproachTile)
}

func (s *spiritsOfTheElid) hasChannelSkill(p *game.Player, room *soteRoom) bool {
	if p.Skills().MaxLevel(room.skill) < 37 {
		if room.skill == game.SkillRanged {
			p.SendMessage("You need a Ranged level of at least 37 to shoot down the target.")
		} else {
			p.SendMessage("You need a " + room.skillLabel +
				" level of at least 37 to clear this channel.")
		}
		return false
	}
	if room.skill == game.SkillMining {
		request := &mining.BestPickaxeRequest{Player: p}
		s.rt.emitEvent("mining:best-pickaxe", request)
		if request.Pickaxe == nil {
			p.SendMessage("You need a pickaxe to clear this channel.")
			return false
		}
	}
	return true
}

// ---- crevice, dungeon exit and the statuette ----

func (s *spiritsOfTheElid) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	option := p81OptionOf(event)
	for _, room := range soteRooms {
		if room.channelObjectID != 0 && room.channelObjectID == objectID && option == "clear" {
			s.handleChannelClear(event)
			return
		}
	}
	switch {
	case objectID == soteCreviceObject && option == "climb-down":
		event.Handled = true
		if !s.hasBit(p, soteBitCreviceRoped) {
			p.SendMessage("You need to tie a rope to the crevice before climbing down.")
			return
		}
		if !ltHasLightSource(p) {
			p.SendMessage("It is far too dark in there. I will need a light source.")
			return
		}
		p81Move(p, soteCreviceFloorTile)
	case objectID == soteCreviceRopeObj && option == "climb":
		event.Handled = true
		p81Move(p, soteCreviceSurfaceTile)
	case objectID == soteCaveExitObject && option == "leave":
		event.Handled = true
		p81Move(p, soteWaterfallSurfaceTile)
	case soteStatuetteIDs[objectID] && option == "pray-at":
		event.Handled = true
		s.prayAtStatuette(p)
	}
}

func (s *spiritsOfTheElid) prayAtStatuette(p *game.Player) {
	skills := p.Skills()
	prayerBefore := skills.CurrentLevel(game.SkillPrayer)
	p.PerformAnimation(645, 0)
	skills.SetCurrentLevels(game.SkillHitpoints, skills.MaxLevel(game.SkillHitpoints))
	skills.UpdateSkill(game.SkillHitpoints)
	skills.SetCurrentLevels(game.SkillPrayer, skills.MaxLevel(game.SkillPrayer))
	skills.UpdateSkill(game.SkillPrayer)
	p.SendMessage("You feel Elidinis' blessing restore you.")
	// The Desert Diary's "Pray at the Elidinis statuette
	// in Nardah" needs a prayer to restore (Wiki).
	if prayerBefore < skills.MaxLevel(game.SkillPrayer) {
		s.api.EmitCustomEvent("diary:task", map[string]any{
			"player": p, "diary": "desert",
			"task": "pray-at-the-elidinis-statuette-in-nardah",
		})
	}
}

// ---- golem deaths ----

// handleGolemHit: only the matching melee style can hurt
// a guardian golem (upstream onNpcHitModify;
// OnCombatHitDamage carries the same facts).
func (s *spiritsOfTheElid) handleGolemHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	weakness, ok := soteGolemWeakness[npc.ID]
	if !ok {
		return
	}
	damage, _ := event.Damage.(*game.HitDamage)
	if event.CombatType != plugins.CombatTypeMelee {
		if damage != nil {
			damage.SetDamage(0)
		}
		return
	}
	player := event.Attacker.AsPlayer()
	if player != nil {
		if fightType := player.GetCombat().FightType(); fightType != nil &&
			fightType.BonusType == weakness.style {
			return
		}
	}
	dealt := 0
	if damage != nil {
		dealt = damage.Damage()
		damage.SetDamage(0)
	}
	if player != nil && dealt > 0 {
		player.SendMessage("You can only damage this golem with the " +
			weakness.name + " attack style.")
	}
}

func (s *spiritsOfTheElid) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || !soteGolemNPCs[event.NpcID] {
		return
	}
	var room *soteRoom
	for _, candidate := range soteRooms {
		if candidate.golemNPCID == event.NpcID {
			room = candidate
		}
	}
	if room == nil {
		return
	}
	delete(s.trackedGolems, soteGolemKeyFor(event.Killer, room))
	if !s.questActive(event.Killer) {
		return
	}
	s.setBit(event.Killer, room.golemBit)
	s.rt.startTranscript(event.Killer, event.NpcID, sotePage,
		"the-waterfall-guardian-golem-after-defeating-a-golem", nil)
}

// ---- mayor's shoes ----

func (s *spiritsOfTheElid) nearMayor(p *game.Player) bool {
	if s.rt.npcsFunc == nil {
		return false
	}
	loc := p.Location()
	for _, npc := range s.rt.npcsFunc() {
		if npc == nil || npc.ID != soteAwusahNPC {
			continue
		}
		npcLoc := npc.Location()
		dx, dy := npcLoc.X-loc.X, npcLoc.Y-loc.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx <= 3 && dy <= 3 {
			return true
		}
	}
	return false
}

func (s *spiritsOfTheElid) ensureGroundItem(p *game.Player, itemID int, tile game.Location) {
	manager := s.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, itemID, tile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, tile,
		itemID, 1, nil, false, -1, false, nil))
}

func (s *spiritsOfTheElid) ensureAncestralKey(p *game.Player) {
	stage := s.quest.GetStage(p)
	if stage < soteStageBallad || stage >= soteStageStatuette {
		return
	}
	if s.hasKey(p, soteAncestralKeyItem) {
		return
	}
	s.ensureGroundItem(p, soteAncestralKeyItem, soteAncestralKeyTile)
}

// handleTelekineticGrab: the table is out of reach: OSRS
// requires Telekinetic Grab for the key.
func (s *spiritsOfTheElid) handleTelekineticGrab(payload any) {
	event, ok := payload.(*listeners.TelekineticGrabEvent)
	if !ok || event == nil || event.Player == nil || event.ItemID != soteAncestralKeyItem {
		return
	}
	if s.quest.GetStage(event.Player) < soteStageKey {
		s.quest.SetStage(event.Player, soteStageKey)
	}
}

func (s *spiritsOfTheElid) ensureShoes(p *game.Player) {
	stage := s.quest.GetStage(p)
	if stage < soteStageMayor || s.quest.IsComplete(p) {
		return
	}
	if p81Has(p, soteShoesItem, 1) || p81Has(p, soteSoleItem, 1) ||
		p81Has(p, soteStatuetteItem, 1) {
		return
	}
	s.ensureGroundItem(p, soteShoesItem, soteShoesTile)
}

// ---- login / world state ----

// migrateLegacyStage: one-time move from the old
// fabricated 1..8 scale to native stages.
func (s *spiritsOfTheElid) migrateLegacyStage(p *game.Player) {
	stage := s.quest.GetStage(p)
	if stage <= soteStageNotStarted || stage >= soteStageStarted {
		return
	}
	legacy := map[int]int{
		1: soteStageStarted, 2: soteStageBallad, 3: soteStageBallad,
		4: soteStageChannels, 5: soteStageSpirits, 6: soteStageMayor,
		7: soteStageStatuette, 8: soteStageComplete,
	}
	if mapped, ok := legacy[stage]; ok {
		s.quest.SetStage(p, mapped)
	}
}

func (s *spiritsOfTheElid) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	s.migrateLegacyStage(p)
	s.rt.refreshQuestList(p, false)
	s.syncVarbits(p)
	s.ensureAncestralKey(p)
	s.ensureShoes(p)
}

// ---- registration ----

func registerSpiritsOfTheElid(rt *runtime, api *plugins.Api) *spiritsOfTheElid {
	s := &spiritsOfTheElid{
		rt: rt, api: api,
		scenes:          NewQuestScenes(api, SceneOptions{}),
		trackedGolems:   map[string]*game.NPC{},
		doorClickSource: map[*game.Player]soteDoorClick{},
	}
	api.PersistAttribute(soteBitsAttr)
	s.quest = rt.registerQuest(api, QuestDef{
		Key:             "spirits_of_the_elid",
		Name:            sotePage,
		VarpID:          soteVarp,
		HasVarp:         true,
		VarbitID:        soteVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(soteStageStarted),
		CompletionValue: intPtr(soteStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: 8000, Label: "Prayer"},
			{SkillID: game.SkillThieving, Amount: 1000, Label: "Thieving"},
			{SkillID: game.SkillMagic, Amount: 1000, Label: "Magic"},
		},
		ScrollItemID:    intPtr(soteRobeTopItem),
		RewardItemLabel: "Robe of Elidinis",
		OtherRewards: []string{
			"Access to the Elidinis Statuette in Nardah",
			"Access to Nardah's fountain",
		},
		BuildJournal: s.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillPrayer, 8000)
			p.Skills().AddExperiences(game.SkillThieving, 1000)
			p.Skills().AddExperiences(game.SkillMagic, 1000)
		},
	})

	s.ensureDungeonExit()

	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", s.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:choice", s.handleDialogueChoice)
	api.OnCustomEvent("npc-dialogue:action", s.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("door:toggle", s.handleDoorToggle)
	api.OnCustomEvent("magic:telekinetic-grab", s.handleTelekineticGrab)
	api.OnItemOnItem(s.handleItemOnItem, nil)
	api.OnItemOnNpc(s.handleItemOnNpc, nil)
	noted := false
	api.OnItemOnObject(s.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnGroundItemPickup(s.handleGroundItemPickup)
	api.OnObjectRoute(s.handleObjectRoute)
	api.OnObjectInteraction(s.handleObjectInteraction)
	api.OnNpcRoute(s.handleRangingTargetRoute)
	// The ranging target's Shoot is a plain
	// onNpcInteraction upstream; claim its ids by click.
	for clickType := 1; clickType <= 5; clickType++ {
		api.OnNpcClick([]int{4763, 4765}, clickType, s.handleRangingTarget)
	}
	api.OnObjectInteractionNamed("Cupboard", map[string]plugins.ObjectInteractionHandler{
		"Open": s.openCupboard, "Search": s.searchCupboard, "Shut": s.shutCupboard,
	})
	api.OnNpcDeath(s.handleNpcDeath)
	api.OnCombatHitDamage(s.handleGolemHit)
	for _, name := range []string{"Habibah", "Meskhenet", "Zahra"} {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": s.talkToChatter,
		})
	}
	api.OnPlayerLogin(s.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.handleTransitionInterrupted(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			s.handleTransitionInterrupted(event.Player)
		}
	})
	return s
}
