package smalls

import (
	"strings"

	"osrs-go-server/internal/definition"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// SlayerHelmet creation half + NeitiznotFaceguard
// (items/SlayerHelmet.plugin.js, items/
// NeitiznotFaceguard.plugin.js). Recolour head/helmet ids
// resolve through cache gamevals upstream; content has no
// gameval resolver, so recolours are a named gap (plan).
// Boost effects likewise not in Go slayer pkg: gap.

var slayerParts = []int{4166, 4164, 4168, 4551, 4155} // earmuffs, facemask, nose peg, spiny helmet, enchanted gem

var imbueScrolls = map[int]bool{26706: true, 27091: true}

// imbuedItems: black mask (charged variants) / helmet -> (i).
var imbuedItems = map[int]int{
	8901: 11774, 8903: 11775, 8905: 11776, 8907: 11777, 8909: 11778,
	8911: 11779, 8913: 11780, 8915: 11781, 8917: 11782, 8919: 11783,
	8921: 11784, 11864: 11865,
}

const (
	blackMaskID     = 8921
	slayerHelmetID  = 11864
	slayerHelmetIID = 11865
)

// maskKind: "plain"/"imbued"/"" by item name (upstream).
func (s *shared) maskKind(p *game.Player, id int) string {
	name := strings.ToLower(p.ItemName(id))
	if !strings.HasPrefix(name, "black mask") {
		return ""
	}
	if strings.Contains(name, "(i)") {
		return "imbued"
	}
	return "plain"
}

func isSlayerPart(p *game.Player, id int, s *shared) bool {
	if s.maskKind(p, id) != "" {
		return true
	}
	for _, part := range slayerParts {
		if part == id {
			return true
		}
	}
	return false
}

func (s *shared) helmUnlocked(p *game.Player) bool {
	if varbitSet(p, "slayer_helm_unlocked") {
		return true
	}
	if p.GetAttribute("slayer_helm_unlocked") == true {
		return true
	}
	req := map[string]any{"player": p, "unlocked": false}
	s.emitEvent("slayer:helm-unlocked", req)
	return req["unlocked"] == true
}

func combineSound(p *game.Player) { game.SendSoundEffect(p, 2241, 1, 0, 255) }

func (s *shared) imbueHelm(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	scrollUsed := imbueScrolls[e.UsedItemID]
	scrollWith := imbueScrolls[e.UsedWithItemID]
	if scrollUsed == scrollWith {
		return
	}
	targetID, targetSlot, scrollID := e.UsedWithItemID, e.UsedWithItemSlot, e.UsedItemID
	if !scrollUsed {
		targetID, targetSlot, scrollID = e.UsedItemID, e.UsedItemSlot, e.UsedWithItemID
	}
	result, ok := imbuedItems[targetID]
	if !ok {
		byID, _ := s.helmetTable()
		if helm := byID[targetID]; helm != nil && helm.colour != nil && helm.form.helm == "slayer_helm" {
			if id := objID(helm.colour.gameval("slayer_helm_i")); id > 0 {
				result, ok = id, true
			}
		}
	}
	if !ok {
		return
	}
	e.Handled = true
	p := e.Player
	p.Inventory().DeleteNumber(scrollID, 1)
	setSlotID(p, targetSlot, result)
	s.emitEvent("equipment:changed", map[string]any{"player": p})
	if targetID == slayerHelmetID || strings.Contains(strings.ToLower(p.ItemName(targetID)), "slayer helmet") {
		p.SendMessage("You imbue the Slayer helmet with the scroll.")
	} else {
		p.SendMessage("You imbue the black mask with the scroll.")
	}
}

func (s *shared) assembleHelm(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	p := e.Player
	scrollUsed := imbueScrolls[e.UsedItemID]
	scrollWith := imbueScrolls[e.UsedWithItemID]
	usingScroll := scrollUsed || scrollWith
	if usingScroll {
		other := e.UsedWithItemID
		if !scrollUsed {
			other = e.UsedItemID
		}
		if !isSlayerPart(p, other, s) {
			return
		}
	} else if !isSlayerPart(p, e.UsedItemID, s) || !isSlayerPart(p, e.UsedWithItemID, s) ||
		e.UsedItemID == e.UsedWithItemID {
		return
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	// Selected mask, else any mask in the pack.
	maskSlot := -1
	if s.maskKind(p, e.UsedItemID) != "" {
		maskSlot = e.UsedItemSlot
	} else if s.maskKind(p, e.UsedWithItemID) != "" {
		maskSlot = e.UsedWithItemSlot
	} else {
		for slot, item := range inv.Items() {
			if s.maskKind(p, item.ID()) != "" {
				maskSlot = slot
				break
			}
		}
	}
	if maskSlot < 0 || maskSlot >= len(inv.Items()) {
		return
	}
	for _, part := range slayerParts {
		if inv.GetAmount(part) < 1 {
			return
		}
	}
	e.Handled = true
	if !s.helmUnlocked(p) {
		p.SendMessage("You have not unlocked the ability to combine these items.")
		return
	}
	if skillLevel(p, game.SkillCrafting) < 55 {
		p.SendMessage("You need a Crafting level of 55 to make a Slayer helmet.")
		return
	}
	maskID := inv.Items()[maskSlot].ID()
	imbued := usingScroll || s.maskKind(p, maskID) == "imbued"
	result := slayerHelmetID
	if imbued {
		result = slayerHelmetIID
	}
	inv.DeleteAtSlot(maskSlot, 1, false)
	for _, part := range slayerParts {
		inv.DeleteNumber(part, 1)
	}
	if usingScroll {
		scrollID := e.UsedItemID
		if !scrollUsed {
			scrollID = e.UsedWithItemID
		}
		inv.DeleteNumber(scrollID, 1)
	}
	inv.Adds(result, 1)
	inv.RefreshItems()
	s.emitEvent("equipment:changed", map[string]any{"player": p})
	s.emitEvent("league:complete-task", map[string]any{"player": p, "id": "assemble-a-slayer-helm"})
	p.SendMessage("You combine the items into a Slayer helm.")
	combineSound(p)
}

func (s *shared) disassembleHelm(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	maskID, headID := blackMaskID, -1
	if e.ItemID != slayerHelmetID && e.ItemID != slayerHelmetIID {
		byID, _ := s.helmetTable()
		entry := byID[e.ItemID]
		if entry == nil || (entry.colour != nil && !entry.colour.disassemble) {
			return true
		}
		maskID, headID = entry.maskID, entry.headID
	}
	inv := p.Inventory()
	if inv == nil {
		return true
	}
	need := len(slayerParts)
	if headID > 0 {
		need++
	}
	if inv.GetFreeSlots() < need {
		p.SendMessage("You don't have enough inventory space to disassemble the helmet.")
		return true
	}
	inv.DeleteNumber(e.ItemID, 1)
	inv.Adds(maskID, 1)
	for _, part := range slayerParts {
		inv.Adds(part, 1)
	}
	if headID > 0 {
		inv.Adds(headID, 1)
	}
	inv.RefreshItems()
	s.emitEvent("equipment:changed", map[string]any{"player": p})
	p.SendMessage("You disassemble your Slayer helm.")
	combineSound(p)
	return true
}

var helmetNames = []string{
	"Slayer helmet", "Slayer helmet (i)",
	"Black slayer helmet", "Black slayer helmet (i)",
	"Green slayer helmet", "Green slayer helmet (i)",
	"Red slayer helmet", "Red slayer helmet (i)",
	"Purple slayer helmet", "Purple slayer helmet (i)",
	"Turquoise slayer helmet", "Turquoise slayer helmet (i)",
	"Hydra slayer helmet", "Hydra slayer helmet (i)",
	"Twisted slayer helmet", "Twisted slayer helmet (i)",
	"Araxyte slayer helmet", "Araxyte slayer helmet (i)",
	"Hooded slayer helmet", "Hooded slayer helmet (i)",
	"Oathplate slayer helmet", "Oathplate slayer helmet (i)",
	"Tztok slayer helmet", "Tztok slayer helmet (i)",
	"Vampyric slayer helmet", "Vampyric slayer helmet (i)",
	"Tzkal slayer helmet", "Tzkal slayer helmet (i)",
	"Radiant slayer helmet", "Radiant slayer helmet (i)",
}

var SlayerHelmetPlugin = plugins.Plugin{
	Name:        "SlayerHelmet",
	Description: "Adds the black mask and Slayer helmet: Slayer-task accuracy and damage boosts, assembling and disassembling, and imbuing with a scroll.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerAll(api)
		instance.registerBoost()
		api.OnCustomEvent("slayer:imbued-active", instance.imbuedActive)
		api.OnItemOnItem(instance.imbueHelm, unnoted())
		api.OnItemOnItem(instance.assembleHelm, unnoted())
		api.OnItemOnItem(instance.recolourHelm, unnoted())
		actions := map[string]plugins.ItemActionHandler{
			"Disassemble": instance.disassembleHelm,
			"Check": func(e *plugins.PluginItemActionEvent) bool {
				instance.emitEvent("slayer:check", map[string]any{"player": e.Player, "handled": false})
				return true
			},
			"Partner": func(*plugins.PluginItemActionEvent) bool { return true },
			"Log":     func(*plugins.PluginItemActionEvent) bool { return true },
		}
		for _, name := range helmetNames {
			api.OnItemActionNamed(name, actions, nil)
		}
	},
}

// ---- Neitiznot faceguard ----

const (
	basiliskJawID    = 24268
	helmNeitiznotID  = 10828
	faceguardID      = 24271
	olafID           = 802
	storyAttribute   = "neitiznot:faceguard-story"
	storyVarbit      = 9472
	storyCondition   = "If the player has a basilisk jaw in their inventory and has not learned about the story yet:"
	storyAction      = "(The player can now create Neitiznot faceguards.)"
	faceguardUnknown = "You're not quite sure how to do that. Perhaps Olaf the Bard can help. He's likely to know a good story about Basilisk Jaws."
)

func (s *shared) learnedStory(p *game.Player) bool {
	return p != nil && p.GetAttribute(storyAttribute) == true
}

func (s *shared) syncStory(p *game.Player) {
	v := 0
	if s.learnedStory(p) {
		v = 1
	}
	sendVarbit(p, storyVarbit, v)
}

func restrictedItem(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

func plainSlot(p *game.Player, id int) int {
	if p == nil || p.Inventory() == nil {
		return -1
	}
	for slot, item := range p.Inventory().Items() {
		if item.ID() == id && !restrictedItem(item) {
			return slot
		}
	}
	return -1
}

func itemStatement(p *game.Player, itemID int, text string) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, text)).
		Add(game.NewEndDialogue(1)))
}

func (s *shared) attachFaceguard(p *game.Player) {
	inv := p.Inventory()
	helm, jaw := plainSlot(p, helmNeitiznotID), plainSlot(p, basiliskJawID)
	if inv == nil || helm < 0 || jaw < 0 {
		return
	}
	inv.DeleteAtSlot(helm, 1, false)
	inv.DeleteAtSlot(jaw, 1, false)
	inv.Adds(faceguardID, 1)
	sendInterfaceRemoval(p)
	itemStatement(p, faceguardID, "You attach the Basilisk Jaw to the Helm of Neitiznot.")
}

func (s *shared) combineFaceguard(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	ids := map[int]bool{e.UsedItemID: true, e.UsedWithItemID: true}
	if !ids[helmNeitiznotID] || !ids[basiliskJawID] {
		return
	}
	e.Handled = true
	p := e.Player
	inv := p.Inventory()
	if inv == nil {
		return
	}
	for _, slot := range []int{e.UsedItemSlot, e.UsedWithItemSlot} {
		if slot >= 0 && slot < len(inv.Items()) && restrictedItem(inv.Items()[slot]) {
			p.SendMessage("Preset items cannot be used for this.")
			return
		}
	}
	if !s.learnedStory(p) {
		statement(p, faceguardUnknown)
		return
	}
	if s.api == nil {
		return
	}
	s.api.SendMultiChatboxPrompt(p, "Attach the jaw to the helmet?",
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) { s.attachFaceguard(p) }),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) { sendInterfaceRemoval(p) }))
}

func (s *shared) dismantleFaceguard(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	inv := p.Inventory()
	if inv == nil || e.Slot < 0 || e.Slot >= len(inv.Items()) {
		return true
	}
	if restrictedItem(inv.Items()[e.Slot]) {
		p.SendMessage("Preset items cannot be used for this.")
		return true
	}
	if inv.GetFreeSlots() < 1 {
		p.SendMessage("You don't have enough inventory space to do that.")
		return true
	}
	if s.api == nil {
		return true
	}
	s.api.SendMultiChatboxPrompt(p, "Remove the jaw from the helmet?",
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
			slot := plainSlot(p, faceguardID)
			if slot < 0 || inv.GetFreeSlots() < 1 {
				return
			}
			inv.DeleteAtSlot(slot, 1, false)
			inv.Adds(helmNeitiznotID, 1)
			inv.Adds(basiliskJawID, 1)
			sendInterfaceRemoval(p)
			if dm := p.GetDialogueManager(); dm != nil {
				dm.StartDialogues(game.NewDialogueChainBuilder().
					Add(game.NewDoubleItemStatementDialogue(0, helmNeitiznotID, basiliskJawID,
						"You remove the Basilisk Jaw from the Neitiznot Faceguard.")).
					Add(game.NewEndDialogue(1)))
			}
		}),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) { sendInterfaceRemoval(p) }))
	return true
}

const (
	storyVariant = "after-the-fremennik-trials"
	storyOption  = "Do you know any great stories about Basilisk Jaws?"
	showText     = "You show the Basilisk Jaw to Olaf."
)

// storySteps slices Olaf's story from the show step on
// (NeitiznotFaceguard storySteps, Phase 116).
func storySteps(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		if step.Text == storyOption && step.HasSteps {
			for i, entry := range step.Steps {
				if entry.Type == "message" && entry.Text == showText {
					return step.Steps[i:]
				}
			}
		}
		if found := storySteps(append(append([]definition.DialogueStep{}, step.Steps...), optionSteps(step)...)); found != nil {
			return found
		}
	}
	return nil
}

func optionSteps(step definition.DialogueStep) []definition.DialogueStep {
	var out []definition.DialogueStep
	for _, opt := range step.Options {
		out = append(out, opt.Steps...)
	}
	return out
}

// showJaw: jaw on Olaf plays his transcript story variant
// exact, sliced from the show step. Fremennik Exiles
// unported: quest query unanswered = not false = allowed.
// NoCache/transcript absent: direct learn fallback.
func (s *shared) showJaw(e *plugins.PluginItemOnNpcEvent) {
	if e == nil || e.Player == nil || e.Handled || e.ItemID != basiliskJawID || e.NpcID != olafID {
		return
	}
	p := e.Player
	query := &game.QuestStateRequest{Player: p, Key: "The Fremennik Exiles"}
	s.emitEvent("quest:is-complete", query)
	if query.Answered && !query.Complete {
		return
	}
	req := &game.StartNamedRequest{
		Player: p, NPC: e.Target, NPCID: e.NpcID, HasNPCID: true,
		DefinitionName: e.DefinitionName, Variant: storyVariant,
		HasVariant: true, Exact: true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			if found := storySteps(steps); found != nil {
				return found
			}
			return nil
		},
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	if req.Handled {
		e.Handled = true
		return
	}
	e.Handled = true
	itemStatement(p, basiliskJawID, showText)
	p.SetAttribute(storyAttribute, true)
	s.syncStory(p)
}

var NeitiznotFaceguardPlugin = plugins.Plugin{
	Name:        "NeitiznotFaceguard",
	Description: "Handles the Basilisk jaw: Olaf the Bard's story, then attaching it to a Helm of Neitiznot to make the faceguard, and dismantling it again.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.PersistAttribute(storyAttribute, false)
		api.OnItemOnItem(instance.combineFaceguard, unnoted())
		api.OnItemActionNamed("Neitiznot faceguard", map[string]plugins.ItemActionHandler{
			"Dismantle": instance.dismantleFaceguard}, nil)
		api.OnNpcDialogueCondition(func(e *plugins.NpcDialogueConditionEvent) *bool {
			if e == nil || e.NpcID != olafID || e.Text != storyCondition {
				return nil
			}
			v := e.Player != nil && e.Player.Inventory() != nil &&
				e.Player.Inventory().GetAmount(basiliskJawID) >= 1 && !instance.learnedStory(e.Player)
			return &v
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			ev, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || ev == nil || ev.Player == nil {
				return
			}
			if ev.Kind == "message" && ev.NPCID == olafID && ev.Text == showText {
				ev.Box = &game.NpcDialogueBox{Items: []int{basiliskJawID}}
				return
			}
			if ev.NPCID == olafID && ev.Text == storyAction {
				ev.Player.SetAttribute(storyAttribute, true)
				instance.syncStory(ev.Player)
			}
		})
		api.OnItemOnNpc(instance.showJaw, unnoted())
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { instance.syncStory(e.Player) })
	},
}
