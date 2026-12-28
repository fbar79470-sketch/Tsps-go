package achievementdiaries

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Varrock task wiring (VarrockDiary.AchievementDiaries.js +
// VarrockDiaryFinish.AchievementDiaries.js), plus the
// EdgevilleDungeon diary unit's pipe/Vannaka fold-ins (their
// producers already exist in Go). Fail-closed as in TS: the
// balloon, digsite-pendant, Apothecary, kitten-colour, Asyff
// and white-tree-fruit listeners are wired but nothing
// produces their events yet; Haig/Orlando read museum:get-kudos,
// which no Go content answers (kudos stays 0). Sawmill
// tasks complete via diary:task from the Sawmill plugin
// (Phase 96); the skull-sceptre teleport task likewise from
// Stronghold of Security (Phase 97). Stray Dogs, Champions'
// Guild, Tolna and canoes have no TS listener here and stay
// unwired.
const (
	varrockDiary = "varrock"

	yewChoppedAttribute    = "varrock-diary:yew-chopped"
	bowlSpunAttribute      = "varrock-diary:bowl-spun"
	sosEmotesAttribute     = "varrock-diary:sos-emotes"
	dartTipsAttribute      = "varrock-diary:rune-dart-tips"
	dartsAttribute         = "varrock-diary:rune-darts"
	lunarPlanksAttribute   = "varrock-diary:lunar-planks"
	spottierTradedAttr     = "varrock-diary:spottier-cape-traded"
	dartTarget             = 10
	lunarPlankTarget       = 20
	newspaperPrice         = 50
	haigKudos              = 50
	orlandoKudos           = 153
	bennyNPCID             = 5216
	curatorHaigHalenNPCID  = 5214
	orlandoSmithNPCID      = 6001
	vannakaMasterID        = 3
	edgevillePipeObjectID  = 16511
	spottierCapeID         = 10071
	yewRootsID             = 6049
	varrockTreePatchID     = 8390
	grandExchangeTreeX     = 3184
	grandExchangeTreeY     = 3509
	varrockTreePatchX      = 3228
	varrockTreePatchY      = 3458
	edgevillePipeY         = 9906
	edgevillePipeMinX      = 3149
	edgevillePipeMaxX      = 3155
	ironOreID              = 440
	rawTroutID             = 335
	earthRuneID            = 557
	unfiredBowlID          = 1791
	bowlID                 = 1923
	coinsID                = 995
	newspaperID            = 11169
	yewLogsID              = 1515
	superCombatPotion4ID   = 12695
	summerPieID            = 7218
	runeDartTipID          = 824
	runeDartID             = 811
	mahoganyPlankID        = 8782
	strongholdEmoteSlotMin = 28
	strongholdEmoteSlotMax = 31
)

var varrockAreas = map[string]area{
	"southEastMine":     {3278, 3296, 3360, 3378, 0},
	"lumberYard":        {3290, 3325, 3488, 3520, 0},
	"barbarianRiver":    {3090, 3125, 3410, 3445, 0},
	"barbarianPottery":  {3078, 3093, 3400, 3416, 0},
	"varrockCity":       {3150, 3280, 3360, 3520, 0},
	"southVarrockFence": {3236, 3244, 3329, 3340, 0},
	"varrockChurchTop":  {3245, 3265, 3470, 3490, 3},
	"varrockWestBank":   {3179, 3191, 3431, 3446, 0},
	"cookingGuild":      {3136, 3153, 3446, 3460, 1},
}

// publicAt is TS publicAt: no private area, inside the bounds.
func publicAt(player *game.Player, bounds area) bool {
	return player != nil && player.PrivateArea() == nil &&
		inside(player.Location(), bounds)
}

func nearTile(at game.Location, x, y, distance int) bool {
	dx := at.X - x
	if dx < 0 {
		dx = -dx
	}
	dy := at.Y - y
	if dy < 0 {
		dy = -dy
	}
	return dx <= distance && dy <= distance
}

// objectNameOf reads the payload object's definition name: a
// literal ObjectName field when the payload carries one, else
// the object manager's definition for the object's id (the Go
// attempt payloads carry the object, not its name). No
// resolver = "" = fail-closed, as in TS.
func (s *state) objectNameOf(payload any, player *game.Player) string {
	if name, ok := payloadString(payload, "ObjectName"); ok && name != "" {
		return name
	}
	value, ok := payloadField(payload, "Object")
	if !ok || s.api == nil {
		return ""
	}
	object, ok := value.(interface{ ID() int })
	if !ok || object == nil {
		return ""
	}
	manager := s.api.GetObjectManager()
	if manager == nil {
		return ""
	}
	if definition := manager.Definition(object.ID(), player); definition != nil {
		return definition.Name()
	}
	return ""
}

func (s *state) varrockMined(payload any) {
	player := payloadPlayer(payload)
	success, _ := payloadBool(payload, "Success")
	oreID, _ := payloadInt(payload, "OreID")
	if !success || oreID != ironOreID {
		return
	}
	// The rock's own name, so another ore's success at the
	// same site cannot count. Go's attempt payload names the
	// rock directly; the object definition is the fallback.
	rock, _ := payloadString(payload, "Rock")
	if rock == "" {
		rock = s.objectNameOf(payload, player)
	}
	if rock != "Iron rocks" || !publicAt(player, varrockAreas["southEastMine"]) {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "mine-some-iron-in-the-south-east-mining-patch-ne")
}

func (s *state) varrockChopped(payload any) {
	player := payloadPlayer(payload)
	success, _ := payloadBool(payload, "Success")
	if !success || player == nil {
		return
	}
	switch name := s.objectNameOf(payload, player); {
	case name == "Dying tree" && publicAt(player, varrockAreas["lumberYard"]):
		s.completeDiaryTask(player, varrockDiary, "chop-down-a-dying-tree-in-the-lumber-yard")
	case name == "Yew tree" && publicAt(player, varrockAreas["varrockCity"]):
		if !attributeBool(player, yewChoppedAttribute) {
			player.SetAttribute(yewChoppedAttribute, true)
			s.notifyTaskProgress(player, varrockDiary, "chop-some-yew-logs-in-varrock-and-burn-them-at-t")
		}
	}
}

func (s *state) varrockAgility(payload any) {
	player := payloadPlayer(payload)
	shortcut, _ := payloadString(payload, "Shortcut")
	if shortcut == "Fence (Varrock)" && publicAt(player, varrockAreas["southVarrockFence"]) {
		s.completeDiaryTask(player, varrockDiary, "jump-over-the-fence-south-of-varrock")
	}
	// EdgevilleDungeon fold-in: the obstacle pipe.
	objectID, _ := payloadInt(payload, "ObjectID")
	at, ok := payloadLocation(payload, "Location")
	if player != nil && ok && objectID == edgevillePipeObjectID &&
		at.Y == edgevillePipeY && at.X >= edgevillePipeMinX && at.X <= edgevillePipeMaxX {
		s.completeDiaryTask(player, varrockDiary, "squeeze-through-an-obstacle-pipe-in-edgeville-du")
	}
}

func (s *state) varrockFished(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID != rawTroutID || !publicAt(player, varrockAreas["barbarianRiver"]) {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "catch-some-trout-in-the-river-lum-at-barbarian-v")
}

func (s *state) varrockRunesCrafted(payload any) {
	player := payloadPlayer(payload)
	runeID, _ := payloadInt(payload, "RuneID")
	if player == nil || runeID != earthRuneID {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "craft-some-earth-runes-from-essence")
	rolls, _ := payloadInt(payload, "Rolls")
	amountPerEssence, _ := payloadInt(payload, "AmountPerEssence")
	bonusRunes, _ := payloadInt(payload, "BonusRunes")
	if rolls*amountPerEssence+bonusRunes >= 100 {
		s.completeDiaryTask(player, varrockDiary, "craft-100-or-more-earth-runes-simultaneously-fro")
	}
}

func (s *state) varrockPotteryMade(payload any) {
	player := payloadPlayer(payload)
	kind, _ := payloadString(payload, "Kind")
	itemID, _ := payloadInt(payload, "ItemID")
	if kind != "pottery" || !publicAt(player, varrockAreas["barbarianPottery"]) {
		return
	}
	if itemID == unfiredBowlID && !attributeBool(player, bowlSpunAttribute) {
		player.SetAttribute(bowlSpunAttribute, true)
		s.notifyTaskProgress(player, varrockDiary, "spin-a-bowl-on-the-pottery-wheel-and-fire-it-in")
	}
	if itemID == bowlID && attributeBool(player, bowlSpunAttribute) {
		player.SetAttribute(bowlSpunAttribute, false)
		s.completeDiaryTask(player, varrockDiary, "spin-a-bowl-on-the-pottery-wheel-and-fire-it-in")
	}
}

var newspaperText = regexp.MustCompile(`(?i)newspaper`)

func (s *state) varrockDialogueAction(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	action, _ := payloadString(payload, "Action")
	target, _ := payloadString(payload, "Target")
	if action == "open_shop" && target == "Thessalia's Fine Clothes." {
		s.completeDiaryTask(player, varrockDiary, "browse-thessalia-s-store")
	}
	npcID, _ := payloadInt(payload, "NpcId")
	text, _ := payloadString(payload, "Text")
	if action == "receive" && npcID == bennyNPCID && newspaperText.MatchString(text) {
		s.buyNewspaper(payload, player)
	}
}

// buyNewspaper is Benny's "Sure, here you go..." step: the
// Wiki transcript has no item/coin action of its own.
func (s *state) buyNewspaper(payload any, player *game.Player) {
	setPayloadField(payload, "Handled", true)
	inventory := player.Inventory()
	if inventory == nil || inventory.GetAmount(coinsID) < newspaperPrice ||
		inventory.GetFreeSlots() == 0 {
		setPayloadField(payload, "End", true)
		return
	}
	inventory.Delete(coinsID, newspaperPrice)
	inventory.Adds(newspaperID, 1)
	s.completeDiaryTask(player, varrockDiary, "buy-a-newspaper")
}

// varrockDialogueCondition is Benny's coin guard, so the "no
// cash" branch is not the unresolved default.
func (s *state) varrockDialogueCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != bennyNPCID || event.Player == nil {
		return nil
	}
	text := strings.ToLower(event.Text)
	enough := false
	if inventory := event.Player.Inventory(); inventory != nil {
		enough = inventory.GetAmount(coinsID) >= newspaperPrice
	}
	switch {
	case strings.Contains(text, "does not have at least 50 coins"):
		answer := !enough
		return &answer
	case strings.Contains(text, "has at least 50 coins"):
		return &enough
	}
	return nil
}

func (s *state) kudos(player *game.Player) int {
	request := map[string]any{"player": player, "kudos": 0}
	s.emit("museum:get-kudos", request)
	kudos, _ := payloadInt(request, "kudos")
	return kudos
}

func (s *state) varrockSpoken(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if player == nil {
		return
	}
	if npcID == curatorHaigHalenNPCID && s.kudos(player) >= haigKudos {
		s.completeDiaryTask(player, varrockDiary, "speak-to-haig-halen-after-obtaining-at-least-50")
	}
	if npcID == orlandoSmithNPCID && s.kudos(player) >= orlandoKudos {
		s.completeDiaryTask(player, varrockDiary, "speak-to-orlando-smith-when-you-have-achieved-15")
	}
}

func aliveNotDying(player *game.Player) bool {
	return player != nil && hitpoints(player) > 0 && !player.IsDying()
}

func (s *state) varrockTeleported(payload any) {
	player := payloadPlayer(payload)
	if !aliveNotDying(player) {
		return
	}
	name, _ := payloadString(payload, "Name")
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "varrock teleport":
		s.completeDiaryTask(player, varrockDiary, "cast-the-teleport-to-varrock-spell")
	case "paddewwa teleport":
		s.completeDiaryTask(player, varrockDiary, "teleport-to-paddewwa")
	}
}

func (s *state) varrockSpiritTree(payload any) {
	player := payloadPlayer(payload)
	if player == nil || player.PrivateArea() != nil {
		return
	}
	tree, _ := payloadString(payload, "Tree")
	if tree == "Grand Exchange" ||
		nearTile(player.Location(), grandExchangeTreeX, grandExchangeTreeY, 8) {
		s.completeDiaryTask(player, varrockDiary, "use-the-spirit-tree-north-of-varrock")
	}
}

func (s *state) varrockBalloon(payload any) {
	player := payloadPlayer(payload)
	station, _ := payloadString(payload, "Station")
	origin, _ := payloadField(payload, "Origin")
	originStation, _ := payloadString(origin, "Station")
	originPublic, _ := payloadBool(origin, "IsPublic")
	opensRoute, _ := payloadBool(payload, "OpensRoute")
	if player == nil || station == "varrock" || originStation != "varrock" ||
		!originPublic || opensRoute || !aliveNotDying(player) {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "use-the-balloon-to-travel-from-varrock")
}

func (s *state) varrockJewelleryTeleport(payload any) {
	player := payloadPlayer(payload)
	key, _ := payloadString(payload, "Key")
	label, _ := payloadString(payload, "Label")
	if player == nil || key != "digsite" || label != "Digsite" ||
		!aliveNotDying(player) {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "teleport-to-the-digsite-using-a-digsite-pendant")
}

func attributeIntSlice(player *game.Player, key string) []int {
	switch value := player.GetAttribute(key).(type) {
	case []int:
		return append([]int(nil), value...)
	case []any:
		seen := make([]int, 0, len(value))
		for _, entry := range value {
			switch number := entry.(type) {
			case float64:
				seen = append(seen, int(number))
			case int:
				seen = append(seen, number)
			case int64:
				seen = append(seen, int(number))
			}
		}
		return seen
	}
	return nil
}

func (s *state) varrockEmote(payload any) {
	player := payloadPlayer(payload)
	slot, ok := payloadInt(payload, "Slot")
	if player == nil || !ok || slot < strongholdEmoteSlotMin ||
		slot > strongholdEmoteSlotMax {
		return
	}
	seen := attributeIntSlice(player, sosEmotesAttribute)
	alreadySeen := false
	for _, entry := range seen {
		if entry == slot {
			alreadySeen = true
		}
	}
	if !alreadySeen {
		seen = append(seen, slot)
	}
	player.SetAttribute(sosEmotesAttribute, seen)
	if len(seen) >= strongholdEmoteSlotMax-strongholdEmoteSlotMin+1 {
		s.completeDiaryTask(player, varrockDiary, "perform-the-4-emotes-from-the-stronghold-of-secu")
	} else if !alreadySeen {
		s.notifyTaskProgress(player, varrockDiary, "perform-the-4-emotes-from-the-stronghold-of-secu")
	}
}

func (s *state) varrockBurned(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID != yewLogsID || !publicAt(player, varrockAreas["varrockChurchTop"]) ||
		!attributeBool(player, yewChoppedAttribute) {
		return
	}
	player.SetAttribute(yewChoppedAttribute, false)
	s.completeDiaryTask(player, varrockDiary, "chop-some-yew-logs-in-varrock-and-burn-them-at-t")
}

// resetYewOnOtherTask: completing or updating any other diary
// task resets the yew progress (Wiki); a repeat of a task
// already done is neither (progress only emits on change).
func (s *state) resetYewOnOtherTask(payload any) {
	player := payloadPlayer(payload)
	diary, _ := payloadString(payload, "Diary")
	task, _ := payloadString(payload, "Task")
	if player == nil ||
		(diary == varrockDiary && task == "chop-some-yew-logs-in-varrock-and-burn-them-at-t") {
		return
	}
	player.SetAttribute(yewChoppedAttribute, false)
}

func (s *state) varrockPotionMade(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID != superCombatPotion4ID || !publicAt(player, varrockAreas["varrockWestBank"]) {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "create-a-super-combat-potion-in-varrock-west-ban")
}

func (s *state) varrockCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID != summerPieID || !publicAt(player, varrockAreas["cookingGuild"]) {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "bake-a-summer-pie-in-the-cooking-guild")
}

func (s *state) varrockDartTips(payload any) {
	player := payloadPlayer(payload)
	kind, _ := payloadString(payload, "Kind")
	itemID, _ := payloadInt(payload, "ItemID")
	if kind != "smith" || itemID != runeDartTipID ||
		!publicAt(player, varrockAreas["varrockCity"]) {
		return
	}
	amount, ok := payloadInt(payload, "Amount")
	if !ok || amount == 0 {
		amount = 1
	}
	s.countDarts(player, dartTipsAttribute, amount)
}

func (s *state) varrockDartsFletched(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID != runeDartID || !publicAt(player, varrockAreas["varrockCity"]) {
		return
	}
	amount, ok := payloadInt(payload, "Amount")
	if !ok || amount == 0 {
		amount = 1
	}
	s.countDarts(player, dartsAttribute, amount)
}

func (s *state) countDarts(player *game.Player, attribute string, amount int) {
	previous := attributeInt(player, attribute)
	next := previous + amount
	if next > dartTarget {
		next = dartTarget
	}
	player.SetAttribute(attribute, next)
	if attributeInt(player, dartTipsAttribute) >= dartTarget &&
		attributeInt(player, dartsAttribute) >= dartTarget {
		s.completeDiaryTask(player, varrockDiary, "smith-and-fletch-ten-rune-darts-within-varrock")
	} else if next > previous {
		s.notifyTaskProgress(player, varrockDiary, "smith-and-fletch-ten-rune-darts-within-varrock")
	}
}

// varrockLunarPlank is Plank Make's repeat task: one event per
// genuine log conversion, an end event on interruption.
func (s *state) varrockLunarPlank(payload any) {
	player := payloadPlayer(payload)
	plankID, _ := payloadInt(payload, "PlankID")
	if plankID != mahoganyPlankID || !publicAt(player, varrockAreas["lumberYard"]) {
		return
	}
	made := attributeInt(player, lunarPlanksAttribute) + 1
	if made >= lunarPlankTarget {
		player.SetAttribute(lunarPlanksAttribute, 0)
		s.completeDiaryTask(player, varrockDiary, "use-lunar-magic-to-make-20-mahogany-planks-at-th")
	} else {
		player.SetAttribute(lunarPlanksAttribute, made)
		s.notifyTaskProgress(player, varrockDiary, "use-lunar-magic-to-make-20-mahogany-planks-at-th")
	}
}

func (s *state) varrockLunarPlankBatchEnded(payload any) {
	if player := payloadPlayer(payload); player != nil {
		player.SetAttribute(lunarPlanksAttribute, 0)
	}
}

// VarrockDiaryFinish: the five tasks whose normal gameplay
// lives in other plugins (Apothecary, Gertrude, Asyff, Garden
// of Tranquillity, Farming); this only names them and listens
// for their success events.

func (s *state) varrockApothecary(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, varrockDiary, "have-the-apothecary-in-varrock-make-you-a-streng")
	}
}

func (s *state) varrockKittenColour(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, varrockDiary, "select-a-colour-for-your-kitten")
	}
}

func (s *state) varrockWhiteTreeFruit(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, varrockDiary, "pick-a-white-tree-fruit")
	}
}

func (s *state) varrockSpottierCapeTraded(payload any) {
	if player := payloadPlayer(payload); player != nil {
		player.SetAttribute(spottierTradedAttr, true)
	}
}

// varrockEquippedSpottierCape: only the act of equipping the
// cape credits it; a cape already worn before the trade is not
// credited by some later, unrelated equipment change. Go's
// equipment:changed carries no change detail today, so this
// stays fail-closed until it does (named in the phase plan).
func (s *state) varrockEquippedSpottierCape(payload any) {
	player := payloadPlayer(payload)
	equipped, _ := payloadBool(payload, "Equipped")
	itemID, _ := payloadInt(payload, "ItemID")
	if !equipped || itemID != spottierCapeID || player == nil ||
		!player.IsRegistered() || !attributeBool(player, spottierTradedAttr) {
		return
	}
	if player.Equipment().Get(game.CapeSlot).ID() != spottierCapeID {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "trade-furs-with-the-fancy-dress-seller-for-a-spo")
}

func (s *state) varrockRootsCollected(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || crop != "YEW" || itemID != yewRootsID {
		return
	}
	patch, ok := payloadField(payload, "Patch")
	if !ok || patch == nil {
		return
	}
	patchID, _ := payloadInt(patch, "ID")
	x, _ := payloadInt(patch, "X")
	y, _ := payloadInt(patch, "Y")
	z, _ := payloadInt(patch, "Z")
	if patchID != varrockTreePatchID || x != varrockTreePatchX ||
		y != varrockTreePatchY || z != 0 {
		return
	}
	if amount, _ := payloadInt(payload, "Amount"); amount < 2 {
		return
	}
	s.completeDiaryTask(player, varrockDiary, "collect-at-least-2-yew-roots-from-the-tree-patch")
}

// varrockSlayerAssigned is the EdgevilleDungeon fold-in:
// a Slayer task from Vannaka.
func (s *state) varrockSlayerAssigned(payload any) {
	player := payloadPlayer(payload)
	master, ok := payloadInt(payload, "Master")
	if player != nil && ok && master == vannakaMasterID {
		s.completeDiaryTask(player, varrockDiary, "get-a-slayer-task-from-vannaka")
	}
}

// registerVarrock wires the Varrock + Finish listeners.
func (s *state) registerVarrock(api *plugins.Api) {
	api.PersistAttribute(yewChoppedAttribute, false)
	api.PersistAttribute(bowlSpunAttribute, false)
	api.PersistAttribute(sosEmotesAttribute, []int{})
	api.PersistAttribute(dartTipsAttribute, 0)
	api.PersistAttribute(dartsAttribute, 0)
	api.PersistAttribute(lunarPlanksAttribute, 0)
	api.PersistAttribute(spottierTradedAttr, false)
	api.OnCustomEvent("mining:attempt", s.varrockMined)
	api.OnCustomEvent("woodcutting:attempt", s.varrockChopped)
	api.OnCustomEvent("fishing:success", s.varrockFished)
	api.OnCustomEvent("agility:obstacle", s.varrockAgility)
	api.OnCustomEvent("runecrafting:success", s.varrockRunesCrafted)
	api.OnCustomEvent("skills:produced", s.varrockPotteryMade)
	api.OnCustomEvent("npc-dialogue:action", s.varrockDialogueAction)
	api.OnCustomEvent("npc-dialogue:line", s.varrockSpoken)
	api.OnNpcDialogueCondition(s.varrockDialogueCondition)
	api.OnCustomEvent("spell:teleport-arrival", s.varrockTeleported)
	api.OnCustomEvent("spirit-trees:travelled", s.varrockSpiritTree)
	api.OnCustomEvent("balloon-transport:passenger-arrival", s.varrockBalloon)
	api.OnCustomEvent("jewellery:teleport-arrival", s.varrockJewelleryTeleport)
	api.OnCustomEvent("player:emote", s.varrockEmote)
	api.OnCustomEvent("firemaking:success", s.varrockBurned)
	api.OnCustomEvent("diary:task-completed", s.resetYewOnOtherTask)
	api.OnCustomEvent("diary:task-progressed", s.resetYewOnOtherTask)
	api.OnCustomEvent("herblore:made", s.varrockPotionMade)
	api.OnCustomEvent("cooking:success", s.varrockCooked)
	api.OnCustomEvent("skills:produced", s.varrockDartTips)
	api.OnCustomEvent("fletching:made", s.varrockDartsFletched)
	api.OnCustomEvent("magic:plank-make", s.varrockLunarPlank)
	api.OnCustomEvent("magic:plank-make-end", s.varrockLunarPlankBatchEnded)
	api.OnCustomEvent("apothecary:strength-potion-made", s.varrockApothecary)
	api.OnCustomEvent("gertrude:kitten-colour-chosen", s.varrockKittenColour)
	api.OnCustomEvent("asyff:spottier-cape-traded", s.varrockSpottierCapeTraded)
	api.OnCustomEvent("equipment:changed", s.varrockEquippedSpottierCape)
	api.OnCustomEvent("farming:roots", s.varrockRootsCollected)
	api.OnCustomEvent("garden-of-tranquillity:white-tree-fruit", s.varrockWhiteTreeFruit)
	api.OnCustomEvent("slayer:task-assigned", s.varrockSlayerAssigned)
	// A cast does not survive logout, so a relog starts no
	// batch part-way through.
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		event.Player.SetAttribute(lunarPlanksAttribute, 0)
	})
}
