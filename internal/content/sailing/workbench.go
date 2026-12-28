// The shipwrights' workbench (ShipwrightsWorkbench.
// Sailing.js): hull parts and repair kits, made with a saw
// and a hammer. Planks can come from a plank sack
// (storage:amount/storage:take), and the Constructor's
// outfit boosts the XP (construction:outfit-multiplier);
// neither producer is answered for sailing's payloads yet,
// so both degrade to the inventory alone.
package sailing

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// workbenchCraft is one crafting run at the workbench.
type workbenchCraft struct {
	task      *game.Task
	category  string
	recipe    WorkbenchRecipeRow
	remaining int
	ticks     int
	anchor    game.Location
}

var workbenchCrafts = map[*game.Player]*workbenchCraft{}

// storageAmountEvent is the "storage:amount" query: how
// many of an item storage (a plank sack) holds.
type storageAmountEvent struct {
	Player *game.Player
	ItemID int
	Amount int
}

// storageTakeEvent is the "storage:take" query: take an
// amount from storage; Taken reports how much was taken.
type storageTakeEvent struct {
	Player *game.Player
	ItemID int
	Amount int
	Taken  int
}

// outfitMultiplierEvent is the
// "construction:outfit-multiplier" query.
type outfitMultiplierEvent struct {
	Player     *game.Player
	Multiplier float64
}

// workbenchToolID resolves one of the data's
// ItemIdentifiers tool names.
func (s *shared) workbenchToolID(name string) int {
	return s.toolID(name)
}

// workbenchTools resolves the workbench's tools from the
// data (ShipwrightsWorkbench.Sailing.js ids).
func (s *shared) workbenchTools() (saws, hammers []int) {
	if s.tables == nil {
		return nil, nil
	}
	for _, name := range s.tables.Workbench.Tools["saw"] {
		if id := s.workbenchToolID(name); id >= 0 {
			saws = append(saws, id)
		}
	}
	for _, name := range s.tables.Workbench.Tools["hammer"] {
		if id := s.workbenchToolID(name); id >= 0 {
			hammers = append(hammers, id)
		}
	}
	return saws, hammers
}

// hasWorkbenchTools reports whether the player has a saw
// and a hammer (ShipwrightsWorkbench.Sailing.js hasTools).
func (s *shared) hasWorkbenchTools(p *game.Player) bool {
	saws, hammers := s.workbenchTools()
	return hasTool(p, saws) && hasTool(p, hammers)
}

// workbenchAnim resolves the hammering animation.
func (s *shared) workbenchAnim() int {
	if s.tables == nil || s.tables.defs == nil || s.tables.Workbench.Animation == "" {
		return -1
	}
	if id, ok, err := s.tables.defs.GetSeqId(s.tables.Workbench.Animation); err == nil && ok {
		return id
	}
	return -1
}

// storageAmount asks storage how many of an item it holds.
func (s *shared) storageAmount(p *game.Player, itemID int) int {
	request := &storageAmountEvent{Player: p, ItemID: itemID}
	s.emitEvent("storage:amount", request)
	if request.Amount < 0 {
		return 0
	}
	return request.Amount
}

// storageTake takes an amount from storage.
func (s *shared) storageTake(p *game.Player, itemID, amount int) {
	request := &storageTakeEvent{Player: p, ItemID: itemID, Amount: amount}
	s.emitEvent("storage:take", request)
}

// outfitMultiplier asks the Constructor's outfit multiplier.
func (s *shared) outfitMultiplier(p *game.Player) float64 {
	request := &outfitMultiplierEvent{Player: p, Multiplier: 1}
	s.emitEvent("construction:outfit-multiplier", request)
	if request.Multiplier <= 0 {
		return 1
	}
	return request.Multiplier
}

// heldAmount is how many of an item the player has, in the
// inventory and in storage (ShipwrightsWorkbench.Sailing.js
// held).
func (s *shared) heldAmount(p *game.Player, itemID int) int {
	held := 0
	if inventory := p.Inventory(); inventory != nil {
		held += inventory.GetAmount(itemID)
	}
	return held + s.storageAmount(p, itemID)
}

// makeable is how many of a recipe can be made now
// (ShipwrightsWorkbench.Sailing.js makeable).
func (s *shared) makeable(p *game.Player, recipe WorkbenchRecipeRow) int {
	makeable := -1
	for _, material := range recipe.MaterialIDs {
		if material.Amount <= 0 {
			continue
		}
		can := s.heldAmount(p, material.ItemID) / material.Amount
		if makeable < 0 || can < makeable {
			makeable = can
		}
	}
	if makeable < 0 {
		return 0
	}
	return makeable
}

// formatWorkbench replaces {key} placeholders
// (ShipwrightsWorkbench.Sailing.js format).
func formatWorkbench(text string, values map[string]string) string {
	out := text
	for key, value := range values {
		out = strings.ReplaceAll(out, "{"+key+"}", value)
	}
	return out
}

// workbenchRefusalText is why a recipe can't be made: the
// tools, then the current Construction level, then the
// materials (ShipwrightsWorkbench.Sailing.js refusal).
func (s *shared) workbenchRefusalText(p *game.Player, recipe WorkbenchRecipeRow) string {
	messages := s.tables.Workbench.Messages
	if !s.hasWorkbenchTools(p) {
		return messages.NoTools
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillConstruction) < recipe.Level {
		return formatWorkbench(messages.Level, map[string]string{
			"level": strconv.Itoa(recipe.Level), "product": recipe.Product,
		})
	}
	if s.makeable(p, recipe) < 1 {
		return formatWorkbench(messages.NoMaterials, map[string]string{
			"materials": recipe.Need, "product": recipe.Product,
		})
	}
	return ""
}

// workbenchMessageBox shows a message box, then runs an
// action when it's continued (ShipwrightsWorkbench.
// Sailing.js messageBox).
func workbenchMessageBox(p *game.Player, text string, then func()) {
	builder := game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text))
	if then != nil {
		builder.Add(game.NewActionDialogue(1, game.DialogueActionFunc(then)))
	}
	p.GetDialogueManager().StartDialogues(builder)
}

// hasRoom reports whether one craft's products fit: free
// slots plus the slots the materials free, or any material
// partly from the sack (its products drop instead)
// (ShipwrightsWorkbench.Sailing.js hasRoom).
func (s *shared) hasRoom(p *game.Player, recipe WorkbenchRecipeRow) bool {
	inventory := p.Inventory()
	if inventory == nil {
		return false
	}
	freed := 0
	fromSack := false
	for _, material := range recipe.MaterialIDs {
		held := inventory.GetAmount(material.ItemID)
		if held < material.Amount {
			fromSack = true
		}
		if s.isStackable(material.ItemID) {
			if held > 0 && held <= material.Amount {
				freed++
			}
		} else {
			freed += minInt(held, material.Amount)
		}
	}
	amount := recipe.Amount
	if amount < 1 {
		amount = 1
	}
	return fromSack || inventory.GetFreeSlots()+freed >= amount
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// openWorkbench is the workbench's Craft: choose a
// category (ShipwrightsWorkbench.Sailing.js craftAtWorkbench).
func (s *shared) openWorkbench(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	s.stopWorkbenchCraft(p)
	if !s.hasWorkbenchTools(p) {
		workbenchMessageBox(p, s.tables.Workbench.Messages.NoTools, nil)
		return true
	}
	categories := s.tables.Workbench.Categories
	label := func(index int, fallback string) string {
		if index < len(categories) && categories[index] != "" {
			return categories[index]
		}
		return fallback
	}
	s.api.SendMultiChatboxPrompt(p, s.tables.Workbench.Prompt,
		label(0, "Hull parts."), plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			s.openWorkbenchMenu(player, "hull", event.Location)
		}),
		label(1, "Repair kits."), plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			s.openWorkbenchMenu(player, "kits", event.Location)
		}))
	return true
}

// openWorkbenchCategory is a Craft-hull-parts /
// Craft-repair-kits click: straight to that menu.
func (s *shared) openWorkbenchCategory(category string) plugins.ObjectInteractionHandler {
	return func(event *plugins.ObjectInteractionEvent) bool {
		p := event.Player
		s.stopWorkbenchCraft(p)
		if !s.hasWorkbenchTools(p) {
			workbenchMessageBox(p, s.tables.Workbench.Messages.NoTools, nil)
			return true
		}
		s.openWorkbenchMenu(p, category, event.Location)
		return true
	}
}

// openWorkbenchMenu opens a category's creation menu
// (ShipwrightsWorkbench.Sailing.js openMenu).
func (s *shared) openWorkbenchMenu(p *game.Player, category string, anchor game.Location) {
	menu, ok := s.tables.Workbench.Menus[category]
	if !ok {
		return
	}
	recipes := s.tables.Workbench.Recipes[category]
	items := make([]int, 0, len(recipes))
	maxAmount := 1
	for _, recipe := range recipes {
		items = append(items, recipe.ProductID)
		if can := s.makeable(p, recipe); can > maxAmount {
			maxAmount = can
		}
	}
	creation := game.NewCreationMenu(menu.Title, items, func(itemID, amount int) {
		for _, recipe := range recipes {
			if recipe.ProductID == itemID {
				s.startWorkbenchCraft(p, category, recipe, amount, anchor)
				return
			}
		}
	}, game.CreationMenuOptions{MaxAmount: &maxAmount, Mode: menu.Mode})
	sender, ok := p.Session.(game.CreationMenuSender)
	if !ok {
		return
	}
	lastItem, hasLastItem := p.CreationMenuLastItem()
	sender.SendCreationMenu(creation, p.ItemName, lastItem, hasLastItem)
}

// startWorkbenchCraft starts making a recipe
// (ShipwrightsWorkbench.Sailing.js startCrafting).
func (s *shared) startWorkbenchCraft(p *game.Player, category string, recipe WorkbenchRecipeRow, amount int, anchor game.Location) {
	s.stopWorkbenchCraft(p)
	if amount < 1 {
		amount = 1
	}
	if refused := s.workbenchRefusalText(p, recipe); refused != "" {
		var reopen func()
		if refused != s.tables.Workbench.Messages.NoTools {
			reopen = func() { s.openWorkbenchMenu(p, category, anchor) }
		}
		workbenchMessageBox(p, refused, reopen)
		return
	}
	if !s.hasRoom(p, recipe) {
		p.SendMessage(s.tables.Workbench.Messages.NoRoom)
		return
	}
	craft := &workbenchCraft{category: category, recipe: recipe, remaining: amount, anchor: anchor}
	workbenchCrafts[p] = craft
	s.hammerWorkbench(p)
	craft.task = game.NewTask(1, func(cycle int64) bool {
		return s.workbenchTick(p, craft)
	})
	craft.task.OnStop = func() {
		if workbenchCrafts[p] == craft {
			delete(workbenchCrafts, p)
		}
	}
	if manager := s.taskManager(); manager != nil {
		manager.Schedule(craft.task)
	}
}

// stopWorkbenchCraft stops a player's crafting.
func (s *shared) stopWorkbenchCraft(p *game.Player) {
	craft := workbenchCrafts[p]
	if craft == nil {
		return
	}
	delete(workbenchCrafts, p)
	if craft.task != nil {
		craft.task.Stop()
	}
}

// hammerWorkbench plays the hammering animation and sound.
func (s *shared) hammerWorkbench(p *game.Player) {
	if anim := s.workbenchAnim(); anim >= 0 {
		p.PerformAnimation(anim, 0)
	}
	playSound(p, s.tables.Workbench.Sound, 0)
}

// workbenchTick is one tick of crafting
// (ShipwrightsWorkbench.Sailing.js the crafting task).
// True stops the task.
func (s *shared) workbenchTick(p *game.Player, craft *workbenchCraft) bool {
	stop := func() bool {
		if workbenchCrafts[p] == craft {
			delete(workbenchCrafts, p)
		}
		return true
	}
	if workbenchCrafts[p] != craft || !present(p) {
		return stop()
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return stop()
	}
	if queue := p.MovementQueue(); queue != nil && queue.Size() > 0 {
		return stop()
	}
	if p.GetInterfaceId() >= 0 {
		return stop()
	}
	if !withinChebyshev(p.Location(), craft.anchor, 2) {
		return stop()
	}
	craft.ticks++
	tick := craft.ticks % craft.recipe.Ticks
	switch tick {
	case 0:
		if s.workbenchRefusalText(p, craft.recipe) != "" || !s.hasRoom(p, craft.recipe) {
			return stop()
		}
		s.hammerWorkbench(p)
	case craft.recipe.Ticks - 1:
		if s.workbenchRefusalText(p, craft.recipe) != "" || !s.hasRoom(p, craft.recipe) {
			return stop()
		}
		s.craftWorkbenchItem(p, craft.recipe)
		craft.remaining--
		if craft.remaining <= 0 {
			return stop()
		}
	}
	return false
}

// withinChebyshev reports whether two tiles are within a
// Chebyshev distance.
func withinChebyshev(a, b game.Location, distance int) bool {
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	return dx <= distance && dy <= distance
}

// craftWorkbenchItem makes one product: materials from
// the inventory first, then storage; the product to the
// inventory, or dropped at the player's feet
// (ShipwrightsWorkbench.Sailing.js craft).
func (s *shared) craftWorkbenchItem(p *game.Player, recipe WorkbenchRecipeRow) {
	inventory := p.Inventory()
	for _, material := range recipe.MaterialIDs {
		remaining := material.Amount
		if inventory != nil {
			held := inventory.GetAmount(material.ItemID)
			if held > remaining {
				held = remaining
			}
			if held > 0 {
				inventory.Delete(material.ItemID, held)
				remaining -= held
			}
		}
		if remaining > 0 {
			s.storageTake(p, material.ItemID, remaining)
		}
	}
	amount := recipe.Amount
	if amount < 1 {
		amount = 1
	}
	for i := 0; i < amount; i++ {
		product := game.NewItem(recipe.ProductID, 1)
		if inventory != nil && inventory.CanTake(product) {
			inventory.Add(product, true)
		} else if s.registerGroundItem != nil {
			s.registerGroundItem(game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username, p.Location(), recipe.ProductID, 1, nil, false, -1, false, nil))
		}
	}
	grantXP(p, game.SkillConstruction, recipe.XP*s.outfitMultiplier(p))
	spam(p, formatWorkbench(s.tables.Workbench.Messages.Crafted, map[string]string{
		"product": recipe.Product,
	}))
}

// registerWorkbench wires the workbench
// (ShipwrightsWorkbench.Sailing.js register).
func (s *shared) registerWorkbench() {
	s.api.OnObjectInteractionNamed("Shipwrights' Workbench", map[string]plugins.ObjectInteractionHandler{
		"Craft":             s.openWorkbench,
		"Craft-hull-parts":  s.openWorkbenchCategory("hull"),
		"Craft-repair-kits": s.openWorkbenchCategory("kits"),
	})
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.stopWorkbenchCraft(event.Player)
		}
	})
}
