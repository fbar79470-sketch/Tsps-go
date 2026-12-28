package achievementdiaries

import (
	"regexp"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Falador task wiring (FaladorDiary.AchievementDiaries.js +
// FaladorDiaryRemainder.AchievementDiaries.js). Each handler
// runs after the qualifying action has already succeeded in
// the plugin that owns it; nothing here awards credit for an
// attempt or a failure. Fail-closed as in TS: the makeover,
// water-pump, Motherlode strut, oil-lantern, Sir Renitee crest
// and Rogues' Den wall-safe listeners are wired but nothing
// produces their events yet; the crystal chest has no TS
// listener here and stays unwired.
const (
	faladorDiary = "falador"

	willowChopAttribute  = "falador-diary:taverley-willow-chopped"
	grappleAttribute     = "falador-diary:north-wall-grappled"
	willowChopWindowMS   = 10 * 60 * 1000
	grappleWindowMS      = 30 * 60 * 1000
	sarahShopID          = 1309
	securityGuardNPCID   = 5442
	pumpObjectID         = 24004
	guthixAltarObjectID  = 410
	portSarimAltarObjID  = 409
	crumblingWallID      = 24222
	dwarvenMineCreviceID = 16543
	taverleyStrangeFloor = 16510
	basketID             = 5376
	wineOfZamorakID      = 245
	securityBookID       = 9003
	dwarvenHelmetID      = 11200
	bucketID             = 1925
	mindRuneID           = 558
	airRuneID            = 556
	skillcapeEmoteSlot   = 43
	whiteKnightMasterID  = 1376
	white2hSwordID       = 6609
)

var (
	faladorHairdresser = game.Location{X: 2946, Y: 3379, Z: 0}
	faladorPump        = game.Location{X: 2947, Y: 3382, Z: 0}
	rimmingtonChemist  = game.Location{X: 2934, Y: 3210, Z: 0}
	chaosTemple        = game.Location{X: 2930, Y: 3515, Z: 0}
	guthixAltar        = game.Location{X: 2925, Y: 3483, Z: 0}
	portSarimAltar     = game.Location{X: 2995, Y: 3177, Z: 0}
	faladorTeleport    = game.Location{X: 2965, Y: 3378, Z: 0}
	doricAnvil         = game.Location{X: 2950, Y: 3451, Z: 0}
	faladorFarmLoom    = game.Location{X: 3039, Y: 3287, Z: 0}
	faladorFlowerPatch = game.Location{X: 3054, Y: 3307, Z: 0}
	faladorTreePatch   = game.Location{X: 3003, Y: 3372, Z: 0}
)

var faladorAreas = map[string]area{
	"castleTop":     {2955, 2995, 3325, 3355, 3},
	"park":          {2970, 3000, 3350, 3395, 0},
	"mudskipper":    {2930, 3015, 3060, 3130, 0},
	"iceDungeon":    {3015, 3090, 9530, 9600, 0},
	"heroesDungeon": {2880, 2965, 9760, 9840, 0},
	"moleLair":      {1720, 1795, 5140, 5250, 0},
	"craftingGuild": {2915, 2950, 3265, 3305, 0},
	"faladorCity":   {2935, 3065, 3320, 3405, 0},
	"taverley":      {2860, 2960, 3380, 3480, 0},
	"eastBank":      {3006, 3020, 3350, 3362, 0},
	"dwarvenMine":   {3005, 3070, 9730, 9850, 0},
	"miningGuild":   {3035, 3068, 9735, 9756, 0},
	"warriorsGuild": {2835, 2876, 3533, 3560, 0},
	"portSarimPits": {2944, 3007, 9600, 9663, 0},
	"northWall":     {3031, 3034, 3387, 3391, 0},
	"northWallTop":  {3031, 3034, 3387, 3391, 1},
	"miningGuildW":  {3019, 3019, 9732, 9732, 0},
	"miningGuildS":  {3043, 3043, 9729, 9729, 0},
}

var (
	goldOreIDs        = map[int]bool{444: true, 445: true}
	bluriteLimbsIDs   = map[int]bool{9422: true, 15103: true}
	saradominBrewIDs  = map[int]bool{6685: true, 6686: true, 6687: true, 15269: true}
	willowLogIDs      = map[int]bool{1519: true, 1520: true, 13985: true}
	mindTiaraIDs      = map[int]bool{5529: true, 5530: true, 19250: true}
	litBullseyeIDs    = map[int]bool{4550: true}
	prospectorHelmIDs = map[int]bool{12013: true, 16245: true, 25549: true, 25550: true}
	grappleObjectIDs  = map[int]bool{17047: true, 17049: true, 17050: true}
	jumpDownObjectIDs = map[int]bool{17048: true, 17051: true, 17052: true}
)

// nearFalador is TS near(): same plane, Chebyshev radius.
func nearFalador(at, target game.Location, radius int) bool {
	return at.Z == target.Z && nearTile(at, target.X, target.Y, radius)
}

func (s *state) faladorNpcDeath(event *plugins.NpcDeathEvent) {
	killer := event.Killer
	npc := event.NPC
	if killer == nil || npc == nil || hitpoints(killer) <= 0 {
		return
	}
	at := npc.Location()
	switch name := npcDefinitionName(npc); {
	case name == "Duck" && inside(at, faladorAreas["park"]):
		s.completeDiaryTask(killer, faladorDiary, "kill-a-duck-in-falador-park")
	case name == "Mogre" && inside(at, faladorAreas["mudskipper"]):
		s.completeDiaryTask(killer, faladorDiary, "kill-a-mogre-at-mudskipper-point")
	case name == "Skeletal Wyvern" && inside(at, faladorAreas["iceDungeon"]):
		s.completeDiaryTask(killer, faladorDiary, "kill-a-skeletal-wyvern-in-the-asgarnia-ice-dunge")
	case name == "Blue dragon" && inside(at, faladorAreas["heroesDungeon"]):
		s.completeDiaryTask(killer, faladorDiary, "kill-the-blue-dragon-under-the-heroes-guild")
	case name == "Giant Mole" && inside(at, faladorAreas["moleLair"]):
		s.completeDiaryTask(killer, faladorDiary, "kill-the-giant-mole-beneath-falador-park")
	}
}

func (s *state) faladorShopOpened(payload any) {
	player := payloadPlayer(payload)
	shopID, _ := payloadInt(payload, "ShopID")
	if player != nil && shopID == sarahShopID {
		s.completeDiaryTask(player, faladorDiary, "browse-sarah-s-farm-shop")
	}
}

func (s *state) faladorWaterFilled(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	objectID, _ := payloadInt(payload, "ObjectID")
	name, _ := payloadString(payload, "Name")
	if player == nil || itemID != bucketID {
		return
	}
	if objectID != pumpObjectID && !strings.EqualFold(name, "waterpump") {
		return
	}
	if nearFalador(player.Location(), faladorPump, 2) {
		s.completeDiaryTask(player, faladorDiary, "fill-a-bucket-from-the-pump-north-of-falador-wes")
	}
}

func (s *state) faladorTiaraBound(payload any) {
	player := payloadPlayer(payload)
	tiaraID, _ := payloadInt(payload, "TiaraID")
	if player != nil && mindTiaraIDs[tiaraID] {
		s.completeDiaryTask(player, faladorDiary, "make-a-mind-tiara")
	}
}

func (s *state) faladorLanternLit(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && litBullseyeIDs[itemID] &&
		nearFalador(player.Location(), rimmingtonChemist, 4) {
		s.completeDiaryTask(player, faladorDiary, "light-a-bullseye-lantern-at-the-chemist-s-in-rim")
	}
}

func (s *state) faladorStrutRepaired(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, faladorDiary, "repair-a-broken-strut-in-the-motherlode-mine")
	}
}

func (s *state) faladorEntranaBoarded(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, faladorDiary, "take-the-boat-to-entrana")
	}
}

func (s *state) faladorMakeoverApplied(payload any) {
	player := payloadPlayer(payload)
	kind, ok := payloadInt(payload, "Type")
	if player != nil && ok && (kind == 0 || kind == 1) &&
		nearFalador(player.Location(), faladorHairdresser, 3) {
		s.completeDiaryTask(player, faladorDiary, "get-a-haircut-or-a-shave-from-the-falador-hairdr")
	}
}

func (s *state) faladorProduced(payload any) {
	player := payloadPlayer(payload)
	kind, _ := payloadString(payload, "Kind")
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && kind == "weaving" && itemID == basketID &&
		nearFalador(player.Location(), faladorFarmLoom, 2) {
		s.completeDiaryTask(player, faladorDiary, "craft-a-fruit-basket-on-the-falador-farm-loom")
	}
}

func (s *state) faladorMiningSuccess(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && goldOreIDs[itemID] &&
		inside(player.Location(), faladorAreas["craftingGuild"]) {
		s.completeDiaryTask(player, faladorDiary, "mine-some-gold-ore-at-the-crafting-guild")
	}
}

func (s *state) faladorSmithingSuccess(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && bluriteLimbsIDs[itemID] &&
		nearFalador(player.Location(), doricAnvil, 2) {
		s.completeDiaryTask(player, faladorDiary, "smith-some-blurite-limbs-on-doric-s-anvil")
	}
}

func (s *state) faladorHerbloreMade(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && saradominBrewIDs[itemID] &&
		inside(player.Location(), faladorAreas["eastBank"]) {
		s.completeDiaryTask(player, faladorDiary, "mix-a-saradomin-brew-in-falador-east-bank")
	}
}

func (s *state) faladorRunesCrafted(payload any) {
	player := payloadPlayer(payload)
	runeID, _ := payloadInt(payload, "RuneID")
	rolls, _ := payloadInt(payload, "Rolls")
	amountPerEssence, _ := payloadInt(payload, "AmountPerEssence")
	bonusRunes, _ := payloadInt(payload, "BonusRunes")
	// The Raiments of the Eye's bonus runes count (Wiki).
	made := rolls*amountPerEssence + bonusRunes
	if player == nil {
		return
	}
	if runeID == mindRuneID && made >= 140 {
		s.completeDiaryTask(player, faladorDiary, "craft-140-mind-runes-simultaneously-from-essence")
	} else if runeID == airRuneID && made >= 252 {
		s.completeDiaryTask(player, faladorDiary, "craft-252-air-runes-simultaneously-from-essence")
	}
}

func attributeMillis(player *game.Player, key string) int64 {
	switch value := player.GetAttribute(key).(type) {
	case int64:
		return value
	case int:
		return int64(value)
	case float64:
		return int64(value)
	}
	return 0
}

func (s *state) faladorWoodcut(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	if player == nil || !willowLogIDs[logID] ||
		!inside(player.Location(), faladorAreas["taverley"]) {
		return
	}
	previous := attributeMillis(player, willowChopAttribute)
	player.SetAttribute(willowChopAttribute, time.Now().UnixMilli())
	if previous == 0 {
		s.notifyTaskProgress(player, faladorDiary, "chop-and-burn-some-willow-logs-in-taverley")
	}
}

func (s *state) faladorBurned(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || !willowLogIDs[itemID] ||
		!inside(player.Location(), faladorAreas["taverley"]) {
		return
	}
	choppedAt := attributeMillis(player, willowChopAttribute)
	if choppedAt == 0 || time.Now().UnixMilli()-choppedAt > willowChopWindowMS {
		return
	}
	player.SetAttribute(willowChopAttribute, nil)
	s.completeDiaryTask(player, faladorDiary, "chop-and-burn-some-willow-logs-in-taverley")
}

func (s *state) faladorTeleported(payload any) {
	player := payloadPlayer(payload)
	name, _ := payloadString(payload, "Name")
	if player == nil ||
		strings.ToLower(strings.TrimSpace(name)) != "falador teleport" {
		return
	}
	if nearFalador(player.Location(), faladorTeleport, 3) {
		s.completeDiaryTask(player, faladorDiary, "teleport-to-falador")
	}
}

func (s *state) faladorTelegrab(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	position, ok := payloadLocation(payload, "Position")
	if player != nil && itemID == wineOfZamorakID && ok &&
		nearFalador(position, chaosTemple, 6) {
		s.completeDiaryTask(player, faladorDiary, "telegrab-some-wine-of-zamorak-at-the-chaos-templ")
	}
}

func (s *state) faladorThieved(payload any) {
	player := payloadPlayer(payload)
	kind, _ := payloadString(payload, "Kind")
	succeeded, _ := payloadBool(payload, "Succeeded")
	npc := npcField(payload, "NPC")
	if player == nil || kind != "pickpocket" || !succeeded || npc == nil ||
		npcDefinitionName(npc) != "Guard" {
		return
	}
	if inside(npc.Location(), faladorAreas["faladorCity"]) {
		s.completeDiaryTask(player, faladorDiary, "pickpocket-a-falador-guard")
	}
}

func (s *state) faladorAgility(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	if player == nil {
		return
	}
	switch objectID {
	case crumblingWallID:
		s.completeDiaryTask(player, faladorDiary, "climb-over-the-western-falador-wall")
	case dwarvenMineCreviceID:
		s.completeDiaryTask(player, faladorDiary, "squeeze-through-the-crevice-in-the-dwarven-mines")
	case taverleyStrangeFloor:
		s.completeDiaryTask(player, faladorDiary, "jump-over-the-strange-floor-in-taverley-dungeon")
	}
	// Remainder: grapple up and then jump off the north wall.
	method, _ := payloadString(payload, "Method")
	at, ok := payloadLocation(payload, "Location")
	if !ok {
		return
	}
	if grappleObjectIDs[objectID] && method == "grapple" &&
		inside(at, faladorAreas["northWall"]) {
		previous := attributeMillis(player, grappleAttribute)
		player.SetAttribute(grappleAttribute, time.Now().UnixMilli())
		if previous == 0 {
			s.notifyTaskProgress(player, faladorDiary, "grapple-up-and-then-jump-off-the-north-falador-w")
		}
		return
	}
	if !jumpDownObjectIDs[objectID] || !inside(at, faladorAreas["northWallTop"]) {
		return
	}
	grappledAt := attributeMillis(player, grappleAttribute)
	if grappledAt == 0 || time.Now().UnixMilli()-grappledAt > grappleWindowMS {
		return
	}
	player.SetAttribute(grappleAttribute, nil)
	s.completeDiaryTask(player, faladorDiary, "grapple-up-and-then-jump-off-the-north-falador-w")
}

// wornPiece is one armour-set slot: TS matches the worn item's
// name; Go also accepts any item id carrying that name.
type wornPiece struct {
	slot  int
	names []string
	ids   map[int]bool
}

var initiateSet = []wornPiece{
	{game.HeadSlot, []string{"Initiate sallet"}, map[int]bool{5574: true, 5611: true}},
	{game.BodySlot, []string{"Initiate hauberk"}, map[int]bool{5575: true, 5612: true, 10619: true}},
	{game.LegSlot, []string{"Initiate cuisse"}, map[int]bool{5576: true, 5613: true}},
}

var proselyteSet = []wornPiece{
	{game.HeadSlot, []string{"Proselyte sallet"}, map[int]bool{9672: true, 9673: true, 20563: true}},
	{game.BodySlot, []string{"Proselyte hauberk"}, map[int]bool{9674: true, 9675: true, 10620: true, 20564: true}},
	{game.LegSlot, []string{"Proselyte cuisse", "Proselyte tasset"},
		map[int]bool{9676: true, 9677: true, 9678: true, 9679: true, 20565: true}},
}

func wearsAll(player *game.Player, set []wornPiece) bool {
	for _, piece := range set {
		id := player.Equipment().Get(piece.slot).ID()
		if piece.ids[id] {
			continue
		}
		name := player.ItemName(id)
		matched := false
		for _, expected := range piece.names {
			if name == expected {
				matched = true
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func (s *state) faladorAltarPrayed(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	at, ok := payloadLocation(payload, "Location")
	if player == nil || !ok {
		return
	}
	if objectID == guthixAltarObjectID && nearFalador(at, guthixAltar, 2) &&
		wearsAll(player, initiateSet) {
		s.completeDiaryTask(player, faladorDiary, "pray-at-the-altar-of-guthix-in-taverley-whilst-w")
	} else if objectID == portSarimAltarObjID && nearFalador(at, portSarimAltar, 2) &&
		wearsAll(player, proselyteSet) {
		s.completeDiaryTask(player, faladorDiary, "recharge-your-prayer-in-the-port-sarim-church-wh")
	}
}

func (s *state) faladorEquipmentChanged(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	if player.Equipment().Get(game.HeadSlot).ID() == dwarvenHelmetID &&
		inside(player.Location(), faladorAreas["dwarvenMine"]) {
		s.completeDiaryTask(player, faladorDiary, "equip-a-dwarven-helmet-within-the-dwarven-mines")
	}
}

func (s *state) faladorEmote(payload any) {
	player := payloadPlayer(payload)
	slot, ok := payloadInt(payload, "Slot")
	if player != nil && ok && slot == skillcapeEmoteSlot &&
		inside(player.Location(), faladorAreas["castleTop"]) {
		s.completeDiaryTask(player, faladorDiary, "perform-a-skillcape-or-quest-cape-emote-at-the-t")
	}
}

func (s *state) faladorWarriorsGuildEntered(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		s.completeDiaryTask(event.Player, faladorDiary, "enter-the-warriors-guild")
	}
}

func (s *state) faladorMiningGuildEntered(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	head := event.Player.Equipment().Get(game.HeadSlot).ID()
	if prospectorHelmIDs[head] {
		s.completeDiaryTask(event.Player, faladorDiary, "enter-the-mining-guild-wearing-a-prospector-helm")
	}
}

func (s *state) faladorRatPitsEntered(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		s.completeDiaryTask(event.Player, faladorDiary, "visit-the-port-sarim-rat-pits")
	}
}

func hasSecurityBook(player *game.Player) bool {
	if inventory := player.Inventory(); inventory != nil &&
		inventory.Contains(securityBookID) {
		return true
	}
	for tab := 0; tab < player.BankCount(); tab++ {
		if bank := player.Bank(tab); bank != nil &&
			bank.GetAmount(securityBookID) > 0 {
			return true
		}
	}
	return false
}

func (s *state) faladorDialogueCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != securityGuardNPCID || event.Player == nil {
		return nil
	}
	switch {
	case strings.Contains(event.Text, "does not already have a security book"):
		answer := !hasSecurityBook(event.Player)
		return &answer
	case strings.Contains(event.Text, "already has a security book"):
		answer := hasSecurityBook(event.Player)
		return &answer
	}
	return nil
}

var securityBookText = regexp.MustCompile(`(?i)security book`)

func (s *state) faladorDialogueAction(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if player == nil || npcID != securityGuardNPCID {
		return
	}
	stepID, _ := payloadString(payload, "StepID")
	action, _ := payloadString(payload, "Action")
	text, _ := payloadString(payload, "Text")
	givesBook := stepID == "Uj1iZS" || stepID == "ujI56T" ||
		(action == "receive" && securityBookText.MatchString(text))
	if !givesBook {
		return
	}
	if !hasSecurityBook(player) {
		if inventory := player.Inventory(); inventory != nil {
			inventory.AddItem(game.NewItem(securityBookID, 1))
		}
		if !hasSecurityBook(player) {
			return
		}
	}
	s.completeDiaryTask(player, faladorDiary, "claim-a-security-book-from-the-security-guard-at")
}

// FaladorDiaryRemainder: the seven remaining gameplay tasks.

func (s *state) faladorCrestIdentified(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, faladorDiary, "find-out-what-your-family-crest-is-from-sir-reni")
	}
}

func (s *state) faladorCrestChanged(payload any) {
	player := payloadPlayer(payload)
	crest, _ := payloadString(payload, "Crest")
	previous, _ := payloadString(payload, "Previous")
	if player != nil && crest == "Saradomin" && previous != "Saradomin" {
		s.completeDiaryTask(player, faladorDiary, "change-your-family-crest-to-the-saradomin-symbol")
	}
}

func patchAt(payload any, at game.Location) bool {
	patch, ok := payloadField(payload, "Patch")
	if !ok || patch == nil {
		return false
	}
	x, _ := payloadInt(patch, "X")
	y, _ := payloadInt(patch, "Y")
	z, _ := payloadInt(patch, "Z")
	return x == at.X && y == at.Y && z == at.Z
}

func (s *state) faladorScarecrow(payload any) {
	player := payloadPlayer(payload)
	if player != nil && patchAt(payload, faladorFlowerPatch) {
		s.completeDiaryTask(player, faladorDiary, "place-a-scarecrow-in-the-falador-farming-patch")
	}
}

func (s *state) faladorRoots(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	amount, _ := payloadInt(payload, "Amount")
	if player == nil || crop != "MAGIC" || amount < 3 {
		return
	}
	if patchAt(payload, faladorTreePatch) {
		s.completeDiaryTask(player, faladorDiary, "find-at-least-3-magic-roots-at-once-when-digging")
	}
}

func (s *state) faladorWallSafe(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, faladorDiary, "crack-a-wall-safe-within-rogues-den")
	}
}

func (s *state) faladorShopPurchase(payload any) {
	player := payloadPlayer(payload)
	shopID, _ := payloadInt(payload, "ShopID")
	itemID, _ := payloadInt(payload, "ItemID")
	originalStock, _ := payloadBool(payload, "OriginalStock")
	if player == nil || shopID != whiteKnightMasterID ||
		itemID != white2hSwordID || !originalStock {
		return
	}
	request := map[string]any{"player": player, "key": "wanted", "complete": nil}
	s.emit("quest:is-complete", request)
	if complete, _ := request["complete"].(bool); complete {
		s.completeDiaryTask(player, faladorDiary, "purchase-a-white-2h-sword-from-sir-vyvin")
	}
}

func zoneOf(bounds area) *plugins.Zone {
	return &plugins.Zone{
		MinX: bounds.minX, MaxX: bounds.maxX,
		MinY: bounds.minY, MaxY: bounds.maxY,
		Levels: []int{bounds.z},
	}
}

// registerFalador wires the Falador + Remainder listeners.
func (s *state) registerFalador(api *plugins.Api) {
	api.OnNpcDeath(s.faladorNpcDeath)
	api.OnCustomEvent("shop:opened", s.faladorShopOpened)
	api.OnCustomEvent("water-source:filled", s.faladorWaterFilled)
	api.OnCustomEvent("runecrafting:tiara", s.faladorTiaraBound)
	api.OnCustomEvent("oil-lights:lit", s.faladorLanternLit)
	api.OnCustomEvent("motherlode:strut-repaired", s.faladorStrutRepaired)
	api.OnCustomEvent("entrana:boarded", s.faladorEntranaBoarded)
	api.OnCustomEvent("makeover:applied", s.faladorMakeoverApplied)
	api.OnCustomEvent("skills:produced", s.faladorProduced)
	api.OnCustomEvent("mining:success", s.faladorMiningSuccess)
	api.OnCustomEvent("smithing:success", s.faladorSmithingSuccess)
	api.OnCustomEvent("herblore:made", s.faladorHerbloreMade)
	api.OnCustomEvent("runecrafting:success", s.faladorRunesCrafted)
	api.OnCustomEvent("woodcutting:success", s.faladorWoodcut)
	api.OnCustomEvent("firemaking:success", s.faladorBurned)
	api.OnCustomEvent("spell:teleport-arrival", s.faladorTeleported)
	api.OnCustomEvent("magic:telekinetic-grab", s.faladorTelegrab)
	api.OnCustomEvent("thieving:done", s.faladorThieved)
	api.OnCustomEvent("agility:obstacle", s.faladorAgility)
	api.OnCustomEvent("altar:prayed", s.faladorAltarPrayed)
	api.OnCustomEvent("equipment:changed", s.faladorEquipmentChanged)
	api.OnCustomEvent("player:emote", s.faladorEmote)
	api.OnCustomEvent("npc-dialogue:action", s.faladorDialogueAction)
	api.OnNpcDialogueCondition(s.faladorDialogueCondition)
	api.OnZoneEnter(zoneOf(faladorAreas["warriorsGuild"]), s.faladorWarriorsGuildEntered)
	api.OnZoneEnter(zoneOf(faladorAreas["miningGuild"]), s.faladorMiningGuildEntered)
	// The two members' entrances are south of their
	// north-facing doors (cache locs 30365/30366).
	api.OnZoneEnter(zoneOf(faladorAreas["miningGuildW"]), s.faladorMiningGuildEntered)
	api.OnZoneEnter(zoneOf(faladorAreas["miningGuildS"]), s.faladorMiningGuildEntered)
	api.OnZoneEnter(zoneOf(faladorAreas["portSarimPits"]), s.faladorRatPitsEntered)
	api.OnCustomEvent("sir-renitee:crest-identified", s.faladorCrestIdentified)
	api.OnCustomEvent("sir-renitee:crest-changed", s.faladorCrestChanged)
	api.OnCustomEvent("farming:scarecrow", s.faladorScarecrow)
	api.OnCustomEvent("farming:roots", s.faladorRoots)
	api.OnCustomEvent("rogues-den:lobby-safe-cracked", s.faladorWallSafe)
	api.OnCustomEvent("shop:purchase", s.faladorShopPurchase)
}
