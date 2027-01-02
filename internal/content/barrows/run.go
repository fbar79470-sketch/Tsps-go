package barrows

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// run is one Barrows run, persisted as a structured
// map[string]any attribute (grandexchange precedent).
type run struct {
	tunnel, points, kills, chests, puzzleDoor, exitRoom, prayerTicks int
	killed                                                           []int
	openDoors                                                        []int
	chestOpen, looted, puzzleSolved                                  bool
	brotherDamage, meleeBrotherAttacked, hadPrayer                   bool
}

func (s *state) randomiseLayout(r *run) {
	connected := map[int]bool{0: true}
	var open []int
	var outer, inner [][3]int
	for _, link := range doorLinks {
		if link[1] == 4 || link[2] == 4 {
			inner = append(inner, link)
		} else {
			outer = append(outer, link)
		}
	}
	for len(connected) < 8 {
		var candidates [][3]int
		for _, link := range outer {
			if connected[link[1]] != connected[link[2]] {
				candidates = append(candidates, link)
			}
		}
		link := candidates[s.randInt(0, len(candidates)-1)]
		open = append(open, link[0])
		connected[link[1]], connected[link[2]] = true, true
	}
	r.puzzleDoor = inner[s.randInt(0, len(inner)-1)][0]
	r.openDoors = append(open, r.puzzleDoor)
	r.exitRoom = corners[s.randInt(0, len(corners)-1)]
	r.puzzleSolved = false
}

func (s *state) freshRun(chests int) *run {
	r := &run{tunnel: s.randInt(0, 5), chests: chests, prayerTicks: prayerDrainTicks}
	s.randomiseLayout(r)
	return r
}

func (r *run) encode() map[string]any {
	ints := func(v []int) []any {
		out := make([]any, len(v))
		for i, n := range v {
			out[i] = n
		}
		return out
	}
	return map[string]any{
		"tunnel": r.tunnel, "killed": ints(r.killed), "points": r.points,
		"kills": r.kills, "chests": r.chests, "chestOpen": r.chestOpen,
		"looted": r.looted, "prayerTicks": r.prayerTicks,
		"openDoors": ints(r.openDoors), "puzzleDoor": r.puzzleDoor,
		"exitRoom": r.exitRoom, "puzzleSolved": r.puzzleSolved,
		"brotherDamage": r.brotherDamage, "meleeBrotherAttacked": r.meleeBrotherAttacked,
		"hadPrayer": r.hadPrayer,
	}
}

func attrInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func decodeRun(v any) *run {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	r := &run{prayerTicks: prayerDrainTicks}
	get := func(key string, dst *int) {
		if n, ok := attrInt(m[key]); ok {
			*dst = n
		}
	}
	get("tunnel", &r.tunnel)
	get("points", &r.points)
	get("kills", &r.kills)
	get("chests", &r.chests)
	get("prayerTicks", &r.prayerTicks)
	get("puzzleDoor", &r.puzzleDoor)
	get("exitRoom", &r.exitRoom)
	ints := func(key string) []int {
		var out []int
		switch list := m[key].(type) {
		case []any:
			for _, e := range list {
				if n, ok := attrInt(e); ok {
					out = append(out, n)
				}
			}
		case []int:
			out = append(out, list...)
		}
		return out
	}
	r.killed, r.openDoors = ints("killed"), ints("openDoors")
	r.chestOpen, _ = m["chestOpen"].(bool)
	r.looted, _ = m["looted"].(bool)
	r.puzzleSolved, _ = m["puzzleSolved"].(bool)
	r.brotherDamage, _ = m["brotherDamage"].(bool)
	r.meleeBrotherAttacked, _ = m["meleeBrotherAttacked"].(bool)
	r.hadPrayer, _ = m["hadPrayer"].(bool)
	if r.tunnel < 0 || r.tunnel > 5 || len(r.openDoors) == 0 {
		return nil
	}
	return r
}

func (s *state) saveRun(p *game.Player, r *run) { p.SetAttribute(attribute, r.encode()) }

func (s *state) getRun(p *game.Player) *run {
	if r := decodeRun(p.GetAttribute(attribute)); r != nil {
		return r
	}
	r := s.freshRun(0)
	s.saveRun(p, r)
	return r
}

func (r *run) killedBrother(i int) bool {
	for _, k := range r.killed {
		if k == i {
			return true
		}
	}
	return false
}

func (r *run) doorOpen(varbit int) bool {
	for _, d := range r.openDoors {
		if d == varbit {
			return true
		}
	}
	return false
}

func (s *state) updateOverlay(p *game.Player, r *run) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	for i, b := range brothers {
		v := 0
		if r.killedBrother(i) {
			v = 1
		}
		snd.SendVarbit(b.killedVarbit, v)
	}
	snd.SendVarbit(potentialVarbit, r.points)
	snd.SendVarbit(killCountVarbit, r.kills)
}

func (s *state) showOverlay(p *game.Player) {
	if r := decodeRun(p.GetAttribute(attribute)); r != nil && r.looted {
		return
	}
	if snd := senderOf(p); snd != nil {
		snd.SendSubInterface(overlayHUDUID, overlayID, 1)
	}
	s.updateOverlay(p, s.getRun(p))
}

func (s *state) syncMinimap(p *game.Player, phase string) {
	st := s.session(p)
	inside := phase == "crypt" || phase == "tunnels"
	studied := false
	if n, ok := attrInt(p.GetAttribute(mapUsedAttribute)); ok && n == 1 {
		studied = true
	}
	snd := senderOf(p)
	if inside && !studied {
		if st.minimapHidden {
			return
		}
		st.minimapHidden = true
		if snd != nil {
			snd.SendVarbit(minimapVarbit, minimapHiddenValue)
		}
		return
	}
	if !st.minimapHidden {
		return
	}
	st.minimapHidden = false
	if snd != nil {
		snd.SendVarbit(minimapVarbit, minimapShown)
	}
}

func (s *state) syncTunnels(p *game.Player, r *run) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	for _, link := range doorLinks {
		v := 1
		if r.doorOpen(link[0]) {
			v = 0
		}
		snd.SendVarbit(link[0], v)
	}
	chest := 0
	if r.chestOpen {
		chest = 1
	}
	snd.SendVarbit(chestOpenVarbit, chest)
	snd.SendVarbit(ladderVarbit, 1)
	if s.tunnelMap != nil {
		for _, ladder := range s.tunnelMap.Ladders {
			if roomAt(game.Location{X: ladder.X, Y: ladder.Y}) == r.exitRoom {
				snd.SendObject(ladder.ID, ladder.X, ladder.Y, ladder.Z, ladder.Type, ladder.Face)
			} else {
				snd.SendObjectRemoval(ladder.X, ladder.Y, ladder.Z, ladder.Type, ladder.Face)
			}
		}
	}
}

func (s *state) dig(p *game.Player) bool {
	loc := p.Location()
	if !inBarrows(loc) {
		return false
	}
	st := s.session(p)
	if st.dig != nil || p.ForceMovement() != nil {
		return true
	}
	p.PerformAnimation(digAnimation, 0)
	var found *brother
	for i := range brothers {
		if brothers[i].mound.Inside(loc) {
			found = &brothers[i]
			break
		}
	}
	if found == nil {
		p.SendMessage("You dig into the ground, but find nothing.")
		return true
	}
	if r := decodeRun(p.GetAttribute(attribute)); r != nil && r.looted {
		fresh := s.freshRun(r.chests)
		s.saveRun(p, fresh)
		s.updateOverlay(p, fresh)
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(chestOpenVarbit, 0)
		}
	}
	st.dig = &digState{from: loc, to: found.crypt, ticks: 2}
	return true
}

func (s *state) enterTunnel(p *game.Player, r *run, b brother) {
	if p.Location().Z != 3 || p.Location().Distance(b.crypt) > 10 || s.tunnelMap == nil {
		return
	}
	// The run may have been replaced since the dialogue opened.
	if current := decodeRun(p.GetAttribute(attribute)); current == nil || current.tunnel != r.tunnel || current.looted != r.looted {
		return
	}
	s.cleanupNpcs(p, true)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	for _, ladder := range s.tunnelMap.Ladders {
		if roomAt(game.Location{X: ladder.X, Y: ladder.Y}) == r.exitRoom {
			game.MovePlayerTo(p, game.Location{X: ladder.X, Y: ladder.Y - 1})
			s.syncTunnels(p, r)
			return
		}
	}
}

func (s *state) searchCrypt(p *game.Player, index int) {
	r := s.getRun(p)
	st := s.session(p)
	b := brothers[index]
	switch {
	case index == r.tunnel:
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewStatementDialogue(0, "You've found a hidden tunnel, do you want to enter?"))
		chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			if s.api != nil {
				s.api.SendMultiChatboxPrompt(p, "Select an option",
					"Yeah I'm fearless!", func() { s.enterTunnel(p, r, b) },
					"No way, that looks scary!", func() {
						if snd := senderOf(p); snd != nil {
							snd.SendInterfaceRemoval()
						}
					})
			}
		})))
		p.GetDialogueManager().StartDialogues(chain)
	case st.brother != nil || r.killedBrother(index):
		p.SendMessage("The sarcophagus appears to be empty.")
	default:
		spam(p, "You don't find anything.")
		s.spawnNpc(p, b.npcID, b.spawn, true, false)
	}
}

func (s *state) doorAt(loc game.Location, objectID int) *TunnelObject {
	if s.tunnelMap == nil {
		return nil
	}
	for i := range s.tunnelMap.Doors {
		d := &s.tunnelMap.Doors[i]
		if d.X == loc.X && d.Y == loc.Y && d.Z == loc.Z && (d.ID == objectID || doorObjectIDs[objectID]) {
			return d
		}
	}
	return nil
}

func doorSides(d TunnelObject) [2]game.Location {
	switch d.Face {
	case 0:
		return [2]game.Location{{X: d.X - 1, Y: d.Y}, {X: d.X, Y: d.Y}}
	case 2:
		return [2]game.Location{{X: d.X, Y: d.Y}, {X: d.X + 1, Y: d.Y}}
	case 1:
		return [2]game.Location{{X: d.X, Y: d.Y}, {X: d.X, Y: d.Y + 1}}
	default:
		return [2]game.Location{{X: d.X, Y: d.Y - 1}, {X: d.X, Y: d.Y}}
	}
}

func (s *state) routeDoor(e *plugins.ObjectRouteEvent) {
	if e.Player == nil || !inTunnels(e.Player.Location()) {
		return
	}
	door := s.doorAt(e.Object.Location(), e.Object.ID())
	if door == nil {
		return
	}
	sides := doorSides(*door)
	from := e.Player.Location()
	nearest := sides[0]
	if from.Distance(sides[1]) < from.Distance(sides[0]) {
		nearest = sides[1]
	}
	e.Destination = &nearest
}

func (s *state) consumeLockpick(p *game.Player) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for slot, item := range inv.Items() {
		if item.ID() != lockpickID && item.ID() != lockpickFullID {
			continue
		}
		charges := 50
		if item.ID() != lockpickFullID {
			if raw, ok := item.GetMetaValue(lockpickMeta); ok {
				if _, err := fmt.Sscanf(string(raw), "%d", &charges); err != nil {
					return false
				}
			}
		}
		if charges < 1 || charges > 50 {
			return false
		}
		if charges == 1 {
			inv.DeleteAtSlot(slot, 1, true)
			p.SendMessage("Your strange old lockpick crumbles to dust.")
		} else {
			item.SetID(lockpickID)
			item.SetMetaValue(lockpickMeta, []byte(fmt.Sprint(charges-1)))
			inv.SetItem(slot, item)
			inv.RefreshItems()
		}
		return true
	}
	return false
}

func (s *state) inspectLockpick(p *game.Player, itemID, slot int) bool {
	charges := 50
	if itemID != lockpickFullID && p.Inventory() != nil {
		item := p.Inventory().ItemAt(slot)
		if raw, ok := item.GetMetaValue(lockpickMeta); ok {
			fmt.Sscanf(string(raw), "%d", &charges)
		}
	}
	p.SendMessage(fmt.Sprintf("Your strange old lockpick has %d charges remaining.", charges))
	return true
}

func (s *state) crossDoor(p *game.Player, door TunnelObject) {
	st := s.session(p)
	if st.crossing != nil || p.ForceMovement() != nil || s.tunnelMap == nil {
		return
	}
	sides := doorSides(door)
	index := -1
	for i, side := range sides {
		if side.Equals(p.Location()) {
			index = i
		}
	}
	if index == -1 {
		return
	}
	to := sides[1-index]
	var leaves []TunnelObject
	for _, entry := range s.tunnelMap.Doors {
		if entry.Varbit == door.Varbit && abs(entry.X-door.X)+abs(entry.Y-door.Y) <= 1 {
			leaves = append(leaves, entry)
		}
	}
	if snd := senderOf(p); snd != nil {
		for _, leaf := range leaves {
			snd.SendObjectRemoval(leaf.X, leaf.Y, leaf.Z, leaf.Type, leaf.Face)
		}
	}
	st.crossing = &crossingState{leaves: leaves, to: to, ticks: 3}
	queue := p.MovementQueue()
	queue.SetIgnoreClipping(true)
	queue.Reset(true)
	queue.AddSteps(to)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *state) useDoor(p *game.Player, door TunnelObject) {
	st := s.session(p)
	if st.crossing != nil || p.ForceMovement() != nil {
		return
	}
	r := s.getRun(p)
	sides := doorSides(door)
	if !sides[0].Equals(p.Location()) && !sides[1].Equals(p.Location()) {
		return
	}
	centre := false
	for _, link := range doorLinks {
		if link[0] == door.Varbit && (link[1] == 4 || link[2] == 4) {
			centre = true
		}
	}
	if !r.doorOpen(door.Varbit) {
		if !s.consumeLockpick(p) {
			p.SendMessage("This door is locked.")
			return
		}
	} else if centre && !r.puzzleSolved && roomAt(p.Location()) != 4 && !r.looted {
		if !s.consumeLockpick(p) {
			s.showPuzzle(p, door)
			return
		}
	}
	s.crossDoor(p, door)
}

func (s *state) spawnEncounter(p *game.Player, room int) {
	if room < 0 {
		return
	}
	st := s.session(p)
	r := s.getRun(p)
	inRoom := 0
	for npc := range st.npcs {
		if roomAt(npc.Location()) == room {
			inRoom++
		}
	}
	if inRoom >= 11 {
		return
	}
	var remaining []int
	for i := range brothers {
		if !r.killedBrother(i) {
			remaining = append(remaining, i)
		}
	}
	roll := s.randInt(0, 127)
	brotherIndex := -1
	if st.brother == nil && len(remaining) > 0 && (r.looted || roll < 12) {
		brotherIndex = remaining[s.randInt(0, len(remaining)-1)]
	}
	if r.looted && brotherIndex == -1 {
		return
	}
	id := 1679 // crypt rat
	switch {
	case brotherIndex != -1:
		id = brothers[brotherIndex].npcID
	case roll < 64:
		id = 1685 // skeleton
	case roll < 96:
		id = 1678 // bloodworm
	}
	arrival := p.Location()
	area := p.PrivateArea()
	for _, d := range s.shuffled([]int{0, 1, 2, 3}) {
		delta := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}[d]
		loc := game.Location{X: arrival.X + delta[0], Y: arrival.Y + delta[1], Z: arrival.Z}
		if s.blocked != nil && s.blocked(loc, area) {
			continue
		}
		if s.canMove != nil && !s.canMove(loc, arrival, area) {
			continue
		}
		s.spawnNpc(p, id, loc, brotherIndex != -1, false)
		return
	}
}

func (s *state) showPuzzle(p *game.Player, door TunnelObject) {
	puzzle := s.randInt(0, len(puzzles)-1)
	options := s.shuffled([]int{0, 1, 2})
	s.session(p).puzzle = &puzzleState{
		puzzle: puzzle, options: [3]int{options[0], options[1], options[2]},
		door: door, doorVarbit: door.Varbit, from: p.Location(),
	}
	p.SetAttribute(closeIfaceAttr, puzzleID)
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendSubInterface(gameframeOverlay, puzzleID, 0)
	def := puzzles[puzzle]
	for slot := 0; slot < 3; slot++ {
		snd.SendPacket(protocol.EncodeWidgetSetModel((puzzleID<<16)|puzzleSeq[slot], def.sequence[slot]))
		snd.SendPacket(protocol.EncodeWidgetSetModel((puzzleID<<16)|puzzleOpts[slot], def.options[options[slot]]))
		snd.SendInterfaceFlagsRange((puzzleID<<16)|puzzleButtons[slot], 0, 1, 1<<1)
	}
}

func (s *state) answerPuzzle(e *plugins.InterfaceActionClickEvent) {
	slot := -1
	for i, button := range puzzleButtons {
		if e.ButtonID&0xffff == button {
			slot = i
		}
	}
	if e.ButtonID>>16 != puzzleID || slot < 0 {
		return
	}
	e.Handled = true
	p := e.Player
	st := s.session(p)
	pending := st.puzzle
	st.puzzle = nil
	if snd := senderOf(p); snd != nil {
		snd.CloseInterface(puzzleID)
	}
	if pending == nil || !inTunnels(p.Location()) || !pending.from.Equals(p.Location()) {
		return
	}
	r := s.getRun(p)
	if pending.options[slot] != 0 {
		s.randomiseLayout(r)
		s.saveRun(p, r)
		s.syncTunnels(p, r)
		p.SendMessage("Wrong! The passages shift around you.")
		return
	}
	r.puzzleSolved = true
	s.saveRun(p, r)
	s.crossDoor(p, pending.door)
}

// rollRewards is the exact upstream reward table.
func (s *state) rollRewards(r *run, runeBonus bool) []game.Item {
	potential := min(1000, r.points) + len(r.killed)*2
	if potential == 0 {
		return nil
	}
	var equipment []int
	for _, index := range r.killed {
		equipment = append(equipment, rewardEquipment[index*4:index*4+4]...)
	}
	rewards := map[int]int{}
	var order []int
	runeIDs := map[int]bool{558: true, 562: true, 560: true, 565: true}
	add := func(id, amount int) {
		if runeBonus && runeIDs[id] {
			amount = amount * 3 / 2
		}
		if _, ok := rewards[id]; !ok {
			order = append(order, id)
		}
		rewards[id] += amount
	}
	for i := 0; i <= len(r.killed); i++ {
		if len(equipment) > 0 && s.randInt(1, 450-58*len(r.killed)) == 1 {
			index := s.randInt(0, len(equipment)-1)
			add(equipment[index], 1)
			equipment = append(equipment[:index], equipment[index+1:]...)
		} else {
			roll := s.randInt(0, potential-1)
			switch {
			case roll < 380:
				add(995, max(2, roll*2+s.randInt(0, 16)))
			case roll < 505:
				add(558, roll*2/3)
			case roll < 630:
				add(562, roll*2/9)
			case roll < 755:
				add(560, roll/9)
			case roll < 880:
				add(565, roll/20)
			case roll < 1005:
				add(4740, roll/25)
			case roll < 1008:
				add(987, 1)
			case roll < 1011:
				add(985, 1)
			default:
				add(1149, 1)
			}
		}
		if rewards[12073] == 0 && s.randInt(1, 200) == 1 {
			add(12073, 1)
		}
	}
	out := make([]game.Item, 0, len(order))
	for _, id := range order {
		out = append(out, game.NewItem(id, rewards[id]))
	}
	return out
}

type diaryRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func forceAdd(p *game.Player, item game.Item) {
	inv := p.Inventory()
	if inv == nil {
		return
	}
	fit := inv.GetAddableAmount(item)
	if fit > 0 {
		inv.Add(game.NewItem(item.ID(), fit), true)
	}
	if fit < item.Amount() && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(item.ID(), item.Amount()-fit), p.Location(), p)
	}
}

func (s *state) showRewards(p *game.Player, rewards []game.Item) {
	p.SetAttribute(closeIfaceAttr, rewardsID)
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendClientScript(scriptMainModal, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	snd.SendSubInterface(mainModalUID, rewardsID, 0)
	snd.SendInterfaceFlagsRange(rewardsItemsUID, 0, rewardsItemSlots, op10)
	slots := make([]protocol.ItemSlot, len(rewards))
	for i, item := range rewards {
		slots[i] = protocol.ItemSlot{Slot: i, ItemID: item.ID(), Quantity: item.Amount()}
	}
	snd.SendInventory(rewardsInventory, 8, slots)
	snd.SendClientScript(1065, game.ClientScriptInt(rewardsItemsUID))
}

func (s *state) searchChest(p *game.Player, clickType int) {
	r := s.getRun(p)
	st := s.session(p)
	snd := senderOf(p)
	if r.looted {
		p.SendMessage("The chest is empty.")
		return
	}
	if clickType == 2 {
		if r.chestOpen && snd != nil {
			snd.SendSoundEffect(chestCloseSound, 1, 0, 0)
		}
		r.chestOpen = false
		s.saveRun(p, r)
		if snd != nil {
			snd.SendVarbit(chestOpenVarbit, 0)
		}
		return
	}
	if !r.chestOpen {
		r.chestOpen = true
		s.saveRun(p, r)
		if snd != nil {
			snd.SendSoundEffect(chestOpenSound, 1, 0, 0)
			snd.SendVarbit(chestOpenVarbit, 1)
		}
		if !r.killedBrother(r.tunnel) && st.brother == nil {
			s.spawnNpc(p, brothers[r.tunnel].npcID, game.Location{X: 3550, Y: 9694}, true, true)
		}
		return
	}
	diary := &diaryRequest{Player: p, Diary: "morytania", Tier: "hard"}
	s.emit("diary:is-complete", diary)
	rewards := s.rollRewards(r, diary.Complete)
	r.chests++
	r.looted = true
	noteChest238(p, r)
	for _, item := range rewards {
		forceAdd(p, item)
		s.emit("collection-log:obtain", map[string]any{
			"player": p, "itemId": item.ID(), "amount": item.Amount()})
	}
	s.randomiseLayout(r)
	s.saveRun(p, r)
	s.syncTunnels(p, r)
	s.emit("barrows:chest-looted", map[string]any{"player": p})
	if diary.Complete {
		spam(p, "You receive more runes for completing the hard tier of the Morytania achievement diary.")
	}
	p.SendMessage(fmt.Sprintf("Your Barrows chest count is: <col=ff0000>%d</col>.", r.chests))
	s.combatAchievementsAtChest(p, r)
	if snd != nil {
		snd.SendJingle(lootJingle, 0)
	}
	s.showRewards(p, rewards)
	if snd != nil {
		snd.SendCameraShake(0, 5, 0, 0)
		snd.CloseInterface(overlayID)
	}
}

func (s *state) combatAchievementsAtChest(p *game.Player, r *run) {
	complete := func(task string) {
		s.emit("combat-achievements:complete", map[string]any{"player": p, "task": task})
	}
	s.emit("combat-achievements:kill", map[string]any{
		"player": p, "monster": "Barrows", "count": r.chests})
	killedAll := len(r.killed) == len(brothers)
	if killedAll && !r.brotherDamage {
		complete("Pray for Success")
	}
	if killedAll && !r.hadPrayer {
		complete("Faithless Crypt Run")
	}
	meleeAll := true
	for _, i := range []int{1, 2, 4, 5} {
		if !r.killedBrother(i) {
			meleeAll = false
		}
	}
	if meleeAll && !r.meleeBrotherAttacked {
		complete("Can't Touch Me")
	}
}

func (s *state) trackBrotherHit(e *plugins.CombatHitResolvedEvent) {
	if e.Attacker == nil || e.Target == nil {
		return
	}
	target := e.Target.AsPlayer()
	npc := e.Attacker.AsNPC()
	if target == nil || npc == nil {
		return
	}
	index := -1
	for i, b := range brothers {
		if b.npcID == npc.ContentID() {
			index = i
		}
	}
	hit, _ := e.Hit.(*game.PendingHit)
	if index == -1 || hit == nil {
		return
	}
	r := decodeRun(target.GetAttribute(attribute))
	if r == nil || r.looted {
		return
	}
	changed := false
	if hit.TotalDamage() > 0 && !r.brotherDamage {
		r.brotherDamage, changed = true, true
	}
	if (index == 1 || index == 2 || index == 4 || index == 5) &&
		hit.CombatType() == game.CombatTypeMelee && !r.meleeBrotherAttacked {
		r.meleeBrotherAttacked, changed = true, true
	}
	if changed {
		s.saveRun(target, r)
	}
}

func (s *state) handleObject(e *plugins.ObjectInteractionEvent) {
	p := e.Player
	if p == nil || !inBarrows(p.Location()) {
		return
	}
	id := e.Object.ID()
	loc := e.Object.Location()
	if p.Location().Z == 3 && e.ClickType == 1 {
		for i, b := range brothers {
			if b.stairs == id {
				e.Handled = true
				s.cleanupNpcs(p, true)
				game.MovePlayerTo(p, b.surface)
				return
			}
			if b.coffin == id {
				e.Handled = true
				s.searchCrypt(p, i)
				return
			}
		}
	}
	if !inTunnels(p.Location()) || s.tunnelMap == nil {
		return
	}
	for _, ladder := range s.tunnelMap.Ladders {
		if ladder.X == loc.X && ladder.Y == loc.Y && (ladder.ID == id || id == ladderObjectID) {
			e.Handled = true
			r := s.getRun(p)
			if roomAt(loc) != r.exitRoom {
				return
			}
			s.cleanupNpcs(p, true)
			game.MovePlayerTo(p, brothers[r.tunnel].crypt)
			if r.looted {
				s.saveRun(p, s.freshRun(r.chests))
			}
			return
		}
	}
	if chest := s.tunnelMap.Chest; chest != nil && loc.X == chest.X && loc.Y == chest.Y &&
		(id == chest.ID || id == 20723 || id == 20724) {
		e.Handled = true
		if e.ClickType == 1 || e.ClickType == 2 {
			s.searchChest(p, e.ClickType)
		}
		return
	}
	if door := s.doorAt(loc, id); door != nil {
		e.Handled = true
		if e.ClickType == 1 {
			s.useDoor(p, *door)
		}
	}
}

func (s *state) handleNpcDeath(e *plugins.NpcDeathEvent) {
	killer, npc := e.Killer, e.NPC
	if killer == nil || npc == nil {
		return
	}
	if owner := npc.Owner(); owner != nil && owner != killer {
		return
	}
	index := -1
	for i, b := range brothers {
		if b.npcID == npc.ContentID() {
			index = i
		}
	}
	if index == -1 && (!creatureIDs[npc.ContentID()] || !inTunnels(killer.Location())) {
		return
	}
	st := s.session(killer)
	if index != -1 && !st.npcs[npc] {
		return
	}
	delete(st.npcs, npc)
	if st.brother == npc {
		st.brother = nil
		if snd := senderOf(killer); snd != nil {
			snd.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
		}
	}
	r := s.getRun(killer)
	if r.looted || (index != -1 && r.killedBrother(index)) {
		return
	}
	if index != -1 {
		r.killed = append(r.killed, index)
	}
	r.points = min(1000, r.points+npc.Definition().CombatLevel())
	r.kills++
	s.saveRun(killer, r)
	s.updateOverlay(killer, r)
}

func (s *state) drainPrayer(p *game.Player, r *run) {
	r.prayerTicks--
	if r.prayerTicks > 0 {
		s.saveRun(p, r)
		return
	}
	r.prayerTicks = prayerDrainTicks
	s.saveRun(p, r)
	if eq := p.Equipment(); eq != nil && hiltIDs[eq.ItemAt(game.ShieldSlot).ID()] {
		return
	}
	// applyPrayerDrainModifiers has no Go seam: unmodified.
	drain := 8 + len(r.killed)
	p.SendMessage("<col=ff3045>Your prayers have been drained!</col>")
	if !r.looted && len(r.killed) > 0 {
		brotherIndex := r.killed[s.randInt(0, len(r.killed)-1)]
		models := prayerFaces[brotherIndex]
		model := models[0]
		if s.randInt(0, 3) == 0 {
			model = models[1]
		}
		if snd := senderOf(p); snd != nil {
			snd.SendClientScript(prayerFaceScript,
				game.ClientScriptInt((overlayID<<16)|(6+brotherIndex)),
				game.ClientScriptInt(model))
		}
	}
	skills := p.Skills()
	skills.SetCurrentLevelCombat(game.SkillPrayer, max(0, skills.CurrentLevel(game.SkillPrayer)-drain))
	skills.UpdateSkill(game.SkillPrayer)
}

func (s *state) processPlayer(p *game.Player) {
	_, hasSession := s.sessions[p]
	if !inBarrows(p.Location()) && !hasSession {
		return
	}
	if r := decodeRun(p.GetAttribute(attribute)); r != nil && !r.looted &&
		p.Skills().CurrentLevel(game.SkillPrayer) > 0 && !r.hadPrayer {
		r.hadPrayer = true
		s.saveRun(p, r)
	}
	st := s.session(p)
	if st.puzzle != nil && !st.puzzle.from.Equals(p.Location()) {
		st.puzzle = nil
		if snd := senderOf(p); snd != nil {
			snd.CloseInterface(puzzleID)
		}
	}
	if st.dig != nil {
		st.dig.ticks--
		if st.dig.ticks <= 0 {
			dig := st.dig
			st.dig = nil
			if p.Location().Equals(dig.from) && p.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
				s.cleanupNpcs(p, true)
				game.MovePlayerTo(p, dig.to)
				spam(p, "You've broken into a crypt!")
			}
		}
	}
	phase := phaseOf(p.Location())
	var r *run
	if phase != "outside" {
		r = s.getRun(p)
	} else {
		r = decodeRun(p.GetAttribute(attribute))
	}
	if phase != st.phase {
		if st.phase == "tunnels" && phase != "tunnels" {
			s.cleanupNpcs(p, true)
		}
		st.puzzle = nil
		if r != nil && (phase == "crypt" ||
			(phase == "tunnels" && st.phase != "crypt" && st.phase != "tunnels")) {
			r.prayerTicks = prayerDrainTicks + 1
			s.saveRun(p, r)
		}
		if r != nil && r.looted {
			if snd := senderOf(p); snd != nil {
				if phase == "tunnels" {
					snd.SendCameraShake(0, 5, 0, 0)
				} else if st.phase == "tunnels" {
					snd.SendCameraReset()
				}
			}
		}
		st.phase = phase
		s.syncMinimap(p, phase)
		if phase == "outside" {
			if snd := senderOf(p); snd != nil {
				snd.CloseInterface(overlayID)
			}
		} else {
			s.showOverlay(p)
			if phase == "tunnels" {
				s.syncTunnels(p, s.getRun(p))
			}
		}
	}
	if st.crossing != nil {
		st.crossing.ticks--
		if st.crossing.ticks <= 0 {
			crossing := st.crossing
			st.crossing = nil
			p.MovementQueue().SetIgnoreClipping(false)
			if phase == "tunnels" {
				if snd := senderOf(p); snd != nil {
					for _, leaf := range crossing.leaves {
						snd.SendObject(leaf.ID, leaf.X, leaf.Y, leaf.Z, leaf.Type, leaf.Face)
					}
				}
				if p.Location().Equals(crossing.to) {
					s.spawnEncounter(p, roomAt(crossing.to))
				}
			}
		}
	}
	if phase == "crypt" || phase == "tunnels" {
		if p.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
			s.drainPrayer(p, s.getRun(p))
		}
		cycle := int64(0)
		if s.api != nil && s.api.Core() != nil {
			cycle = s.api.Core().Cycle()
		}
		if phase == "tunnels" && s.getRun(p).looted && cycle%10 == 0 {
			p.GetCombat().HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(s.randInt(1, 4), game.HitMaskRed)})
		}
	}
	for npc := range st.npcs {
		if npc.CurrentHitpoints() <= 0 {
			continue
		}
		if phase == "outside" || phase == "surface" || npc.Location().Z != p.Location().Z ||
			npc.Location().Distance(p.Location()) >= 40 {
			s.removeNpc(p, npc)
		}
	}
}

func (s *state) cleanupPlayer(p *game.Player) {
	if st, ok := s.sessions[p]; ok {
		if st.crossing != nil {
			p.MovementQueue().SetIgnoreClipping(false)
		}
		s.cleanupNpcs(p, false)
		delete(s.sessions, p)
	}
	if r := decodeRun(p.GetAttribute(attribute)); r != nil && r.looted && !inTunnels(p.Location()) {
		s.saveRun(p, s.freshRun(r.chests))
	}
}

func (s *state) register(api *plugins.Api) {
	s.api = api
	api.PersistAttribute(attribute)
	registerScoreboard238(api)
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": func(e *plugins.PluginItemActionEvent) bool { return s.dig(e.Player) },
	}, nil)
	inspect := func(e *plugins.PluginItemActionEvent) bool {
		return s.inspectLockpick(e.Player, e.ItemID, e.Slot)
	}
	api.OnItemActionNamed("Strange old lockpick", map[string]plugins.ItemActionHandler{"Inspect": inspect}, nil)
	api.OnItemActionNamed("Strange old lockpick (full)", map[string]plugins.ItemActionHandler{"Inspect": inspect}, nil)
	api.OnObjectRoute(s.routeDoor)
	api.OnObjectInteraction(s.handleObject)
	api.OnInterfaceActionClick(s.answerPuzzle)
	api.OnInterfaceActionButton([]int{welcomePlayUID}, func(e *plugins.InterfaceActionClickEvent) bool {
		if inBarrows(e.Player.Location()) {
			s.showOverlay(e.Player)
		}
		return false
	})
	api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
		p := e.Player
		if p == nil {
			return
		}
		s.session(p).minimapHidden = false
		s.syncMinimap(p, phaseOf(p.Location()))
		if mobile, _ := p.GetAttribute(mobileClientAttr).(bool); mobile && inBarrows(p.Location()) {
			s.showOverlay(p)
		}
	})
	api.OnCustomEvent("barrows:minimap-reveal", func(payload any) {
		if m, ok := payload.(map[string]any); ok {
			if p, ok := m["player"].(*game.Player); ok && p != nil {
				s.syncMinimap(p, phaseOf(p.Location()))
			}
		}
	})
	api.OnNpcDeath(s.handleNpcDeath)
	api.OnCustomEvent("collection-log:category-count", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok || m["category"] != "Barrows Chests" {
			return
		}
		if p, ok := m["player"].(*game.Player); ok && p != nil {
			if r := decodeRun(p.GetAttribute(attribute)); r != nil {
				m["count"] = r.chests
			} else {
				m["count"] = 0
			}
		}
	})
	api.OnCustomEvent("combat-achievements:kill-count", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		counts, _ := m["counts"].(map[string]any)
		if p == nil || counts == nil {
			return
		}
		if r := decodeRun(p.GetAttribute(attribute)); r != nil && r.chests > 0 {
			counts["Barrows"] = r.chests
		}
	})
	api.OnCombatHitResolved(s.trackBrotherHit)
	api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
		if e.Player != nil {
			s.processPlayer(e.Player)
		}
	})
	api.OnPlayerDeath(func(e *plugins.PlayerDeathEvent) {
		if e.Player == nil {
			return
		}
		s.cleanupPlayer(e.Player)
		if r := decodeRun(e.Player.GetAttribute(attribute)); r != nil && r.looted {
			s.saveRun(e.Player, s.freshRun(r.chests))
		}
	})
	api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) {
		if e.Player != nil {
			s.cleanupPlayer(e.Player)
		}
	})
	api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
		if e.Player != nil {
			s.cleanupPlayer(e.Player)
		}
	})
	api.RegisterNpcCombatMethodProvider([]int{brothers[0].npcID}, func(npc *game.NPC) any {
		return &ahrimMethod{state: s}
	}, false)
}

// ahrimMethod wraps the magic method with Ahrim's spell
// rotation (Fire Wave x3, Confuse, Weaken, Curse).
type ahrimMethod struct {
	game.BaseCombatMethod
	state *state
}

func (m *ahrimMethod) Type() game.CombatType { return game.CombatTypeMagic }

func (m *ahrimMethod) Start(attacker, target *game.Mobile) {
	spells := []int{1189, 1189, 1189, 1153, 1157, 1161}
	attacker.GetCombat().SetCastSpell(
		game.GetCombatSpell(spells[m.state.randInt(0, len(spells)-1)]))
	game.MagicMethod.Start(attacker, target)
}

func (m *ahrimMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := game.MagicMethod.Hits(attacker, target)
	if spell := attacker.GetCombat().SelectedSpell(); spell != nil && spell.MaximumHit() <= 0 {
		for _, hit := range hits {
			hit.SetTotalDamage(0)
			for _, damage := range hit.Hits() {
				damage.SetDamage(0)
			}
		}
	}
	return hits
}

func (m *ahrimMethod) Finished(attacker, target *game.Mobile) {
	attacker.GetCombat().SetPreviousCast(attacker.GetCombat().SelectedSpell())
	attacker.GetCombat().SetCastSpell(nil)
}
