package quests

import (
	"math/rand/v2"
	"strings"
	"sync"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Defender of Varrock (members), ported from
// DefenderOfVarrock.Quest.js (1,747 lines).
//
// Elias White's organised zombies: track the trail north of
// the Jolly Boar Inn to the grubby key, descend into
// Zemouregal's base, bottle red mist from the armoured
// zombies to open the gates, watch Arrav, report to Rovin,
// imbue barronite at Ramarno's forge and dream, then hunt
// the Shield of Arrav's true descendant through Reldo's
// census before the zombie army attacks. Words come from the
// "Defender of Varrock" transcript page.
//
// Stages (varbit 9655, varp 4093): 2 accepted, 4 Elias
// follows, 6/8/10 tracking, 12 trapdoor unlocked, 14 entered
// base, 16 first balcony, 18 bottles, 20 first gate, 22
// Arrav, 24 second bottles, 26 second balcony, 28 palace, 30
// Rovin briefed, 32 Ramarno, 34 imbued on forge, 36 dream
// ended, 38 invasion vision, 40 shield handed over, 42 Reldo
// scrolls, 44 list of elders, 46 census, 48 descendant
// found, 50 shield responds, 52 army defeated, 54 Elias
// departs, 56 complete.
//
// Rewards: 2 Quest points, 15,000 Smithing + 15,000 Hunter
// XP, Zemouregal's Base access, 5 Kudos and an antique lamp
// from Historian Minas.
//
// Gaps (upstream's, carried): Elias does not physically
// follow (varbit 9658 carries the state and the following
// conversation plays from his Jolly Boar spawn); the final
// invasion is chatbox plus camera cuts, no instance; the
// Curse of Arrav may own the trapdoor click, so the base
// zone hook validates trail/key and transitions; post-quest
// Elias is Curse of Arrav's. If the object manager is not
// installed the scrolls/forge/mist objects cannot spawn and
// those legs fail closed.

const (
	dovPage = "Defender of Varrock"

	dovVarp         = 4093
	dovVarbitStage  = 9655
	dovVarbitElias  = 9658
	dovVarbitCensus = 9667
	dovVarbitRead   = 9668

	dovStageAccepted   = 2
	dovStageFollowing  = 4
	dovStageTrack1     = 6
	dovStageTrack2     = 8
	dovStageTrackMax   = 10
	dovStageTrapdoor   = 12
	dovStageBase       = 14
	dovStageBalcony1   = 16
	dovStageBottles    = 18
	dovStageGate1      = 20
	dovStageArrav      = 22
	dovStageArravDone  = 24
	dovStageBalcony2   = 26
	dovStagePalace     = 28
	dovStageRovin      = 30
	dovStageRamarno    = 32
	dovStageForge      = 34
	dovStageDream      = 36
	dovStageVision     = 38
	dovStageShield     = 40
	dovStageScrolls    = 42
	dovStageList       = 44
	dovStageCensus     = 46
	dovStageDescendant = 48
	dovStageResponds   = 50
	dovStageArmy       = 52
	dovStageDeparts    = 54
	dovStageComplete   = 56

	dovAttrBits       = "quest.defender_of_varrock.bits"
	dovAttrKey        = "quest.defender_of_varrock.key"
	dovAttrDescendant = "quest.defender_of_varrock.descendant"
	dovAttrSchema     = "defender-of-varrock:schema"
	dovAttrCensusPage = "quest.defender_of_varrock.census-page"
	dovSchemaVersion  = 3

	dovBitEntered  = 1 << 0
	dovBitGate1    = 1 << 1
	dovBitGate2    = 1 << 2
	dovBitBalcony1 = 1 << 3
	dovBitBalcony2 = 1 << 4
	dovBitBottles1 = 1 << 5
	dovBitTrapdoor = 1 << 7

	// NPCs.
	dovEliasNPC      = 12610
	dovEliasChatNPC  = 12611
	dovRovinNPC      = 5085
	dovReldoNPC      = 4242
	dovReldo3NPC     = 12626
	dovRamarnoNPC    = 10684
	dovRamarnoEntNPC = 10685
	dovDimintheisNPC = 4984
	dovDimCutNPC     = 12629
	dovArravNPC      = 12612
	dovZemouregalNPC = 12614

	// Items.
	dovKeyItem      = 28803
	dovBottleItem   = 28804
	dovMistItem     = 28805
	dovImbuedItem   = 28806
	dovShieldItem   = 28807
	dovListItem     = 28808
	dovChaosCore    = 25700
	dovBarroniteDep = 25684

	// Objects.
	dovTrapdoorObj  = 50689
	dovGate1Obj     = 50149
	dovGate2Obj     = 50150
	dovBalcony1Obj  = 50154
	dovBalcony1bObj = 50155
	dovBalcony2Obj  = 50159
	dovBalcony2bObj = 50160
	dovLadderExit   = 50143
	dovCensusObj    = 50116
	dovScrollsObj   = 50118
	dovForgeMulti   = 41411
	dovForgeObj     = 41412
	dovMistObj      = 50690
	dovMistClient   = 50146

	dovCensusInterface = 245
	dovCensusPages     = 5
)

var (
	dovTrapdoorObjs = map[int]bool{50689: true, 50140: true, 50141: true, 50142: true}

	dovTrapdoorTile  = game.Location{X: 3343, Y: 3515, Z: 0}
	dovGate1West     = game.Location{X: 3535, Y: 4571, Z: 0}
	dovGate1East     = game.Location{X: 3539, Y: 4571, Z: 0}
	dovGate1Tile     = game.Location{X: 3536, Y: 4571, Z: 0}
	dovGate2West     = game.Location{X: 3535, Y: 4597, Z: 0}
	dovGate2East     = game.Location{X: 3544, Y: 4598, Z: 0}
	dovGate2Tile     = game.Location{X: 3540, Y: 4597, Z: 0}
	dovBaseEntry     = game.Location{X: 3560, Y: 4551, Z: 0}
	dovBaseExit      = game.Location{X: 3345, Y: 3514, Z: 0}
	dovJollyBoarTile = game.Location{X: 3283, Y: 3501, Z: 0}
	dovPalaceTile    = game.Location{X: 3208, Y: 3475, Z: 0}
	dovScrollsTile   = game.Location{X: 3216, Y: 3497, Z: 0}
	dovForgeTile     = game.Location{X: 2957, Y: 5811, Z: 0}
	dovInitialTile   = game.Location{X: 3280, Y: 3516, Z: 0}

	dovBaseZone = k132aZone{minX: 3490, maxX: 3620, minY: 4530, maxY: 4630, levels: []int{0}}

	dovBottleTiles = []game.Location{
		{X: 3534, Y: 4595, Z: 0}, {X: 3531, Y: 4600, Z: 0},
		{X: 3542, Y: 4569, Z: 0}, {X: 3540, Y: 4569, Z: 0},
		{X: 3537, Y: 4572, Z: 0}, {X: 3536, Y: 4600, Z: 0},
		{X: 3547, Y: 4568, Z: 0}, {X: 3544, Y: 4573, Z: 0},
	}

	dovPrereqQuests = []string{
		"temple_of_ikov", "below_ice_mountain", "family_crest",
		"garden_of_tranquillity", "what_lies_below",
		"romeo_and_juliet", "demon_slayer",
	}
	dovDescendants = []string{"aeonisig", "prysin", "horvik", "romeo", "haig"}
)

// Tracking clues: base multiloc ids in trail order, plus
// decoys, and the child/shadow ids that resolve to them.
const (
	dovClueInitial  = 50662
	dovClueSign     = 50663
	dovClueBoulder1 = 50664
	dovClueBoulder2 = 50665
	dovClueStump    = 50666
	dovClueBush1    = 50667
	dovClueBush2    = 50668
	dovCluePlant1   = 50669
	dovCluePlant2   = 50670
)

var (
	dovTrailOrder = []int{
		dovClueInitial, dovClueBoulder1, dovCluePlant1,
		dovCluePlant2, dovClueBush1, dovClueBush2,
	}
	dovTrailVarbits = []int{9659, 9660, 9661, 9662, 9663, 9664}
	dovClueChild    = map[int]int{
		50082: dovClueSign, 50083: dovClueSign,
		50084: dovClueBoulder1, 50085: dovClueBoulder1,
		50086: dovClueBoulder2, 50087: dovClueBoulder2,
		50088: dovClueStump, 50089: dovClueStump,
		50090: dovClueBush1, 50091: dovClueBush1,
		50092: dovClueBush2, 50093: dovClueBush2,
		50094: dovCluePlant1, 50095: dovCluePlant1,
		50096: dovCluePlant2, 50097: dovCluePlant2,
	}
	dovCandidateVarbits = map[string]int{
		"roald": 9669, "aeonisig": 9670, "prysin": 9671,
		"horvik": 9672, "romeo": 9673, "haig": 9676,
	}
	dovCandidateVariants = map[string]string{
		"aeonisig": "the-true-descendant-searching-for-the-descendant-talking-to-aeonisig-raispher",
		"prysin":   "the-true-descendant-searching-for-the-descendant-talking-to-enhtor-prysin",
		"horvik":   "the-true-descendant-searching-for-the-descendant-talking-to-horvik-ravitz",
		"romeo":    "the-true-descendant-searching-for-the-descendant-talking-to-romeo-gontamue",
		"haig":     "the-true-descendant-searching-for-the-descendant-talking-to-haig-halen",
		"roald":    "the-true-descendant-searching-for-the-descendant-talking-to-roald-remanis",
	}
)

// Variants.
const (
	dovVarStart        = "organised-zombies-talking-to-elias-white"
	dovVarStartedAgain = "organised-zombies-talking-to-elias-white-after-starting-the-quest-talking-to-elias-again"
	dovVarFollowing    = "organised-zombies-talking-to-elias-white-while-he-is-following-the-player"
	dovVarFollowingKey = "organised-zombies-talking-to-elias-white-while-he-is-following-the-player-after-finding-the-key"
	dovVarTrapdoor     = "organised-zombies-opening-the-trapdoor"
	dovVarBaseEnter    = "the-infamous-necromancer-upon-entering-zemouregal-s-base"
	dovVarBaseElias    = "the-infamous-necromancer-talking-to-elias-after-entering-the-dungeon"
	dovVarBalcony1     = "the-infamous-necromancer-looking-over-the-first-balcony"
	dovVarBalcony1Done = "the-infamous-necromancer-looking-over-the-balcony-after-finishing-the-cutscene"
	dovVarBalcony2     = "the-infamous-necromancer-looking-over-the-second-balcony"
	dovVarGate         = "the-infamous-necromancer-opening-the-first-gate"
	dovVarArrav        = "the-infamous-necromancer-upon-entering-the-first-gate"
	dovVarPalaceElias  = "the-sacred-forge-talking-to-elias-white"
	dovVarPalaceAgain  = "the-sacred-forge-talking-to-elias-white-or-captain-rovin-after-moving-upstairs-talking-to-elias-again"
	dovVarRovinAgain   = "the-sacred-forge-talking-to-elias-white-or-captain-rovin-after-moving-upstairs-talking-to-captain-rovin-again"
	dovVarRamarno      = "the-sacred-forge-talking-to-ramarno"
	dovVarRamarnoAgain = "the-sacred-forge-talking-to-ramarno-talking-to-ramarno-again"
	dovVarRamarnoImb   = "the-sacred-forge-talking-to-ramarno-after-getting-the-imbued-barronite"
	dovVarRamarnoDone  = "the-sacred-forge-talking-to-ramarno-after-the-cutscene"
	dovVarImbue        = "the-sacred-forge-imbuing-the-barronite"
	dovVarDream        = "the-sacred-forge-inside-the-dream-theatre"
	dovVarShield       = "the-true-descendant-returning-to-elias-or-rovin"
	dovVarShieldAgain  = "the-true-descendant-returning-to-elias-or-rovin-talking-to-elias-or-rovin-again"
	dovVarReldo        = "the-true-descendant-talking-to-reldo"
	dovVarReldoAgain   = "the-true-descendant-talking-to-reldo-talking-to-reldo-again"
	dovVarReldoList    = "the-true-descendant-talking-to-reldo-after-finding-the-list"
	dovVarScrolls      = "the-true-descendant-searching-the-scrolls"
	dovVarRovinList    = "the-true-descendant-talking-to-elias-or-rovin-after-finding-the-list"
	dovVarDimintheis   = "the-true-descendant-talking-to-dimintheis-fitzharmon"
	dovVarDimCutscene  = "the-true-descendant-talking-to-dimintheis-before-completing-the-cutscene"
	dovVarArmy         = "the-true-descendant-defeating-the-zombie-army"
	dovVarFinish       = "the-true-descendant-talking-to-elias-or-rovin"
	dovVarPostRovin    = "post-quest-dialogue-captain-rovin"
	dovVarHuntWrong    = "organised-zombies-inspecting-any-incorrect-clue"
	dovVarHuntInitial  = "organised-zombies-inspecting-the-plant-north-of-the-jolly-boar-inn"
	dovVarHuntRocks    = "organised-zombies-inspecting-correct-rocks"
	dovVarHuntKey      = "organised-zombies-inspecting-the-plant-with-the-grubby-key"
	dovVarHuntBush     = "organised-zombies-inspecting-the-correct-bush"
)

type dovContext struct {
	npcID   int
	variant string
}

type defenderOfVarrock struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	mu            sync.Mutex
	contexts      map[*game.Player]dovContext
	elias         map[*game.Player]*game.NPC
	mist          map[*game.Player][]plugins.GameObject
	bottlePending map[*game.Player]bool
}

func (d *defenderOfVarrock) stage(p *game.Player) int { return d.quest.GetStage(p) }

func (d *defenderOfVarrock) active(p *game.Player) bool {
	stage := d.stage(p)
	return stage >= dovStageAccepted && stage < dovStageComplete
}

func (d *defenderOfVarrock) ensureStage(p *game.Player, value int) {
	if d.stage(p) < value {
		d.quest.SetStage(p, value)
	}
}

func (d *defenderOfVarrock) bits(p *game.Player) int { return p81Attr(p, dovAttrBits) }

func (d *defenderOfVarrock) hasBit(p *game.Player, bit int) bool {
	return d.bits(p)&bit != 0
}

func (d *defenderOfVarrock) setBit(p *game.Player, bit int) {
	p.SetAttribute(dovAttrBits, d.bits(p)|bit)
}

func (d *defenderOfVarrock) keyHolder(p *game.Player) string {
	if value, ok := p.GetAttribute(dovAttrKey).(string); ok {
		return value
	}
	return ""
}

func (d *defenderOfVarrock) hasKey(p *game.Player) bool {
	holder := d.keyHolder(p)
	return (holder == "player" && p81Has(p, dovKeyItem, 1)) || holder == "elias"
}

func (d *defenderOfVarrock) canEnterBase(p *game.Player) bool {
	return d.hasBit(p, dovBitTrapdoor) || d.hasKey(p)
}

func dovMistBottles(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(dovMistItem)
}

func (d *defenderOfVarrock) trailIndex(p *game.Player, clue int) int {
	for i, id := range dovTrailOrder {
		if id == clue {
			return i
		}
	}
	return -1
}

func (d *defenderOfVarrock) trailDone(p *game.Player, index int) bool {
	return p81Attr(p, dovTrailAttr(dovTrailVarbits[index])) != 0
}

func dovTrailAttr(varbit int) string {
	return "quest.defender_of_varrock.trail." + itoa(varbit)
}

func (d *defenderOfVarrock) trailCount(p *game.Player) int {
	count := 0
	for i := range dovTrailOrder {
		if d.trailDone(p, i) {
			count++
		}
	}
	return count
}

func (d *defenderOfVarrock) descendant(p *game.Player) string {
	if value, ok := p.GetAttribute(dovAttrDescendant).(string); ok {
		for _, key := range dovDescendants {
			if value == key {
				return value
			}
		}
	}
	rolled := dovDescendants[rand.IntN(len(dovDescendants))]
	p.SetAttribute(dovAttrDescendant, rolled)
	return rolled
}

func dovTitleCase(key string) string {
	parts := strings.Split(key, "_")
	for i, part := range parts {
		if part != "" {
			parts[i] = strings.ToUpper(part[:1]) + part[1:]
		}
	}
	return strings.Join(parts, " ")
}

func (d *defenderOfVarrock) missingRequirements(p *game.Player) []string {
	var missing []string
	if p.Skills().MaxLevel(game.SkillSmithing) < 55 {
		missing = append(missing, "55 Smithing")
	}
	if p.Skills().MaxLevel(game.SkillHunter) < 52 {
		missing = append(missing, "52 Hunter")
	}
	if !k132aQuestComplete(d.rt, p, "shield_of_arrav") ||
		p81Attr(p, "shield-of-arrav.gang") != 2 {
		missing = append(missing, "Shield of Arrav (Black Arm Gang)")
	}
	for _, key := range dovPrereqQuests {
		if !k132aQuestComplete(d.rt, p, key) {
			missing = append(missing, dovTitleCase(key))
		}
	}
	return missing
}

func (d *defenderOfVarrock) meetsRequirements(p *game.Player) bool {
	return len(d.missingRequirements(p)) == 0
}

func (d *defenderOfVarrock) play(p *game.Player, npcID int, variant string, npc *game.NPC) bool {
	d.mu.Lock()
	d.contexts[p] = dovContext{npcID: npcID, variant: variant}
	d.mu.Unlock()
	d.rt.startTranscript(p, npcID, dovPage, variant, npc)
	return true
}

func (d *defenderOfVarrock) context(p *game.Player) dovContext {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.contexts[p]
}

func (d *defenderOfVarrock) afterDialogue(p *game.Player, action func(), attempts int) {
	d.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() && attempts > 0 {
			d.afterDialogue(p, action, attempts-1)
			return
		}
		action()
	})
}

func (d *defenderOfVarrock) camera(p *game.Player, move, look CameraTile) {
	d.scenes.Camera(p, move, look, DefaultCameraRates)
}

func (d *defenderOfVarrock) cameraReset(p *game.Player) {
	if p == nil || p.Session == nil {
		return
	}
	if sender, ok := p.Session.(interface{ SendCameraReset() }); ok {
		sender.SendCameraReset()
	}
}

// ---- world install / Elias ----

func (d *defenderOfVarrock) installWorld() {
	manager := d.api.GetObjectManager()
	if manager == nil {
		return
	}
	for _, placed := range []struct {
		id int
		at game.Location
	}{
		{dovScrollsObj, dovScrollsTile},
		{dovForgeObj, dovForgeTile},
	} {
		if manager.Get(placed.id, placed.at) == nil {
			manager.Register(game.NewGameObject(placed.id, placed.at, 10, 0, nil), true)
		}
	}
}

func (d *defenderOfVarrock) eliasTile(p *game.Player) (game.Location, bool) {
	stage := d.stage(p)
	switch {
	case stage >= dovStageComplete:
		return game.Location{}, false
	case stage < dovStageBase:
		return dovJollyBoarTile, true
	case stage < dovStagePalace:
		return dovBaseEntry, true
	default:
		return dovPalaceTile, true
	}
}

func (d *defenderOfVarrock) syncElias(p *game.Player) {
	tile, wanted := d.eliasTile(p)
	d.mu.Lock()
	existing := d.elias[p]
	d.mu.Unlock()
	if existing != nil && (!wanted || !existing.IsRegistered() || existing.Location() != tile) {
		d.api.RemoveNpc(existing)
		existing = nil
		d.mu.Lock()
		delete(d.elias, p)
		d.mu.Unlock()
	}
	if !wanted || existing != nil {
		return
	}
	if npc := p81SpawnOwner(d.api, dovEliasNPC, tile, p); npc != nil {
		d.mu.Lock()
		d.elias[p] = npc
		d.mu.Unlock()
	}
}

func (d *defenderOfVarrock) migrate(p *game.Player) {
	if p81Attr(p, dovAttrSchema) >= dovSchemaVersion {
		return
	}
	if !d.quest.IsComplete(p) {
		if d.stage(p) == dovStageForge {
			d.ensureStage(p, dovStageDream)
		}
		if d.stage(p) == dovStageScrolls {
			d.ensureStage(p, dovStageList)
		}
		if d.stage(p) == dovStageTrapdoor && d.trailCount(p) < len(dovTrailOrder) {
			for i, varbit := range dovTrailVarbits {
				p.SetAttribute(dovTrailAttr(varbit), 1)
				_ = i
			}
		}
	}
	p.SetAttribute(dovAttrSchema, dovSchemaVersion)
}

func (d *defenderOfVarrock) sendTrailVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for i, varbit := range dovTrailVarbits {
		value := 0
		if d.trailDone(p, i) {
			value = 1
		}
		sender.SendVarbit(varbit, value)
	}
}

func (d *defenderOfVarrock) censusPage(p *game.Player) int {
	page := p81Attr(p, dovAttrCensusPage)
	if page < 0 {
		page = 0
	}
	if page > dovCensusPages {
		page = dovCensusPages
	}
	return page
}

func (d *defenderOfVarrock) syncCensusPage(p *game.Player) {
	if !d.active(p) {
		p.SetAttribute(dovAttrCensusPage, 0)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(dovVarbitCensus, d.censusPage(p))
	}
}

// ---- bottles / mist ----

func (d *defenderOfVarrock) bottleSourceActive(p *game.Player) bool {
	return d.active(p) && d.stage(p) >= dovStageBottles &&
		!d.hasBit(p, dovBitGate2) && d.stage(p) < dovStageBalcony2
}

func (d *defenderOfVarrock) ensureBottleSource(p *game.Player) {
	if !d.bottleSourceActive(p) {
		return
	}
	manager := d.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	for _, item := range manager.Items() {
		if item != nil && item.Owner == p.Username &&
			item.ItemID == dovBottleItem && !item.PendingRemoval {
			return // respawn handles pickups from here
		}
	}
	d.mu.Lock()
	pending := d.bottlePending[p]
	d.mu.Unlock()
	if pending {
		return
	}
	for _, tile := range dovBottleTiles {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, tile,
			dovBottleItem, 1, nil, false, 4, true, nil))
	}
}

func (d *defenderOfVarrock) handleBottlePickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != dovBottleItem {
		return
	}
	atSpawn := false
	for _, tile := range dovBottleTiles {
		if event.Location == tile {
			atSpawn = true
			break
		}
	}
	if !atSpawn {
		return
	}
	p := event.Player
	d.mu.Lock()
	d.bottlePending[p] = true
	d.mu.Unlock()
	d.rt.p81Later(p, 4, func() {
		d.mu.Lock()
		delete(d.bottlePending, p)
		d.mu.Unlock()
	})
}

func (d *defenderOfVarrock) clearMist(p *game.Player) {
	d.mu.Lock()
	objects := d.mist[p]
	delete(d.mist, p)
	d.mu.Unlock()
	if manager := d.api.GetObjectManager(); manager != nil {
		for _, obj := range objects {
			manager.Deregister(obj, true)
		}
	}
}

func (d *defenderOfVarrock) handleZombieDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	if event.NpcID < 12720 || event.NpcID > 12734 {
		return
	}
	p := event.Killer
	stage := d.stage(p)
	if !d.active(p) || !dovBaseZone.contains(p.Location()) ||
		stage < dovStageBottles || stage > dovStageArravDone {
		return
	}
	manager := d.api.GetObjectManager()
	if manager == nil {
		return
	}
	mist := game.NewGameObject(dovMistObj, event.NPC.Location(), 10, 3, nil)
	manager.Register(mist, true)
	d.mu.Lock()
	d.mist[p] = append(d.mist[p], mist)
	d.mu.Unlock()
	p.SendMessage("A strange red mist rises from the dying zombie.")
}

func (d *defenderOfVarrock) fillBottle(p *game.Player, object plugins.GameObject) {
	stage := d.stage(p)
	if !d.active(p) || stage < dovStageBottles || stage > dovStageArravDone {
		return
	}
	if !p81Has(p, dovBottleItem, 1) {
		p.SendMessage("You need an empty bottle to collect the mist.")
		return
	}
	if dovMistBottles(p) >= 3 {
		p.SendMessage("You already have enough bottles of mist.")
		return
	}
	p81Delete(p, dovBottleItem, 1)
	p81Give(p, dovMistItem, 1)
	if manager := d.api.GetObjectManager(); manager != nil && object != nil {
		manager.Deregister(object, true)
		d.mu.Lock()
		kept := d.mist[p][:0]
		for _, obj := range d.mist[p] {
			if obj != object {
				kept = append(kept, obj)
			}
		}
		d.mist[p] = kept
		d.mu.Unlock()
	}
	p.SendMessage("You fill the bottle with mist.")
}

// ---- talk handlers ----

func dovNear(at, tile game.Location, radius int) bool {
	dx, dy := at.X-tile.X, at.Y-tile.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return dx <= radius && dy <= radius && at.Z == tile.Z
}

func (d *defenderOfVarrock) talkElias(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil ||
		(event.NpcID != dovEliasNPC && event.NpcID != dovEliasChatNPC) {
		return false
	}
	p := event.Player
	if d.quest.IsComplete(p) {
		return false
	}
	at := event.NPC.Location()
	nearPalace := dovNear(at, dovPalaceTile, 8)
	if !nearPalace && !dovNear(at, dovJollyBoarTile, 8) &&
		!dovNear(at, dovBaseEntry, 8) {
		return false
	}
	stage := d.stage(p)
	variant := dovVarFinish
	if nearPalace {
		switch {
		case stage >= dovStageArmy:
			variant = dovVarFinish
		case stage >= dovStageShield:
			variant = dovVarShieldAgain
		case stage >= dovStageRovin:
			variant = dovVarPalaceAgain
		case stage >= dovStagePalace:
			variant = dovVarPalaceElias
		}
	} else {
		switch {
		case stage < dovStageAccepted:
			variant = dovVarStart
		case stage < dovStageFollowing:
			variant = dovVarStartedAgain
		case stage < dovStageBase:
			if d.keyHolder(p) == "" {
				variant = dovVarFollowing
			} else {
				variant = dovVarFollowingKey
			}
		case stage < dovStagePalace:
			variant = dovVarBaseElias
		}
	}
	return d.play(p, dovEliasChatNPC, variant, event.NPC)
}

func (d *defenderOfVarrock) talkRovin(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != dovRovinNPC {
		return false
	}
	p := event.Player
	if d.quest.IsComplete(p) {
		return d.play(p, event.NpcID, dovVarPostRovin, event.NPC)
	}
	if !d.active(p) {
		return false
	}
	stage := d.stage(p)
	switch {
	case stage >= dovStageArmy:
		return d.play(p, event.NpcID, dovVarFinish, event.NPC)
	case stage >= dovStageList:
		return d.play(p, event.NpcID, dovVarRovinList, event.NPC)
	case stage >= dovStageShield:
		return d.play(p, event.NpcID, dovVarShieldAgain, event.NPC)
	case stage >= dovStageForge:
		if p81Has(p, dovShieldItem, 1) {
			d.ensureStage(p, dovStageShield)
		} else {
			d.ensureStage(p, dovStageVision)
		}
		return d.play(p, event.NpcID, dovVarShield, event.NPC)
	case stage >= dovStagePalace:
		return d.play(p, event.NpcID, dovVarRovinAgain, event.NPC)
	}
	return false
}

func (d *defenderOfVarrock) talkReldo(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != dovReldoNPC && event.NpcID != dovReldo3NPC) || !d.active(event.Player) {
		return false
	}
	p, stage := event.Player, d.stage(event.Player)
	switch {
	case stage >= dovStageList && stage < dovStageCensus:
		return d.play(p, event.NpcID, dovVarReldoAgain, event.NPC)
	case stage >= dovStageCensus && stage < dovStageComplete:
		return d.play(p, event.NpcID, dovVarReldoList, event.NPC)
	case stage >= dovStageShield:
		return d.play(p, event.NpcID, dovVarReldo, event.NPC)
	}
	return false
}

func (d *defenderOfVarrock) talkRamarno(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != dovRamarnoNPC && event.NpcID != dovRamarnoEntNPC) ||
		!d.active(event.Player) {
		return false
	}
	p, stage := event.Player, d.stage(event.Player)
	switch {
	case stage >= dovStageForge && stage < dovStageShield:
		return d.play(p, event.NpcID, dovVarRamarnoDone, event.NPC)
	case stage >= dovStageRamarno:
		if p81Has(p, dovImbuedItem, 1) {
			return d.play(p, event.NpcID, dovVarRamarnoImb, event.NPC)
		}
		return d.play(p, event.NpcID, dovVarRamarnoAgain, event.NPC)
	case stage >= dovStageRovin:
		return d.play(p, event.NpcID, dovVarRamarno, event.NPC)
	}
	return false
}

func (d *defenderOfVarrock) talkDimintheis(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != dovDimintheisNPC && event.NpcID != dovDimCutNPC) ||
		!d.active(event.Player) {
		return false
	}
	p, stage := event.Player, d.stage(event.Player)
	switch {
	case stage >= dovStageResponds && stage < dovStageComplete:
		return d.play(p, event.NpcID, dovVarDimCutscene, event.NPC)
	case stage >= dovStageDescendant:
		return d.play(p, event.NpcID, dovVarDimintheis, event.NPC)
	}
	return false
}

func (d *defenderOfVarrock) talkCandidate(key string) plugins.NpcInteractionHandler {
	return func(event *plugins.NpcInteractionEvent) bool {
		if event == nil || event.Player == nil || !d.active(event.Player) {
			return false
		}
		p, stage := event.Player, d.stage(event.Player)
		if stage < dovStageList || stage >= dovStageDescendant {
			return false
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(dovCandidateVarbits[key], 1)
		}
		if key != "roald" && d.descendant(p) == key {
			d.ensureStage(p, dovStageDescendant)
		}
		return d.play(p, event.NpcID, dovCandidateVariants[key], event.NPC)
	}
}

// ---- conditions ----

func (d *defenderOfVarrock) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	free := p81FreeSlots(p)
	switch event.StepID {
	case "FTHrni", "vJY99z":
		return p81Answer(true)
	case "xBrF47", "kHTVHb":
		return p81Answer(false)
	case "42fdrZ":
		return p81Answer(!d.meetsRequirements(p))
	case "vHD1wW":
		return p81Answer(d.meetsRequirements(p))
	case "tAWHOk":
		return p81Answer(free < 1)
	case "fc_OHv":
		return p81Answer(free >= 1)
	case "EhDRp6":
		return p81Answer(d.keyHolder(p) == "player" && p81Has(p, dovKeyItem, 1))
	case "ZMNc1M", "m6VWtf":
		return p81Answer(d.keyHolder(p) == "elias")
	case "Zhg91s":
		return p81Answer(dovMistBottles(p) == 0)
	case "2wRzsx":
		return p81Answer(dovMistBottles(p) < 3)
	case "OISO0L":
		return p81Answer(dovMistBottles(p) >= 3)
	case "ZRUkBI", "x_6_H0", "sjUxDR", "xyDd-U":
		return p81Answer(!p81Has(p, dovShieldItem, 1))
	case "ZO3mnK", "TbCubA", "vLC2pb", "WhsZv7", "B8haC9":
		return p81Answer(free < 1)
	case "wndMT9", "2sNLo-", "AnQkfd":
		return p81Answer(p81Has(p, dovShieldItem, 1))
	case "qdSnbF":
		return p81Answer(p81Has(p, dovListItem, 1))
	case "VhCg_L", "9mJsd9":
		return p81Answer(!k132aQuestComplete(d.rt, p, "family_pest"))
	case "DkbWkx", "QTK2JK":
		return p81Answer(k132aQuestComplete(d.rt, p, "family_pest"))
	}
	for _, pair := range []struct{ not, is, key string }{
		{"mGcA4h", "DZqAWt", "prysin"},
		{"Cm9iBG", "eyo5lV", "aeonisig"},
		{"8CsRv3", "1UENq_", "horvik"},
		{"SwoZS-", "vGNLNb", "haig"},
		{"ot05V8", "PKPnSn", "romeo"},
	} {
		if event.StepID == pair.not {
			return p81Answer(d.descendant(p) != pair.key)
		}
		if event.StepID == pair.is {
			return p81Answer(d.descendant(p) == pair.key)
		}
	}
	return nil
}

// ---- transcript hooks ----

func (d *defenderOfVarrock) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	ctx := d.context(p)
	switch ctx.variant {
	case dovVarStart:
		if event.Option != "Yes." || d.stage(p) != 0 {
			return
		}
		if missing := d.missingRequirements(p); len(missing) > 0 {
			p.SendMessage("You need " + strings.Join(missing, ", ") +
				" to start Defender of Varrock.")
			return
		}
		d.descendant(p)
		p.SetAttribute(dovAttrSchema, dovSchemaVersion)
		d.quest.SetStage(p, dovStageAccepted)
	case dovVarTrapdoor:
		d.mu.Lock()
		delete(d.contexts, p)
		d.mu.Unlock()
		if !strings.HasPrefix(event.Option, "Let's do it") {
			return
		}
		if !d.canEnterBase(p) {
			p.SendMessage("You need the grubby key to open the trapdoor.")
			return
		}
		d.descend(p)
	case dovVarStartedAgain:
		if strings.HasPrefix(event.Option, "Let's get going") {
			d.followAction(p)
		}
	case dovVarRamarno:
		if event.Option == "I need your help with a shield." {
			d.ensureStage(p, dovStageRamarno)
		}
	}
}

func (d *defenderOfVarrock) followAction(p *game.Player) {
	d.ensureStage(p, dovStageFollowing)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(dovVarbitElias, 1)
	}
}

func (d *defenderOfVarrock) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if d.context(p).variant == dovVarArmy {
		for _, cut := range []struct {
			prefix     string
			move, look CameraTile
		}{
			{"Die, zombie scum!", CameraTile{3925, 4938, 490}, CameraTile{3914, 4928, 190}},
			{"Hurrah! Free at last.", CameraTile{3924, 4946, 425}, CameraTile{3919, 4946, 300}},
			{"Stay back! I won't let you eat me!", CameraTile{3937, 4953, 320}, CameraTile{3933, 4950, 220}},
			{"Zemouregal... The forces... What do we do?", CameraTile{3915, 4996, 520}, CameraTile{3915, 4985, 500}},
		} {
			if strings.HasPrefix(event.Text, cut.prefix) {
				move, look := cut.move, cut.look
				event.Before = func() { d.camera(p, move, look) }
				break
			}
		}
	}
	switch {
	case strings.HasPrefix(event.Text, "Very well. I'll meet you in the palace"):
		if d.stage(p) < dovStageBottles {
			d.ensureStage(p, dovStageBottles)
			d.setBit(p, dovBitBottles1)
			d.ensureBottleSource(p)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(dovVarbitElias, 3)
			}
		}
	case strings.HasPrefix(event.Text, "I'm sorry, he calls to me"):
		if stage := d.stage(p); stage >= dovStageArrav && stage < dovStageArravDone {
			d.ensureStage(p, dovStageArravDone)
			d.ensureBottleSource(p)
		}
	case strings.HasPrefix(event.Text, "That's perfect! Thanks, Reldo."):
		d.ensureStage(p, dovStageScrolls)
	}
}

func (d *defenderOfVarrock) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "SH3bFy":
		d.followAction(p)
	case "dNPSQl":
		if !p81Has(p, dovKeyItem, 1) && d.keyHolder(p) != "elias" {
			p81Give(p, dovKeyItem, 1)
			p.SetAttribute(dovAttrKey, "player")
		}
	case "LEtYmg":
		p.SetAttribute(dovAttrKey, "elias")
	case "KgpKon", "_VAC2e":
		d.setBit(p, dovBitTrapdoor)
		if p81Has(p, dovKeyItem, 1) {
			p81Delete(p, dovKeyItem, 1)
		}
	case "BebI-p":
		d.ensureStage(p, dovStageRovin)
	case "f7q7yU":
		d.ensureStage(p, dovStageDream)
		d.cameraReset(p)
	case "dC8HMf", "FwITlv", "N-7VVK", "btrLbe":
		if !p81Has(p, dovShieldItem, 1) {
			p81Give(p, dovShieldItem, 1)
		}
		d.ensureStage(p, dovStageShield)
	case "eUroT0", "8eNIJz":
		d.ensureStage(p, dovStageResponds)
		d.afterDialogue(p, func() {
			if d.active(p) {
				d.play(p, dovZemouregalNPC, dovVarArmy, nil)
			}
		}, 600)
	case "5CmvoK":
		d.ensureStage(p, dovStageArmy)
		d.cameraReset(p)
	case "eRxQvK":
		if p81Has(p, dovShieldItem, 1) {
			p81Delete(p, dovShieldItem, 1)
		}
	case "QJMciX":
		d.ensureStage(p, dovStageDeparts)
	case "_NZz-1":
		event.Handled = true
		event.End = true
		d.cameraReset(p)
		if !d.quest.IsComplete(p) {
			d.quest.Complete(p, CompleteOptions{})
		}
	case "jiqhlV":
		if !p81Has(p, dovListItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, dovListItem, 1)
		}
		d.ensureStage(p, dovStageList)
	}
}

// ---- hunting / trapdoor / base ----

func (d *defenderOfVarrock) resolveClue(objectID int, at game.Location) int {
	if base, ok := dovClueChild[objectID]; ok {
		if base == dovCluePlant1 && at.X == dovInitialTile.X && at.Y == dovInitialTile.Y {
			return dovClueInitial
		}
		return base
	}
	return objectID
}

func (d *defenderOfVarrock) isClue(objectID int) bool {
	if _, ok := dovClueChild[objectID]; ok {
		return true
	}
	switch objectID {
	case dovClueInitial, dovClueSign, dovClueBoulder1, dovClueBoulder2,
		dovClueStump, dovClueBush1, dovClueBush2, dovCluePlant1, dovCluePlant2:
		return true
	}
	return false
}

func (d *defenderOfVarrock) inspectClue(p *game.Player, objectID int, at game.Location) {
	clue := d.resolveClue(objectID, at)
	index := d.trailIndex(p, clue)
	// Key recovery: re-searching the key plant after losing it.
	if clue == dovCluePlant1 && d.trailCount(p) >= 3 &&
		!d.hasBit(p, dovBitTrapdoor) && d.keyHolder(p) != "elias" &&
		!p81Has(p, dovKeyItem, 1) && d.trailDone(p, 2) {
		d.play(p, dovEliasChatNPC, dovVarHuntKey, nil)
		return
	}
	if index < 0 || index != d.trailCount(p) {
		d.play(p, dovEliasChatNPC, dovVarHuntWrong, nil)
		return
	}
	p.SetAttribute(dovTrailAttr(dovTrailVarbits[index]), 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(dovTrailVarbits[index], 1)
	}
	switch {
	case index == len(dovTrailOrder)-1:
		d.ensureStage(p, dovStageTrackMax)
	case index >= 3:
		d.ensureStage(p, dovStageTrack2)
	default:
		d.ensureStage(p, dovStageTrack1)
	}
	variant := dovVarHuntBush
	switch index {
	case 0:
		variant = dovVarHuntInitial
	case 1:
		variant = dovVarHuntRocks
	case 2:
		variant = dovVarHuntKey
	}
	d.play(p, dovEliasChatNPC, variant, nil)
}

func (d *defenderOfVarrock) descend(p *game.Player) {
	p81Move(p, dovBaseEntry)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(dovVarbitElias, 2)
	}
	if !d.hasBit(p, dovBitEntered) {
		d.setBit(p, dovBitEntered)
		d.setBit(p, dovBitTrapdoor)
		d.ensureStage(p, dovStageBase)
		d.afterDialogue(p, func() {
			if d.active(p) {
				d.play(p, dovEliasChatNPC, dovVarBaseEnter, nil)
			}
		}, 600)
		return
	}
	d.ensureStage(p, dovStageBase)
}

func (d *defenderOfVarrock) useTrapdoor(p *game.Player) {
	if !d.active(p) {
		return
	}
	if d.stage(p) >= dovStageBase {
		d.descend(p)
		return
	}
	if d.trailCount(p) < len(dovTrailOrder) {
		p.SendMessage("You don't have any reason to go down there yet.")
		return
	}
	d.ensureStage(p, dovStageTrapdoor)
	if d.hasBit(p, dovBitTrapdoor) {
		d.descend(p)
		return
	}
	if !d.hasKey(p) {
		p.SendMessage("You need the grubby key. Search the plant where you found it.")
		return
	}
	d.play(p, dovEliasChatNPC, dovVarTrapdoor, nil)
}

func (d *defenderOfVarrock) handleBaseZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	d.ensureBottleSource(p)
	if !d.active(p) || d.hasBit(p, dovBitEntered) {
		return
	}
	if d.stage(p) < dovStageTrapdoor {
		if d.trailCount(p) < len(dovTrailOrder) {
			return
		}
		d.ensureStage(p, dovStageTrapdoor)
	}
	if !d.canEnterBase(p) {
		return
	}
	d.descend(p)
}

// ---- gates / balconies ----

func (d *defenderOfVarrock) crossGate(p *game.Player, gate int) {
	at := p.Location()
	switch gate {
	case dovGate1Obj:
		if at.X <= dovGate1Tile.X {
			p81Move(p, dovGate1East)
		} else {
			p81Move(p, dovGate1West)
		}
	case dovGate2Obj:
		if at.X <= dovGate2Tile.X {
			p81Move(p, dovGate2East)
		} else {
			p81Move(p, dovGate2West)
		}
	}
}

func (d *defenderOfVarrock) useGate(p *game.Player, gate int) {
	if !d.active(p) {
		return
	}
	bit, required := dovBitGate1, dovStageBottles
	if gate == dovGate2Obj {
		bit, required = dovBitGate2, dovStageArravDone
	}
	if d.stage(p) < required {
		d.play(p, dovEliasChatNPC, dovVarGate, nil)
		return
	}
	if d.hasBit(p, bit) {
		d.crossGate(p, gate)
		return
	}
	if dovMistBottles(p) < 3 {
		d.play(p, dovEliasChatNPC, dovVarGate, nil)
		return
	}
	d.setBit(p, bit)
	// Play first so the conditions read the mist bottles.
	d.play(p, dovEliasChatNPC, dovVarGate, nil)
	p81Delete(p, dovMistItem, 3)
	p81Give(p, dovBottleItem, 3)
	d.afterDialogue(p, func() {
		if !d.active(p) {
			return
		}
		d.crossGate(p, gate)
		if gate == dovGate2Obj {
			d.ensureStage(p, dovStageBalcony2)
			d.ensureBottleSource(p)
			return
		}
		d.ensureStage(p, dovStageGate1)
		d.ensureStage(p, dovStageArrav)
		d.camera(p, CameraTile{3526, 4566, 530}, CameraTile{3534, 4572, 330})
		d.play(p, dovArravNPC, dovVarArrav, nil)
	}, 600)
}

func (d *defenderOfVarrock) useBalcony(p *game.Player, objectID int) {
	if !d.active(p) {
		return
	}
	if objectID == dovBalcony1Obj || objectID == dovBalcony1bObj {
		if d.stage(p) < dovStageBase {
			return
		}
		if d.hasBit(p, dovBitBalcony1) {
			d.play(p, dovEliasChatNPC, dovVarBalcony1Done, nil)
			return
		}
		d.setBit(p, dovBitBalcony1)
		d.ensureStage(p, dovStageBalcony1)
		d.camera(p, CameraTile{3563, 4570, 820}, CameraTile{3569, 4572, 100})
		d.play(p, dovEliasChatNPC, dovVarBalcony1, nil)
		return
	}
	if d.stage(p) < dovStageArravDone {
		return
	}
	d.setBit(p, dovBitBalcony2)
	d.ensureStage(p, dovStageBalcony2)
	d.camera(p, CameraTile{3561, 4592, 850}, CameraTile{3565, 4584, 170})
	d.play(p, dovEliasChatNPC, dovVarBalcony2, nil)
}

// ---- objects / items ----

func (d *defenderOfVarrock) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case d.isClue(event.ObjectID):
		if !d.active(p) {
			return
		}
		event.Handled = true
		if d.stage(p) < dovStageFollowing {
			return
		}
		d.inspectClue(p, event.ObjectID, event.Location)
	case dovTrapdoorObjs[event.ObjectID]:
		if event.Location.X != dovTrapdoorTile.X || event.Location.Y != dovTrapdoorTile.Y {
			return
		}
		event.Handled = true
		d.useTrapdoor(p)
	case event.ObjectID == dovGate1Obj || event.ObjectID == dovGate2Obj:
		event.Handled = true
		d.useGate(p, event.ObjectID)
	case event.ObjectID == dovBalcony1Obj || event.ObjectID == dovBalcony1bObj ||
		event.ObjectID == dovBalcony2Obj || event.ObjectID == dovBalcony2bObj:
		if !dovBaseZone.contains(p.Location()) {
			return
		}
		event.Handled = true
		d.useBalcony(p, event.ObjectID)
	case event.ObjectID == dovCensusObj:
		event.Handled = true
		if !d.active(p) {
			return
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(dovVarbitRead, 1)
			sender.SendVarbit(dovVarbitCensus, d.censusPage(p))
			sender.SendInterface(dovCensusInterface)
		}
		if d.stage(p) >= dovStageList {
			d.ensureStage(p, dovStageCensus)
		}
	case event.ObjectID == dovScrollsObj:
		event.Handled = true
		if d.active(p) && d.stage(p) >= dovStageShield {
			d.play(p, dovReldoNPC, dovVarScrolls, nil)
		}
	case event.ObjectID == dovMistObj || event.ObjectID == dovMistClient:
		event.Handled = true
		d.fillBottle(p, event.Object)
	}
}

func (d *defenderOfVarrock) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID != dovGate1Obj && event.ObjectID != dovGate2Obj {
		return
	}
	event.Handled = true
	d.useGate(event.Player, event.ObjectID)
}

func (d *defenderOfVarrock) handleLadders(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled ||
		request.ObjectID != dovLadderExit {
		return
	}
	request.Handled = true
	p := request.Player
	destination := dovBaseExit
	d.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
		Player: p, Object: request.Object, ObjectID: request.ObjectID,
		ClickType: request.ClickType, Destination: &destination,
	})
	if d.active(p) && d.stage(p) >= dovStageBalcony2 {
		d.ensureStage(p, dovStagePalace)
	}
}

func (d *defenderOfVarrock) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == dovBottleItem &&
		(event.ObjectID == dovMistObj || event.ObjectID == dovMistClient) {
		event.Handled = true
		d.fillBottle(p, event.Object)
		return
	}
	if event.ItemID != dovImbuedItem {
		return
	}
	resolved := event.ObjectID
	if definition := d.api.ObjectDefinition(event.ObjectID, p); definition != nil {
		resolved = definition.ID()
	}
	if resolved != dovForgeObj && event.ObjectID != dovForgeMulti {
		return
	}
	event.Handled = true
	if !d.active(p) || d.stage(p) < dovStageRamarno {
		return
	}
	p81Delete(p, dovImbuedItem, 1)
	d.ensureStage(p, dovStageForge)
	d.camera(p, CameraTile{2081, 5344, 670}, CameraTile{2081, 5358, 660})
	d.play(p, dovArravNPC, dovVarDream, nil)
}

func (d *defenderOfVarrock) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := (event.UsedItemID == dovChaosCore && event.UsedWithItemID == dovBarroniteDep) ||
		(event.UsedItemID == dovBarroniteDep && event.UsedWithItemID == dovChaosCore)
	if !pair {
		return
	}
	event.Handled = true
	p := event.Player
	if !d.active(p) || d.stage(p) < dovStageRamarno || p81Has(p, dovImbuedItem, 1) {
		return
	}
	p81Delete(p, dovChaosCore, 1)
	p81Delete(p, dovBarroniteDep, 1)
	p81Give(p, dovImbuedItem, 1)
	d.play(p, dovRamarnoNPC, dovVarImbue, nil)
}

func (d *defenderOfVarrock) handleCensusButton(event *plugins.ButtonClickEvent) bool {
	if event == nil || event.Player == nil ||
		event.ButtonID>>16 != dovCensusInterface {
		return false
	}
	p := event.Player
	if !d.active(p) {
		return true
	}
	if event.ButtonID == (dovCensusInterface<<16)|9 && d.censusPage(p) < dovCensusPages {
		p.SetAttribute(dovAttrCensusPage, d.censusPage(p)+1)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(dovVarbitCensus, d.censusPage(p))
		}
	}
	return true
}

// ---- login / journal / registration ----

func (d *defenderOfVarrock) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != "defender_of_varrock" {
		return
	}
	if !d.active(event.Player) {
		d.syncCensusPage(event.Player)
	}
	d.syncElias(event.Player)
}

func (d *defenderOfVarrock) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	p := event.Player
	d.installWorld()
	d.migrate(p)
	d.ensureBottleSource(p)
	d.syncElias(p)
	d.sendTrailVarbits(p)
	d.syncCensusPage(p)
	d.rt.refreshQuestList(p, false)
}

func (d *defenderOfVarrock) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	d.mu.Lock()
	elias := d.elias[p]
	delete(d.elias, p)
	delete(d.contexts, p)
	delete(d.bottlePending, p)
	d.mu.Unlock()
	if elias != nil {
		d.api.RemoveNpc(elias)
	}
	d.clearMist(p)
	d.cameraReset(p)
}

func (d *defenderOfVarrock) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dovStageComplete:
		return []string{
			"<str>Elias White warned me of Zemouregal's organised zombies.</str>",
			"<str>I found the Shield of Arrav's true descendant and helped</str>",
			"<str>defeat the zombie army attacking Varrock.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dovStageShield:
		return []string{
			"<str>Elias and Rovin gave me the Shield of Arrav.</str>",
			"Search <col=800000>Reldo's</col> scrolls in the palace library,",
			"read the <col=800000>census</col> and find the shield's descendant.",
		}
	case stage >= dovStageDream:
		return []string{
			"<str>The dream showed Zemouregal's invasion of Varrock.</str>",
			"Report back to <col=800000>Captain Rovin</col> and <col=800000>Elias</col>",
			"in the palace.",
		}
	case stage >= dovStageRamarno:
		return []string{
			"<str>Rovin sent me to Ramarno at the Sacred Forge.</str>",
			"Imbue the <col=800000>barronite</col> and place it on the forge.",
		}
	case stage >= dovStagePalace:
		return []string{
			"<str>I escaped Zemouregal's base and met Elias in the palace.</str>",
			"Speak to <col=800000>Captain Rovin</col> about the invasion.",
		}
	case stage >= dovStageBalcony2:
		return []string{
			"<str>I looked over the second balcony of Zemouregal's base.</str>",
			"Leave the base and meet <col=800000>Elias</col> in Varrock Palace.",
		}
	case stage >= dovStageArrav:
		return []string{
			"<str>Arrav spoke to me beyond the first gate.</str>",
			"Collect more <col=800000>bottles of mist</col> from the armoured",
			"zombies and open the second gate.",
		}
	case stage >= dovStageBase:
		return []string{
			"<str>I entered Zemouregal's base under the trapdoor.</str>",
			"Look over the <col=800000>balcony</col> and bottle the red mist",
			"from the <col=800000>armoured zombies</col>.",
		}
	case stage >= dovStageFollowing:
		return []string{
			"<str>Elias is following me along the zombies' trail.</str>",
			"Inspect the clues north of the <col=800000>Jolly Boar Inn</col>",
			"and find the <col=800000>grubby key</col>.",
		}
	case stage >= dovStageAccepted:
		return []string{
			"<str>Elias White told me about the organised zombies.</str>",
			"Speak to <col=800000>Elias</col> again to start tracking them.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Elias White</col>",
		"at the <col=800000>Jolly Boar Inn</col> north-east of Varrock.",
	}
}

func registerDefenderOfVarrock(rt *runtime, api *plugins.Api) *defenderOfVarrock {
	d := &defenderOfVarrock{
		rt: rt, api: api,
		scenes:        NewQuestScenes(api, SceneOptions{}),
		contexts:      map[*game.Player]dovContext{},
		elias:         map[*game.Player]*game.NPC{},
		mist:          map[*game.Player][]plugins.GameObject{},
		bottlePending: map[*game.Player]bool{},
	}
	api.PersistAttribute(dovAttrBits, 0)
	api.PersistAttribute(dovAttrKey, "")
	api.PersistAttribute(dovAttrDescendant, "")
	api.PersistAttribute(dovAttrSchema, 0)
	api.PersistAttribute(dovAttrCensusPage, 0)
	for _, varbit := range dovTrailVarbits {
		api.PersistAttribute(dovTrailAttr(varbit), 0)
	}

	d.quest = rt.registerQuest(api, QuestDef{
		Key: "defender_of_varrock", Name: "Defender of Varrock",
		VarpID: dovVarp, HasVarp: true,
		VarbitID: dovVarbitStage, HasVarbit: true,
		StartedValue: intPtr(dovStageAccepted), CompletionValue: intPtr(dovStageComplete),
		QuestPoints: 2,
		XPRewards: []XPReward{
			{SkillID: game.SkillSmithing, Amount: 15000, Label: "Smithing"},
			{SkillID: game.SkillHunter, Amount: 15000, Label: "Hunter"},
		},
		OtherRewards: []string{
			"Access to Zemouregal's Base",
			"5 Kudos and an antique lamp from Historian Minas",
		},
		BuildJournal: d.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillSmithing, 15000)
			p.Skills().AddExperiences(game.SkillHunter, 15000)
		},
	})
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { d.installWorld() })
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", d.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", d.handleLine)
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnCustomEvent("quest:stage-changed", d.handleStageChanged)
	api.OnCustomEvent("door:toggle", d.handleDoorToggle)
	api.OnCustomEvent("ladders:climb", d.handleLadders)
	api.OnObjectInteraction(d.handleObject)
	api.OnItemOnObject(d.handleItemOnObject, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnItem(d.handleItemOnItem, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnButton([]int{(dovCensusInterface << 16) | 9}, d.handleCensusButton)
	api.OnGroundItemPickup(d.handleBottlePickup)
	api.OnNpcDeath(d.handleZombieDeath)
	api.OnZoneEnter(dovBaseZone.pluginZone(), d.handleBaseZoneEnter)
	api.OnNpcInteraction("Elias White", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkElias})
	api.OnNpcInteraction("Captain Rovin", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkRovin})
	api.OnNpcInteraction("Reldo", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkReldo})
	api.OnNpcInteraction("Ramarno", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkRamarno})
	api.OnNpcInteraction("Dimintheis", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkDimintheis})
	api.OnNpcInteraction("King Roald", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkCandidate("roald")})
	api.OnNpcInteraction("Aeonisig Raispher", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkCandidate("aeonisig")})
	api.OnNpcInteraction("Sir Prysin", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkCandidate("prysin")})
	api.OnNpcInteraction("Horvik", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkCandidate("horvik")})
	api.OnNpcInteraction("Romeo", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkCandidate("romeo")})
	api.OnNpcInteraction("Curator Haig Halen", map[string]plugins.NpcInteractionHandler{"Talk-to": d.talkCandidate("haig")})
	api.OnPlayerLogin(d.handleLogin)
	api.OnPlayerLogout(d.handleLogout)
	return d
}
