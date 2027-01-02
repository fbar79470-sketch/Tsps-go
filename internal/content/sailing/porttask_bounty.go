// Bounty tasks (porttasks/Bounty.PortTasks.js): taken at
// a notice board as couriers are; harvesting the task's
// creature rolls its part while parts are still needed,
// and any port master's Claim-rewards hands them in.
package sailing

import (
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	bountyTaskTable   = 197 // TASK_TABLE (Bounty.PortTasks.js:15)
	bountyJingle      = 6765
	bountyJingleDelay = 30
)

// bountyCounterVarbits are bounty_task_item_counter_1..5
// (Bounty.PortTasks.js:17).
var bountyCounterVarbits = []int{14662, 14663, 14819, 15370, 15397}

// bountyScaledNames are the creatures whose bounty parts
// and pre-rolls scale with damage share
// (Bounty.PortTasks.js:22).
var bountyScaledNames = map[string]bool{
	"Great white shark": true, "Narwhal": true, "Orca": true,
	"Armoured kraken": true, "Vampyre kraken": true, "Veiled kraken": true,
}

// bountyTentacleFirstNames take tentacles before ink sacs
// (Bounty.PortTasks.js:25-26).
var bountyTentacleFirstNames = map[string]bool{
	"Armoured kraken": true, "Vampyre kraken": true,
}

// bountyXPByCreature is each creature's bounty XP
// (sea-combat.json creatures' bountyXp; tables.go's
// SeaCreatureRow does not transcribe it).
var bountyXPByCreature = map[int]int{
	15194: 3465,  // Bull shark
	15196: 8800,  // Hammerhead shark
	15198: 19910, // Tiger shark
	15200: 40370, // Great white shark
	15202: 19910, // Narwhal
	15204: 47080, // Orca
	15206: 14575, // Pygmy kraken
	15208: 30965, // Spined kraken
	15210: 40370, // Armoured kraken
	15212: 47080, // Vampyre kraken
	15576: 47080, // Veiled kraken
	15214: 3465,  // Eagle ray
	15216: 8800,  // Butterfly ray
	15218: 11825, // Stingray
	15222: 3465,  // Osprey
	15224: 14575, // Albatross
	15226: 11825, // Frigatebird
	15228: 3465,  // Tern
	15230: 3465,  // Mogre
	15232: 3465,  // Mogre
}

// bountyPreRollPattern / bountyBoostedPattern are the
// scaled pre-roll and boosted-unique item names
// (Bounty.PortTasks.js:27-28), in the npcdrops chance-rule
// pattern form.
const (
	bountyPreRollPattern = "/^(?:Narwhal horn|Dragon nails|Dragon metal sheet|Dragon keel parts|Large dragon keel parts|Echo pearl|Broken dragon hook|Bottled storm|Dragon cannon barrel|Inky paint)$/"
	bountyBoostedPattern = "/^(?:Dragon metal sheet|Dragon keel parts|Large dragon keel parts|Echo pearl|Broken dragon hook|Bottled storm|Dragon cannon barrel)$/"
)

// bountyInfo is a bounty task's creature, part, amount,
// rarity and XP (Bounty.PortTasks.js:78-96).
type bountyInfo struct {
	creature int
	part     int
	amount   int
	rarity   int
	xp       int
}

// attachPortBounty wires the bounty unit
// (Bounty.PortTasks.js:257-266).
func (s *shared) attachPortBounty() {
	s.api.OnCustomEvent("sea-combat:harvest", s.portBountyHarvested)
	s.api.OnCustomEvent("npc-drops:chance", s.portBountyDropChance)
	s.api.OnCustomEvent("npc-drops:context", s.portBountyDropContext)
	s.api.OnCustomEvent("port-tasks:bounty-accepted", s.portBountyAccepted)
	s.api.OnCustomEvent("port-tasks:cancelled", s.portBountyCancelled)
	s.api.OnPlayerLogin(s.portBountyLogin)
}

// bountyCreatureIDs returns the npc ids of creatures
// whose names are in names (Bounty.PortTasks.js:23, 25).
func (s *shared) bountyCreatureIDs(names map[string]bool) map[int]bool {
	ids := map[int]bool{}
	if s.tables != nil {
		for _, creature := range s.tables.SeaCombat.Creatures {
			if names[creature.Name] {
				ids[creature.NPC] = true
			}
		}
	}
	return ids
}

// bountyColumn resolves a table-197 column id by gameval
// name (Bounty.PortTasks.js:83-87).
func (s *shared) bountyColumn(name string) (int, bool) {
	if s.tables == nil || s.tables.defs == nil {
		return 0, false
	}
	if s.portTaskState.bountyColumns == nil {
		s.portTaskState.bountyColumns = map[string]int{}
	}
	if column, ok := s.portTaskState.bountyColumns[name]; ok {
		return column, column >= 0
	}
	column, found, err := s.tables.defs.GetDbColumn(bountyTaskTable, name)
	if err != nil || !found {
		s.portTaskState.bountyColumns[name] = -1
		return 0, false
	}
	s.portTaskState.bountyColumns[name] = column
	return column, true
}

// bountyOf reads a bounty task's cache row
// (Bounty.PortTasks.js:78-96).
func (s *shared) bountyOf(task *PortTaskRow) (bountyInfo, bool) {
	if task == nil || task.Type != "bounty" || s.tables == nil {
		return bountyInfo{}, false
	}
	row := s.tables.dbRow(task.Row)
	if row == nil {
		return bountyInfo{}, false
	}
	value := func(name string) int {
		column, ok := s.bountyColumn(name)
		if !ok {
			return -1
		}
		return row.Int(column, -1)
	}
	creature := value("bounty_target_alive")
	return bountyInfo{
		creature: creature,
		part:     value("bounty_object"),
		amount:   max(1, value("bounty_object_amount")),
		rarity:   max(1, value("bounty_object_rarity")),
		xp:       bountyXPByCreature[creature],
	}, true
}

// bountyRemaining is parts still to collect for a slot
// (Bounty.PortTasks.js:98-100).
func bountyRemaining(slot *portTaskSlot, bounty bountyInfo) int {
	if slot == nil {
		return 0
	}
	return max(0, bounty.amount-slot.Collected)
}

// portSendBountyCounters sends every slot's counter
// varbit (Bounty.PortTasks.js:102-108).
func (s *shared) portSendBountyCounters(p *game.Player) {
	for i, slot := range s.portSlots(p) {
		remaining := 0
		if slot != nil {
			if bounty, ok := s.bountyOf(s.portTaskByID(slot.ID)); ok {
				remaining = bountyRemaining(slot, bounty)
			}
		}
		sendVarbit(p, bountyCounterVarbits[i], remaining)
	}
}

// bountyPartsOf returns a creature's bounty parts across
// every bounty task (Bounty.PortTasks.js:116-128).
func (s *shared) bountyPartsOf(creatureID int) map[int]bool {
	s.ensurePortIndexes()
	if s.portTaskState.bountyPartsCache == nil {
		s.portTaskState.bountyPartsCache = map[int]map[int]bool{}
		if s.tables != nil {
			for i := range s.tables.PortTasks.Tasks {
				bounty, ok := s.bountyOf(&s.tables.PortTasks.Tasks[i])
				if !ok || bounty.part < 0 {
					continue
				}
				if s.portTaskState.bountyPartsCache[bounty.creature] == nil {
					s.portTaskState.bountyPartsCache[bounty.creature] = map[int]bool{}
				}
				s.portTaskState.bountyPartsCache[bounty.creature][bounty.part] = true
			}
		}
	}
	return s.portTaskState.bountyPartsCache[creatureID]
}

// bountyRewardInfo queries the sea-combat reward context
// (Bounty.PortTasks.js:30-34).
func (s *shared) bountyRewardInfo(p *game.Player, npc *game.NPC) *seaRewardContextEvent {
	request := &seaRewardContextEvent{Player: p, NPC: npc}
	s.emitEvent("sea-combat:reward-context", request)
	return request
}

// bountyUnfinished returns the first slot still collecting
// a creature's parts; tentacle bounties go first for the
// kraken pair (Bounty.PortTasks.js:37-48).
func (s *shared) bountyUnfinished(p *game.Player, creatureID int) int {
	tentacleFirst := s.bountyCreatureIDs(bountyTentacleFirstNames)
	first := -1
	for i, slot := range s.portSlots(p) {
		if slot == nil {
			continue
		}
		bounty, ok := s.bountyOf(s.portTaskByID(slot.ID))
		if !ok || bounty.creature != creatureID || bountyRemaining(slot, bounty) <= 0 {
			continue
		}
		if first < 0 {
			first = i
		}
		if tentacleFirst[creatureID] && strings.HasSuffix(strings.ToLower(s.portItemName(bounty.part)), " tentacle") {
			return i
		}
	}
	return first
}

// bountyReplacementSlot finds a bounty whose parts were
// lost and can be re-collected (Bounty.PortTasks.js:
// 63-76).
func (s *shared) bountyReplacementSlot(p *game.Player, creatureID int) int {
	var owned *game.OwnedBoat
	if core := s.sailingCore(); core != nil {
		owned = core.ActiveBoat(p)
	}
	allocated := map[int]int{}
	for i, slot := range s.portSlots(p) {
		if slot == nil {
			continue
		}
		bounty, ok := s.bountyOf(s.portTaskByID(slot.ID))
		if !ok || bounty.creature != creatureID {
			continue
		}
		count := p.Inventory().GetAmount(bounty.part)
		if owned != nil {
			count += countIn(owned, bounty.part)
		}
		earlier := allocated[bounty.part]
		allocated[bounty.part] = earlier + bounty.amount
		if count-earlier < bounty.amount {
			return i
		}
	}
	return -1
}

// portBountyDropChance scales pre-rolls and boosts
// uniques for scaled creatures (Bounty.PortTasks.js:
// 50-55).
func (s *shared) portBountyDropChance(payload any) {
	event, ok := payload.(*npcDropsChanceEvent)
	if !ok || event == nil || event.Player == nil || event.Rules == nil {
		return
	}
	info := s.bountyRewardInfo(event.Player, event.NPC)
	if !info.Found || !s.bountyCreatureIDs(bountyScaledNames)[info.CreatureNPC] {
		return
	}
	*event.Rules = append(*event.Rules, npcdrops.ChanceRule{Pattern: bountyPreRollPattern, Multiplier: info.DamageShare})
	if s.bountyUnfinished(event.Player, info.CreatureNPC) >= 0 {
		*event.Rules = append(*event.Rules, npcdrops.ChanceRule{Pattern: bountyBoostedPattern, Multiplier: 2})
	}
}

// portBountyDropContext marks the kill context with the
// bounty creature's name (Bounty.PortTasks.js:57-61).
func (s *shared) portBountyDropContext(payload any) {
	event, ok := payload.(*npcDropsContextEvent)
	if !ok || event == nil || event.Player == nil || event.Context == nil {
		return
	}
	info := s.bountyRewardInfo(event.Player, event.NPC)
	if info.Found && s.bountyUnfinished(event.Player, info.CreatureNPC) >= 0 {
		event.Context.BountyTask = info.CreatureName
	}
}

// portBountyHarvested rolls a bounty part on a harvest
// (Bounty.PortTasks.js:134-160, 175-177).
func (s *shared) portBountyHarvested(payload any) {
	harvest, ok := payload.(*seaHarvestEvent)
	if !ok || harvest == nil || harvest.Player == nil {
		return
	}
	s.bountyOnHarvest(harvest)
}

// bountyOnHarvest is the harvest roll (Bounty.PortTasks.js:
// 134-160).
func (s *shared) bountyOnHarvest(harvest *seaHarvestEvent) {
	p := harvest.Player
	parts := s.bountyPartsOf(harvest.CreatureNPC)
	if harvest.Drops != nil && len(parts) > 0 {
		kept := (*harvest.Drops)[:0]
		for _, drop := range *harvest.Drops {
			if !parts[drop.ItemID] {
				kept = append(kept, drop)
			}
		}
		*harvest.Drops = kept
	}
	index := s.bountyUnfinished(p, harvest.CreatureNPC)
	if index < 0 {
		index = s.bountyReplacementSlot(p, harvest.CreatureNPC)
	}
	if index < 0 {
		return
	}
	held := s.portSlots(p)
	accepted := held[index]
	bounty, ok := s.bountyOf(s.portTaskByID(accepted.ID))
	if !ok {
		return
	}
	share := 1.0
	if s.bountyCreatureIDs(bountyScaledNames)[harvest.CreatureNPC] {
		if info := s.bountyRewardInfo(p, harvest.NPC); info.Found {
			share = info.DamageShare
		}
	}
	if mathRandFloat64() >= share/float64(bounty.rarity) {
		return
	}
	if harvest.Extra != nil {
		*harvest.Extra = append(*harvest.Extra, seaHarvestDrop{ItemID: bounty.part, Amount: 1})
	}
	acceptedID := accepted.ID
	committed := false
	commit := func() {
		if committed {
			return
		}
		current := s.portSlots(p)[index]
		if current == nil || current.ID != acceptedID {
			return
		}
		committed = true
		s.bountyCollect(p, index, bounty)
	}
	if harvest.Claims != nil {
		*harvest.Claims = append(*harvest.Claims, seaHarvestClaim{ItemID: bounty.part, Commit: commit})
	} else {
		commit()
	}
}

// bountyCollect counts a collected part: the counter, the
// messages and the jingle (Bounty.PortTasks.js:162-173).
func (s *shared) bountyCollect(p *game.Player, index int, bounty bountyInfo) {
	held := s.portSlots(p)
	if held[index] == nil {
		return
	}
	held[index].Collected = min(bounty.amount, held[index].Collected+1)
	s.portWriteSlots(p, held)
	sendVarbit(p, bountyCounterVarbits[index], bountyRemaining(held[index], bounty))
	name := s.portItemName(bounty.part)
	p.SendMessage(p.GetDisplayName() + " has harvested 1x " + name + ".")
	p.SendMessage("<col=ef1020>Untradeable drop: " + name + "</col>")
	playSound(p, bountyJingle, bountyJingleDelay)
}

// portBountyAccepted counts parts kept from a cancelled
// bounty towards a new one (Bounty.PortTasks.js:179-195).
func (s *shared) portBountyAccepted(payload any) {
	event, ok := payload.(*portTasksBountyAcceptedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if bounty, ok := s.bountyOf(event.Task); ok {
		held := s.portSlots(p)
		if event.Index >= 0 && event.Index < len(held) && held[event.Index] != nil {
			kept := p.Inventory().GetAmount(bounty.part)
			if core := s.sailingCore(); core != nil {
				if owned := core.ActiveBoat(p); owned != nil {
					kept += countIn(owned, bounty.part)
				}
			}
			counted := 0
			for other, slot := range held {
				if other == event.Index || slot == nil {
					continue
				}
				if otherBounty, ok := s.bountyOf(s.portTaskByID(slot.ID)); ok && otherBounty.part == bounty.part {
					counted += slot.Collected
				}
			}
			held[event.Index].Collected = min(bounty.amount, max(0, kept-counted))
			s.portWriteSlots(p, held)
		}
	}
	s.portSendBountyCounters(p)
}

// bountyHandIn takes a bounty's parts from the inventory,
// then the active boat's hold (Bounty.PortTasks.js:
// 197-208).
func (s *shared) bountyHandIn(p *game.Player, bounty bountyInfo) bool {
	var owned *game.OwnedBoat
	if core := s.sailingCore(); core != nil {
		owned = core.ActiveBoat(p)
	}
	inHold := 0
	if owned != nil {
		inHold = countIn(owned, bounty.part)
	}
	carried := p.Inventory().GetAmount(bounty.part)
	if carried+inHold < bounty.amount {
		return false
	}
	fromInventory := min(carried, bounty.amount)
	if fromInventory > 0 {
		p.Inventory().DeleteNumber(bounty.part, fromInventory)
	}
	if bounty.amount > fromInventory && owned != nil {
		s.takeCargo(owned, 0, bounty.part, bounty.amount-fromInventory)
	}
	return true
}

// bountyPayCoins pays coins to the inventory, or the bank
// when it has no room (Bounty.PortTasks.js:210-219).
func (s *shared) bountyPayCoins(p *game.Player, amount int) {
	inventory := p.Inventory()
	if inventory.GetAmount(portCoinsItemID) > 0 || inventory.GetFreeSlots() > 0 {
		inventory.Add(game.NewItem(portCoinsItemID, amount), true)
		return
	}
	p.Bank(game.BankGetTabForItem(p, portCoinsItemID)).Add(game.NewItem(portCoinsItemID, amount), true)
	p.SendMessage("The coins have been sent to your bank.")
}

func (s *shared) portBountyCancelled(payload any) {
	if p := portEventPlayer(payload); p != nil {
		s.portSendBountyCounters(p)
	}
}

func (s *shared) portBountyLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		s.portSendBountyCounters(event.Player)
	}
}

// portClaimBounties hands in completed bounties at a port
// master's Claim-rewards (Bounty.PortTasks.js:233-255).
// It reports whether any was handed in.
func (s *shared) portClaimBounties(p *game.Player) bool {
	handedIn := false
	for index, slot := range s.portSlots(p) {
		if slot == nil {
			continue
		}
		task := s.portTaskByID(slot.ID)
		bounty, ok := s.bountyOf(task)
		if !ok || bountyRemaining(slot, bounty) > 0 || !s.bountyHandIn(p, bounty) {
			continue
		}
		now := s.portSlots(p)
		now[index] = nil
		s.portSetSlots(p, now)
		sendVarbit(p, bountyCounterVarbits[index], 0)
		grantSailingXP(p, float64(bounty.xp))
		if bounty.xp > 0 {
			s.bountyPayCoins(p, bounty.xp)
		}
		if mathRandFloat64() < portSharkPaintChance {
			s.portGive(p, portSharkPaint)
		}
		s.portCountCompletion(p)
		s.portTaskCompleted215(p, task)
		s.portReplaceOnBoard(p, task)
		p.SendMessage("You have finished the " + portBlue(task.Name) + " port task.")
		handedIn = true
	}
	return handedIn
}
