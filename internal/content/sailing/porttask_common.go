// Port tasks shared state (porttasks/Common.PortTasks.js):
// task slots, boards, unclaimed rewards, crew cargo and the
// carried crate, plus the varbit sends every port-task unit
// shares.
package sailing

import (
	"encoding/json"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// Persistent attribute keys (Common.PortTasks.js:8-20).
const (
	attrPortSlots       = "port-tasks:slots"
	attrPortBoards      = "port-tasks:boards"
	attrPortUnclaimed   = "port-tasks:unclaimed"
	attrPortCompleted   = "port-tasks:completed"
	attrPortCrewCargo   = "port-tasks:crew-cargo"
	attrPortCarriedSlot = "port-tasks:carried-slot"
	attrPortLastSlot    = "port-tasks:last-slot"
)

const (
	portMaxSlots  = 5 // MAX_SLOTS (Common.PortTasks.js:22)
	portBoardSize = 8 // BOARD_SIZE (Common.PortTasks.js:25)
)

// portSlotLevels are the Sailing levels unlocking task
// slots 1-5 (Common.PortTasks.js:23-24; not boostable).
var portSlotLevels = []int{1, 7, 28, 56, 84}

// Port-task varbits and varps (Common.PortTasks.js:27-38).
const (
	varbitPortSlot0ID          = 19574 // +3 a slot: id, taken, delivered
	varbitPortExtraSlots       = 19589
	varbitPortLastCargoTaken   = 19590
	varbitPortCompletedToday   = 19591
	varbitPortCarryingCargo    = 19134
	varpPortTasksCompleted     = 5207
	varpPortCrewCargo0         = 5174
	varbitPortCrewCargo0Amount = 19473
	varpPortCrewCargoHold      = 5179
	portCoinsItemID            = 995
	portDockRange              = 48
	scriptEnterAmountPrompt    = 108
)

// portTaskSlot is one held task slot
// (Common.PortTasks.js:81-84: { id, taken, delivered },
// plus the bounty unit's collected counter).
type portTaskSlot struct {
	ID        int `json:"id"`
	Taken     int `json:"taken"`
	Delivered int `json:"delivered"`
	Collected int `json:"collected,omitempty"`
}

// crewCargoEntry is one task slot's crew-carried crates
// (Common.PortTasks.js:15-18: { crate, amount, boatSlot };
// HoldInventory is the hold they are being delivered out of,
// read by sendCrewCargo at :125-133).
type crewCargoEntry struct {
	Crate         int  `json:"crate"`
	Amount        int  `json:"amount"`
	BoatSlot      *int `json:"boatSlot,omitempty"`
	HoldInventory *int `json:"holdInventory,omitempty"`
}

// portCompleted is the completed-tasks record
// (Ledger.PortTasks.js:174-180: { total, day, today }).
type portCompleted struct {
	Total int    `json:"total"`
	Day   string `json:"day"`
	Today int    `json:"today"`
}

// decodePortAttr reads a stored attribute into dst through a
// JSON round trip, so in-memory values and save-loaded
// values (float64 numbers, []any, map[string]any) decode
// the same way.
func decodePortAttr(raw any, dst any) bool {
	if raw == nil {
		return false
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, dst) == nil
}

// encodePortAttr converts a typed value to its stored
// (JSON-shaped) attribute form.
func encodePortAttr(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var out any
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// portAttrIntOf reads an integer attribute, or 0.
func portAttrIntOf(p *game.Player, key string) int {
	return portAttrIntOr(p, key, 0)
}

// portAttrIntOr reads an integer attribute, or fallback when
// absent or not a number.
func portAttrIntOr(p *game.Player, key string, fallback int) int {
	if p == nil {
		return fallback
	}
	switch value := p.GetAttribute(key).(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case json.Number:
		if n, err := value.Int64(); err == nil {
			return int(n)
		}
	}
	return fallback
}

// portAttrBoolOf reads a boolean attribute.
func portAttrBoolOf(p *game.Player, key string) bool {
	if p == nil {
		return false
	}
	value, _ := p.GetAttribute(key).(bool)
	return value
}

// ensurePortIndexes (re)builds the task/crate/board-loc
// indexes when the tables change (Common.PortTasks.js:
// 40-43).
func (s *shared) ensurePortIndexes() {
	state := s.portTaskState
	if state == nil || s.tables == nil || state.indexedTables == s.tables {
		return
	}
	state.indexedTables = s.tables
	state.taskByID = map[int]*PortTaskRow{}
	state.taskByRow = map[int]*PortTaskRow{}
	state.crates = map[int]bool{}
	for i := range s.tables.PortTasks.Tasks {
		task := &s.tables.PortTasks.Tasks[i]
		state.taskByID[task.ID] = task
		state.taskByRow[task.Row] = task
		if task.Crate != 0 {
			state.crates[task.Crate] = true
		}
	}
	state.boardLocs = map[int]bool{}
	for _, loc := range s.tables.PortTasks.BoardLocs {
		state.boardLocs[loc] = true
	}
	state.bountyColumns = nil
	state.bountyPartsCache = nil
}

// portTaskByID returns a task by id (Common.PortTasks.js:
// 51-53).
func (s *shared) portTaskByID(id int) *PortTaskRow {
	s.ensurePortIndexes()
	if s.portTaskState == nil {
		return nil
	}
	return s.portTaskState.taskByID[id]
}

// portTaskByRow returns a task by cache row
// (Common.PortTasks.js:55-57).
func (s *shared) portTaskByRow(row int) *PortTaskRow {
	s.ensurePortIndexes()
	if s.portTaskState == nil {
		return nil
	}
	return s.portTaskState.taskByRow[row]
}

// portIsCrate reports whether an item is a courier crate
// (Common.PortTasks.js:141-143).
func (s *shared) portIsCrate(itemID int) bool {
	s.ensurePortIndexes()
	return s.portTaskState != nil && s.portTaskState.crates[itemID]
}

// portIsBoardLoc reports whether an object is a notice
// board loc (Board.PortTasks.js:76).
func (s *shared) portIsBoardLoc(objectID int) bool {
	s.ensurePortIndexes()
	return s.portTaskState != nil && s.portTaskState.boardLocs[objectID]
}

// portDockAt returns the dock whose gangplank or landing is
// nearest (x, y) within range tiles, or nil
// (Common.PortTasks.js:60-74; the upstream lookup reads x/y
// only).
func (s *shared) portDockAt(x, y int) *PortRow {
	if !s.ready() {
		return nil
	}
	var best *PortRow
	bestDistance := portDockRange + 1
	for i := range s.tables.Ports {
		dock := &s.tables.Ports[i]
		for _, tile := range []*Loc3Row{dock.Gangplank, dock.Landing} {
			if tile == nil {
				continue
			}
			distance := max(abs(tile.X-x), abs(tile.Y-y))
			if distance < bestDistance {
				best = dock
				bestDistance = distance
			}
		}
	}
	return best
}

// portSlotLimit is how many task slots the player's base
// Sailing level unlocks (Common.PortTasks.js:76-79).
func portSlotLimit(p *game.Player) int {
	level := sailingMaxLevel(p)
	limit := 0
	for _, required := range portSlotLevels {
		if level >= required {
			limit++
		}
	}
	return limit
}

// portSlots returns the player's five task slots
// (Common.PortTasks.js:81-84).
func (s *shared) portSlots(p *game.Player) []*portTaskSlot {
	slots := make([]*portTaskSlot, portMaxSlots)
	if p == nil {
		return slots
	}
	var decoded []*portTaskSlot
	if decodePortAttr(p.GetAttribute(attrPortSlots), &decoded) {
		copy(slots, decoded)
	}
	return slots
}

// portWriteSlots stores the task slots without sending
// (the bounty unit writes the attribute directly,
// Bounty.PortTasks.js:166, 193).
func (s *shared) portWriteSlots(p *game.Player, slots []*portTaskSlot) {
	if p == nil {
		return
	}
	normalized := make([]*portTaskSlot, portMaxSlots)
	copy(normalized, slots)
	p.SetAttribute(attrPortSlots, encodePortAttr(normalized))
}

// portSetSlots stores the task slots, sends them and emits
// port-tasks:slots-changed (Common.PortTasks.js:86-90).
func (s *shared) portSetSlots(p *game.Player, slots []*portTaskSlot) {
	s.portWriteSlots(p, slots)
	s.portSendSlots(p)
	s.emitEvent("port-tasks:slots-changed", &portTasksSlotsChangedEvent{Player: p})
}

// portSendSlots sends every slot's varbits, the unlocked
// extra slots and the crew cargo (Common.PortTasks.js:
// 93-102).
func (s *shared) portSendSlots(p *game.Player) {
	for i, slot := range s.portSlots(p) {
		id, taken, delivered := 0, 0, 0
		if slot != nil {
			id, taken, delivered = slot.ID, slot.Taken, slot.Delivered
		}
		sendVarbit(p, varbitPortSlot0ID+3*i, id)
		sendVarbit(p, varbitPortSlot0ID+3*i+1, taken)
		sendVarbit(p, varbitPortSlot0ID+3*i+2, delivered)
	}
	sendVarbit(p, varbitPortExtraSlots, max(0, portSlotLimit(p)-1))
	s.portSendCrewCargo(p)
}

// portCrewCargo returns the crew's carried crates per task
// slot (Common.PortTasks.js:104-108).
func (s *shared) portCrewCargo(p *game.Player) []*crewCargoEntry {
	entries := make([]*crewCargoEntry, portMaxSlots)
	if p == nil {
		return entries
	}
	var decoded []*crewCargoEntry
	if decodePortAttr(p.GetAttribute(attrPortCrewCargo), &decoded) {
		copy(entries, decoded)
	}
	return entries
}

// portCrewAmount is how many crates the crew carry for a
// task slot (Common.PortTasks.js:110-112).
func (s *shared) portCrewAmount(p *game.Player, index int) int {
	entries := s.portCrewCargo(p)
	if index < 0 || index >= len(entries) || entries[index] == nil {
		return 0
	}
	return entries[index].Amount
}

// portSetCrewCargo sets one slot's crew cargo and sends it
// (Common.PortTasks.js:114-120). The crew slice writes
// entries through here.
func (s *shared) portSetCrewCargo(p *game.Player, index int, entry *crewCargoEntry) {
	if p == nil || index < 0 || index >= portMaxSlots {
		return
	}
	entries := s.portCrewCargo(p)
	entries[index] = entry
	p.SetAttribute(attrPortCrewCargo, encodePortAttr(entries))
	s.portSendCrewCargo(p)
}

// portSendCrewCargo sends the crew's crates: the crate and
// amount per task slot, and the hold a delivery is coming
// out of (Common.PortTasks.js:125-133).
func (s *shared) portSendCrewCargo(p *game.Player) {
	holdInventory := -1
	for i, entry := range s.portCrewCargo(p) {
		crate, amount := -1, 0
		if entry != nil {
			crate, amount = entry.Crate, entry.Amount
			if entry.HoldInventory != nil && holdInventory == -1 {
				holdInventory = *entry.HoldInventory
			}
		}
		sendVarp(p, varpPortCrewCargo0+i, crate)
		sendVarbit(p, varbitPortCrewCargo0Amount+i, amount)
	}
	sendVarp(p, varpPortCrewCargoHold, holdInventory)
}

// portHeldCrate returns the crate in the player's hands
// (weapon slot), if any (Common.PortTasks.js:136-139).
func (s *shared) portHeldCrate(p *game.Player) (int, bool) {
	if p == nil || p.Equipment() == nil {
		return 0, false
	}
	item := p.Equipment().ItemAt(game.WeaponSlot)
	if item.ID() > 0 && s.portIsCrate(item.ID()) {
		return item.ID(), true
	}
	return 0, false
}

// portHandsFree reports whether both hands are free to
// carry a crate (Common.PortTasks.js:146-150).
func portHandsFree(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	empty := func(slot int) bool {
		return !p.Equipment().ItemAt(slot).IsValid()
	}
	return empty(game.WeaponSlot) && empty(game.ShieldSlot)
}

// portRefreshEquipment refreshes the equipment after the
// weapon slot changes (Common.PortTasks.js:152-157: assign
// the weapon interface, refresh, flag appearance).
func portRefreshEquipment(p *game.Player) {
	if p == nil {
		return
	}
	game.AssignWeaponInterface(p)
	p.Equipment().RefreshItems()
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

// portCarryCrate puts a crate in the player's hands for a
// task slot (Common.PortTasks.js:160-168).
func (s *shared) portCarryCrate(p *game.Player, crate, slot int) {
	p.SetAttribute(attrPortCarriedSlot, slot)
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(crate, 1))
	portRefreshEquipment(p)
	sendVarbit(p, varbitPortLastCargoTaken, slot+1)
	sendVarbit(p, varbitPortCarryingCargo, 1)
	s.emitEvent("port-tasks:cargo-carried", &portTasksCargoCarriedEvent{Player: p, Crate: crate, Slot: slot})
}

// portPutDownCrate takes the crate out of the player's
// hands (Common.PortTasks.js:170-175).
func (s *shared) portPutDownCrate(p *game.Player) {
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(-1, 0))
	portRefreshEquipment(p)
	s.portClearCarrying(p)
}

// portClearCarrying clears hand-cargo bookkeeping
// (Common.PortTasks.js:177-183).
func (s *shared) portClearCarrying(p *game.Player) {
	p.SetAttribute(attrPortCarriedSlot, -1)
	sendVarbit(p, varbitPortLastCargoTaken, 0)
	sendVarbit(p, varbitPortCarryingCargo, 0)
	s.emitEvent("port-tasks:cargo-released", &portTasksCargoReleasedEvent{Player: p})
}

// portItemName is an item's display name, or "item"
// (Bounty.PortTasks.js:110-112).
func (s *shared) portItemName(itemID int) string {
	if s.tables != nil && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(itemID); def != nil && def.Name != "" {
			return def.Name
		}
	}
	return "item"
}

// portCrateName is a crate's lower-case name
// (Common.PortTasks.js:185-188).
func (s *shared) portCrateName(itemID int) string {
	if s.tables != nil && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(itemID); def != nil && def.Name != "" {
			return strings.ToLower(def.Name)
		}
	}
	return "crate"
}

// portBlue wraps text in the game's blue
// (Common.PortTasks.js:190-193).
func portBlue(text string) string {
	return "<col=0090bc>" + text + "</col>"
}

// The task flags port-tasks.json carries only on the two
// Pandemonium quest deliveries; tables.go's PortTaskRow
// does not transcribe them, so they are recorded here
// (port-tasks.json tasks 599-600).
func portTaskCancellable(task *PortTaskRow) bool {
	return task == nil || task.ID != 599
}

func portTaskNoReward(task *PortTaskRow) bool {
	return task != nil && (task.ID == 599 || task.ID == 600)
}

func portTaskQuestDelivery(task *PortTaskRow) bool {
	return task != nil && task.ID == 599
}

// portBoardsOf returns the player's per-board task rows
// (Board.PortTasks.js:42-51).
func (s *shared) portBoardsOf(p *game.Player) map[string][]int {
	boards := map[string][]int{}
	if p != nil {
		decodePortAttr(p.GetAttribute(attrPortBoards), &boards)
	}
	if boards == nil {
		boards = map[string][]int{}
	}
	return boards
}

// portWriteBoards stores the per-board task rows.
func (s *shared) portWriteBoards(p *game.Player, boards map[string][]int) {
	if p != nil {
		p.SetAttribute(attrPortBoards, encodePortAttr(boards))
	}
}

// portUnclaimedOf returns rewards kept back for a port
// master's Claim-rewards (Ledger.PortTasks.js:164-171).
func (s *shared) portUnclaimedOf(p *game.Player) []int {
	var unclaimed []int
	if p != nil {
		decodePortAttr(p.GetAttribute(attrPortUnclaimed), &unclaimed)
	}
	return unclaimed
}

// portWriteUnclaimed stores the unclaimed rewards.
func (s *shared) portWriteUnclaimed(p *game.Player, unclaimed []int) {
	if p != nil {
		p.SetAttribute(attrPortUnclaimed, encodePortAttr(unclaimed))
	}
}

// portCompletedOf returns the completion record and
// whether one is stored (Ledger.PortTasks.js:174-180).
func (s *shared) portCompletedOf(p *game.Player) (portCompleted, bool) {
	var completed portCompleted
	if p == nil || p.GetAttribute(attrPortCompleted) == nil {
		return completed, false
	}
	return completed, decodePortAttr(p.GetAttribute(attrPortCompleted), &completed)
}

// portPlayerBusy is Player.busy for the bag/log gates
// (Bags.PortTasks.js:16, Log.PortTasks.js:47): an open
// interface, dead, awaiting placement, teleporting, in a
// modal status, or under a force movement.
func portPlayerBusy(p *game.Player) bool {
	if p == nil {
		return true
	}
	if p.GetInterfaceId() >= 0 {
		return true
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return true
	}
	if p.NeedsPlacement {
		return true
	}
	if p.Teleporting() {
		return true
	}
	if p.Status() != game.PlayerStatusNone {
		return true
	}
	return p.ForceMovement() != nil
}

// portFormatThousands formats a number with en-GB comma
// grouping (Bags.PortTasks.js:41, 76).
func portFormatThousands(n int) string {
	digits := strconv.Itoa(n)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign = "-"
		digits = digits[1:]
	}
	var groups []string
	for len(digits) > 3 {
		groups = append([]string{digits[len(digits)-3:]}, groups...)
		digits = digits[:len(digits)-3]
	}
	groups = append([]string{digits}, groups...)
	return sign + strings.Join(groups, ",")
}

// portSendAmountPrompt sends the "Enter amount:" prompt
// frame (CargoHold.Sailing.js:373-376 promptAmount).
func portSendAmountPrompt(p *game.Player) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(protocol.EncodeRunClientScript(scriptEnterAmountPrompt, []protocol.ScriptArg{
			protocol.ScriptArgString("Enter amount:"),
		}))
	}
}

// portArmAmountPrompt arms an entered-amount action and
// sends the prompt (CargoHold.Sailing.js:373-376).
func portArmAmountPrompt(p *game.Player, action func(amount int)) {
	if p == nil {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: action})
	portSendAmountPrompt(p)
}

// portEventPlayer extracts the player from a custom-event
// payload: this slice's event structs, or a map carrying a
// "player" entry (the cross-slice tolerance).
func portEventPlayer(payload any) *game.Player {
	switch event := payload.(type) {
	case *portTasksSlotsChangedEvent:
		if event != nil {
			return event.Player
		}
	case *portTasksCargoCarriedEvent:
		if event != nil {
			return event.Player
		}
	case *portTasksCargoReleasedEvent:
		if event != nil {
			return event.Player
		}
	case *cargoChangedEvent:
		if event != nil {
			return event.Player
		}
	case cargoChangedEvent:
		return event.Player
	case map[string]any:
		player, _ := event["player"].(*game.Player)
		return player
	}
	return nil
}
