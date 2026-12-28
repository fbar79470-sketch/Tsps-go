package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// portTestPlayer builds a player with table-backed item
// definitions and the given base Sailing level.
func portTestPlayer(t *testing.T, s *shared, name string, sailingLevel int) (*game.Player, *fakeSession) {
	t.Helper()
	p, session := newSailingTestPlayer(name)
	p.SetItemDefinitions(portTestDefs{s: s})
	p.Skills().SetMaxLevel(game.SkillSailing, sailingLevel)
	p.Skills().SetCurrentLevel(game.SkillSailing, sailingLevel, true)
	return p, session
}

func TestPortSlotLimitAndBoard(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := portTestPlayer(t, s, "boarder2", 30)
	if got := portSlotLimit(p); got != 3 {
		t.Fatalf("slot limit at 30 = %d, want 3", got)
	}
	rows := s.portBoardTasks(p, "port_sarim")
	if len(rows) != portBoardSize {
		t.Fatalf("board rows = %d, want %d", len(rows), portBoardSize)
	}
	seen := map[int]bool{}
	for _, row := range rows {
		if seen[row] {
			t.Fatalf("board row %d repeated", row)
		}
		seen[row] = true
		if s.portTaskByRow(row) == nil {
			t.Fatalf("board row %d has no task", row)
		}
	}
	// The board is kept between opens.
	if again := s.portBoardTasks(p, "port_sarim"); len(again) != len(rows) || again[0] != rows[0] {
		t.Fatal("board tasks changed between opens")
	}
	// Opening sends the board interface.
	s.portOpenBoard(p, "port_sarim")
	if p.GetInterfaceId() != boardGroup {
		t.Fatalf("interface = %d, want board", p.GetInterfaceId())
	}
	// Accepting a task fills the first free slot. The
	// board's rows are random per run and may sit above
	// level 30 (acceptance then refuses on level — the
	// race-run flake), so raise the player to 99 first;
	// the slot-limit checks above already ran at 30.
	p.Skills().SetMaxLevel(game.SkillSailing, 99)
	p.Skills().SetCurrentLevel(game.SkillSailing, 99, true)
	task := s.portTaskByRow(rows[0])
	s.portAnswerTask(p, "port_sarim", task, 1)
	slots := s.portSlots(p)
	if slots[0] == nil || slots[0].ID != task.ID {
		t.Fatalf("slots = %+v, want task %d in slot 0", slots, task.ID)
	}
	if session.varbits[varbitPortSlot0ID] != task.ID {
		t.Fatalf("slot varbit = %d, want %d", session.varbits[varbitPortSlot0ID], task.ID)
	}
	// Accepting again is refused as a duplicate.
	if refusal := s.portTaskRefusal(p, task); refusal != "You have already accepted this task." {
		t.Fatalf("refusal = %q", refusal)
	}
	// A high-level task is refused on level.
	high := &PortTaskRow{ID: 99999, Level: 100, Name: "Impossible"}
	if refusal := s.portTaskRefusal(p, high); refusal == "" {
		t.Fatal("level refusal missing")
	}
}

func TestPortCourierFlow(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	seedPortRand(t, 0.9) // reward-bag roll misses: coin bag
	p, session := portTestPlayer(t, s, "courier2", 30)
	task := s.portTaskByID(1)
	if task == nil {
		t.Fatal("task 1 missing")
	}
	held := s.portSlots(p)
	held[0] = &portTaskSlot{ID: task.ID}
	s.portWriteSlots(p, held)

	source := s.dockByID(task.CargoPort)
	destination := s.dockByID(task.Destination)
	if source == nil || destination == nil || source.Gangplank == nil || destination.Gangplank == nil {
		t.Fatal("task docks missing")
	}
	sourceLoc := game.Location{X: source.Gangplank.X, Y: source.Gangplank.Y, Z: 0}
	destLoc := game.Location{X: destination.Gangplank.X, Y: destination.Gangplank.Y, Z: 0}

	xpBefore := p.Skills().Experience(game.SkillSailing)
	s.portTakeCargo(p, sourceLoc, "choose")
	if crate, ok := s.portHeldCrate(p); !ok || crate != task.Crate {
		t.Fatalf("held crate = %d/%v, want %d", crate, ok, task.Crate)
	}
	if got := s.portSlots(p)[0].Taken; got != 1 {
		t.Fatalf("taken = %d, want 1", got)
	}
	// Delivering at the wrong port is refused.
	s.portDepositCargo(&plugins.ObjectInteractionEvent{Player: p, Location: sourceLoc})
	if _, ok := s.portHeldCrate(p); !ok {
		t.Fatal("crate left hands at the source port without the warning answer")
	}
	// Answer the deposit warning with "No." (option 3):
	// the crate stays in hand.
	p.GetDialogueManager().HandleOption(game.DialogueOption(3))
	if _, ok := s.portHeldCrate(p); !ok {
		t.Fatal("crate left hands after answering No")
	}
	// Deliver at the destination: the task completes.
	s.portDepositCargo(&plugins.ObjectInteractionEvent{Player: p, Location: destLoc})
	if slot := s.portSlots(p)[0]; slot != nil {
		t.Fatalf("slot = %+v, want completed (nil)", slot)
	}
	if got := p.Skills().Experience(game.SkillSailing) - xpBefore; got <= 0 {
		t.Fatalf("sailing XP gained = %d, want the task XP", got)
	}
	if got := p.Inventory().GetAmount(s.tables.PortTasks.CoinBags[0]); got != 1 {
		t.Fatalf("coin bags = %d, want 1 (task XP %v is tiny)", got, task.XP)
	}
	if session.varps[varpPortTasksCompleted] != 1 {
		t.Fatalf("completed varp = %d, want 1", session.varps[varpPortTasksCompleted])
	}
	found := false
	for _, message := range session.messages {
		if message == "You have finished the "+portBlue(task.Name)+" port task." {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the finished line", session.messages)
	}
}

func TestPortCanBankCargoGate(t *testing.T) {
	s, _, hub := newSailingTestWorld(t)
	p, session := portTestPlayer(t, s, "banker", 30)
	task := s.portTaskByID(1)
	answer := hub.EmitCanBankItem(p, game.NewItem(task.Crate, 1), false)
	if answer == nil || *answer {
		t.Fatalf("crate bank answer = %v, want false", answer)
	}
	found := false
	for _, message := range session.messages {
		if message == portCargoCannotRemove {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the cannot-remove line", session.messages)
	}
	// Quiet queries refuse silently.
	before := len(session.messages)
	answer = hub.EmitCanBankItem(p, game.NewItem(task.Crate, 1), true)
	if answer == nil || *answer {
		t.Fatalf("quiet crate bank answer = %v, want false", answer)
	}
	if len(session.messages) != before {
		t.Fatal("quiet query sent a message")
	}
	// Ordinary items pass undecided.
	if answer := hub.EmitCanBankItem(p, game.NewItem(995, 100), false); answer != nil {
		t.Fatalf("coins bank answer = %v, want nil", *answer)
	}
	// Carrying blocks weapon equips and crate unequips.
	s.portCarryCrate(p, task.Crate, 0)
	equip := &plugins.CanEquipEvent{Player: p, Slot: game.WeaponSlot, Item: game.NewItem(4151, 1)}
	s.portCanEquip(equip)
	if equip.Allow == nil || *equip.Allow {
		t.Fatal("weapon equip while carrying not refused")
	}
	unequip := &plugins.CanUnequipEvent{Player: p, Slot: game.WeaponSlot, Item: game.NewItem(task.Crate, 1)}
	s.portCanUnequip(unequip)
	if unequip.Allow == nil || *unequip.Allow {
		t.Fatal("crate unequip not refused")
	}
}

func TestPortCargoConfiscation(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := portTestPlayer(t, s, "strayer", 30)
	task := s.portTaskByID(1)
	held := s.portSlots(p)
	held[0] = &portTaskSlot{ID: task.ID, Taken: 1}
	s.portWriteSlots(p, held)
	s.portCarryCrate(p, task.Crate, 0)

	// Far from any dock: the leaving warning, then
	// confiscation after the grace ticks.
	p.SetLocation(game.Location{X: 3210, Y: 3424, Z: 0})
	if s.portInPort(p) {
		t.Fatal("Varrock reads as in port")
	}
	for cycle := int64(1); cycle <= 30; cycle++ {
		s.tasks.Process(cycle)
	}
	if _, ok := s.portHeldCrate(p); ok {
		t.Fatal("crate still held after the grace period")
	}
	if got := s.portSlots(p)[0].Taken; got != 0 {
		t.Fatalf("taken = %d, want 0 after confiscation", got)
	}
	leaving, confiscated := false, false
	for _, message := range session.messages {
		if message == portCargoLeaving {
			leaving = true
		}
		if message == portCargoConfiscated {
			confiscated = true
		}
	}
	if !leaving || !confiscated {
		t.Fatalf("messages = %v, want leaving + confiscated", session.messages)
	}
}

func TestPortBountyFlow(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	seedPortRand(t, 0.0) // harvest roll always lands; shark paint rolls in
	p, session := portTestPlayer(t, s, "bountyhunter", 60)
	task := s.portTaskByID(438) // Port Sarim tern bounty
	if task == nil {
		t.Fatal("tern bounty missing")
	}
	bounty, ok := s.bountyOf(task)
	if !ok {
		t.Fatal("bountyOf failed for the tern bounty")
	}
	if bounty.creature != 15228 || bounty.amount <= 0 || bounty.xp != 3465 || bounty.part <= 0 {
		t.Fatalf("bounty = %+v, want tern/3465 with a part", bounty)
	}
	held := s.portSlots(p)
	held[0] = &portTaskSlot{ID: task.ID}
	s.portWriteSlots(p, held)
	s.portBountyAccepted(&portTasksBountyAcceptedEvent{Player: p, Index: 0, Task: task})
	if session.varbits[bountyCounterVarbits[0]] != bounty.amount {
		t.Fatalf("counter = %d, want %d", session.varbits[bountyCounterVarbits[0]], bounty.amount)
	}

	// A harvest strips the table's own part drop and adds
	// the bounty's; the claim counts it.
	drops := []seaHarvestDrop{{ItemID: bounty.part, Amount: 1}, {ItemID: 995, Amount: 10}}
	var extra []seaHarvestDrop
	var claims []seaHarvestClaim
	s.bountyOnHarvest(&seaHarvestEvent{
		Player: p, CreatureNPC: bounty.creature,
		Drops: &drops, Extra: &extra, Claims: &claims,
	})
	if len(drops) != 1 || drops[0].ItemID != 995 {
		t.Fatalf("drops = %+v, want the part stripped", drops)
	}
	if len(extra) != 1 || extra[0].ItemID != bounty.part {
		t.Fatalf("extra = %+v, want the bounty part", extra)
	}
	if len(claims) != 1 {
		t.Fatalf("claims = %d, want 1", len(claims))
	}
	claims[0].Commit()
	if got := s.portSlots(p)[0].Collected; got != 1 {
		t.Fatalf("collected = %d, want 1", got)
	}
	if session.varbits[bountyCounterVarbits[0]] != bounty.amount-1 {
		t.Fatalf("counter = %d, want %d", session.varbits[bountyCounterVarbits[0]], bounty.amount-1)
	}

	// Hand in with all the parts.
	held = s.portSlots(p)
	held[0].Collected = bounty.amount
	s.portWriteSlots(p, held)
	p.Inventory().Adds(bounty.part, bounty.amount)
	xpBefore := p.Skills().Experience(game.SkillSailing)
	if !s.portClaimBounties(p) {
		t.Fatal("bounty not handed in")
	}
	if slot := s.portSlots(p)[0]; slot != nil {
		t.Fatalf("slot = %+v, want nil after hand-in", slot)
	}
	if got := p.Inventory().GetAmount(portCoinsItemID); got != bounty.xp {
		t.Fatalf("coins = %d, want %d", got, bounty.xp)
	}
	if got := p.Skills().Experience(game.SkillSailing) - xpBefore; got <= 0 {
		t.Fatalf("sailing XP gained = %d", got)
	}
	if p.Inventory().GetAmount(bounty.part) != 0 {
		t.Fatal("parts not consumed")
	}
}

func TestPortBags(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	seedPortRand(t, 0.5)
	p, session := portTestPlayer(t, s, "bagopener", 30)

	// Tiny coin bag: 800 + floor(0.5 * 401) = 1000 coins.
	tinyCoin := s.tables.PortTasks.CoinBags[0]
	p.Inventory().Adds(tinyCoin, 1)
	s.portOpenBag(&plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.InventoryInterfaceID,
		ItemID: tinyCoin, Slot: p.Inventory().GetSlotForItemID(tinyCoin), ClickType: 1,
	})
	if got := p.Inventory().GetAmount(portCoinsItemID); got != 1000 {
		t.Fatalf("coins = %d, want 1000", got)
	}
	found := false
	for _, message := range session.messages {
		if message == "You open the bag and find 1,000 coins." {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the coin line", session.messages)
	}

	// Reward bag roll is deterministic under the seed and
	// a blocked opening keeps it.
	tier, local := s.portRewardTable(s.tables.PortTasks.RewardBags["port_sarim"][0])
	if tier == nil {
		t.Fatal("port_sarim tiny reward table missing")
	}
	seedPortRand(t, 0.0)
	reward := portRollReward(tier, local)
	if reward == nil || reward.ItemID < 0 {
		t.Fatalf("reward = %+v", reward)
	}
	if !portValidReward(tier, local, reward) {
		t.Fatal("rolled reward does not validate")
	}
	if portValidReward(tier, local, &pendingBagReward{ItemID: reward.ItemID, Amount: reward.Amount + 100000}) {
		t.Fatal("out-of-range reward validates")
	}

	// Open a reward bag with a full inventory: the roll is
	// kept, then delivered once enough slots free. Use a
	// kept roll of a non-stackable multi-item reward so
	// the one slot the bag frees is not enough.
	rewardBag := s.tables.PortTasks.RewardBags["port_sarim"][0]
	var kept *pendingBagReward
	for _, bags := range s.tables.PortTasks.RewardBags {
		for _, bag := range bags {
			bagTier, bagLocal := s.portRewardTable(bag)
			if bagTier == nil {
				continue
			}
			for _, row := range append(append([]RewardRollRow{}, bagTier.Shared...), bagLocal...) {
				if row.Min >= 2 && !s.isStackable(row.ItemID) {
					kept = &pendingBagReward{ItemID: row.ItemID, Amount: row.Min}
					rewardBag = bag
					break
				}
			}
			if kept != nil {
				break
			}
		}
		if kept != nil {
			break
		}
	}
	if kept == nil {
		t.Fatal("no multi-item non-stackable reward row in any reward table")
	}
	s.portWritePendingRewards(p, map[int]*pendingBagReward{rewardBag: kept})
	p.Inventory().ResetItems()
	p.Inventory().Adds(rewardBag, 1)
	for p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(4151, 1)
	}
	s.portOpenBag(&plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.InventoryInterfaceID,
		ItemID: rewardBag, Slot: p.Inventory().GetSlotForItemID(rewardBag), ClickType: 1,
	})
	pending := s.portPendingRewardsOf(p)
	if pending[rewardBag] == nil {
		t.Fatal("blocked reward opening kept no roll")
	}
	if p.Inventory().GetAmount(rewardBag) != 1 {
		t.Fatal("bag consumed despite the blocked opening")
	}
	p.Inventory().DeleteNumber(4151, kept.Amount)
	s.portOpenBag(&plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.InventoryInterfaceID,
		ItemID: rewardBag, Slot: p.Inventory().GetSlotForItemID(rewardBag), ClickType: 1,
	})
	if got := p.Inventory().GetAmount(kept.ItemID); got != kept.Amount {
		t.Fatalf("reward delivered = %d x %d, want the kept roll %+v", got, kept.ItemID, kept)
	}
	if s.portPendingRewardsOf(p)[rewardBag] != nil {
		t.Fatal("pending roll not cleared after delivery")
	}
}

func TestPortLogCancel(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := portTestPlayer(t, s, "logger", 30)
	task := s.portTaskByID(1)
	held := s.portSlots(p)
	held[0] = &portTaskSlot{ID: task.ID}
	s.portWriteSlots(p, held)

	s.portLogOpen(p, 1)
	if session.varbits[varbitLogTab] != 1 || session.varbits[varbitLogFirst] != 1 {
		t.Fatalf("log varbits = %d/%d", session.varbits[varbitLogTab], session.varbits[varbitLogFirst])
	}
	s.portClickLog(&plugins.InterfaceActionClickEvent{
		Player: p, GroupID: logGroup, ChildID: logTasksChild, Action: 1, Slot: 0, HasSlot: true,
	})
	if session.varbits[varbitLogOpened] != 1 {
		t.Fatalf("opened slot varbit = %d, want 1", session.varbits[varbitLogOpened])
	}
	// With the warning disabled, Cancel cancels at once.
	session.varbits[varbitLogWarnOff] = 1
	s.portClickLog(&plugins.InterfaceActionClickEvent{
		Player: p, GroupID: logGroup, ChildID: logCancelChild, Action: 1,
	})
	if slot := s.portSlots(p)[0]; slot != nil {
		t.Fatalf("slot = %+v, want cancelled", slot)
	}
}

func TestPortHoldWarning(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _, boat := boardTestPlayer(t, s, core, "warner")
	task := s.portTaskByID(1)
	held := s.portSlots(p)
	held[0] = &portTaskSlot{ID: task.ID, Taken: 1}
	s.portWriteSlots(p, held)
	if s.storeCargo(boat, task.Crate, 1) != 1 {
		t.Fatal("crate did not store")
	}
	if !s.portCargoForPort(p, boat, task.Destination) {
		t.Fatal("cargoForPort false with the crate in the hold")
	}
	proceeded := false
	if !s.portHoldWarn(p, boat, task.Destination, func() { proceeded = true }) {
		t.Fatal("hold warning did not ask")
	}
	p.GetDialogueManager().HandleOption(game.DialogueOption(1))
	if !proceeded {
		t.Fatal("disembark answer did not proceed")
	}
	// No warning where nothing is owed.
	if s.portHoldWarn(p, boat, "port_sarim", func() {}) {
		t.Fatal("hold warning asked with nothing owed there")
	}
}

func TestPortMasterClaimAndCancel(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, _ := portTestPlayer(t, s, "claimer", 30)
	task := s.portTaskByID(1)
	held := s.portSlots(p)
	held[0] = &portTaskSlot{ID: task.ID, Taken: 1}
	s.portWriteSlots(p, held)
	s.portCarryCrate(p, task.Crate, 0)

	// Claim with nothing to claim still answers (dialogue
	// started) and changes nothing.
	s.portClaimRewards(&plugins.NpcInteractionEvent{Player: p, NpcID: 1})
	// Unclaimed rewards are paid out.
	s.portWriteUnclaimed(p, []int{s.tables.PortTasks.CoinBags[0]})
	s.portClaimRewards(&plugins.NpcInteractionEvent{Player: p, NpcID: 1})
	if got := p.Inventory().GetAmount(s.tables.PortTasks.CoinBags[0]); got != 1 {
		t.Fatalf("claimed bags = %d, want 1", got)
	}
	if len(s.portUnclaimedOf(p)) != 0 {
		t.Fatal("unclaimed not drained")
	}
	// Cancelling drops the task and the carried crate.
	if !s.portCancel(p, 0) {
		t.Fatal("cancel refused")
	}
	if slot := s.portSlots(p)[0]; slot != nil {
		t.Fatalf("slot = %+v, want nil", slot)
	}
	if _, ok := s.portHeldCrate(p); ok {
		t.Fatal("crate still held after cancel")
	}
	// The quest delivery cannot be cancelled.
	quest := s.portTaskByID(599)
	held = s.portSlots(p)
	held[0] = &portTaskSlot{ID: quest.ID, Taken: 1}
	s.portWriteSlots(p, held)
	if s.portCancel(p, 0) {
		t.Fatal("quest delivery cancelled")
	}
}
