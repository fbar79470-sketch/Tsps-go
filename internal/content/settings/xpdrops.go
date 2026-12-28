package settings

import (
	"strconv"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// XP drops orb + setup (Settings.plugin.js:17-72, 862-870, 1012-1073,
// 1147-1215).

const (
	xpDropsInterfaceID       = 122
	xpDropsSetupInterfaceID  = 137
	xpDropsSkillPicker       = (xpDropsSetupInterfaceID << 16) | 18
	xpDropsSkillPickerTotal  = 24
	xpDropsSkillEnum         = 681
	xpDropsSetupStateVarp    = 638
	xpDropsSetupSkillVarbit  = 4703
	xpDropsSetupStateMask    = 0x3f800000
	xpDropsEnabledVarbit     = 4702
	xpDropsSetupMaxRow       = 31
	xpDropsSetupAttribute    = "settings:xpdrops-setup"
	xpDropsEnabledAttribute  = "xp-drops:enabled"
	xpDropsTrackerTotalStart = 1228
	xpDropsTrackerTotalEnd   = 1252
	xpDropsTrackerEndOffset  = 24
)

var xpDropsSetupDropdowns = map[int]int{
	(xpDropsSetupInterfaceID << 16) | 51: 4692,
	(xpDropsSetupInterfaceID << 16) | 52: 4693,
	(xpDropsSetupInterfaceID << 16) | 53: 4694,
	(xpDropsSetupInterfaceID << 16) | 54: 4697,
	(xpDropsSetupInterfaceID << 16) | 55: 4698,
	(xpDropsSetupInterfaceID << 16) | 56: 4695,
	(xpDropsSetupInterfaceID << 16) | 57: 4696,
	(xpDropsSetupInterfaceID << 16) | 58: 4722,
	(xpDropsSetupInterfaceID << 16) | 59: 8120,
}

var xpDropsTrackerStartVarps = []int{
	1229, 1233, 1230, 1234, 1231, 1235, 1232, 1244, 1246, 1247, 1243, 1245,
	1239, 1242, 1241, 1237, 1236, 1238, 1248, 1249, 1240, 1251, 1250, 4964,
}

var xpDropsTrackerFields = map[int]string{
	(xpDropsSetupInterfaceID << 16) | 30: "start",
	(xpDropsSetupInterfaceID << 16) | 38: "start",
	(xpDropsSetupInterfaceID << 16) | 42: "end",
}

func syncXpDrops(p *game.Player) {
	value := 0
	if p.GetAttribute(xpDropsEnabledAttribute) == true {
		value = 1
	}
	if s := senderOf(p); s != nil {
		s.SendVarbit(xpDropsEnabledVarbit, value)
	}
}

var (
	xpVarpsMu sync.Mutex
	xpVarps   map[int]bool
)

func resetXpDropsVarps() {
	xpVarpsMu.Lock()
	xpVarps = nil
	xpVarpsMu.Unlock()
}

func xpDropsSetupVarps() map[int]bool {
	xpVarpsMu.Lock()
	defer xpVarpsMu.Unlock()
	if xpVarps != nil {
		return xpVarps
	}
	varps := map[int]bool{xpDropsSetupStateVarp: true, 4964: true, 4965: true}
	for i := 0; i < 48; i++ {
		varps[1228+i] = true
	}
	if d := defs(); d != nil {
		for _, varbit := range xpDropsSetupDropdowns {
			if vb := d.GetVarbit(varbit); vb != nil && vb.Defined() {
				varps[vb.BaseVar] = true
			}
		}
	}
	xpVarps = varps
	return varps
}

func saveXpDropsSetup(p *game.Player, varpID, value int) {
	savedValue := int(int32(value))
	if varpID == xpDropsSetupStateVarp {
		savedValue = value & xpDropsSetupStateMask
	}
	next := map[string]any{}
	if saved, ok := p.GetAttribute(xpDropsSetupAttribute).(map[string]any); ok {
		for k, v := range saved {
			next[k] = v
		}
	}
	next[strconv.Itoa(varpID)] = savedValue
	p.SetAttribute(xpDropsSetupAttribute, next)
}

func restoreXpDropsSetup(p *game.Player) {
	saved, ok := p.GetAttribute(xpDropsSetupAttribute).(map[string]any)
	if !ok {
		return
	}
	varps := xpDropsSetupVarps()
	s := senderOf(p)
	for key, raw := range saved {
		id, err := strconv.Atoi(key)
		value, isInt := attrInt(raw)
		if err != nil || !varps[id] || !isInt {
			continue
		}
		restored := value
		if id == xpDropsSetupStateVarp && s != nil {
			restored = (s.GetVarp(id) &^ xpDropsSetupStateMask) | (value & xpDropsSetupStateMask)
		}
		p.SendVarp(id, restored)
	}
}

func transmitXpDropsSetup(p *game.Player, varpID, value int) bool {
	if !xpDropsSetupVarps()[varpID] {
		return false
	}
	saveXpDropsSetup(p, varpID, value)
	p.SendVarp(varpID, value)
	return true
}

func chooseXpDropsSetupRow(e *plugins.InterfaceActionClickEvent) bool {
	varbit, ok := xpDropsSetupDropdowns[e.ButtonID]
	if !ok || !e.HasSlot || e.Slot < 1 || e.Slot > xpDropsSetupMaxRow {
		return false
	}
	s := senderOf(e.Player)
	if s == nil {
		return true
	}
	s.SendVarbit(varbit, e.Slot-1)
	if d := defs(); d != nil {
		if vb := d.GetVarbit(varbit); vb != nil && vb.Defined() {
			saveXpDropsSetup(e.Player, vb.BaseVar, s.GetVarp(vb.BaseVar))
		}
	}
	return true
}

func xpDropsTrackerVarps(skillID int) (int, int, bool) {
	if skillID == -1 {
		return xpDropsTrackerTotalStart, xpDropsTrackerTotalEnd, true
	}
	if skillID < 0 || skillID >= len(xpDropsTrackerStartVarps) {
		return 0, 0, false
	}
	start := xpDropsTrackerStartVarps[skillID]
	end := start + xpDropsTrackerEndOffset
	if skillID == 23 {
		end = 4965
	}
	return start, end, true
}

func setXpDropsTrackerValue(p *game.Player, varpID, value int) {
	maxXP := game.MaxExperience
	if varpID == xpDropsTrackerTotalStart || varpID == xpDropsTrackerTotalEnd {
		maxXP = 0x7fffffff
	}
	bounded := value
	if bounded < 0 {
		bounded = 0
	}
	if bounded > maxXP {
		bounded = maxXP
	}
	p.SendVarp(varpID, bounded)
	saveXpDropsSetup(p, varpID, bounded)
}

func currentXpForTracker(p *game.Player, skillID int) (int, bool) {
	if skillID == -1 {
		return p.Skills().TotalExperience(), true
	}
	for skill := 0; skill < game.SkillCount; skill++ {
		if game.SkillClientID(skill) == skillID {
			return p.Skills().Experience(skill), true
		}
	}
	return 0, false
}

func chooseXpDropsSetupSkill(e *plugins.InterfaceActionClickEvent) {
	if e.ButtonID != xpDropsSkillPicker || e.Action != 1 {
		return
	}
	if !e.HasSlot || e.Slot < 0 || e.Slot > xpDropsSkillPickerTotal {
		return
	}
	s := senderOf(e.Player)
	if s == nil {
		return
	}
	s.SendVarbit(xpDropsSetupSkillVarbit, e.Slot+1)
	saveXpDropsSetup(e.Player, xpDropsSetupStateVarp, s.GetVarp(xpDropsSetupStateVarp))
	e.Handled = true
}

func xpDropsTrackerFieldClick(e *plugins.InterfaceActionClickEvent) {
	field, ok := xpDropsTrackerFields[e.ButtonID]
	if !ok || (e.Action != 7 && e.Action != 10) {
		return
	}
	if e.Action == 10 && (field != "start" || e.ChildID == 42) {
		return
	}
	s := senderOf(e.Player)
	if s == nil {
		return
	}
	selectedRow := s.GetVarbit(xpDropsSetupSkillVarbit)
	selectedSkill := 0
	if selectedRow == xpDropsSkillPickerTotal+1 {
		selectedSkill = -1
	} else if d := defs(); d != nil {
		values, _ := d.GetEnumValues(xpDropsSkillEnum)
		selectedSkill = paramIntValue(values[selectedRow])
		if _, present := values[selectedRow]; !present {
			return
		}
	} else {
		return
	}
	start, end, ok := xpDropsTrackerVarps(selectedSkill)
	if !ok {
		return
	}
	target := start
	if field == "end" {
		target = end
	}
	p := e.Player
	if e.Action == 10 {
		experience, ok := currentXpForTracker(p, selectedSkill)
		if !ok {
			return
		}
		setXpDropsTrackerValue(p, target, experience)
		e.Handled = true
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute:     func(amount int) { setXpDropsTrackerValue(p, target, amount) },
	})
	s.SendClientScript(108, game.ClientScriptString("Enter the XP value:"))
	e.Handled = true
}

func enableXpDropsSetupRows(p *game.Player) {
	if p.GetAttribute(nativeClientAttribute) != true {
		return
	}
	s := senderOf(p)
	if s == nil {
		return
	}
	for list := range xpDropsSetupDropdowns {
		s.SendInterfaceFlagsRange(list, 1, xpDropsSetupMaxRow, transmitOp1)
	}
}

func clickXpDrops(e *plugins.InterfaceActionClickEvent) bool {
	op := e.Action
	if e.HasOpID {
		op = e.OpID
	}
	p := e.Player
	s := senderOf(p)
	switch op {
	case 2:
		if s != nil {
			s.SendSubInterface(mainModalUID, xpDropsSetupInterfaceID, 0)
		}
		enableXpDropsSetupRows(p)
	case 1:
		enabled := p.GetAttribute(xpDropsEnabledAttribute) != true
		p.SetAttribute(xpDropsEnabledAttribute, enabled)
		syncXpDrops(p)
		if s != nil {
			if enabled {
				s.SendSubInterface(xpDropsOverlay, xpDropsInterfaceID, 1)
			} else {
				s.CloseSubInterface(xpDropsOverlay)
			}
		}
	default:
		return false
	}
	return true
}

// xpDropsOrbIDs resolves the orb components from the cache.
func xpDropsOrbIDs() []int {
	d := defs()
	if d == nil {
		return nil
	}
	ids := []int{}
	for _, name := range []string{"orbs:xp_drops", "orbs_osm:xp_drops"} {
		if id, ok, err := d.GetComponentId(name); err == nil && ok {
			ids = append(ids, id)
		}
	}
	return ids
}
