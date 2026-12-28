package settings

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
)

// Transmitted setting varps (Settings.plugin.js:176-185, 1075-1145)
// + SettingVarpTransmit.js.

var transmittedSettingVarps = map[int]bool{1224: true, 1734: true, 2856: true, 4503: true}

type transmittedRow struct {
	settingID int
	row       settingRow
	key       string
	startBit  int
	mask      int
}

var (
	transmittedMu   sync.Mutex
	transmittedRows map[int][]transmittedRow
)

func resetTransmittedRows() {
	transmittedMu.Lock()
	transmittedRows = nil
	transmittedMu.Unlock()
}

func transmittedSettingRows(varpID int) []transmittedRow {
	transmittedMu.Lock()
	defer transmittedMu.Unlock()
	if transmittedRows == nil {
		transmittedRows = map[int][]transmittedRow{}
		for varp := range transmittedSettingVarps {
			transmittedRows[varp] = nil
		}
		d := defs()
		if d != nil {
			allRows(func(settingID int, row settingRow) {
				if row.hasVarp || !row.hasVarbit || row.options != nil {
					return
				}
				vb := d.GetVarbit(row.varbit)
				if vb == nil || !vb.Defined() {
					return
				}
				if _, ok := transmittedRows[vb.BaseVar]; ok {
					transmittedRows[vb.BaseVar] = append(transmittedRows[vb.BaseVar], transmittedRow{
						settingID: settingID, row: row, key: varKey(row),
						startBit: vb.StartBit, mask: (1 << (vb.EndBit - vb.StartBit + 1)) - 1,
					})
				}
			})
		}
	}
	return transmittedRows[varpID]
}

// recent transmissions (SettingVarpTransmit WeakMap).
type recentTransmission struct {
	varpID int
	value  int
	tick   int64
}

var (
	recentMu sync.Mutex
	recent   = map[*game.Player]recentTransmission{}
)

func rememberTransmitted(p *game.Player, varpID, value int) {
	if p == nil {
		return
	}
	recentMu.Lock()
	recent[p] = recentTransmission{varpID, value, processCycle()}
	recentMu.Unlock()
}

func takeTransmittedVarp(p *game.Player, varpID int) (int, bool) {
	recentMu.Lock()
	defer recentMu.Unlock()
	entry, ok := recent[p]
	if !ok || entry.varpID != varpID {
		return 0, false
	}
	delete(recent, p)
	if processCycle()-entry.tick > 1 {
		return 0, false
	}
	return entry.value, true
}

func consumeTransmittedSettingVarp(p *game.Player, row settingRow) bool {
	if row.hasVarp || !row.hasVarbit {
		return false
	}
	d := defs()
	if d == nil {
		return false
	}
	vb := d.GetVarbit(row.varbit)
	if vb == nil || !vb.Defined() || !transmittedSettingVarps[vb.BaseVar] {
		return false
	}
	_, taken := takeTransmittedVarp(p, vb.BaseVar)
	return taken
}

// saveTransmittedSettings is saveTransmittedSettings.
func saveTransmittedSettings(p *game.Player, varpID, value int) bool {
	if p == nil || !transmittedSettingVarps[varpID] {
		return false
	}
	saved := savedSettings(p)
	changed := false
	for _, entry := range transmittedSettingRows(varpID) {
		next := (value >> entry.startBit) & entry.mask
		current := entry.row.defaultValue
		if savedValue, ok := attrInt(saved[entry.key]); ok {
			current = savedValue
		}
		if next == current {
			continue
		}
		if catalogFor().settings[entry.settingID].typ == settingTypeToggle {
			changed = true
		}
		if !refuseLockedSetting(p, entry.settingID) {
			setSettingVar(p, entry.key, next)
		}
	}
	if varpID == escClosesVarp {
		if d := defs(); d != nil {
			if vb := d.GetVarbit(escClosesVarbit); vb != nil && vb.Defined() {
				esc := (value >> vb.StartBit) & 1
				if esc != getEscCloses(p) {
					changed = true
					if !refuseLockedSetting(p, escClosesSetting) {
						setKeybind(p, escClosesVarbit, esc)
					}
				}
			}
		}
	}
	if changed {
		rememberTransmitted(p, varpID, value)
	}
	return true
}

var _ = fmt.Sprintf
