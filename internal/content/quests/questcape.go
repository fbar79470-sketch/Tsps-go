package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// QuestCape (plugins/quests/QuestCape.plugin.js +
// QuestCape.QuestCape.js, 220 lines; PHASE92_PLAN.md census):
// the Wise Old Man sells the Quest point cape and hood for
// 99,000 coins once every quest that counts is registered and
// complete; the cape trims after every Achievement Diary,
// teleports to the Legends' Guild gate, and cannot be worn
// unearned (equip gate + login removal).
//
// Eligibility is fail-closed by design: the cache quest table
// (DB table 0) names 187 required quests in rev 242 and Go
// registers 68, so the purchase/equip/teleport/emote gates stay
// closed until the remaining quests land — exactly upstream's
// documented state (docs/quest-cape.md).
//
// Residuals (fail-closed): worn Trim/Teleport options arrive
// through the same incomplete worn-option label path as
// SkillCapes (inventory options work); Ironman is unported, so
// the ironman:mode attribute is never "ultimate" and an invalid
// cape always banks when a bank tab has room.

const (
	questPointCapeID   = 9813  // ItemIdentifiers.QUEST_POINT_CAPE
	questPointHoodID   = 9814  // ItemIdentifiers.QUEST_POINT_HOOD
	questPointCapeTID  = 13068 // ItemIdentifiers.QUEST_POINT_CAPE_T_
	questCapePrice     = 99000
	questCapeGateX     = 2727 // Legends' Guild gate
	questCapeGateY     = 3349
	questCapeWilderCap = 20 // TeleportHandler.checkReqs default
)

// QuestCapeCanUseRequest is the "quest-cape:can-use" query
// payload; the Emotes plugin emits the map form
// {player, canUse}, answered too.
type QuestCapeCanUseRequest struct {
	Player *game.Player
	CanUse bool
}

// questCape is the plugin instance: the shared quest runtime
// plus its own hub api (prompt, config, emits).
type questCape struct {
	rt  *runtime
	api *plugins.Api
	// emitFn / promptFn override the hub seams in tests.
	emitFn   func(name string, payload any)
	promptFn func(p *game.Player, title string, pairs ...any) bool
}

var sharedQuestCape = &questCape{rt: shared}

// QuestCapePlugin is the registered QuestCape plugin value
// (QuestCape.plugin.js: members: true).
var QuestCapePlugin = sharedQuestCape.plugin()

func (qc *questCape) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "QuestCape",
		Description: "Sells the Quest point cape and hood for 99,000 coins from the Wise Old Man once the player has finished every quest that counts.",
		Members:     true,
		Register: func(api *plugins.Api) {
			qc.api = api
			qc.register(api)
		},
	}
}

// register wires the plugin (attachQuestCape): seller, item
// options, equip gate, login removal, completion message, and
// the can-use answerer. Attach-only.
func (qc *questCape) register(api *plugins.Api) {
	api.OnNpcInteraction("Wise Old Man", map[string]plugins.NpcInteractionHandler{
		"Talk-to": qc.showCapePurchase,
	})
	api.OnItemActionNamed("Quest point cape", map[string]plugins.ItemActionHandler{
		"Trim": qc.trimCape, "Teleport": qc.teleport,
	}, nil)
	api.OnItemActionNamed("Quest point cape (t)", map[string]plugins.ItemActionHandler{
		"Untrim": qc.untrimCape, "Teleport": qc.teleport,
	}, nil)
	api.OnCanEquip(qc.canEquip)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		qc.removeInvalidCape(event.Player)
	})
	api.OnCustomEvent("quest:completed", qc.onQuestCompleted)
	api.OnCustomEvent("quest-cape:can-use", qc.answerCapeRequirement)
}

func (qc *questCape) emit(name string, payload any) {
	if qc.emitFn != nil {
		qc.emitFn(name, payload)
		return
	}
	if qc.api != nil {
		qc.api.EmitCustomEvent(name, payload)
	}
}

func isQuestCape(itemID int) bool {
	return itemID == questPointCapeID || itemID == questPointCapeTID
}

var (
	capeNameSuffixArticle = regexp.MustCompile(`(?i),\s*(?:the|a|an)$`)
	capeNamePrefixArticle = regexp.MustCompile(`(?i)^(?:the|a|an)\s+`)
)

// canonicalQuestName is QuestCape's name canonicalization:
// trim, drop a trailing ", the" or leading "the ", lowercase,
// strip non-alphanumerics; the cache's "Perlious Moons" typo
// reads as Perilous Moons.
func canonicalQuestName(name string) string {
	normalized := strings.TrimSpace(name)
	normalized = capeNameSuffixArticle.ReplaceAllString(normalized, "")
	normalized = capeNamePrefixArticle.ReplaceAllString(normalized, "")
	normalized = strings.ToLower(normalized)
	var b strings.Builder
	for _, r := range normalized {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	normalized = b.String()
	if normalized == "perliousmoons" {
		return "perilousmoons"
	}
	return normalized
}

// requiredQuestNames is getRequiredQuestNames over the
// installed cache quest table: main quests (type 0, no parent)
// worth quest points or carrying subquests, named by sortname
// (column 1). Nil when the table is absent, empty, or holds a
// duplicate canonical name — every nil fails the gate closed.
func (qc *questCape) requiredQuestNames() []string {
	if qc.rt == nil || qc.rt.metadata == nil {
		return nil
	}
	var names []string
	seen := make(map[string]bool)
	for _, row := range qc.rt.metadata.Rows() {
		if row.Type != 0 || len(row.ParentQuest) > 0 ||
			(row.QuestPoints <= 0 && row.HasSubquests != 1) {
			continue
		}
		name := row.SortName
		if name == "" || name == "." {
			continue
		}
		key := canonicalQuestName(name)
		if seen[key] {
			return nil
		}
		seen[key] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil
	}
	return names
}

// allQuestsComplete is the shared eligibility gate: the
// registered catalogue must match the cache catalogue exactly
// (count, no duplicates, every required quest present) and the
// player must have completed each one.
func (qc *questCape) allQuestsComplete(player *game.Player) bool {
	if player == nil {
		return false
	}
	required := qc.requiredQuestNames()
	if required == nil {
		return false
	}
	byCanonicalName := make(map[string]*Quest)
	for _, quest := range qc.rt.registeredQuests() {
		name := canonicalQuestName(quest.Name())
		if name == "" || byCanonicalName[name] != nil {
			return false
		}
		byCanonicalName[name] = quest
	}
	if len(byCanonicalName) != len(required) {
		return false
	}
	for _, name := range required {
		quest := byCanonicalName[canonicalQuestName(name)]
		if quest == nil || !quest.IsComplete(player) {
			return false
		}
	}
	return true
}

// answerCapeRequirement answers quest-cape:can-use (the Emotes
// skillcape-emote gate), struct and map payload forms.
func (qc *questCape) answerCapeRequirement(payload any) {
	switch request := payload.(type) {
	case *QuestCapeCanUseRequest:
		if request != nil && request.Player != nil {
			request.CanUse = qc.allQuestsComplete(request.Player)
		}
	case map[string]any:
		if player, ok := request["player"].(*game.Player); ok && player != nil {
			request["canUse"] = qc.allQuestsComplete(player)
		}
	}
}

// allDiariesComplete asks the diaries plugin
// (diary:all-complete); unanswered reads false.
func (qc *questCape) allDiariesComplete(player *game.Player) bool {
	request := map[string]any{"player": player, "complete": false}
	qc.emit("diary:all-complete", request)
	complete, _ := request["complete"].(bool)
	return complete
}

// showCapePurchase is the Wise Old Man Talk-to: it claims the
// click only for an eligible player, else his normal dialogue
// plays.
func (qc *questCape) showCapePurchase(event *plugins.NpcInteractionEvent) bool {
	player := event.Player
	if !qc.allQuestsComplete(player) {
		return false
	}
	player.SendMessage("The Quest point cape and hood cost 99,000 coins.")
	pairs := []any{
		"Yes, please.", func() { qc.buyCape(player) },
		"No, thanks.", func() { player.SendMessage("Perhaps another time.") },
	}
	if qc.promptFn != nil {
		qc.promptFn(player, "Would you like to buy a Quest point cape and hood for 99,000 coins?", pairs...)
	} else if qc.api != nil {
		qc.api.SendMultiChatboxPrompt(player,
			"Would you like to buy a Quest point cape and hood for 99,000 coins?", pairs...)
	}
	return true
}

// buyCape re-checks eligibility, coins, and space (the freed
// coin slot counts) before handing over cape and hood.
func (qc *questCape) buyCape(player *game.Player) {
	if !qc.allQuestsComplete(player) {
		player.SendMessage("You need to complete every quest before I can sell you a Quest point cape.")
		return
	}
	inventory := player.Inventory()
	coins := inventory.GetAmount(game.CoinsItemID)
	if coins < questCapePrice {
		player.SendMessage("You need 99,000 coins to buy a Quest point cape and hood.")
		return
	}
	freedCoinSlot := 0
	if coins == questCapePrice {
		freedCoinSlot = 1
	}
	if inventory.GetFreeSlots()+freedCoinSlot < 2 {
		player.SendMessage("You need two free inventory spaces to buy the cape and hood.")
		return
	}
	inventory.DeleteNumber(game.CoinsItemID, questCapePrice)
	inventory.Adds(questPointCapeID, 1)
	inventory.Adds(questPointHoodID, 1)
	inventory.RefreshItems()
	player.SendMessage("The Wise Old Man sells you a Quest point cape and hood for 99,000 coins.")
}

// setCapeID rewrites the clicked cape's id in whichever
// container the click arrived on (inventory or equipment),
// keeping amount and meta, then refreshes both as upstream.
func setCapeID(event *plugins.PluginItemActionEvent, fromID, toID int) {
	player := event.Player
	type container interface {
		ItemAt(slot int) game.Item
		SetItem(slot int, item game.Item)
		RefreshItems()
	}
	var clicked container
	if event.InterfaceID == game.EquipmentInventoryInterfaceID {
		clicked = player.Equipment()
	} else {
		clicked = player.Inventory()
	}
	item := clicked.ItemAt(event.Slot)
	if item.ID() != fromID {
		return
	}
	item.SetID(toID)
	clicked.SetItem(event.Slot, item)
	player.Inventory().RefreshItems()
	player.Equipment().RefreshItems()
}

// trimCape is the Trim option: every diary complete, even when
// a later quest currently blocks wearing the cape.
func (qc *questCape) trimCape(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != questPointCapeID {
		return false
	}
	if !qc.allDiariesComplete(event.Player) {
		event.Player.SendMessage("You need to complete every Achievement Diary before trimming your Quest point cape.")
		return true
	}
	setCapeID(event, questPointCapeID, questPointCapeTID)
	return true
}

// untrimCape is the Untrim option, same diary gate.
func (qc *questCape) untrimCape(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != questPointCapeTID {
		return false
	}
	if !qc.allDiariesComplete(event.Player) {
		event.Player.SendMessage("You need to complete every Achievement Diary before untrimming your Quest point cape.")
		return true
	}
	setCapeID(event, questPointCapeTID, questPointCapeID)
	return true
}

// teleport is the Teleport option: unlimited, to the Legends'
// Guild gate, eligibility-gated, standard confirm flow.
func (qc *questCape) teleport(event *plugins.PluginItemActionEvent) bool {
	if !isQuestCape(event.ItemID) {
		return false
	}
	player := event.Player
	if !qc.allQuestsComplete(player) {
		player.SendMessage("You need to complete every quest before using your Quest point cape.")
		return true
	}
	destination := game.Location{X: questCapeGateX, Y: questCapeGateY, Z: 0}
	if game.CheckTeleportReqs(player, destination, questCapeWilderCap, "") {
		game.ConfirmTeleport(player, destination, func(*game.Item) {
			game.Teleport(player, destination, game.TeleportTypeNormal, nil, nil)
		}, questCapeWilderCap, game.TeleportConfirmOptions{})
	}
	return true
}

// equipmentRequirementsApply reads the shared config switch
// and the bot exemption.
func (qc *questCape) equipmentRequirementsApply(player *game.Player) bool {
	if player.IsPlayerBot() {
		return false
	}
	if qc.api != nil &&
		qc.api.GetPluginConfig(equipmentRequirementsConfig, true) == false {
		return false
	}
	return true
}

// canEquip refuses an unearned cape.
func (qc *questCape) canEquip(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil || !isQuestCape(event.Item.ID()) ||
		!qc.equipmentRequirementsApply(event.Player) ||
		qc.allQuestsComplete(event.Player) {
		return
	}
	allow := false
	event.Allow = &allow
	event.Player.SendMessage("You need to complete every quest before you can wear your Quest point cape.")
}

// removeInvalidCape strips an unearned worn cape at login:
// unequip if possible, else bank it, else destroy it (an
// ultimate ironman never banks). Bonuses compute live in Go,
// so only the appearance flag needs setting.
func (qc *questCape) removeInvalidCape(player *game.Player) {
	if player == nil || !qc.equipmentRequirementsApply(player) {
		return
	}
	equipment := player.Equipment()
	cape := equipment.Get(game.CapeSlot)
	if !isQuestCape(cape.ID()) || qc.allQuestsComplete(player) {
		return
	}
	if listeners.Unequip(player, game.CapeSlot) {
		return
	}
	if player.GetAttribute("ironman:mode") != "ultimate" {
		for tab := 0; tab < player.BankCount(); tab++ {
			bank := player.Bank(tab)
			if bank != nil && bank.GetFreeSlots() > 0 {
				bank.Add(cape, true)
				equipment.Set(game.CapeSlot, game.NewItem(-1, 0))
				bank.RefreshItems()
				equipment.RefreshItems()
				player.Flags = player.Flags.Set(game.FlagAppearance)
				return
			}
		}
	}
	equipment.Set(game.CapeSlot, game.NewItem(-1, 0))
	equipment.RefreshItems()
	player.Flags = player.Flags.Set(game.FlagAppearance)
}

// onQuestCompleted announces the cape once the catalogue is
// complete.
func (qc *questCape) onQuestCompleted(payload any) {
	var player *game.Player
	switch event := payload.(type) {
	case *game.QuestCompletedEvent:
		if event != nil {
			player = event.Player
		}
	case map[string]any:
		player, _ = event["player"].(*game.Player)
	}
	if player != nil && qc.allQuestsComplete(player) {
		player.SendMessage("You have completed every quest. Speak to the Wise Old Man to claim your Quest point cape.")
	}
}
