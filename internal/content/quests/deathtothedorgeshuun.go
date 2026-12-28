package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/tearsofguthix"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Death to the Dorgeshuun (members), ported from
// DeathToTheDorgeshuun.Quest.js (1,810 lines). The words
// come from the "Death to the Dorgeshuun" transcript
// page; this supplies the talk handlers for Mistag,
// Zanik, the Lumbridge tour NPCs, the H.A.M. hideout
// guards, Johanhus, Sigmund, Jimmy the Chisel, Juna and
// the mill Dwarf, the prose-condition answers (the tour
// stops, the Tears of Guthix, the crate), the store-room
// guard sniping, the hidden trapdoor, the water mill
// cellar fight, the completion reward and the journal.
//
// Stages (varbit 2258 dttd_main, varp 794): 0 not
// started, 1 Mistag asked for two sets of H.A.M. robes,
// 2 Zanik has her disguise and the Lumbridge tour runs,
// 3 the mark story told, 4 infiltrating the hideout, 5
// the hidden trapdoor found, 6 listened at the door and
// caught, 7 told by Jimmy the Chisel what happened, 8
// carrying Zanik's body to Juna, 9 collecting twenty
// tears, 10 Zanik revived, 11 in the mill cellar with
// Sigmund, 12 Sigmund defeated, 13 machine smashed, 14
// complete. The saved stage is this route; the varbit
// transmits the canonical wire value. Side progress lives
// in "quest.death_to_the_dorgeshuun.bits" and the
// store-room guard count in
// "quest.death_to_the_dorgeshuun.guards" (0-5), mirrored
// to the cache's auxiliary varbits.
//
// Gaps/approximations (upstream's own, kept):
// - The optional tour stops play their transcript once
//   Zanik follows; they are stateless. The border guard
//   plays on Talk-to only. The skill/combat tutors
//   (3216-3227) have no spawn, so their stops cannot be
//   reached.
// - The twenty tears are collected in the Tears of
//   Guthix cave (the minigame's quest mode: no time
//   limit, nothing drunk, the weekly visit untouched),
//   through tearsofguthix.Enter's Goal run.
// - The water mill tunnel, both quest trapdoors and the
//   working drilling machine are runtime objects
//   registered by this quest, because the cache maps
//   place only the broken machine. Smashing deregisters
//   the working model and reveals the static broken one.
// - The store-room guard sequence is one talk-to snipe
//   per guard instead of the full patrol puzzle; the
//   agility crack and lock doors keep their 23 Agility /
//   Thieving checks.
// - No Sigmund prayer switching; the cellar Sigmund is
//   the level-50 cache NPC (991) and dies to ordinary
//   combat. He and his guards attack once he has
//   confronted the player.
// - Walking down the southern exit tunnel after the
//   machine is smashed plays the ending.
// - Followers/pets are always allowed, so the
//   transcript's pet condition answers false; there is
//   no light-source requirement in the caves, and the
//   end-of-quest torch is only granted when the player
//   carries no light.

const (
	dtdPage      = "Death to the Dorgeshuun"
	dtdZanikPage = "Zanik"
	dtdStartHook = "quest:death-to-the-dorgeshuun:start"

	dtdVarp            = 794
	dtdVarbitMain      = 2258
	dtdVarbitCorpse    = 2271
	dtdVarbitMillDead  = 2283
	dtdVarpFollower    = 447
	dtdVarbitCellar    = 2264
	dtdFollowerZanik   = 4508
	dtdFollowerHam     = 4509
	dtdStageStarted    = 1
	dtdStageTouring    = 2
	dtdStageTourDone   = 3
	dtdStageInfiltrate = 4
	dtdStageTrapdoor   = 5
	dtdStageCaught     = 6
	dtdStageJailed     = 7
	dtdStageBody       = 8
	dtdStageTears      = 9
	dtdStageRevived    = 10
	dtdStageMill       = 11
	dtdStageSigmund    = 12
	dtdStageSmashed    = 13
	dtdStageComplete   = 14

	dtdBitsAttr   = "quest.death_to_the_dorgeshuun.bits"
	dtdGuardsAttr = "quest.death_to_the_dorgeshuun.guards"
	dtdMillAttr   = "death-to-the-dorgeshuun:mill-guards-dead"

	dtdBitDuke         = 1 << 0
	dtdBitCommon       = 1 << 1
	dtdBitAereck       = 1 << 2
	dtdBitGoblin       = 1 << 3
	dtdBitShop         = 1 << 4
	dtdBitTalkedGuard  = 1 << 5
	dtdBitTalkedJoh    = 1 << 6
	dtdBitTrapdoor     = 1 << 7
	dtdBitListened     = 1 << 8
	dtdBitEscaped      = 1 << 9
	dtdBitBodyTaken    = 1 << 10
	dtdBitTearsReady   = 1 << 11
	dtdBitCrate        = 1 << 12
	dtdBitMetZanik     = 1 << 13
	dtdBitHeardDeacon  = 1 << 14
	dtdBitSun          = 1 << 15
	dtdTourBits        = dtdBitDuke | dtdBitCommon | dtdBitAereck | dtdBitGoblin | dtdBitShop
	dtdZanikBodyItem   = 8870
	dtdCrateZanikItem  = 8871
	dtdLitTorchItem    = 594
	dtdZanikNPC        = 2318
	dtdZanikCellarNPC  = 4506
	dtdGoblinNPC       = 3029
	dtdShopKeeperNPC   = 2813
	dtdCookNPC         = 4626
	dtdBobNPC          = 10619
	dtdJimmyNPC        = 1361
	dtdJunaNPC         = 5785
	dtdMillDwarfNPC    = 4512
	dtdSigmundFightNPC = 991
	dtdGuardNPC        = 995

	dtdHiddenTrapdoorObj = 15755
	dtdMillTrapdoorObj   = 15753
	dtdTunnelObj         = 15748
	dtdMachineObj        = 15713
	dtdCorpseObj         = 15711
	dtdCrateObj          = 15704
	dtdCrackObj          = 15731
	dtdStoreDoorObj      = 15759

	dtdTearsGoal     = 20
	dtdFollowerLeash = 12
)

var (
	dtdHamItems = [][2]int{
		{4298, 4299}, {4300, 4301}, {4302, 4303}, {4304, 4305},
		{4306, 4307}, {4308, 4309}, {4310, 4311},
	}
	dtdHamWorn = []struct {
		slot int
		a, b int
	}{
		{game.HeadSlot, 4302, 4303},
		{game.BodySlot, 4298, 4299},
		{game.LegSlot, 4300, 4301},
		{game.HandsSlot, 4308, 4309},
		{game.FeetSlot, 4310, 4311},
		{game.CapeSlot, 4304, 4305},
		{game.AmuletSlot, 4306, 4307},
	}
	dtdLightItems = []int{
		594, 595, 596, 597, 33, 36, 32, 38, 4522, 4525,
		4529, 4530, 4537, 4538, 4548, 4700, 9064,
	}
	dtdMistagNPCs    = map[int]bool{5328: true, 7297: true, 7298: true, 7299: true}
	dtdKazgarNPCs    = map[int]bool{7300: true, 7301: true}
	dtdHideoutGuards = map[int]bool{2536: true, 2537: true, 2538: true}
	dtdStoreGuards   = map[int]bool{
		4522: true, 4523: true, 4524: true, 4525: true, 4526: true,
	}
	dtdSigmundHideout = map[int]bool{5322: true, 5323: true}
	dtdSigmundFight   = map[int]bool{991: true, 992: true, 993: true, 994: true}
	dtdJohanhusNPCs   = map[int]bool{2535: true, 4330: true}
	dtdLargeDoors     = map[int]bool{
		13094: true, 13096: true, 15757: true, 15758: true,
	}
	dtdSnipeVariants = []string{
		"ham-seek-getting-spotted-by-the-first-guard",
		"ham-seek-dealing-with-the-second-third-guard",
		"ham-seek-three-down-two-more-to-go",
		"ham-seek-luring-the-fourth-guard-towards-you",
		"ham-seek-deciding-the-plan-for-the-final-guard",
	}
	dtdAuxBits = []struct{ id, bit int }{
		{2259, dtdBitDuke}, {2260, dtdBitAereck}, {2261, dtdBitGoblin},
		{2262, dtdBitCommon}, {2263, dtdBitSun}, {2265, dtdBitShop},
		{2268, dtdBitHeardDeacon}, {2269, dtdBitTalkedJoh},
	}
	dtdGuardDeathVarbits = []int{2275, 2277, 2278, 2280, 2282}
	dtdWireStage         = []int{0, 1, 3, 4, 4, 5, 5, 6, 6, 7, 8, 10, 11, 12, 13}

	dtdStoreRoomTile = game.Location{X: 2568, Y: 5185, Z: 0}
	dtdMillCellar    = game.Location{X: 3217, Y: 9692, Z: 0}
	dtdJailTile      = game.Location{X: 3184, Y: 9612, Z: 0}
	dtdSurfaceTile   = game.Location{X: 3160, Y: 3246, Z: 0}
	dtdMineTile      = game.Location{X: 3319, Y: 9616, Z: 0}

	dtdHamZone    = &plugins.Zone{MinX: 3100, MaxX: 3192, MinY: 9595, MaxY: 9665}
	dtdRubbleZone = &plugins.Zone{MinX: 3162, MaxX: 3170, MinY: 9618, MaxY: 9626}
	dtdStoreZone  = &plugins.Zone{MinX: 2555, MaxX: 2595, MinY: 5175, MaxY: 5230}
	dtdMillZone   = &plugins.Zone{MinX: 3195, MaxX: 3255, MinY: 3260, MaxY: 3315}
	dtdExitZone   = &plugins.Zone{MinX: 3229, MaxX: 3243, MinY: 9664, MaxY: 9676}
	dtdGoblinZone = &plugins.Zone{MinX: 3236, MaxX: 3264, MinY: 3228, MaxY: 3262}
	dtdSunZone    = &plugins.Zone{MinX: 3217, MaxX: 3217, MinY: 3219, MaxY: 3219}

	dtdWallPassages = map[string]int{
		"15731:2569,5190": 3, "15731:2569,5194": 1,
		"15759:2567,5192": 0, "15759:2567,5198": 0,
		"15759:2576,5192": 2, "15759:2576,5198": 2,
	}
)

type dtdSender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
	GetVarp(id int) int
}

func dtdSenderOf(p *game.Player) dtdSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(dtdSender)
	return sender
}

type deathToTheDorgeshuun struct {
	rt            *runtime
	api           *plugins.Api
	quest         *Quest
	zanik         map[*game.Player]*game.NPC
	cellar        map[*game.Player][]*game.NPC
	millGuardBits map[*game.NPC]int
	watched       map[*game.NPC]bool
	machine       *game.GameObject
	worldReady    bool
	corpseSpawned bool
}

func (q *deathToTheDorgeshuun) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *deathToTheDorgeshuun) bits(p *game.Player) int { return p81Attr(p, dtdBitsAttr) }

func (q *deathToTheDorgeshuun) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&bit != 0
}

func (q *deathToTheDorgeshuun) setBit(p *game.Player, bit int) {
	p.SetAttribute(dtdBitsAttr, q.bits(p)|bit)
	q.syncAuxiliary(p)
}

func (q *deathToTheDorgeshuun) guardsKilled(p *game.Player) int {
	return p81Attr(p, dtdGuardsAttr)
}

func (q *deathToTheDorgeshuun) setGuardsKilled(p *game.Player, value int) {
	p.SetAttribute(dtdGuardsAttr, value)
	q.syncAuxiliary(p)
}

func (q *deathToTheDorgeshuun) syncAuxiliary(p *game.Player) {
	sender := dtdSenderOf(p)
	if sender == nil {
		return
	}
	for _, aux := range dtdAuxBits {
		value := 0
		if q.hasBit(p, aux.bit) {
			value = 1
		}
		sender.SendVarbit(aux.id, value)
	}
	for i, id := range dtdGuardDeathVarbits {
		value := 0
		if q.guardsKilled(p) > i {
			value = 1
		}
		sender.SendVarbit(id, value)
	}
	corpse := 0
	if stage := q.stage(p); stage >= dtdStageJailed && stage < dtdStageRevived &&
		!q.hasBit(p, dtdBitBodyTaken) {
		corpse = 1
	}
	sender.SendVarbit(dtdVarbitCorpse, corpse)
	dead := p81Attr(p, dtdMillAttr)
	sender.SendVarbit(dtdVarbitMillDead, (dead&1)+((dead>>1)&1)+((dead>>2)&1))
}

func dtdGive(p *game.Player, itemID int) bool {
	if p81FreeSlots(p) < 1 {
		p.SendMessage("Your inventory is too full to hold any more.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func (q *deathToTheDorgeshuun) hasTwoRobeSets(p *game.Player) bool {
	for _, pair := range dtdHamItems {
		if p.Inventory().GetAmount(pair[0])+p.Inventory().GetAmount(pair[1]) < 2 {
			return false
		}
	}
	return true
}

func (q *deathToTheDorgeshuun) takeOneRobeSet(p *game.Player) {
	for _, pair := range dtdHamItems {
		if p81Has(p, pair[0], 1) {
			p81Delete(p, pair[0], 1)
		} else {
			p81Delete(p, pair[1], 1)
		}
	}
}

func dtdEquipped(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return 0
	}
	return p.Equipment().ItemAt(slot).ID()
}

func dtdWearingHam(p *game.Player) bool {
	for _, worn := range dtdHamWorn {
		id := dtdEquipped(p, worn.slot)
		if id != worn.a && id != worn.b {
			return false
		}
	}
	return true
}

func dtdHandsFree(p *game.Player) bool {
	return dtdEquipped(p, game.WeaponSlot) <= 0 && dtdEquipped(p, game.ShieldSlot) <= 0
}

func dtdHasLight(p *game.Player) bool {
	for _, id := range dtdLightItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func dtdInZone(p *game.Player, zone *plugins.Zone) bool {
	loc := p.Location()
	return loc.X >= zone.MinX && loc.X <= zone.MaxX &&
		loc.Y >= zone.MinY && loc.Y <= zone.MaxY
}

func (q *deathToTheDorgeshuun) tourStopsDone(p *game.Player) bool {
	return q.bits(p)&dtdTourBits == dtdTourBits
}

func (q *deathToTheDorgeshuun) advance(p *game.Player, stage int) {
	if q.stage(p) < stage {
		q.quest.SetStage(p, stage)
	}
}

func (q *deathToTheDorgeshuun) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, dtdPage, variant, nil)
}

func (q *deathToTheDorgeshuun) chatboxOpen(p *game.Player) bool {
	if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
		return true
	}
	if prompt := q.api.MultiChatboxPrompt(); prompt != nil {
		_, _, ok := prompt.GetPending(p)
		return ok
	}
	return false
}

func (q *deathToTheDorgeshuun) playAfterChat(p *game.Player, action func(), attempts int) {
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		if q.chatboxOpen(p) && attempts > 0 {
			q.playAfterChat(p, action, attempts-1)
			return
		}
		action()
	})
}

// --- Zanik follower ---

func (q *deathToTheDorgeshuun) shouldFollow(p *game.Player) bool {
	stage := q.stage(p)
	return stage >= dtdStageTouring && stage < dtdStageComplete &&
		!(stage >= dtdStageJailed && stage < dtdStageRevived) &&
		!(q.hasBit(p, dtdBitCrate) && p81Has(p, dtdCrateZanikItem, 1))
}

func (q *deathToTheDorgeshuun) syncFollower(p *game.Player) {
	sender := dtdSenderOf(p)
	if sender == nil {
		return
	}
	current := sender.GetVarp(dtdVarpFollower)
	currentID := current >> 16
	ownSlot := currentID == dtdFollowerZanik || currentID == dtdFollowerHam
	npc := q.zanik[p]
	following := npc != nil && npc.IsRegistered() && npc.GetFollowing() == &p.Mobile
	if !ownSlot && currentID != 0 && currentID != 65535 {
		if following {
			npc.SetFollowing(nil)
		}
		return
	}
	id := 0
	if following {
		id = npc.ContentID()
	}
	if following || ownSlot {
		sender.SendVarp(dtdVarpFollower, (id<<16)|(current&65535))
	}
}

func (q *deathToTheDorgeshuun) watchFollower(p *game.Player, npc *game.NPC) {
	if q.watched[npc] {
		return
	}
	q.watched[npc] = true
	q.rt.p81Later(npc, 1, func() {
		delete(q.watched, npc)
		if q.zanik[p] != npc || !npc.IsRegistered() {
			return
		}
		q.syncFollower(p)
		if npc.GetFollowing() == &p.Mobile {
			q.watchFollower(p, npc)
		}
	})
}

func (q *deathToTheDorgeshuun) despawnZanik(p *game.Player) {
	if npc := q.zanik[p]; npc != nil {
		npc.SetFollowing(nil)
		q.api.RemoveNpc(npc)
		delete(q.zanik, p)
	}
	q.syncFollower(p)
}

func (q *deathToTheDorgeshuun) placeZanik(p *game.Player) {
	if !q.shouldFollow(p) {
		q.despawnZanik(p)
		return
	}
	stage := q.stage(p)
	id := dtdFollowerZanik
	if stage >= dtdStageInfiltrate && stage <= dtdStageCaught {
		id = dtdFollowerHam
	}
	npc := q.zanik[p]
	if npc == nil || !npc.IsRegistered() {
		loc := p.Location()
		npc = p81SpawnOwner(q.api, id, game.Location{X: loc.X + 1, Y: loc.Y, Z: loc.Z}, p)
		if npc == nil {
			return
		}
		q.zanik[p] = npc
	} else {
		at, here := p.Location(), npc.Location()
		if here.Z != at.Z || max(dtdAbs(here.X-at.X), dtdAbs(here.Y-at.Y)) > dtdFollowerLeash {
			npc.SetLocation(game.Location{X: at.X + 1, Y: at.Y, Z: at.Z})
		}
	}
	npc.SetNpcTransformationID(id)
	wasFollowing := npc.GetFollowing() == &p.Mobile
	npc.SetFollowing(p)
	npc.SetMobileInteraction(p)
	q.syncFollower(p)
	if !wasFollowing && npc.GetFollowing() == &p.Mobile {
		q.watchFollower(p, npc)
	}
}

func dtdAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (q *deathToTheDorgeshuun) ownsFollowerSlot(p *game.Player) bool {
	sender := dtdSenderOf(p)
	if sender == nil {
		return true
	}
	currentID := sender.GetVarp(dtdVarpFollower) >> 16
	return currentID == 0 || currentID == 65535 ||
		currentID == dtdFollowerZanik || currentID == dtdFollowerHam
}

func (q *deathToTheDorgeshuun) tickFollower(p *game.Player) {
	if !q.shouldFollow(p) {
		if q.zanik[p] != nil {
			q.despawnZanik(p)
		}
		return
	}
	if !q.ownsFollowerSlot(p) {
		if npc := q.zanik[p]; npc != nil && npc.GetFollowing() == &p.Mobile {
			npc.SetFollowing(nil)
		}
		return
	}
	npc := q.zanik[p]
	if npc != nil && npc.PrivateArea() != p.PrivateArea() {
		return
	}
	if npc == nil && p.PrivateArea() != nil {
		return
	}
	if npc == nil || !npc.IsRegistered() {
		q.placeZanik(p)
		return
	}
	at, here := p.Location(), npc.Location()
	if npc.GetFollowing() != &p.Mobile || here.Z != at.Z ||
		max(dtdAbs(here.X-at.X), dtdAbs(here.Y-at.Y)) > dtdFollowerLeash {
		q.placeZanik(p)
	}
}

func (q *deathToTheDorgeshuun) handleProcess(event *plugins.PlayerProcessEvent) {
	if event == nil || event.Player == nil || event.Player.IsPlayerBot() {
		return
	}
	p := event.Player
	if q.stage(p) == dtdStageTouring && !q.hasBit(p, dtdBitGoblin) &&
		dtdInZone(p, dtdGoblinZone) {
		q.beginGoblinTourStop(p, dtdGoblinNPC)
		return
	}
	if q.zanik[p] != nil || q.shouldFollow(p) {
		q.tickFollower(p)
	}
}

// --- Cellar spawns / world objects ---

func (q *deathToTheDorgeshuun) despawnCellar(p *game.Player) {
	for _, npc := range q.cellar[p] {
		q.api.RemoveNpc(npc)
	}
	delete(q.cellar, p)
	delete(q.zanik, p)
}

func (q *deathToTheDorgeshuun) spawnCellar(p *game.Player) {
	if _, ok := q.cellar[p]; ok {
		return
	}
	var npcs []*game.NPC
	q.placeZanik(p)
	if sigmund := p81SpawnOwner(q.api, dtdSigmundFightNPC,
		game.Location{X: 3219, Y: 9700, Z: 0}, p); sigmund != nil {
		npcs = append(npcs, sigmund)
	}
	dead := p81Attr(p, dtdMillAttr)
	for i, tile := range []game.Location{
		{X: 3215, Y: 9702, Z: 0}, {X: 3223, Y: 9700, Z: 0}, {X: 3211, Y: 9702, Z: 0},
	} {
		if dead&(1<<i) != 0 {
			continue
		}
		if guard := p81SpawnOwner(q.api, dtdGuardNPC, tile, p); guard != nil {
			npcs = append(npcs, guard)
			q.millGuardBits[guard] = 1 << i
		}
	}
	q.cellar[p] = npcs
}

func (q *deathToTheDorgeshuun) engageCellar(p *game.Player) {
	if q.stage(p) != dtdStageMill ||
		!dtdInZone(p, &plugins.Zone{MinX: 3200, MaxX: 3250, MinY: 9678, MaxY: 9715}) {
		return
	}
	for _, npc := range q.cellar[p] {
		if npc == nil || !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
			continue
		}
		if combat := npc.GetCombat(); combat != nil {
			combat.Attack(&p.Mobile)
		}
	}
}

func (q *deathToTheDorgeshuun) registerObject(id int, loc game.Location) *game.GameObject {
	object := game.NewGameObject(id, loc, 10, 0, nil)
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Register(object, true)
	}
	return object
}

func (q *deathToTheDorgeshuun) ensureWorldObjects() {
	if q.worldReady {
		return
	}
	q.worldReady = true
	q.registerObject(dtdHiddenTrapdoorObj, game.Location{X: 3166, Y: 9622, Z: 0})
	q.registerObject(dtdMillTrapdoorObj, game.Location{X: 3230, Y: 3286, Z: 0})
	q.registerObject(dtdTunnelObj, game.Location{X: 3217, Y: 9706, Z: 0})
	q.machine = q.registerObject(dtdMachineObj, game.Location{X: 3213, Y: 9695, Z: 0})
}

func (q *deathToTheDorgeshuun) ensureCorpse() {
	if q.corpseSpawned {
		return
	}
	q.corpseSpawned = true
	q.registerObject(dtdCorpseObj, game.Location{X: 3161, Y: 3246, Z: 0})
}

// --- Dialogue: NPC handlers ---

func (q *deathToTheDorgeshuun) talkMistag(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !dtdMistagNPCs[event.NpcID] {
		return false
	}
	stage := q.stage(p)
	if stage == 0 {
		if !k132aQuestComplete(q.rt, p, "the_lost_tribe") {
			return false
		}
	} else if stage != dtdStageStarted {
		return false
	}
	event.Handled = true
	q.play(p, event.NpcID, "out-of-the-dark-talking-to-mistag")
	return true
}

func (q *deathToTheDorgeshuun) talkKazgar(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !dtdKazgarNPCs[event.NpcID] {
		return false
	}
	stage := q.stage(p)
	if stage == dtdStageTouring || stage == dtdStageTourDone {
		event.Handled = true
		q.play(p, event.NpcID, "a-tour-of-lumbridge-kazgar")
		return true
	}
	if stage >= dtdStageRevived && stage < dtdStageComplete {
		event.Handled = true
		q.play(p, event.NpcID, "showdown-with-sigmund-talking-to-kazgar")
		return true
	}
	return false
}

func (q *deathToTheDorgeshuun) tourStop(event *plugins.NpcInteractionEvent, variant string, bit int, repeat string) bool {
	p := event.Player
	if q.stage(p) != dtdStageTouring {
		return false
	}
	event.Handled = true
	q.placeZanik(p)
	if bit != 0 {
		already := q.hasBit(p, bit)
		q.setBit(p, bit)
		if already && repeat != "" {
			variant = repeat
		}
	}
	q.play(p, event.NpcID, variant)
	return true
}

func (q *deathToTheDorgeshuun) talkDuke(event *plugins.NpcInteractionEvent) bool {
	return q.tourStop(event, "a-tour-of-lumbridge-duke-horacio", dtdBitDuke,
		"a-tour-of-lumbridge-duke-horacio-talking-to-duke-huracio-a-second-time")
}

func (q *deathToTheDorgeshuun) talkCommoner(event *plugins.NpcInteractionEvent) bool {
	return q.tourStop(event,
		"a-tour-of-lumbridge-talking-to-a-man-or-woman-around-lumbridge", dtdBitCommon,
		"a-tour-of-lumbridge-talking-to-a-man-or-woman-around-lumbridge-talking-to-a-man-or-woman-again")
}

func (q *deathToTheDorgeshuun) talkFatherAereck(event *plugins.NpcInteractionEvent) bool {
	return q.tourStop(event, "a-tour-of-lumbridge-father-aereck", dtdBitAereck, "")
}

func (q *deathToTheDorgeshuun) talkShopKeeper(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != dtdShopKeeperNPC {
		return false
	}
	return q.tourStop(event, "a-tour-of-lumbridge-shop-keeper-assistant", dtdBitShop, "")
}

func (q *deathToTheDorgeshuun) beginGoblinTourStop(p *game.Player, npcID int) bool {
	if q.stage(p) != dtdStageTouring || q.hasBit(p, dtdBitGoblin) {
		return false
	}
	q.placeZanik(p)
	q.setBit(p, dtdBitGoblin)
	q.play(p, npcID, "a-tour-of-lumbridge-walking-near-the-goblins-in-the-forest")
	return true
}

func (q *deathToTheDorgeshuun) talkGoblin(event *plugins.NpcInteractionEvent) bool {
	if q.beginGoblinTourStop(event.Player, event.NpcID) {
		event.Handled = true
		return true
	}
	return false
}

func (q *deathToTheDorgeshuun) talkCook(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != dtdCookNPC {
		return false
	}
	return q.tourStop(event, "a-tour-of-lumbridge-cook", 0, "")
}

func (q *deathToTheDorgeshuun) talkHans(event *plugins.NpcInteractionEvent) bool {
	return q.tourStop(event, "a-tour-of-lumbridge-hans", 0, "")
}

func (q *deathToTheDorgeshuun) talkBob(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != dtdBobNPC {
		return false
	}
	return q.tourStop(event, "a-tour-of-lumbridge-bob", 0, "")
}

func (q *deathToTheDorgeshuun) talkGuide(event *plugins.NpcInteractionEvent) bool {
	return q.tourStop(event, "a-tour-of-lumbridge-lumbridge-guide", 0, "")
}

func (q *deathToTheDorgeshuun) talkOptionalTourStop(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if q.stage(p) != dtdStageTouring {
		return false
	}
	zanik := q.zanik[p]
	if zanik == nil || !zanik.IsRegistered() || zanik.GetFollowing() != &p.Mobile {
		return false
	}
	variant := map[int]string{
		4627: "a-tour-of-lumbridge-millie-miller",
		923:  "a-tour-of-lumbridge-father-urhney",
		6816: "a-tour-of-lumbridge-gee-or-donie",
		921:  "a-tour-of-lumbridge-gee-or-donie",
		732:  "a-tour-of-lumbridge-fred-the-farmer",
		1896: "a-tour-of-lumbridge-candle-seller",
		4287: "a-tour-of-lumbridge-border-guard",
		4288: "a-tour-of-lumbridge-border-guard",
	}[event.NpcID]
	if variant == "" {
		return false
	}
	event.Handled = true
	return q.rt.startTranscript(p, event.NpcID, dtdPage, variant, event.NPC)
}

func (q *deathToTheDorgeshuun) talkZanik(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	cellar := &plugins.Zone{MinX: 3202, MaxX: 3230, MinY: 9610, MaxY: 9630}
	if npcID != dtdZanikNPC && npcID != dtdFollowerZanik && npcID != dtdFollowerHam &&
		(npcID != dtdZanikCellarNPC || !dtdInZone(p, cellar)) {
		return false
	}
	stage := q.stage(p)
	if stage <= 0 {
		return false
	}
	event.Handled = true
	switch {
	case stage == dtdStageStarted:
		if !q.hasBit(p, dtdBitMetZanik) {
			q.setBit(p, dtdBitMetZanik)
			q.play(p, npcID, "out-of-the-dark-talking-to-zanik")
		} else if q.hasTwoRobeSets(p) {
			q.play(p, npcID, "out-of-the-dark-talking-to-zanik-with-two-sets-of-ham-robes")
		} else {
			q.play(p, npcID, "out-of-the-dark-talking-to-zanik-without-two-sets-of-ham-robes")
		}
	case stage == dtdStageTouring:
		q.placeZanik(p)
		q.play(p, npcID, "a-tour-of-lumbridge-talking-to-zanik")
	case stage == dtdStageTourDone:
		q.placeZanik(p)
		switch {
		case !dtdWearingHam(p):
			q.play(p, npcID, "ham-infiltrators-talking-to-zanik-without-the-ham-disguise")
		case dtdInZone(p, cellar):
			q.play(p, npcID, "ham-infiltrators-talking-to-zanik-while-in-disguise-talking-to-zanik-in-the-lumbridge-cellar")
		default:
			q.play(p, npcID, "ham-infiltrators-talking-to-zanik-while-in-disguise")
		}
	case stage == dtdStageInfiltrate:
		q.placeZanik(p)
		switch {
		case !dtdWearingHam(p):
			q.play(p, npcID, "ham-infiltrators-talking-to-zanik-without-the-ham-disguise")
		case !q.hasBit(p, dtdBitTalkedGuard) || !q.hasBit(p, dtdBitTalkedJoh):
			q.play(p, npcID, "ham-infiltrators-talking-to-zanik-without-talking-to-all-the-hams")
		default:
			q.play(p, npcID, "ham-infiltrators-after-talking-to-hams")
		}
	case stage == dtdStageTrapdoor:
		q.placeZanik(p)
		if q.guardsKilled(p) >= 5 {
			q.play(p, npcID, "ham-seek-before-listening-at-the-door")
		} else {
			q.play(p, npcID, "ham-seek-talking-to-zanik-inside-the-trapdoor")
		}
	case stage >= dtdStageJailed && stage <= dtdStageTears:
		event.Handled = false
		return false
	case stage == dtdStageCaught:
		q.play(p, npcID, "ham-seek-talking-to-zanik-inside-the-trapdoor")
	case stage == dtdStageRevived:
		q.play(p, npcID, "showdown-with-sigmund-talking-to-zanik")
	case stage == dtdStageMill:
		if dtdInZone(p, &plugins.Zone{MinX: 3200, MaxX: 3250, MinY: 9678, MaxY: 9715}) {
			q.play(p, npcID, "showdown-with-sigmund-talking-to-zanik-during-the-fight")
		} else {
			q.play(p, npcID, "showdown-with-sigmund-talking-to-zanik-at-the-mill")
		}
	case stage == dtdStageSigmund:
		q.play(p, npcID, "showdown-with-sigmund-talking-to-zanik-before-destroying-the-machine")
	case stage == dtdStageSmashed:
		q.play(p, npcID, "showdown-with-sigmund-talking-to-zanik-after-destroying-the-machine")
	default:
		q.rt.startTranscript(p, npcID, dtdZanikPage, "standard-dialogue", nil)
	}
	return true
}

func (q *deathToTheDorgeshuun) talkHamGuard(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !dtdHideoutGuards[event.NpcID] {
		return false
	}
	stage := q.stage(p)
	if stage == dtdStageInfiltrate && !q.hasBit(p, dtdBitTalkedGuard) {
		event.Handled = true
		q.placeZanik(p)
		q.setBit(p, dtdBitTalkedGuard)
		q.play(p, event.NpcID, "ham-infiltrators-talking-to-ham-guard-near-the-door")
		return true
	}
	if stage == dtdStageJailed {
		event.Handled = true
		q.play(p, event.NpcID, "the-power-of-the-tears-talking-to-a-ham-guard")
		return true
	}
	return false
}

func (q *deathToTheDorgeshuun) talkStoreGuard(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !dtdStoreGuards[event.NpcID] || q.stage(p) != dtdStageTrapdoor {
		return false
	}
	event.Handled = true
	q.placeZanik(p)
	killed := q.guardsKilled(p)
	q.play(p, event.NpcID, dtdSnipeVariants[min(killed, len(dtdSnipeVariants)-1)])
	if event.NPC != nil {
		q.api.RemoveNpc(event.NPC)
	}
	q.setGuardsKilled(p, killed+1)
	p.SendMessage("Zanik shoots the guard from behind.")
	if killed+1 >= 5 {
		p.SendMessage("That's the last of them! Now to listen to what's happening in the meeting room.")
	}
	return true
}

func (q *deathToTheDorgeshuun) talkJohanhus(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !dtdJohanhusNPCs[event.NpcID] {
		return false
	}
	stage := q.stage(p)
	if stage == dtdStageInfiltrate {
		event.Handled = true
		q.placeZanik(p)
		q.setBit(p, dtdBitTalkedJoh)
		q.play(p, event.NpcID, "ham-infiltrators-talking-to-johanhus-ulsbrecht")
		return true
	}
	if stage >= dtdStageBody && stage < dtdStageRevived {
		event.Handled = true
		q.play(p, event.NpcID, "the-power-of-the-tears-talking-to-johanhus-ulsbrecht")
		return true
	}
	return false
}

func (q *deathToTheDorgeshuun) talkSigmund(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !dtdSigmundHideout[event.NpcID] || q.stage(p) != dtdStageInfiltrate {
		return false
	}
	event.Handled = true
	q.placeZanik(p)
	q.play(p, event.NpcID, "ham-infiltrators-talking-to-sigmund")
	return true
}

func (q *deathToTheDorgeshuun) talkMillDwarf(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := q.stage(p)
	if stage < dtdStageRevived || stage >= dtdStageComplete || !dtdInZone(p, dtdMillZone) {
		return false
	}
	event.Handled = true
	if dtdWearingHam(p) {
		q.play(p, event.NpcID, "showdown-with-sigmund-talking-to-dwarf-while-in-disguise")
	} else {
		q.play(p, event.NpcID, "showdown-with-sigmund-talking-to-the-dwarf-at-the-mill-without-a-disguise")
	}
	return true
}

func (q *deathToTheDorgeshuun) talkJimmy(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != dtdJimmyNPC || q.stage(p) != dtdStageJailed {
		return false
	}
	event.Handled = true
	q.play(p, event.NpcID, "the-power-of-the-tears-talking-to-jimmy-the-chisel")
	q.playAfterChat(p, func() {
		if q.hasBit(p, dtdBitEscaped) {
			return
		}
		q.setBit(p, dtdBitEscaped)
		q.ensureCorpse()
		p81Move(p, dtdSurfaceTile)
		p.SendMessage("You pick the lock and slip out of the hideout.")
	}, 24)
	return true
}

func (q *deathToTheDorgeshuun) talkJunaNPC(event *plugins.NpcInteractionEvent) bool {
	return q.talkJuna(event.Player, &event.Handled)
}

func (q *deathToTheDorgeshuun) talkJunaObject(event *plugins.ObjectInteractionEvent) bool {
	return q.talkJuna(event.Player, &event.Handled)
}

func (q *deathToTheDorgeshuun) talkJuna(p *game.Player, handled *bool) bool {
	stage := q.stage(p)
	if stage == dtdStageBody && p81Has(p, dtdZanikBodyItem, 1) {
		*handled = true
		q.play(p, dtdJunaNPC, "the-power-of-the-tears-talking-to-juna-about-zanik-s-fate")
		return true
	}
	if stage == dtdStageTears {
		*handled = true
		switch {
		case tearsofguthix.IsQuestRun(p):
			q.play(p, dtdJunaNPC, "the-power-of-the-tears-trying-to-exit-tears-of-guthix-before-collecting-all-the-tears")
		case q.hasBit(p, dtdBitTearsReady):
			q.play(p, dtdJunaNPC, "the-power-of-the-tears-upon-collecting-twenty-tears")
		default:
			q.play(p, dtdJunaNPC, "the-power-of-the-tears-talking-to-juna-before-collecting-the-tears")
		}
		return true
	}
	return false
}

// --- Dialogue conditions, hooks and actions ---

func (q *deathToTheDorgeshuun) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if len(event.Pages) > 0 {
		found := false
		for _, page := range event.Pages {
			if page.Page == dtdPage {
				found = true
			}
		}
		if !found {
			return nil
		}
	}
	p, stage := event.Player, q.stage(event.Player)
	answer := func(v bool) *bool { return p81Answer(v) }
	switch event.StepID {
	case "dfr_eE":
		return answer(false)
	case "acrUHA":
		return answer(stage == dtdStageTouring && !q.hasBit(p, dtdBitDuke))
	case "of4ilR":
		return answer(stage == dtdStageTouring && !q.hasBit(p, dtdBitCommon))
	case "W1gmIl":
		return answer(stage == dtdStageTouring && !q.hasBit(p, dtdBitAereck))
	case "Lvkxg7":
		return answer(stage == dtdStageTouring && !q.hasBit(p, dtdBitGoblin))
	case "wLb5wd":
		return answer(stage == dtdStageTouring && !q.hasBit(p, dtdBitShop))
	case "1Ciw7b":
		return answer(stage == dtdStageTouring && q.tourStopsDone(p))
	case "du988I":
		return answer(!q.tourStopsDone(p))
	case "ZTNSpz":
		lumbridge := &plugins.Zone{MinX: 3190, MaxX: 3270, MinY: 3185, MaxY: 3265}
		return answer(q.tourStopsDone(p) && !dtdInZone(p, lumbridge))
	case "2qbFvH", "zuY-vV":
		return answer(!k132aQuestComplete(q.rt, p, "tears_of_guthix"))
	case "_0-r_3", "RzA7Mr":
		return answer(k132aQuestComplete(q.rt, p, "tears_of_guthix"))
	case "tHzN8W", "t7lhoo":
		return answer(!dtdHandsFree(p))
	case "QpmtZU":
		return answer(dtdHandsFree(p))
	case "IsXND5":
		return answer(dtdWearingHam(p))
	case "tDGde4":
		return answer(!dtdHasLight(p))
	case "elRzUY":
		return answer(false)
	}
	return nil
}

func (q *deathToTheDorgeshuun) handleDialogueHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != dtdStartHook {
		return
	}
	p := event.Player
	if q.stage(p) == 0 {
		q.quest.SetStage(p, dtdStageStarted)
	}
	q.syncCellarVarbit(p)
	q.syncAuxiliary(p)
}

func (q *deathToTheDorgeshuun) handleDialogueCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == "QpmtZU" {
		if q.stage(p) == dtdStageTears && !q.hasBit(p, dtdBitTearsReady) {
			q.playAfterChat(p, func() { q.collectTears(p) }, 24)
		}
		return
	}
	if event.StepID != "1Ciw7b" {
		return
	}
	if q.stage(p) == dtdStageTouring {
		q.quest.SetStage(p, dtdStageTourDone)
	}
}

func (q *deathToTheDorgeshuun) collectTears(p *game.Player) {
	if q.stage(p) != dtdStageTears || q.hasBit(p, dtdBitTearsReady) ||
		tearsofguthix.IsPlaying(p) || !dtdHandsFree(p) {
		return
	}
	tearsofguthix.Enter(p, tearsofguthix.Options{
		Goal: dtdTearsGoal,
		OnGoal: func(player *game.Player) {
			if q.stage(player) != dtdStageTears {
				return
			}
			q.setBit(player, dtdBitTearsReady)
			q.play(player, dtdJunaNPC, "the-power-of-the-tears-upon-collecting-twenty-tears")
		},
	})
}

func (q *deathToTheDorgeshuun) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != dtdJunaNPC || event.Option != "I want to get out now!" {
		return
	}
	if q.stage(event.Player) == dtdStageTears && tearsofguthix.IsQuestRun(event.Player) {
		tearsofguthix.Finish(event.Player)
	}
}

func (q *deathToTheDorgeshuun) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "ottYm8":
		if q.stage(p) < dtdStageTouring && q.hasTwoRobeSets(p) {
			q.takeOneRobeSet(p)
			q.advance(p, dtdStageTouring)
			q.placeZanik(p)
		}
	case "__zVMg":
		event.Handled = true
		if q.hasBit(p, dtdBitCrate) {
			return
		}
		if !dtdWearingHam(p) || !dtdHandsFree(p) {
			p.SendMessage("You need to wear your H.A.M. disguise with both hands free to carry the crate.")
			return
		}
		if !dtdGive(p, dtdCrateZanikItem) {
			return
		}
		q.setBit(p, dtdBitCrate)
		q.despawnZanik(p)
	case "8TfJKO":
		if !q.hasBit(p, dtdBitBodyTaken) && dtdGive(p, dtdZanikBodyItem) {
			q.setBit(p, dtdBitBodyTaken)
			q.advance(p, dtdStageBody)
		}
	case "wton67":
		if p81Has(p, dtdZanikBodyItem, 1) {
			p81Delete(p, dtdZanikBodyItem, 1)
		}
		q.advance(p, dtdStageTears)
	case "4x-Og3":
		q.advance(p, dtdStageRevived)
		q.placeZanik(p)
	case "TrYWPj":
		if !dtdHasLight(p) {
			dtdGive(p, dtdLitTorchItem)
		}
	case "WqL2SU":
		event.Handled = true
		if q.stage(p) >= dtdStageSmashed && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	}
}

// --- Objects, doors and ground ---

func (q *deathToTheDorgeshuun) useHiddenTrapdoor(p *game.Player) {
	if q.stage(p) != dtdStageTrapdoor || !q.hasBit(p, dtdBitTrapdoor) {
		p.SendMessage("Nothing interesting happens.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillThieving) < 23 {
		q.play(p, dtdZanikNPC, "ham-infiltrators-trying-to-pick-the-lock-without-23-thieving")
		return
	}
	p81Move(p, dtdStoreRoomTile)
	q.placeZanik(p)
	p.SendMessage("You pick the lock and climb down.")
}

func (q *deathToTheDorgeshuun) useMillTrapdoor(p *game.Player) {
	stage := q.stage(p)
	if stage < dtdStageRevived || stage >= dtdStageComplete {
		p.SendMessage("The trapdoor is locked.")
		return
	}
	if q.hasBit(p, dtdBitCrate) && p81Has(p, dtdCrateZanikItem, 1) {
		q.enterCellar(p)
		return
	}
	if stage >= dtdStageMill {
		p81Move(p, dtdMillCellar)
		q.spawnCellar(p)
		q.rt.p81Later(p, 1, func() {
			if p.IsRegistered() {
				q.engageCellar(p)
			}
		})
		return
	}
	if !dtdWearingHam(p) {
		q.play(p, dtdMillDwarfNPC, "showdown-with-sigmund-trying-to-enter-the-trapdoor-without-a-disguise")
		return
	}
	cellar := &plugins.Zone{MinX: 3202, MaxX: 3230, MinY: 9610, MaxY: 9630}
	if q.hasBit(p, dtdBitCrate) || q.zanik[p] != nil || dtdInZone(p, cellar) {
		q.play(p, dtdMillDwarfNPC, "showdown-with-sigmund-trying-to-enter-the-trapdoor-while-zanik-is-following-you")
		return
	}
	q.play(p, dtdMillDwarfNPC, "showdown-with-sigmund-trying-to-enter-the-trapdoor-while-disguised-without-zanik")
}

func (q *deathToTheDorgeshuun) enterCellar(p *game.Player) {
	if p81Has(p, dtdCrateZanikItem, 1) {
		p81Delete(p, dtdCrateZanikItem, 1)
	}
	p.SetAttribute(dtdBitsAttr, q.bits(p)&^dtdBitCrate)
	p81Move(p, dtdMillCellar)
	q.despawnZanik(p)
	q.spawnCellar(p)
	q.advance(p, dtdStageMill)
	p.SendMessage("You set the crate down and Zanik climbs out.")
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		q.play(p, dtdSigmundFightNPC, "showdown-with-sigmund-confronting-sigmund")
		q.playAfterChat(p, func() { q.engageCellar(p) }, 24)
	})
}

func (q *deathToTheDorgeshuun) searchCrate(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if q.stage(p) != dtdStageRevived || !dtdInZone(p, dtdMillZone) {
		return
	}
	event.Handled = true
	if q.hasBit(p, dtdBitCrate) {
		p.SendMessage("You are already carrying Zanik in a crate.")
		return
	}
	if !dtdWearingHam(p) {
		p.SendMessage("You should put on your H.A.M. disguise first.")
		return
	}
	loc := event.Location
	empty := loc.Y == 3279 && loc.X >= 3227 && loc.X <= 3229
	zanikHere := q.zanik[p] != nil
	switch {
	case empty && zanikHere:
		q.play(p, dtdZanikNPC, "showdown-with-sigmund-searching-an-empty-crate")
	case empty:
		q.play(p, dtdZanikNPC, "showdown-with-sigmund-searching-an-empty-crate-without-zanik-with-you")
	case zanikHere:
		q.play(p, dtdZanikNPC, "showdown-with-sigmund-searching-the-crates-with-parts")
	default:
		q.play(p, dtdZanikNPC, "showdown-with-sigmund-searching-the-crates-with-parts-without-zanik-with-you")
	}
}

func (q *deathToTheDorgeshuun) smashMachine(p *game.Player) {
	stage := q.stage(p)
	if stage == dtdStageMill {
		q.play(p, dtdZanikNPC, "showdown-with-sigmund-trying-to-smash-the-machine-while-sigmund-is-undefeated")
		return
	}
	if stage != dtdStageSigmund {
		return
	}
	if q.machine != nil {
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(q.machine, true)
		}
		q.machine = nil
	}
	q.advance(p, dtdStageSmashed)
	q.play(p, dtdZanikNPC, "showdown-with-sigmund-smashing-the-machine")
}

func (q *deathToTheDorgeshuun) enterTunnel(p *game.Player) {
	if q.stage(p) < dtdStageSmashed {
		q.play(p, dtdZanikNPC, "showdown-with-sigmund-trying-to-unlock-the-tunnel-before-destroying-the-machine")
		return
	}
	p81Move(p, dtdMineTile)
	q.placeZanik(p)
	q.play(p, dtdZanikNPC, "showdown-with-sigmund-leaving-through-the-tunnel")
}

func (q *deathToTheDorgeshuun) inspectCorpse(p *game.Player) {
	if q.stage(p) != dtdStageJailed || q.hasBit(p, dtdBitBodyTaken) {
		p.SendMessage("Zanik's body lies here.")
		return
	}
	q.play(p, dtdZanikNPC, "the-power-of-the-tears-inspecting-zanik")
}

func dtdAcrossWall(p *game.Player, objectID int, loc game.Location) (game.Location, bool) {
	rotation, ok := dtdWallPassages[dtdItoa(objectID)+":"+dtdItoa(loc.X)+","+dtdItoa(loc.Y)]
	if !ok {
		return game.Location{}, false
	}
	steps := [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}
	dx, dy := steps[rotation][0], steps[rotation][1]
	here := p.Location()
	own := game.Location{X: loc.X, Y: loc.Y, Z: here.Z}
	other := game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: here.Z}
	distance := func(tile game.Location) int {
		return max(dtdAbs(here.X-tile.X), dtdAbs(here.Y-tile.Y))
	}
	if distance(own) <= distance(other) {
		return other, true
	}
	return own, true
}

func dtdItoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var digits []byte
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

func (q *deathToTheDorgeshuun) storeRoomDoor(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if _, ok := dtdAcrossWall(p, dtdStoreDoorObj, event.Location); !ok {
		return false
	}
	event.Handled = true
	if !strings.EqualFold(p81OptionOf(event), "pick-lock") && event.ClickType != 4 {
		p.SendMessage("The door is locked.")
		return true
	}
	if p.Skills().CurrentLevel(game.SkillThieving) < 23 {
		p.SendMessage("You need a thieving level of 23 to pick the lock of that door.")
		return true
	}
	if destination, ok := dtdAcrossWall(p, dtdStoreDoorObj, event.Location); ok {
		p81Move(p, destination)
	}
	return true
}

func (q *deathToTheDorgeshuun) lockedStoreRoomDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.ObjectID != dtdStoreDoorObj {
		return
	}
	if _, ok := dtdAcrossWall(event.Player, dtdStoreDoorObj, event.Location); !ok {
		return
	}
	event.Handled = true
	event.Player.SendMessage("The door is locked.")
}

func (q *deathToTheDorgeshuun) squeezeCrack(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if q.stage(p) != dtdStageTrapdoor {
		return
	}
	if p.Skills().CurrentLevel(game.SkillAgility) < 23 {
		q.play(p, dtdZanikNPC, "ham-seek-trying-to-squeeze-through-a-crack-without-23-agility")
		return
	}
	if destination, ok := dtdAcrossWall(p, dtdCrackObj, event.Location); ok {
		p81Move(p, destination)
	}
}

func (q *deathToTheDorgeshuun) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case 15757, 15758:
		handled := false
		q.claimLargeDoor(p, event.ObjectID, &handled)
		event.Handled = handled
	case dtdHiddenTrapdoorObj:
		event.Handled = true
		q.useHiddenTrapdoor(p)
	case dtdMillTrapdoorObj:
		event.Handled = true
		q.useMillTrapdoor(p)
	case dtdCrateObj:
		q.searchCrate(event)
	case dtdMachineObj:
		event.Handled = true
		q.smashMachine(p)
	case dtdTunnelObj:
		event.Handled = true
		q.enterTunnel(p)
	case dtdCorpseObj:
		event.Handled = true
		q.inspectCorpse(p)
	case dtdCrackObj:
		if q.stage(p) != dtdStageTrapdoor {
			return
		}
		event.Handled = true
		q.squeezeCrack(event)
	case dtdStoreDoorObj:
		q.storeRoomDoor(event)
	}
}

func (q *deathToTheDorgeshuun) claimLargeDoor(p *game.Player, objectID int, handled *bool) {
	if *handled || !dtdLargeDoors[objectID] {
		return
	}
	if q.stage(p) != dtdStageTrapdoor || q.guardsKilled(p) < 5 ||
		q.hasBit(p, dtdBitListened) {
		return
	}
	*handled = true
	q.setBit(p, dtdBitListened)
	q.advance(p, dtdStageCaught)
	q.play(p, dtdZanikNPC, "ham-seek-listening-at-the-door")
	q.playAfterChat(p, func() {
		if q.stage(p) != dtdStageCaught {
			return
		}
		p81Move(p, dtdJailTile)
		q.advance(p, dtdStageJailed)
		q.play(p, dtdZanikNPC, "ham-seek-getting-caught-by-the-guards")
		q.playAfterChat(p, func() { q.despawnZanik(p) }, 24)
	}, 24)
}

func (q *deathToTheDorgeshuun) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	q.claimLargeDoor(event.Player, event.ObjectID, &event.Handled)
}

func (q *deathToTheDorgeshuun) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil {
		return
	}
	p := event.Killer
	if p == nil && len(event.Damagers) > 0 {
		p = event.Damagers[0]
	}
	if p == nil {
		return
	}
	if guardBit := q.millGuardBits[event.NPC]; guardBit != 0 &&
		q.stage(p) == dtdStageMill {
		for _, npc := range q.cellar[p] {
			if npc == event.NPC {
				p.SetAttribute(dtdMillAttr, p81Attr(p, dtdMillAttr)|guardBit)
				q.syncAuxiliary(p)
				return
			}
		}
	}
	if dtdStoreGuards[event.NpcID] && q.stage(p) == dtdStageTrapdoor {
		killed := q.guardsKilled(p) + 1
		q.setGuardsKilled(p, killed)
		if killed >= 5 {
			p.SendMessage("That's the last of them! Now to listen to what's happening in the meeting room.")
		}
		return
	}
	if dtdSigmundFight[event.NpcID] && q.stage(p) == dtdStageMill {
		q.advance(p, dtdStageSigmund)
		q.play(p, dtdSigmundFightNPC, "showdown-with-sigmund-defeating-sigmund")
	}
}

func (q *deathToTheDorgeshuun) handleItemAction(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != dtdZanikBodyItem ||
		!strings.Contains(strings.ToLower(event.Option), "drop") {
		return false
	}
	event.Handled = true
	q.play(event.Player, dtdZanikNPC, "the-power-of-the-tears-attempting-to-drop-zanik-s-body")
	return true
}

// --- Zones and session lifecycle ---

func (q *deathToTheDorgeshuun) zoneEnter(zone *plugins.Zone) func(*plugins.ZoneEvent) {
	return func(event *plugins.ZoneEvent) {
		if event == nil || event.Player == nil {
			return
		}
		p := event.Player
		switch zone {
		case dtdHamZone:
			if q.stage(p) == dtdStageTourDone {
				q.advance(p, dtdStageInfiltrate)
			}
		case dtdRubbleZone:
			q.handleRubbleZoneEnter(p)
		case dtdStoreZone:
			if q.stage(p) == dtdStageTrapdoor {
				q.placeZanik(p)
			}
		case dtdMillZone:
			if q.stage(p) >= dtdStageRevived {
				q.placeZanik(p)
			}
		case dtdExitZone:
			if q.stage(p) != dtdStageSmashed || q.quest.IsComplete(p) ||
				p.Location().Z != 0 {
				return
			}
			q.enterTunnel(p)
		case dtdGoblinZone:
			q.beginGoblinTourStop(p, dtdGoblinNPC)
		case dtdSunZone:
			if q.stage(p) != dtdStageTouring || q.hasBit(p, dtdBitSun) ||
				p.Location().Z != 0 {
				return
			}
			if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
				return
			}
			q.placeZanik(p)
			q.play(p, dtdZanikNPC, "a-tour-of-lumbridge-walking-outside-the-castle")
		}
	}
}

func (q *deathToTheDorgeshuun) handleRubbleZoneEnter(p *game.Player) {
	if q.stage(p) != dtdStageInfiltrate {
		return
	}
	if !q.hasBit(p, dtdBitTalkedGuard) || !q.hasBit(p, dtdBitTalkedJoh) ||
		q.hasBit(p, dtdBitTrapdoor) {
		return
	}
	q.placeZanik(p)
	if !q.hasBit(p, dtdBitHeardDeacon) {
		q.setBit(p, dtdBitHeardDeacon)
		q.play(p, dtdZanikNPC, "ham-infiltrators-walking-near-the-ham-deacon")
		q.playAfterChat(p, func() {
			if q.stage(p) != dtdStageInfiltrate || q.hasBit(p, dtdBitTrapdoor) {
				return
			}
			q.setBit(p, dtdBitTrapdoor)
			q.advance(p, dtdStageTrapdoor)
			q.play(p, dtdZanikNPC, "ham-infiltrators-walking-near-the-rubble")
		}, 24)
		return
	}
	q.setBit(p, dtdBitTrapdoor)
	q.advance(p, dtdStageTrapdoor)
	q.play(p, dtdZanikNPC, "ham-infiltrators-walking-near-the-rubble")
}

func (q *deathToTheDorgeshuun) handleSunLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if q.stage(event.Player) != dtdStageTouring ||
		event.Text != "For generations my people have lived with rock over our heads. But now I can see the sky!" {
		return
	}
	previous := event.After
	p := event.Player
	event.After = func() {
		if previous != nil {
			previous()
		}
		q.setBit(p, dtdBitSun)
	}
}

func (q *deathToTheDorgeshuun) syncCellarVarbit(p *game.Player) {
	if sender := dtdSenderOf(p); sender != nil {
		value := 0
		if q.stage(p) == dtdStageStarted {
			value = 1
		}
		sender.SendVarbit(dtdVarbitCellar, value)
	}
}

func (q *deathToTheDorgeshuun) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		q.syncFollower(p)
		q.syncCellarVarbit(p)
		q.syncAuxiliary(p)
	}
}

func (q *deathToTheDorgeshuun) handleQuestStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != q.quest.Key() {
		return
	}
	p := event.Player
	if q.zanik[p] != nil {
		q.placeZanik(p)
	}
	q.syncCellarVarbit(p)
	q.syncAuxiliary(p)
	if dtdInZone(p, dtdGoblinZone) {
		q.beginGoblinTourStop(p, dtdGoblinNPC)
	}
}

func (q *deathToTheDorgeshuun) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.ensureWorldObjects()
	stage := q.stage(p)
	q.syncCellarVarbit(p)
	q.syncAuxiliary(p)
	if stage >= dtdStageTouring && !(stage >= dtdStageJailed && stage <= dtdStageTears) {
		q.placeZanik(p)
	}
	if dtdInZone(p, dtdGoblinZone) {
		q.beginGoblinTourStop(p, dtdGoblinNPC)
	}
	if stage == dtdStageMill &&
		dtdInZone(p, &plugins.Zone{MinX: 3200, MaxX: 3250, MinY: 9678, MaxY: 9715}) {
		q.spawnCellar(p)
	}
	q.rt.refreshQuestList(p, false)
}

func (q *deathToTheDorgeshuun) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.despawnCellar(event.Player)
	q.despawnZanik(event.Player)
}

// --- Journal ---

func (q *deathToTheDorgeshuun) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dtdStageComplete:
		return []string{
			"<str>I helped Zanik, the first Dorgeshuun on the surface, tour</str>",
			"<str>Lumbridge and infiltrate the H.A.M. hideout.</str>",
			"<str>Sigmund killed Zanik; Juna revived her with the Tears of</str>",
			"<str>Guthix, and together we smashed the drilling machine.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dtdStageSmashed:
		return []string{
			"The drilling machine is smashed!",
			"",
			"I should follow the <col=800000>tunnel south</col> back to the",
			"Dorgeshuun mine with <col=800000>Zanik</col>.",
		}
	case stage >= dtdStageSigmund:
		return []string{
			"Sigmund escaped with a ring of life.",
			"",
			"I should smash the <col=800000>drilling machine</col> before",
			"anyone else can use it.",
		}
	case stage == dtdStageMill:
		return []string{
			"Zanik and I descended into the water mill cellar.",
			"",
			"I must defeat <col=800000>Sigmund</col> and smash the",
			"<col=800000>drilling machine</col> he plans to flood the city with.",
		}
	case stage == dtdStageRevived:
		return []string{
			"Juna revived Zanik with the Tears of Guthix. The H.A.M. are",
			"assembling a drilling machine at the Lumbridge water mill!",
			"",
			"I should head to the <col=800000>water mill</col> with",
			"<col=800000>Zanik</col> and stop them.",
		}
	case stage == dtdStageTears:
		return []string{
			"Zanik is dead, but her mark is glowing. I laid her body",
			"before <col=800000>Juna</col> in the Chasm of Tears.",
			"",
			"I must collect twenty tears to revive her.",
		}
	case stage == dtdStageBody:
		return []string{
			"Zanik was killed by Sigmund's men outside the H.A.M. hideout.",
			"",
			"I am carrying her body to <col=800000>Juna</col> in the",
			"<col=800000>Chasm of Tears</col>.",
		}
	case stage == dtdStageJailed:
		return []string{
			"I listened at the H.A.M. meeting room door and was captured.",
			"",
			"<col=800000>Jimmy the Chisel</col> says Sigmund took Zanik",
			"outside. I must escape and find her.",
		}
	case stage == dtdStageCaught:
		return []string{"The guards caught me listening at the meeting room door."}
	case stage == dtdStageTrapdoor:
		if q.guardsKilled(p) < 5 {
			return []string{
				"Zanik spotted a <col=800000>trapdoor hidden by dirt</col> in",
				"the H.A.M. hideout.",
				"",
				"We slipped into the store room; the guards must be dealt",
				"with before we can listen at the meeting room.",
			}
		}
		return []string{
			"The store room guards are dealt with.",
			"",
			"I should listen at the <col=800000>double doors</col> of the",
			"H.A.M. meeting room.",
		}
	case stage == dtdStageInfiltrate:
		return []string{
			"Zanik and I entered the <col=800000>H.A.M. hideout</col> in",
			"disguise.",
			"",
			"We should talk to the guards and <col=800000>Johanhus</col>",
			"to learn what the H.A.M. are planning.",
		}
	case stage == dtdStageTourDone:
		return []string{
			"Zanik told me the story of her mark.",
			"",
			"We should go to the <col=800000>H.A.M. hideout</col> west of",
			"Lumbridge to find out what they are planning.",
		}
	case stage == dtdStageTouring:
		lines := []string{
			"I am showing <col=800000>Zanik</col> around Lumbridge before",
			"we infiltrate the H.A.M. hideout.",
			"",
		}
		for _, stop := range []struct {
			bit   int
			label string
		}{
			{dtdBitDuke, "<col=800000>Duke Horacio</col>"},
			{dtdBitCommon, "a <col=800000>man or woman</col>"},
			{dtdBitAereck, "<col=800000>Father Aereck</col>"},
			{dtdBitGoblin, "a <col=800000>goblin</col>"},
			{dtdBitShop, "the <col=800000>shop</col>"},
		} {
			if !q.hasBit(p, stop.bit) {
				lines = append(lines, "I should introduce Zanik to "+stop.label+".")
			}
		}
		return lines
	case stage == dtdStageStarted:
		return []string{
			"<str>Mistag asked me to guide a Dorgeshuun agent to the</str>",
			"<str>surface.</str>",
			"",
			"I need <col=800000>two full sets of H.A.M. robes</col> - shirt,",
			"robe, hood, cloak, gloves, boots and badge.",
		}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Mistag</col> in",
			"the <col=800000>Dorgesh-Kaan mine</col> beneath Lumbridge.",
			"",
			"Requirements: <col=800000>The Lost Tribe</col> and",
			"<col=800000>The Giant Dwarf</col>, 23 Agility, 23 Thieving.",
			"I will need a light source and two sets of H.A.M. robes.",
		}
	}
}

func registerDeathToTheDorgeshuun(rt *runtime, api *plugins.Api) *deathToTheDorgeshuun {
	q := &deathToTheDorgeshuun{
		rt: rt, api: api,
		zanik:         map[*game.Player]*game.NPC{},
		cellar:        map[*game.Player][]*game.NPC{},
		millGuardBits: map[*game.NPC]int{},
		watched:       map[*game.NPC]bool{},
	}
	api.PersistAttribute(dtdBitsAttr, nil)
	api.PersistAttribute(dtdGuardsAttr, nil)
	api.PersistAttribute(dtdMillAttr, 0)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:       "death_to_the_dorgeshuun",
		Name:      dtdPage,
		VarpID:    dtdVarp,
		HasVarp:   true,
		VarbitID:  dtdVarbitMain,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= 0 && stage < len(dtdWireStage) {
				return dtdWireStage[stage]
			}
			return stage
		},
		StartedValue:    intPtr(dtdStageStarted),
		CompletionValue: intPtr(dtdStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 2000, Label: "Thieving"},
			{SkillID: game.SkillRanged, Amount: 2000, Label: "Ranged"},
		},
		OtherRewards: []string{
			"Access to Dorgesh-Kaan and the H.A.M. store room",
			"The bone crossbow and bone dagger special attacks",
		},
		BuildJournal: q.buildJournal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillThieving, 2000)
			p.Skills().AddExperiences(game.SkillRanged, 2000)
		},
	})
	talk := func(name string, handler plugins.NpcInteractionHandler) {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": handler,
		})
	}
	talk("Mistag", q.talkMistag)
	talk("Kazgar", q.talkKazgar)
	talk("Zanik", q.talkZanik)
	talk("Duke Horacio", q.talkDuke)
	talk("Cook", q.talkCook)
	talk("Hans", q.talkHans)
	talk("Millie Miller", q.talkOptionalTourStop)
	talk("Father Urhney", q.talkOptionalTourStop)
	talk("Gee", q.talkOptionalTourStop)
	talk("Donie", q.talkOptionalTourStop)
	talk("Fred the Farmer", q.talkOptionalTourStop)
	talk("Candle seller", q.talkOptionalTourStop)
	talk("Border Guard", q.talkOptionalTourStop)
	talk("Bob", q.talkBob)
	talk("Father Aereck", q.talkFatherAereck)
	talk("Lumbridge Guide", q.talkGuide)
	talk("Shop keeper", q.talkShopKeeper)
	talk("Man", q.talkCommoner)
	talk("Woman", q.talkCommoner)
	talk("Goblin", q.talkGoblin)
	talk("H.A.M. Guard", q.talkHamGuard)
	talk("Guard", q.talkStoreGuard)
	talk("Johanhus Ulsbrecht", q.talkJohanhus)
	talk("Sigmund", q.talkSigmund)
	talk("Dwarf", q.talkMillDwarf)
	talk("Jimmy the Chisel", q.talkJimmy)
	talk("Juna", q.talkJunaNPC)
	api.OnObjectInteractionNamed("<col=ffff00>Juna</col>",
		map[string]plugins.ObjectInteractionHandler{"Talk-to": q.talkJunaObject})
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", q.handleSunLine)
	api.OnCustomEvent("npc-dialogue:hook", q.handleDialogueHook)
	api.OnCustomEvent("npc-dialogue:condition", q.handleDialogueCondition)
	api.OnCustomEvent("npc-dialogue:choice", q.handleDialogueChoice)
	api.OnCustomEvent("npc-dialogue:action", q.handleDialogueAction)
	api.OnCustomEvent("player:bootstrap-complete", q.handleBootstrap)
	api.OnCustomEvent("quest:stage-changed", q.handleQuestStageChanged)
	api.OnCustomEvent("door:toggle", q.handleDoorToggle)
	api.OnCustomEvent("door:toggle", q.lockedStoreRoomDoor)
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnItemAction(func(event *plugins.PluginItemActionEvent) { q.handleItemAction(event) })
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnZoneEnter(dtdSunZone, q.zoneEnter(dtdSunZone))
	api.OnZoneEnter(dtdHamZone, q.zoneEnter(dtdHamZone))
	api.OnZoneEnter(dtdRubbleZone, q.zoneEnter(dtdRubbleZone))
	api.OnZoneEnter(dtdStoreZone, q.zoneEnter(dtdStoreZone))
	api.OnZoneEnter(dtdMillZone, q.zoneEnter(dtdMillZone))
	api.OnZoneEnter(dtdExitZone, q.zoneEnter(dtdExitZone))
	api.OnZoneEnter(dtdGoblinZone, q.zoneEnter(dtdGoblinZone))
	api.OnPlayerProcess(q.handleProcess)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { q.ensureWorldObjects() })
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	return q
}
