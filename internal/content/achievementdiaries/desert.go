package achievementdiaries

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Desert task wiring (Desert.AchievementDiaries.js +
// DesertFinish.AchievementDiaries.js). Fail-closed as in TS:
// the three Pyramid Plunder listeners are wired but nothing
// produces their events yet. Already credited elsewhere in Go:
// desert robes (Shantay Pass), cactus waterskin (Desert heat),
// both carpet tasks (Magic Carpets), Agility Pyramid summit +
// Pollnivneach lap (Agility), dragon darts at Bedabin
// (Fletching diaries), ancient magicks altar (Desert Treasure),
// KQ head (Construction trophies). No TS listener here and no
// Go producer: Kalphite Hive entry, Nardah herbalist, desert
// phoenix feather, eagle travel, Elidinis statuette, camulet,
// genie, redirected Pollnivneach tablet.
const (
	desertDiary = "desert"

	desertClayAttribute        = "achievement-diaries:desert-clay-mined"
	desertPotatoAttribute      = "achievement-diaries:desert-potato-cactus"
	desertThugKnockedAttribute = "achievement-diaries:desert-thug-knocked-out"
	desertClayTarget           = 5
	desertPotatoTarget         = 5

	goldenWarblerNPCID = 5551
	orangeSalamanderID = 2903
	clayItemID         = 434
	softClayItemID     = 1761
	potatoCactusItemID = 3138
	teakLogsID         = 6333
	mithrilPlatebodyID = 1121
	wildPieID          = 7208
	combatPotion3ID    = 9741
	clayOvenObjectID   = 10377
	iceBarrageSpellID  = 12891
	menaphiteThugID1   = 3549
	menaphiteThugID2   = 3550
)

var graniteItemIDs = map[int]bool{6979: true, 6981: true, 6983: true}

var waterskinIDs = map[int]bool{1825: true, 1827: true, 1829: true, 1831: true}

// Desert bounds (Desert.AchievementDiaries.js), z -1 = any plane.
var (
	desertBox        = area{3136, 3519, 2688, 3115, -1}
	nardahBox        = area{3398, 3452, 2875, 2942, -1}
	uzerClayMine     = area{3390, 3430, 3145, 3175, -1}
	uzerTeakGrove    = area{3495, 3530, 3055, 3090, -1}
	smokeDungeon     = area{3170, 3270, 9340, 9410, -1}
	sophanemDungeon  = area{3260, 3440, 9210, 9280, -1}
	kalphiteLair     = area{3150, 3260, 9400, 9520, -1}
	nardahBalcony    = area{3434, 3452, 2898, 2920, 1}
	sophanemAltarBox = area{3278, 3285, 2770, 2778, -1}
)

// desertHeatBoxes / desertTownBoxes are desert-heat.json's
// boxes (DesertFinish inDesert; same transcription as the
// desert package's heat check).
type heatBox struct{ minX, maxX, minY, maxY, minPlane, maxPlane int }

var desertHeatBoxes = []heatBox{
	{3136, 3519, 2688, 3115, 0, 0},
	{3330, 3519, 3116, 3116, 0, 0},
	{3136, 3231, 3116, 3132, 0, 0},
	{3352, 3382, 2824, 2854, 1, 3},
	{3036, 3052, 4690, 4702, 2, 3},
}

var desertTownBoxes = []heatBox{
	{3398, 3452, 2875, 2942, 0, 0},
	{3330, 3380, 2958, 3010, 0, 0},
	{3274, 3324, 2748, 2806, 0, 0},
	{3196, 3262, 2742, 2806, 0, 0},
	{3136, 3194, 2805, 2880, 0, 0},
	{3160, 3190, 3020, 3055, 0, 0},
}

func inDesertHeat(at game.Location) bool {
	heated := false
	for _, box := range desertHeatBoxes {
		if at.X >= box.minX && at.X <= box.maxX && at.Y >= box.minY &&
			at.Y <= box.maxY && at.Z >= box.minPlane && at.Z <= box.maxPlane {
			heated = true
			break
		}
	}
	if !heated {
		return false
	}
	if at.Z != 0 {
		return true
	}
	for _, box := range desertTownBoxes {
		if at.X >= box.minX && at.X <= box.maxX && at.Y >= box.minY && at.Y <= box.maxY {
			return false
		}
	}
	return true
}

// insideAnyPlane is inside() with the z -1 any-plane sentinel.
func insideAnyPlane(at game.Location, a area) bool {
	return (a.z < 0 || at.Z == a.z) && at.X >= a.minX && at.X <= a.maxX &&
		at.Y >= a.minY && at.Y <= a.maxY
}

// countDiaryTask is the Desert/Karamja counter: increment,
// notify progress below target, complete (and reset, Desert
// style) at target. Karamja caps instead; see karamjaCount.
func (s *state) countDiaryTask(player *game.Player, attribute, diary, task string, target int) {
	value := attributeInt(player, attribute) + 1
	if value < target {
		player.SetAttribute(attribute, value)
		s.notifyTaskProgress(player, diary, task)
		return
	}
	player.SetAttribute(attribute, 0)
	s.completeDiaryTask(player, diary, task)
}

func (s *state) desertHunter(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if player == nil {
		return
	}
	switch npcID {
	case goldenWarblerNPCID:
		s.completeDiaryTask(player, desertDiary, "catch-a-golden-warbler")
	case orangeSalamanderID:
		s.completeDiaryTask(player, desertDiary, "catch-an-orange-salamander")
	}
}

func (s *state) desertMined(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil {
		return
	}
	if (itemID == clayItemID || itemID == softClayItemID) &&
		insideAnyPlane(player.Location(), uzerClayMine) {
		s.countDiaryTask(player, desertClayAttribute, desertDiary,
			"mine-5-clay-in-the-north-eastern-desert", desertClayTarget)
	} else if graniteItemIDs[itemID] {
		s.completeDiaryTask(player, desertDiary, "mine-some-granite")
	}
}

func (s *state) desertChopped(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	if player != nil && logID == teakLogsID &&
		insideAnyPlane(player.Location(), uzerTeakGrove) {
		s.completeDiaryTask(player, desertDiary, "chop-some-teak-logs-near-uzer")
	}
}

func (s *state) desertBurned(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == yewLogsID &&
		insideAnyPlane(player.Location(), nardahBalcony) {
		s.completeDiaryTask(player, desertDiary, "burn-some-yew-logs-on-the-nardah-mayor-s-balcony")
	}
}

func (s *state) desertSmithed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == mithrilPlatebodyID &&
		insideAnyPlane(player.Location(), nardahBox) {
		s.completeDiaryTask(player, desertDiary, "create-a-mithril-platebody-in-nardah")
	}
}

func (s *state) desertCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	objectID, _ := payloadInt(payload, "ObjectID")
	if player != nil && itemID == wildPieID && objectID == clayOvenObjectID &&
		insideAnyPlane(player.Location(), nardahBox) {
		s.completeDiaryTask(player, desertDiary, "bake-a-wild-pie-at-the-nardah-clay-oven")
	}
}

func (s *state) desertMixed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == combatPotion3ID &&
		insideAnyPlane(player.Location(), desertBox) {
		s.completeDiaryTask(player, desertDiary, "create-a-combat-potion-in-the-desert")
	}
}

func wornItemName(player *game.Player, slot int) string {
	return strings.ToLower(player.ItemName(player.Equipment().Get(slot).ID()))
}

func (s *state) desertNpcDeath(event *plugins.NpcDeathEvent) {
	killer, npc := event.Killer, event.NPC
	if killer == nil || npc == nil || npc.PrivateArea() != nil {
		return
	}
	at := npc.Location()
	switch name := npcDefinitionName(npc); {
	case name == "Vulture":
		s.completeDiaryTask(killer, desertDiary, "kill-a-vulture")
	case name == "Desert lizard":
		s.completeDiaryTask(killer, desertDiary, "slay-a-desert-lizard")
	case name == "Kalphite Queen":
		s.completeDiaryTask(killer, desertDiary, "kill-the-kalphite-queen")
	case name == "Dust devil" && insideAnyPlane(at, smokeDungeon) &&
		strings.Contains(wornItemName(killer, game.HeadSlot), "slayer helmet"):
		s.completeDiaryTask(killer, desertDiary, "slay-a-dust-devil-in-the-desert-cave-with-a-slay")
	case name == "Locust rider" && insideAnyPlane(at, sophanemDungeon) &&
		strings.HasPrefix(wornItemName(killer, game.WeaponSlot), "keris"):
		s.completeDiaryTask(killer, desertDiary, "defeat-a-locust-rider-with-keris")
	}
}

func (s *state) desertThieved(payload any) {
	player := payloadPlayer(payload)
	method, _ := payloadString(payload, "Method")
	target, _ := payloadString(payload, "Target")
	if player == nil || method != "pickpocket" || target != "Menaphite Thug" ||
		!attributeBool(player, desertThugKnockedAttribute) {
		return
	}
	player.SetAttribute(desertThugKnockedAttribute, false)
	s.completeDiaryTask(player, desertDiary, "knock-out-and-pickpocket-a-menaphite-thug")
}

func (s *state) desertKnockedOut(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if player == nil || (npcID != menaphiteThugID1 && npcID != menaphiteThugID2) ||
		attributeBool(player, desertThugKnockedAttribute) {
		return
	}
	player.SetAttribute(desertThugKnockedAttribute, true)
	s.notifyTaskProgress(player, desertDiary, "knock-out-and-pickpocket-a-menaphite-thug")
}

func (s *state) desertChestSearched(payload any) {
	player := payloadPlayer(payload)
	room, _ := payloadInt(payload, "Room")
	if player != nil && room == 8 {
		s.completeDiaryTask(player, desertDiary, "steal-from-the-grand-gold-chest-in-the-final-roo")
	}
}

func (s *state) desertArtefactsSold(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, desertDiary, "sell-some-artefacts-to-simon-templeton")
	}
}

func (s *state) desertSarcophagusOpened(payload any) {
	player := payloadPlayer(payload)
	room, _ := payloadInt(payload, "Room")
	if player != nil && room == 1 {
		s.completeDiaryTask(player, desertDiary, "open-the-sarcophagus-in-the-first-room-of-pyrami")
	}
}

// groundItemPosition reads the taken stack's tile: Go's
// GroundItem.Position, or a map payload's position.
func groundItemPosition(payload any) (game.Location, bool) {
	value, ok := payloadField(payload, "GroundItem")
	if !ok || value == nil {
		return game.Location{}, false
	}
	if item, ok := value.(*game.ItemOnGround); ok && item != nil {
		return item.Position, true
	}
	if at, ok := payloadLocation(value, "Position"); ok {
		return at, true
	}
	return payloadLocation(value, "position")
}

func (s *state) desertGroundItemTaken(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	at, ok := groundItemPosition(payload)
	if player == nil || itemID != potatoCactusItemID || !ok ||
		!insideAnyPlane(at, kalphiteLair) {
		return
	}
	for picked := 0; picked < amount; picked++ {
		s.countDiaryTask(player, desertPotatoAttribute, desertDiary,
			"collect-5-potato-cactus-from-the-kalphite-hive", desertPotatoTarget)
	}
}

func (s *state) desertSophanemPrayer(payload any) {
	player := payloadPlayer(payload)
	restored, _ := payloadInt(payload, "Restored")
	at, ok := payloadLocation(payload, "Location")
	if player != nil && restored >= 85 && ok &&
		insideAnyPlane(at, sophanemAltarBox) {
		s.completeDiaryTask(player, desertDiary, "restore-at-least-85-prayer-points-when-praying-a")
	}
}

// DesertFinish: Humidify waterskins + Ice Barrage.

func (s *state) cycle() int64 {
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

func (s *state) desertWaterContainers(payload any) {
	player := payloadPlayer(payload)
	if player == nil || !inDesertHeat(player.Location()) {
		return
	}
	containers, _ := payloadField(payload, "Containers")
	vessel := false
	if m, ok := containers.(map[int]int); ok && player.Inventory() != nil {
		for id := range waterskinIDs {
			if _, has := m[id]; has && player.Inventory().Contains(id) {
				vessel = true
			}
		}
	}
	if !vessel {
		return
	}
	s.mu.Lock()
	if s.pendingHumidify == nil {
		s.pendingHumidify = map[playerKey]int64{}
	}
	s.pendingHumidify[player] = s.cycle()
	s.mu.Unlock()
}

func (s *state) desertHumidified(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	s.mu.Lock()
	tick, pending := s.pendingHumidify[player]
	delete(s.pendingHumidify, player)
	s.mu.Unlock()
	if !pending || tick != s.cycle() || !inDesertHeat(player.Location()) {
		return
	}
	s.completeDiaryTask(player, desertDiary, "refill-your-waterskins-in-the-desert-using-lunar")
}

// hitSpellID / hitAccurate read the resolved hit (Go's
// *game.PendingHit; TS hit.getSpell().spellId() / isAccurate()).
func hitSpellID(event *plugins.CombatHitResolvedEvent) (int, bool) {
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil || hit.Spell() == nil {
		return 0, false
	}
	return hit.Spell().SpellID(), hit.IsAccurate()
}

func (s *state) desertHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	if attacker == nil {
		return
	}
	spellID, accurate := hitSpellID(event)
	if spellID != iceBarrageSpellID || !accurate {
		return
	}
	if inDesertHeat(attacker.Location()) && inDesertHeat(event.Target.Location()) {
		s.completeDiaryTask(attacker, desertDiary, "cast-ice-barrage-against-a-foe-in-the-desert")
	}
}

// registerDesert wires the Desert + Finish listeners.
func (s *state) registerDesert(api *plugins.Api) {
	api.PersistAttribute(desertClayAttribute, 0)
	api.PersistAttribute(desertPotatoAttribute, 0)
	api.PersistAttribute(desertThugKnockedAttribute, false)
	api.OnCustomEvent("hunter:success", s.desertHunter)
	api.OnCustomEvent("mining:success", s.desertMined)
	api.OnCustomEvent("woodcutting:success", s.desertChopped)
	api.OnCustomEvent("firemaking:success", s.desertBurned)
	api.OnCustomEvent("smithing:success", s.desertSmithed)
	api.OnCustomEvent("cooking:success", s.desertCooked)
	api.OnCustomEvent("herblore:made", s.desertMixed)
	api.OnCustomEvent("thieving:success", s.desertThieved)
	api.OnCustomEvent("thieving:blackjack-knockout", s.desertKnockedOut)
	api.OnCustomEvent("pyramid-plunder:chest-searched", s.desertChestSearched)
	api.OnCustomEvent("pyramid-plunder:sarcophagus-opened", s.desertSarcophagusOpened)
	api.OnCustomEvent("pyramid-plunder:artefacts-sold", s.desertArtefactsSold)
	api.OnCustomEvent("ground-items:taken", s.desertGroundItemTaken)
	api.OnCustomEvent("altars:prayed", s.desertSophanemPrayer)
	api.OnCustomEvent("magic:water-containers", s.desertWaterContainers)
	api.OnCustomEvent("magic:humidified", s.desertHumidified)
	api.OnCombatHitResolved(s.desertHitResolved)
	api.OnNpcDeath(s.desertNpcDeath)
}
