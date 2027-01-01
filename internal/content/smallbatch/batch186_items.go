package smallbatch

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 186 item/NPC entries; see batch186.go header.

// --- AncientRings -------------------------------------------------

// ancientRingMonster is ring item id -> the Combat
// Achievements monster whose kill unlocks it (ids
// transcribed from ItemIdentifiers: base rings and their
// charged variants).
var ancientRingMonster = map[int]string{
	// Ultor ring (Vardorvis)
	25485: "Vardorvis", 28307: "Vardorvis", 28308: "Vardorvis",
	28309: "Vardorvis", 33182: "Vardorvis", 33183: "Vardorvis",
	// Bellator ring (the Whisperer)
	25488: "Whisperer, The", 28316: "Whisperer, The",
	28317: "Whisperer, The", 28318: "Whisperer, The",
	// Magus ring (Duke Sucellus)
	25486: "Duke Sucellus", 28313: "Duke Sucellus",
	28314: "Duke Sucellus", 28315: "Duke Sucellus",
	33180: "Duke Sucellus", 33181: "Duke Sucellus",
	// Venator ring (the Leviathan)
	25487: "Leviathan, The", 28310: "Leviathan, The",
	28311: "Leviathan, The", 28312: "Leviathan, The",
}

// ancientRingChapter is each monster's Desert Treasure II
// chapter key.
var ancientRingChapter = map[string]string{
	"Vardorvis":      "vardorvis",
	"Whisperer, The": "whisperer",
	"Duke Sucellus":  "sucellus",
	"Leviathan, The": "leviathan",
}

const ancientRingSlipsOff = "The ring slips off your finger. The power within it seems unfamiliar."

var AncientRingsPlugin = plugins.Plugin{
	Name:        "AncientRings",
	Description: "Stops the Ultor, Bellator, Magus and Venator rings being worn until the player has killed the matching Desert Treasure II boss.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AncientRings", api)
		api.OnCanEquip(canWearAncientRing)
	},
}

// killedAncientBoss is upstream killedBoss: a Combat
// Achievements kill count, or the quest's own boss fight
// (the quest Vardorvis is not an ordinary NPC death).
func killedAncientBoss(p *game.Player, monster string) bool {
	request := map[string]any{"player": p, "monster": monster, "total": 0}
	instance.emit("AncientRings", "combat-achievements:count", request)
	if attrNumber(request["total"]) > 0 {
		return true
	}
	quest := map[string]any{
		"player": p, "boss": ancientRingChapter[monster], "defeated": false,
	}
	instance.emit("AncientRings", "desert-treasure-ii:boss-defeated", quest)
	defeated, _ := quest["defeated"].(bool)
	return defeated
}

// canWearAncientRing is upstream canWearRing. The
// quests:equipment-requirements config can switch the gate
// off; bots are exempt; full DT2 completion is not needed.
func canWearAncientRing(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if api := instance.apis["AncientRings"]; api != nil {
		if enabled, ok := api.GetPluginConfig("quests:equipment-requirements", true).(bool); ok && !enabled {
			return
		}
	}
	monster, known := ancientRingMonster[event.Item.ID()]
	if !known || event.Player.IsPlayerBot() {
		return
	}
	if killedAncientBoss(event.Player, monster) {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	event.Player.SendMessage(ancientRingSlipsOff)
}

// attrNumber reads a numeric payload/attribute value across
// the int and float kinds a JSON-decoded value can hold.
func attrNumber(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	case float32:
		return int(v)
	}
	return 0
}

// --- RingOfRecoil -------------------------------------------------

const (
	ringOfRecoilID     = 2550 // RING_OF_RECOIL
	recoilRingCharge   = 40
	recoilFullMessage  = "The ring is fully charged. There would be no point in breaking it."
	recoilBrokeMessage = "The ring shatters. Your next ring of recoil will start afresh from 40 damage points."
)

var RingOfRecoilPlugin = plugins.Plugin{
	Name:        "RingOfRecoil",
	Description: "Adds the ring of recoil's Check and Break options.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RingOfRecoil", api)
		api.OnItemActionNamed("Ring of recoil", map[string]plugins.ItemActionHandler{
			"Check": checkRecoilRing,
			"Break": askBreakRecoilRing,
		}, nil)
	},
}

// recoilDamageLeft is upstream damageLeft: the reflect
// itself is core (40 damage points counted per player, not
// per ring).
func recoilDamageLeft(p *game.Player) int {
	used := attrNumber(p.GetAttribute(game.RecoilDamageAttribute))
	if used < 0 {
		used = 0
	}
	left := recoilRingCharge - used
	if left < 0 {
		left = 0
	}
	return left
}

func showRecoilStatement(p *game.Player, text string) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewItemStatementDialogue(0, ringOfRecoilID, text)))
	}
}

// checkRecoilRing is the worn Check line.
func checkRecoilRing(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != ringOfRecoilID {
		return false
	}
	event.Player.SendMessage(fmt.Sprintf(
		"You can inflict %d more points of damage before a ring will shatter.",
		recoilDamageLeft(event.Player)))
	return true
}

type recoilOptionAction struct{ fn func(game.DialogueOption) }

func (a recoilOptionAction) ExecuteOption(option game.DialogueOption) { a.fn(option) }

// breakRecoilRing shatters the ring in the given inventory
// slot (upstream finds the clicked item's slot) and resets
// the player's recoil count.
func breakRecoilRing(p *game.Player, slot int) {
	if p == nil || p.Inventory() == nil {
		return
	}
	if p.Inventory().ItemAt(slot).ID() != ringOfRecoilID {
		slot = p.Inventory().GetSlotForItemID(ringOfRecoilID)
	}
	if slot < 0 || p.Inventory().ItemAt(slot).ID() != ringOfRecoilID {
		return
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	p.SetAttribute(game.RecoilDamageAttribute, 0)
	showRecoilStatement(p, recoilBrokeMessage)
}

// askBreakRecoilRing is upstream askToBreak: worn Break
// (equipment tab) falls through; a full ring is refused; a
// used one asks, then shatters.
func askBreakRecoilRing(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != ringOfRecoilID ||
		event.InterfaceID == game.EquipmentInventoryInterfaceID {
		return false
	}
	p := event.Player
	left := recoilDamageLeft(p)
	if left >= recoilRingCharge {
		showRecoilStatement(p, recoilFullMessage)
		return true
	}
	slot := event.Slot
	option := game.NewOptionDialogue(0, recoilOptionAction{fn: func(chosen game.DialogueOption) {
		if p.Session != nil {
			if remover, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
				remover.SendInterfaceRemoval()
			}
		}
		if chosen == 1 {
			breakRecoilRing(p, slot)
		}
	}}, "Break the ring.", "Cancel.")
	option.SetTitle(fmt.Sprintf("Status: %d damage points left.", left))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(option))
	}
	return true
}

// --- Baraek -------------------------------------------------------

const (
	baraekNPCID  = 2881  // BARAEK
	baraek2NPCID = 10683 // BARAEK_2
	coinsID      = 995   // COINS
	bearFurID    = 948   // BEAR_FUR
)

// baraekSalePrices is transcript step id -> fur price (20
// coins, 18 as the fallback), transcribed.
var baraekSalePrices = map[string]int{"pIACpD": 20, "CYQA8Q": 18}

// baraekCoinConditions is condition prose -> signed coin
// threshold, transcribed.
var baraekCoinConditions = map[string]int{
	"If the player has 20 coins:":           20,
	"If the player does not have 20 coins:": -20,
	"If the player has 18 coins:":           18,
	"If the player does not have 18 coins:": -18,
}

var BaraekPlugin = plugins.Plugin{
	Name:        "Baraek",
	Description: "Makes Baraek in Varrock sell fur for 20 coins, or 18 as the fallback, taking the coins and giving the fur from his dialogue.",
	Register: func(api *plugins.Api) {
		instance.remember("Baraek", api)
		api.OnNpcDialogueCondition(baraekDialogueCondition)
		api.OnCustomEvent("npc-dialogue:action", baraekSellFur)
	},
}

func isBaraek(npcID int, pages []plugins.NpcDialoguePage) bool {
	if npcID != baraekNPCID && npcID != baraek2NPCID {
		return false
	}
	for _, page := range pages {
		if page.Page == "Baraek" {
			return true
		}
	}
	return false
}

func isBaraekAction(npcID int, pages []game.TranscriptPageRef) bool {
	if npcID != baraekNPCID && npcID != baraek2NPCID {
		return false
	}
	for _, page := range pages {
		if page.Page == "Baraek" {
			return true
		}
	}
	return false
}

// baraekDialogueCondition is upstream dialogueCondition.
func baraekDialogueCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !isBaraek(event.NpcID, event.Pages) {
		return nil
	}
	threshold, known := baraekCoinConditions[event.Text]
	if !known || event.Player.Inventory() == nil {
		return nil
	}
	amount := event.Player.Inventory().GetAmount(coinsID)
	answer := amount < -threshold
	if threshold > 0 {
		answer = amount >= threshold
	}
	return &answer
}

// baraekSellFur is upstream sellFur: the sale message step
// takes the coins and gives the fur (dropping it when the
// inventory is full), shown as an item box.
func baraekSellFur(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.Kind != "message" {
		return
	}
	price, known := baraekSalePrices[event.StepID]
	if !known || !isBaraekAction(event.NPCID, event.Pages) {
		return
	}
	p := event.Player
	if p.Inventory() == nil {
		return
	}
	if p.Inventory().GetAmount(coinsID) < price {
		event.Text = "You don't have enough coins."
		event.Box = &game.NpcDialogueBox{Statement: true}
		event.Handled = true
		return
	}
	p.Inventory().DeleteNumber(coinsID, price)
	if p.Inventory().GetAddableAmount(game.NewItem(bearFurID, 1)) >= 1 {
		p.Inventory().Adds(bearFurID, 1)
	} else if api := instance.apis["Baraek"]; api != nil {
		if manager := api.GetItemOnGroundManager(); manager != nil {
			manager.Register(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, p.Username, p.Location(),
				bearFurID, 1, nil, true, -1, false, nil))
		}
	}
	event.Handled = true
	event.Box = &game.NpcDialogueBox{Items: []int{bearFurID}}
}

// --- MartinThwait -------------------------------------------------

const martinThwaitNPCID = 3193 // MARTIN_THWAIT

var MartinThwaitPlugin = plugins.Plugin{
	Name:        "MartinThwait",
	Description: "Martin Thwait's Lost and Found needs 50 Thieving and 50 Agility, or 99 Thieving, on Talk-to and Trade.",
	Register: func(api *plugins.Api) {
		instance.remember("MartinThwait", api)
		api.OnNpcDialogueCondition(martinThwaitCondition)
		api.OnNpcInteraction("Martin Thwait", map[string]plugins.NpcInteractionHandler{
			"Trade": martinThwaitTrade,
		})
	},
}

// martinThwaitAccess is upstream hasAccess: base levels
// only, boosts do not count.
func martinThwaitAccess(p *game.Player) bool {
	thieving := p.Skills().MaxLevel(game.SkillThieving)
	agility := p.Skills().MaxLevel(game.SkillAgility)
	return thieving >= 99 || (thieving >= 50 && agility >= 50)
}

// martinThwaitCondition is upstream answer: the transcript's
// three condition steps, by their prose.
func martinThwaitCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != martinThwaitNPCID {
		return nil
	}
	prose := strings.ToLower(event.Text)
	thieving := event.Player.Skills().MaxLevel(game.SkillThieving)
	agility := event.Player.Skills().MaxLevel(game.SkillAgility)
	var answer bool
	switch {
	case strings.Contains(prose, "doesn't have at least level 50 thieving"):
		answer = thieving < 50
	case strings.Contains(prose, "between level 50-98 thieving"):
		answer = thieving >= 50 && thieving < 99 && agility < 50
	case strings.Contains(prose, "over level 50 thieving and agility"):
		answer = martinThwaitAccess(event.Player)
	default:
		return nil
	}
	return &answer
}

// martinThwaitTrade is upstream trade: play the transcript's
// right-click-trade section instead of the generic shop
// binding; unhandled falls through to it.
func martinThwaitTrade(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	request := &game.StartNamedRequest{
		Player: event.Player, NPC: event.NPC,
		NPCID: martinThwaitNPCID, HasNPCID: true,
		Variant: "right-click-trade-option", HasVariant: true,
	}
	instance.emit("MartinThwait", "npc-dialogue:start", request)
	return request.Handled
}

// --- RingOfLife ---------------------------------------------------

const (
	ringOfLifeID          = 2570 // RING_OF_LIFE
	ringOfLifeArdougneAtt = "ring-of-life:ardougne-respawn"
)

var ardougneMarketTile = game.Location{X: 2662, Y: 3305, Z: 0}

// ringOfLifeSaving holds players whose ring/cape teleport
// is under way: a later hit before it lands does not
// trigger it again (upstream's WeakSet).
var ringOfLifeSaving = struct {
	sync.Mutex
	byPlayer map[*game.Player]bool
}{byPlayer: map[*game.Player]bool{}}

var RingOfLifePlugin = plugins.Plugin{
	Name:        "RingOfLife",
	Description: "Teleports the wearer to their respawn point and breaks the ring when a hit leaves 10% Hitpoints or less, with the Defence cape doing the same.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RingOfLife", api)
		api.OnCustomEvent("adminpanel:teleport-destinations", describeRingOfLifeTeleports)
		api.PersistAttribute(ringOfLifeArdougneAtt, false)
		api.RegisterIncomingDamageModifier(ringOfLifeIncomingDamage)
		api.OnCustomEvent("ring-of-life:activate", ringOfLifeActivate)
		api.OnItemActionNamed("Ring of life", map[string]plugins.ItemActionHandler{
			"Toggle-respawn": toggleRingOfLifeRespawn,
		}, nil)
	},
}

func ringOfLifeArdougneDiaryDone(p *game.Player) bool {
	request := map[string]any{
		"player": p, "diary": "ardougne", "tier": "medium", "complete": false,
	}
	instance.emit("RingOfLife", "diary:is-complete", request)
	complete, _ := request["complete"].(bool)
	return complete
}

// toggleRingOfLifeRespawn is upstream toggleRespawn: after
// the medium Ardougne Diary the ring's teleport can switch
// to East Ardougne.
func toggleRingOfLifeRespawn(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != ringOfLifeID {
		return false
	}
	p := event.Player
	if !ringOfLifeArdougneDiaryDone(p) {
		p.SendMessage("You need to complete the medium Ardougne Diary to change where your ring takes you.")
		return true
	}
	if api := instance.apis["RingOfLife"]; api != nil {
		api.SendMultiChatboxPrompt(p, "Choose a respawn destination.",
			"Ardougne", func() { setRingOfLifeArdougne(p, true) },
			"Default", func() { setRingOfLifeArdougne(p, false) })
	}
	return true
}

// setRingOfLifeArdougne is upstream setArdougneRespawn.
func setRingOfLifeArdougne(p *game.Player, ardougne bool) {
	changed := (p.GetAttribute(ringOfLifeArdougneAtt) == true) != ardougne
	p.SetAttribute(ringOfLifeArdougneAtt, ardougne)
	place := "the default"
	if ardougne {
		place = "Ardougne"
	}
	if changed {
		p.SendMessage("<col=dc143c>Your respawn location has now been changed to " + place + ".</col>")
	} else {
		p.SendMessage("Your respawn location has been left as " + place + ".")
	}
}

// ringOfLifeIncomingDamage is upstream onIncomingDamage: a
// hit leaving 10% Hitpoints or less (but not dead) saves
// the wearer, unless a phoenix necklace is about to heal
// them first — the phoenix-necklace:will-trigger ask.
func ringOfLifeIncomingDamage(target *game.Mobile, hit *game.HitDamage, damage int) *int {
	if target == nil || damage <= 0 {
		return nil
	}
	p := target.AsPlayer()
	if p == nil {
		return nil
	}
	current := p.Skills().CurrentLevel(game.SkillHitpoints)
	max := p.Skills().MaxLevel(game.SkillHitpoints)
	remaining := current - damage
	if remaining <= 0 || remaining > max/10 {
		return nil
	}
	phoenix := map[string]any{"player": p, "remaining": remaining, "active": false}
	instance.emit("RingOfLife", "phoenix-necklace:will-trigger", phoenix)
	if active, _ := phoenix["active"].(bool); active {
		return nil
	}
	saveRingOfLife(p)
	return nil
}

// ringOfLifeRespawnPoint is upstream respawnPoint.
func ringOfLifeRespawnPoint(p *game.Player) game.Location {
	request := map[string]any{"player": p, "location": nil}
	instance.emit("RingOfLife", "respawn-point:location", request)
	if loc, ok := request["location"].(game.Location); ok {
		return loc
	}
	return game.DefaultRespawnLocation
}

// saveRingOfLife is upstream saveFromDeath: ring (destroyed)
// or Defence cape (skillcape:ring-of-life) teleports the
// wearer to their respawn point, up to level 30 Wilderness;
// Tele Block stops it. ring-of-life:can-escape lets content
// allow the place anyway (only the place: a busy or held
// player still is not saved).
func saveRingOfLife(p *game.Player) bool {
	ringOfLifeSaving.Lock()
	saving := ringOfLifeSaving.byPlayer[p]
	ringOfLifeSaving.Unlock()
	if saving {
		if p.Teleporting() {
			return false
		}
		ringOfLifeSaving.Lock()
		delete(ringOfLifeSaving.byPlayer, p)
		ringOfLifeSaving.Unlock()
	}
	hasRing := wornID(p, game.RingSlot) == ringOfLifeID
	cape := map[string]any{"player": p, "active": false, "destination": nil}
	if !hasRing {
		instance.emit("RingOfLife", "skillcape:ring-of-life", cape)
	}
	hasCape, _ := cape["active"].(bool)
	if !hasRing && !hasCape {
		return false
	}
	if game.TeleBlockIsBlocked(p) {
		return false
	}
	var destination game.Location
	switch {
	case hasRing && p.GetAttribute(ringOfLifeArdougneAtt) == true:
		destination = ardougneMarketTile
	case !hasRing:
		if loc, ok := cape["destination"].(game.Location); ok {
			destination = loc
		} else {
			destination = ringOfLifeRespawnPoint(p)
		}
	default:
		destination = ringOfLifeRespawnPoint(p)
	}
	escape := map[string]any{"player": p, "allowed": false}
	instance.emit("RingOfLife", "ring-of-life:can-escape", escape)
	var free bool
	if allowed, _ := escape["allowed"].(bool); allowed {
		free = game.CheckTeleportPlayerReqs(p, 30)
	} else {
		free = game.CheckTeleportReqs(p, destination, 30, "")
	}
	if !free {
		return false
	}
	if hasRing {
		p.Equipment().Set(game.RingSlot, game.NewItem(-1, 0))
		p.Equipment().RefreshItems()
		p.SendMessage("Your ring of life saves you and is destroyed in the process.")
	} else {
		p.SendMessage("Your Defence cape saves you.")
	}
	ringOfLifeSaving.Lock()
	ringOfLifeSaving.byPlayer[p] = true
	ringOfLifeSaving.Unlock()
	game.Teleport(p, destination, game.TeleportTypeNormal, func() {
		ringOfLifeSaving.Lock()
		delete(ringOfLifeSaving.byPlayer, p)
		ringOfLifeSaving.Unlock()
	}, nil)
	return true
}

// ringOfLifeActivate is upstream onLowWarmth (Wintertodt
// asks through ring-of-life:activate).
func ringOfLifeActivate(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p != nil && saveRingOfLife(p) {
		request["activated"] = true
	}
}

func describeRingOfLifeTeleports(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	list, _ := request["list"].([]any)
	respawn := ringOfLifeRespawnPoint(p)
	request["list"] = append(list,
		map[string]any{
			"path": []string{"Jewellery", "Ring of life"},
			"key":  "respawn", "name": "Respawn point",
			"tile": [3]int{respawn.X, respawn.Y, respawn.Z},
		},
		map[string]any{
			"path": []string{"Jewellery", "Ring of life"},
			"key":  "ardougne", "name": "Ardougne marketplace",
			"tile": [3]int{ardougneMarketTile.X, ardougneMarketTile.Y, ardougneMarketTile.Z},
		})
}
