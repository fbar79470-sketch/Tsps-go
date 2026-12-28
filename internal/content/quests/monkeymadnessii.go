package quests

import (
	"strings"

	"osrs-go-server/internal/content/greegrees"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Monkey Madness II (members), ported from
// MonkeyMadnessII.Quest.js (~2,300 lines).
//
// Key "monkey_madness_ii", stage varbit 5027 on varp 1339,
// completing at 195; intermediate values are pinned to the
// cache NPC/loc transforms (Garkor, breach Garkor, Le
// Smith, Nieve, incubator and lab passage multi-locs).
// Sibling varbits (read note, Anita's clue, tracking Kruk,
// Nieve at tree, Le Smith position, found handkerchief,
// Kob/Keef challenge) are kept in step with the stage.
//
// Requirements: Monkey Madness I, Enlightened Journey,
// The Eyes of Glouphrie, Troll Stronghold, Watchtower,
// Freeing King Awowogei (Recipe for Disaster rescue), and
// 69 Slayer, 70 Crafting, 60 Hunter, 55 Agility, 55
// Thieving, 60 Firemaking.
// Rewards: 4 Quest Points; 80,000 Slayer, 60,000 Agility,
// 50,000 Thieving and 50,000 Hunter XP; the Royal seed pod
// (dropped if the inventory is full), whose Commune
// teleports to the Grand Tree up to level-30 wilderness.
//
// Gaps / approximations (fail closed, named):
//   - The balloon-route varbit is read by no plugin, so
//     Enlightened Journey completion stands in for it
//     (upstream parity).
//   - Talk-to is claimed here for every quest NPC, since
//     the Grand Tree / Monkey Madness I selectors would
//     otherwise win; Awowogei is an owner-only spawn
//     (6812) released at completion, as the throne object
//     stays with Monkey Madness I. Zooknock ownership is
//     answered on "monkey-madness-ii:zooknock-ownership"
//     for the MM1 tunnel exchange.
//   - Instanced fights are owner-only spawns (Kruk, Kob,
//     Keef, lab/Stronghold gorillas, demonic Glough);
//     Crash Site gorillas are static spawns and counted.
//     Glough's copied-cave instance, room retreats and
//     combat specials (upstream Scene/Encounter/Combat
//     files) are NOT ported: he spawns owner-only in the
//     real cavern at the entry room, death credit is by
//     tracked identity at stage 160, and re-entering the
//     cavern respawns him after a failed attempt
//     (anti-softlock deviation, documented).
//   - Nieve does not follow; recruitment is the stage and
//     credit counts the player's own kills. The player's
//     pet is never detected, so her pet condition answers
//     "no pet" and the pet line is suppressed.
//   - Zooknock's Kruk-greegree conversation and the
//     device chisel step are functional messages (no
//     transcript exists upstream either). Kruk's remains
//     are a player-owned Take-remains object at stage 66.
//   - The seed pod's captured seq/spotanim names resolve
//     through the runtime gamevals seam when installed;
//     without it the teleport still lands with busy held
//     and the spam line, minus the pod animation.
//   - Jungle-grass/lab-passage/platform stealth routes
//     keep upstream's object gates; hazards and maze
//     routes are left to normal world interactions.

const (
	mm2Page          = "Monkey Madness II"
	mm2NarnodePage   = "King Narnode Shareen"
	mm2AnitaPage     = "Anita"
	mm2GarkorPage    = "Garkor"
	mm2ZooknockPage  = "Zooknock"
	mm2AwowogeiPage  = "Awowogei"
	mm2PostQuest     = "standard-dialogue-after-monkey-madness-ii"
	mm2PostQuestChar = "after-completing-monkey-madness-ii"

	mm2Varp                    = 1339
	mm2VarbitProgress          = 5027
	mm2VarbitReadNote          = 5028
	mm2VarbitAntiasClue        = 5030
	mm2VarbitTrackingKruk      = 5033
	mm2VarbitNieveAtTree       = 5038
	mm2VarbitFoundHandkerchief = 5039
	mm2VarbitLeSmithPos        = 5040
	mm2VarbitKeefChallenge     = 5066
	mm2VarbitKobChallenge      = 5067
	mm2VarbitBusy              = 12393

	mm2StageStarted            = 5
	mm2StageHandkerchief       = 10
	mm2StageAnita              = 15
	mm2StageUpstairs           = 20
	mm2StageDecrypted          = 25
	mm2StageBookShown          = 30
	mm2StageNoteAttempted      = 32
	mm2StageTranslated         = 35
	mm2StageKingTold           = 40
	mm2StageLoriAsked          = 45
	mm2StageAugusteAsked       = 50
	mm2StageCh1Done            = 55
	mm2StageGarkorBriefed      = 60
	mm2StageAwowogeiAsked      = 61
	mm2StageGarkorKruk         = 62
	mm2StageArcherAsked        = 65
	mm2StageKrukKilled         = 66
	mm2StageGreegree           = 70
	mm2StageAwowogeiAsKruk     = 71
	mm2StageCh2Done            = 72
	mm2StageKobChallenge       = 73
	mm2StageKobDefeated        = 74
	mm2StageKeefChallenge      = 75
	mm2StageKeefDefeated       = 76
	mm2StageSmithHunt          = 77
	mm2StageSmithTalked        = 78
	mm2StagePlatform           = 80
	mm2StageShipsSabotaged     = 82
	mm2StageGarkorLab          = 83
	mm2StageLabArrived         = 85
	mm2StageLabGorillas        = 90
	mm2StageMutagenTaken       = 95
	mm2StageMutagenCorrupted   = 100
	mm2StageGarkorAfterLab     = 105
	mm2StageAwowogeiTold       = 110
	mm2StageCh3Done            = 115
	mm2StageKingTold2          = 120
	mm2StageNieveRecruited     = 140
	mm2StageStrongholdGorillas = 145
	mm2StageGarkorBreach       = 150
	mm2StageCrashEntered       = 155
	mm2StageCrashGorillas      = 160
	mm2StageGloughDefeated     = 165
	mm2StageZooknockSaved      = 170
	mm2StageComplete           = 195
	mm2AwowogeiNPC             = 6812
	mm2BoatGuardNPC            = 6811
	mm2GloughCavernNPC         = 7100
	mm2GloughLabNPC            = 7115
	mm2GloughDemonNPC          = 7101
	mm2LabGorillaNPC           = 7095
	mm2StrongholdGorillaNPC    = 7097
	mm2LabStuntedGorillaNPC    = 7098
	mm2KrukCombatNPC           = 6805
	mm2KrukNPC                 = 6804
	mm2KobNPC                  = 7106
	mm2KobCombatNPC            = 7107
	mm2KeefNPC                 = 7104
	mm2KeefCombatNPC           = 7105
	mm2NarnodeNPC              = 8019
	mm2ZooknockTunnelNPC       = 7113
	mm2HandkerchiefItem        = 19521
	mm2NoteItem                = 19505
	mm2NoteLemonItem           = 19507
	mm2NoteHeatedItem          = 19509
	mm2ScrawledNoteItem        = 19511
	mm2TranslatedNoteItem      = 19513
	mm2SpyBookItem             = 19515
	mm2BrushItem               = 19517
	mm2JuiceBrushItem          = 19519
	mm2TranslationBookItem     = 784
	mm2LemonItem               = 2102
	mm2GrapesItem              = 1987
	mm2PestleItem              = 233
	mm2ChiselItem              = 1755
	mm2HammerItem              = 2347
	mm2TalismanItem            = 4023
	mm2KruksPawItem            = 19523
	mm2KrukGreegreeItem        = 19525
	mm2SatchelItem             = 19527
	mm2FilledSatchelItem       = 19528
	mm2ChargedOnyxItem         = 19560
	mm2DeconstructedOnyxItem   = 19562
	mm2SeedPodItem             = 19564
	mm2BananaItem              = 1963
	mm2SeedPodWildernessLimit  = 30
	mm2SatchelsPerRun          = 6
	mm2PlantedAttr             = "quest.monkey_madness_ii.planted"
	mm2LabKillsAttr            = "quest.monkey_madness_ii.lab-kills"
	mm2StrongholdKillsAttr     = "quest.monkey_madness_ii.stronghold-kills"
	mm2CrashTorturedAttr       = "quest.monkey_madness_ii.crash-tortured"
	mm2CrashDemonicAttr        = "quest.monkey_madness_ii.crash-demonic"
	mm2ScrawledReadAttr        = "quest.monkey_madness_ii.scrawled-read"
	mm2LabRideAttr             = "monkey-madness-ii:lab-gorilla-ride"
	mm2TreeInvestigateObj      = 28801
	mm2BranchDownMultiObj      = 28800
	mm2TreeUpObj               = 28657
	mm2BranchUpMultiObj        = 28659
	mm2TreeDownObj             = 28660
	mm2StatueObj               = 28670
	mm2GnomeCratesObj          = 28666
	mm2CandlesObj              = 28668
	mm2JungleGrassObj          = 28673
	mm2JungleGrassMultiObj     = 28810
	mm2LabCrateAObj            = 27100
	mm2LabCrateBObj            = 27101
	mm2LabCrateCObj            = 27102
	mm2DeviceObj               = 23117
	mm2SatchelCrateObj         = 28652
	mm2ExplosiveBarrelObj      = 28653
	mm2KrukEntranceObj         = 28684
	mm2LabHoldingAreaObj       = 25369
	mm2CrashCavernObj          = 28686
	mm2KrukRemainsObj          = 28675
)

var (
	mm2NarnodeIDs  = map[int]bool{8019: true, 8020: true, 1423: true}
	mm2AnitaIDs    = map[int]bool{7156: true, 7157: true, 7180: true}
	mm2LoriIDs     = map[int]bool{7154: true, 7179: true}
	mm2AugusteIDs  = map[int]bool{4715: true, 4716: true, 4717: true, 4718: true}
	mm2GarkorIDs   = map[int]bool{1434: true, 7111: true, 7158: true, 7159: true, 7181: true}
	mm2LumoIDs     = map[int]bool{1435: true, 7112: true, 7160: true, 7161: true, 1457: true}
	mm2ZooknockIDs = map[int]bool{1442: true, 7113: true, 7170: true, 7171: true, 1458: true}
	mm2ArcherIDs   = map[int]bool{5272: true, 5273: true, 5274: true, 6813: true}
	mm2KrukIDs     = map[int]bool{6804: true, 6805: true}
	mm2KobIDs      = map[int]bool{7106: true, 7107: true, 1452: true}
	mm2KeefIDs     = map[int]bool{7104: true, 7105: true, 1451: true}
	mm2SmithIDs    = map[int]bool{4722: true, 6806: true, 6807: true, 6808: true, 6809: true, 6810: true}
	mm2NieveIDs    = map[int]bool{6797: true, 7108: true, 7109: true, 7110: true, 1455: true}
	mm2CupboardIDs = map[int]bool{28664: true, 28665: true}
	mm2FireIDs     = map[int]bool{28661: true, 28662: true, 28663: true}
	mm2LabPassage  = map[int]bool{28682: true, 28683: true, 28813: true}
	mm2Incubator   = map[int]bool{15638: true, 16467: true, 28805: true}
	mm2TracksIDs   = map[int]bool{28808: true, 28809: true}
	mm2SabotageIDs = []int{28621, 28622, 28623, 28624, 28625, 28626}
	mm2CrashTort   = map[int]bool{7150: true, 7151: true}
	mm2CrashDemon  = map[int]bool{
		7144: true, 7145: true, 7146: true,
		7147: true, 7148: true, 7149: true,
	}
	mm2StartSkills = []struct{ skill, level int }{
		{game.SkillSlayer, 69}, {game.SkillCrafting, 70},
		{game.SkillHunter, 60}, {game.SkillAgility, 55},
		{game.SkillThieving, 55}, {game.SkillFiremaking, 60},
	}
	mm2StartQuests = []string{
		"monkey_madness_i", "enlightened_journey",
		"the_eyes_of_glouphrie", "troll_stronghold", "watchtower",
	}
	// Zooknock post-quest free replacements: condition
	// step, message step, item.
	mm2Reclaims = []struct {
		condition, message string
		item               int
	}{
		{"vCCtz2", "qhilom", 4024}, {"eUnnK9", "bzMEBy", 4025},
		{"mmr4it", "l9BRxu", mm2KrukGreegreeItem},
		{"QE-M1k", "VulznX", 4029}, {"0HZd3F", "O3moWv", 4030},
		{"moHRJE", "6WKlze", 4026}, {"FuxRIL", "S-kK90", 4027},
		{"Jkpi5j", "g6Dp--", 4031}, {"34nXxJ", "1FErIR", 4021},
		{"zZr5-T", "Xrklqr", 4035},
	}
	mm2LairLanding    = game.Location{X: 2531, Y: 9229, Z: 1}
	mm2DungeonEntry   = game.Location{X: 2509, Y: 9169, Z: 1}
	mm2KrukSpawn      = game.Location{X: 2535, Y: 9213, Z: 1}
	mm2KobSpawn       = game.Location{X: 2831, Y: 10061, Z: 2}
	mm2KeefSpawn      = game.Location{X: 2543, Y: 3031, Z: 0}
	mm2PlatformEntry  = game.Location{X: 2078, Y: 5397, Z: 1}
	mm2LabEntry       = game.Location{X: 2207, Y: 5447, Z: 0}
	mm2LabDeviceStand = game.Location{X: 2209, Y: 5488, Z: 0}
	mm2LabGorillaAt   = []game.Location{
		{X: 2205, Y: 5474, Z: 0}, {X: 2207, Y: 5474, Z: 0}, {X: 2209, Y: 5474, Z: 0},
	}
	mm2StrongholdAt = []game.Location{
		{X: 2436, Y: 3518, Z: 0}, {X: 2439, Y: 3516, Z: 0},
		{X: 2437, Y: 3512, Z: 0}, {X: 2432, Y: 3510, Z: 0},
	}
	mm2CrashLanding  = game.Location{X: 2130, Y: 5645, Z: 0}
	mm2GrandTreeKing = game.Location{X: 2465, Y: 3496, Z: 0}
	mm2SeedPodLand   = game.Location{X: 2465, Y: 3495, Z: 0}
	mm2AwowogeiSpawn = game.Location{X: 2803, Y: 2764, Z: 0}
	mm2GloughEntry   = game.Location{X: 2107, Y: 5677, Z: 0}
	mm2GloughSpawn   = game.Location{X: 2098, Y: 5677, Z: 0}
)

func mm2DialogueNPC(npcID int) bool {
	return mm2NarnodeIDs[npcID] || mm2AnitaIDs[npcID] || mm2LoriIDs[npcID] ||
		mm2AugusteIDs[npcID] || mm2GarkorIDs[npcID] || mm2LumoIDs[npcID] ||
		mm2ZooknockIDs[npcID] || mm2ArcherIDs[npcID] || mm2KrukIDs[npcID] ||
		mm2KobIDs[npcID] || mm2KeefIDs[npcID] || mm2SmithIDs[npcID] ||
		mm2NieveIDs[npcID] || npcID == mm2AwowogeiNPC ||
		npcID == mm2BoatGuardNPC || npcID == mm2GloughCavernNPC ||
		npcID == mm2GloughLabNPC || npcID == mm2GloughDemonNPC
}

type mm2State struct {
	kruk, kob, keef, glough, awowogei *game.NPC
	lab, stronghold                   []*game.NPC
	remains                           *game.GameObject
}

type monkeyMadnessII struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	states map[*game.Player]*mm2State
}

func (q *monkeyMadnessII) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *monkeyMadnessII) state(p *game.Player) *mm2State {
	state := q.states[p]
	if state == nil {
		state = &mm2State{}
		q.states[p] = state
	}
	return state
}

func (q *monkeyMadnessII) canStart(p *game.Player) bool {
	for _, req := range mm2StartSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false
		}
	}
	rescue := map[string]any{"player": p, "rescue": "king-awowogei", "complete": false}
	q.api.EmitCustomEvent("recipe-for-disaster:rescue-status", rescue)
	if complete, _ := rescue["complete"].(bool); !complete {
		return false
	}
	for _, key := range mm2StartQuests {
		if !k132aQuestComplete(q.rt, p, key) {
			return false
		}
	}
	return true
}

func mm2EquippedKruk(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == mm2KrukGreegreeItem
}

func mm2HasKrukGreegree(p *game.Player) bool {
	return p81Has(p, mm2KrukGreegreeItem, 1) || mm2EquippedKruk(p) ||
		p83InBank(p, mm2KrukGreegreeItem)
}

func mm2TryAdd(p *game.Player, itemID int) bool {
	if p81FreeSlots(p) <= 0 {
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func mm2InCrashSite(p *game.Player) bool {
	at := p.Location()
	return at.Z == 0 && at.X >= 2050 && at.X <= 2167 && at.Y >= 5640 && at.Y <= 5695
}

func (q *monkeyMadnessII) advance(p *game.Player, value int) {
	if q.stageOf(p) < value {
		q.quest.SetStage(p, value)
	}
	q.syncSideVarps(p)
	q.ensureAwowogei(p)
	q.ensureKrukRemains(p)
}

func (q *monkeyMadnessII) syncSideVarps(p *game.Player) {
	stage := q.stageOf(p)
	pogSendVarbit(p, mm2VarbitNieveAtTree,
		boolInt(stage >= mm2StageKingTold2 && stage < mm2StageComplete))
	pogSendVarbit(p, mm2VarbitLeSmithPos,
		boolInt(stage >= mm2StageSmithHunt && stage < mm2StageComplete))
	pogSendVarbit(p, mm2VarbitKobChallenge, boolInt(stage == mm2StageKobChallenge))
	pogSendVarbit(p, mm2VarbitKeefChallenge, boolInt(stage == mm2StageKeefChallenge))
	handkerchief := 0
	if stage >= mm2StageHandkerchief {
		handkerchief = 2
	} else if stage >= mm2StageStarted {
		handkerchief = 1
	}
	pogSendVarbit(p, mm2VarbitFoundHandkerchief, handkerchief)
	pogSendVarbit(p, mm2VarbitAntiasClue, boolInt(stage >= mm2StageAnita))
	pogSendVarbit(p, mm2VarbitTrackingKruk, boolInt(stage >= mm2StageArcherAsked))
	pogSendVarbit(p, mm2VarbitReadNote, boolInt(stage >= mm2StageDecrypted))
}

func (q *monkeyMadnessII) play(p *game.Player, npcID int, variant string) {
	q.rt.startTranscript(p, npcID, mm2Page, variant, nil)
}

// ---- spawns ----

func mm2Alive(npc *game.NPC) bool { return npc != nil && npc.IsRegistered() }

func (q *monkeyMadnessII) ensureAwowogei(p *game.Player) {
	state, stage := q.state(p), q.stageOf(p)
	if stage < mm2StageGarkorBriefed || stage >= mm2StageComplete {
		q.releaseAwowogei(p)
		return
	}
	if mm2Alive(state.awowogei) {
		return
	}
	state.awowogei = p81SpawnOwner(q.api, mm2AwowogeiNPC, mm2AwowogeiSpawn, p)
}

func (q *monkeyMadnessII) releaseAwowogei(p *game.Player) {
	state := q.state(p)
	if state.awowogei != nil {
		q.api.RemoveNpc(state.awowogei)
		state.awowogei = nil
	}
}

func (q *monkeyMadnessII) ensureKrukRemains(p *game.Player) {
	state := q.state(p)
	manager := q.api.GetObjectManager()
	if q.stageOf(p) != mm2StageKrukKilled {
		if state.remains != nil && manager != nil {
			manager.Deregister(state.remains, true)
		}
		state.remains = nil
		return
	}
	if state.remains != nil || manager == nil {
		return
	}
	object := game.NewGameObject(mm2KrukRemainsObj, mm2KrukSpawn, 10, 0, nil)
	object.SetOwner(p)
	manager.Register(object, true)
	state.remains = object
}

func (q *monkeyMadnessII) spawnKruk(p *game.Player) {
	state := q.state(p)
	if !mm2Alive(state.kruk) {
		state.kruk = p81SpawnOwner(q.api, mm2KrukCombatNPC, mm2KrukSpawn, p)
	}
}

func (q *monkeyMadnessII) spawnKob(p *game.Player) {
	state := q.state(p)
	if !mm2Alive(state.kob) {
		state.kob = p81SpawnOwner(q.api, mm2KobCombatNPC, mm2KobSpawn, p)
	}
}

func (q *monkeyMadnessII) spawnKeef(p *game.Player) {
	state := q.state(p)
	if !mm2Alive(state.keef) {
		state.keef = p81SpawnOwner(q.api, mm2KeefCombatNPC, mm2KeefSpawn, p)
	}
}

func (q *monkeyMadnessII) spawnGorillas(p *game.Player, lab bool) {
	state := q.state(p)
	tiles, npcID, killsAttr := mm2StrongholdAt, mm2StrongholdGorillaNPC, mm2StrongholdKillsAttr
	current := state.stronghold
	if lab {
		tiles, npcID, killsAttr, current = mm2LabGorillaAt, mm2LabGorillaNPC, mm2LabKillsAttr, state.lab
	}
	needed := len(tiles) - p81Attr(p, killsAttr)
	alive := 0
	for _, npc := range current {
		if mm2Alive(npc) {
			alive++
		}
	}
	if needed <= 0 || alive >= needed {
		return
	}
	next := make([]*game.NPC, len(tiles))
	for i, tile := range tiles {
		if i < len(current) && mm2Alive(current[i]) {
			next[i] = current[i]
		} else {
			next[i] = p81SpawnOwner(q.api, npcID, tile, p)
		}
	}
	if lab {
		state.lab = next
	} else {
		state.stronghold = next
	}
}

// spawnGlough is the documented simplification of the
// upstream instance encounter: owner-only demonic Glough
// in the real cavern entry room.
func (q *monkeyMadnessII) spawnGlough(p *game.Player) {
	if q.stageOf(p) != mm2StageCrashGorillas || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || !p.IsRegistered() {
		return
	}
	state := q.state(p)
	p81Move(p, mm2GloughEntry)
	if mm2Alive(state.glough) {
		return
	}
	state.glough = p81SpawnOwner(q.api, mm2GloughDemonNPC, mm2GloughSpawn, p)
}

// ---- NPC conversations ----

func (q *monkeyMadnessII) narnodeVariant(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage >= mm2StageZooknockSaved:
		return "chapter-v-reporting-back-to-king-narnode"
	case stage >= mm2StageCh3Done && stage < mm2StageStrongholdGorillas:
		return "chapter-iv-talking-to-king-narnode"
	case stage >= mm2StageCh3Done:
		return "chapter-iv-talking-to-king-narnode-2"
	case stage >= mm2StageCh1Done:
		return "chapter-i-talking-to-king-narnode-talking-to-king-narnode-again-3"
	case stage >= mm2StageAugusteAsked:
		return "chapter-i-talking-to-king-narnode-5"
	case stage >= mm2StageKingTold:
		return "chapter-i-talking-to-king-narnode-talking-to-king-narnode-again-2"
	case stage >= mm2StageTranslated:
		return "chapter-i-talking-to-king-narnode-4"
	case stage >= mm2StageNoteAttempted:
		return "chapter-i-talking-to-king-narnode-3"
	case stage >= mm2StageUpstairs:
		return "chapter-i-talking-to-king-narnode-2"
	case stage >= mm2StageStarted:
		return "chapter-i-talking-to-king-narnode-talking-to-king-narnode-again"
	}
	return "chapter-i-talking-to-king-narnode"
}

func (q *monkeyMadnessII) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || !mm2NarnodeIDs[ctx.NpcID] {
		return nil
	}
	stage := q.stageOf(ctx.Player)
	if stage >= mm2StageComplete {
		return p81Variant(mm2NarnodePage, mm2PostQuestChar)
	}
	if stage == 0 && !q.canStart(ctx.Player) {
		return nil
	}
	return p81Variant(mm2Page, q.narnodeVariant(ctx.Player))
}

func (q *monkeyMadnessII) garkorVariant(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage >= mm2StageCh3Done && stage < mm2StageStrongholdGorillas:
		return "chapter-iv-talking-to-garkor"
	case stage >= mm2StageCh3Done:
		return "chapter-iv-talking-to-garkor-talking-to-garkor-after-killing-enough-tortured-gorillas"
	case stage >= mm2StageAwowogeiTold:
		return "chapter-iii-talking-to-garkor-5"
	case stage >= mm2StageGarkorAfterLab:
		return "chapter-iii-talking-to-garkor-talking-to-garkor-again-2"
	case stage >= mm2StageMutagenCorrupted:
		return "chapter-iii-talking-to-garkor-4"
	case stage >= mm2StageGarkorLab:
		return "chapter-iii-talking-to-garkor-talking-to-garkor-again"
	case stage >= mm2StageShipsSabotaged:
		return "chapter-iii-talking-to-garkor-3"
	case stage >= mm2StageSmithTalked:
		return "chapter-iii-talking-to-garkor-2"
	case stage >= mm2StageKeefDefeated:
		return "chapter-iii-talking-to-garkor"
	case stage >= mm2StageCh2Done:
		return "chapter-ii-talking-to-garkor-talking-to-garkor-again-3"
	case stage >= mm2StageGreegree:
		return "chapter-ii-talking-to-garkor-3"
	case stage >= mm2StageArcherAsked:
		return "chapter-ii-talking-to-garkor-talking-to-garkor-again-2"
	case stage >= mm2StageAwowogeiAsked:
		return "chapter-ii-talking-to-garkor-2"
	case stage >= mm2StageGarkorBriefed:
		return "chapter-ii-talking-to-garkor-talking-to-garkor-again"
	}
	return "chapter-ii-talking-to-garkor"
}

func (q *monkeyMadnessII) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npcID, stage := event.Player, event.NpcID, q.stageOf(event.Player)
	option := p81NpcOptionOf(event)
	if npcID == mm2LabStuntedGorillaNPC && option == "Climb-on" {
		if stage != mm2StageGarkorLab {
			return false
		}
		event.Handled = true
		if !mm2EquippedKruk(p) {
			p.SendMessage("You need to wear the Kruk monkey greegree to pass the gorilla.")
			return true
		}
		p.SetAttribute(mm2LabRideAttr, true)
		q.advance(p, mm2StageLabArrived)
		q.play(p, mm2GloughLabNPC, "chapter-iii-at-glough-s-secret-lab-upon-arrival")
		q.spawnGorillas(p, true)
		return true
	}
	if option != "Talk-to" {
		return false
	}
	claim := func() bool { event.Handled = true; return true }
	switch {
	case mm2NarnodeIDs[npcID]:
		if stage == 0 && !q.canStart(p) {
			return false
		}
		if stage >= mm2StageComplete {
			q.rt.startTranscript(p, npcID, mm2NarnodePage, mm2PostQuestChar, event.NPC)
		} else {
			q.play(p, npcID, q.narnodeVariant(p))
		}
		return claim()
	case mm2AnitaIDs[npcID]:
		if stage == 0 && !q.canStart(p) {
			return false
		}
		switch {
		case stage >= mm2StageComplete:
			q.rt.startTranscript(p, npcID, mm2AnitaPage, mm2PostQuestChar, event.NPC)
		case stage >= mm2StageHandkerchief && stage < mm2StageAnita:
			q.play(p, npcID, "chapter-i-talking-to-anita")
		case stage >= mm2StageNoteAttempted && stage < mm2StageTranslated &&
			p81Has(p, mm2ScrawledNoteItem, 1):
			q.play(p, npcID, "chapter-i-talking-to-anita-2")
		default:
			q.rt.startTranscript(p, npcID, mm2AnitaPage, "standard-dialogue", event.NPC)
		}
		return claim()
	case mm2LoriIDs[npcID]:
		if stage < mm2StageKingTold {
			return false
		}
		q.play(p, npcID, "chapter-i-talking-to-assistant-lori")
		return claim()
	case mm2AugusteIDs[npcID]:
		if stage < mm2StageLoriAsked || stage >= mm2StageAugusteAsked {
			return false
		}
		q.play(p, npcID, "chapter-i-talking-to-auguste")
		return claim()
	case mm2GarkorIDs[npcID]:
		if stage < mm2StageCh1Done {
			return false
		}
		if stage >= mm2StageComplete {
			q.rt.startTranscript(p, npcID, mm2GarkorPage, mm2PostQuest, event.NPC)
			return claim()
		}
		variant := q.garkorVariant(p)
		switch variant {
		case "chapter-ii-talking-to-garkor-2":
			q.advance(p, mm2StageGarkorKruk)
		case "chapter-ii-talking-to-garkor-3":
			q.advance(p, mm2StageCh2Done)
		case "chapter-iii-talking-to-garkor":
			q.advance(p, mm2StageSmithHunt)
		case "chapter-iii-talking-to-garkor-2":
			q.advance(p, mm2StagePlatform)
		case "chapter-iii-talking-to-garkor-3":
			q.advance(p, mm2StageGarkorLab)
		case "chapter-iii-talking-to-garkor-4":
			q.advance(p, mm2StageGarkorAfterLab)
		case "chapter-iii-talking-to-garkor-5":
			q.advance(p, mm2StageCh3Done)
		}
		if npcID == 7111 && stage >= mm2StageStrongholdGorillas &&
			stage < mm2StageGarkorBreach {
			q.advance(p, mm2StageGarkorBreach)
		}
		q.play(p, npcID, variant)
		return claim()
	case mm2LumoIDs[npcID]:
		if stage < mm2StageKingTold2 || stage >= mm2StageCrashEntered {
			return false
		}
		if stage >= mm2StageStrongholdGorillas {
			q.play(p, npcID, "chapter-iv-talking-to-lumo-talking-to-lumo-after-killing-enough-tortured-gorillas")
		} else {
			q.play(p, npcID, "chapter-iv-talking-to-lumo")
		}
		return claim()
	case mm2ZooknockIDs[npcID]:
		return q.handleZooknockTalk(event)
	case npcID == mm2AwowogeiNPC:
		if stage >= mm2StageComplete {
			q.rt.startTranscript(p, npcID, mm2AwowogeiPage, mm2PostQuestChar, event.NPC)
			return claim()
		}
		if stage < mm2StageGarkorBriefed {
			return false
		}
		switch {
		case stage >= mm2StageGarkorAfterLab:
			q.play(p, npcID, "chapter-iii-talking-to-awowogei")
			q.advance(p, mm2StageAwowogeiTold)
		case stage >= mm2StageGreegree && mm2EquippedKruk(p):
			q.play(p, npcID, "chapter-ii-talking-to-awowogei-as-kruk")
			q.advance(p, mm2StageAwowogeiAsKruk)
		default:
			q.play(p, npcID, "chapter-ii-talking-to-awowogei")
		}
		return claim()
	case mm2ArcherIDs[npcID]:
		if stage < mm2StageGarkorKruk || stage >= mm2StageCh2Done {
			return false
		}
		variant := "chapter-ii-talking-to-the-monkey-archer"
		if stage >= mm2StageArcherAsked {
			variant += "-talking-to-the-monkey-archer-again"
		}
		q.advance(p, mm2StageArcherAsked)
		q.play(p, npcID, variant)
		return claim()
	case mm2KrukIDs[npcID]:
		if stage < mm2StageArcherAsked || stage > mm2StageKrukKilled || npcID != mm2KrukNPC {
			return false
		}
		q.play(p, npcID, "chapter-ii-confronting-kruk")
		return claim()
	case mm2KobIDs[npcID]:
		if stage != mm2StageCh2Done || npcID != mm2KobNPC {
			return false
		}
		q.play(p, npcID, "chapter-iii-talking-to-kob")
		return claim()
	case mm2KeefIDs[npcID]:
		if stage != mm2StageKobDefeated || npcID != mm2KeefNPC {
			return false
		}
		q.play(p, npcID, "chapter-iii-talking-to-keef")
		return claim()
	case mm2SmithIDs[npcID]:
		if stage < mm2StageSmithHunt {
			return false
		}
		variant := "chapter-iii-talking-to-assistant-le-smith-as-yourself"
		if mm2EquippedKruk(p) {
			variant = "chapter-iii-talking-to-assistant-le-smith-as-kruk"
		}
		q.play(p, npcID, variant)
		return claim()
	case npcID == mm2BoatGuardNPC:
		q.play(p, npcID, "chapter-iii-talking-to-the-monkey-guard")
		return claim()
	case mm2NieveIDs[npcID]:
		if stage < mm2StageKingTold2 || stage >= mm2StageComplete {
			return false
		}
		switch {
		case stage >= mm2StageStrongholdGorillas:
			q.play(p, npcID, "chapter-iv-talking-to-nieve-talking-to-nieve-after-killing-enough-tortured-gorillas")
		case stage >= mm2StageNieveRecruited:
			q.spawnGorillas(p, false)
			q.play(p, npcID, "chapter-iv-talking-to-nieve-talking-to-nieve-while-she-is-following-you")
		default:
			q.play(p, npcID, "chapter-iv-talking-to-nieve")
		}
		return claim()
	}
	return false
}

func (q *monkeyMadnessII) answerZooknockOwnership(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	npcID := attrInt(request["npcId"])
	if p == nil || !mm2ZooknockIDs[npcID] {
		return
	}
	stage := q.stageOf(p)
	request["owned"] = stage == mm2StageKrukKilled || stage >= mm2StageZooknockSaved ||
		(stage >= mm2StageGreegree && !mm2HasKrukGreegree(p))
}

func (q *monkeyMadnessII) isPostquestZooknock(p *game.Player, npcID int, pages []game.TranscriptPageRef) bool {
	if npcID != 7171 || q.stageOf(p) < mm2StageComplete {
		return false
	}
	for _, page := range pages {
		if page.Page == mm2ZooknockPage {
			return true
		}
	}
	return false
}

func mm2HasReclaim(p *game.Player, itemID int) bool {
	return p81Has(p, itemID, 1) || p83InBank(p, itemID)
}

func (q *monkeyMadnessII) handleZooknockTalk(event *plugins.NpcInteractionEvent) bool {
	p, npcID, stage := event.Player, event.NpcID, q.stageOf(event.Player)
	switch {
	case stage >= mm2StageComplete:
		event.Handled = true
		q.rt.startTranscript(p, npcID, mm2ZooknockPage, mm2PostQuest, event.NPC)
	case stage >= mm2StageGreegree && !mm2HasKrukGreegree(p):
		event.Handled = true
		if !mm2TryAdd(p, mm2KrukGreegreeItem) {
			p.SendMessage("You need a free inventory slot before Zooknock can hand you another greegree.")
			return true
		}
		p.SendMessage("Zooknock shapes another Kruk monkey greegree for you.")
	case stage >= mm2StageZooknockSaved:
		event.Handled = true
		q.rt.startTranscriptSelect(p, npcID, mm2Page,
			"chapter-v-after-defeating-glough", event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for i, step := range steps {
					if step.Speaker == "Zooknock" {
						return steps[i:]
					}
				}
				return steps
			})
	case stage == mm2StageKrukKilled:
		event.Handled = true
		if !p81Has(p, mm2KruksPawItem, 1) || !p81Has(p, mm2TalismanItem, 1) {
			p.SendMessage("Zooknock needs Kruk's paw and a monkey talisman.")
			return true
		}
		p81Delete(p, mm2KruksPawItem, 1)
		p81Delete(p, mm2TalismanItem, 1)
		p81Give(p, mm2KrukGreegreeItem, 1)
		p.SendMessage("Zooknock takes Kruk's paw and your talisman, and shapes a Kruk monkey greegree.")
		q.advance(p, mm2StageGreegree)
	default:
		return false
	}
	return true
}

// ---- transcript events ----

func (q *monkeyMadnessII) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Zooknock post-quest replacements first (message steps).
	if event.Kind == "message" && q.isPostquestZooknock(p, event.NPCID, event.Pages) {
		for _, reclaim := range mm2Reclaims {
			if reclaim.message != event.StepID {
				continue
			}
			event.Handled = true
			switch {
			case mm2HasReclaim(p, reclaim.item):
				p.SendMessage("You already have one of those.")
				event.End = true
			case !mm2TryAdd(p, reclaim.item):
				p.SendMessage("You need a free inventory slot before Zooknock can hand you a replacement.")
				event.End = true
			default:
				event.Box = &game.NpcDialogueBox{Items: []int{reclaim.item}}
			}
			return
		}
	}
	if !mm2DialogueNPC(event.NPCID) {
		return
	}
	switch event.StepID {
	case "1cZ5q5":
		p81Delete(p, mm2HandkerchiefItem, 1)
		q.advance(p, mm2StageAnita)
	case "B8_LH9":
		if !q.hasMysteriousNote(p) {
			p81Give(p, mm2NoteItem, 1)
		}
	case "jwE-bA":
		q.advance(p, mm2StageBookShown)
	case "-HXvYT":
		p81Grant(p, mm2TranslationBookItem)
	case "H_6MDI":
		q.advance(p, mm2StageNoteAttempted)
	case "a1AZnL":
		if !p81Has(p, mm2TranslatedNoteItem, 1) && !mm2TryAdd(p, mm2TranslatedNoteItem) {
			p.SendMessage("You need a free inventory slot for the translated note.")
			return
		}
		q.advance(p, mm2StageTranslated)
	case "IxEFah":
		q.advance(p, mm2StageKingTold)
	case "C7KDQ5":
		if !p81Has(p, mm2ChargedOnyxItem, 1) && !p81Has(p, mm2DeconstructedOnyxItem, 1) {
			p81Give(p, mm2ChargedOnyxItem, 1)
		}
	case "GHfqMr":
		if p81Has(p, mm2ChargedOnyxItem, 1) {
			p81Delete(p, mm2ChargedOnyxItem, 1)
			p81Give(p, mm2DeconstructedOnyxItem, 1)
		}
	case "D48jrs":
		p81Delete(p, mm2DeconstructedOnyxItem, 1)
		q.advance(p, mm2StageMutagenTaken)
	case "3ua0rB":
		q.advance(p, mm2StageMutagenCorrupted)
	case "FWgGzC":
		q.advance(p, mm2StageNieveRecruited)
		q.spawnGorillas(p, false)
	case "DPLs0V":
		if q.stageOf(p) == mm2StageCrashGorillas {
			q.spawnGlough(p)
		}
	case "7wLJF6":
		q.advance(p, mm2StageZooknockSaved)
	case "ZNn05x":
		p81Move(p, mm2CrashLanding)
	case "FRajWl":
		if !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
		q.releaseAwowogei(p)
	}
}

func (q *monkeyMadnessII) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !mm2DialogueNPC(event.NPCID) {
		return
	}
	p, npcID, stage := event.Player, event.NPCID, q.stageOf(event.Player)
	switch {
	case mm2NarnodeIDs[npcID]:
		if event.Option == "I'll help you look for Glough." && stage == 0 {
			q.advance(p, mm2StageStarted)
		}
	case mm2GarkorIDs[npcID]:
		if event.Option == "It's worth a shot." {
			q.advance(p, mm2StageGarkorBriefed)
		}
	case npcID == mm2AwowogeiNPC:
		if event.Option == "Of course, my king." {
			q.advance(p, mm2StageAwowogeiAsked)
		}
	case mm2LoriIDs[npcID]:
		if event.Option == "Who are you?" {
			q.advance(p, mm2StageLoriAsked)
		}
	case mm2AugusteIDs[npcID]:
		if event.Option == "Thanks for the information." {
			q.advance(p, mm2StageAugusteAsked)
		}
	case mm2KobIDs[npcID] && event.Option == "I accept your challenge.":
		if stage == mm2StageCh2Done {
			q.advance(p, mm2StageKobChallenge)
			q.spawnKob(p)
			p.SendMessage("Kob bellows and charges at you!")
		}
	case mm2KeefIDs[npcID] && event.Option == "I accept your challenge.":
		if stage == mm2StageKobDefeated {
			q.advance(p, mm2StageKeefChallenge)
			q.spawnKeef(p)
			p.SendMessage("Keef roars and charges at you!")
		}
	case mm2SmithIDs[npcID] && event.Option == "Where is the fleet, currently?":
		q.advance(p, mm2StageSmithTalked)
	case npcID == mm2BoatGuardNPC && event.Option == "Can I visit the platform?":
		if stage >= mm2StagePlatform {
			p81Move(p, mm2PlatformEntry)
			p.SendMessage("The monkey rows you out to the construction platform.")
			q.advance(p, mm2StagePlatform)
		} else {
			p.SendMessage("You should speak to Sergeant Garkor before boarding.")
		}
	case mm2NieveIDs[npcID] && event.Option == "Yes." && stage < mm2StageNieveRecruited:
		q.advance(p, mm2StageNieveRecruited)
		q.spawnGorillas(p, false)
		p.SendMessage("Nieve checks her equipment and nods. Let's defend the Stronghold!")
	case (npcID == mm2GloughCavernNPC || mm2ZooknockIDs[npcID]) &&
		event.Option == "Yes." && stage >= mm2StageZooknockSaved:
		p81Move(p, mm2GrandTreeKing)
	}
}

func (q *monkeyMadnessII) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !mm2DialogueNPC(event.NPCID) {
		return
	}
	p := event.Player
	if mm2NarnodeIDs[event.NPCID] {
		switch {
		case strings.HasPrefix(event.Text, "Glough is a threat to us all... I must hereby re-assign you"):
			q.advance(p, mm2StageCh1Done)
		case event.Text == "Nieve is the most highly skilled warrior we have here, get her assistance and defend the Stronghold.":
			q.advance(p, mm2StageKingTold2)
		}
	}
	if mm2NieveIDs[event.NPCID] &&
		event.Text == "You should pick up your pet first. It would only get in the way." {
		event.Skip = true
	}
}

func (q *monkeyMadnessII) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	// Post-quest Zooknock reclaim conditions carry the
	// character page in Pages; map to TranscriptPageRef
	// shape via the page names.
	if event.NpcID == 7171 && q.stageOf(p) >= mm2StageComplete {
		for _, reclaim := range mm2Reclaims {
			if reclaim.condition == event.StepID {
				for _, page := range event.Pages {
					if page.Page == mm2ZooknockPage {
						return p81Answer(mm2HasReclaim(p, reclaim.item))
					}
				}
			}
		}
	}
	if !mm2DialogueNPC(event.NpcID) {
		return nil
	}
	switch event.StepID {
	case "_w4LLz":
		return p81Answer(!q.canStart(p))
	case "-HdqgX":
		return p81Answer(q.canStart(p))
	case "s0JCbh":
		return p81Answer(!p81Has(p, mm2TranslationBookItem, 1))
	case "imakIO":
		return p81Answer(p81Has(p, mm2TranslationBookItem, 1))
	case "jyTCc-":
		return p81Answer(!mm2EquippedKruk(p))
	case "rftZUo":
		return p81Answer(mm2EquippedKruk(p))
	case "JqE_qU":
		return p81Answer(false)
	case "E5gZen":
		return p81Answer(true)
	case "VEjijh":
		return p81Answer(q.stageOf(p) < mm2StageNieveRecruited)
	}
	return nil
}

// ---- objects ----

func (q *monkeyMadnessII) hasMysteriousNote(p *game.Player) bool {
	for _, id := range []int{mm2NoteItem, mm2NoteLemonItem, mm2NoteHeatedItem,
		mm2ScrawledNoteItem, mm2TranslatedNoteItem} {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (q *monkeyMadnessII) checkUpstairs(p *game.Player) {
	if q.stageOf(p) >= mm2StageUpstairs {
		return
	}
	if p81Has(p, mm2SpyBookItem, 1) && p81Has(p, mm2BrushItem, 1) &&
		q.hasMysteriousNote(p) {
		q.advance(p, mm2StageUpstairs)
	}
}

func (q *monkeyMadnessII) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	objectID, option := event.ObjectID, p81OptionOf(event)
	claim := func() { event.Handled = true }
	switch {
	case (objectID == mm2TreeInvestigateObj || objectID == mm2BranchDownMultiObj) &&
		option == "investigate":
		claim()
		switch {
		case stage == 0:
			p.SendMessage("You should speak to King Narnode first.")
		case stage >= mm2StageHandkerchief:
			p.SendMessage("You've already searched up here.")
		default:
			p81Give(p, mm2HandkerchiefItem, 1)
			q.play(p, mm2NarnodeNPC, "chapter-i-investigating-the-tree-in-glough-s-home")
			q.advance(p, mm2StageHandkerchief)
		}
	case (objectID == mm2TreeUpObj || objectID == mm2BranchUpMultiObj) && option == "climb-up":
		claim()
		p81Move(p, game.Location{X: 2486, Y: 3465, Z: 3})
	case objectID == mm2TreeDownObj && option == "climb-down":
		claim()
		p81Move(p, game.Location{X: 2485, Y: 3465, Z: 2})
	case objectID == mm2TreeInvestigateObj && option == "climb-down":
		claim()
		p81Move(p, game.Location{X: 2485, Y: 3464, Z: 1})
	case objectID == mm2BranchDownMultiObj && option == "climb-down":
		claim()
		p81Move(p, game.Location{X: 2484, Y: 3463, Z: 1})
	case mm2TracksIDs[objectID] && option == "investigate":
		claim()
		p.SendMessage("Kruk's tracks lead west towards a patch of jungle grass.")
	case objectID == mm2StatueObj && option == "investigate":
		claim()
		if stage < mm2StageAnita {
			p.SendMessage("The statue seems to be fixed to the floor.")
		} else {
			p.SendMessage("You turn the gnome statue; something clicks nearby.")
		}
	case mm2CupboardIDs[objectID] && (option == "open" || option == "search"):
		claim()
		if stage < mm2StageAnita {
			p.SendMessage("The cupboard is locked.")
			return
		}
		p81Grant(p, mm2SpyBookItem)
		p.SendMessage("You search the cupboard and find a book of spyology.")
		q.checkUpstairs(p)
	case objectID == mm2GnomeCratesObj && option == "search":
		claim()
		if stage < mm2StageAnita {
			return
		}
		if !p81Has(p, mm2BrushItem, 1) && !p81Has(p, mm2JuiceBrushItem, 1) {
			p81Give(p, mm2BrushItem, 1)
		}
		p.SendMessage("You search the crates and find a brush.")
		q.checkUpstairs(p)
	case mm2FireIDs[objectID] && option == "investigate":
		claim()
		if stage < mm2StageAnita {
			return
		}
		if !q.hasMysteriousNote(p) {
			p81Give(p, mm2NoteItem, 1)
		}
		q.play(p, mm2NarnodeNPC, "chapter-i-searching-fire-remains")
		q.checkUpstairs(p)
	case objectID == mm2CandlesObj && option == "investigate":
		claim()
		if p81Has(p, mm2NoteLemonItem, 1) {
			q.heatLemonNote(p)
		} else {
			p.SendMessage("A candle burns on the table.")
		}
	case (objectID == mm2JungleGrassObj || objectID == mm2JungleGrassMultiObj) &&
		option == "investigate":
		claim()
		q.handleJungleGrass(p)
	case mm2LabPassage[objectID] && option == "enter":
		claim()
		if event.Location.Y > 9000 {
			q.enterLab(p)
		} else {
			p81Move(p, game.Location{X: 2910, Y: 9096, Z: 0})
			p.SendMessage("You head back into the Ape Atoll dungeon.")
		}
	case (objectID == mm2LabCrateAObj || objectID == mm2LabCrateBObj ||
		objectID == mm2LabCrateCObj) && option == "search":
		claim()
		p81Grant(p, mm2ChiselItem)
		p81Grant(p, mm2HammerItem)
		p.SendMessage("You search the crate and find a chisel and a hammer.")
	case objectID == mm2DeviceObj && option == "tamper":
		claim()
		switch {
		case stage < mm2StageLabGorillas || stage >= mm2StageMutagenTaken:
			p.SendMessage("The device is humming quietly.")
		case p81Flag(p, mm2LabRideAttr):
			p.SendMessage("You need to dismount the gorilla before approaching the device.")
		default:
			p81Move(p, mm2LabDeviceStand)
			q.play(p, mm2GloughLabNPC, "chapter-iii-at-glough-s-secret-lab-tampering-the-device")
		}
	case mm2Incubator[objectID] && option == "investigate":
		claim()
		if stage < mm2StageMutagenTaken {
			p.SendMessage("The incubation chamber is filled with a strange mutagen.")
		} else {
			q.play(p, mm2ZooknockTunnelNPC,
				"chapter-iii-at-glough-s-secret-lab-inspecting-the-incubators")
		}
	case objectID == mm2SatchelCrateObj && option == "search":
		claim()
		if stage < mm2StagePlatform || stage >= mm2StageShipsSabotaged {
			return
		}
		missing := mm2SatchelsPerRun - p.Inventory().GetAmount(mm2SatchelItem) -
			p.Inventory().GetAmount(mm2FilledSatchelItem)
		if missing > 0 {
			p81Give(p, mm2SatchelItem, missing)
		}
		p.SendMessage("You take satchels from the crate.")
	case objectID == mm2ExplosiveBarrelObj && option == "search":
		claim()
		if stage < mm2StagePlatform || stage >= mm2StageShipsSabotaged {
			return
		}
		empty := p.Inventory().GetAmount(mm2SatchelItem)
		if empty < 1 {
			p.SendMessage("You need an empty satchel before filling it with explosives.")
			return
		}
		p81Delete(p, mm2SatchelItem, empty)
		p81Give(p, mm2FilledSatchelItem, empty)
		p.SendMessage("You fill your empty satchels with explosives.")
	case mm2SabotageIndex(objectID) >= 0 && option == "investigate":
		claim()
		q.plantCharge(p, objectID)
	case objectID == mm2CrashCavernObj && option == "enter":
		claim()
		q.enterCrashSite(p)
	case objectID == mm2KrukEntranceObj && option == "enter" &&
		stage == mm2StageArcherAsked &&
		(event.Location == game.Location{X: 2531, Y: 9227, Z: 1} ||
			event.Location == game.Location{X: 2548, Y: 9225, Z: 1}):
		claim()
		p81Move(p, mm2LairLanding)
		q.spawnKruk(p)
		q.play(p, mm2KrukNPC, "chapter-ii-confronting-kruk")
	case objectID == mm2LabHoldingAreaObj && option == "use":
		if stage < mm2StageLabGorillas || stage >= mm2StageMutagenTaken ||
			event.Location != (game.Location{X: 2213, Y: 5464, Z: 0}) ||
			!p81Flag(p, mm2LabRideAttr) {
			return
		}
		claim()
		p.SetAttribute(mm2LabRideAttr, false)
		p.SendMessage("You dismount the stunted gorilla.")
	case objectID == mm2KrukRemainsObj && option == "take-remains":
		claim()
		switch {
		case stage != mm2StageKrukKilled:
			p.SendMessage("There is nothing to take.")
		case p81Has(p, mm2KruksPawItem, 1) || p83InBank(p, mm2KruksPawItem):
			p.SendMessage("You have already taken Kruk's remains.")
		case !mm2TryAdd(p, mm2KruksPawItem):
			p.SendMessage("You need a free inventory slot to take Kruk's remains.")
		default:
			p.SendMessage("You take Kruk's remains.")
		}
	}
}

func mm2SabotageIndex(objectID int) int {
	for i, id := range mm2SabotageIDs {
		if id == objectID {
			return i
		}
	}
	return -1
}

func (q *monkeyMadnessII) handleJungleGrass(p *game.Player) {
	stage := q.stageOf(p)
	switch {
	case stage == mm2StageArcherAsked || stage == mm2StageGarkorLab:
		if stage == mm2StageGarkorLab && !mm2EquippedKruk(p) {
			p.SendMessage("You need to wear the Kruk monkey greegree to enter the dungeon.")
			return
		}
		q.api.SendMultiChatboxPrompt(p, "Enter the hidden trapdoor?",
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
				p81Move(p, mm2DungeonEntry)
				p.SendMessage("You enter the Ape Atoll dungeon.")
				if stage == mm2StageArcherAsked {
					q.api.EmitCustomEvent("greegree:wrench-off",
						&greegrees.WrenchEvent{Player: p})
				}
			}),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) {
				if sender := p81SenderOf(p); sender != nil {
					sender.SendInterfaceRemoval()
				}
			}))
	case stage == mm2StageKrukKilled:
		p.SendMessage("Kruk's lair lies below. Take his paw to Zooknock in the Ape Atoll dungeon.")
	case stage >= mm2StageGloughDefeated && stage < mm2StageComplete:
		p.SendMessage("You drop back into Kruk's lair.")
		p81Move(p, mm2LairLanding)
	default:
		p.SendMessage("Just some jungle grass.")
	}
}

func (q *monkeyMadnessII) enterLab(p *game.Player) {
	stage := q.stageOf(p)
	switch {
	case stage == mm2StageGarkorLab:
		p81Move(p, mm2LabEntry)
		p.SendMessage("You enter the laboratory. A stunted gorilla waits nearby.")
	case stage >= mm2StageLabArrived && stage < mm2StageGarkorAfterLab:
		p81Move(p, mm2LabEntry)
		if stage == mm2StageLabArrived {
			q.spawnGorillas(p, true)
		}
	default:
		p.SendMessage("You see a long passage ahead.")
	}
}

func (q *monkeyMadnessII) plantCharge(p *game.Player, objectID int) {
	stage := q.stageOf(p)
	if stage < mm2StagePlatform || stage >= mm2StageShipsSabotaged {
		p.SendMessage("Sabotaging this would be pointless.")
		return
	}
	if !p81Has(p, mm2FilledSatchelItem, 1) {
		q.play(p, mm2BoatGuardNPC, "chapter-iii-investigating-pillar")
		return
	}
	bit := 1 << mm2SabotageIndex(objectID)
	mask := p81Attr(p, mm2PlantedAttr)
	if mask&bit != 0 {
		p.SendMessage("A charge is already planted here.")
		return
	}
	mask |= bit
	p.SetAttribute(mm2PlantedAttr, mask)
	p81Delete(p, mm2FilledSatchelItem, 1)
	planted := 0
	for i := range mm2SabotageIDs {
		if mask&(1<<i) != 0 {
			planted++
		}
	}
	p.SendMessage("You plant a satchel of explosives.")
	if planted >= len(mm2SabotageIDs) {
		q.play(p, mm2BoatGuardNPC, "chapter-iii-after-planting-the-last-explosive")
		q.advance(p, mm2StageShipsSabotaged)
	}
}

func (q *monkeyMadnessII) enterCrashSite(p *game.Player) {
	stage := q.stageOf(p)
	switch {
	case stage < mm2StageGarkorBreach:
		p.SendMessage("You see a dark cavern ahead.")
	case stage == mm2StageCrashGorillas:
		q.spawnGlough(p)
	case stage >= mm2StageCrashEntered:
		p81Move(p, mm2CrashLanding)
	default:
		p81Move(p, mm2CrashLanding)
		q.play(p, mm2GloughCavernNPC, "chapter-v-confronting-glough")
		q.advance(p, mm2StageCrashEntered)
	}
}

func (q *monkeyMadnessII) handleCrashZone(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil ||
		q.stageOf(event.Player) != mm2StageGarkorBreach {
		return
	}
	q.play(event.Player, mm2GloughCavernNPC, "chapter-v-confronting-glough")
	q.advance(event.Player, mm2StageCrashEntered)
}

func (q *monkeyMadnessII) handleCavernArrival(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || attrInt(request["objectId"]) != mm2CrashCavernObj ||
		q.stageOf(p) != mm2StageCrashGorillas {
		return
	}
	loc, _ := request["location"].(game.Location)
	if loc != (game.Location{X: 2026, Y: 5612, Z: 0}) ||
		p.Location() != (game.Location{X: 2128, Y: 5647, Z: 0}) ||
		p.PrivateArea() != nil {
		return
	}
	q.spawnGlough(p)
}

// ---- items ----

func (q *monkeyMadnessII) heatLemonNote(p *game.Player) {
	p81Delete(p, mm2NoteLemonItem, 1)
	p81Give(p, mm2NoteHeatedItem, 1)
	p.SendMessage("You hold the note over the candle; hidden writing starts to brown.")
}

func (q *monkeyMadnessII) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case pair[mm2PestleItem] && pair[mm2LemonItem]:
		event.Handled = true
		if !p81Has(p, mm2LemonItem, 1) {
			return
		}
		if !p81Has(p, mm2NoteItem, 1) {
			p.SendMessage("You need the mysterious note to apply the lemon to.")
			return
		}
		p81Delete(p, mm2LemonItem, 1)
		p81Delete(p, mm2NoteItem, 1)
		p81Give(p, mm2NoteLemonItem, 1)
		p.SendMessage("You mash the lemon and smear the juice onto the note.")
	case pair[mm2PestleItem] && pair[mm2GrapesItem]:
		event.Handled = true
		if !p81Has(p, mm2GrapesItem, 1) {
			return
		}
		p81Delete(p, mm2GrapesItem, 1)
		if p81Has(p, mm2BrushItem, 1) {
			p81Delete(p, mm2BrushItem, 1)
			p81Give(p, mm2JuiceBrushItem, 1)
			p.SendMessage("You coat the brush in grape juice.")
		} else {
			p.SendMessage("You squeeze the grapes, but you have no brush to coat.")
		}
	case pair[mm2JuiceBrushItem] && pair[mm2NoteHeatedItem]:
		event.Handled = true
		p81Delete(p, mm2NoteHeatedItem, 1)
		p81Give(p, mm2ScrawledNoteItem, 1)
		p.SendMessage("You brush the note; letters appear in ancient gnomish.")
		q.advance(p, mm2StageDecrypted)
	case pair[mm2TranslationBookItem] && pair[mm2ScrawledNoteItem]:
		event.Handled = true
		if q.stageOf(p) < mm2StageBookShown {
			p.SendMessage("You should show the note to King Narnode first.")
			return
		}
		q.play(p, mm2NarnodeNPC, "chapter-i-translating-the-note")
	}
}

func (q *monkeyMadnessII) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ObjectID != mm2CandlesObj {
		return
	}
	switch event.ItemID {
	case mm2NoteLemonItem:
		event.Handled = true
		if p81Has(event.Player, mm2NoteLemonItem, 1) {
			q.heatLemonNote(event.Player)
		}
	case mm2NoteItem:
		event.Handled = true
		event.Player.SendMessage("Nothing interesting happens.")
	}
}

func (q *monkeyMadnessII) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch {
	case event.ItemID == mm2BananaItem && event.NpcID == mm2KrukCombatNPC:
		event.Handled = true
		q.play(event.Player, event.NpcID, "chapter-ii-confronting-kruk-using-a-banana-on-kruk")
	case event.NpcID == mm2KrukNPC &&
		(event.ItemID == mm2KruksPawItem || event.ItemID == mm2TalismanItem):
		event.Handled = true
		event.Player.SendMessage("You should take that to Zooknock.")
	}
}

func (q *monkeyMadnessII) gameval(kind, name string) int {
	if q.rt.gamevals == nil {
		return 0
	}
	id, _ := q.rt.gamevals(kind, name)
	return id
}

// seedPodTeleport lands the player at the Grand Tree with
// busy held until the pod folds away (captured ticks:
// land 4, unfold 5, release 8).
func (q *monkeyMadnessII) seedPodTeleport(p *game.Player) {
	pogSendVarbit(p, mm2VarbitBusy, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(469, 1, 0)
	}
	if seq := q.gameval("seq", "aluft_human_plant_teleport"); seq != 0 {
		p.PerformAnimation(seq, 5)
	}
	if spot := q.gameval("spotanim", "aluft_plant_pod"); spot != 0 {
		p.PerformGraphic(spot, 0, 5)
	}
	q.rt.p81Later(p, 4, func() {
		if !p.IsRegistered() {
			return
		}
		p81Move(p, mm2SeedPodLand)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(true)
			queue.Reset(true)
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(469, 1, 0)
		}
		q.rt.p81Later(p, 1, func() {
			if !p.IsRegistered() || p.IsDying() {
				pogSendVarbit(p, mm2VarbitBusy, 0)
				return
			}
			if seq := q.gameval("seq", "aluft_human_plant_teleport_revers"); seq != 0 {
				p.PerformAnimation(seq, 0)
			}
			if spot := q.gameval("spotanim", "aluft_plant_pod_revers"); spot != 0 {
				p.PerformGraphic(spot, 0, 0)
			}
		})
		q.rt.p81Later(p, 4, func() {
			if !p.IsRegistered() {
				return
			}
			if !p.IsDying() {
				p.PerformAnimation(game.ResetAnimationID, 0)
				if queue := p.MovementQueue(); queue != nil {
					queue.SetBlockMovement(false)
				}
				p.SendMessage("The Royal seed pod teleports you to the Grand Tree.")
			}
			pogSendVarbit(p, mm2VarbitBusy, 0)
		})
	})
}

func (q *monkeyMadnessII) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, option := event.Player, strings.ToLower(event.Option)
	if event.ItemID == mm2SeedPodItem && option == "commune" {
		event.Handled = true
		if !game.CheckTeleportReqs(p, mm2SeedPodLand, mm2SeedPodWildernessLimit, "") {
			return
		}
		game.ConfirmTeleport(p, mm2SeedPodLand, func(*game.Item) {
			q.seedPodTeleport(p)
		}, mm2SeedPodWildernessLimit, game.TeleportConfirmOptions{})
		return
	}
	if option != "read" {
		return
	}
	switch event.ItemID {
	case mm2NoteItem, mm2NoteLemonItem:
		event.Handled = true
		q.play(p, mm2NarnodeNPC, "chapter-i-reading-the-mysterious-note")
	case mm2ScrawledNoteItem:
		event.Handled = true
		seen := p81Flag(p, mm2ScrawledReadAttr)
		p.SetAttribute(mm2ScrawledReadAttr, true)
		variant := "chapter-i-reading-the-scrawled-note"
		if seen {
			variant += "-reading-the-scrawled-note-again"
		}
		q.play(p, mm2NarnodeNPC, variant)
	case mm2TranslatedNoteItem:
		event.Handled = true
		q.play(p, mm2NarnodeNPC, "chapter-i-reading-the-translated-note")
	}
}

func (q *monkeyMadnessII) describeTeleports(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	request["list"] = append(list, map[string]any{
		"path":     []string{"Items", "Royal seed pod"},
		"key":      "grand-tree",
		"name":     "Grand Tree",
		"location": mm2GrandTreeKing,
	})
}

// ---- deaths ----

func (q *monkeyMadnessII) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p, npcID, stage := event.Killer, event.NpcID, q.stageOf(event.Killer)
	if event.NPC != nil {
		if owner := event.NPC.Owner(); owner != nil && owner != p {
			return
		}
	}
	switch {
	case npcID == mm2KrukCombatNPC:
		if stage != mm2StageArcherAsked {
			return
		}
		if !p81Has(p, mm2KruksPawItem, 1) {
			p81GiveOrDrop(p, mm2KruksPawItem)
		}
		p.SendMessage("Kruk collapses; you take his paw.")
		q.advance(p, mm2StageKrukKilled)
	case npcID == mm2KobCombatNPC:
		if stage != mm2StageKobChallenge {
			return
		}
		q.advance(p, mm2StageKobDefeated)
		q.play(p, mm2KobNPC, "chapter-iii-defeating-kob")
	case npcID == mm2KeefCombatNPC:
		if stage != mm2StageKeefChallenge {
			return
		}
		q.advance(p, mm2StageKeefDefeated)
		q.play(p, mm2KeefNPC, "chapter-iii-defeating-keef")
	case npcID == mm2LabGorillaNPC:
		if stage != mm2StageLabArrived {
			return
		}
		kills := p81Attr(p, mm2LabKillsAttr) + 1
		p.SetAttribute(mm2LabKillsAttr, kills)
		if kills >= len(mm2LabGorillaAt) {
			q.advance(p, mm2StageLabGorillas)
			q.play(p, mm2GloughLabNPC,
				"chapter-iii-at-glough-s-secret-lab-after-defeating-all-the-tortured-gorillas")
		}
	case npcID == mm2StrongholdGorillaNPC:
		if stage != mm2StageNieveRecruited {
			return
		}
		kills := p81Attr(p, mm2StrongholdKillsAttr) + 1
		p.SetAttribute(mm2StrongholdKillsAttr, kills)
		if kills >= len(mm2StrongholdAt) {
			q.advance(p, mm2StageStrongholdGorillas)
		}
	case mm2CrashTort[npcID] && stage == mm2StageCrashEntered && mm2InCrashSite(p):
		p.SetAttribute(mm2CrashTorturedAttr, p81Attr(p, mm2CrashTorturedAttr)+1)
		q.checkCrashSite(p)
	case mm2CrashDemon[npcID] && stage == mm2StageCrashEntered && mm2InCrashSite(p):
		p.SetAttribute(mm2CrashDemonicAttr, p81Attr(p, mm2CrashDemonicAttr)+1)
		q.checkCrashSite(p)
	case npcID == mm2GloughDemonNPC:
		// Death credit only for the tracked owner spawn
		// (or an untracked static copy at the fight stage).
		if tracked := q.state(p).glough; tracked != nil && event.NPC != nil &&
			tracked != event.NPC {
			return
		}
		if stage != mm2StageCrashGorillas {
			return
		}
		q.state(p).glough = nil
		q.advance(p, mm2StageGloughDefeated)
		q.play(p, mm2GloughCavernNPC, "chapter-v-after-defeating-glough")
	}
}

func (q *monkeyMadnessII) checkCrashSite(p *game.Player) {
	if p81Attr(p, mm2CrashTorturedAttr) < 2 || p81Attr(p, mm2CrashDemonicAttr) < 2 {
		return
	}
	q.advance(p, mm2StageCrashGorillas)
	q.play(p, mm2GloughCavernNPC, "chapter-v-after-defeating-all-the-gorillas")
}

// ---- journal / registration ----

func (q *monkeyMadnessII) buildJournal(_ *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= mm2StageComplete:
		return []string{
			"<str>King Narnode asked me to track down Glough after he escaped the Stronghold.</str>",
			"<str>I decoded his note, followed him to Ape Atoll and foiled the monkeys' plans.</str>",
			"<str>Nieve and I defeated the mutated Glough above the Crash Site Caverns.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= mm2StageZooknockSaved:
		return []string{"<str>Glough is defeated and his mutagen is corrupted.</str>", "",
			"I should report back to <col=800000>King Narnode</col> in the Grand Tree."}
	case stage >= mm2StageCrashGorillas:
		return []string{"Nieve was killed when Glough consumed the mutagen.", "",
			"I must defeat <col=800000>Glough</col> in the caverns."}
	case stage >= mm2StageCrashEntered:
		return []string{"I found the crash site cave. Gorillas swarm inside.", "",
			"I should clear a path to <col=800000>Glough</col>."}
	case stage >= mm2StageGarkorBreach:
		return []string{"<str>Glough's airship crashed north of the Stronghold.</str>", "",
			"I should enter the cavern to the north-east and find <col=800000>Glough</col>."}
	case stage >= mm2StageNieveRecruited:
		return []string{"Glough's airship is attacking the Stronghold!", "",
			"I must defeat the <col=800000>tortured gorillas</col> with Nieve."}
	case stage >= mm2StageKingTold2:
		return []string{"<str>Garkor warned that Glough's airship is heading for the Stronghold.</str>", "",
			"I should warn <col=800000>King Narnode</col> and recruit <col=800000>Nieve</col>."}
	case stage >= mm2StageCh3Done:
		return []string{"<str>Awowogei called off the attack and stripped Kruk of his rank.</str>", "",
			"I should get back to the <col=800000>Stronghold</col> and warn the king."}
	case stage >= mm2StageAwowogeiTold:
		return []string{
			"<str>I convinced the trolls and ogres to stay out of the alliance.</str>",
			"<str>I destroyed the airships and corrupted Glough's mutagen.</str>", "",
			"I should tell <col=800000>Garkor</col> the attack is called off... as Kruk."}
	case stage >= mm2StageMutagenCorrupted:
		return []string{"<str>I corrupted the mutagen in Glough's laboratory.</str>", "",
			"I should report back to <col=800000>Garkor</col>."}
	case stage >= mm2StageLabArrived:
		return []string{"<str>I entered Glough's secret laboratory beneath Kruk's dungeon.</str>", "",
			"Glough wants the <col=800000>tortured gorillas</col> caged; I must subdue them."}
	case stage >= mm2StageGarkorLab:
		return []string{"<str>I sabotaged the airship fleet.</str>", "",
			"Garkor says the secret weapon is in a cavern below <col=800000>Kruk's dungeon</col>."}
	case stage >= mm2StageShipsSabotaged:
		return []string{"<str>I planted charges on the airship platform but I am not sure it worked.</str>", "",
			"I should report back to <col=800000>Garkor</col>."}
	case stage >= mm2StagePlatform:
		return []string{"<str>I reached the airship construction platform.</str>", "",
			"I need six <col=800000>satchels</col>, the explosive barrel and the six weak points."}
	case stage >= mm2StageSmithTalked:
		return []string{"<str>Assistant Le Smith is on Ape Atoll's rooftops.</str>", "",
			"I found him and learned of the airship fleet."}
	case stage >= mm2StageSmithHunt:
		return []string{"<str>Kob and Keef agreed not to side with the monkeys.</str>", "",
			"I should find <col=800000>Assistant Le Smith</col> on Ape Atoll's rooftops."}
	case stage >= mm2StageKeefDefeated:
		return []string{"<str>Kob called off the trolls.</str>", "<str>Keef called off the ogres.</str>", "",
			"I should report back to <col=800000>Garkor</col>."}
	case stage >= mm2StageKobDefeated:
		return []string{"<str>Kob called off the trolls after I bested him.</str>", "",
			"The head of the Gu'Tanoth guard, <col=800000>Keef</col>, must be next."}
	case stage >= mm2StageCh2Done:
		return []string{
			"<str>I found Kruk's lair and Zooknock made me his greegree.</str>",
			"<str>As Kruk I learned of a three-way assault on the mainland.</str>", "",
			"I must convince the <col=800000>trolls</col> and <col=800000>ogres</col> not to ally with the monkeys."}
	case stage >= mm2StageAwowogeiAsKruk:
		return []string{"<str>Disguised as Kruk, I learned the monkeys' battle plans.</str>", "",
			"I should report to <col=800000>Garkor</col>."}
	case stage >= mm2StageGreegree:
		return []string{"<str>Zooknock turned Kruk's remains into a Kruk monkey greegree.</str>", "",
			"Disguised as <col=800000>Kruk</col>, I should report to <col=800000>Awowogei</col>."}
	case stage >= mm2StageKrukKilled:
		return []string{"<str>I defeated Kruk and took his paw.</str>", "",
			"I must take the paw and a <col=800000>monkey talisman</col> to <col=800000>Zooknock</col>."}
	case stage >= mm2StageArcherAsked:
		return []string{"<str>The monkey archer says Kruk has been slipping away down the western ramp.</str>", "",
			"I should follow the tracks to the <col=800000>trapdoor</col> in the jungle grass."}
	case stage >= mm2StageGarkorKruk:
		return []string{"<str>Awowogei will only talk to Kruk.</str>", "",
			"Garkor wants me to kill <col=800000>Kruk</col> and make a greegree from his remains."}
	case stage >= mm2StageAwowogeiAsked:
		return []string{"<str>Awowogei dismissed me; I need to speak to Kruk first.</str>", "",
			"I should report to <col=800000>Garkor</col>."}
	case stage >= mm2StageGarkorBriefed:
		return []string{"<str>Garkor sent me to find out what Awowogei is planning.</str>", "",
			"I should speak to <col=800000>King Awowogei</col>."}
	case stage >= mm2StageCh1Done:
		return []string{"<str>I decoded Glough's note and tracked Le Smith's route to Ape Atoll.</str>", "",
			"I should report to <col=800000>Sergeant Garkor</col> on Ape Atoll."}
	case stage >= mm2StageAugusteAsked:
		return []string{"<str>Auguste told me Le Smith flew the balloon to Ape Atoll.</str>", "",
			"I should report to <col=800000>King Narnode</col> in the Grand Tree."}
	case stage >= mm2StageLoriAsked:
		return []string{"<str>Assistant Lori said to speak to Auguste on Entrana.</str>", "",
			"I should find <col=800000>Auguste</col> and ask about Assistant Le Smith."}
	case stage >= mm2StageKingTold:
		return []string{"<str>Anita translated the note: Le Smith helped Glough escape.</str>", "",
			"King Narnode said <col=800000>Assistant Lori</col> may know more."}
	case stage >= mm2StageTranslated:
		return []string{
			"<str>The translation book was missing too many phrases.</str>",
			"<str>Anita translated the notes for me.</str>", "",
			"I should show <col=800000>King Narnode</col> the translated note."}
	case stage >= mm2StageNoteAttempted:
		return []string{"<str>The translation book is missing phrases from the note.</str>", "",
			"I should ask <col=800000>Anita</col>, the book's author, to help."}
	case stage >= mm2StageBookShown:
		return []string{
			"<str>I found a mysterious note in Glough's home.</str>",
			"<str>King Narnode gave me his translation book.</str>", "",
			"I should use the book on the <col=800000>note</col>."}
	case stage >= mm2StageDecrypted:
		return []string{"<str>I decoded the note with lemon juice and a brush.</str>", "",
			"I should show the <col=800000>scrawled note</col> to King Narnode."}
	case stage >= mm2StageUpstairs:
		return []string{"<str>I searched the hidden floor of Glough's home.</str>", "",
			"I should decode the <col=800000>mysterious note</col> (lemon, candles, grapes, brush)."}
	case stage >= mm2StageAnita:
		return []string{"<str>Anita heard whispering on an upper floor of Glough's home.</str>", "",
			"I should search the tree and the floor above."}
	case stage >= mm2StageHandkerchief:
		return []string{"<str>I found an embroidered handkerchief in Glough's tree.</str>", "",
			"I should ask <col=800000>Anita</col> about it."}
	case stage >= mm2StageStarted:
		return []string{"<str>King Narnode asked me to find Glough, who has escaped.</str>", "",
			"I should search <col=800000>Glough's home</col> south-east of the Grand Tree."}
	}
	return []string{
		"I can start this quest by talking to <col=800000>King Narnode Shareen</col>",
		"in the <col=800000>Grand Tree</col>.", "",
		"I need to have completed Monkey Madness I, Enlightened Journey,",
		"The Eyes of Glouphrie, Troll Stronghold and Watchtower.",
	}
}

func registerMonkeyMadnessII(rt *runtime, api *plugins.Api) *monkeyMadnessII {
	q := &monkeyMadnessII{rt: rt, api: api, states: map[*game.Player]*mm2State{}}
	for _, attr := range []string{
		mm2PlantedAttr, mm2LabKillsAttr, mm2StrongholdKillsAttr,
		mm2CrashTorturedAttr, mm2CrashDemonicAttr, mm2LabRideAttr,
		mm2ScrawledReadAttr,
	} {
		api.PersistAttribute(attr)
	}
	rewards := []XPReward{
		{SkillID: game.SkillSlayer, Amount: 80000, Label: "Slayer"},
		{SkillID: game.SkillAgility, Amount: 60000, Label: "Agility"},
		{SkillID: game.SkillThieving, Amount: 50000, Label: "Thieving"},
		{SkillID: game.SkillHunter, Amount: 50000, Label: "Hunter"},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "monkey_madness_ii", Name: mm2Page,
		VarpID: mm2Varp, HasVarp: true,
		VarbitID: mm2VarbitProgress, HasVarbit: true,
		StartedValue:    intPtr(mm2StageStarted),
		CompletionValue: intPtr(mm2StageComplete),
		QuestPoints:     4,
		XPRewards:       rewards,
		ScrollItemID:    intPtr(mm2SeedPodItem),
		RewardItemLabel: "Royal seed pod",
		OtherRewards: []string{
			"Duke's combat training (2 x 50,000 XP) on Ape Atoll",
			"Access to the Crash Site Cavern and demonic gorillas",
			"A gnome glider route to Ape Atoll",
		},
		BuildJournal: q.buildJournal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if opts.experience() {
				for _, reward := range rewards {
					p.Skills().AddExperiences(reward.SkillID, reward.Amount)
				}
			}
			if p81FreeSlots(p) > 0 {
				p81Give(p, mm2SeedPodItem, 1)
			} else {
				p81Drop(p, mm2SeedPodItem, 1, p.Location())
				p.SendMessage("You couldn't hold your reward, so it was left on the ground.")
			}
		},
	})
	api.OnCustomEvent("monkey-madness-ii:zooknock-ownership", q.answerZooknockOwnership)
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to":  q.handleNpcInteraction,
		"Climb-on": q.handleNpcInteraction,
	})
	api.OnObjectInteraction(q.handleObject)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemAction(q.handleItemAction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnZoneEnter(&plugins.Zone{
		MinX: 2050, MaxX: 2167, MinY: 5640, MaxY: 5695, Levels: []int{0},
	}, q.handleCrashZone)
	api.OnCustomEvent("adminpanel:teleport-destinations", q.describeTeleports)
	api.OnCustomEvent("loc-teleports:arrived", q.handleCavernArrival)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("quest:completed", func(payload any) {
		if event, ok := payload.(*game.QuestCompletedEvent); ok &&
			event.Player != nil && event.Key == "monkey_madness_ii" {
			q.releaseAwowogei(event.Player)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		q.syncSideVarps(event.Player)
		q.ensureAwowogei(event.Player)
		q.ensureKrukRemains(event.Player)
	})
	return q
}
