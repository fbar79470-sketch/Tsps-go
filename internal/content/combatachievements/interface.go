package combatachievements

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var (
	groupBoss     = 713
	groupRewards  = 714
	groupTasks    = 715
	groupBosses   = 716
	groupOverview = 717
)

const (
	screenOverview = 0
	screenTasks    = 1
	screenRewards  = 2
	screenBosses   = 3
	screenBoss     = 4
)

var screenGroup = map[int]int{
	screenOverview: groupOverview, screenTasks: groupTasks,
	screenRewards: groupRewards, screenBosses: groupBosses,
	screenBoss: groupBoss,
}

var burgerScreen = map[int]int{
	10: screenOverview, 12: screenTasks, 14: screenBosses, 16: screenRewards,
}

const (
	varbitFilterTier      = 12858
	varbitFilterType      = 12859
	varbitFilterMonster   = 12860
	varbitFilterCompleted = 12861
	varbitBossSelected    = 12862
	varbitLastOpened      = 17940
	varbitRewardTier      = 17941
	openLastDisabled      = 17939
	personalBestVarp      = 261
	mainModalUID          = (161 << 16) | 16
	scriptMainModalOpen   = 2524
	scriptWorldMapLocate  = 3331
	worldMapGroup         = 595
	bossCoordParam        = 1317
	bossNameParam         = 1313
	flagsOp1              = 1 << 1
	flagsPauseButton      = 1 << 0
)

var viewVarbits = []int{
	varbitFilterTier, varbitFilterType, varbitFilterMonster,
	varbitFilterCompleted, varbitBossSelected, varbitLastOpened,
	varbitRewardTier,
}

func (s *state) view(p *game.Player) map[string]int {
	out := map[string]int{}
	switch v := p.GetAttribute(viewAttribute).(type) {
	case map[string]int:
		for k, n := range v {
			out[k] = n
		}
	case map[string]any:
		for k, n := range v {
			out[k] = anyInt(n)
		}
	}
	return out
}

func (s *state) viewValue(p *game.Player, varbit int) int {
	return s.view(p)[strconv.Itoa(varbit)]
}

func (s *state) setView(p *game.Player, varbit, value int) {
	saved := s.view(p)
	saved[strconv.Itoa(varbit)] = value
	p.SetAttribute(viewAttribute, saved)
	if send := senderOf(p); send != nil {
		send.SendVarbit(varbit, value)
	}
}

func (s *state) restoreView(p *game.Player) {
	send := senderOf(p)
	if send == nil {
		return
	}
	for _, varbit := range viewVarbits {
		if value := s.viewValue(p, varbit); value != 0 {
			send.SendVarbit(varbit, value)
		}
	}
}

func (s *state) sendEvents(p *game.Player, screen int) {
	send := senderOf(p)
	if send == nil {
		return
	}
	d := s.load()
	events := func(group, child, from, to, flags int) {
		send.SendInterfaceFlagsRange((group<<16)|child, from, to, flags)
	}
	switch screen {
	case screenOverview:
		events(groupOverview, 17, 12, 16, flagsOp1)
		events(groupOverview, 8, 0, len(d.tiers)-1, flagsOp1)
	case screenTasks:
		events(groupTasks, 30, 1, 8, flagsOp1)
		events(groupTasks, 33, 1, 4, flagsOp1)
		events(groupTasks, 31, 1, 8, flagsOp1)
		events(groupTasks, 32, 1, len(d.monsters)+2, flagsOp1)
		events(groupTasks, 9, 0, len(d.tasks), flagsOp1)
		events(groupTasks, 25, 10, 16, flagsOp1)
	case screenRewards:
		events(groupRewards, 16, 10, 16, flagsOp1)
		events(groupRewards, 17, 0, len(d.tiers)-1, flagsOp1)
	case screenBosses:
		events(groupBosses, 23, 10, 16, flagsOp1)
		events(groupBosses, 15, 0, len(d.bossList), flagsPauseButton|flagsOp1)
	case screenBoss:
		events(groupBoss, 27, 10, 16, flagsOp1)
		events(groupBoss, 23, 0, 1, flagsOp1)
		events(groupBoss, 24, 0, 0, flagsOp1)
	}
}

func (s *state) currentScreen(p *game.Player) int {
	if send := senderOf(p); send != nil && send.GetVarbit(openLastDisabled) == 1 {
		return screenOverview
	}
	saved := s.viewValue(p, varbitLastOpened)
	if _, ok := screenGroup[saved]; ok {
		return saved
	}
	return screenOverview
}

// show displays a screen; from -1 = outside (account summary).
func (s *state) show(p *game.Player, screen, from int) {
	send := senderOf(p)
	if send == nil {
		return
	}
	s.setView(p, varbitLastOpened, screen)
	if from < 0 {
		s.emit("collection-log:close", map[string]any{"player": p})
		send.SendClientScript(scriptMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	} else if !(from == screenBosses && screen == screenBoss) {
		send.CloseInterface(screenGroup[from])
	}
	p.SetInterfaceId(screenGroup[screen])
	send.SendSubInterface(mainModalUID, screenGroup[screen], 0)
	s.sendEvents(p, screen)
}

func (s *state) selectedBoss(p *game.Player) *bossEntry {
	position := s.viewValue(p, varbitBossSelected)
	for i := range s.load().bossList {
		if s.load().bossList[i].position == position {
			return &s.load().bossList[i]
		}
	}
	return nil
}

func (s *state) personalBest(p *game.Player, m *monster) int {
	if m == nil {
		return -1
	}
	request := map[string]any{"player": p, "monster": m.name}
	s.emit("combat-achievements:personal-best", request)
	if best, ok := request["best"].(int); ok && best > 0 {
		return best
	}
	return -1
}

func (s *state) open(p *game.Player, screen int) {
	if screen == screenBoss {
		var m *monster
		if boss := s.selectedBoss(p); boss != nil {
			m = boss.monster
		}
		p.SendVarp(personalBestVarp, s.personalBest(p, m))
	}
	s.show(p, screen, -1)
}

func (s *state) openForCollectionLog(p *game.Player, category string) {
	for _, boss := range s.load().bossList {
		name := boss.name
		if mapped, ok := collectionLogNames[name]; ok {
			name = mapped
		}
		if name == category {
			s.setView(p, varbitBossSelected, boss.position)
			s.open(p, screenBoss)
			return
		}
	}
	s.open(p, s.currentScreen(p))
}

func (s *state) openBoss(p *game.Player, position, from int) {
	for _, boss := range s.load().bossList {
		if boss.position == position {
			s.setView(p, varbitBossSelected, position)
			p.SendVarp(personalBestVarp, s.personalBest(p, boss.monster))
			s.show(p, screenBoss, from)
			return
		}
	}
}

func (s *state) openTasks(p *game.Player, from, tierFilter, monsterFilter int) {
	for _, pair := range [][2]int{{varbitFilterMonster, monsterFilter}, {varbitFilterTier, tierFilter}} {
		current := s.viewValue(p, pair[0])
		if current == pair[1] {
			continue
		}
		if current != 0 && pair[1] != 0 {
			s.setView(p, pair[0], 0)
		}
		s.setView(p, pair[0], pair[1])
	}
	s.show(p, screenTasks, from)
}

func (s *state) bossStructParams(position int) (name string, coord int, ok bool) {
	d := s.load()
	structID, found := d.bossStructs[position]
	if !found {
		return "", 0, false
	}
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return "", 0, false
	}
	params, err := defs.GetStructParams(structID)
	if err != nil {
		return "", 0, false
	}
	return paramString(params, bossNameParam), paramInt(params, bossCoordParam), true
}

func (s *state) locate(p *game.Player) {
	boss := s.selectedBoss(p)
	if boss == nil {
		return
	}
	_, coord, ok := s.bossStructParams(boss.position)
	if !ok {
		return
	}
	send := senderOf(p)
	if send == nil {
		return
	}
	if !send.IsWorldMapOpen() {
		send.ToggleWorldMap(p.Location())
	}
	send.SendClientScript(scriptWorldMapLocate,
		game.ClientScriptInt((worldMapGroup<<16)|3),
		game.ClientScriptInt(coord), game.ClientScriptInt(-1))
}

func (s *state) openCollectionLog(p *game.Player) {
	boss := s.selectedBoss(p)
	if boss == nil {
		return
	}
	name, _, _ := s.bossStructParams(boss.position)
	if name == "" {
		name = boss.name
	}
	if send := senderOf(p); send != nil {
		send.CloseInterface(groupBoss)
	}
	category := name
	if mapped, ok := collectionLogNames[name]; ok {
		category = mapped
	}
	s.emit("collection-log:open", map[string]any{"player": p, "category": category})
}

func (s *state) resetTime(p *game.Player) {
	boss := s.selectedBoss(p)
	if boss == nil || boss.monster == nil {
		return
	}
	request := map[string]any{"player": p, "monster": boss.monster.name, "handled": false}
	s.emit("combat-achievements:reset-best", request)
	if request["handled"] == true {
		p.SendVarp(personalBestVarp, -1)
	}
}

func (s *state) burger(p *game.Player, from, slot int) {
	screen, ok := burgerScreen[slot]
	if !ok || screen == from {
		return
	}
	s.show(p, screen, from)
}

func (s *state) click(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	group := event.ButtonID >> 16
	child := event.ButtonID & 0xffff
	if event.HasGroupID {
		group = event.GroupID
	}
	if event.HasChildID {
		child = event.ChildID
	}
	slot := event.Action
	if event.HasSlot {
		slot = event.Slot
	}
	p := event.Player
	d := s.load()
	switch group {
	case groupOverview:
		switch child {
		case 17:
			s.burger(p, screenOverview, slot)
		case 8:
			if slot < 0 || slot >= len(d.tiers) {
				return false
			}
			s.openTasks(p, screenOverview, slot+1, 0)
		default:
			return false
		}
	case groupTasks:
		switch child {
		case 25:
			s.burger(p, screenTasks, slot)
		case 30:
			s.setView(p, varbitFilterTier, slot-1)
		case 31:
			s.setView(p, varbitFilterType, slot-1)
		case 32:
			s.setView(p, varbitFilterMonster, slot-1)
		case 33:
			s.setView(p, varbitFilterCompleted, slot-1)
		case 9:
		default:
			return false
		}
	case groupBosses:
		switch child {
		case 23:
			s.burger(p, screenBosses, slot)
		case 15:
			s.openBoss(p, slot, screenBosses)
		default:
			return false
		}
	case groupBoss:
		switch {
		case child == 27:
			s.burger(p, screenBoss, slot)
		case child == 23 && slot == 0:
			s.sendCounts(p)
			s.show(p, screenBosses, screenBoss)
		case child == 23 && slot == 1:
			s.resetTime(p)
		case child == 24:
			monsterKey := 0
			if boss := s.selectedBoss(p); boss != nil && boss.monster != nil {
				monsterKey = boss.monster.key
			}
			s.openTasks(p, screenBoss, 0, monsterKey)
		case child == 9:
			s.locate(p)
		case child == 13:
			s.openCollectionLog(p)
		default:
			return false
		}
	case groupRewards:
		switch child {
		case 16:
			s.burger(p, screenRewards, slot)
		case 17:
			if slot < 0 || slot >= len(d.tiers) {
				return false
			}
			s.setView(p, varbitRewardTier, slot)
		default:
			return false
		}
	default:
		return false
	}
	return true
}
