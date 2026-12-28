package slayer

// Rewards (Rewards.Slayer.js): the Slayer Rewards interface
// (slayer_rewards, 426), opened by a master's Rewards
// option. The cache's scripts draw every tab from the Slayer
// varps; the server answers the clicks:
//
// - confirm_button (426:11), one dynamic child per choice,
//   its slot saying which (cache scripts 414, 423 and 426):
//   - 0-66: an unlock's bit (slayer_unlock). Locked: unlock
//     it for its cost. Unlocked: lock it again, no refund;
//     bits 35, 43 and 53 (superiors, fossil wyverns,
//     revenants) turn their toggle varbit instead.
//   - 67 cancel the task, 68 block it, 75 extend
//     everything, 76/77 store/unstore (not built).
//   - 69-73 and 78 unblock block slots 1-5 and 6; 74 the
//     diary slot.
// - view_tasks (426:36): the master's task list
//   (slayer_rewards_task_list, 924).
// - buy_items (426:25): enum 840's items, 841 the amount per
//   purchase, 842 the price; ops 2-5 buy 1/5/10/50.
//
// Opening (rsprox captures): slayer_master_in_focus = the
// master; varps if1/if2/if3 = the task's count, id and boss
// id (the Tasks tab reads them); if_setevents on
// confirm_button, view_tasks and buy_items. Costs: block per
// master and cancel 30 (100 Mortimer) from cache scripts 823
// and 9741; block slots need 50-300 quest points (script
// 9738) or the Lumbridge & Draynor elite diary (varbit 4538)
// for the seventh.

import (
	"fmt"
	"strconv"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/session"
)

const (
	// popupOverlay is popupoverlay, the host of script 4212's
	// Yes/No popup.
	popupOverlay = 289
	// taskListInitScript is the task list's init script.
	taskListInitScript = 8059
	// popupScript is the Yes/No popup script (4212).
	popupScript = 4212
)

func rewardsUID(group, child int) int { return (group << 16) | child }

var (
	rewardsPopupUID         = rewardsUID(rewardsInterface, 5)
	rewardsConfirmButtonUID = rewardsUID(rewardsInterface, 11)
	rewardsBuyItemsUID      = rewardsUID(rewardsInterface, 25)
	rewardsViewTasksUID     = rewardsUID(rewardsInterface, 36)
	taskListClickableUID    = rewardsUID(taskListInterface, 9)
)

const (
	rewardsSlotCancel    = 67
	rewardsSlotBlock     = 68
	rewardsSlotExtendAll = 75
	rewardsSlotStore     = 76
	rewardsSlotUnstore   = 77
	rewardsSlotDiary     = 74
)

// rewardsUnblockSlots maps a confirm slot to its block slot.
var rewardsUnblockSlots = map[int]string{
	69: "1", 70: "2", 71: "3", 72: "4", 73: "5", 78: "6", 74: "diary",
}

// rewardsBlockSlots are the block slots in order.
var rewardsBlockSlots = []string{"1", "2", "3", "4", "5", "6", "diary"}

// rewardsSlotQuestPoints are the quest points each block slot
// needs (script 9738).
var rewardsSlotQuestPoints = map[string]int{
	"1": 50, "2": 100, "3": 150, "4": 200, "5": 250, "6": 300,
}

// rewardsBuyCounts maps a buy op to how many purchases it
// makes (ops 2-5 buy 1/5/10/50).
var rewardsBuyCounts = map[int]int{2: 1, 3: 5, 4: 10, 5: 50}

// rewardsUnlockVarps are the three unlock varps, in bit order.
var rewardsUnlockVarps = []string{"slayer_rewards_unlocks", "slayer_rewards_unlocks1", "slayer_rewards_unlocks2"}

// costOf is what a reward costs this player: content may
// lower it ("slayer:reward-cost" { player, kind, cost, ... },
// a league relic's free rewards); `kind` is "unlock" (with
// `bit`), "extend", "cancel", "block" or "buy" (with
// `itemId`). Never below 0.
func (s *shared) costOf(p *game.Player, kind string, cost int, bit, itemID int) int {
	req := &SlayerRewardCostEvent{Player: p, Kind: kind, Cost: cost, Bit: bit, ItemID: itemID}
	s.ask("slayer:reward-cost", req)
	if req.Cost >= 0 {
		return req.Cost
	}
	return cost
}

// spend pays `cost` points for `what`, or says the player
// can't afford it.
func (s *shared) spend(p *game.Player, cost int, what string) bool {
	if s.points(p) < cost {
		s.message(p, "You need "+strconv.Itoa(cost)+" points to "+what+".")
		return false
	}
	s.setVarbitNamed(p, "slayer_points", s.points(p)-cost)
	return true
}

// focusMaster is the master in focus (slayer_master_in_focus).
func (s *shared) focusMaster(p *game.Player) *Master {
	if s.tables == nil {
		return nil
	}
	return s.tables.Masters[s.varbit(p, "slayer_master_in_focus")]
}

// --- Opening ---

// openRewardsEvent opens the Rewards interface
// (slayer:open-rewards).
func (s *shared) openRewardsEvent(payload any) {
	req, ok := payload.(*SlayerOpenRewardsEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	s.openRewardsUI(req.Player, req.MasterID)
}

// openRewardsUI opens the Rewards interface for a master.
func (s *shared) openRewardsUI(p *game.Player, masterID int) {
	task := s.taskContextOf(p)
	s.setVarbitNamed(p, "slayer_master_in_focus", masterID)
	s.setVarp(p, s.varpID("if1"), task.Count)
	s.setVarp(p, s.varpID("if2"), task.TaskID)
	s.setVarp(p, s.varpID("if3"), task.Task.BossID)
	s.setVarp(p, s.varpID("if4"), 0)
	s.setVarp(p, s.varpID("if5"), 0)
	s.setVarp(p, s.varpID("if6"), 0)
	s.save(p)
	sender := rewardsSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterface(rewardsInterface)
	sender.SendInterfaceFlagsRange(rewardsConfirmButtonUID, 0, 78, 1<<1)
	sender.SendInterfaceFlagsRange(rewardsViewTasksUID, 0, 1, 1<<1)
	sender.SendInterfaceFlagsRange(rewardsBuyItemsUID, 0, 5, (1<<2)|(1<<3)|(1<<4)|(1<<5)|(1<<10))
}

// refreshTask sends if1-if3 again after a change (the Tasks
// tab reads them).
func (s *shared) refreshTask(p *game.Player) {
	task := s.taskContextOf(p)
	s.setVarp(p, s.varpID("if1"), task.Count)
	s.setVarp(p, s.varpID("if2"), task.TaskID)
	s.setVarp(p, s.varpID("if3"), task.Task.BossID)
	s.save(p)
}

// rewardsSender is the session surface Rewards needs.
type rewardsSender interface {
	SendInterface(id int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	MountSubInterface(targetUID, groupID, typ int) *session.SubInterfaceMount
	GetSubInterfaceAt(targetUID int) (*session.SubInterfaceMount, bool)
	CloseSubInterfaceMount(mount *session.SubInterfaceMount) bool
}

func rewardsSenderOf(p *game.Player) rewardsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, ok := p.Session.(rewardsSender)
	if !ok {
		return nil
	}
	return sender
}

// --- Unlocks ---

// unlock buys or re-locks an unlock bit.
func (s *shared) unlock(p *game.Player, bit int) {
	if s.tables == nil {
		return
	}
	entry, ok := s.tables.UnlockByBit[bit]
	if !ok || entry == nil {
		return
	}
	if s.unlockBit(p, bit) {
		if toggle, ok := unlockToggleVarbits[bit]; ok {
			id := s.varbitID(toggle)
			if id >= 0 {
				s.setVarbit(p, id, 1-s.getVarbit(p, id))
				s.save(p)
			}
			return
		}
		s.setUnlockBit(p, bit, false)
		return
	}
	if !s.spend(p, s.costOf(p, "unlock", entry.Cost, bit, 0), "unlock this") {
		return
	}
	s.setUnlockBit(p, bit, true)
	s.ask("slayer:unlocked", &SlayerUnlockEvent{Player: p, Name: entry.Name, Bit: bit, Unlocked: true})
}

// extendAll buys every extension (the Extend tab's unlocks)
// still locked, paid for at once.
func (s *shared) extendAll(p *game.Player) {
	if s.tables == nil {
		return
	}
	var locked []*UnlockRow
	for _, entry := range s.tables.Unlocks {
		if entry.Tab == 1 && !s.unlockBit(p, entry.Bit) {
			locked = append(locked, entry)
		}
	}
	if len(locked) == 0 {
		return
	}
	cost := 0
	for _, entry := range locked {
		cost += s.costOf(p, "extend", entry.Cost, entry.Bit, 0)
	}
	if !s.spend(p, cost, "extend everything") {
		return
	}
	for _, entry := range locked {
		s.setUnlockBit(p, entry.Bit, true)
	}
}

// --- Cancelling and blocking ---

// cancelCost is what cancelling the current task costs:
// 100 for Mortimer, 30 otherwise (cache scripts 823, 9741).
func (s *shared) cancelCost(p *game.Player) int {
	if s.varbit(p, "slayer_master") == mortimerID {
		return 100
	}
	return 30
}

// cancelPrice is what cancelling the current task costs this
// player now.
func (s *shared) cancelPrice(p *game.Player) int {
	return s.costOf(p, "cancel", s.cancelCost(p), 0, 0)
}

// cancel cancels the task for its price; `quiet` leaves the
// line to the master who says it.
func (s *shared) cancel(p *game.Player, quiet bool) bool {
	if s.current(p).Row == nil {
		return false
	}
	if !s.spend(p, s.cancelPrice(p), "cancel your task") {
		return false
	}
	s.clear(p)
	s.refreshTask(p)
	if !quiet {
		s.message(p, taskCancelled)
	}
	return true
}

// cancelEvent is "slayer:cancel-task" { player, quiet? }: a
// master's "Can I cancel that task?"; sets `cancelled` on
// the request.
func (s *shared) cancelEvent(payload any) {
	req, ok := payload.(*SlayerCancelTaskEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	req.Cancelled = s.cancel(req.Player, req.Quiet)
}

// slotOpen reports whether a block slot is open to the
// player: 50-300 quest points, or the Lumbridge & Draynor
// elite diary for the seventh.
func (s *shared) slotOpen(p *game.Player, slot string) bool {
	if slot == "diary" {
		return s.getVarbit(p, lumbridgeEliteVarbit) == 1
	}
	return s.getVarp(p, questPointsVarp) >= rewardsSlotQuestPoints[slot]
}

// blockVarbitName is a block slot's varbit name.
func blockVarbitName(master *Master, slot string) string {
	return fmt.Sprintf("slayer_blocked_%s_%s", master.Blocks, slot)
}

// hasBlockVarbit reports whether a block slot's varbit
// resolves.
func (s *shared) hasBlockVarbit(master *Master, slot string) bool {
	if s.tables == nil {
		return false
	}
	_, ok := s.tables.VarbitID(blockVarbitName(master, slot))
	return ok
}

// block blocks the current task with the master in focus:
// confirm first if the master doesn't give it.
func (s *shared) block(p *game.Player) {
	master := s.focusMaster(p)
	task := s.taskContextOf(p)
	if master == nil || task.Task.Row == nil {
		return
	}
	offered := false
	for _, entry := range master.Tasks {
		if entry.Task != nil && entry.Task.ID == task.TaskID {
			offered = true
			break
		}
	}
	if offered {
		s.blockNow(p, master, task)
		return
	}
	s.confirm(p, "Task Blocking|This master doesn't offer this task.<br>Are you sure you want to block it?|Yes|No",
		func() { s.blockNow(p, master, task) })
}

// blockNow blocks the task now. The confirm's Yes can come
// after the task changed (finished, cancelled, a new one):
// block only the one still held.
func (s *shared) blockNow(p *game.Player, master *Master, task taskContext) {
	held := s.taskContextOf(p)
	if held.Task.Row == nil || held.TaskID != task.TaskID {
		return
	}
	for _, candidate := range rewardsBlockSlots {
		if s.hasBlockVarbit(master, candidate) && s.varbit(p, blockVarbitName(master, candidate)) == task.TaskID {
			s.message(p, "You have already blocked this task with this master.")
			return
		}
	}
	slot := ""
	for _, candidate := range rewardsBlockSlots {
		if s.hasBlockVarbit(master, candidate) && s.slotOpen(p, candidate) && s.varbit(p, blockVarbitName(master, candidate)) == 0 {
			slot = candidate
			break
		}
	}
	if slot == "" {
		s.message(p, "You don't have a free block slot with this master.")
		return
	}
	if !s.spend(p, s.costOf(p, "block", master.BlockCost, 0, 0), "block your task") {
		return
	}
	s.setVarbitNamed(p, blockVarbitName(master, slot), task.TaskID)
	s.clear(p)
	s.refreshTask(p)
}

// unblock frees a block slot (free).
func (s *shared) unblock(p *game.Player, slot string) {
	master := s.focusMaster(p)
	if master == nil || !s.hasBlockVarbit(master, slot) {
		return
	}
	s.setVarbitNamed(p, blockVarbitName(master, slot), 0)
}

// confirm shows the cache's Yes/No popup (script 4212); the
// answer comes back as a count, 1 = Yes.
func (s *shared) confirm(p *game.Player, text string, onYes func()) {
	sender := rewardsSenderOf(p)
	if sender == nil {
		return
	}
	sender.MountSubInterface(rewardsPopupUID, popupOverlay, 1)
	sender.SendClientScript(popupScript, game.ClientScriptString(text), game.ClientScriptInt(rewardsPopupUID))
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(answer int) {
			if mount, ok := sender.GetSubInterfaceAt(rewardsPopupUID); ok && mount != nil {
				sender.CloseSubInterfaceMount(mount)
			}
			if answer == 1 {
				onYes()
			}
		},
	})
}

// --- Clicks ---

// whileOpen answers the rewards' buttons only while the
// rewards are open (a master's Rewards option): a click on
// them with the interface closed bought, unlocked, cancelled
// and blocked tasks anywhere, with no master there.
func (s *shared) whileOpen(handler func(*plugins.InterfaceActionClickEvent) bool) func(*plugins.InterfaceActionClickEvent) bool {
	return func(event *plugins.InterfaceActionClickEvent) bool {
		if event == nil || event.Player == nil {
			return true
		}
		if event.Player.GetInterfaceId() != rewardsInterface {
			return true
		}
		return handler(event)
	}
}

// confirmSlot returns the confirm click's slot.
func confirmSlot(event *plugins.InterfaceActionClickEvent) int {
	if event.HasSlot {
		return event.Slot
	}
	return event.Action
}

// confirmClick handles a confirm_button click.
func (s *shared) confirmClick(event *plugins.InterfaceActionClickEvent) bool {
	slot := confirmSlot(event)
	switch {
	case slot == rewardsSlotCancel:
		s.cancel(event.Player, false)
	case slot == rewardsSlotBlock:
		s.block(event.Player)
	case slot == rewardsSlotExtendAll:
		s.extendAll(event.Player)
	case rewardsUnblockSlots[slot] != "":
		s.unblock(event.Player, rewardsUnblockSlots[slot])
	case slot == rewardsSlotStore || slot == rewardsSlotUnstore:
		s.message(event.Player, "Task storage isn't available yet.")
	default:
		if s.tables != nil {
			if _, ok := s.tables.UnlockByBit[slot]; ok {
				s.unlock(event.Player, slot)
			}
		}
	}
	return true
}

// viewTasks opens the master's task list (924).
func (s *shared) viewTasks(event *plugins.InterfaceActionClickEvent) bool {
	if confirmSlot(event) != 0 {
		return true
	}
	sender := rewardsSenderOf(event.Player)
	if sender == nil {
		return true
	}
	sender.MountSubInterface(rewardsPopupUID, taskListInterface, 1)
	sender.SendInterfaceFlagsRange(taskListClickableUID, 0, 37, 1<<1)
	sender.SendClientScript(taskListInitScript, game.ClientScriptInt(rewardsPopupUID), game.ClientScriptInt(5), game.ClientScriptInt(9))
	return true
}

// buy buys from the buy tab: enum 840's items, 841 the
// amount per purchase, 842 the price; ops 2-5 buy 1/5/10/50.
func (s *shared) buy(event *plugins.InterfaceActionClickEvent) bool {
	if s.tables == nil || event.Player == nil {
		return true
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	count, ok := rewardsBuyCounts[op]
	if !ok {
		return true
	}
	slot := confirmSlot(event)
	item, ok := cache.ParamInt(s.tables.EnumItems, slot)
	if !ok || item < 0 {
		return true
	}
	each, ok := cache.ParamInt(s.tables.EnumAmounts, item)
	if !ok || each == 0 {
		each = 1
	}
	basePrice, _ := cache.ParamInt(s.tables.EnumPrices, item)
	price := s.costOf(event.Player, "buy", basePrice, 0, item)
	p := event.Player
	stackable := false
	if defs := p.ItemDefinitions(); defs != nil {
		stackable = defs.IsStackable(item)
	}
	inv := p.Inventory()
	bought := 0
	for ; bought < count; bought++ {
		if s.points(p) < price {
			break
		}
		room := false
		if inv != nil {
			if stackable {
				room = inv.GetFreeSlots() > 0 || inv.Contains(item)
			} else {
				room = inv.GetFreeSlots() > 0
			}
		}
		if !room {
			break
		}
		s.setVarbitNamed(p, "slayer_points", s.points(p)-price)
		inv.Adds(item, each)
	}
	if bought == 0 {
		if s.points(p) < price {
			s.message(p, "You need "+strconv.Itoa(price)+" points to buy that.")
		} else {
			s.message(p, "You don't have enough inventory space.")
		}
	}
	return true
}

// registerRewards wires Rewards.
func (s *shared) registerRewards() {
	s.api.OnCustomEvent("slayer:open-rewards", s.openRewardsEvent)
	s.api.OnCustomEvent("slayer:cancel-task", s.cancelEvent)
	s.api.OnInterfaceActionButton([]int{rewardsConfirmButtonUID}, s.whileOpen(s.confirmClick))
	s.api.OnInterfaceActionButton([]int{rewardsViewTasksUID}, s.whileOpen(s.viewTasks))
	s.api.OnInterfaceActionButton([]int{rewardsBuyItemsUID}, s.whileOpen(s.buy))
}
