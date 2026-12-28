package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Another Slice of H.A.M. (members), ported from
// AnotherSliceOfHAM.Quest.js (1,711 lines).
//
// Ur-tag's dig under Dorgesh-Kaan: six artefacts dug, cleaned
// and handed to Tegdak; Zanik takes the ancient mace to the
// goblin scribe; Oldak teleports the pair to Goblin Village,
// where H.A.M. snipers ambush; Sigmund kidnaps Zanik, and the
// sergeants escort the player through the Lumbridge tunnel to
// the railway showdown, where the ancient mace special breaks
// Sigmund's prayer. Words come from the "Another Slice of
// H.A.M." transcript page.
//
// Stages (varbit 3550, varp 997): 1 started, 2 digging, 3
// six artefacts handed in, 4 scribe sent us to the generals,
// 5 teleported to Goblin Village, 6 ambush cutscene over, 7
// H.A.M. archer and mage dead, 8 Zanik kidnapped, 9 tunnel /
// railway showdown, 10 mace special landed, 11 complete.
// Artefact varbits 3551-3556, Zanik-at-dig 3557, hiding 3558,
// received-mace 3564.
//
// Rewards: 1 Quest point, 3,000 Mining + 3,000 Prayer XP,
// the ancient mace (given in the kidnap cutscene), Goblin
// Village sphere buying, free Dorgesh-Kaan-Keldagrim train.
//
// Gaps / fail-closed seams:
//   - Upstream's onNpcHitModify has no Go hook; Sigmund's
//     prayer gate runs on OnCombatHitDamage (the Fairytale I
//     precedent). The ancient mace special is identified by
//     comparing the hit's combat method with the registered
//     "ancient_mace" special's method; if that special is not
//     registered the gate fails closed (every hit zeroes and
//     the showdown cannot advance) rather than letting a
//     normal hit strip the prayer.
//   - NpcDeathEvent carries only a player killer, so a guard
//     killed by a sergeant is detected by polling the tracked
//     guard's registration/hitpoints while engaged, not by a
//     death event.
//   - The adminpanel teleport-destination listing has no Go
//     consumer yet; the route is still answered if asked.

const (
	hamPage      = "Another Slice of H.A.M."
	hamStartHook = "quest:another-slice-of-h-a-m:start"

	hamVarp        = 997
	hamVarbitStage = 3550
	hamVarbitZanik = 3557
	hamVarbitHide  = 3558
	hamVarbitMace  = 3564

	hamStageStarted   = 1
	hamStageDigging   = 2
	hamStageArtefacts = 3
	hamStageScribe    = 4
	hamStageVillage   = 5
	hamStageAmbush    = 6
	hamStageSnipers   = 7
	hamStageKidnapped = 8
	hamStageTunnel    = 9
	hamStageRailway   = 10
	hamStageComplete  = 11
	hamMaceSpecialID  = "ancient_mace"
	hamReclaimCoins   = 1000
	hamMiningRewardXP = 3000
	hamPrayerRewardXP = 3000

	hamAttrSpots       = "quest.another_slice_of_ham.spots"
	hamAttrHandedIn    = "quest.another_slice_of_ham.handed-in"
	hamAttrDelivered   = "quest.another_slice_of_ham.delivered"
	hamAttrZanikAtDig  = "quest.another_slice_of_ham.zanik-at-dig"
	hamAttrMace        = "quest.another_slice_of_ham.received-mace"
	hamAttrSpecial     = "quest.another_slice_of_ham.mace-special-used"
	hamAttrExposed     = "quest.another_slice_of_ham.sigmund-exposed"
	hamAttrUntied      = "quest.another_slice_of_ham.zanik-untied"
	hamAttrTrainAgreed = "quest.another_slice_of_ham.train-agreement"
	hamAttrTrainOpen   = "quest.another_slice_of_ham.train-open"
	hamAttrSnipers     = "quest.another_slice_of_ham.snipers-dead"
	hamAttrEscort      = "quest.another_slice_of_ham.escort"
	hamAttrSeparated   = "quest.another_slice_of_ham.sergeants-separated"
	hamAttrEngaged     = "quest.another_slice_of_ham.guards-engaged"
	hamAttrHiding      = "another-slice-of-ham:hiding"
	hamAttrPatrol      = "another-slice-of-ham:patrol-passed"
	hamAttrGuardDead   = "another-slice-of-ham:guard-defeated"

	// NPCs.
	hamAlvijarNPC  = 5177
	hamTegdakNPC   = 5182
	hamScribeNPC   = 2302
	hamZanikNPC    = 5184
	hamOldakNPC    = 11384
	hamGuardNPC    = 5141
	hamArcherNPC   = 5157
	hamMageNPC     = 5158
	hamSigmundNPC  = 5142
	hamWartfaceNPC = 670
	hamBentnozeNPC = 669
	hamMossNPC     = 5161
	hamSlimeNPC    = 5162

	// Items.
	hamTrowelItem = 676
	hamBrushItem  = 670
	hamCoinsItem  = 995
	hamSphereItem = 11060
	hamMaceItem   = 11061

	// Objects.
	hamDoorCityObj    = 23052
	hamDoorGoblinObj  = 23285
	hamDoorDwarfObj   = 23286
	hamDoorFarObj     = 23287
	hamTiedZanikObj   = 23284
	hamLadderRailObj  = 23376
	hamLadderCavesObj = 23377
	hamLadderUpObj    = 23531
	hamLadderDownObj  = 23532
	hamLadderTrainObj = 23504
	hamCrateObj       = 23283
)

var (
	hamUrTagNPCs    = map[int]bool{2315: true, 5156: true, 5326: true}
	hamGeneralNPCs  = map[int]bool{669: true, 670: true}
	hamSergeantNPCs = map[int]bool{5161: true, 5162: true}
	hamBuilderNPCs  = map[int]bool{5178: true, 5179: true, 5180: true, 5181: true}
	hamTableObjs    = map[int]bool{23526: true, 23527: true}

	hamStationLanding  = game.Location{X: 2513, Y: 5556, Z: 0}
	hamStationBottom   = game.Location{X: 2512, Y: 5533, Z: 0}
	hamCityLanding     = game.Location{X: 2696, Y: 5277, Z: 1}
	hamVillageLanding  = game.Location{X: 2955, Y: 3507, Z: 0}
	hamInstanceLanding = game.Location{X: 2445, Y: 5425, Z: 0}
	hamTowerLanding    = game.Location{X: 2443, Y: 5417, Z: 2}
	hamTunnelLanding   = game.Location{X: 2396, Y: 5553, Z: 0}
	hamCaveLanding     = game.Location{X: 3172, Y: 9569, Z: 0}
	hamRailwayLanding  = game.Location{X: 2538, Y: 5515, Z: 0}
	hamSigmundTile     = game.Location{X: 2540, Y: 5511, Z: 0}
	hamOldakTile       = game.Location{X: 2702, Y: 5366, Z: 0}
	hamHidingTile      = game.Location{X: 2407, Y: 5538, Z: 0}
	hamPassedTile      = game.Location{X: 2397, Y: 5551, Z: 0}
	hamSergeantFight   = game.Location{X: 2411, Y: 5536, Z: 0}

	hamTowerTiles    = []game.Location{{X: 2440, Y: 5418, Z: 2}, {X: 2447, Y: 5418, Z: 2}}
	hamGeneralTiles  = []game.Location{{X: 2443, Y: 5424, Z: 0}, {X: 2445, Y: 5424, Z: 0}}
	hamSergeantTiles = []game.Location{{X: 2395, Y: 5554, Z: 0}, {X: 2397, Y: 5554, Z: 0}}
	hamGuardTiles    = []game.Location{{X: 2402, Y: 5538, Z: 0}, {X: 2405, Y: 5536, Z: 0}, {X: 2412, Y: 5536, Z: 0}}

	hamCaveHoleZone = k132aZone{minX: 3170, maxX: 3173, minY: 9566, maxY: 9570, levels: []int{0}}
	hamCorridorZone = k132aZone{minX: 2410, maxX: 2416, minY: 5524, maxY: 5539, levels: []int{0}}
)

type hamDigSpot struct {
	objectID, varbit, bit int
	dirty, clean          int
	conditionID           string
}

var hamDigSpots = []hamDigSpot{
	{23290, 3551, 1 << 0, 11049, 11048, "MN6jwN"},
	{23293, 3552, 1 << 1, 11055, 11054, "BbDvSB"},
	{23296, 3553, 1 << 2, 11053, 11052, "X2Dw2s"},
	{23534, 3554, 1 << 3, 11057, 11056, "KX4iC8"},
	{23301, 3555, 1 << 4, 11051, 11050, "AaJqrV"},
	{23304, 3556, 1 << 5, 11059, 11058, "-jSaii"},
}

func hamSpotByObject(id int) *hamDigSpot {
	for i := range hamDigSpots {
		if hamDigSpots[i].objectID == id {
			return &hamDigSpots[i]
		}
	}
	return nil
}

func hamSpotByDirty(id int) *hamDigSpot {
	for i := range hamDigSpots {
		if hamDigSpots[i].dirty == id {
			return &hamDigSpots[i]
		}
	}
	return nil
}

func hamSpotByClean(id int) *hamDigSpot {
	for i := range hamDigSpots {
		if hamDigSpots[i].clean == id {
			return &hamDigSpots[i]
		}
	}
	return nil
}

func hamSpotByCondition(id string) *hamDigSpot {
	for i := range hamDigSpots {
		if hamDigSpots[i].conditionID == id {
			return &hamDigSpots[i]
		}
	}
	return nil
}

// Condition step ids.
const (
	hamCondRequirements = "Ws5v82"
	hamCondNoTrowel     = "kwsK4j"
	hamCondNoTrowelRoom = "eFC54U"
	hamCondTrowelRoom   = "dhKgeo"
	hamCondNoBrush      = "f2Mdf8"
	hamCondNoBrushRoom  = "KeYJKb"
	hamCondBrushRoom    = "5fNq2K"
	hamCondUncleanBrush = "qbL4Lo"
	hamCondUncleanRoom  = "FVoDCv"
	hamCondUncleanSpace = "5mdxLQ"
	hamCondNoTrowelAg   = "N8rI8b"
	hamCondNoBrushAg    = "LAyrwg"
	hamCondLostMace     = "XUDGNK"
	hamCondNoCoins      = "j-3x-s"
	hamCondHasCoins     = "F1JORu"
)

var (
	hamSixthIDs   = map[string]bool{"VUBFDh": true, "mehvOR": true, "wIvaR9": true, "thmn78": true, "RshbWX": true, "qizxJZ": true}
	hamAnotherIDs = map[string]bool{"drj_Ct": true, "EzyaLd": true, "8XmMFB": true, "FMhHwW": true, "MUqdG8": true, "7Bzulj": true}
	hamNoneIDs    = map[string]bool{"n_Z8Dm": true, "G9kn3b": true, "SbGs5Q": true, "C-Ng9o": true, "ByO6L6": true, "E3jGqc": true}
)

// Action step ids.
const (
	hamActionSphere     = "swS9lx"
	hamActionTeleport   = "Tp-DHz"
	hamActionReturn     = "Si-z0r"
	hamActionVillageEnd = "0MCjvB"
	hamActionKidnapEnd  = "oG2C9L"
	hamActionPayCoins   = "iF8XSH"
	hamActionReceive    = "DXR-dR"
	hamActionUntie      = "VcaIcO"
	hamActionTrainOpen  = "09Lek1"
	hamActionComplete   = "jiiizC"
)

type anotherSliceOfHAM struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu            sync.Mutex
	pendingHandIn map[*game.Player]*hamDigSpot
	armedReturn   map[*game.Player]bool
	tracked       map[*game.Player]map[string]*game.NPC
	patrolKeys    map[*game.Player]*int
	guardWatch    map[*game.Player]*int
	lastLine      map[*game.Player]string
	notified      map[*game.Player]bool
	maceHinted    map[*game.Player]bool
}

func (h *anotherSliceOfHAM) stage(p *game.Player) int { return h.quest.GetStage(p) }

func (h *anotherSliceOfHAM) setStage(p *game.Player, value int) {
	if h.stage(p) != value {
		h.quest.SetStage(p, value)
	}
}

func (h *anotherSliceOfHAM) dugSpots(p *game.Player) int { return p81Attr(p, hamAttrSpots) }
func (h *anotherSliceOfHAM) handedIn(p *game.Player) int { return p81Attr(p, hamAttrHandedIn) }
func (h *anotherSliceOfHAM) snipers(p *game.Player) int  { return p81Attr(p, hamAttrSnipers) }
func (h *anotherSliceOfHAM) escort(p *game.Player) int   { return p81Attr(p, hamAttrEscort) }
func (h *anotherSliceOfHAM) specialUsed(p *game.Player) bool {
	return p81Flag(p, hamAttrSpecial)
}
func (h *anotherSliceOfHAM) exposed(p *game.Player) bool { return p81Flag(p, hamAttrExposed) }
func (h *anotherSliceOfHAM) untied(p *game.Player) bool  { return p81Flag(p, hamAttrUntied) }
func (h *anotherSliceOfHAM) trainOpen(p *game.Player) bool {
	return p81Flag(p, hamAttrTrainOpen)
}
func (h *anotherSliceOfHAM) trainAgreed(p *game.Player) bool {
	return p81Flag(p, hamAttrTrainAgreed) || h.stage(p) >= hamStageStarted
}
func (h *anotherSliceOfHAM) inShowdown(p *game.Player) bool {
	stage := h.stage(p)
	return stage == hamStageRailway || (stage == hamStageTunnel && h.exposed(p))
}

func (h *anotherSliceOfHAM) deliveredSpots(p *game.Player) int {
	mask := p81Attr(p, hamAttrDelivered)
	if mask != 0 || h.handedIn(p) == 0 {
		return mask
	}
	count := h.handedIn(p)
	if count > len(hamDigSpots) {
		count = len(hamDigSpots)
	}
	legacy := 0
	for i := 0; i < count; i++ {
		legacy |= hamDigSpots[i].bit
	}
	return legacy
}

func hamHasTrowel(p *game.Player) bool { return p81Has(p, hamTrowelItem, 1) }
func hamHasBrush(p *game.Player) bool  { return p81Has(p, hamBrushItem, 1) }

func (h *anotherSliceOfHAM) heldCleanSpot(p *game.Player) *hamDigSpot {
	for i := range hamDigSpots {
		if p81Has(p, hamDigSpots[i].clean, 1) {
			return &hamDigSpots[i]
		}
	}
	return nil
}

func (h *anotherSliceOfHAM) heldDirtySpot(p *game.Player) *hamDigSpot {
	for i := range hamDigSpots {
		if p81Has(p, hamDigSpots[i].dirty, 1) {
			return &hamDigSpots[i]
		}
	}
	return nil
}

func hamEquippedMace(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == hamMaceItem
}

func hamHasMace(p *game.Player) bool {
	return p81Has(p, hamMaceItem, 1) || hamEquippedMace(p)
}

func (h *anotherSliceOfHAM) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAttack) >= 15 &&
		p.Skills().MaxLevel(game.SkillPrayer) >= 25 &&
		k132aQuestComplete(h.rt, p, "death_to_the_dorgeshuun") &&
		k132aQuestComplete(h.rt, p, "giant_dwarf") &&
		k132aQuestComplete(h.rt, p, "the_dig_site")
}

func (h *anotherSliceOfHAM) setZanikAtDig(p *game.Player, value bool) {
	p81SetFlag(p, hamAttrZanikAtDig, value)
	if sender := p81SenderOf(p); sender != nil {
		v := 0
		if value {
			v = 1
		}
		sender.SendVarbit(hamVarbitZanik, v)
	}
}

func (h *anotherSliceOfHAM) markMaceReceived(p *game.Player) {
	p81SetFlag(p, hamAttrMace, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(hamVarbitMace, 1)
	}
}

func (h *anotherSliceOfHAM) giveMace(p *game.Player) bool {
	if !hamHasMace(p) {
		if p.Inventory() != nil && p.Inventory().IsFull() {
			p.SendMessage("You need free inventory space for the ancient mace.")
			return false
		}
		p81Give(p, hamMaceItem, 1)
		if !hamHasMace(p) {
			return false
		}
	}
	h.markMaceReceived(p)
	return true
}

func (h *anotherSliceOfHAM) reclaimMace(p *game.Player) {
	if h.stage(p) < hamStageKidnapped || hamHasMace(p) {
		return
	}
	coins := 0
	if p.Inventory() != nil {
		coins = p.Inventory().GetAmount(hamCoinsItem)
	}
	if coins < hamReclaimCoins {
		return
	}
	if p.Inventory().IsFull() && coins != hamReclaimCoins {
		p.SendMessage("You need free inventory space for the ancient mace.")
		return
	}
	p81Delete(p, hamCoinsItem, hamReclaimCoins)
	if !h.giveMace(p) {
		p81Give(p, hamCoinsItem, hamReclaimCoins)
	}
}

func (h *anotherSliceOfHAM) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	spots, delivered := h.dugSpots(p), h.deliveredSpots(p)
	for i, spot := range hamDigSpots {
		value := 0
		if delivered>>i&1 == 1 {
			value = 2
		} else if spots>>i&1 == 1 {
			value = 1
		}
		sender.SendVarbit(spot.varbit, value)
	}
	for _, pair := range []struct {
		varbit int
		attr   string
	}{
		{hamVarbitZanik, hamAttrZanikAtDig},
		{hamVarbitMace, hamAttrMace},
		{hamVarbitHide, hamAttrHiding},
	} {
		value := 0
		if p81Flag(p, pair.attr) {
			value = 1
		}
		sender.SendVarbit(pair.varbit, value)
	}
}

// ---- tracked spawns ----

func (h *anotherSliceOfHAM) trackedNPC(p *game.Player, key string) *game.NPC {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tracked[p][key]
}

func (h *anotherSliceOfHAM) spawnTracked(p *game.Player, key string, id int, at game.Location) *game.NPC {
	if existing := h.trackedNPC(p, key); existing != nil && existing.IsRegistered() {
		return existing
	}
	npc := p81SpawnOwner(h.api, id, at, p)
	if npc != nil {
		h.mu.Lock()
		if h.tracked[p] == nil {
			h.tracked[p] = map[string]*game.NPC{}
		}
		h.tracked[p][key] = npc
		h.mu.Unlock()
	}
	return npc
}

func (h *anotherSliceOfHAM) despawnTracked(p *game.Player, key string) {
	h.mu.Lock()
	npc := h.tracked[p][key]
	delete(h.tracked[p], key)
	h.mu.Unlock()
	if npc != nil {
		h.api.RemoveNpc(npc)
	}
}

func (h *anotherSliceOfHAM) forgetTracked(p *game.Player, key string) {
	h.mu.Lock()
	delete(h.tracked[p], key)
	h.mu.Unlock()
}

func (h *anotherSliceOfHAM) spawnSnipers(p *game.Player) {
	if h.snipers(p)&1 != 0 {
		h.despawnTracked(p, "archer")
	} else {
		h.spawnTracked(p, "archer", hamArcherNPC, hamTowerTiles[0])
	}
	if h.snipers(p)&2 != 0 {
		h.despawnTracked(p, "mage")
	} else {
		h.spawnTracked(p, "mage", hamMageNPC, hamTowerTiles[1])
	}
}

func (h *anotherSliceOfHAM) returnToAmbush(p *game.Player) {
	p81Move(p, hamInstanceLanding)
	h.spawnSnipers(p)
	p.SendMessage("Kill the two H.A.M. members on the tower.")
}

func (h *anotherSliceOfHAM) spawnInstanceGenerals(p *game.Player) {
	h.spawnTracked(p, "wartface", hamWartfaceNPC, hamGeneralTiles[0])
	h.spawnTracked(p, "bentnoze", hamBentnozeNPC, hamGeneralTiles[1])
}

func (h *anotherSliceOfHAM) clearInstance(p *game.Player) {
	for _, key := range []string{"archer", "mage", "wartface", "bentnoze"} {
		h.despawnTracked(p, key)
	}
}

func (h *anotherSliceOfHAM) spawnTunnelNpcs(p *game.Player) {
	h.spawnTracked(p, "mossfists", hamMossNPC, hamSergeantTiles[0])
	h.spawnTracked(p, "slimetoes", hamSlimeNPC, hamSergeantTiles[1])
	first := h.spawnTracked(p, "guard-1", hamGuardNPC, hamGuardTiles[0])
	if p81Flag(p, hamAttrPatrol) && first != nil {
		p81MoveNPC(first, hamPassedTile)
	}
	h.spawnTracked(p, "guard-2", hamGuardNPC, hamGuardTiles[1])
	if !p81Flag(p, hamAttrGuardDead) {
		h.spawnTracked(p, "guard-3", hamGuardNPC, hamGuardTiles[2])
	}
	if p.GetAttribute(hamAttrEscort) == nil {
		p.SetAttribute(hamAttrEscort, 2)
	}
	if p81Flag(p, hamAttrEngaged) {
		h.engageGuard(p)
	} else {
		h.followSergeants(p)
	}
}

func (h *anotherSliceOfHAM) clearTunnel(p *game.Player) {
	h.cancelKey(h.patrolKeys, p)
	h.cancelKey(h.guardWatch, p)
	for _, key := range []string{"mossfists", "slimetoes", "guard-1", "guard-2", "guard-3"} {
		h.despawnTracked(p, key)
	}
}

func (h *anotherSliceOfHAM) cancelKey(m map[*game.Player]*int, p *game.Player) {
	h.mu.Lock()
	key := m[p]
	delete(m, p)
	h.mu.Unlock()
	if key != nil {
		if tasks := h.rt.taskManager(); tasks != nil {
			tasks.CancelTasks(key)
		}
	}
}

func (h *anotherSliceOfHAM) followSergeants(p *game.Player) {
	if p81Flag(p, hamAttrEngaged) {
		return
	}
	escort := h.escort(p)
	if npc := h.trackedNPC(p, "mossfists"); npc != nil {
		if escort == 2 {
			npc.SetFollowing(p)
		} else {
			npc.SetFollowing(nil)
		}
	}
	if npc := h.trackedNPC(p, "slimetoes"); npc != nil {
		if escort > 0 {
			npc.SetFollowing(p)
		} else {
			npc.SetFollowing(nil)
		}
	}
}

func (h *anotherSliceOfHAM) engageGuard(p *game.Player) {
	if p81Flag(p, hamAttrGuardDead) {
		return
	}
	guard := h.trackedNPC(p, "guard-3")
	key := "slimetoes"
	if h.escort(p) == 2 {
		key = "mossfists"
	}
	sergeant := h.trackedNPC(p, key)
	if guard == nil || sergeant == nil {
		return
	}
	p81MoveNPC(sergeant, hamSergeantFight)
	sergeant.SetMultiCombat(true)
	guard.SetMultiCombat(true)
	if sergeant.GetCombat() != nil {
		sergeant.GetCombat().Attack(&guard.Mobile)
	}
	if guard.GetCombat() != nil {
		guard.GetCombat().Attack(&sergeant.Mobile)
	}
	p81SetFlag(p, hamAttrEngaged, true)
	h.watchGuard(p, guard)
}

// watchGuard polls for the sergeant's kill: NpcDeathEvent
// only carries a player killer in Go (named seam).
func (h *anotherSliceOfHAM) watchGuard(p *game.Player, guard *game.NPC) {
	h.mu.Lock()
	if h.guardWatch[p] != nil {
		h.mu.Unlock()
		return
	}
	key := new(int)
	h.guardWatch[p] = key
	h.mu.Unlock()
	var tick func()
	tick = func() {
		h.mu.Lock()
		current := h.guardWatch[p] == key
		h.mu.Unlock()
		if !current {
			return
		}
		if h.trackedNPC(p, "guard-3") != guard || p81Flag(p, hamAttrGuardDead) {
			h.mu.Lock()
			delete(h.guardWatch, p)
			h.mu.Unlock()
			return
		}
		if !guard.IsRegistered() || guard.CurrentHitpoints() <= 0 {
			p81SetFlag(p, hamAttrGuardDead, true)
			h.forgetTracked(p, "guard-3")
			h.mu.Lock()
			delete(h.guardWatch, p)
			h.mu.Unlock()
			return
		}
		h.rt.p81Later(key, 1, tick)
	}
	h.rt.p81Later(key, 1, tick)
}

func (h *anotherSliceOfHAM) hideBehindCrate(p *game.Player) {
	if h.stage(p) != hamStageTunnel {
		return
	}
	p81Move(p, hamHidingTile)
	p81SetFlag(p, hamAttrHiding, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(hamVarbitHide, 1)
	}
	h.mu.Lock()
	patrolling := h.patrolKeys[p] != nil
	h.mu.Unlock()
	if p81Flag(p, hamAttrPatrol) || patrolling {
		return
	}
	key := new(int)
	h.mu.Lock()
	h.patrolKeys[p] = key
	h.mu.Unlock()
	// shortcut: this patrol checkpoint takes two ticks;
	// calibrate its traversal from a live capture.
	h.rt.p81Later(key, 2, func() {
		h.mu.Lock()
		if h.patrolKeys[p] != key {
			h.mu.Unlock()
			return
		}
		delete(h.patrolKeys, p)
		h.mu.Unlock()
		if !p.IsRegistered() || h.stage(p) != hamStageTunnel ||
			!p81Flag(p, hamAttrHiding) || p.Location() != hamHidingTile {
			return
		}
		if guard := h.trackedNPC(p, "guard-1"); guard != nil {
			p81MoveNPC(guard, hamPassedTile)
		}
		p81SetFlag(p, hamAttrPatrol, true)
	})
}

func (h *anotherSliceOfHAM) caughtInTunnel(p *game.Player, variant string) {
	h.clearTunnel(p)
	for _, attr := range []string{hamAttrHiding, hamAttrPatrol, hamAttrEngaged, hamAttrGuardDead} {
		p81SetFlag(p, attr, false)
	}
	p.SetAttribute(hamAttrEscort, 2)
	p81SetFlag(p, hamAttrSeparated, false)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(hamVarbitHide, 0)
	}
	h.rt.startTranscript(p, hamGuardNPC, hamPage, variant, nil)
	p81Move(p, hamCaveLanding)
	h.mu.Lock()
	h.armedReturn[p] = true
	h.mu.Unlock()
}

func (h *anotherSliceOfHAM) spawnSigmund(p *game.Player) {
	h.spawnTracked(p, "sigmund", hamSigmundNPC, hamSigmundTile)
}

func (h *anotherSliceOfHAM) spawnOldak(p *game.Player) {
	h.spawnTracked(p, "oldak", hamOldakNPC, hamOldakTile)
}

// ---- Talk-to handlers (true claims, false falls through) ----

func (h *anotherSliceOfHAM) play(p *game.Player, npcID int, variant string, npc *game.NPC) bool {
	h.rt.startTranscript(p, npcID, hamPage, variant, npc)
	return true
}

func (h *anotherSliceOfHAM) talkUrTag(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !hamUrTagNPCs[event.NpcID] {
		return false
	}
	p, stage := event.Player, h.stage(event.Player)
	switch {
	case stage == 0:
		if !h.meetsRequirements(p) {
			return false
		}
		return h.play(p, event.NpcID, "starting-off-talking-to-ur-tag-or-ambassador-alivjar", event.NPC)
	case stage < hamStageArtefacts:
		return h.play(p, event.NpcID, "starting-off-talking-to-ambassador-alvijar-talking-to-ur-tag-after-starting-the-quest", event.NPC)
	default:
		return h.play(p, event.NpcID, "the-goblin-scribe-talking-to-ur-tag", event.NPC)
	}
}

func (h *anotherSliceOfHAM) talkAlvijar(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hamAlvijarNPC {
		return false
	}
	p, stage := event.Player, h.stage(event.Player)
	switch {
	case stage == 0:
		if !h.meetsRequirements(p) {
			return false
		}
		return h.play(p, event.NpcID, "starting-off-talking-to-ur-tag-or-ambassador-alivjar", event.NPC)
	case stage < hamStageArtefacts:
		return h.play(p, event.NpcID, "starting-off-talking-to-ambassador-alvijar-talking-to-ambassador-alvijar-after-starting-the-quest", event.NPC)
	case stage >= hamStageKidnapped && stage < hamStageComplete:
		return h.play(p, event.NpcID, "upon-defeating-the-two-h-a-m-members-talking-to-ambassador-alvijar", event.NPC)
	default:
		return h.play(p, event.NpcID, "the-goblin-scribe-talking-to-ambassador-alvijar", event.NPC)
	}
}

func (h *anotherSliceOfHAM) talkTegdak(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hamTegdakNPC {
		return false
	}
	p, stage := event.Player, h.stage(event.Player)
	switch stage {
	case 0:
		return false
	case hamStageStarted:
		return h.play(p, event.NpcID, "the-archaeological-dig-talking-to-tegdak", event.NPC)
	case hamStageDigging:
		if clean := h.heldCleanSpot(p); clean != nil {
			h.mu.Lock()
			h.pendingHandIn[p] = clean
			h.mu.Unlock()
			return h.play(p, event.NpcID, "the-archaeological-dig-talking-to-tegdak-with-an-artefact", event.NPC)
		}
		h.mu.Lock()
		delete(h.pendingHandIn, p)
		h.mu.Unlock()
		if h.heldDirtySpot(p) != nil {
			return h.play(p, event.NpcID, "the-archaeological-dig-talking-to-tegdak-with-an-unclean-artefact", event.NPC)
		}
		if h.handedIn(p) > 0 {
			return h.play(p, event.NpcID, "the-archaeological-dig-talking-to-tegdak-with-an-artefact-talking-to-tegdak-without-any-artefacts-and-delivering-at-least-one", event.NPC)
		}
		return h.play(p, event.NpcID, "the-archaeological-dig-talking-to-tegdak-talking-to-tegdak-without-any-artefacts-and-not-delivering-any-before", event.NPC)
	case hamStageArtefacts:
		return h.play(p, event.NpcID, "the-archaeological-dig-talking-to-tegdak-after-handing-in-all-six-artefacts", event.NPC)
	default:
		return h.play(p, event.NpcID, "the-goblin-scribe-talking-to-tegdak", event.NPC)
	}
}

func (h *anotherSliceOfHAM) talkZanik(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hamZanikNPC {
		return false
	}
	stage := h.stage(event.Player)
	if stage == hamStageArtefacts {
		return h.play(event.Player, event.NpcID, "the-goblin-scribe-talking-to-zanik", event.NPC)
	}
	if stage >= hamStageScribe && stage < hamStageVillage {
		return h.play(event.Player, event.NpcID, "the-goblin-scribe-talking-to-zanik-2", event.NPC)
	}
	return false
}

func (h *anotherSliceOfHAM) talkScribe(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hamScribeNPC {
		return false
	}
	switch h.stage(event.Player) {
	case hamStageArtefacts:
		return h.play(event.Player, event.NpcID, "the-goblin-scribe-talking-to-the-goblin-scribe-with-zanik", event.NPC)
	case hamStageScribe:
		return h.play(event.Player, event.NpcID, "the-goblin-scribe-talking-to-the-goblin-scribe-with-zanik-talking-to-the-goblin-scribe-again", event.NPC)
	}
	return false
}

func (h *anotherSliceOfHAM) talkOldak(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hamOldakNPC {
		return false
	}
	stage := h.stage(event.Player)
	if stage == hamStageScribe {
		return h.play(event.Player, event.NpcID, "talking-to-oldak", event.NPC)
	}
	if stage >= hamStageVillage && stage <= hamStageSnipers {
		return h.play(event.Player, event.NpcID, "talking-to-oldak-returning-to-oldak-again", event.NPC)
	}
	return false
}

func (h *anotherSliceOfHAM) talkBuilder(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !hamBuilderNPCs[event.NpcID] {
		return false
	}
	return h.play(event.Player, event.NpcID, "the-archaeological-dig-the-builders", event.NPC)
}

func (h *anotherSliceOfHAM) talkGeneral(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !hamGeneralNPCs[event.NpcID] {
		return false
	}
	p, stage := event.Player, h.stage(event.Player)
	switch {
	case stage == hamStageVillage:
		p81Move(p, hamInstanceLanding)
		return h.play(p, event.NpcID, "the-goblin-generals", event.NPC)
	case stage == hamStageAmbush:
		h.returnToAmbush(p)
		return true
	case stage == hamStageSnipers:
		return h.play(p, event.NpcID, "upon-defeating-the-two-h-a-m-members", event.NPC)
	case stage >= hamStageKidnapped:
		return h.play(p, event.NpcID, "upon-defeating-the-two-h-a-m-members-talking-to-the-generals", event.NPC)
	}
	return false
}

func (h *anotherSliceOfHAM) talkSergeant(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !hamSergeantNPCs[event.NpcID] {
		return false
	}
	p, stage := event.Player, h.stage(event.Player)
	if stage == hamStageKidnapped {
		return h.play(p, event.NpcID, "talking-to-the-sergeants-in-the-lumbridge-swamp", event.NPC)
	}
	if stage != hamStageTunnel {
		return false
	}
	at := p.Location()
	if at.Y >= 9000 {
		return h.play(p, event.NpcID, "talking-to-the-sergeants-in-the-lumbridge-swamp-talking-to-the-sergeants-in-the-lumbridge-swamp-caves", event.NPC)
	}
	if at.X < 2600 && at.Y < 6000 {
		if p81Flag(p, hamAttrEngaged) {
			return h.play(p, event.NpcID, "the-distraction-talking-to-either-of-the-sergeants-while-they-are-fighting-the-guards", event.NPC)
		}
		if p81Flag(p, hamAttrSeparated) {
			return h.play(p, event.NpcID, "the-under-underground-coordinating-with-the-sergeants-with-one-sergeant", event.NPC)
		}
		return h.play(p, event.NpcID, "the-under-underground-coordinating-with-the-sergeants-with-both-sergeants", event.NPC)
	}
	return h.play(p, event.NpcID, "talking-to-the-sergeants-in-the-lumbridge-swamp-talking-to-the-sergeants-on-the-surface-after-talking-to-them-in-the-cave", event.NPC)
}

func (h *anotherSliceOfHAM) talkSigmund(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hamSigmundNPC {
		return false
	}
	p, stage := event.Player, h.stage(event.Player)
	if stage != hamStageTunnel && stage != hamStageRailway {
		return false
	}
	if !h.exposed(p) {
		p81SetFlag(p, hamAttrExposed, true)
		return h.play(p, event.NpcID, "climbing-down-to-the-railway", event.NPC)
	}
	if !h.specialUsed(p) {
		p.SendMessage("Sigmund is protected by Saradomin. Use the ancient mace's special attack to break his prayer.")
		return true
	}
	p.SendMessage("Sigmund is beaten. Untie Zanik before the train arrives.")
	return true
}

func (h *anotherSliceOfHAM) talkHamMember(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != hamArcherNPC && event.NpcID != hamMageNPC) {
		return false
	}
	stage := h.stage(event.Player)
	if stage != hamStageAmbush && stage != hamStageSnipers {
		return false
	}
	event.Player.SendMessage("The H.A.M. member is too busy fighting the goblins to talk.")
	return true
}

// ---- conditions ----

func (h *anotherSliceOfHAM) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	full := p.Inventory() != nil && p.Inventory().IsFull()
	switch event.StepID {
	case hamCondRequirements:
		if !hamUrTagNPCs[event.NpcID] && event.NpcID != hamAlvijarNPC {
			return nil
		}
		return p81Answer(!h.meetsRequirements(p))
	case hamCondNoTrowel, hamCondNoTrowelAg:
		if event.NpcID != hamTegdakNPC {
			return nil
		}
		return p81Answer(!hamHasTrowel(p))
	case hamCondNoBrush, hamCondNoBrushAg, hamCondUncleanBrush:
		if event.NpcID != hamTegdakNPC {
			return nil
		}
		return p81Answer(!hamHasBrush(p))
	case hamCondNoTrowelRoom, hamCondNoBrushRoom, hamCondUncleanRoom:
		if event.NpcID != hamTegdakNPC {
			return nil
		}
		return p81Answer(full)
	case hamCondTrowelRoom, hamCondBrushRoom, hamCondUncleanSpace:
		if event.NpcID != hamTegdakNPC {
			return nil
		}
		return p81Answer(!full)
	case hamCondLostMace:
		if !hamGeneralNPCs[event.NpcID] {
			return nil
		}
		return p81Answer(!hamHasMace(p))
	case hamCondNoCoins:
		if !hamGeneralNPCs[event.NpcID] {
			return nil
		}
		return p81Answer(!p81Has(p, hamCoinsItem, hamReclaimCoins))
	case hamCondHasCoins:
		if !hamGeneralNPCs[event.NpcID] {
			return nil
		}
		return p81Answer(p81Has(p, hamCoinsItem, hamReclaimCoins))
	}
	if event.NpcID != hamTegdakNPC {
		return nil
	}
	if hamSixthIDs[event.StepID] {
		return p81Answer(h.handedIn(p) >= len(hamDigSpots))
	}
	if hamAnotherIDs[event.StepID] {
		return p81Answer(false)
	}
	if hamNoneIDs[event.StepID] {
		return p81Answer(true)
	}
	if spot := hamSpotByCondition(event.StepID); spot != nil {
		h.mu.Lock()
		pending := h.pendingHandIn[p]
		h.mu.Unlock()
		return p81Answer(pending != nil && pending.conditionID == event.StepID)
	}
	return nil
}

func (h *anotherSliceOfHAM) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != hamTegdakNPC || h.stage(event.Player) != hamStageDigging {
		return
	}
	p := event.Player
	switch event.StepID {
	case hamCondTrowelRoom:
		if !hamHasTrowel(p) {
			p81Give(p, hamTrowelItem, 1)
		}
		return
	case hamCondBrushRoom, hamCondUncleanSpace:
		if !hamHasBrush(p) {
			p81Give(p, hamBrushItem, 1)
		}
		return
	}
	if hamSixthIDs[event.StepID] {
		if h.handedIn(p) < len(hamDigSpots) {
			return
		}
		h.setZanikAtDig(p, true)
		h.setStage(p, hamStageArtefacts)
		return
	}
	spot := hamSpotByCondition(event.StepID)
	if spot == nil {
		return
	}
	h.mu.Lock()
	pending := h.pendingHandIn[p]
	if pending != nil && pending.conditionID == event.StepID {
		delete(h.pendingHandIn, p)
	} else {
		pending = nil
	}
	h.mu.Unlock()
	if pending != nil && p81Has(p, spot.clean, 1) {
		delivered, count := h.deliveredSpots(p), h.handedIn(p)
		p81Delete(p, spot.clean, 1)
		p.SetAttribute(hamAttrHandedIn, count+1)
		p.SetAttribute(hamAttrDelivered, delivered|spot.bit)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(spot.varbit, 2)
		}
	}
}

// ---- transcript hooks ----

func (h *anotherSliceOfHAM) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != hamStartHook {
		return
	}
	if !hamUrTagNPCs[event.NPCID] && event.NPCID != hamAlvijarNPC {
		return
	}
	p := event.Player
	if !h.meetsRequirements(p) {
		return
	}
	if h.stage(p) == 0 {
		h.setStage(p, hamStageStarted)
		p81SetFlag(p, hamAttrTrainAgreed, true)
		p81SetFlag(p, hamAttrExposed, false)
		p81SetFlag(p, hamAttrUntied, false)
		p81SetFlag(p, hamAttrTrainOpen, false)
	}
}

func (h *anotherSliceOfHAM) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, h.stage(event.Player)
	switch event.StepID {
	case hamActionSphere:
		if event.NPCID != hamOldakNPC || stage != hamStageScribe {
			return
		}
		if !p81Has(p, hamSphereItem, 1) {
			p81Give(p, hamSphereItem, 1)
		}
	case hamActionTeleport:
		if event.NPCID != hamOldakNPC || stage != hamStageScribe {
			return
		}
		p81Delete(p, hamSphereItem, 1)
		h.setZanikAtDig(p, false)
		p81Move(p, hamVillageLanding)
		h.setStage(p, hamStageVillage)
	case hamActionReturn:
		if event.NPCID != hamOldakNPC || stage < hamStageVillage || stage >= hamStageKidnapped {
			return
		}
		p81Move(p, hamVillageLanding)
	case hamActionVillageEnd:
		if !hamGeneralNPCs[event.NPCID] || stage != hamStageVillage {
			return
		}
		h.setStage(p, hamStageAmbush)
		h.spawnSnipers(p)
		p.SendMessage("Kill the two H.A.M. members on the tower.")
	case hamActionKidnapEnd:
		if !hamGeneralNPCs[event.NPCID] || stage != hamStageSnipers {
			return
		}
		if !h.giveMace(p) {
			return
		}
		h.setStage(p, hamStageKidnapped)
		h.clearInstance(p)
		p81Move(p, hamVillageLanding)
		p.SendMessage("The generals sent two sergeants to the Lumbridge Swamp Caves.")
	case hamActionPayCoins:
		if !hamGeneralNPCs[event.NPCID] || stage < hamStageKidnapped || stage >= hamStageComplete {
			return
		}
		h.reclaimMace(p)
	case hamActionReceive:
		// Pay-coins already delivered it atomically.
		return
	case hamActionUntie:
		if event.NPCID != hamSigmundNPC || stage != hamStageRailway {
			return
		}
		if !h.exposed(p) || !h.specialUsed(p) {
			event.Handled = true
			p.SendMessage("Sigmund still holds Zanik. Defeat him first.")
			return
		}
		p81SetFlag(p, hamAttrUntied, true)
	case hamActionTrainOpen:
		if event.NPCID != hamSigmundNPC || stage != hamStageRailway || !h.untied(p) {
			return
		}
		p81SetFlag(p, hamAttrTrainOpen, true)
	case hamActionComplete:
		if event.NPCID != hamSigmundNPC {
			return
		}
		event.Handled = true
		if stage != hamStageRailway || !h.trainAgreed(p) || !h.exposed(p) ||
			!h.specialUsed(p) || !h.untied(p) || !h.trainOpen(p) {
			p.SendMessage("You still have to defeat Sigmund and untie Zanik before the train arrives.")
			return
		}
		if !h.quest.IsComplete(p) {
			h.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (h *anotherSliceOfHAM) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.NPCID == hamTegdakNPC && strings.HasPrefix(event.Text, "Here, take this trowel"):
		if h.stage(p) != hamStageStarted {
			return
		}
		if !hamHasTrowel(p) {
			p81Give(p, hamTrowelItem, 1)
		}
		if !hamHasBrush(p) {
			p81Give(p, hamBrushItem, 1)
		}
		h.setStage(p, hamStageDigging)
	case event.NPCID == hamScribeNPC && strings.HasPrefix(event.Text, "I'd rather not travel"):
		if h.stage(p) == hamStageArtefacts {
			h.setStage(p, hamStageScribe)
		}
	case hamSergeantNPCs[event.NPCID] && strings.HasPrefix(event.Text, "Grubfoot say pink robe man"):
		if h.stage(p) == hamStageKidnapped {
			h.setStage(p, hamStageTunnel)
		}
	}
}

func (h *anotherSliceOfHAM) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !hamSergeantNPCs[event.NPCID] {
		return
	}
	p := event.Player
	if stage := h.stage(p); stage < hamStageKidnapped || stage > hamStageTunnel {
		return
	}
	switch event.Option {
	case "Both of you follow me":
		p.SetAttribute(hamAttrEscort, 2)
		p81SetFlag(p, hamAttrSeparated, false)
	case "One of you wait here":
		p.SetAttribute(hamAttrEscort, 1)
		p81SetFlag(p, hamAttrSeparated, true)
	case "Both of you wait here":
		p.SetAttribute(hamAttrEscort, 0)
		p81SetFlag(p, hamAttrSeparated, true)
	case "Wait here":
		p.SetAttribute(hamAttrEscort, 0)
	case "Follow me":
		p.SetAttribute(hamAttrEscort, 1)
	default:
		return
	}
	h.followSergeants(p)
}

// ---- digging / cleaning / items ----

func (h *anotherSliceOfHAM) digSpot(p *game.Player, spot *hamDigSpot) {
	if h.stage(p) != hamStageDigging {
		return
	}
	if h.dugSpots(p)&spot.bit != 0 {
		p.SendMessage("There is nothing more to dig here.")
		return
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("You need more inventory space to store the artefact.")
		return
	}
	p.SetAttribute(hamAttrSpots, h.dugSpots(p)|spot.bit)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(spot.varbit, 1)
	}
	p81Give(p, spot.dirty, 1)
	h.rt.startTranscript(p, hamTegdakNPC, hamPage,
		"the-archaeological-dig-digging-up-an-artefact", nil)
}

func (h *anotherSliceOfHAM) cleanArtefact(p *game.Player, spot *hamDigSpot) {
	if h.stage(p) < hamStageDigging {
		return
	}
	if !hamHasBrush(p) {
		h.rt.startTranscript(p, hamTegdakNPC, hamPage,
			"the-archaeological-dig-attempting-to-clean-an-artefact-without-a-brush", nil)
		return
	}
	if !p81Has(p, spot.dirty, 1) {
		return
	}
	p81Delete(p, spot.dirty, 1)
	p81Give(p, spot.clean, 1)
	h.rt.startTranscript(p, hamTegdakNPC, hamPage,
		"the-archaeological-dig-cleaning-an-artefact-on-the-specimen-table", nil)
}

func (h *anotherSliceOfHAM) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID == hamTrowelItem {
		spot := hamSpotByObject(event.ObjectID)
		if spot == nil {
			return
		}
		event.Handled = true
		h.digSpot(event.Player, spot)
		return
	}
	if !hamTableObjs[event.ObjectID] {
		return
	}
	spot := hamSpotByDirty(event.ItemID)
	if spot == nil {
		return
	}
	event.Handled = true
	h.cleanArtefact(event.Player, spot)
}

func (h *anotherSliceOfHAM) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil ||
		event.NpcID != hamTegdakNPC || h.stage(event.Player) != hamStageDigging {
		return
	}
	if event.ItemID == hamTrowelItem || event.ItemID == hamBrushItem ||
		hamSpotByDirty(event.ItemID) != nil || hamSpotByClean(event.ItemID) != nil {
		return
	}
	event.Handled = true
	h.rt.startTranscript(event.Player, event.NpcID, hamPage,
		"the-archaeological-dig-using-an-item-that-isn-t-an-artefact-on-tegdak", event.Target)
}

func (h *anotherSliceOfHAM) handleItemDrop(event *plugins.ItemDropEvent) {
	if event == nil || event.Player == nil {
		return
	}
	spot := hamSpotByDirty(event.ItemID)
	if spot == nil {
		spot = hamSpotByClean(event.ItemID)
	}
	if spot == nil || h.stage(event.Player) != hamStageDigging {
		return
	}
	p := event.Player
	event.Handled = true
	event.DropToGround = false
	if p81Has(p, event.ItemID, 1) {
		p81Delete(p, event.ItemID, 1)
	}
	p.SetAttribute(hamAttrSpots, h.dugSpots(p)&^spot.bit)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(spot.varbit, 0)
	}
	h.rt.startTranscript(p, hamTegdakNPC, hamPage,
		"the-archaeological-dig-dropping-an-artefact", nil)
}

func (h *anotherSliceOfHAM) describeTeleports(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := req["list"].([]any)
	req["list"] = append(list, map[string]any{
		"path":     []string{"Items", "Goblin village sphere"},
		"key":      "goblin-village",
		"name":     "Goblin Village (Another Slice of H.A.M. route)",
		"location": hamVillageLanding,
	})
}

func (h *anotherSliceOfHAM) breakSphere(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if h.stage(p) != hamStageScribe || !p81Has(p, hamSphereItem, 1) {
		return false
	}
	if !game.CheckTeleportReqs(p, hamVillageLanding, 20, "") {
		return true
	}
	game.ConfirmTeleport(p, hamVillageLanding, func(item *game.Item) {
		p81Delete(p, hamSphereItem, 1)
		h.setZanikAtDig(p, false)
		h.setStage(p, hamStageVillage)
		game.Teleport(p, hamVillageLanding, game.TeleportTypeNormal, nil, func() {
			p.SendMessage("The sphere shatters, carrying you and Zanik to the Goblin Village.")
		})
	}, 20, game.TeleportConfirmOptions{})
	return true
}

func (h *anotherSliceOfHAM) wieldMace(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if h.stage(p) < hamStageKidnapped {
		return false
	}
	h.mu.Lock()
	hinted := h.maceHinted[p]
	if h.inShowdown(p) && !h.specialUsed(p) && !hinted {
		h.maceHinted[p] = true
	}
	h.mu.Unlock()
	if h.inShowdown(p) && !h.specialUsed(p) && !hinted {
		p.SendMessage("The ancient mace's special attack can strip Sigmund's prayer protection.")
	}
	return false
}

// ---- fight and tunnel ----

func (h *anotherSliceOfHAM) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	// Guard killed by a sergeant: no player killer; the
	// watchGuard poll owns that transition.
	if event.NpcID == hamGuardNPC {
		owner := event.NPC.Owner()
		if owner == nil || h.stage(owner) != hamStageTunnel ||
			h.trackedNPC(owner, "guard-3") != event.NPC {
			return
		}
		// A player kill does not count upstream either.
		return
	}
	p := event.Killer
	if p == nil {
		return
	}
	switch event.NpcID {
	case hamArcherNPC, hamMageNPC:
		h.handleSniperDeath(p, event.NpcID)
	case hamSigmundNPC:
		h.handleSigmundDeath(p)
	}
}

func (h *anotherSliceOfHAM) handleSniperDeath(p *game.Player, npcID int) {
	if h.stage(p) != hamStageAmbush {
		return
	}
	bit, key := 2, "mage"
	if npcID == hamArcherNPC {
		bit, key = 1, "archer"
	}
	p.SetAttribute(hamAttrSnipers, h.snipers(p)|bit)
	h.forgetTracked(p, key)
	if h.snipers(p) == 3 {
		h.setStage(p, hamStageSnipers)
		h.spawnInstanceGenerals(p)
		p.SendMessage("The H.A.M. members are dead. Talk to the generals.")
	}
}

func (h *anotherSliceOfHAM) handleSigmundDeath(p *game.Player) {
	stage := h.stage(p)
	if stage != hamStageTunnel && stage != hamStageRailway {
		return
	}
	if !h.specialUsed(p) {
		h.forgetTracked(p, "sigmund")
		h.spawnSigmund(p)
		p.SendMessage("Sigmund's prayer protects him. Use the ancient mace's special attack.")
		return
	}
	h.forgetTracked(p, "sigmund")
	h.rt.startTranscript(p, hamSigmundNPC, hamPage, "defeating-sigmund", nil)
}

func hamIsMaceSpecial(event *plugins.CombatHitDamageEvent) bool {
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil || hit.CombatMethod() == nil {
		return false
	}
	special := game.CombatSpecialByID(hamMaceSpecialID)
	if special == nil || special.Method == nil {
		return false // fail closed: see file header
	}
	return hit.CombatMethod() == special.Method
}

func (h *anotherSliceOfHAM) showProtectionLine(p *game.Player, combatType plugins.CombatType) {
	style := "melee"
	switch combatType {
	case plugins.CombatTypeMagic:
		style = "magic"
	case plugins.CombatTypeRanged:
		style = "ranged"
	}
	h.mu.Lock()
	if h.lastLine[p] == style {
		h.mu.Unlock()
		return
	}
	h.lastLine[p] = style
	h.mu.Unlock()
	h.rt.startTranscript(p, hamSigmundNPC, hamPage,
		"climbing-down-to-the-railway-if-sigmund-is-attacked-with-"+style, nil)
}

func (h *anotherSliceOfHAM) handleSigmundHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil || npc.ContentID() != hamSigmundNPC {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil {
		return
	}
	zero := func() {
		if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
			damage.SetDamage(0)
		}
	}
	stage := h.stage(p)
	if stage != hamStageTunnel && stage != hamStageRailway {
		zero()
		return
	}
	if !h.exposed(p) {
		zero()
		p.SendMessage("Sigmund is protected by Saradomin. Confront him first.")
		return
	}
	if h.specialUsed(p) {
		return
	}
	if !hamIsMaceSpecial(event) {
		zero()
		h.mu.Lock()
		notified := h.notified[p]
		h.notified[p] = true
		h.mu.Unlock()
		if !notified {
			p.SendMessage("Sigmund's prayer absorbs the blow. Use the ancient mace's special attack.")
		}
		h.showProtectionLine(p, event.CombatType)
		return
	}
	if !event.Accurate {
		return
	}
	p81SetFlag(p, hamAttrSpecial, true)
	h.setStage(p, hamStageRailway)
	h.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			h.rt.startTranscript(p, hamSigmundNPC, hamPage,
				"attacking-him-with-the-ancient-mace-special", nil)
		}
	})
}

func (h *anotherSliceOfHAM) enterTunnel(p *game.Player) {
	p81Move(p, hamTunnelLanding)
	if h.stage(p) == hamStageTunnel && !h.exposed(p) {
		h.spawnTunnelNpcs(p)
	}
	h.rt.startTranscript(p, hamGuardNPC, hamPage, "the-under-underground", nil)
}

func (h *anotherSliceOfHAM) handleCaveZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if stage := h.stage(p); stage < hamStageTunnel || stage > hamStageRailway {
		return
	}
	h.mu.Lock()
	armed := h.armedReturn[p]
	delete(h.armedReturn, p)
	h.mu.Unlock()
	if armed {
		return
	}
	h.enterTunnel(p)
}

func (h *anotherSliceOfHAM) handleGuardZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if h.stage(p) != hamStageTunnel || h.exposed(p) {
		return
	}
	at := p.Location()
	if at.Y >= 9000 {
		return
	}
	if p81Flag(p, hamAttrHiding) && at == hamHidingTile {
		return
	}
	p81SetFlag(p, hamAttrHiding, false)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(hamVarbitHide, 0)
	}
	if p81Flag(p, hamAttrPatrol) && h.escort(p) > 0 {
		if !p81Flag(p, hamAttrEngaged) {
			h.engageGuard(p)
			h.rt.startTranscript(p, hamGuardNPC, hamPage,
				"the-distraction-guards-engaging-in-combat-with-the-sergeants", nil)
		}
		return
	}
	h.caughtInTunnel(p, "the-distraction-if-the-guards-spot-the-player")
}

func (h *anotherSliceOfHAM) descendToRailway(p *game.Player) {
	if h.inShowdown(p) {
		p81Move(p, hamRailwayLanding)
		p81SetFlag(p, hamAttrExposed, true)
		if p.GetAttribute(hamAttrUntied) == nil {
			p81SetFlag(p, hamAttrUntied, false)
		}
		if p.GetAttribute(hamAttrTrainOpen) == nil {
			p81SetFlag(p, hamAttrTrainOpen, false)
		}
		h.spawnSigmund(p)
		return
	}
	if h.stage(p) != hamStageTunnel {
		return
	}
	if !p81Flag(p, hamAttrEngaged) && !p81Flag(p, hamAttrGuardDead) {
		h.caughtInTunnel(p, "the-distraction-if-the-guard-at-the-end-spots-the-player")
		return
	}
	h.clearTunnel(p)
	p81Move(p, hamRailwayLanding)
	p81SetFlag(p, hamAttrExposed, true)
	p81SetFlag(p, hamAttrUntied, false)
	p81SetFlag(p, hamAttrTrainOpen, false)
	h.spawnSigmund(p)
	h.rt.startTranscript(p, hamSigmundNPC, hamPage, "climbing-down-to-the-railway", nil)
}

func (h *anotherSliceOfHAM) handleUntie(p *game.Player) {
	sigmund := h.trackedNPC(p, "sigmund")
	if sigmund != nil && sigmund.CurrentHitpoints() > 0 && sigmund.IsRegistered() {
		h.rt.startTranscript(p, hamSigmundNPC, hamPage,
			"climbing-down-to-the-railway-attempting-to-untie-zanik-during-the-fight", nil)
		hp := p.Skills().CurrentLevel(game.SkillHitpoints) - 10
		if hp < 1 {
			hp = 1
		}
		p.Skills().SetCurrentLevel(game.SkillHitpoints, hp, true)
		return
	}
	h.rt.startTranscriptSelect(p, hamSigmundNPC, hamPage, "defeating-sigmund", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i, step := range steps {
				if step.ID == hamActionUntie {
					return steps[i:]
				}
			}
			return steps
		})
}

// ---- objects and ladders ----

func (h *anotherSliceOfHAM) enterStation(p *game.Player) {
	stage := h.stage(p)
	if stage >= hamStageKidnapped && stage < hamStageComplete {
		h.rt.startTranscript(p, 2315, hamPage,
			"upon-defeating-the-two-h-a-m-members-attempting-to-enter-the-rail-station-via-dorgesh-kaan", nil)
		return
	}
	p81Move(p, hamStationLanding)
}

func (h *anotherSliceOfHAM) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case hamCrateObj:
		if h.stage(p) == hamStageTunnel {
			event.Handled = true
			h.hideBehindCrate(p)
		}
	case hamDoorCityObj:
		stage := h.stage(p)
		if stage == 0 || stage >= hamStageComplete {
			return
		}
		event.Handled = true
		h.enterStation(p)
	case hamDoorGoblinObj:
		if event.Location.X == 2489 && event.Location.Y == 5536 {
			return
		}
		event.Handled = true
		if p.Location().X < 2600 {
			p81Move(p, hamCityLanding)
		} else {
			p81Move(p, hamStationLanding)
		}
	case hamDoorDwarfObj, hamDoorFarObj:
		return // LocTeleports owns these exits
	case hamTiedZanikObj:
		event.Handled = true
		if stage := h.stage(p); stage == hamStageTunnel || stage == hamStageRailway {
			h.handleUntie(p)
		}
	}
}

func (h *anotherSliceOfHAM) handleLadders(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	p, objectID := request.Player, request.ObjectID
	claim := func() { request.Handled = true }
	switch objectID {
	case hamLadderCavesObj:
		if h.stage(p) < hamStageTunnel {
			return
		}
		claim()
		p81Move(p, hamCaveLanding)
		h.mu.Lock()
		h.armedReturn[p] = true
		h.mu.Unlock()
	case hamLadderRailObj:
		if stage := h.stage(p); stage < hamStageTunnel || stage > hamStageRailway {
			return
		}
		claim()
		h.descendToRailway(p)
	case hamLadderUpObj:
		claim()
		p81Move(p, hamTowerLanding)
	case hamLadderDownObj:
		claim()
		p81Move(p, hamInstanceLanding)
	case hamLadderTrainObj:
		if h.stage(p) < hamStageRailway && !h.inShowdown(p) {
			return
		}
		claim()
		p81Move(p, hamStationBottom)
	}
}

// ---- login / journal / registration ----

func (h *anotherSliceOfHAM) migrateLegacyStage(p *game.Player) {
	stage := h.stage(p)
	if stage == hamStageAmbush && h.snipers(p) == 3 {
		h.setStage(p, hamStageSnipers)
	} else if stage == hamStageRailway && !h.specialUsed(p) {
		h.setStage(p, hamStageTunnel)
	}
}

func (h *anotherSliceOfHAM) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	p := event.Player
	h.migrateLegacyStage(p)
	h.syncVarbits(p)
	h.rt.refreshQuestList(p, false)
	h.spawnOldak(p)
	stage := h.stage(p)
	if stage == hamStageAmbush {
		h.spawnSnipers(p)
	}
	if stage == hamStageSnipers {
		h.spawnInstanceGenerals(p)
	}
	at := p.Location()
	if stage == hamStageTunnel && !h.exposed(p) &&
		at.X >= 2393 && at.X <= 2414 && at.Y >= 5525 && at.Y <= 5560 {
		h.spawnTunnelNpcs(p)
		if p81Flag(p, hamAttrHiding) {
			h.hideBehindCrate(p)
		}
	}
	if h.exposed(p) && h.inShowdown(p) {
		p81SetFlag(p, hamAttrExposed, true)
		if p.GetAttribute(hamAttrUntied) == nil {
			p81SetFlag(p, hamAttrUntied, false)
		}
		if p.GetAttribute(hamAttrTrainOpen) == nil {
			p81SetFlag(p, hamAttrTrainOpen, false)
		}
		h.spawnSigmund(p)
	}
}

func (h *anotherSliceOfHAM) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	h.cancelKey(h.patrolKeys, p)
	h.cancelKey(h.guardWatch, p)
	h.mu.Lock()
	keys := make([]string, 0, len(h.tracked[p]))
	for key := range h.tracked[p] {
		keys = append(keys, key)
	}
	delete(h.pendingHandIn, p)
	delete(h.armedReturn, p)
	h.mu.Unlock()
	for _, key := range keys {
		h.despawnTracked(p, key)
	}
	h.mu.Lock()
	delete(h.tracked, p)
	h.mu.Unlock()
}

func (h *anotherSliceOfHAM) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	done := stage >= hamStageComplete
	line := func(text string, complete bool) string {
		if complete || done {
			return "<str>" + text + "</str>"
		}
		return text
	}
	out := []string{
		line("Negotiate the Dorgesh-Kaan - Keldagrim train agreement and clear the Lumbridge tunnel.", stage >= hamStageStarted),
		line("Expose and fight Sigmund in the tunnel.", stage >= hamStageTunnel && h.exposed(p)),
		line("Use the ancient mace's special attack in the showdown.", h.specialUsed(p)),
		"",
	}
	return append(out, h.journalDetails(p, stage)...)
}

func (h *anotherSliceOfHAM) journalDetails(p *game.Player, stage int) []string {
	switch {
	case stage >= hamStageComplete:
		return []string{
			"<str>Ur-tag asked me to help excavate the ancient goblin artefacts.</str>",
			"<str>I helped the goblin scribe and the generals, and rescued Zanik</str>",
			"<str>from Sigmund at the new Dorgesh-Kaan-Keldagrim railway.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= hamStageRailway || (stage >= hamStageTunnel && h.exposed(p)):
		return []string{
			"<str>Sigmund has Zanik tied to the train tracks in the new tunnel.</str>",
			"Defeat <col=800000>Sigmund</col> and untie <col=800000>Zanik</col>!",
		}
	case stage >= hamStageTunnel:
		return []string{
			"<str>Sigmund is holding Zanik in the H.A.M. tunnel under Lumbridge.</str>",
			"Enter the new hole by the rope in the <col=800000>Lumbridge Swamp",
			"Caves</col> and sneak past the guards with the goblin sergeants.",
		}
	case stage >= hamStageKidnapped:
		return []string{
			"<str>Sigmund kidnapped Zanik! The generals gave me the ancient mace</str>",
			"<str>and sent Sergeants Mossfists and Slimetoes to help me.</str>",
			"Meet the sergeants at the <col=800000>Lumbridge Swamp Caves</col>.",
		}
	case stage >= hamStageSnipers:
		return []string{
			"<str>The H.A.M. archer and mage are dead.</str>",
			"Talk to the <col=800000>generals</col> in Goblin Village.",
		}
	case stage >= hamStageVillage:
		return []string{
			"<str>Oldak teleported Zanik and me to Goblin Village.</str>",
			"Kill the <col=800000>H.A.M. archer</col> and <col=800000>mage</col>",
			"on the tower north of the village.",
		}
	case stage >= hamStageScribe:
		return []string{
			"<str>The goblin scribe could not read the mace's symbols.</str>",
			"Ask <col=800000>Oldak</col> in Dorgesh-Kaan to teleport us to the",
			"goblin generals in <col=800000>Goblin Village</col>.",
		}
	case stage >= hamStageArtefacts:
		return []string{
			"<str>I handed all six artefacts to Tegdak.</str>",
			"<str>Zanik is taking the ancient mace to the goblin scribe.</str>",
			"Show the mace to the <col=800000>goblin scribe</col>.",
		}
	case stage >= hamStageDigging:
		return []string{
			"<str>Tegdak gave me a trowel and a specimen brush.</str>",
			"Dig up the six <col=800000>artefacts</col> along the train tracks,",
			"clean them on the <col=800000>sample table</col> and hand them in.",
			"Artefacts delivered: " + itoa(h.handedIn(p)) + "/6",
		}
	case stage >= hamStageStarted:
		return []string{
			"<str>Ur-tag asked me to help with the archaeological dig.</str>",
			"Talk to <col=800000>Tegdak</col> at the train station in the",
			"south-west of Dorgesh-Kaan.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Ur-tag</col> or",
		"<col=800000>Ambassador Alvijar</col> in Dorgesh-Kaan.",
	}
}

func registerAnotherSliceOfHAM(rt *runtime, api *plugins.Api) *anotherSliceOfHAM {
	h := &anotherSliceOfHAM{
		rt: rt, api: api,
		pendingHandIn: map[*game.Player]*hamDigSpot{},
		armedReturn:   map[*game.Player]bool{},
		tracked:       map[*game.Player]map[string]*game.NPC{},
		patrolKeys:    map[*game.Player]*int{},
		guardWatch:    map[*game.Player]*int{},
		lastLine:      map[*game.Player]string{},
		notified:      map[*game.Player]bool{},
		maceHinted:    map[*game.Player]bool{},
	}
	for _, attr := range []string{
		hamAttrSpots, hamAttrHandedIn, hamAttrSnipers,
	} {
		api.PersistAttribute(attr, 0)
	}
	api.PersistAttribute(hamAttrDelivered, 0)
	for _, attr := range []string{
		hamAttrZanikAtDig, hamAttrMace, hamAttrSpecial, hamAttrSeparated,
		hamAttrEngaged,
	} {
		api.PersistAttribute(attr, false)
	}
	api.PersistAttribute(hamAttrEscort) // no default: nil means unset
	api.PersistAttribute(hamAttrExposed, false)
	api.PersistAttribute(hamAttrUntied) // no default: nil means unset
	api.PersistAttribute(hamAttrTrainAgreed, false)
	api.PersistAttribute(hamAttrTrainOpen) // no default: nil means unset
	api.PersistAttribute(hamAttrHiding, false)
	api.PersistAttribute(hamAttrPatrol, false)
	api.PersistAttribute(hamAttrGuardDead, false)

	h.quest = rt.registerQuest(api, QuestDef{
		Key: "another_slice_of_ham", Name: "Another Slice of H.A.M.",
		VarpID: hamVarp, HasVarp: true,
		VarbitID: hamVarbitStage, HasVarbit: true,
		StartedValue: intPtr(hamStageStarted), CompletionValue: intPtr(hamStageComplete),
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: hamMiningRewardXP, Label: "Mining"},
			{SkillID: game.SkillPrayer, Amount: hamPrayerRewardXP, Label: "Prayer"},
		},
		OtherRewards: []string{
			"The ancient mace",
			"The ability to buy Goblin Village teleport spheres",
			"Free access to the Dorgesh-Kaan - Keldagrim train system",
		},
		BuildJournal: h.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillMining, hamMiningRewardXP)
			p.Skills().AddExperiences(game.SkillPrayer, hamPrayerRewardXP)
		},
	})
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", h.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", h.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", h.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:line", h.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", h.handleChoice)
	api.OnItemOnObject(h.handleItemOnObject, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnNpc(h.handleItemOnNpc, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemActionNamed("Ancient mace", map[string]plugins.ItemActionHandler{
		"Wield": h.wieldMace,
	}, nil)
	api.OnCustomEvent("adminpanel:teleport-destinations", h.describeTeleports)
	api.OnItemActionNamed("Goblin village sphere", map[string]plugins.ItemActionHandler{
		"Break": h.breakSphere,
	}, nil)
	api.OnItemDropPolicy(h.handleItemDrop)
	api.OnObjectInteraction(h.handleObject)
	api.OnCustomEvent("ladders:climb", h.handleLadders)
	api.OnNpcInteraction("Ur-tag", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkUrTag})
	api.OnNpcInteraction("Ambassador Alvijar", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkAlvijar})
	api.OnNpcInteraction("Tegdak", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkTegdak})
	api.OnNpcInteraction("Zanik", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkZanik})
	api.OnNpcInteraction("Sigmund", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkSigmund})
	api.OnNpcInteraction("H.A.M. Archer", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkHamMember})
	api.OnNpcInteraction("H.A.M. Mage", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkHamMember})
	api.OnNpcInteraction("Goblin scribe", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkScribe})
	api.OnNpcInteraction("Oldak", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkOldak})
	api.OnNpcInteraction("Builder", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkBuilder})
	api.OnNpcInteraction("General Wartface", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkGeneral})
	api.OnNpcInteraction("General Bentnoze", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkGeneral})
	api.OnNpcInteraction("Sergeant Mossfists", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkSergeant})
	api.OnNpcInteraction("Sergeant Slimetoes", map[string]plugins.NpcInteractionHandler{"Talk-to": h.talkSergeant})
	api.OnCombatHitDamage(h.handleSigmundHit)
	api.OnNpcDeath(h.handleNpcDeath)
	api.OnZoneEnter(hamCaveHoleZone.pluginZone(), h.handleCaveZoneEnter)
	api.OnZoneEnter(hamCorridorZone.pluginZone(), h.handleGuardZoneEnter)
	api.OnPlayerLogin(h.handleLogin)
	api.OnPlayerLogout(h.handleLogout)
	return h
}
