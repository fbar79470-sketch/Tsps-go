package quests

import (
	"math"
	"math/rand"
	"regexp"
	"strings"
	"time"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Dragon Slayer II, ported from the TS plugin of the same
// name. The transcript supplies the conversations; this
// file owns quest state and world actions.
//
// Stage map (compact private enum; the client sees the
// native varbit 6104 milestones through VarbitValue):
//
//	 1 START      Alec Kincade sends you to Dallas Jones
//	 2 KARAMJA    Dallas in Elvarg's lair; the blockage
//	 3 TUNNEL     investigate/mine/enter the blockage
//	 4 MURAL      the Spawn, then the mural; back to Dallas
//	 5 MAP        24 Fossil Island map pieces + the puzzle
//	 6 TO_LITHKREN Jardric, the rowboat, Aivas' diary
//	 7 DREAM      Bob, the Sphinx, the dream potion, Robert
//	 8 KEYS       four dragon key pieces (Karamja maze,
//	              Morytania locator orb, Ungael lab, crypt)
//	 9 FORGE      light the three heads, reforge the key
//	10 LITHKREN   unlock the ancient doors
//	11 LEADERS    the vault scene; gather four leaders
//	12 FLEET      defend Brundt's ship; 13 assault dragons
//	13 GALVEK     the final fight; report to Alec
//	14 COMPLETE   5 QP, Smithing/Mining/Agility/Thieving
//	              XP, locator orb, Ellen's training rewards
//
// Requirements: 75 Magic, 70 Smithing, 68 Mining, 62
// Crafting, 60 Agility, 60 Thieving, 50 Construction, 50
// Hitpoints, 200 quest points, and Legends' Quest, Dream
// Mentor, A Tail of Two Cats, Animal Magnetism, Ghosts
// Ahoy, Bone Voyage and Client of Kourend complete.
//
// Gaps against upstream, each fail-closed and named where
// it bites:
//   - No npc-spawns.json import (verbatim data): Karamja
//     guardians and crypt skeletons/zombies are copied
//     from live world NPCs in the source box when the
//     runtime seam exists, and absent otherwise.
//   - Instances are square (QuestScenes), so the Karamja
//     (8x13), Ungael (6x4) and crypt (12x8) copies carry
//     extra source chunks outside the playable bounds.
//   - No NPC hit-modify hook: forge heads are protected
//     by zeroing combat-hit damage instead.
//   - No catspeak producer in Go yet; the
//     catspeak:can-understand answer is registered with a
//     tolerant payload reader for when one lands.
//   - The Ungael lever timer is wall-clock (30 ticks at
//     600ms) rather than a world process cycle.
//   - Object route handlers set the destination tile
//     directly; upstream pathfinds the nearest reachable
//     perimeter tile (no route finder seam in quests).

const (
	ds2Page = "Dragon Slayer II"

	ds2StageStart      = 1
	ds2StageKaramja    = 2
	ds2StageTunnel     = 3
	ds2StageMural      = 4
	ds2StageMap        = 5
	ds2StageToLithkren = 6
	ds2StageDream      = 7
	ds2StageKeys       = 8
	ds2StageForge      = 9
	ds2StageLithkren   = 10
	ds2StageLeaders    = 11
	ds2StageFleet      = 12
	ds2StageGalvek     = 13
	ds2StageComplete   = 14

	ds2Varp         = 1685
	ds2VarbitStage  = 6104
	ds2VarbitCrypt  = 6105
	ds2VarbitUngael = 6108

	ds2AlecNPC     = 7950
	ds2EllenNPC    = 8038
	ds2DallasNPC   = 8100
	ds2Dallas2NPC  = 8101
	ds2DallasVault = 12137
	ds2BobNPC      = 8034
	ds2BobVault    = 12138
	ds2SphinxNPC   = 2637
	ds2ReldoNPC    = 4242
	ds2RobertNPC   = 8057
	ds2SpawnNPC    = 8056
	ds2ZorgothNPC  = 8136
	ds2KoscheiNPC  = 8151
	ds2WiseOldMan  = 2108
	ds2BrundtFleet = 9267
	ds2GalvekNPC   = 8095

	ds2KeyPiece1Item = 22088
	ds2KeyPiece2Item = 22089
	ds2KeyPiece3Item = 22090
	ds2KeyPiece4Item = 22091
	ds2DragonKeyItem = 22087
	ds2AncientKey    = 22093
	ds2LabNotesItem  = 25702
	ds2AncientDiary  = 21631
	ds2AivasDiary    = 22033
	ds2JournalItem   = 22037
	ds2CensusItem    = 22035
	ds2VialEmpty     = 11151
	ds2VialWater     = 11152
	ds2VialHerb      = 11153
	ds2DreamPotion   = 11154
	ds2AstralRune    = 9075
	ds2AstralShards  = 11156
	ds2GroundAstral  = 11155
	ds2Goutweed      = 3261
	ds2HammerItem    = 2347
	ds2OakPlank      = 8778
	ds2SwampPaste    = 1941
	ds2SwampPasteQ   = 22095
	ds2SpadeItem     = 952
	ds2PipeItem      = 1785
	ds2Dragonstone   = 1615
	ds2ChiselItem    = 1755
	ds2MoltenGlass   = 1775
	ds2InertOrb      = 22079
	ds2LocatorOrb    = 22081
	ds2WaterCont     = 22094
	ds2Revitalise    = 22096
	ds2PestleItem    = 233

	ds2BrokenDoorsObj = 32117
	ds2MuralObj       = 32203
	ds2ReldoBookcase  = 32462
	ds2KaramjaCave    = 32479
	ds2UngaelCave     = 31999
	ds2CryptEntrance  = 32403
	ds2LeverObj       = 32056
	ds2StoneChestObj  = 32053
	ds2RowboatSpace   = 32455
	ds2RowboatObj     = 32456
	ds2LithkrenBoat   = 32079
	ds2LunarBrazier   = 17025
	ds2NorthStairs    = 32113
	ds2KaramjaStairs  = 32480
	ds2AivasSkel1     = 32090
	ds2AivasSkel2     = 32091
	ds2KaramjaSkel    = 32488
)

var (
	ds2NativeStage = map[int]int{
		0: 0, 1: 5, 2: 10, 3: 15, 4: 30, 5: 40, 6: 55, 7: 90,
		8: 125, 9: 130, 10: 135, 11: 140, 12: 170, 13: 200, 14: 215,
	}
	ds2AssaultNative = []int{180, 181, 182, 183, 184, 185, 186, 190, 191, 191, 195, 196, 196}
	ds2KeyParts      = []int{ds2KeyPiece1Item, ds2KeyPiece2Item, ds2KeyPiece3Item, ds2KeyPiece4Item}
	ds2UngaelNotes   = []int{22051, 22052, 22053, 22054, 22055, 22056}
	ds2Oneiromancer  = map[int]bool{3835: true, 8049: true}
	ds2VeosIDs       = map[int]bool{
		8484: true, 2850: true, 8630: true, 10723: true,
		10724: true, 10726: true, 10727: true, 10949: true,
	}
	ds2ForgeHeads = map[int]struct{ bit, varbit int }{
		7506: {1, 6109}, 7507: {2, 6110}, 7508: {4, 6111},
	}
	ds2GalvekPhases = []int{8095, 8097, 8096, 8098}
	ds2CatspeakIDs  = []int{4677, 6544, 17002, 17040}
	ds2NailItems    = []int{4819, 4820, 1539, 4821, 4822, 4823, 4824}
	ds2SawItems     = []int{8794, 9625, 24880, 29774}
	ds2AnvilObjs    = map[int]bool{2031: true, 2097: true, 4306: true, 6150: true, 32215: true}
	ds2DoorObjs     = map[int]bool{32114: true, 32115: true, 32116: true, 32133: true}
	ds2Gangplanks   = map[int]bool{2593: true, 2594: true, 55332: true, 55333: true}
	ds2BrazierObjs  = map[int]bool{ds2LunarBrazier: true, 11017: true, 11018: true, 11019: true}
	ds2SinkObjs     = map[int]bool{873: true, 874: true, 3014: true, 153: true, 879: true}
	ds2TrapObjs     = map[int]bool{32481: true, 32482: true, 32483: true, 32484: true}
	ds2BlockageObjs = map[int]bool{
		29873: true, 29896: true, 32165: true, 32166: true,
		32167: true, 32168: true, 32169: true, 32170: true,
	}
	ds2MapObjectIDs = map[int]bool{29910: true, 32441: true, 32442: true, 32443: true, 32444: true}
	ds2OrbTargets   = [][2]int{{3460, 3413}, {3477, 3392}, {3422, 3364}, {3443, 3340}, {3493, 3376}}
	ds2VeosDest     = map[string]game.Location{
		"I'd like to travel to Port Piscarilius, please.": {X: 1825, Y: 3691, Z: 0},
		"I'd like to travel to Land's End, please.":       {X: 1504, Y: 3401, Z: 0},
	}
)

const (
	ds2AttrLeaders      = "dragon-slayer-ii:leaders"
	ds2AttrParts        = "dragon-slayer-ii:key-parts"
	ds2AttrAssaultIndex = "dragon-slayer-ii:assault-index"
	ds2AttrCheckpoint   = "dragon-slayer-ii:assault-checkpoint"
	ds2AttrDefense      = "dragon-slayer-ii:assault-defense-active"
	ds2AttrDefended     = "dragon-slayer-ii:assault-ship-defended"
	ds2AttrMorytania    = "dragon-slayer-ii:morytania-step"
	ds2AttrOrbTarget    = "dragon-slayer-ii:locator-target"
	ds2AttrVeosDest     = "dragon-slayer-ii:veos-travel-destination"
	ds2AttrMuralRead    = "dragon-slayer-ii:mural-read"
	ds2AttrBlockage     = "dragon-slayer-ii:crandor-blockage-progress"
	ds2AttrGuardian     = "dragon-slayer-ii:mural-guardian-defeated"
	ds2AttrForgeHeads   = "dragon-slayer-ii:forge-heads"
	ds2AttrUngaelTrip   = "dragon-slayer-ii:ungael-trip"
	ds2AttrVorkath      = "dragon-slayer-ii:vorkath-defeated"
	ds2AttrLabTimer     = "dragon-slayer-ii:lab-timer"
	ds2AttrLabActive    = "dragon-slayer-ii:ungael-lab-active"
	ds2AttrCryptActive  = "dragon-slayer-ii:kourend-crypt-active"
	ds2AttrCryptReady   = "dragon-slayer-ii:kourend-crypt-ready"
	ds2AttrCryptOrder   = "dragon-slayer-ii:kourend-crypt-order"
	ds2AttrCryptPlaced  = "dragon-slayer-ii:kourend-crypt-placed"
	ds2AttrCryptSeen    = "dragon-slayer-ii:kourend-crypt-inspected"
	ds2AttrCryptKey     = "dragon-slayer-ii:kourend-crypt-key-collected"
	ds2AttrNotesRead    = "dragon-slayer-ii:notes-read"
	ds2AttrJournal      = "dragon-slayer-ii:malumac-journal"
	ds2AttrRowboat      = "dragon-slayer-ii:lithkren-rowboat-built"
	ds2AttrJardric      = "dragon-slayer-ii:jardric-talked-about-lithkren"
	ds2AttrArrived      = "dragon-slayer-ii:lithkren-arrived"
	ds2AttrNativeStage  = "dragon-slayer-ii:lithkren-native-stage"
	ds2AttrDallasTalked = "dragon-slayer-ii:lithkren-dallas-talked"
	ds2AttrVaultActive  = "dragon-slayer-ii:vault-scene-active"
	ds2AttrVaultDone    = "dragon-slayer-ii:vault-scene-complete"
	ds2AttrDiary        = "dragon-slayer-ii:aivas-diary"
	ds2AttrDiaryFound   = "dragon-slayer-ii:aivas-diary-found"
	ds2AttrDream        = "dragon-slayer-ii:dream-progress"
	ds2AttrMapFound     = "dragon-slayer-ii:fossil-map-found"
	ds2AttrMapHanded    = "dragon-slayer-ii:fossil-map-handed-in"
	ds2AttrMapSolved    = "dragon-slayer-ii:fossil-map-solved"
	ds2AttrMapIntro     = "dragon-slayer-ii:fossil-map-introduced"
	ds2AttrDiaryRead    = "dragon-slayer-ii:ancient-diary-read"
	ds2AttrMapPos       = "dragon-slayer-ii:fossil-map-positions"
	ds2AttrMapRot       = "dragon-slayer-ii:fossil-map-rotations"
	ds2AttrMapReady     = "dragon-slayer-ii:fossil-map-puzzle-ready"
	ds2AttrGalvekDead   = "dragon-slayer-ii:galvek-defeated"
	ds2AttrTraining     = "dragon-slayer-ii:ellen-training-rewards"
	ds2AttrKaramjaOn    = "dragon-slayer-ii:karamja-instance-active"
	ds2QuestPointsAttr  = "quest.points"
)

// ds2Assault is the per-player fleet state upstream kept
// on the area object.
type ds2Assault struct {
	tick        int
	integrity   int
	sequence    int
	damage      map[string]*ds2Damage
	objects     []*game.GameObject
	traversal   bool
	galvekPhase int
	galvekTick  int
	nextSpecial int
	specials    int
	hazard      *ds2Hazard
}

type ds2Damage struct {
	id     int
	item   int
	action string
	verb   string
	object *game.GameObject
}

type ds2Hazard struct {
	kind     string
	x, y     int
	gapX     int
	impactAt int
}

type dragonSlayerII struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	boss     map[*game.Player]*game.NPC
	assault  map[*game.Player]*ds2Assault
	trapsOff map[*game.Player]map[string]bool
	labUntil map[*game.Player]time.Time
	now      func() time.Time
}

func (q *dragonSlayerII) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *dragonSlayerII) advance(p *game.Player, stage int) {
	if q.stageOf(p) < stage {
		q.quest.SetStage(p, stage)
	}
}

func ds2Count(p *game.Player, key string) int { return p83AttrInt(p, key) }
func ds2Flag(p *game.Player, key string) bool { return p83AttrBool(p, key) }

func ds2Give(p *game.Player, itemID int) bool {
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need an empty inventory space.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func (q *dragonSlayerII) talk(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, ds2Page, variant, nil)
}

func (q *dragonSlayerII) talkSelect(p *game.Player, npcID int, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	return q.rt.startTranscriptSelect(p, npcID, ds2Page, variant, nil, selectFn)
}

// ds2AppendAction appends a synthetic action step to a
// transcript, as upstream's select transforms do.
func ds2AppendAction(steps []definition.DialogueStep, text, id string) []definition.DialogueStep {
	return append(steps, definition.DialogueStep{Type: "action", Text: text, HasText: true, ID: id})
}

func ds2BitCount(value int) int {
	count := 0
	for bits := uint(value); bits != 0; bits &= bits - 1 {
		count++
	}
	return count
}

// ds2IntSlice reads an attribute that may round-trip as
// []int, []any or []float64 through persistence.
func ds2IntSlice(p *game.Player, key string) []int {
	switch value := p.GetAttribute(key).(type) {
	case []int:
		return append([]int(nil), value...)
	case []any:
		out := make([]int, len(value))
		for i, entry := range value {
			out[i] = ds2AnyInt(entry)
		}
		return out
	case []float64:
		out := make([]int, len(value))
		for i, entry := range value {
			out[i] = int(entry)
		}
		return out
	}
	return nil
}

func ds2AnyInt(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case int64:
		return int(number)
	case float64:
		return int(number)
	}
	return 0
}

// ---- requirements ----

func (q *dragonSlayerII) startRequirements(p *game.Player) (bool, string) {
	requirements := []struct {
		name  string
		skill int
		level int
	}{
		{"Magic", game.SkillMagic, 75}, {"Smithing", game.SkillSmithing, 70},
		{"Mining", game.SkillMining, 68}, {"Crafting", game.SkillCrafting, 62},
		{"Agility", game.SkillAgility, 60}, {"Thieving", game.SkillThieving, 60},
		{"Construction", game.SkillConstruction, 50}, {"Hitpoints", game.SkillHitpoints, 50},
	}
	for _, req := range requirements {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false, "You need " + itoa(req.level) + " " + req.name + " to begin this quest."
		}
	}
	if ds2Count(p, ds2QuestPointsAttr) < 200 {
		return false, "You need at least 200 Quest Points to begin this quest."
	}
	quests := []struct{ key, name string }{
		{"legends_quest", "Legends' Quest"},
		{"dream_mentor", "Dream Mentor"},
		{"a_tail_of_two_cats", "A Tail of Two Cats"},
		{"animal_magnetism", "Animal Magnetism"},
		{"ghosts_ahoy", "Ghosts Ahoy"},
		{"bone_voyage", "Bone Voyage"},
		{"client_of_kourend", "Client of Kourend"},
	}
	for _, req := range quests {
		if !k132aQuestComplete(q.rt, p, req.key) {
			return false, "You need to complete " + req.name + " before starting this quest."
		}
	}
	return true, ""
}

// ---- journal ----

func (q *dragonSlayerII) journal(p *game.Player, _ *Quest, _ int, _ *Row) []string {
	stage := q.stageOf(p)
	switch {
	case stage >= ds2StageComplete:
		return []string{"<str>I defeated Galvek and saved the kingdoms.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= ds2StageGalvek:
		if ds2Flag(p, ds2AttrGalvekDead) {
			return []string{"Return to Alec Kincade at the Myths' Guild and report your victory."}
		}
		return []string{"Defeat Galvek and report to the heroes aboard the ship."}
	case stage >= ds2StageFleet:
		return []string{"Help defend the allied fleet from Zorgoth and Galvek."}
	case stage >= ds2StageLeaders:
		return []string{"Gather the leaders of Misthalin, Asgarnia, Kandarin and the Fremennik Isles."}
	case stage >= ds2StageLithkren:
		return []string{"Enter Lithkren with the completed dragon key and learn what Zorgoth plans."}
	case stage >= ds2StageForge:
		return []string{"Take the dragon key to Lithkren."}
	case stage >= ds2StageKeys:
		return []string{"Find the four dragon key pieces and use an anvil to reforge them."}
	case stage == ds2StageDream:
		switch ds2Count(p, ds2AttrDream) {
		case 0:
			return []string{"Find Bob the Cat, then meet him at the Sphinx in Sophanem to ask about Robert's memories."}
		case 1:
			return []string{"Meet Bob at the Sphinx in Sophanem, then travel to Lunar Isle."}
		}
		return []string{"Speak to the Oneiromancer on Lunar Isle and make a dream potion to recover Robert's memories."}
	case stage >= ds2StageToLithkren:
		return []string{"Find Jardric at the Museum Camp and arrange a boat to Lithkren."}
	case stage >= ds2StageMap:
		return []string{"Find all 24 Fossil Island map pieces, give them to Dallas, and complete the map."}
	case stage >= ds2StageMural:
		return []string{"Speak to Dallas Jones about the mural and report to the Oneiromancer."}
	case stage >= ds2StageTunnel:
		return []string{"Investigate the blockage in the north-east of Elvarg's lair, then enter the passage."}
	case stage >= ds2StageKaramja:
		return []string{"Use a pickaxe on the northern wall in Elvarg's lair."}
	case stage >= ds2StageStart:
		return []string{"Meet Dallas Jones at the Karamja pub."}
	}
	return []string{"I can start this quest by talking to <col=800000>Alec Kincade</col> outside the <col=800000>Myths' Guild</col>."}
}

// ---- native stage ----

func (q *dragonSlayerII) nativeStage(stage int, p *game.Player) int {
	if stage == ds2StageFleet && p != nil {
		if ds2Flag(p, ds2AttrDefense) {
			return 175
		}
		if ds2Flag(p, ds2AttrDefended) {
			index := ds2Count(p, ds2AttrAssaultIndex)
			if index < 0 {
				index = 0
			}
			if index >= len(ds2AssaultNative) {
				index = len(ds2AssaultNative) - 1
			}
			return ds2AssaultNative[index]
		}
	}
	if stage == ds2StageGalvek && p != nil && ds2Flag(p, ds2AttrGalvekDead) {
		return 205
	}
	return ds2NativeStage[stage]
}

func (q *dragonSlayerII) varbitValue(stage int, p *game.Player) int {
	if p != nil {
		if stage == ds2StageTunnel || stage == ds2StageMural {
			switch progress := ds2Count(p, ds2AttrBlockage); progress {
			case 15, 16, 17, 22, 25, 30:
				return progress
			}
		}
		if stage == ds2StageMap && ds2Flag(p, ds2AttrMapReady) {
			return 45
		}
		if stage == ds2StageToLithkren && ds2Flag(p, ds2AttrArrived) {
			if ds2Flag(p, ds2AttrDiary) {
				return 85
			}
			if ds2Flag(p, ds2AttrDallasTalked) {
				return 80
			}
			if p.Location().Y >= 10000 {
				return 75
			}
			return 70
		}
		if stage == ds2StageToLithkren && ds2Flag(p, ds2AttrRowboat) {
			return 65
		}
		if stage == ds2StageToLithkren && ds2Flag(p, ds2AttrJardric) {
			return 60
		}
	}
	return q.nativeStage(stage, p)
}

func (q *dragonSlayerII) syncNative(p *game.Player) {
	pogSendVarbit(p, ds2VarbitStage, q.varbitValue(q.stageOf(p), p))
}

// ---- talks ----

func (q *dragonSlayerII) talkAlec(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	switch {
	case stage == 0:
		if met, message := q.startRequirements(p); !met {
			p.SendMessage(message)
			return true
		}
		q.talk(p, event.NpcID, "starting-out-talking-to-alec-kincade")
		q.advance(p, ds2StageStart)
	case stage == ds2StageGalvek && ds2Flag(p, ds2AttrGalvekDead):
		q.talk(p, event.NpcID, "finishing-up")
	case stage < ds2StageComplete:
		q.talk(p, event.NpcID, "starting-out-talking-to-alec-kincade-talking-to-alec-again")
	default:
		q.talk(p, event.NpcID, "finishing-up")
	}
	event.Handled = true
	return true
}

func (q *dragonSlayerII) nearRowboat(p *game.Player) bool {
	loc := p.Location()
	dx, dy := loc.X-3659, loc.Y-3849
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return dx <= 20 && dy <= 20
}

func (q *dragonSlayerII) talkDallas(event *plugins.NpcInteractionEvent) bool {
	p, npcID, stage := event.Player, event.NpcID, q.stageOf(event.Player)
	if stage < ds2StageStart {
		return false
	}
	switch {
	case stage == ds2StageStart:
		q.talk(p, npcID, "starting-out-talking-to-dallas-jones")
		q.advance(p, ds2StageKaramja)
	case stage == ds2StageKaramja:
		q.talk(p, npcID, "starting-out-talking-to-dallas-in-elvarg-s-lair")
		q.advance(p, ds2StageTunnel)
		p.SetAttribute(ds2AttrBlockage, 15)
		q.syncNative(p)
	case stage == ds2StageMural:
		q.talk(p, npcID, "starting-out-the-secret-laboratory-talking-to-dallas-after-inspecting-the-mural")
		if ds2Flag(p, ds2AttrMuralRead) {
			q.advance(p, ds2StageMap)
		}
	case stage == ds2StageMap && !ds2Flag(p, ds2AttrMapSolved):
		if !ds2Flag(p, ds2AttrMapIntro) {
			p.SetAttribute(ds2AttrMapIntro, true)
			q.talk(p, npcID, "the-house-on-the-hill-talking-to-dallas")
		} else {
			q.handInMapPieces(p)
			q.talkSelect(p, npcID, "the-house-on-the-hill-searching-the-map-pieces",
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					return ds2MapChoiceAction(steps)
				})
		}
	case stage == ds2StageToLithkren && ds2Flag(p, ds2AttrArrived):
		if ds2Flag(p, ds2AttrDiaryFound) {
			hasDiary := ds2Flag(p, ds2AttrDiary)
			q.talkSelect(p, npcID, "to-lithkren-talking-to-dallas-after-finding-aivas-diary",
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					return ds2DiaryBranch(steps, hasDiary)
				})
		} else {
			q.talkSelect(p, npcID, "to-lithkren-talking-to-dallas-at-the-ancient-doors",
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					return ds2AppendAction(steps, "We should search the nearby skeleton.",
						"dragon-slayer-ii:lithkren-dallas-complete")
				})
		}
	case stage == ds2StageToLithkren && !ds2Flag(p, ds2AttrArrived) && q.nearRowboat(p):
		variant := "to-lithkren-talking-to-dallas-at-the-rowboat-space"
		if ds2Flag(p, ds2AttrRowboat) {
			variant += "-after-building-the-boat"
		}
		q.talk(p, npcID, variant)
	case stage >= ds2StageKeys && stage < ds2StageForge:
		q.talk(p, npcID, "the-house-on-the-hill-finishing-the-map-talking-to-dallas-again")
	case stage >= ds2StageLithkren:
		q.talk(p, npcID, "the-ultimate-weapon-talking-to-dallas")
	default:
		return false
	}
	event.Handled = true
	return true
}

// ds2MapChoiceAction appends the puzzle-ready action to
// Dallas' "Let's do it!" option, recursively.
func ds2MapChoiceAction(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		out[i] = step
		if step.Options != nil {
			options := make([]definition.DialogueOptionStep, len(step.Options))
			for j, option := range step.Options {
				options[j] = option
				if option.Text == "Let's do it!" {
					options[j].Steps = ds2AppendAction(
						append([]definition.DialogueStep(nil), option.Steps...),
						"The map is ready to complete.", "dragon-slayer-ii:fossil-map-complete")
				} else {
					options[j].Steps = ds2MapChoiceAction(option.Steps)
				}
			}
			out[i].Options = options
		}
		if step.Steps != nil && step.Type != "choice" {
			out[i].Steps = ds2MapChoiceAction(step.Steps)
		}
	}
	return out
}

// ds2DiaryBranch picks the SguGCm condition branch by
// whether Aivas' diary has been read.
func ds2DiaryBranch(steps []definition.DialogueStep, hasDiary bool) []definition.DialogueStep {
	var out []definition.DialogueStep
	for _, step := range steps {
		if step.ID != "SguGCm" {
			out = append(out, step)
			continue
		}
		index := 0
		if hasDiary {
			index = 1
		}
		if index < len(step.Steps) {
			out = append(out, step.Steps[index].Steps...)
		}
	}
	if hasDiary {
		out = ds2AppendAction(out, "We should investigate Bob's memories.",
			"dragon-slayer-ii:lithkren-diary-complete")
	}
	return out
}

func (q *dragonSlayerII) talkJardric(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < ds2StageToLithkren || stage >= ds2StageComplete {
		return false
	}
	loc := event.Location
	dx, dy := loc.X-3659, loc.Y-3849
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	atBoat := dx <= 12 && dy <= 12
	variant := "to-lithkren-talking-to-jardric"
	switch {
	case atBoat:
		variant = "to-lithkren-talking-to-jardric-at-the-rowboat-space"
	case ds2Flag(p, ds2AttrRowboat):
		variant = "to-lithkren-talking-to-jardric-talking-to-jardric-again"
	}
	q.talk(p, event.NpcID, variant)
	if !ds2Flag(p, ds2AttrJardric) {
		p.SetAttribute(ds2AttrJardric, true)
		p.SetAttribute(ds2AttrNativeStage, 60)
		pogSendVarbit(p, ds2VarbitStage, 60)
	}
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkBob(event *plugins.NpcInteractionEvent) bool {
	p, npcID, stage := event.Player, event.NpcID, q.stageOf(event.Player)
	switch {
	case stage == ds2StageDream:
		switch ds2Count(p, ds2AttrDream) {
		case 0:
			q.talkSelect(p, npcID, "bob-the-cat-talking-to-bob",
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					return ds2AppendAction(steps, "Bob agrees to meet in Sophanem.",
						"dragon-slayer-ii:bob-first-talk-complete")
				})
		case 1:
			q.talk(p, npcID, "bob-the-cat-talking-to-bob-talking-to-bob-again")
		default:
			variant := "robert-the-strong-talking-to-bob-on-lunar-isle"
			if p81Has(p, ds2DreamPotion, 1) {
				variant += "-talking-to-bob-after-making-the-dream-potion"
			}
			q.talk(p, npcID, variant)
		}
	case stage >= ds2StageKeys && stage < ds2StageLithkren:
		q.talk(p, npcID, "bob-the-cat-talking-to-bob")
	case stage >= ds2StageLithkren && stage < ds2StageLeaders:
		q.talk(p, npcID, "the-ultimate-weapon-talking-to-bob")
	case stage >= ds2StageFleet:
		q.talk(p, npcID, "the-assault-talking-to-bob-on-varrock-s-grand-ship")
	default:
		return false
	}
	event.Handled = true
	return true
}

// ds2RestoreSphinxTopic deep-copies the Sphinx general
// topic into the empty "Talk about something else." option
// of the quest variant, as upstream does.
func (q *dragonSlayerII) ds2RestoreSphinxTopic(steps []definition.DialogueStep) []definition.DialogueStep {
	record := q.rt.transcriptRecord("Sphinx")
	if record == nil {
		return steps
	}
	general, ok := record.Variants["standard-dialogue-with-a-cat-follower-or-in-the-inventory"]
	if !ok {
		return steps
	}
	var replace func([]definition.DialogueStep) []definition.DialogueStep
	replace = func(entries []definition.DialogueStep) []definition.DialogueStep {
		out := make([]definition.DialogueStep, len(entries))
		for i, step := range entries {
			out[i] = step
			if step.Options != nil {
				options := make([]definition.DialogueOptionStep, len(step.Options))
				for j, option := range step.Options {
					options[j] = option
					if option.Text == "Talk about something else." && len(option.Steps) == 0 {
						options[j].Steps = ds2CopySteps(general)
					} else {
						options[j].Steps = replace(option.Steps)
					}
				}
				out[i].Options = options
			}
			if step.Steps != nil {
				out[i].Steps = replace(step.Steps)
			}
		}
		return out
	}
	return replace(steps)
}

func ds2CopySteps(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		out[i] = step
		if step.Steps != nil {
			out[i].Steps = ds2CopySteps(step.Steps)
		}
		if step.Options != nil {
			options := make([]definition.DialogueOptionStep, len(step.Options))
			for j, option := range step.Options {
				options[j] = option
				options[j].Steps = ds2CopySteps(option.Steps)
			}
			out[i].Options = options
		}
	}
	return out
}

func (q *dragonSlayerII) talkSphinx(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if q.stageOf(p) != ds2StageDream || ds2Count(p, ds2AttrDream) < 1 {
		return false
	}
	q.talkSelect(p, event.NpcID, "bob-the-cat-talking-to-the-sphinx",
		func(raw []definition.DialogueStep) []definition.DialogueStep {
			steps := q.ds2RestoreSphinxTopic(raw)
			out := make([]definition.DialogueStep, len(steps))
			for i, step := range steps {
				out[i] = step
				if step.Type != "choice" || step.Options == nil {
					continue
				}
				options := make([]definition.DialogueOptionStep, len(step.Options))
				for j, option := range step.Options {
					options[j] = option
					if option.Text == "Ask the Sphinx for help with Bob's memories." {
						options[j].Steps = ds2AppendAction(
							append([]definition.DialogueStep(nil), option.Steps...),
							"The Sphinx enchants you and sends Bob to Lunar Isle.",
							"dragon-slayer-ii:sphinx-dream-complete")
					}
				}
				out[i].Options = options
			}
			return out
		})
	event.Handled = true
	return true
}

func (q *dragonSlayerII) oneiromancerVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || !ds2Oneiromancer[ctx.NpcID] {
		return nil
	}
	p, stage := ctx.Player, q.stageOf(ctx.Player)
	variant := ""
	switch {
	case stage == ds2StageDream:
		if ds2Count(p, ds2AttrDream) < 2 {
			return nil
		}
		variant = "robert-the-strong-talking-to-the-oneiromancer-before-making-the-dream-potion"
		if p81Has(p, ds2DreamPotion, 1) {
			variant += "-talking-to-her-after-making-the-dream-potion"
		}
	case stage >= ds2StageLeaders && stage < ds2StageFleet:
		variant = "a-world-united-meeting-between-leaders"
	case stage >= ds2StageFleet:
		variant = "the-assault-end-of-the-battle"
	default:
		return nil
	}
	return p81Variant(ds2Page, variant)
}

func (q *dragonSlayerII) talkReldo(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < ds2StageKeys || stage >= ds2StageForge {
		return false
	}
	step := ds2Count(p, ds2AttrMorytania)
	variant := "tristan-s-key-piece-talking-to-reldo-with-the-book"
	switch step {
	case 0:
		variant = "tristan-s-key-piece-talking-to-reldo"
	case 1:
		variant = "tristan-s-key-piece-talking-to-reldo-talking-to-him-before-finding-the-book"
	}
	q.talk(p, event.NpcID, variant)
	if step == 0 {
		p.SetAttribute(ds2AttrMorytania, 1)
	}
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkSarah(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	step := ds2Count(p, ds2AttrMorytania)
	if stage < ds2StageKeys || stage >= ds2StageForge || step < 2 {
		return false
	}
	variant := "tristan-s-key-piece-talking-to-sarah-corvo"
	if step >= 3 {
		variant += "-talking-to-her-again"
	}
	q.talk(p, event.NpcID, variant)
	p.SetAttribute(ds2AttrMorytania, 3)
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkAva(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	step := ds2Count(p, ds2AttrMorytania)
	if stage < ds2StageKeys || stage > ds2StageForge || step < 3 {
		return false
	}
	switch {
	case step == 3:
		q.talk(p, event.NpcID, "tristan-s-key-piece-talking-to-ava")
		p.SetAttribute(ds2AttrMorytania, 4)
	case p81Has(p, ds2InertOrb, 1):
		q.finishLocatorOrb(p, event.NpcID)
	case p81Has(p, ds2LocatorOrb, 1):
		q.talk(p, event.NpcID, "tristan-s-key-piece-talking-to-ava-after-making-the-orb-talking-to-her-again-after-receiving-the-orb")
	default:
		q.talk(p, event.NpcID, "tristan-s-key-piece-talking-to-ava-talking-to-her-again-before-making-the-orb")
	}
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkBrundtForKey(p *game.Player, npcID int) bool {
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage >= ds2StageForge {
		return false
	}
	variant := "robert-s-ungael-key-piece-talking-to-brundt-the-chieftain"
	if ds2Flag(p, ds2AttrUngaelTrip) {
		variant += "-talking-to-brundt-again"
	}
	q.talk(p, npcID, variant)
	p.SetAttribute(ds2AttrUngaelTrip, true)
	return true
}

func (q *dragonSlayerII) talkTorfinn(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	switch stage {
	case ds2StageFleet:
		q.talk(p, event.NpcID, "the-assault-talking-to-torfinn")
	case ds2StageGalvek:
		q.talk(p, event.NpcID, "the-assault-talking-to-torfinn")
		q.enterFleetArea(p, game.Location{X: 1637, Y: 5706, Z: 0})
		q.spawnGalvek(p)
	default:
		if stage < ds2StageKeys || stage >= ds2StageForge || !ds2Flag(p, ds2AttrUngaelTrip) {
			return false
		}
		q.talk(p, event.NpcID, "robert-s-ungael-key-piece-talking-to-torfinn")
		p.SetAttribute(ds2AttrUngaelTrip, true)
		p.SendMessage("Torfinn takes you to Ungael. Vorkath is ahead; prepare for the fight.")
		p81Move(p, game.Location{X: 2272, Y: 4053, Z: 0})
	}
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkHerbert(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < ds2StageKeys || stage >= ds2StageForge {
		return false
	}
	q.talk(p, event.NpcID, "camorra-s-key-piece-talking-to-veos-cabin-boy-herbert")
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkAmelia(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < ds2StageKeys || stage >= ds2StageForge {
		return false
	}
	variant := "camorra-s-key-piece-talking-to-amelia"
	if ds2Flag(p, ds2AttrCryptReady) {
		variant += "-talking-to-amelia-again"
	}
	q.talk(p, event.NpcID, variant)
	p.SetAttribute(ds2AttrCryptReady, true)
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkHistorian(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < ds2StageKeys || stage >= ds2StageForge {
		return false
	}
	name := q.rt.npcDefinitionName(event.NpcID, p)
	variant := "camorra-s-key-piece-talking-to-jonathan"
	switch name {
	case "Istoria":
		variant = "camorra-s-key-piece-talking-to-istoria"
	case "Imerominia":
		variant = "camorra-s-key-piece-talking-to-imerominia"
	}
	q.talk(p, event.NpcID, variant)
	event.Handled = true
	return true
}

func (q *dragonSlayerII) talkLeader(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	name := q.rt.npcDefinitionName(event.NpcID, p)
	if name == "Brundt the Chieftain" && stage >= ds2StageKeys && stage < ds2StageForge {
		if q.talkBrundtForKey(p, event.NpcID) {
			event.Handled = true
			return true
		}
		return false
	}
	if stage < ds2StageLeaders || stage >= ds2StageComplete {
		return false
	}
	variants := map[string]string{
		"Sir Amik Varze":       "a-world-united-talking-to-sir-amik-varze",
		"King Lathas":          "a-world-united-talking-to-king-lathas-thoros-king-lathas",
		"Brundt the Chieftain": "a-world-united-brundt-the-chieftain",
		"King Roald":           "a-world-united-talking-to-king-roald",
	}
	order := []string{"Sir Amik Varze", "King Lathas", "Brundt the Chieftain", "King Roald"}
	index := -1
	for i, leader := range order {
		if leader == name {
			index = i
		}
	}
	if index < 0 {
		return false
	}
	q.talk(p, event.NpcID, variants[name])
	next := ds2Count(p, ds2AttrLeaders) | (1 << index)
	p.SetAttribute(ds2AttrLeaders, next)
	if next == 15 {
		q.advance(p, ds2StageFleet)
	}
	event.Handled = true
	return true
}

// ---- Ellen's training rewards ----

func (q *dragonSlayerII) ellenDone(p *game.Player) bool {
	return ds2Count(p, ds2AttrTraining) >= 4 || q.quest.ExperienceWithheld(p)
}

func (q *dragonSlayerII) talkEllen(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.quest.IsComplete(p) {
		return false
	}
	variant := "standard-dialogue"
	if q.ellenDone(p) {
		variant = "after-claiming-experience-rewards"
	}
	q.rt.startTranscript(p, event.NpcID, "Ellen", variant, nil)
	event.Handled = true
	return true
}

func (q *dragonSlayerII) handleEllenAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if event.NPCID != ds2EllenNPC || event.StepID != "P2tord" ||
		!q.quest.IsComplete(p) || q.ellenDone(p) {
		return
	}
	event.Handled = true
	// Deferred one tick: the transcript tail closes its
	// chatbox right after this action, which would remove
	// the reward modal (upstream setImmediate).
	q.rt.p81Later("ds2-ellen:"+p.GetDisplayName(), 1, func() {
		q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
			Player: p,
			Skills: []int{
				game.SkillAttack, game.SkillStrength, game.SkillDefence,
				game.SkillHitpoints, game.SkillRanged, game.SkillMagic,
			},
			Title: "Choose the stat you wish to be advanced!",
			OnConfirm: func(skill int, name string) *string {
				before := p.Skills().Experience(skill)
				p.Skills().AddExperienceWithMultipliers(skill, 25000, true)
				if p.Skills().Experience(skill) == before {
					return nil
				}
				claimed := ds2Count(p, ds2AttrTraining) + 1
				if claimed > 4 {
					claimed = 4
				}
				p.SetAttribute(ds2AttrTraining, claimed)
				text := "You have been awarded 25,000 " + name + " XP!"
				return &text
			},
		})
	})
}

// ---- conditions / catspeak / dream line ----

func (q *dragonSlayerII) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "5wzysS", "7iH3Yl":
		if event.NpcID != ds2AlecNPC {
			return nil
		}
		met, _ := q.startRequirements(p)
		return p81Answer(met == (event.StepID == "7iH3Yl"))
	case "ekjMs9":
		return p81Answer(ds2Flag(p, ds2AttrDiaryRead))
	case "1ZoA0Q":
		return p81Answer(!ds2Flag(p, ds2AttrDiaryRead))
	case "rs8Q9u":
		return p81Answer(ds2BitCount(ds2Count(p, ds2AttrMapHanded)) == 0)
	case "nJTruP":
		return p81Answer(ds2BitCount(ds2Count(p, ds2AttrMapHanded)) < 24)
	case "LkwLY1":
		return p81Answer(ds2BitCount(ds2Count(p, ds2AttrMapHanded)) == 24)
	case "5cREAj":
		return p81Answer(p81Has(p, ds2VialEmpty, 1) || p81Has(p, ds2VialWater, 1) || p81Has(p, ds2VialHerb, 1))
	case "SWgxx_":
		return p81Answer(p81FreeSlots(p) == 0)
	case "i7XI9Q", "gQ21dn":
		wearing := false
		for _, id := range ds2CatspeakIDs {
			if p.Equipment().GetAmount(id) > 0 {
				wearing = true
			}
		}
		return p81Answer(wearing == (event.StepID == "gQ21dn"))
	case "b6EB1q":
		// No following-pet seam; upstream answers false too.
		return p81Answer(false)
	}
	return nil
}

// answerCatspeak handles "catspeak:can-understand". No Go
// producer emits it yet; the payload reader is tolerant
// (struct pointer with Player/Understands fields, or a
// map) so the leg goes live when one lands.
func (q *dragonSlayerII) answerCatspeak(payload any) {
	var p *game.Player
	set := func() {}
	switch event := payload.(type) {
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		set = func() { event["understands"] = true }
	case *struct {
		Player      *game.Player
		Understands bool
	}:
		p = event.Player
		set = func() { event.Understands = true }
	default:
		return
	}
	if p == nil {
		return
	}
	stage := q.stageOf(p)
	if stage >= ds2StageKeys || (stage == ds2StageDream && ds2Count(p, ds2AttrDream) >= 2) {
		set()
	}
}

func (q *dragonSlayerII) handleDreamLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	if !ds2Oneiromancer[event.NPCID] || q.stageOf(p) != ds2StageDream ||
		ds2Count(p, ds2AttrDream) < 2 || p81Has(p, ds2DreamPotion, 1) ||
		p81Has(p, ds2VialEmpty, 1) || p81Has(p, ds2VialWater, 1) || p81Has(p, ds2VialHerb, 1) {
		return
	}
	if event.Text != "Here's a vial for your potion. Good luck." {
		return
	}
	event.After = func() { ds2Give(p, ds2VialEmpty) }
}

// ---- Veos travel ----

func (q *dragonSlayerII) clearVeosTravel(p *game.Player) {
	if p != nil && p.GetAttribute(ds2AttrVeosDest) != nil {
		p.SetAttribute(ds2AttrVeosDest, nil)
	}
}

func (q *dragonSlayerII) rememberVeosChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !ds2VeosIDs[event.NPCID] {
		return
	}
	q.clearVeosTravel(event.Player)
	stage := q.stageOf(event.Player)
	if stage < ds2StageKeys || stage >= ds2StageForge {
		return
	}
	if destination, ok := ds2VeosDest[event.Option]; ok {
		event.Player.SetAttribute(ds2AttrVeosDest,
			[]int{destination.X, destination.Y, destination.Z})
	}
}

var ds2VeosLine = regexp.MustCompile(`^As you wish, I hope you don't get seasick, it is a\s+long voyage\.$`)

func (q *dragonSlayerII) finishVeosTravel(event *game.NpcDialogueLineEvent) {
	p := event.Player
	if !ds2VeosIDs[event.NPCID] || !ds2VeosLine.MatchString(event.Text) {
		return
	}
	destination := ds2IntSlice(p, ds2AttrVeosDest)
	if len(destination) != 3 {
		return
	}
	// Client of Kourend owns ordinary travel; keep its
	// callback rather than replacing its destination.
	if event.After != nil {
		q.clearVeosTravel(p)
		return
	}
	npcID := event.NPCID
	npc := event.NPC
	event.After = func() {
		current := ds2IntSlice(p, ds2AttrVeosDest)
		if len(current) != 3 || current[0] != destination[0] ||
			current[1] != destination[1] || current[2] != destination[2] {
			return
		}
		q.clearVeosTravel(p)
		stage := q.stageOf(p)
		if stage < ds2StageKeys || stage >= ds2StageForge {
			return
		}
		if npc != nil && npc.ID != npcID {
			return
		}
		p81Move(p, game.Location{X: destination[0], Y: destination[1], Z: destination[2]})
	}
}

func (q *dragonSlayerII) travelWithVeos(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if !ds2VeosIDs[event.NpcID] || stage < ds2StageKeys || stage >= ds2StageForge {
		return false
	}
	option := strings.ToLower(p81NpcOptionOf(event))
	var destination game.Location
	var label string
	switch option {
	case "port piscarilius":
		destination, label = ds2VeosDest["I'd like to travel to Port Piscarilius, please."], "Port Piscarilius"
	case "land's end":
		destination, label = ds2VeosDest["I'd like to travel to Land's End, please."], "Land's End"
	default:
		return false
	}
	p81Move(p, destination)
	p.SendMessage("Veos takes you to " + label + ".")
	event.Handled = true
	return true
}

// ---- Fossil Island map ----

var (
	ds2MapPieces = func() []int {
		pieces := make([]int, 24)
		for i := range pieces {
			pieces[i] = 22009 + i
		}
		return pieces
	}()
	ds2MapSources = []struct {
		id, x, y, z, first, count int
		label                     string
	}{
		{29911, 3764, 3872, 0, 0, 5, "open stone chest"},
		{29912, 3766, 3873, 1, 5, 3, "upstairs stone chest"},
		{29913, 3755, 3873, 0, 8, 4, "fungi"},
		{29914, 3764, 3861, 0, 12, 7, "hook briar"},
		{29915, 3790, 3876, 0, 19, 5, "mushtree"},
	}
	// Cache CS2 2104/2106 position/rotation varbits for the
	// 36-cell map grid (-1 = fixed cell).
	ds2MapPosVarbits = []int{6156, 6168, 6159, 6178, -1, 6203, 6173, 6167, 6158, 6169, 6208, 6199,
		6204, 6174, 6183, 6176, 6162, -1, -1, 6179, -1, 6180, 6182, 6175,
		6184, 6170, 6209, 6190, 6191, 6216, -1, 6217, 6198, 6171, 6200, 6211}
	ds2MapRotVarbits = []int{6166, 6172, 6177, 6181, -1, 6197, 6201, 6202, 6160, 6161, 6163, 6164,
		6165, 6205, 6206, 6207, 6185, -1, -1, 6186, -1, 6187, 6188, 6189,
		6210, 6212, 6213, 6214, 6215, 6192, -1, 6193, 6194, 6195, 6196, 6218}
)

const ds2MapInterface = 305

func (q *dragonSlayerII) handInMapPieces(p *game.Player) int {
	handed := ds2Count(p, ds2AttrMapHanded)
	for i, piece := range ds2MapPieces {
		bit := 1 << i
		if handed&bit != 0 || !p81Has(p, piece, 1) {
			continue
		}
		p81Delete(p, piece, 1)
		handed |= bit
	}
	p.SetAttribute(ds2AttrMapHanded, handed)
	if ds2BitCount(handed) > 0 {
		p.SendMessage("Dallas takes the map pieces. " +
			itoa(24-ds2BitCount(handed)) + " pieces remain to be found.")
	}
	return ds2BitCount(handed)
}

func (q *dragonSlayerII) searchMapSource(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stageOf(p) != ds2StageMap || ds2Flag(p, ds2AttrMapSolved) {
		return false
	}
	for _, source := range ds2MapSources {
		if source.id != event.ObjectID || source.x != event.Location.X ||
			source.y != event.Location.Y || source.z != event.Location.Z {
			continue
		}
		found := ds2Count(p, ds2AttrMapFound)
		handed := ds2Count(p, ds2AttrMapHanded)
		amount := 0
		for index := source.first; index < source.first+source.count; index++ {
			bit := 1 << index
			if handed&bit != 0 {
				continue
			}
			if found&bit == 0 || !p81Has(p, ds2MapPieces[index], 1) {
				if !ds2Give(p, ds2MapPieces[index]) {
					break
				}
				found |= bit
				amount++
			}
		}
		p.SetAttribute(ds2AttrMapFound, found)
		if amount > 0 {
			plural := "s"
			if amount == 1 {
				plural = ""
			}
			p.SendMessage("You search the " + source.label + " and find " +
				itoa(amount) + " map piece" + plural + ".")
		} else {
			p.SendMessage("You have already collected all the map pieces from the " + source.label + ".")
		}
		event.Handled = true
		return true
	}
	return false
}

func (q *dragonSlayerII) searchAncientDiary(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < ds2StageMap || stage >= ds2StageToLithkren ||
		(event.ObjectID != 30715 && event.ObjectID != 30716) ||
		event.Location.Z != 0 || event.Location.Y != 3865 ||
		(event.Location.X != 3761 && event.Location.X != 3764) {
		return false
	}
	event.Handled = true
	if p81Has(p, ds2AncientDiary, 1) || ds2Flag(p, ds2AttrDiaryRead) {
		p.SendMessage("You have already taken the ancient diary from the pile of books.")
		return true
	}
	if !ds2Give(p, ds2AncientDiary) {
		return true
	}
	p.SendMessage("You search behind the ladder and find an ancient diary.")
	return true
}

func (q *dragonSlayerII) sendMapPuzzleState(p *game.Player, positions, rotations []int) {
	for index, varbit := range ds2MapPosVarbits {
		if varbit < 0 {
			continue
		}
		pogSendVarbit(p, varbit, positions[index])
		pogSendVarbit(p, ds2MapRotVarbits[index], rotations[index])
	}
}

func (q *dragonSlayerII) beginMapPuzzle(p *game.Player) {
	positions := ds2IntSlice(p, ds2AttrMapPos)
	rotations := ds2IntSlice(p, ds2AttrMapRot)
	if len(positions) != 36 || len(rotations) != 36 {
		positions = make([]int, 36)
		rotations = make([]int, 36)
		tile := 1
		var editable []int
		for index, varbit := range ds2MapPosVarbits {
			if varbit < 0 {
				continue
			}
			positions[index] = tile
			tile++
			editable = append(editable, index)
		}
		current := make([]int, len(editable))
		for i, index := range editable {
			current[i] = positions[index]
		}
		for i, index := range editable {
			positions[index] = current[(i+1)%len(current)]
			rotations[index] = 1
		}
		p.SetAttribute(ds2AttrMapPos, positions)
		p.SetAttribute(ds2AttrMapRot, rotations)
	}
	q.sendMapPuzzleState(p, positions, rotations)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(ds2MapInterface)
	}
}

// ds2MapScriptArgs decodes the zigzag-varint argument
// bytes the map interface sends.
func ds2MapScriptArgs(data []byte) []int {
	var values []int
	for offset := 0; offset < len(data); {
		raw, shift := 0, 0
		for {
			if offset >= len(data) || shift > 28 {
				return nil
			}
			b := data[offset]
			offset++
			raw |= int(b&0x7f) << shift
			shift += 7
			if b&0x80 == 0 {
				break
			}
		}
		values = append(values, (raw>>1)^-(raw&1))
	}
	return values
}

func (q *dragonSlayerII) handleMapPuzzleClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !event.HasGroupID || event.GroupID != ds2MapInterface ||
		q.stageOf(p) != ds2StageMap || !ds2Flag(p, ds2AttrMapReady) ||
		ds2Flag(p, ds2AttrMapSolved) {
		return
	}
	positions := ds2IntSlice(p, ds2AttrMapPos)
	rotations := ds2IntSlice(p, ds2AttrMapRot)
	if len(positions) != 36 || len(rotations) != 36 {
		return
	}
	args := ds2MapScriptArgs(event.ArgsData)
	if len(args) < 3 {
		return
	}
	changed := false
	if len(args) >= 4 {
		from, to := args[1], args[3]
		if from >= 0 && from < 36 && to >= 0 && to < 36 &&
			ds2MapPosVarbits[from] >= 0 && ds2MapPosVarbits[to] >= 0 && from != to {
			positions[from], positions[to] = positions[to], positions[from]
			rotations[from], rotations[to] = rotations[to], rotations[from]
			changed = true
		}
	} else {
		index := args[2]
		turn := args[0]
		if index >= 0 && index < 36 && ds2MapRotVarbits[index] >= 0 &&
			(turn == 1 || turn == 2) {
			delta := 1
			if turn == 2 {
				delta = 3
			}
			rotations[index] = (rotations[index] + delta) % 4
			changed = true
		}
	}
	if !changed {
		return
	}
	event.Handled = true
	p.SetAttribute(ds2AttrMapPos, positions)
	p.SetAttribute(ds2AttrMapRot, rotations)
	q.sendMapPuzzleState(p, positions, rotations)
	target := 1
	solved := true
	for index, value := range positions {
		if ds2MapPosVarbits[index] < 0 {
			continue
		}
		if value != target {
			solved = false
		}
		target++
	}
	for index, value := range rotations {
		if ds2MapRotVarbits[index] >= 0 && value != 0 {
			solved = false
		}
	}
	if !solved {
		return
	}
	p.SetAttribute(ds2AttrMapSolved, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	q.talk(p, ds2DallasNPC, "the-house-on-the-hill-finishing-the-map")
	q.advance(p, ds2StageToLithkren)
}

func (q *dragonSlayerII) interactFossilMap(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	visible := event.ObjectID
	if event.Definition != nil {
		visible = event.Definition.ID()
	}
	loc := event.Location
	onGrid := loc.Z == 0 && loc.X >= 3762 && loc.X <= 3766 && loc.Y >= 3867 && loc.Y <= 3871
	if (!ds2MapObjectIDs[visible] && !(onGrid &&
		(event.ObjectID == 30731 || event.ObjectID == 30732 || event.ObjectID == 30733))) ||
		stage < ds2StageMap || stage >= ds2StageToLithkren {
		return false
	}
	event.Handled = true
	if ds2BitCount(ds2Count(p, ds2AttrMapHanded)) != 24 {
		p.SendMessage("The map is missing pieces. Find all 24 pieces and give them to Dallas Jones.")
		return true
	}
	if !ds2Flag(p, ds2AttrMapReady) {
		p.SendMessage("Speak to Dallas Jones about completing the map first.")
		return true
	}
	q.beginMapPuzzle(p)
	return true
}

// ---- rowboat / Lithkren ----

func (q *dragonSlayerII) ferriesTravel(p *game.Player, route string, fallback game.Location) {
	request := &FerriesTravelEvent{Player: p, Route: route}
	q.api.EmitCustomEvent("ferries:travel", request)
	if !request.Handled {
		p81Move(p, fallback)
	}
}

func (q *dragonSlayerII) buildRowboat(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	visible := event.ObjectID
	if event.Definition != nil {
		visible = event.Definition.ID()
	}
	loc := event.Location
	// Lithkren's own rowboat: back to Fossil Island.
	if event.ObjectID == ds2LithkrenBoat || visible == ds2LithkrenBoat {
		if loc.X != 3582 || loc.Y != 3971 || loc.Z != 0 {
			return false
		}
		if stage < ds2StageToLithkren || (!ds2Flag(p, ds2AttrRowboat) && stage < ds2StageComplete) {
			return false
		}
		q.ferriesTravel(p, "lithkren-back", game.Location{X: 3659, Y: 3849, Z: 0})
		event.Handled = true
		return true
	}
	if event.ObjectID != 29916 && event.ObjectID != ds2RowboatSpace && event.ObjectID != ds2RowboatObj &&
		visible != ds2RowboatSpace && visible != ds2RowboatObj {
		return false
	}
	if loc.X != 3658 || loc.Y != 3848 || loc.Z != 0 || stage < ds2StageToLithkren {
		return false
	}
	travelOption := visible == ds2RowboatObj ||
		strings.EqualFold(p81OptionOf(event), "travel")
	if stage >= ds2StageComplete {
		if !travelOption {
			return false
		}
		q.ferriesTravel(p, "lithkren", game.Location{X: 3559, Y: 4004, Z: 0})
		event.Handled = true
		return true
	}
	event.Handled = true
	if travelOption {
		return q.travelRowboat(p, visible, loc)
	}
	if ds2Flag(p, ds2AttrRowboat) {
		p.SendMessage("The rowboat is built. Speak to Dallas Jones to continue your journey.")
		return true
	}
	if p.Skills().MaxLevel(game.SkillConstruction) < 50 {
		p.SendMessage("You need at least 50 Construction to build the rowboat.")
		return true
	}
	hasSaw := false
	for _, id := range ds2SawItems {
		if p81Has(p, id, 1) {
			hasSaw = true
		}
	}
	if !p81Has(p, ds2HammerItem, 1) || !hasSaw {
		p.SendMessage("You need a hammer and a saw to build the rowboat.")
		return true
	}
	if !p81Has(p, ds2OakPlank, 8) || !p81Has(p, ds2SwampPaste, 10) {
		p.SendMessage("You need 8 oak planks and 10 swamp paste to build the rowboat.")
		return true
	}
	nails := 0
	for _, id := range ds2NailItems {
		nails += p.Inventory().GetAmount(id)
	}
	if nails < 12 {
		p.SendMessage("You need at least 12 nails of any kind.")
		return true
	}
	p81Delete(p, ds2OakPlank, 8)
	p81Delete(p, ds2SwampPaste, 10)
	remaining := 12
	for _, id := range ds2NailItems {
		used := remaining
		if held := p.Inventory().GetAmount(id); held < used {
			used = held
		}
		if used > 0 {
			p81Delete(p, id, used)
		}
		remaining -= used
		if remaining == 0 {
			break
		}
	}
	p.SetAttribute(ds2AttrRowboat, true)
	p.SetAttribute(ds2AttrNativeStage, 65)
	pogSendVarbit(p, ds2VarbitStage, 65)
	p.SendMessage("You successfully build the boat.")
	return true
}

func (q *dragonSlayerII) travelRowboat(p *game.Player, objectID int, loc game.Location) bool {
	if objectID != 29916 && objectID != ds2RowboatObj && objectID != ds2RowboatSpace {
		return false
	}
	if loc.X != 3658 || loc.Y != 3848 || loc.Z != 0 ||
		!ds2Flag(p, ds2AttrRowboat) || q.stageOf(p) < ds2StageToLithkren ||
		q.stageOf(p) >= ds2StageComplete {
		return false
	}
	p81Move(p, game.Location{X: 3559, Y: 4004, Z: 0})
	p.SetAttribute(ds2AttrArrived, true)
	p.SendMessage("You row across to Lithkren and step ashore near the ancient fortress.")
	return true
}

func (q *dragonSlayerII) syncLithkrenNative(p *game.Player) {
	if q.stageOf(p) != ds2StageToLithkren || !ds2Flag(p, ds2AttrArrived) {
		return
	}
	native := 70
	switch {
	case ds2Flag(p, ds2AttrDiary):
		native = 85
	case ds2Flag(p, ds2AttrDallasTalked):
		native = 80
	case p.Location().Y >= 10000:
		native = 75
	}
	if ds2Count(p, ds2AttrNativeStage) == native {
		return
	}
	p.SetAttribute(ds2AttrNativeStage, native)
	pogSendVarbit(p, ds2VarbitStage, native)
}

func (q *dragonSlayerII) syncFleetNative(p *game.Player) {
	stage := q.stageOf(p)
	if stage != ds2StageFleet && stage != ds2StageGalvek {
		return
	}
	desired := q.nativeStage(stage, p)
	if sender := akdSenderOf(p); sender != nil && sender.GetVarbit(ds2VarbitStage) != desired {
		pogSendVarbit(p, ds2VarbitStage, desired)
	}
}

// climbNorthStairs claims the ladders:climb event for the
// Lithkren courtyard staircase (no paired cache loc).
func (q *dragonSlayerII) climbNorthStairs(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	stage := q.stageOf(p)
	if stage < ds2StageToLithkren || stage >= ds2StageLeaders ||
		!ds2Flag(p, ds2AttrArrived) || event.ObjectID != ds2NorthStairs {
		return
	}
	if event.Object == nil {
		return
	}
	loc := event.Object.Location()
	if loc.X != 3549 || loc.Y != 10469 || loc.Z != 0 {
		return
	}
	event.Handled = true
	p81Move(p, game.Location{X: 3549, Y: 10419, Z: 0})
}

func (q *dragonSlayerII) routeNorthStairs(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.ObjectID != ds2NorthStairs ||
		event.ClickType != 1 {
		return
	}
	p := event.Player
	stage := q.stageOf(p)
	if stage < ds2StageToLithkren || stage >= ds2StageLeaders || !ds2Flag(p, ds2AttrArrived) {
		return
	}
	loc := event.SourceLocation
	if loc.X != 3549 || loc.Y != 10469 || loc.Z != 0 {
		return
	}
	// Route to the reachable south perimeter tile; upstream
	// pathfinds the nearest reachable candidate.
	destination := game.Location{X: loc.X, Y: loc.Y - 1, Z: loc.Z}
	event.Destination = &destination
}

// ---- scenes / areas ----

func (q *dragonSlayerII) leaveScene(p *game.Player) {
	q.scenes.End(p, false)
	delete(q.boss, p)
}

// enterBossScene is upstream enterArea: a private box
// around the boss with the player pulled inside.
func (q *dragonSlayerII) enterBossScene(p *game.Player, bossID, x, y, radius int) *Scene {
	scene := q.scenes.Open(p, "dragon-slayer-ii",
		[]SceneBounds{{MinX: x - radius, MaxX: x + radius, MinY: y - radius, MaxY: y + radius, Z: 0}},
		SceneRules{NpcAggression: func(*game.Player, *game.NPC) bool { return true }},
		OpenOptions{})
	at := p.Location()
	dx, dy := at.X-x, at.Y-y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > 8 || dy > 8 {
		p81Move(p, game.Location{X: x - 1, Y: y, Z: 0})
	}
	boss := q.scenes.Actor(scene, bossID, SourceTile{X: x, Y: y, Z: 0}, nil)
	if boss != nil {
		if coordinator := boss.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(radius)
		}
	}
	q.boss[p] = boss
	return scene
}

var ds2VaultActors = []struct{ id, x, y int }{
	{12137, 1566, 5099}, {12138, 1567, 5099}, {8171, 1564, 5098},
	{12139, 1568, 5101}, {8177, 1570, 5103},
}

func (q *dragonSlayerII) enterVault(p *game.Player, resume bool) bool {
	if q.stageOf(p) != ds2StageLeaders || !ds2Flag(p, ds2AttrArrived) {
		return false
	}
	if !resume && ds2Flag(p, ds2AttrVaultDone) {
		p.SendMessage("The vault is silent now.")
		return true
	}
	if !resume && ds2Flag(p, ds2AttrVaultActive) {
		return true
	}
	at := SourceTile{X: 1566, Y: 5060, Z: 0}
	scene := q.scenes.Open(p, "dragon-slayer-ii-vault",
		[]SceneBounds{{MinX: 1539, MaxX: 1596, MinY: 5059, MaxY: 5107, Z: 0}},
		SceneRules{}, OpenOptions{At: &at})
	for _, actor := range ds2VaultActors {
		if npc := q.scenes.Actor(scene, actor.id, SourceTile{X: actor.x, Y: actor.y, Z: 0}, nil); npc != nil {
			npc.SetScriptedMovement(true)
		}
	}
	p.SetAttribute(ds2AttrVaultActive, true)
	q.talk(p, ds2DallasVault, "the-ultimate-weapon-talking-to-either-in-the-vault")
	return true
}

func (q *dragonSlayerII) finishVault(p *game.Player, complete bool) {
	p.SetAttribute(ds2AttrVaultActive, false)
	if complete {
		p.SetAttribute(ds2AttrVaultDone, true)
	}
	q.leaveScene(p)
	p81Move(p, game.Location{X: 3550, Y: 10423, Z: 0})
}

func (q *dragonSlayerII) searchAivasSkeleton(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	visible := event.ObjectID
	if event.Definition != nil {
		visible = event.Definition.ID()
	}
	if q.stageOf(p) != ds2StageToLithkren || !ds2Flag(p, ds2AttrArrived) ||
		!ds2Flag(p, ds2AttrDallasTalked) ||
		!(event.ObjectID == ds2AivasSkel1 || event.ObjectID == ds2AivasSkel2 ||
			event.ObjectID == 29871 || visible == ds2AivasSkel1 ||
			visible == ds2AivasSkel2 || visible == 29871) ||
		event.Location.X != 3555 || event.Location.Y != 10419 {
		return false
	}
	event.Handled = true
	if ds2Flag(p, ds2AttrDiaryFound) || p81Has(p, ds2AivasDiary, 1) {
		p.SendMessage("You have already taken Aivas' diary.")
		return true
	}
	if !ds2Give(p, ds2AivasDiary) {
		return true
	}
	p.SetAttribute(ds2AttrDiaryFound, true)
	q.talk(p, ds2Dallas2NPC, "to-lithkren-searching-the-charred-skeleton")
	return true
}

// ---- dialogue actions ----

func (q *dragonSlayerII) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	switch event.StepID {
	case "wKz-eF":
		if ds2Flag(p, ds2AttrRowboat) && stage >= ds2StageToLithkren && stage < ds2StageComplete {
			p81Move(p, game.Location{X: 3559, Y: 4004, Z: 0})
			p.SetAttribute(ds2AttrArrived, true)
			p.SetAttribute(ds2AttrNativeStage, 70)
			pogSendVarbit(p, ds2VarbitStage, 70)
		}
	case "MCUN0r":
		if stage == ds2StageLeaders && ds2Flag(p, ds2AttrVaultActive) {
			q.finishVault(p, true)
		}
	case "Zq2IQ9":
		if stage == ds2StageLeaders {
			p.SetAttribute(ds2AttrVaultActive, false)
			p.SetAttribute(ds2AttrVaultDone, true)
		}
	case "z9kHar":
		if stage == ds2StageDream && ds2Count(p, ds2AttrDream) >= 2 {
			event.Handled = true
			event.End = true
			q.enterBossScene(p, ds2RobertNPC, 1761, 3850, 18)
		}
	case "dragon-slayer-ii:bob-first-talk-complete":
		if stage == ds2StageDream {
			p.SetAttribute(ds2AttrDream, 1)
			event.Handled = true
			event.End = true
		}
	case "dragon-slayer-ii:sphinx-dream-complete":
		if stage == ds2StageDream {
			p.SetAttribute(ds2AttrDream, 2)
			pogSendVarbit(p, 6144, 1)
			pogSendVarbit(p, 6145, 0)
			event.Handled = true
			event.End = true
		}
	case "dragon-slayer-ii:lithkren-dallas-complete":
		if stage == ds2StageToLithkren && ds2Flag(p, ds2AttrArrived) {
			p.SetAttribute(ds2AttrDallasTalked, true)
			p.SetAttribute(ds2AttrNativeStage, 80)
			pogSendVarbit(p, ds2VarbitStage, 80)
			event.Handled = true
			event.End = true
		}
	case "dragon-slayer-ii:fossil-map-complete":
		if stage == ds2StageMap && ds2BitCount(ds2Count(p, ds2AttrMapHanded)) == 24 {
			p.SetAttribute(ds2AttrMapReady, true)
			pogSendVarbit(p, ds2VarbitStage, 45)
			event.Handled = true
			event.End = true
		}
	case "lXAPbM":
		if stage == ds2StageFleet {
			q.startAssault(p)
		}
	case "dragon-slayer-ii:lithkren-diary-complete":
		if stage == ds2StageToLithkren && ds2Flag(p, ds2AttrDiary) {
			q.advance(p, ds2StageDream)
			p.SetAttribute(ds2AttrDream, 0)
		}
	case "dragon-slayer-ii:bob-memories-complete":
		if stage == ds2StageDream {
			q.leaveScene(p)
			q.advance(p, ds2StageKeys)
			p81Move(p, game.Location{X: 2074, Y: 3912, Z: 0})
		}
	case "b5j1wa":
		if stage == ds2StageGalvek && ds2Flag(p, ds2AttrGalvekDead) {
			if !p81Has(p, ds2LocatorOrb, 1) && p81FreeSlots(p) < 1 {
				p.SendMessage("You need one free inventory space to receive the locator orb.")
				return
			}
			q.quest.Complete(p, CompleteOptions{})
			p.SetAttribute(ds2AttrGalvekDead, false)
		}
	case "mF7UO1":
		if stage >= ds2StageKeys && stage < ds2StageForge && ds2Count(p, ds2AttrMorytania) == 2 {
			event.Handled = true
			if !p81Has(p, ds2CensusItem, 1) && !ds2Give(p, ds2CensusItem) {
				event.End = true
			}
		}
	case "0ordv0":
		if stage >= ds2StageKeys && stage < ds2StageForge && ds2Count(p, ds2AttrMorytania) >= 2 {
			event.Handled = true
			if !p81Has(p, ds2CensusItem, 1) {
				p.SendMessage("You need to search the marked red bookcase for the census records first.")
				event.End = true
				return
			}
			p81Delete(p, ds2CensusItem, 1)
		}
	default:
		q.handleEllenAction(event)
	}
}

// ---- the assault ----

var ds2AssaultDragons = []struct{ id, x, y, z int }{
	{8079, 1695, 5665, 2}, {8080, 1688, 5665, 1}, {8081, 1679, 5665, 1},
	{8083, 1662, 5661, 1}, {8082, 1649, 5662, 1}, {8083, 1642, 5660, 1},
	{8082, 1635, 5666, 2}, {8085, 1655, 5688, 2}, {8086, 1668, 5698, 1},
	{8087, 1679, 5708, 2}, {8089, 1698, 5710, 1}, {8030, 1705, 5722, 0},
	{8091, 1666, 5734, 0},
}

// ds2Crossing is one deck link: click the object at
// (id,x,y,z) from approach, land on landing. Transcribed
// from upstream's QuestHelper-derived tables.
type ds2Crossing struct {
	id       int
	x, y, z  int
	approach game.Location
	landing  game.Location
	// runeOnly gates the post-adamant links to assault
	// index 12/13, as upstream.
	runeOnly bool
}

var ds2GapCrossings = []ds2Crossing{
	{32313, 1668, 5704, 1, game.Location{X: 1668, Y: 5704, Z: 1}, game.Location{X: 1668, Y: 5707, Z: 0}, false},
	{32313, 1655, 5682, 1, game.Location{X: 1655, Y: 5681, Z: 1}, game.Location{X: 1655, Y: 5684, Z: 0}, false},
	{32312, 1662, 5689, 1, game.Location{X: 1658, Y: 5688, Z: 1}, game.Location{X: 1665, Y: 5689, Z: 0}, false},
	{32312, 1679, 5708, 2, game.Location{X: 1679, Y: 5708, Z: 2}, game.Location{X: 1690, Y: 5708, Z: 1}, false},
	{32313, 1698, 5710, 1, game.Location{X: 1697, Y: 5710, Z: 1}, game.Location{X: 1698, Y: 5712, Z: 0}, false},
	{32313, 1706, 5722, 0, game.Location{X: 1705, Y: 5722, Z: 0}, game.Location{X: 1708, Y: 5723, Z: 1}, false},
	{32312, 1697, 5737, 2, game.Location{X: 1698, Y: 5737, Z: 2}, game.Location{X: 1696, Y: 5737, Z: 0}, false},
	{32313, 1688, 5737, 0, game.Location{X: 1689, Y: 5737, Z: 0}, game.Location{X: 1687, Y: 5738, Z: 0}, false},
	{32313, 1659, 5733, 0, game.Location{X: 1660, Y: 5734, Z: 0}, game.Location{X: 1657, Y: 5733, Z: 1}, false},
	{32313, 1657, 5725, 1, game.Location{X: 1657, Y: 5726, Z: 1}, game.Location{X: 1657, Y: 5724, Z: 0}, false},
	{32312, 1657, 5714, 0, game.Location{X: 1657, Y: 5717, Z: 0}, game.Location{X: 1657, Y: 5713, Z: 1}, false},
	{32312, 1655, 5704, 1, game.Location{X: 1656, Y: 5704, Z: 1}, game.Location{X: 1654, Y: 5704, Z: 0}, false},
	{32314, 1708, 5726, 1, game.Location{X: 1708, Y: 5725, Z: 1}, game.Location{X: 1708, Y: 5729, Z: 0}, true},
}

type ds2Jump struct {
	object  game.Location
	from    game.Location
	landing game.Location
}

var ds2WreckageJumps = []ds2Jump{
	{game.Location{X: 1638, Y: 5706, Z: 0}, game.Location{X: 1637, Y: 5706, Z: 0}, game.Location{X: 1640, Y: 5706, Z: 0}},
	{game.Location{X: 1645, Y: 5701, Z: 0}, game.Location{X: 1640, Y: 5706, Z: 0}, game.Location{X: 1645, Y: 5701, Z: 0}},
	{game.Location{X: 1648, Y: 5701, Z: 0}, game.Location{X: 1645, Y: 5701, Z: 0}, game.Location{X: 1647, Y: 5681, Z: 1}},
	{game.Location{X: 1655, Y: 5687, Z: 0}, game.Location{X: 1655, Y: 5684, Z: 0}, game.Location{X: 1655, Y: 5688, Z: 0}},
	{game.Location{X: 1668, Y: 5689, Z: 0}, game.Location{X: 1665, Y: 5689, Z: 0}, game.Location{X: 1668, Y: 5689, Z: 0}},
	{game.Location{X: 1698, Y: 5715, Z: 0}, game.Location{X: 1698, Y: 5712, Z: 0}, game.Location{X: 1698, Y: 5715, Z: 0}},
	{game.Location{X: 1668, Y: 5710, Z: 0}, game.Location{X: 1668, Y: 5707, Z: 0}, game.Location{X: 1673, Y: 5710, Z: 0}},
	{game.Location{X: 1702, Y: 5722, Z: 0}, game.Location{X: 1698, Y: 5715, Z: 0}, game.Location{X: 1702, Y: 5719, Z: 0}},
	{game.Location{X: 1705, Y: 5722, Z: 0}, game.Location{X: 1702, Y: 5719, Z: 0}, game.Location{X: 1705, Y: 5722, Z: 0}},
	{game.Location{X: 1710, Y: 5734, Z: 0}, game.Location{X: 1710, Y: 5731, Z: 0}, game.Location{X: 1705, Y: 5739, Z: 0}},
	{game.Location{X: 1693, Y: 5737, Z: 0}, game.Location{X: 1696, Y: 5737, Z: 0}, game.Location{X: 1688, Y: 5737, Z: 0}},
	{game.Location{X: 1679, Y: 5738, Z: 0}, game.Location{X: 1687, Y: 5738, Z: 0}, game.Location{X: 1676, Y: 5738, Z: 0}},
	{game.Location{X: 1670, Y: 5738, Z: 0}, game.Location{X: 1676, Y: 5738, Z: 0}, game.Location{X: 1670, Y: 5738, Z: 0}},
	{game.Location{X: 1663, Y: 5734, Z: 0}, game.Location{X: 1670, Y: 5738, Z: 0}, game.Location{X: 1666, Y: 5734, Z: 0}},
	{game.Location{X: 1660, Y: 5734, Z: 0}, game.Location{X: 1666, Y: 5734, Z: 0}, game.Location{X: 1660, Y: 5734, Z: 0}},
	{game.Location{X: 1645, Y: 5701, Z: 0}, game.Location{X: 1651, Y: 5701, Z: 0}, game.Location{X: 1640, Y: 5706, Z: 0}},
	{game.Location{X: 1638, Y: 5706, Z: 0}, game.Location{X: 1640, Y: 5706, Z: 0}, game.Location{X: 1637, Y: 5706, Z: 0}},
}

var ds2DebrisCrosses = []ds2Jump{
	{game.Location{X: 1668, Y: 5690, Z: 0}, game.Location{X: 1668, Y: 5689, Z: 0}, game.Location{X: 1668, Y: 5695, Z: 0}},
	{game.Location{X: 1709, Y: 5730, Z: 0}, game.Location{X: 1708, Y: 5729, Z: 0}, game.Location{X: 1710, Y: 5731, Z: 0}},
	{game.Location{X: 1657, Y: 5723, Z: 0}, game.Location{X: 1657, Y: 5724, Z: 0}, game.Location{X: 1657, Y: 5717, Z: 0}},
	{game.Location{X: 1653, Y: 5703, Z: 0}, game.Location{X: 1654, Y: 5704, Z: 0}, game.Location{X: 1651, Y: 5701, Z: 0}},
}

func (q *dragonSlayerII) assaultOf(p *game.Player) *ds2Assault {
	state := q.assault[p]
	if state == nil {
		state = &ds2Assault{integrity: 100, damage: map[string]*ds2Damage{}, galvekPhase: -1}
		q.assault[p] = state
	}
	return state
}

func (q *dragonSlayerII) inFleetScene(p *game.Player) bool {
	scene := q.scenes.Get(p)
	return scene != nil && scene.Name == "dragon-slayer-ii-fleet"
}

func (q *dragonSlayerII) enterFleetArea(p *game.Player, arrival game.Location) *Scene {
	var bounds []SceneBounds
	for plane := 0; plane < 4; plane++ {
		bounds = append(bounds, SceneBounds{MinX: 1600, MaxX: 1726, MinY: 5520, MaxY: 5758, Z: plane})
	}
	at := SourceTile{X: arrival.X, Y: arrival.Y, Z: arrival.Z}
	scene := q.scenes.Open(p, "dragon-slayer-ii-fleet", bounds, SceneRules{
		Multi:         true,
		NpcAggression: func(*game.Player, *game.NPC) bool { return true },
		Process: func(actor game.AreaActor) {
			if actor == nil || actor.AsPlayer() != p {
				return
			}
			if ds2Flag(p, ds2AttrDefense) {
				q.processAssaultShip(p)
				return
			}
			boss := q.boss[p]
			if boss == nil || boss.ID != ds2GalvekNPC || q.stageOf(p) != ds2StageGalvek {
				return
			}
			here, bossLoc := p.Location(), boss.Location()
			dx, dy := here.X-bossLoc.X, here.Y-bossLoc.Y
			if dx < 0 {
				dx = -dx
			}
			if dy < 0 {
				dy = -dy
			}
			if here.Z != bossLoc.Z || dx > 12 || dy > 12 {
				q.assaultOf(p).hazard = nil
				return
			}
			boss.SetScriptedMovement(true)
			q.processGalvek(p, boss)
		},
	}, OpenOptions{At: &at})
	return scene
}

func (q *dragonSlayerII) addAssaultObject(p *game.Player, id int, loc game.Location) *game.GameObject {
	scene := q.scenes.Get(p)
	if scene == nil {
		return nil
	}
	object := q.scenes.Loc(scene, SceneLoc{ID: id, Tile: SourceTile{X: loc.X, Y: loc.Y, Z: loc.Z}}, nil)
	state := q.assaultOf(p)
	state.objects = append(state.objects, object)
	return object
}

func (q *dragonSlayerII) removeAssaultObject(p *game.Player, object *game.GameObject) {
	if object == nil {
		return
	}
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Deregister(object, true)
	}
	scene := q.scenes.Get(p)
	if scene != nil {
		for i, entry := range scene.Locs {
			if entry == object {
				scene.Locs = append(scene.Locs[:i], scene.Locs[i+1:]...)
				break
			}
		}
	}
	state := q.assaultOf(p)
	for i, entry := range state.objects {
		if entry == object {
			state.objects = append(state.objects[:i], state.objects[i+1:]...)
			break
		}
	}
}

func (q *dragonSlayerII) clearAssaultObjects(p *game.Player) {
	state := q.assaultOf(p)
	for _, object := range append([]*game.GameObject(nil), state.objects...) {
		q.removeAssaultObject(p, object)
	}
	state.damage = map[string]*ds2Damage{}
}

func (q *dragonSlayerII) addAssaultTraversal(p *game.Player) {
	state := q.assaultOf(p)
	if state.traversal {
		return
	}
	scene := q.scenes.Get(p)
	if scene == nil {
		return
	}
	q.scenes.Loc(scene, SceneLoc{ID: 246, Tile: SourceTile{X: 1687, Y: 5665, Z: 2}}, nil)
	q.scenes.LocShape(scene, SceneLoc{ID: 245, Tile: SourceTile{X: 1687, Y: 5665, Z: 1}, Type: 10, Face: 2}, nil)
	state.traversal = true
}

func (q *dragonSlayerII) spawnAssaultDragon(p *game.Player, index int) {
	scene := q.scenes.Get(p)
	if scene == nil || index < 0 || index >= len(ds2AssaultDragons) {
		return
	}
	encounter := ds2AssaultDragons[index]
	dragon := q.scenes.Actor(scene, encounter.id,
		SourceTile{X: encounter.x, Y: encounter.y, Z: encounter.z}, nil)
	if dragon != nil {
		if coordinator := dragon.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(8)
		}
	}
	q.boss[p] = dragon
	p.SetAttribute(ds2AttrAssaultIndex, index)
	q.syncFleetNative(p)
}

func (q *dragonSlayerII) spawnGalvek(p *game.Player) {
	scene := q.scenes.Get(p)
	if scene == nil {
		return
	}
	galvek := q.scenes.Actor(scene, ds2GalvekNPC, SourceTile{X: 1631, Y: 5735, Z: 2}, nil)
	if galvek != nil {
		galvek.SetScriptedMovement(true)
		galvek.SetHitpoints(1200)
	}
	q.boss[p] = galvek
	state := q.assaultOf(p)
	state.galvekPhase = -1
	state.galvekTick = 0
	state.nextSpecial = 7
	state.specials = 0
	state.hazard = nil
	p.SendMessage("Galvek lands on the ship. Change prayers and watch the dragon's attacks carefully.")
}

func (q *dragonSlayerII) startAssault(p *game.Player) {
	index := ds2Count(p, ds2AttrCheckpoint)
	if ds2Flag(p, ds2AttrDefended) {
		index = ds2Count(p, ds2AttrAssaultIndex)
	}
	if index > len(ds2AssaultDragons)-1 {
		index = len(ds2AssaultDragons) - 1
	}
	if index < 0 {
		index = 0
	}
	if !ds2Flag(p, ds2AttrDefended) && index == 0 {
		if p81FreeSlots(p) < 4 {
			p.SendMessage("You need four free inventory spaces for the ship supplies.")
			return
		}
		q.enterFleetArea(p, game.Location{X: 1702, Y: 5543, Z: 1})
		p.SetAttribute(ds2AttrAssaultIndex, 0)
		p.SetAttribute(ds2AttrDefense, true)
		state := q.assaultOf(p)
		state.tick = 0
		state.integrity = 100
		state.damage = map[string]*ds2Damage{}
		state.sequence = 0
		state.objects = nil
		state.traversal = false
		for _, supply := range []struct{ id, x, y int }{
			{32293, 1699, 5530}, {32294, 1703, 5530},
			{32295, 1699, 5536}, {32296, 1703, 5536},
		} {
			q.addAssaultObject(p, supply.id, game.Location{X: supply.x, Y: supply.y, Z: 1})
		}
		p.SendMessage("Defend Brundt's ship for four minutes. Take the hammer, water container, swamp paste and revitalisation potion from the crates; repair the damage as it appears.")
		q.syncFleetNative(p)
		return
	}
	arrival := game.Location{X: 1702, Y: 5543, Z: 1}
	if ds2Flag(p, ds2AttrDefended) || index > 0 {
		arrival = game.Location{X: 1696, Y: 5665, Z: 2}
	}
	q.enterFleetArea(p, arrival)
	if index > 0 {
		q.addAssaultTraversal(p)
	}
	p.SetAttribute(ds2AttrAssaultIndex, index)
	switch {
	case index >= 10:
		p.SendMessage("The final wave attacks: defeat the mithril, adamant and rune dragons.")
	case index >= 7:
		p.SendMessage("The dragons press on: defeat the black, steel and brutal red dragons.")
	default:
		p.SendMessage("The allied fleet is under attack. Fight through the dragons and reach the grand ship.")
	}
	q.spawnAssaultDragon(p, index)
}

var ds2Repairs = []ds2Damage{
	{id: 32297, item: ds2WaterCont, action: "Douse", verb: "douse the fire"},
	{id: 32298, item: ds2SwampPasteQ, action: "Fill", verb: "fill the leak"},
	{id: 32300, item: ds2Revitalise, action: "Heal", verb: "heal the rower"},
	{id: 32305, item: ds2HammerItem, action: "Repair", verb: "repair the mast"},
}

var ds2DamageTiles = []game.Location{
	{X: 1702, Y: 5532, Z: 1}, {X: 1705, Y: 5534, Z: 1},
	{X: 1702, Y: 5542, Z: 1}, {X: 1705, Y: 5547, Z: 1},
}

func ds2TileKey(loc game.Location) string {
	return itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(loc.Z)
}

func (q *dragonSlayerII) processAssaultShip(p *game.Player) {
	state := q.assaultOf(p)
	state.tick++
	if state.tick%10 == 0 {
		active := len(state.damage)
		loss := 1
		if active >= 4 {
			loss = 4
		}
		state.integrity -= loss
		if state.integrity < 0 {
			state.integrity = 0
		}
		if state.integrity == 0 {
			q.clearAssaultObjects(p)
			state.tick = 0
			state.integrity = 100
			p.SendMessage("The ship's integrity reaches zero. The crew restore it and the assault begins again.")
			return
		}
		if active < 4 {
			entry := ds2Repairs[state.sequence%len(ds2Repairs)]
			state.sequence++
			for _, tile := range ds2DamageTiles {
				if _, taken := state.damage[ds2TileKey(tile)]; taken {
					continue
				}
				damage := entry
				damage.object = q.addAssaultObject(p, entry.id, tile)
				state.damage[ds2TileKey(tile)] = &damage
				p.SendMessage("Dragonfire damages the ship: " +
					strings.ToLower(entry.action) + " the damage before it gets worse.")
				break
			}
		}
	}
	if state.tick < 400 {
		return
	}
	q.clearAssaultObjects(p)
	p.SetAttribute(ds2AttrDefense, false)
	p.SetAttribute(ds2AttrDefended, true)
	p.SetAttribute(ds2AttrCheckpoint, 0)
	p.SendMessage("You hold Brundt's ship together until the fleet reaches the wrecks.")
	q.talk(p, ds2KoscheiNPC, "the-assault-crashing-the-ship")
	p81Move(p, game.Location{X: 1696, Y: 5665, Z: 2})
	q.spawnAssaultDragon(p, 0)
}

func (q *dragonSlayerII) takeAssaultSupply(p *game.Player, objectID int) bool {
	if !ds2Flag(p, ds2AttrDefense) {
		return false
	}
	items := map[int]int{
		32293: ds2HammerItem, 32294: ds2WaterCont,
		32295: ds2SwampPasteQ, 32296: ds2Revitalise,
	}
	item, ok := items[objectID]
	if !ok {
		return false
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need an inventory space for that ship supply.")
		return true
	}
	p81Give(p, item, 1)
	p.SendMessage("You take a supply for repairing Brundt's ship.")
	return true
}

func (q *dragonSlayerII) repairAssaultShip(p *game.Player, objectID, itemID int, loc game.Location) bool {
	if !ds2Flag(p, ds2AttrDefense) {
		return false
	}
	state := q.assaultOf(p)
	damage := state.damage[ds2TileKey(loc)]
	if damage == nil || damage.id != objectID {
		return false
	}
	if itemID != 0 && itemID != damage.item {
		return false
	}
	if !p81Has(p, damage.item, 1) {
		p.SendMessage("Take the correct supply to " + damage.verb + ".")
		return true
	}
	if damage.item != ds2HammerItem {
		p81Delete(p, damage.item, 1)
	}
	q.removeAssaultObject(p, damage.object)
	delete(state.damage, ds2TileKey(loc))
	state.integrity += 4
	if state.integrity > 100 {
		state.integrity = 100
	}
	p.SendMessage("You " + damage.verb + ". Ship integrity: " + itoa(state.integrity) + "%.")
	return true
}

// ---- assault traversal ----

func (q *dragonSlayerII) assaultStage(p *game.Player) bool {
	stage := q.stageOf(p)
	return (stage == ds2StageFleet || stage == ds2StageGalvek) &&
		ds2Flag(p, ds2AttrDefended) && q.inFleetScene(p)
}

func (q *dragonSlayerII) gapCrossing(p *game.Player, objectID int, loc game.Location) *ds2Crossing {
	if !q.assaultStage(p) {
		return nil
	}
	for i := range ds2GapCrossings {
		crossing := &ds2GapCrossings[i]
		if crossing.id != objectID || crossing.x != loc.X ||
			crossing.y != loc.Y || crossing.z != loc.Z {
			continue
		}
		if crossing.runeOnly {
			index := ds2Count(p, ds2AttrAssaultIndex)
			if index != 12 && index != len(ds2AssaultDragons) {
				return nil
			}
		}
		return crossing
	}
	if objectID != 32312 && objectID != 32313 {
		return nil
	}
	// Generic gap: cross its footprint from the side the
	// player stands on (definition size via the API).
	width, height := 1, 1
	if definition := q.api.ObjectDefinition(objectID, p); definition != nil {
		width, height = definition.SizeX(), definition.SizeY()
	}
	here := p.Location()
	if width >= height && here.Y >= loc.Y-1 && here.Y <= loc.Y+height {
		row := here.Y
		if row < loc.Y {
			row = loc.Y
		}
		if row > loc.Y+height-1 {
			row = loc.Y + height - 1
		}
		if here.X < loc.X {
			return &ds2Crossing{approach: game.Location{X: loc.X - 1, Y: row, Z: loc.Z},
				landing: game.Location{X: loc.X + width, Y: row, Z: loc.Z}}
		}
		if here.X >= loc.X+width {
			return &ds2Crossing{approach: game.Location{X: loc.X + width, Y: row, Z: loc.Z},
				landing: game.Location{X: loc.X - 1, Y: row, Z: loc.Z}}
		}
	} else if height > width && here.X >= loc.X-1 && here.X <= loc.X+width {
		column := here.X
		if column < loc.X {
			column = loc.X
		}
		if column > loc.X+width-1 {
			column = loc.X + width - 1
		}
		if here.Y < loc.Y {
			return &ds2Crossing{approach: game.Location{X: column, Y: loc.Y - 1, Z: loc.Z},
				landing: game.Location{X: column, Y: loc.Y + height, Z: loc.Z}}
		}
		if here.Y >= loc.Y+height {
			return &ds2Crossing{approach: game.Location{X: column, Y: loc.Y + height, Z: loc.Z},
				landing: game.Location{X: column, Y: loc.Y - 1, Z: loc.Z}}
		}
	}
	return nil
}

func (q *dragonSlayerII) jumpGap(event *plugins.ObjectInteractionEvent) bool {
	crossing := q.gapCrossing(event.Player, event.ObjectID, event.Location)
	if crossing == nil || event.Player.Location() != crossing.approach {
		return false
	}
	event.Handled = true
	p81Move(event.Player, crossing.landing)
	return true
}

func (q *dragonSlayerII) routeGap(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	if crossing := q.gapCrossing(event.Player, event.ObjectID, event.SourceLocation); crossing != nil {
		destination := crossing.approach
		event.Destination = &destination
	}
}

func (q *dragonSlayerII) wreckageJump(p *game.Player, objectID int, loc game.Location) *ds2Jump {
	if !q.assaultStage(p) || objectID != 32319 {
		return nil
	}
	here := p.Location()
	for i := range ds2WreckageJumps {
		jump := &ds2WreckageJumps[i]
		if jump.object == loc && (jump.from == here || jump.object == here) {
			return jump
		}
	}
	return nil
}

func (q *dragonSlayerII) jumpWreckage(event *plugins.ObjectInteractionEvent) bool {
	jump := q.wreckageJump(event.Player, event.ObjectID, event.Location)
	if jump == nil {
		return false
	}
	event.Handled = true
	p81Move(event.Player, jump.landing)
	return true
}

func (q *dragonSlayerII) routeWreckage(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	if jump := q.wreckageJump(event.Player, event.ObjectID, event.SourceLocation); jump != nil {
		destination := jump.from
		event.Destination = &destination
	}
}

func (q *dragonSlayerII) debrisCrossing(p *game.Player, objectID int, loc game.Location) *ds2Jump {
	if !q.assaultStage(p) || (objectID != 32316 && objectID != 32317) {
		return nil
	}
	index := ds2Count(p, ds2AttrAssaultIndex)
	if index != 12 && index != len(ds2AssaultDragons) {
		return nil
	}
	here := p.Location()
	for i := range ds2DebrisCrosses {
		crossing := &ds2DebrisCrosses[i]
		if crossing.object == loc && crossing.from == here {
			return crossing
		}
	}
	return nil
}

func (q *dragonSlayerII) crossDebris(event *plugins.ObjectInteractionEvent) bool {
	crossing := q.debrisCrossing(event.Player, event.ObjectID, event.Location)
	if crossing == nil {
		return false
	}
	event.Handled = true
	p81Move(event.Player, crossing.landing)
	return true
}

func (q *dragonSlayerII) routeDebris(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	if crossing := q.debrisCrossing(event.Player, event.ObjectID, event.SourceLocation); crossing != nil {
		destination := crossing.from
		event.Destination = &destination
	}
}

func (q *dragonSlayerII) climbRopeLadder(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.assaultStage(p) || event.ObjectID != 32323 {
		return false
	}
	index := ds2Count(p, ds2AttrAssaultIndex)
	if index != 12 && index != len(ds2AssaultDragons) {
		return false
	}
	loc := event.Location
	if loc.X != 1704 || loc.Y != 5739 || loc.Z != 0 {
		return false
	}
	here := p.Location()
	dx, dy := here.X-loc.X, here.Y-loc.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if here.Z != 0 || dx > 2 || dy > 2 {
		return false
	}
	event.Handled = true
	p81Move(p, game.Location{X: 1704, Y: 5739, Z: 2})
	return true
}

func (q *dragonSlayerII) claimAssaultLadder(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil || event.Handled || event.Object == nil {
		return
	}
	p := event.Player
	if !q.assaultStage(p) || !q.assaultOf(p).traversal {
		return
	}
	loc := event.Object.Location()
	if loc.X != 1687 || loc.Y != 5665 {
		return
	}
	down := event.ObjectID == 246 && loc.Z == 2
	up := event.ObjectID == 245 && loc.Z == 1
	if !down && !up {
		return
	}
	destination := game.Location{X: 1687, Y: 5664, Z: 2}
	name := "ladders:climbUp"
	if down {
		destination = game.Location{X: 1687, Y: 5662, Z: 1}
		name = "ladders:climbDown"
	}
	q.api.EmitCustomEvent(name, &ladders.ClimbEvent{Player: p, Destination: &destination})
	event.Handled = true
}

func (q *dragonSlayerII) routeAssaultLadder(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	p := event.Player
	if !q.assaultStage(p) || !q.assaultOf(p).traversal {
		return
	}
	loc := event.SourceLocation
	if loc.X != 1687 || loc.Y != 5665 {
		return
	}
	lower := event.ObjectID == 245 && loc.Z == 1
	upper := event.ObjectID == 246 && loc.Z == 2
	if !lower && !upper {
		return
	}
	destination := game.Location{X: 1687, Y: 5664, Z: 2}
	if lower {
		destination = game.Location{X: 1687, Y: 5662, Z: 1}
	}
	event.Destination = &destination
}

// ---- Galvek ----

func ds2DamagePlayer(p *game.Player, damage int) {
	p.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
}

func (q *dragonSlayerII) processGalvek(p *game.Player, boss *game.NPC) {
	state := q.assaultOf(p)
	hp := boss.CurrentHitpoints()
	phase := 3
	switch {
	case hp > 900:
		phase = 0
	case hp > 600:
		phase = 1
	case hp > 300:
		phase = 2
	}
	if state.galvekPhase != phase {
		state.galvekPhase = phase
		boss.SetNpcTransformationID(ds2GalvekPhases[phase])
		names := []string{"fire", "air", "water", "earth"}
		p.SendMessage("Galvek draws on the power of " + names[phase] +
			". Change your protection and watch for the special attack.")
	}
	state.galvekTick++
	if pending := state.hazard; pending != nil && state.galvekTick >= pending.impactAt {
		state.hazard = nil
		here := p.Location()
		dx, dy := here.X-pending.x, here.Y-pending.y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		near := dx <= 1 && dy <= 1
		switch pending.kind {
		case "fireball":
			if near {
				p.SendMessage("Galvek's fireball explodes beneath you!")
				damage := p.Skills().CurrentLevel(game.SkillHitpoints)
				if damage < 1 {
					damage = 1
				}
				ds2DamagePlayer(p, damage)
			} else {
				p.SendMessage("Galvek's fireball crashes into the deck where you stood.")
			}
		case "hurricane":
			if near {
				p.SendMessage("The hurricane catches you and drains your energy.")
				energy := p.GetRunEnergy() - 35
				if energy < 0 {
					energy = 0
				}
				p.SetRunEnergy(energy)
				p.Skills().DecreaseCurrentLevel(game.SkillRanged, 5, 0)
				ds2DamagePlayer(p, 20)
			} else {
				p.SendMessage("You avoid the worst of Galvek's hurricane.")
			}
		case "tsunami":
			if here.Y == pending.y && here.X != pending.gapX {
				p.SendMessage("The tsunami sweeps you off your feet!")
				ds2DamagePlayer(p, 109)
			} else {
				p.SendMessage("You find the gap and the wave passes over the deck.")
			}
		case "earth":
			if near {
				p.SendMessage("Galvek's earth attack entombs you in stone.")
				ds2DamagePlayer(p, 30)
			} else {
				p.SendMessage("The earth projectile smashes into the deck beside you.")
			}
		}
	}
	if state.hazard != nil || state.galvekTick < state.nextSpecial {
		return
	}
	here := p.Location()
	count := state.specials
	kind := "fireball"
	if count%2 != 0 {
		kind = []string{"fireball", "hurricane", "tsunami", "earth"}[phase]
	}
	state.specials = count + 1
	state.nextSpecial = state.galvekTick + 9
	if count > 0 && count%4 == 0 {
		game.DeactivatePrayers(&p.Mobile)
		p.SendMessage("Galvek's purple dragonfire extinguishes your prayers!")
	}
	switch kind {
	case "fireball":
		p.SendMessage("Galvek launches a fireball into the air. Move at least two tiles away!")
	case "hurricane":
		p.SendMessage("Galvek summons a hurricane. Move away before it reaches you!")
	case "tsunami":
		p.SendMessage("A tsunami sweeps across the ship. The one-tile gap is at " +
			itoa(here.X+2) + ", " + itoa(here.Y) + "; get into it!")
	case "earth":
		p.SendMessage("Galvek hurls a rock at you. Move aside before it entombs you!")
	}
	state.hazard = &ds2Hazard{
		kind: kind, x: here.X, y: here.Y, gapX: here.X + 2,
		impactAt: state.galvekTick + 3,
	}
}

// ---- key piece instances ----

func ds2Bounds(minX, maxX, minY, maxY int) []SceneBounds {
	var bounds []SceneBounds
	for plane := 0; plane < 4; plane++ {
		bounds = append(bounds, SceneBounds{MinX: minX, MaxX: maxX, MinY: minY, MaxY: maxY, Z: plane})
	}
	return bounds
}

// spawnCopies copies live world NPCs whose name matches
// from the source box into the instance (no spawn-table
// import; absent seam = no copies, fail-closed).
func (q *dragonSlayerII) spawnCopies(p *game.Player, scene *Scene,
	minX, maxX, minY, maxY int, match func(name string) bool, wander int) {
	if q.rt.npcsFunc == nil {
		return
	}
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil {
			continue
		}
		loc := npc.Location()
		if loc.X < minX || loc.X >= maxX || loc.Y < minY || loc.Y >= maxY {
			continue
		}
		if !match(q.rt.npcDefinitionName(npc.ID, p)) {
			continue
		}
		copyNPC := q.scenes.Actor(scene, npc.ID, SourceTile{X: loc.X, Y: loc.Y, Z: loc.Z}, nil)
		if copyNPC != nil && wander > 0 {
			if coordinator := copyNPC.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(wander)
			}
		}
	}
}

func (q *dragonSlayerII) sceneSource(p *game.Player, loc game.Location) (game.Location, bool) {
	scene := q.scenes.Get(p)
	if scene == nil || scene.Instance() == nil {
		return loc, false
	}
	return q.scenes.ToSource(p, loc), true
}

func (q *dragonSlayerII) inScene(p *game.Player, name string) bool {
	scene := q.scenes.Get(p)
	return scene != nil && scene.Name == name
}

func (q *dragonSlayerII) enterKaramja(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != ds2KaramjaCave || event.Location.X != 2943 ||
		event.Location.Y != 2894 || event.Location.Z != 0 {
		return false
	}
	event.Handled = true
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage > ds2StageForge {
		p.SendMessage("The cave is too dangerous to explore until you have learned about Robert the Strong's key pieces.")
		return true
	}
	parts := ds2Count(p, ds2AttrParts)
	if parts&1 != 0 && !p81Has(p, ds2KeyPiece1Item, 1) {
		parts &^= 1
		p.SetAttribute(ds2AttrParts, parts)
	}
	at := SourceTile{X: 2846, Y: 9292, Z: 0}
	exit := game.Location{X: 2942, Y: 2892, Z: 0}
	scene := q.scenes.Open(p, "dragon-slayer-ii-karamja",
		ds2Bounds(2816, 2879, 9200, 9303),
		SceneRules{Multi: true, NpcAggression: func(*game.Player, *game.NPC) bool { return true }},
		OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 352, SourceChunkY: 1150, Size: 13},
			At:       &at, Exit: &exit,
		})
	p.SetAttribute(ds2AttrKaramjaOn, true)
	plinthID := 32486
	if parts&1 != 0 {
		plinthID = 32487
	}
	q.scenes.Loc(scene, SceneLoc{ID: plinthID, Tile: SourceTile{X: 2848, Y: 9248, Z: 0}}, nil)
	q.spawnCopies(p, scene, 2816, 2880, 9216, 9280,
		func(name string) bool { return strings.HasPrefix(name, "Stone Guardian") }, 2)
	p.SendMessage("You descend into the ancient Karamjan Temple.")
	return true
}

func (q *dragonSlayerII) leaveKaramja(p *game.Player) bool {
	if !q.inScene(p, "dragon-slayer-ii-karamja") {
		return false
	}
	q.leaveScene(p)
	p.SetAttribute(ds2AttrKaramjaOn, false)
	p81Move(p, game.Location{X: 2942, Y: 2892, Z: 0})
	return true
}

func (q *dragonSlayerII) handleKaramjaPlinth(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inScene(p, "dragon-slayer-ii-karamja") {
		return false
	}
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage > ds2StageForge {
		return false
	}
	source, ok := q.sceneSource(p, event.Location)
	if !ok || source.X != 2848 || source.Y != 9248 || source.Z != 0 {
		return false
	}
	event.Handled = true
	switch event.ObjectID {
	case 32486, 32485:
		if p81Has(p, ds2KeyPiece1Item, 1) {
			q.installKaramjaPlinth(p, 32487)
			return true
		}
		if !ds2Give(p, ds2KeyPiece1Item) {
			return true
		}
		parts := ds2Count(p, ds2AttrParts) | 1
		p.SetAttribute(ds2AttrParts, parts)
		q.installKaramjaPlinth(p, 32487)
		p.SendMessage("You take the dragon key piece from the plinth.")
		if parts == 15 {
			q.advance(p, ds2StageForge)
		}
		return true
	case 32487:
		p.SendMessage("The plinth hums with ancient power and returns you to the temple entrance.")
		return q.leaveKaramja(p)
	}
	return false
}

func (q *dragonSlayerII) installKaramjaPlinth(p *game.Player, id int) {
	scene := q.scenes.Get(p)
	if scene == nil {
		return
	}
	target := q.scenes.TileFor(scene, SourceTile{X: 2848, Y: 9248, Z: 0})
	for _, object := range append([]*game.GameObject(nil), scene.Locs...) {
		if object.Location() == target {
			q.removeAssaultObject(p, object)
		}
	}
	q.scenes.Loc(scene, SceneLoc{ID: id, Tile: SourceTile{X: 2848, Y: 9248, Z: 0}}, nil)
}

func (q *dragonSlayerII) exitKaramjaStairs(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != ds2KaramjaStairs || !q.inScene(p, "dragon-slayer-ii-karamja") {
		return false
	}
	source, ok := q.sceneSource(p, event.Location)
	if !ok || source.X != 2846 || source.Y != 9293 || source.Z != 0 {
		return false
	}
	event.Handled = true
	p.SendMessage("You climb back out of the temple.")
	return q.leaveKaramja(p)
}

func (q *dragonSlayerII) searchKaramjaSkeleton(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inScene(p, "dragon-slayer-ii-karamja") || event.ObjectID != ds2KaramjaSkel {
		return false
	}
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage >= ds2StageForge {
		return false
	}
	source, ok := q.sceneSource(p, event.Location)
	if !ok || source.X != 2838 || source.Y != 9219 || source.Z != 0 {
		return false
	}
	event.Handled = true
	if ds2Flag(p, ds2AttrJournal) {
		p.SendMessage("You have already taken the journal from the skeleton.")
		return true
	}
	if !ds2Give(p, ds2JournalItem) {
		return true
	}
	p.SetAttribute(ds2AttrJournal, true)
	p.SendMessage("You find Malumac's journal among the skeleton's remains.")
	return true
}

func (q *dragonSlayerII) disableTrap(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inScene(p, "dragon-slayer-ii-karamja") || !ds2TrapObjs[event.ObjectID] {
		return false
	}
	event.Handled = true
	loc := event.Location
	acrossX := false
	if event.Object != nil && event.Object.Face()%2 == 1 {
		acrossX = true
	}
	cross := func() {
		here := p.Location()
		side := 0
		if acrossX {
			side = here.X - loc.X
		} else {
			side = here.Y - loc.Y
		}
		sign := -1
		if side > 0 {
			sign = 1
		}
		offset := sign * 2
		destination := loc
		if acrossX {
			destination.X = loc.X - offset
		} else {
			destination.Y = loc.Y - offset
		}
		p.MovementQueue().Reset(true)
		p81Move(p, destination)
	}
	if event.ObjectID == 32483 || event.ObjectID == 32484 {
		level := p.Skills().MaxLevel(game.SkillThieving)
		if level < 60 {
			p.SendMessage("You need at least 60 Thieving to disable these traps.")
			return true
		}
		disabled := q.trapsOff[p]
		if disabled == nil {
			disabled = map[string]bool{}
			q.trapsOff[p] = disabled
		}
		key := ds2TileKey(loc)
		if disabled[key] {
			p.SendMessage("You have already disabled this trap.")
			return true
		}
		if rand.Float64() < math.Min(0.9, float64(level)/100) {
			p.SendMessage("You carefully disable the wall trap.")
			disabled[key] = true
			cross()
		} else {
			p.SendMessage("You trigger the wall trap while trying to disable it.")
			ds2DamagePlayer(p, 1+rand.Intn(8))
		}
		return true
	}
	level := p.Skills().MaxLevel(game.SkillAgility)
	if level < 60 {
		p.SendMessage("You need at least 60 Agility to climb over these traps.")
		return true
	}
	if rand.Float64() < math.Min(0.9, float64(level)/100) {
		p.SendMessage("You nimbly climb over the floor trap.")
		cross()
	} else {
		p.SendMessage("You misjudge the trap and are struck by its blades.")
		ds2DamagePlayer(p, 1+rand.Intn(8))
	}
	return true
}

// ---- Shayzien crypt ----

type ds2Bust struct {
	item, template, object, empty, native int
	x, y, face                            int
	label, home, weapon                   string
}

var ds2Busts = []ds2Bust{
	{22086, 29905, 32414, 32413, 3, 1500, 9941, 3, "Aivas", "Zartharim", "crossbow"},
	{22084, 29903, 32416, 32415, 2, 1507, 9936, 1, "Camorra", "Saranthium", "axe"},
	{22083, 29902, 32418, 32417, 4, 1500, 9936, 2, "Robert", "Arkney", "bow"},
	{22085, 29904, 32420, 32419, 1, 1507, 9941, 0, "Tristan", "Karville", "sword"},
}

var ds2CryptPlinths = map[string]struct {
	id, x, y, width, height, varbit int
}{
	"north": {29906, 1503, 9941, 2, 1, 6152},
	"south": {29907, 1503, 9936, 2, 1, 6153},
	"east":  {29908, 1506, 9938, 1, 2, 6154},
	"west":  {29909, 1501, 9938, 1, 2, 6155},
}

var ds2CryptStairs = map[int][]struct {
	x, y, z  int
	toX, toY int
	toZ      int
}{
	32395: {{1479, 9950, 2, 1479, 9950, 1}, {1528, 9950, 2, 1528, 9950, 1}},
	32396: {{1479, 9950, 1, 1479, 9950, 2}, {1528, 9950, 1, 1528, 9950, 2}},
	32397: {{1524, 9967, 3, 1524, 9967, 2}},
	32398: {{1524, 9967, 2, 1524, 9967, 3}},
	32399: {{1483, 9933, 3, 1483, 9933, 2}},
	32400: {{1483, 9933, 2, 1483, 9933, 3}},
	32394: {{1503, 9927, 3, 1503, 9925, 2}, {1496, 9978, 2, 1494, 9978, 1}, {1510, 9978, 2, 1510, 9978, 1}},
	32393: {{1503, 9925, 2, 1503, 9927, 3}, {1494, 9978, 1, 1496, 9978, 2}, {1510, 9978, 1, 1510, 9978, 2}},
}

func ds2CryptPlaced(p *game.Player) map[string]int {
	placed := map[string]int{}
	switch value := p.GetAttribute(ds2AttrCryptPlaced).(type) {
	case map[string]int:
		for key, item := range value {
			placed[key] = item
		}
	case map[string]any:
		for key, item := range value {
			placed[key] = ds2AnyInt(item)
		}
	}
	return placed
}

func (q *dragonSlayerII) setCryptBustObject(p *game.Player, bust ds2Bust, id int) {
	scene := q.scenes.Get(p)
	if scene == nil {
		return
	}
	target := q.scenes.TileFor(scene, SourceTile{X: bust.x, Y: bust.y, Z: 1})
	for _, object := range append([]*game.GameObject(nil), scene.Locs...) {
		if object.Location() == target {
			q.removeAssaultObject(p, object)
		}
	}
	q.scenes.LocShape(scene, SceneLoc{
		ID: id, Tile: SourceTile{X: bust.x, Y: bust.y, Z: 1}, Type: 11, Face: bust.face,
	}, nil)
}

func (q *dragonSlayerII) setCryptVarbits(p *game.Player, placed map[string]int) {
	for direction, plinth := range ds2CryptPlinths {
		value := 0
		for _, bust := range ds2Busts {
			if bust.item == placed[direction] {
				value = bust.native
			}
		}
		pogSendVarbit(p, plinth.varbit, value)
	}
	native := 4
	switch {
	case ds2Flag(p, ds2AttrCryptKey) || p81Has(p, ds2KeyPiece4Item, 1):
		native = 36
	case len(placed) == 4:
		native = 30
	case ds2Flag(p, ds2AttrCryptSeen) || len(placed) > 0:
		native = 25
	}
	pogSendVarbit(p, ds2VarbitCrypt, native)
}

func (q *dragonSlayerII) resetCryptPuzzle(p *game.Player, randomize, revealClues bool) {
	order := ds2IntSlice(p, ds2AttrCryptOrder)
	if randomize || len(order) != 4 {
		order = []int{ds2Busts[0].item, ds2Busts[1].item, ds2Busts[2].item, ds2Busts[3].item}
		rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		p.SetAttribute(ds2AttrCryptOrder, order)
	}
	placed := map[string]int{}
	if !randomize {
		placed = ds2CryptPlaced(p)
	}
	p.SetAttribute(ds2AttrCryptPlaced, placed)
	if len(placed) > 0 {
		p.SetAttribute(ds2AttrCryptSeen, true)
	}
	for _, bust := range ds2Busts {
		heldOrPlaced := p81Has(p, bust.item, 1)
		for _, item := range placed {
			if item == bust.item {
				heldOrPlaced = true
			}
		}
		objectID := bust.object
		if heldOrPlaced || !ds2Flag(p, ds2AttrCryptSeen) {
			objectID = bust.empty
		}
		q.setCryptBustObject(p, bust, objectID)
	}
	q.setCryptVarbits(p, placed)
	if revealClues && len(order) == 4 {
		person := func(item int) ds2Bust {
			for _, bust := range ds2Busts {
				if bust.item == item {
					return bust
				}
			}
			return ds2Bust{}
		}
		north, south, west := person(order[0]), person(order[1]), person(order[2])
		p.SendMessage("The one from " + north.home + " sat at the north of the table.")
		p.SendMessage("The " + south.weapon + " bearer sat opposite " + north.label + ".")
		p.SendMessage("The " + west.weapon + " bearer sat at the west of the table; place the remaining bust east.")
	}
}

func (q *dragonSlayerII) enterCrypt(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != ds2CryptEntrance || event.Location.X != 1483 || event.Location.Y != 3548 {
		return false
	}
	event.Handled = true
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage > ds2StageForge || !ds2Flag(p, ds2AttrCryptReady) {
		p.SendMessage("You should find out what Camorra's clues say before entering the crypt.")
		return true
	}
	at := SourceTile{X: 1483, Y: 9933, Z: 3}
	exit := game.Location{X: 1483, Y: 3548, Z: 0}
	scene := q.scenes.Open(p, "dragon-slayer-ii-crypt",
		ds2Bounds(1472, 1567, 9920, 9983),
		SceneRules{Multi: true, NpcAggression: func(*game.Player, *game.NPC) bool { return true }},
		OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 184, SourceChunkY: 1240, Size: 12},
			At:       &at, Exit: &exit,
		})
	p.SetAttribute(ds2AttrCryptActive, true)
	q.spawnCopies(p, scene, 1472, 1568, 9920, 9984, func(name string) bool {
		lower := strings.ToLower(name)
		return strings.HasPrefix(lower, "skeleton") || strings.HasPrefix(lower, "zombie")
	}, 0)
	q.resetCryptPuzzle(p, len(ds2IntSlice(p, ds2AttrCryptOrder)) != 4, false)
	p.SendMessage("You descend into the Shayzien Crypts. The tomb lies on the lowest floor.")
	return true
}

func ds2InFootprint(x, y, fx, fy, width, height int) bool {
	return x >= fx && y >= fy && x < fx+width && y < fy+height
}

func (q *dragonSlayerII) handleCryptObject(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inScene(p, "dragon-slayer-ii-crypt") {
		return false
	}
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage > ds2StageForge {
		return false
	}
	visible := event.ObjectID
	if event.Definition != nil {
		visible = event.Definition.ID()
	}
	source, ok := q.sceneSource(p, event.Location)
	if !ok {
		return false
	}
	for _, id := range []int{visible, event.ObjectID} {
		for _, stair := range ds2CryptStairs[id] {
			if stair.x == source.X && stair.y == source.Y && stair.z == source.Z {
				event.Handled = true
				q.scenes.Place(p, SourceTile{X: stair.toX, Y: stair.toY, Z: stair.toZ})
				if stair.toZ < source.Z {
					p.SendMessage("You climb down.")
				} else {
					p.SendMessage("You climb up.")
				}
				return true
			}
		}
	}
	if (visible == 29901 || visible == 32411 || visible == 32412) &&
		ds2InFootprint(source.X, source.Y, 1503, 9938, 2, 2) && source.Z == 1 {
		event.Handled = true
		placed := ds2CryptPlaced(p)
		if visible == 32412 || len(placed) == 4 {
			if p81Has(p, ds2KeyPiece4Item, 1) {
				p.SendMessage("The tomb has already yielded its dragon key piece.")
				return true
			}
			if !ds2Give(p, ds2KeyPiece4Item) {
				return true
			}
			p.SetAttribute(ds2AttrCryptKey, true)
			parts := ds2Count(p, ds2AttrParts) | (1 << 3)
			p.SetAttribute(ds2AttrParts, parts)
			q.setCryptVarbits(p, placed)
			if parts == 15 {
				q.advance(p, ds2StageForge)
			}
			p.SendMessage("You search Camorra's tomb and take the dragon key piece.")
			return true
		}
		p.SetAttribute(ds2AttrCryptSeen, true)
		q.resetCryptPuzzle(p, len(ds2IntSlice(p, ds2AttrCryptOrder)) != 4, true)
		p.SendMessage("You inspect Camorra's tomb and study the clues around the table.")
		return true
	}
	for _, bust := range ds2Busts {
		if (bust.template != visible && bust.object != visible) ||
			bust.x != source.X || bust.y != source.Y || source.Z != 1 {
			continue
		}
		if !ds2Flag(p, ds2AttrCryptSeen) {
			return false
		}
		event.Handled = true
		placed := ds2CryptPlaced(p)
		already := p81Has(p, bust.item, 1)
		for _, item := range placed {
			if item == bust.item {
				already = true
			}
		}
		if already {
			p.SendMessage("You already have the bust of " + bust.label + ".")
			return true
		}
		if !ds2Give(p, bust.item) {
			return true
		}
		q.setCryptBustObject(p, bust, bust.empty)
		p.SendMessage("You pick up the bust of " + bust.label + ".")
		return true
	}
	return false
}

func (q *dragonSlayerII) placeCryptBust(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if !q.inScene(p, "dragon-slayer-ii-crypt") {
		return false
	}
	visible := event.ObjectID
	if event.Object != nil {
		// ItemOnObject carries no definition; the placed
		// plinth transforms share the footprint check.
		_ = visible
	}
	isPlinth := false
	for _, plinth := range ds2CryptPlinths {
		if plinth.id == visible {
			isPlinth = true
		}
	}
	for _, id := range []int{32421, 32422, 32423, 32424, 32425, 32426} {
		if id == visible {
			isPlinth = true
		}
	}
	isBust := false
	for _, bust := range ds2Busts {
		if bust.item == event.ItemID {
			isBust = true
		}
	}
	if !isPlinth || !isBust {
		return false
	}
	source, ok := q.sceneSource(p, event.Location)
	if !ok {
		return false
	}
	direction := ""
	for name, plinth := range ds2CryptPlinths {
		if ds2InFootprint(source.X, source.Y, plinth.x, plinth.y, plinth.width, plinth.height) {
			direction = name
		}
	}
	if direction == "" || !ds2Flag(p, ds2AttrCryptSeen) {
		return false
	}
	event.Handled = true
	order := ds2IntSlice(p, ds2AttrCryptOrder)
	expected := 0
	if len(order) == 4 {
		expected = map[string]int{
			"north": order[0], "south": order[1], "west": order[2], "east": order[3],
		}[direction]
	}
	if event.ItemID != expected {
		p.SendMessage("The bust does not fit this clue. The puzzle resets and the crypt throws you back upstairs.")
		for _, placedItem := range ds2CryptPlaced(p) {
			ds2Give(p, placedItem)
		}
		q.resetCryptPuzzle(p, true, true)
		q.scenes.Place(p, SourceTile{X: 1483, Y: 9933, Z: 3})
		return true
	}
	p81Delete(p, event.ItemID, 1)
	placed := ds2CryptPlaced(p)
	placed[direction] = event.ItemID
	p.SetAttribute(ds2AttrCryptPlaced, placed)
	for _, bust := range ds2Busts {
		if bust.item == event.ItemID {
			q.setCryptBustObject(p, bust, bust.empty)
		}
	}
	q.setCryptVarbits(p, placed)
	p.SendMessage("You place the bust at the " + direction + " of the table.")
	if len(placed) == 4 {
		p.SendMessage("The tomb unlocks. Search it for the dragon key piece.")
	}
	return true
}

// ---- Ungael laboratory ----

var ds2LabNotes = map[int]struct{ x, y, item int }{
	32073: {2254, 10465, 22051},
	32074: {2288, 10456, 22052},
	32075: {2290, 10474, 22053},
	32076: {2273, 10476, 22054},
	32077: {2273, 10455, 22055},
	32078: {2279, 10464, 22056},
}

func (q *dragonSlayerII) enterUngaelLab(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.inScene(p, "dragon-slayer-ii-ungael") {
		// Upstream pins the exit cave to one mapped tile;
		// any cave click inside the lab exits here.
		if event.ObjectID != ds2UngaelCave {
			return false
		}
		event.Handled = true
		q.leaveScene(p)
		p.SetAttribute(ds2AttrLabActive, false)
		p81Move(p, game.Location{X: 2248, Y: 4077, Z: 0})
		return true
	}
	if event.ObjectID != ds2UngaelCave || event.Location.X != 2248 || event.Location.Y != 4077 {
		return false
	}
	event.Handled = true
	if q.stageOf(p) < ds2StageKeys || !ds2Flag(p, ds2AttrVorkath) {
		p.SendMessage("Vorkath blocks the way into the Dragonkin laboratory.")
		return true
	}
	at := SourceTile{X: 2260, Y: 10464, Z: 0}
	exit := game.Location{X: 2248, Y: 4077, Z: 0}
	q.scenes.Open(p, "dragon-slayer-ii-ungael",
		ds2Bounds(2248, 2295, 10448, 10479),
		SceneRules{},
		OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 281, SourceChunkY: 1306, Size: 6},
			At:       &at, Exit: &exit,
		})
	p.SetAttribute(ds2AttrLabActive, true)
	p.SendMessage("You enter the Ungael laboratory. Search the machinery, then find a way to the locked eastern room.")
	return true
}

func (q *dragonSlayerII) handleUngaelLab(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inScene(p, "dragon-slayer-ii-ungael") {
		return false
	}
	source, ok := q.sceneSource(p, event.Location)
	if !ok {
		return false
	}
	if note, isNote := ds2LabNotes[event.ObjectID]; isNote &&
		q.stageOf(p) >= ds2StageKeys && source.X == note.x && source.Y == note.y {
		event.Handled = true
		if p81Has(p, note.item, 1) {
			p.SendMessage("You have already taken this set of Dragonkin notes.")
		} else if ds2Give(p, note.item) {
			p.SendMessage("You search the ancient apparatus and find an old Dragonkin note.")
		}
		return true
	}
	if event.ObjectID == ds2LeverObj && source.X == 2260 && source.Y == 10464 {
		event.Handled = true
		if p.GetRunEnergy() < 15 {
			p.SendMessage("You need at least 15% run energy to reach the other side in time.")
			return true
		}
		q.labUntil[p] = q.now().Add(30 * 600 * time.Millisecond)
		p.SetAttribute(ds2AttrLabTimer, q.now().Add(30*600*time.Millisecond).UnixMilli())
		p.SendMessage("You pull the lever. A door opens somewhere to the east!")
		return true
	}
	if event.ObjectID == ds2StoneChestObj && source.X == 2292 && source.Y == 10466 {
		event.Handled = true
		if q.now().After(q.labUntil[p]) {
			p.SendMessage("The eastern door has shut. Pull the lever again and hurry.")
			return true
		}
		if !p81Has(p, ds2KeyPiece3Item, 1) && p81FreeSlots(p) < 2 {
			p.SendMessage("You need two free inventory spaces for the key piece and ancient key.")
			return true
		}
		if !p81Has(p, ds2KeyPiece3Item, 1) {
			if !ds2Give(p, ds2KeyPiece3Item) {
				return true
			}
			parts := ds2Count(p, ds2AttrParts) | (1 << 2)
			p.SetAttribute(ds2AttrParts, parts)
			if parts == 15 {
				q.advance(p, ds2StageForge)
			}
		}
		if !p81Has(p, ds2AncientKey, 1) {
			ds2Give(p, ds2AncientKey)
		}
		p.SendMessage("You search the stone chest and take the Ungael dragon key piece and ancient key.")
		return true
	}
	return false
}

func (q *dragonSlayerII) syncUngaelExit(p *game.Player) {
	value := 0
	if ds2Flag(p, ds2AttrVorkath) || q.stageOf(p) >= ds2StageComplete {
		value = 30
	}
	pogSendVarbit(p, ds2VarbitUngael, value)
}

// ---- forge ----

func (q *dragonSlayerII) syncForgeVarbits(p *game.Player) {
	lit := ds2Count(p, ds2AttrForgeHeads)
	for _, head := range ds2ForgeHeads {
		value := 0
		if lit&head.bit != 0 {
			value = 1
		}
		pogSendVarbit(p, head.varbit, value)
	}
}

func (q *dragonSlayerII) protectForgeHead(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	if _, ok := ds2ForgeHeads[npc.ContentID()]; !ok {
		return
	}
	if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
		damage.SetDamage(0)
	}
}

func (q *dragonSlayerII) kindleForge(payload any) {
	event, ok := payload.(*game.MagicHitEffectsPayload)
	if !ok || event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	npc := event.Target.AsNPC()
	if p == nil || npc == nil || q.stageOf(p) != ds2StageForge {
		return
	}
	head, isHead := ds2ForgeHeads[npc.ContentID()]
	if !isHead {
		return
	}
	spellID := 0
	if event.Spell != nil {
		spellID = event.Spell.SpellID()
	}
	if spellID != 1189 && spellID != 21879 { // Fire Wave / Fire Surge
		return
	}
	if !p81Has(p, ds2AncientKey, 1) {
		p.SendMessage("The dragon heads remain dormant until you have the ancient key and all four key pieces.")
		return
	}
	for _, part := range ds2KeyParts {
		if !p81Has(p, part, 1) {
			p.SendMessage("The dragon heads remain dormant until you have the ancient key and all four key pieces.")
			return
		}
	}
	lit := ds2Count(p, ds2AttrForgeHeads) | head.bit
	p.SetAttribute(ds2AttrForgeHeads, lit)
	q.syncForgeVarbits(p)
	if lit == 7 {
		p.SendMessage("The three dragon heads blaze to life. The dragon forge is ready.")
	} else {
		p.SendMessage("The dragon head glows with the heat of the spell.")
	}
}

// forgeArea restricts casts on the heads to Fire Wave /
// Fire Surge during the FORGE stage.
func (q *dragonSlayerII) forgeArea() *game.Area {
	area := game.NewArea("Dragon Slayer II forge heads",
		[]game.Boundary{game.NewBoundary(1545, 1567, 4873, 4892, 0)})
	area.CanCastOnNpcHook = func(caster *game.Player, target *game.NPC, spell any) *bool {
		if target == nil {
			return nil
		}
		if _, isHead := ds2ForgeHeads[target.ContentID()]; !isHead {
			return nil
		}
		if caster == nil || q.stageOf(caster) != ds2StageForge {
			answer := false
			return &answer
		}
		spellID := 0
		if combatSpell, ok := spell.(game.CombatSpell); ok && combatSpell != nil {
			spellID = combatSpell.SpellID()
		}
		answer := spellID == 1189 || spellID == 21879
		return &answer
	}
	return area
}

// ---- objects ----

func (q *dragonSlayerII) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if q.handleObjectAction(event) {
		event.Handled = true
	}
}

func (q *dragonSlayerII) handleObjectAction(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	visible := event.ObjectID
	if event.Definition != nil {
		visible = event.Definition.ID()
	}
	option := p81OptionOf(event)
	if event.ObjectID == ds2BrokenDoorsObj && stage < ds2StageLeaders {
		p.SendMessage("The grandiose doors are still sealed. Find Aivas' diary and unlock the vault with the completed dragon key first.")
		return true
	}
	if q.searchMapSource(event) || q.interactFossilMap(event) {
		return true
	}
	if q.takeAssaultSupply(p, event.ObjectID) {
		return true
	}
	if q.repairAssaultShip(p, event.ObjectID, 0, event.Location) {
		return true
	}
	if event.ObjectID == 29916 || event.ObjectID == ds2RowboatSpace ||
		event.ObjectID == ds2RowboatObj || event.ObjectID == ds2LithkrenBoat ||
		visible == ds2RowboatSpace || visible == ds2RowboatObj || visible == ds2LithkrenBoat {
		return q.buildRowboat(event)
	}
	if q.handleUngaelLab(event) || q.enterUngaelLab(event) {
		return true
	}
	if stage == ds2StageLeaders && ds2Flag(p, ds2AttrArrived) &&
		ds2DoorObjs[visible] && strings.EqualFold(option, "enter") {
		return q.enterVault(p, false)
	}
	loc := event.Location
	if stage == ds2StageTunnel && ds2BlockageObjs[visible] &&
		(loc.X == 2859 || loc.X == 2860) && loc.Y == 9648 && loc.Z == 0 {
		progress := ds2Count(p, ds2AttrBlockage)
		if progress == 0 {
			progress = 15
		}
		switch {
		case progress == 15 && (strings.EqualFold(option, "investigate") || visible == 32165):
			p.SetAttribute(ds2AttrBlockage, 16)
			pogSendVarbit(p, ds2VarbitStage, 16)
			p.SendMessage("You examine the blockage and find a weak point in the rock.")
			return true
		case progress == 16 && (strings.EqualFold(option, "mine") || visible == 32167):
			if !p81Has(p, 1265, 1) && !p81Has(p, 1267, 1) {
				p.SendMessage("You need a pickaxe to mine through the blockage.")
				return true
			}
			p.SetAttribute(ds2AttrBlockage, 17)
			pogSendVarbit(p, ds2VarbitStage, 17)
			p.SendMessage("You mine through the blockage and uncover a hidden passage.")
			return true
		case progress == 17 && (strings.EqualFold(option, "enter") || visible == 32169):
			q.advance(p, ds2StageMural)
			pogSendVarbit(p, ds2VarbitStage, 17)
			p81Move(p, game.Location{X: 2867, Y: 9673, Z: 0})
			p.SendMessage("You enter the passage beyond the blockage.")
			return true
		}
	}
	if stage == ds2StageMural && event.ObjectID == ds2MuralObj && loc.X == 2866 && loc.Y == 9680 {
		if !ds2Flag(p, ds2AttrGuardian) {
			p.SetAttribute(ds2AttrBlockage, 22)
			pogSendVarbit(p, ds2VarbitStage, 22)
			p.SendMessage("As you investigate the mural, a Spawn attacks!")
			q.enterBossScene(p, ds2SpawnNPC, loc.X+2, loc.Y, 12)
			return true
		}
		p.SetAttribute(ds2AttrMuralRead, true)
		p.SetAttribute(ds2AttrBlockage, 30)
		pogSendVarbit(p, ds2VarbitStage, 30)
		p.SendMessage("You study the mural again and uncover the Dragonkin's hidden laboratory.")
		return true
	}
	if stage == ds2StageMural &&
		(event.ObjectID == 29721 || event.ObjectID == 32073 || event.ObjectID == 32074) {
		p.SetAttribute(ds2AttrNotesRead, true)
		p.SendMessage("You find notes describing the Dragonkin's experiments.")
		return true
	}
	if stage == ds2StageForge && ds2AnvilObjs[event.ObjectID] {
		if !p81Has(p, ds2AncientKey, 1) {
			p.SendMessage("You need the ancient key to reforge the dragon key.")
			return true
		}
		for _, part := range ds2KeyParts {
			if !p81Has(p, part, 1) {
				p.SendMessage("You need all four dragon key pieces.")
				return true
			}
		}
		if ds2Count(p, ds2AttrForgeHeads) != 7 {
			p.SendMessage("The dragon forge is still cold. Cast Fire Wave or Fire Surge on all three dragon heads in the Ancient Cavern first.")
			return true
		}
		if !p81Has(p, ds2HammerItem, 1) {
			p.SendMessage("You need a hammer to reforge the dragon key.")
			return true
		}
		for _, part := range ds2KeyParts {
			p81Delete(p, part, 1)
		}
		p81Delete(p, ds2AncientKey, 1)
		ds2Give(p, ds2DragonKeyItem)
		q.advance(p, ds2StageLithkren)
		return true
	}
	if stage >= ds2StageKeys && stage < ds2StageLeaders &&
		ds2Flag(p, ds2AttrArrived) && ds2DoorObjs[visible] {
		if !p81Has(p, ds2DragonKeyItem, 1) {
			p.SendMessage("The lock requires a dragon key.")
			return true
		}
		p81Delete(p, ds2DragonKeyItem, 1)
		p.SendMessage("The ancient doors unlock. Dallas and Bob enter the Lithkren laboratory.")
		q.advance(p, ds2StageLeaders)
		return true
	}
	if stage == ds2StageFleet && ds2Gangplanks[event.ObjectID] {
		p.SendMessage("Speak to Torfinn to rejoin the allied fleet.")
		return true
	}
	return false
}

func (q *dragonSlayerII) searchReldoBook(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	progress := ds2Count(p, ds2AttrMorytania)
	needsRecovery := progress == 2 && !p81Has(p, ds2CensusItem, 1)
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage >= ds2StageForge || (progress != 1 && !needsRecovery) {
		return false
	}
	if event.ObjectID != ds2ReldoBookcase || event.Location.X != 3211 || event.Location.Y != 3495 {
		return false
	}
	event.Handled = true
	q.talk(p, ds2ReldoNPC, "tristan-s-key-piece-finding-the-book")
	if progress == 1 {
		p.SetAttribute(ds2AttrMorytania, 2)
	}
	return true
}

// ---- items ----

func (q *dragonSlayerII) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	if q.repairAssaultShip(p, event.ObjectID, event.ItemID, event.Location) {
		event.Handled = true
		return
	}
	if q.placeCryptBust(event) {
		return
	}
	if stage == ds2StageDream && event.ItemID == ds2VialEmpty && ds2SinkObjs[event.ObjectID] {
		event.Handled = true
		p81Delete(p, ds2VialEmpty, 1)
		ds2Give(p, ds2VialWater)
		return
	}
	if stage == ds2StageDream && event.ItemID == ds2DreamPotion && ds2BrazierObjs[event.ObjectID] {
		event.Handled = true
		lit := 0
		if sender := akdSenderOf(p); sender != nil {
			lit = sender.GetVarbit(2430)
		}
		if lit < 1 {
			p.SendMessage("Light the ceremonial brazier with a tinderbox first.")
			return
		}
		p81Delete(p, ds2DreamPotion, 1)
		q.talk(p, ds2BobNPC, "robert-the-strong-using-the-potion-on-the-brazier")
		return
	}
	if stage >= ds2StageKeys && ds2Flag(p, ds2AttrArrived) &&
		event.ItemID == ds2DragonKeyItem && ds2DoorObjs[event.ObjectID] {
		objectEvent := &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: event.ObjectID, Location: event.Location,
		}
		if q.handleObjectAction(objectEvent) {
			event.Handled = true
		}
	}
}

func ds2PairHas(pair [2]int, id int) bool { return pair[0] == id || pair[1] == id }

func (q *dragonSlayerII) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	pair := [2]int{event.UsedItemID, event.UsedWithItemID}
	isNote := func(id int) bool {
		for _, note := range ds2UngaelNotes {
			if note == id {
				return true
			}
		}
		return false
	}
	if pair[0] != pair[1] && isNote(pair[0]) && isNote(pair[1]) {
		event.Handled = true
		for _, note := range ds2UngaelNotes {
			if !p81Has(p, note, 1) {
				p.SendMessage("You need all six Ungael notes before you can combine them.")
				return
			}
		}
		for _, note := range ds2UngaelNotes {
			p81Delete(p, note, 1)
		}
		ds2Give(p, ds2LabNotesItem)
		p.SendMessage("You combine the six old notes into a record of Zorgoth's Ungael experiments.")
		return
	}
	if stage >= ds2StageDream && stage < ds2StageKeys {
		switch {
		case ds2PairHas(pair, ds2AstralRune) && ds2PairHas(pair, ds2HammerItem):
			event.Handled = true
			p81Delete(p, ds2AstralRune, 1)
			ds2Give(p, ds2AstralShards)
			p.SendMessage("You crush the astral rune into shards.")
		case ds2PairHas(pair, ds2AstralShards) && ds2PairHas(pair, ds2PestleItem):
			event.Handled = true
			p81Delete(p, ds2AstralShards, 1)
			ds2Give(p, ds2GroundAstral)
		case ds2PairHas(pair, ds2VialWater) && ds2PairHas(pair, ds2Goutweed):
			event.Handled = true
			p81Delete(p, ds2VialWater, 1)
			p81Delete(p, ds2Goutweed, 1)
			ds2Give(p, ds2VialHerb)
		case ds2PairHas(pair, ds2VialHerb) && ds2PairHas(pair, ds2GroundAstral):
			event.Handled = true
			p81Delete(p, ds2VialHerb, 1)
			p81Delete(p, ds2GroundAstral, 1)
			ds2Give(p, ds2DreamPotion)
			p.SendMessage("You complete the dream potion.")
		}
		if event.Handled {
			return
		}
	}
	// Inert locator orb.
	if stage < ds2StageKeys || stage > ds2StageForge ||
		ds2Count(p, ds2AttrMorytania) < 4 ||
		!ds2PairHas(pair, ds2PipeItem) || !ds2PairHas(pair, ds2Dragonstone) {
		return
	}
	event.Handled = true
	if !p81Has(p, ds2ChiselItem, 1) {
		p.SendMessage("You need a chisel to cut the dragonstone.")
		return
	}
	if !p81Has(p, ds2MoltenGlass, 2) {
		p.SendMessage("You need two molten glass to make a locator orb.")
		return
	}
	p81Delete(p, ds2Dragonstone, 1)
	p81Delete(p, ds2MoltenGlass, 2)
	ds2Give(p, ds2InertOrb)
	p.SendMessage("You use the pipe and molten glass to encase the dragonstone in an inert locator orb.")
}

func (q *dragonSlayerII) finishLocatorOrb(p *game.Player, npcID int) {
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage > ds2StageForge || !p81Has(p, ds2InertOrb, 1) {
		return
	}
	p81Delete(p, ds2InertOrb, 1)
	ds2Give(p, ds2LocatorOrb)
	p.SetAttribute(ds2AttrMorytania, 5)
	target := ds2OrbTargets[rand.Intn(len(ds2OrbTargets))]
	p.SetAttribute(ds2AttrOrbTarget, []int{target[0], target[1]})
	q.talk(p, npcID, "tristan-s-key-piece-talking-to-ava-after-making-the-orb")
}

func (q *dragonSlayerII) feelLocatorOrb(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if !p81Has(p, ds2LocatorOrb, 1) {
		return false
	}
	event.Handled = true
	queue := p.GetCombat().HitQueue()
	damage := p.Skills().CurrentLevel(game.SkillHitpoints) - queue.QueuedDamage() - 1
	if damage > 10 {
		damage = 10
	}
	if damage > 0 {
		ds2DamagePlayer(p, damage)
	}
	target := ds2IntSlice(p, ds2AttrOrbTarget)
	stage := q.stageOf(p)
	if stage < ds2StageKeys || stage > ds2StageForge ||
		ds2Count(p, ds2AttrMorytania) < 5 || len(target) != 2 {
		p.SendMessage("The locator orb is unstable and hurts you as you use it.")
		return true
	}
	loc := p.Location()
	dx, dy := target[0]-loc.X, target[1]-loc.Y
	directions := []string{"north", "north-east", "east", "south-east",
		"south", "south-west", "west", "north-west"}
	index := int(math.Round(math.Atan2(float64(dx), float64(dy))/(math.Pi/4))) % 8
	if index < 0 {
		index += 8
	}
	absX, absY := dx, dy
	if absX < 0 {
		absX = -absX
	}
	if absY < 0 {
		absY = -absY
	}
	if absX <= 1 && absY <= 1 {
		p.SendMessage("The locator orb pulses strongly. The key piece must be buried very close by.")
	} else {
		p.SendMessage("The locator orb glows and pulls you " + directions[index] +
			". It shocks you as you use it.")
	}
	return true
}

func (q *dragonSlayerII) digForPiece(event *plugins.PluginItemActionEvent) bool {
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < ds2StageKeys || stage > ds2StageForge ||
		!p81Has(p, ds2LocatorOrb, 1) || !p81Has(p, ds2SpadeItem, 1) ||
		ds2Count(p, ds2AttrMorytania) < 5 {
		return false
	}
	event.Handled = true
	loc := p.Location()
	target := ds2IntSlice(p, ds2AttrOrbTarget)
	if len(target) != 2 {
		p.SendMessage("You dig around, but the ground here does not seem right.")
		return true
	}
	dx, dy := loc.X-target[0], loc.Y-target[1]
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > 1 || dy > 1 {
		p.SendMessage("You dig around, but the ground here does not seem right.")
		return true
	}
	if p81Has(p, ds2KeyPiece2Item, 1) {
		p.SendMessage("You have already recovered this dragon key piece.")
		return true
	}
	if !ds2Give(p, ds2KeyPiece2Item) {
		return true
	}
	parts := ds2Count(p, ds2AttrParts) | (1 << 1)
	p.SetAttribute(ds2AttrParts, parts)
	p.SendMessage("You dig up a dragon key piece from the swamp.")
	if parts == 15 {
		q.advance(p, ds2StageForge)
	}
	return true
}

func (q *dragonSlayerII) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	action := strings.ToLower(event.Option)
	switch {
	case event.ItemID == ds2LocatorOrb && action == "feel":
		q.feelLocatorOrb(event)
	case event.ItemID == ds2AivasDiary && action == "read":
		if ds2Flag(p, ds2AttrDiaryFound) && q.stageOf(p) == ds2StageToLithkren {
			event.Handled = true
			p.SetAttribute(ds2AttrDiary, true)
			p.SendMessage("Aivas' diary describes Robert the Strong leading the battle against the Dragonkin on Lithkren.")
			p.SetAttribute(ds2AttrNativeStage, 85)
			pogSendVarbit(p, ds2VarbitStage, 85)
		}
	case event.ItemID == ds2AncientDiary && action == "read":
		event.Handled = true
		p.SetAttribute(ds2AttrDiaryRead, true)
		p.SendMessage("You read the diary. It describes a Dragonkin conflict on Fossil Island.")
	case event.ItemID == ds2SpadeItem && action == "dig":
		q.digForPiece(event)
	}
}

// ---- deaths / login / logout ----

func (q *dragonSlayerII) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if q.stageOf(p) == ds2StageKeys && ds2Flag(p, ds2AttrUngaelTrip) &&
		(event.NpcID == 8060 || event.NpcID == 8061) {
		p.SetAttribute(ds2AttrVorkath, true)
		q.syncUngaelExit(p)
		p.SendMessage("Vorkath falls. The cave to the north-west leads to the Dragonkin laboratory.")
		return
	}
	if q.boss[p] == nil || event.NPC == nil || q.boss[p] != event.NPC {
		return
	}
	switch q.stageOf(p) {
	case ds2StageFleet:
		next := ds2Count(p, ds2AttrAssaultIndex) + 1
		switch {
		case next == 7:
			p.SetAttribute(ds2AttrCheckpoint, 7)
			q.talk(p, ds2ZorgothNPC, "the-assault-arrival-of-zorgoth-and-galvek")
			q.spawnAssaultDragon(p, next)
		case next == 10:
			p.SetAttribute(ds2AttrCheckpoint, 10)
			q.talk(p, ds2WiseOldMan, "the-assault-the-heroes-arrive")
			q.spawnAssaultDragon(p, next)
		case next < len(ds2AssaultDragons):
			if next == 1 {
				q.addAssaultTraversal(p)
			}
			q.spawnAssaultDragon(p, next)
		default:
			p.SetAttribute(ds2AttrAssaultIndex, len(ds2AssaultDragons))
			q.advance(p, ds2StageGalvek)
			q.talk(p, ds2ZorgothNPC, "the-assault-the-final-fight-begins")
			q.spawnGalvek(p)
		}
		return
	case ds2StageMural:
		p.SetAttribute(ds2AttrGuardian, true)
		p.SetAttribute(ds2AttrBlockage, 25)
		pogSendVarbit(p, ds2VarbitStage, 25)
		p.SendMessage("The Spawn collapses. You should investigate the mural again.")
	case ds2StageDream:
		q.talkSelect(p, ds2BobNPC, "robert-the-strong-robert-s-memories",
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return ds2AppendAction(steps, "Bob's recovered memories are complete.",
					"dragon-slayer-ii:bob-memories-complete")
			})
		return // scene ends with the memories action
	case ds2StageGalvek:
		p.SetAttribute(ds2AttrGalvekDead, true)
		p.SendMessage("Galvek falls. Speak to the heroes, then return to Alec Kincade at the Myths' Guild.")
		q.talk(p, ds2BrundtFleet, "the-assault-end-of-the-battle")
		q.syncFleetNative(p)
	}
	q.leaveScene(p)
}

func (q *dragonSlayerII) onLogin(p *game.Player) {
	if p == nil {
		return
	}
	q.clearVeosTravel(p)
	q.syncUngaelExit(p)
	q.syncForgeVarbits(p)
	if q.stageOf(p) >= ds2StageKeys &&
		(len(ds2IntSlice(p, ds2AttrCryptOrder)) == 4 ||
			len(ds2CryptPlaced(p)) > 0 || ds2Flag(p, ds2AttrCryptSeen) ||
			ds2Flag(p, ds2AttrCryptKey)) {
		q.setCryptVarbits(p, ds2CryptPlaced(p))
	}
	stage := q.stageOf(p)
	if stage == ds2StageTunnel || stage == ds2StageMural {
		progress := ds2Count(p, ds2AttrBlockage)
		if stage == ds2StageTunnel && progress == 20 {
			progress = 16
		}
		if stage == ds2StageTunnel && progress == 25 {
			progress = 17
		}
		if progress != ds2Count(p, ds2AttrBlockage) {
			p.SetAttribute(ds2AttrBlockage, progress)
		}
		switch progress {
		case 15, 16, 17, 22, 25, 30:
			pogSendVarbit(p, ds2VarbitStage, progress)
		}
	}
	if stage == ds2StageMap && len(ds2IntSlice(p, ds2AttrMapPos)) == 36 {
		q.sendMapPuzzleState(p, ds2IntSlice(p, ds2AttrMapPos), ds2IntSlice(p, ds2AttrMapRot))
	}
	if ds2Count(p, ds2AttrDream) >= 2 {
		pogSendVarbit(p, 6144, 1)
		pogSendVarbit(p, 6145, 0)
	}
	q.leaveScene(p)
	if ds2Flag(p, ds2AttrKaramjaOn) {
		p.SetAttribute(ds2AttrKaramjaOn, false)
		p81Move(p, game.Location{X: 2942, Y: 2892, Z: 0})
	}
	if ds2Flag(p, ds2AttrLabActive) {
		p.SetAttribute(ds2AttrLabActive, false)
		p81Move(p, game.Location{X: 2248, Y: 4077, Z: 0})
	}
	if ds2Flag(p, ds2AttrCryptActive) {
		p.SetAttribute(ds2AttrCryptActive, false)
		p81Move(p, game.Location{X: 1483, Y: 3548, Z: 0})
	}
	if ds2Flag(p, ds2AttrDefense) {
		p.SetAttribute(ds2AttrDefense, false)
		p81Move(p, game.Location{X: 2640, Y: 3697, Z: 0})
	}
	if stage == ds2StageFleet || stage == ds2StageGalvek {
		loc := p.Location()
		inside := loc.X >= 1600 && loc.X <= 1726 && loc.Y >= 5520 && loc.Y <= 5758
		if !inside {
			p81Move(p, game.Location{X: 2640, Y: 3697, Z: 0})
		}
	}
	q.syncFleetNative(p)
	if stage == ds2StageLeaders && ds2Flag(p, ds2AttrVaultActive) &&
		!ds2Flag(p, ds2AttrVaultDone) {
		q.enterVault(p, true)
	}
}

func (q *dragonSlayerII) onLogout(p *game.Player) {
	if p == nil {
		return
	}
	q.clearVeosTravel(p)
	if q.inFleetScene(p) {
		q.leaveScene(p)
		p.SetAttribute(ds2AttrDefense, false)
		stage := q.stageOf(p)
		if stage == ds2StageFleet || stage == ds2StageGalvek {
			p81Move(p, game.Location{X: 2640, Y: 3697, Z: 0})
		}
	}
}

func (q *dragonSlayerII) onPlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.leaveScene(p)
	p.SetAttribute(ds2AttrKaramjaOn, false)
	p.SetAttribute(ds2AttrLabActive, false)
	p.SetAttribute(ds2AttrCryptActive, false)
	p.SetAttribute(ds2AttrDefense, false)
}

// ---- registration ----

func registerDragonSlayerII(rt *runtime, api *plugins.Api) *dragonSlayerII {
	q := &dragonSlayerII{
		rt: rt, api: api,
		scenes:   NewQuestScenes(api, SceneOptions{}),
		boss:     map[*game.Player]*game.NPC{},
		assault:  map[*game.Player]*ds2Assault{},
		trapsOff: map[*game.Player]map[string]bool{},
		labUntil: map[*game.Player]time.Time{},
		now:      time.Now,
	}
	for _, key := range []string{
		ds2AttrLeaders, ds2AttrParts, ds2AttrAssaultIndex, ds2AttrCheckpoint,
		ds2AttrDefense, ds2AttrDefended, ds2AttrMorytania, ds2AttrOrbTarget,
		ds2AttrMuralRead, ds2AttrNotesRead, ds2AttrJournal, ds2AttrBlockage,
		ds2AttrGuardian, ds2AttrKaramjaOn, ds2AttrForgeHeads, ds2AttrUngaelTrip,
		ds2AttrVorkath, ds2AttrLabTimer, ds2AttrLabActive, ds2AttrCryptActive,
		ds2AttrCryptReady, ds2AttrCryptOrder, ds2AttrCryptPlaced,
		ds2AttrCryptSeen, ds2AttrCryptKey, ds2AttrRowboat, ds2AttrArrived,
		ds2AttrDiary, ds2AttrDallasTalked, ds2AttrNativeStage,
		ds2AttrVaultActive, ds2AttrVaultDone, ds2AttrDiaryFound, ds2AttrDream,
		ds2AttrMapFound, ds2AttrMapHanded, ds2AttrMapSolved, ds2AttrMapIntro,
		ds2AttrMapPos, ds2AttrMapRot, ds2AttrMapReady, ds2AttrDiaryRead,
		ds2AttrGalvekDead, ds2AttrTraining, ds2AttrJardric,
	} {
		api.PersistAttribute(key, 0)
	}

	orbItem := ds2LocatorOrb
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "dragon_slayer_ii",
		Name:            "Dragon Slayer II",
		VarpID:          ds2Varp,
		HasVarp:         true,
		VarbitID:        ds2VarbitStage,
		HasVarbit:       true,
		VarbitValue:     q.varbitValue,
		StartedValue:    intPtr(ds2StageStart),
		CompletionValue: intPtr(ds2StageComplete),
		QuestPoints:     5,
		XPRewards: []XPReward{
			{SkillID: game.SkillSmithing, Amount: 80000, Label: "Smithing"},
			{SkillID: game.SkillMining, Amount: 60000, Label: "Mining"},
			{SkillID: game.SkillAgility, Amount: 50000, Label: "Agility"},
			{SkillID: game.SkillThieving, Amount: 50000, Label: "Thieving"},
		},
		RewardItemID:    &orbItem,
		RewardItemLabel: "Locator orb",
		OtherRewards: []string{
			"Claim four 25,000 XP combat rewards from Ellen at the Myths' Guild",
			"Access to the Myths' Guild",
			"Access to Lithkren",
			"Access to Vorkath",
			"Access to the Fountain of Uhld",
			"Access to the Wrath Altar",
			"Access to adamant and rune dragons",
			"Ability to make super antifire potions",
			"Ability to make a dragonfire ward",
			"Ability to make ferocious gloves",
			"Ability to upgrade Ava's device",
			"Ability to reforge the dragon platebody and kiteshield",
			"Ability to teleport to Lithkren with a Digsite pendant",
		},
		BuildJournal: q.journal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			p.Skills().AddExperiences(game.SkillSmithing, 80000)
			p.Skills().AddExperiences(game.SkillMining, 60000)
			p.Skills().AddExperiences(game.SkillAgility, 50000)
			p.Skills().AddExperiences(game.SkillThieving, 50000)
		},
	})

	api.RegisterArea(q.forgeArea())
	api.OnCustomEvent("catspeak:can-understand", q.answerCatspeak)
	api.OnNpcDialogueVariant(q.oneiromancerVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	named := func(names []string, option string, handler plugins.NpcInteractionHandler) {
		for _, name := range names {
			api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{option: handler})
		}
	}
	named([]string{"Alec Kincade"}, "Talk-to", q.talkAlec)
	named([]string{"Ellen"}, "Talk-to", q.talkEllen)
	named([]string{"Dallas Jones"}, "Talk-to", q.talkDallas)
	named([]string{"Jardric"}, "Talk-to", q.talkJardric)
	named([]string{"Bob", "Bob the Cat"}, "Talk-to", q.talkBob)
	named([]string{"Sphinx"}, "Talk-to", q.talkSphinx)
	named([]string{"Reldo"}, "Talk-to", q.talkReldo)
	named([]string{"Sarah"}, "Talk-to", q.talkSarah)
	named([]string{"Ava"}, "Talk-to", q.talkAva)
	named([]string{"Torfinn"}, "Talk-to", q.talkTorfinn)
	named([]string{"Cabin Boy Herbert"}, "Talk-to", q.talkHerbert)
	named([]string{"Amelia"}, "Talk-to", q.talkAmelia)
	named([]string{"Istoria", "Imerominia", "Jonathan"}, "Talk-to", q.talkHistorian)
	named([]string{"Sir Amik Varze", "King Lathas", "Brundt the Chieftain", "King Roald"},
		"Talk-to", q.talkLeader)
	named([]string{"Veos"}, "Port Piscarilius", q.travelWithVeos)
	named([]string{"Veos"}, "Land's End", q.travelWithVeos)

	api.OnCustomEvent("npc-dialogue:action", q.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:choice", q.rememberVeosChoice)
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		event, ok := payload.(*game.NpcDialogueLineEvent)
		if !ok || event == nil || event.Player == nil {
			return
		}
		q.handleDreamLine(event)
		q.finishVeosTravel(event)
	})
	api.OnBeforeNpcInteraction(func(event *plugins.NpcInteractionEvent) {
		if event != nil {
			q.clearVeosTravel(event.Player)
		}
	})

	api.OnObjectInteraction(q.handleObject)
	api.OnObjectInteractionNamed("Ship", map[string]plugins.ObjectInteractionHandler{
		"Jump": q.jumpGap,
	})
	api.OnObjectInteractionNamed("Rope ladder", map[string]plugins.ObjectInteractionHandler{
		"Climb-up": q.climbRopeLadder,
	})
	api.OnObjectInteractionNamed("Debris", map[string]plugins.ObjectInteractionHandler{
		"Cross": q.crossDebris,
	})
	api.OnObjectInteractionNamed("Gap", map[string]plugins.ObjectInteractionHandler{
		"Jump": q.jumpGap,
	})
	api.OnObjectInteractionNamed("Wreckage", map[string]plugins.ObjectInteractionHandler{
		"Jump-to": q.jumpWreckage,
	})
	api.OnObjectInteractionNamed("Bookcase", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchReldoBook,
	})
	api.OnObjectFirstClick([]int{ds2KaramjaCave}, q.enterKaramja)
	api.OnObjectFirstClick([]int{ds2CryptEntrance}, q.enterCrypt)
	api.OnObjectFirstClick([]int{32485, 32486, 32487}, q.handleKaramjaPlinth)
	api.OnObjectFirstClick([]int{ds2KaramjaSkel}, q.searchKaramjaSkeleton)
	api.OnObjectFirstClick([]int{ds2AivasSkel1, ds2AivasSkel2, 29871}, q.searchAivasSkeleton)
	api.OnObjectFirstClick([]int{32481, 32482, 32483, 32484}, q.disableTrap)
	api.OnObjectFirstClick([]int{ds2KaramjaStairs}, q.exitKaramjaStairs)
	cryptObjects := []int{29901, 32411, 32412}
	for _, bust := range ds2Busts {
		cryptObjects = append(cryptObjects, bust.template, bust.object)
	}
	for id := range ds2CryptStairs {
		cryptObjects = append(cryptObjects, id)
	}
	api.OnObjectFirstClick(cryptObjects, q.handleCryptObject)
	api.OnObjectRoute(q.routeAssaultLadder)
	api.OnObjectRoute(q.routeGap)
	api.OnObjectRoute(q.routeWreckage)
	api.OnObjectRoute(q.routeDebris)
	api.OnObjectRoute(q.routeNorthStairs)
	api.OnCustomEvent("ladders:climb", q.climbNorthStairs)
	api.OnCustomEvent("ladders:climb", q.claimAssaultLadder)
	api.OnInterfaceActionClick(q.handleMapPuzzleClick)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(q.handleItemAction)
	api.OnCombatHitDamage(q.protectForgeHead)
	api.OnCustomEvent("magic:hit-effects", q.kindleForge)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event == nil || event.Player == nil {
			return
		}
		q.syncLithkrenNative(event.Player)
		q.syncFleetNative(event.Player)
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.onLogin(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			q.onLogout(event.Player)
		}
	})
	api.OnPlayerDeath(q.onPlayerDeath)
	return q
}
