// Package equipmentstats is the Go port of the EquipmentStats
// plugin (server/plugins/interface/EquipmentStats.plugin.js):
// the equipment stats screen (interface 84) opened from the
// worn-items tab's "View equipment stats" button (387:1), with
// the inventory beside it so gear can be compared and swapped.
// Tyler asked for it 2026-12-16 ("Add view equipment stats")
// while playing via RuneLite -> gateway -> osrs-go-server.
//
// The screen shows attack/defence/other bonus strings, undead
// (Salve) and Slayer target bonuses, base/actual attack speed,
// and carried weight; worn slots unequip (op 1) and examine
// (op 10). It refreshes every player-process tick while open
// and on equipment:changed. This package is also the producer
// of the "equipment:effects" query (describeEffects): content
// subscribers append set-text enum ids, the data sets below
// (transcribed from data/equipment-set-texts.json, 4,442 B,
// SHA-256 0b4fb8d4...bb62, not imported verbatim) add theirs,
// and the lowest id is sent as the worn_items_set_text varbit
// on login and on every equipment change.
//
// Gateway note: all packets are TS-faithful (tracked sub-
// interface mount at 161:16, varbit 12393, script 915 tab
// switch, widget strings). Close goes through the session's
// tracked-mount removal, so tab icons restore (bank fix
// e78c9e7 precedent).
package equipmentstats

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

const (
	// openButton is OPEN_EQUIPMENT_STATS_BUTTON:
	// component.wornitems:equipment (387:1).
	openButton = (387 << 16) | 1
	// interfaceID is EQUIPMENT_STATS_INTERFACE_ID
	// (interface.equipment).
	interfaceID = game.EquipmentScreenInterfaceID
	// sideButtonSwitchScript is SIDE_BUTTON_SWITCH_SCRIPT
	// (toplevel_sidebutton_switch): OSRS shows the inventory
	// beside the stats, to equip from it.
	sideButtonSwitchScript = 915
	inventoryTab           = 3
	mainModalTargetUID     = (161 << 16) | 16
	// preserveOnEquipAttribute is
	// EquipPacketListener.PRESERVE_INTERFACE_ON_EQUIP_ATTRIBUTE:
	// equipping from the side inventory keeps the screen open.
	preserveOnEquipAttribute = "interface:preserve-on-equip"
	// setTextVarbitName is SET_TEXT_VARBIT: the "Equipment
	// effects" panel shows enum 3047's text for this varbit.
	setTextVarbitName = "worn_items_set_text"
	// busyVarbit is the modal-open varbit TS sets on open
	// (12393); interface removal resets it.
	busyVarbit = 12393
)

// slotComponents maps each worn slot's stats-screen component
// (84:10..20) to its equipment slot
// (EQUIPMENT_SLOT_COMPONENTS).
var slotComponents = []struct{ component, slot int }{
	{(interfaceID << 16) | 10, game.HeadSlot},
	{(interfaceID << 16) | 11, game.CapeSlot},
	{(interfaceID << 16) | 12, game.AmuletSlot},
	{(interfaceID << 16) | 13, game.WeaponSlot},
	{(interfaceID << 16) | 14, game.BodySlot},
	{(interfaceID << 16) | 15, game.ShieldSlot},
	{(interfaceID << 16) | 16, game.LegSlot},
	{(interfaceID << 16) | 17, game.HandsSlot},
	{(interfaceID << 16) | 18, game.FeetSlot},
	{(interfaceID << 16) | 19, game.RingSlot},
	{(interfaceID << 16) | 20, game.AmmunitionSlot},
}

var slotByComponent = func() map[int]int {
	m := make(map[int]int, len(slotComponents))
	for _, sc := range slotComponents {
		m[sc.component] = sc.slot
	}
	return m
}()

var (
	attackChildren  = [5]int{24, 25, 26, 27, 28}
	defenceChildren = [5]int{30, 31, 32, 33, 34}
	otherChildren   = [4]int{36, 37, 38, 39}
	attackLabels    = [5]string{"Stab", "Slash", "Crush", "Magic", "Range"}
	defenceLabels   = [5]string{"Stab", "Slash", "Crush", "Magic", "Range"}
	otherLabels     = [4]string{"Melee STR", "Ranged STR", "Magic DMG", "Prayer"}
)

// salveAmulets is SALVE_AMULETS: undead bonus by amulet id.
var salveAmulets = map[int]targetBonus{
	4081:  {percent: 100.0 / 6, meleeOnly: true},
	10588: {percent: 20, meleeOnly: true},
	12017: {percent: 100.0 / 6, meleeOnly: false},
	12018: {percent: 20, meleeOnly: false},
	26763: {percent: 100.0 / 6, meleeOnly: false},
	26782: {percent: 20, meleeOnly: false},
}

// targetBonus is one undead/Slayer line's bonus. active is
// only meaningful when hasActive (the Slayer line carries
// on/off-task; the undead line does not).
type targetBonus struct {
	percent   float64
	meleeOnly bool
	imbued    bool
	active    bool
	hasActive bool
}

// sender is the session surface the plugin asserts
// (PacketSender). SendSubInterface is the session's tracked
// mount, so interface removal closes the screen and restores
// the tab icons.
type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendSubInterface(targetUID, groupID, typ int)
	SendInterfaceRemoval()
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendString(text string, uid int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

var pluginAPI *plugins.Api

// --- cache injection -------------------------------------------------

var (
	cacheMu   sync.Mutex
	cacheDefs *cache.CacheDefinitions
)

// SetCacheDefinitions installs the cache definitions the
// worn_items_set_text varbit resolves against, before hub
// Load (Settings precedent). Nil (NoCache mode) leaves the
// set text unsent, as TS's getVarbitId miss does.
func SetCacheDefinitions(defs *cache.CacheDefinitions) {
	cacheMu.Lock()
	cacheDefs = defs
	cacheMu.Unlock()
}

func setTextVarbitID() (int, bool) {
	cacheMu.Lock()
	defs := cacheDefs
	cacheMu.Unlock()
	if defs == nil {
		return 0, false
	}
	id, ok, err := defs.GetVarbitId(setTextVarbitName)
	if err != nil || !ok {
		return 0, false
	}
	return id, true
}

// --- formatting (formatSigned/formatMagicDamage/formatPercent) -------

func formatSigned(value int) string {
	if value < 0 {
		return fmt.Sprintf("%d", value)
	}
	return fmt.Sprintf("+%d", value)
}

func formatMagicDamage(value float64) string {
	sign := "+"
	if value < 0 {
		sign = ""
	}
	return fmt.Sprintf("%s%.1f%%", sign, value)
}

func formatPercent(value float64) string {
	percent := math.Round(value*10) / 10
	if percent == math.Trunc(percent) {
		return fmt.Sprintf("%d", int(percent))
	}
	return fmt.Sprintf("%.1f", percent)
}

func formatTargetBonus(bonus *targetBonus) string {
	if bonus == nil {
		return "+0%"
	}
	status := ""
	if bonus.hasActive {
		if bonus.active {
			status = ", on task"
		} else {
			status = ", off task"
		}
	}
	if bonus.imbued {
		return fmt.Sprintf("+%s%% melee, +15%% ranged/magic%s", formatPercent(100.0/6), status)
	}
	styles := "all styles"
	if bonus.meleeOnly {
		styles = "melee"
	}
	return fmt.Sprintf("+%s%% (%s%s)", formatPercent(bonus.percent), styles, status)
}

// --- target bonuses ---------------------------------------------------

// slayerOnTask asks Slayer whether the worn headwear's target
// is on the assignment (slayerOnTask): the combat target must
// be an NPC, then the slayer:on-task query answers in place.
func slayerOnTask(p *game.Player) bool {
	if p == nil || p.GetCombat() == nil {
		return false
	}
	target := p.GetCombat().Target()
	if target == nil || target.AsNPC() == nil {
		return false
	}
	if pluginAPI == nil {
		return false
	}
	req := &slayer.SlayerTaskEvent{Player: p, NPC: target.AsNPC()}
	pluginAPI.EmitCustomEvent("slayer:on-task", req)
	return req.OnTask
}

// getTargetBonuses is getTargetBonuses: Salve amulet undead
// bonus and Slayer helmet/black mask bonus by headwear name.
func getTargetBonuses(p *game.Player) (undead, slayer *targetBonus) {
	if p == nil || p.Equipment() == nil {
		return nil, nil
	}
	amulet := p.Equipment().ItemAt(game.AmuletSlot)
	if b, ok := salveAmulets[amulet.ID()]; ok {
		undead = &b
	}
	head := p.Equipment().ItemAt(game.HeadSlot)
	headName := ""
	if head.ID() > 0 {
		headName = strings.ToLower(p.ItemName(head.ID()))
	}
	if strings.Contains(headName, "slayer helmet") || strings.Contains(headName, "black mask") {
		imbued := strings.Contains(headName, "(i)")
		slayer = &targetBonus{
			percent:   100.0 / 6,
			meleeOnly: !imbued,
			imbued:    imbued,
			active:    slayerOnTask(p),
			hasActive: true,
		}
	}
	return undead, slayer
}

// --- set text (describeEffects/setText/sendSetText) -------------------

// describeEffects is describeEffects: the equipment:effects
// query content subscribers answer with set-text ids (and
// lines/slot weights this screen does not read). The data
// sets answer through the same event (addDataSetTexts).
func describeEffects(p *game.Player) *game.EquipmentEffectsRequest {
	req := &game.EquipmentEffectsRequest{
		Player:      p,
		SlotWeights: map[int]float64{},
	}
	if pluginAPI != nil {
		pluginAPI.EmitCustomEvent(game.EquipmentEffectsEventName, req)
	}
	lines := req.Lines[:0]
	for _, line := range req.Lines {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	req.Lines = lines
	return req
}

// setText is setText: the lowest positive set-text id worn,
// or 0 (the panel's default line).
func setText(p *game.Player) int {
	best := 0
	for _, id := range describeEffects(p).SetTexts {
		if id > 0 && (best == 0 || id < best) {
			best = id
		}
	}
	return best
}

// sendSetText is sendSetText: send the worn set's varbit when
// it changed.
func sendSetText(p *game.Player) {
	varbit, ok := setTextVarbitID()
	if !ok {
		return
	}
	s := senderOf(p)
	if s == nil {
		return
	}
	if value := setText(p); s.GetVarbit(varbit) != value {
		s.SendVarbit(varbit, value)
	}
}

// addDataSetTexts is addDataSetTexts, the equipment:effects
// handler for the transcribed data sets: every piece matched
// by its exact cache name (lowercased).
func addDataSetTexts(payload any) {
	req, ok := payload.(*game.EquipmentEffectsRequest)
	if !ok || req == nil || req.Player == nil || req.Player.Equipment() == nil {
		return
	}
	worn := map[string]bool{}
	for _, item := range req.Player.Equipment().Items() {
		if item.ID() > 0 {
			worn[strings.ToLower(req.Player.ItemName(item.ID()))] = true
		}
	}
	for _, set := range dataSets {
		full := true
		for _, names := range set.pieces {
			matched := false
			for _, name := range names {
				if worn[name] {
					matched = true
					break
				}
			}
			if !matched {
				full = false
				break
			}
		}
		if full {
			req.SetTexts = append(req.SetTexts, set.text)
		}
	}
}

// --- render -------------------------------------------------------------

func component(childID int) int { return (interfaceID << 16) | childID }

// getWeightKg is getWeight: whole kilograms, fraction dropped
// toward zero, over the player's carried-weight rule.
func getWeightKg(p *game.Player) int {
	if p == nil {
		return 0
	}
	return p.CarriedWeightGrams() / 1000
}

// baseAttackSpeed is the render's base speed: WeaponProfiles
// .attackSpeed(player, weapon speed or 4). Go has no weapon
// profile table (combat_method.go), so the cache weapon speed
// (default 4) is the value, as BaseAttackSpeed reads it.
func baseAttackSpeed(p *game.Player) int {
	speed := 4
	if p == nil || p.Equipment() == nil {
		return speed
	}
	if src, ok := p.ItemDefinitions().(game.WeaponInfoSource); ok && src != nil {
		if weapon := p.Equipment().GetWeapon(); weapon.IsValid() {
			if s := src.WeaponAttackSpeed(weapon.ID()); s > 0 {
				speed = s
			}
		}
	}
	return speed
}

// actualAttackSpeed is player.getBaseAttackSpeed: base minus
// 1 for a rapid fight style, floored at 1
// (game.BaseAttackSpeed over the player combatant; the
// combatant adapter is unexported, so the rapid term reads
// here exactly as there).
func actualAttackSpeed(p *game.Player) int {
	speed := baseAttackSpeed(p)
	if p != nil && p.GetCombat() != nil && p.GetCombat().FightType().Rapid {
		speed--
	}
	if speed < 1 {
		speed = 1
	}
	return speed
}

// render is render: every stat string on the screen.
func render(p *game.Player) {
	s := senderOf(p)
	if s == nil {
		return
	}
	bonuses := game.ComputeBonuses(p, nil)
	attack := bonuses.AttackBonuses()
	defence := bonuses.DefenceBonuses()
	other := bonuses.OtherBonuses()
	for i := range attackChildren {
		s.SendString(fmt.Sprintf("%s: %s", attackLabels[i], formatSigned(attack[i])), component(attackChildren[i]))
		s.SendString(fmt.Sprintf("%s: %s", defenceLabels[i], formatSigned(defence[i])), component(defenceChildren[i]))
	}
	for i := range otherChildren {
		value := formatSigned(other[i])
		if i == 2 {
			value = formatMagicDamage(bonuses.MagicDamageBonus())
		}
		s.SendString(fmt.Sprintf("%s: %s", otherLabels[i], value), component(otherChildren[i]))
	}

	undead, slayer := getTargetBonuses(p)
	s.SendString("Undead: "+formatTargetBonus(undead), component(41))
	s.SendString("Slayer: "+formatTargetBonus(slayer), component(42))

	s.SendString(fmt.Sprintf("Base: %.1fs", float64(baseAttackSpeed(p))*0.6), component(52))
	s.SendString(fmt.Sprintf("Actual: %.1fs", float64(actualAttackSpeed(p))*0.6), component(53))

	s.SendString(fmt.Sprintf("%d kg", getWeightKg(p)), component(50))
}

// update is update: BonusManager.update + render. Go computes
// bonuses live in render, so there is no cached array to
// refresh.
func update(p *game.Player) { render(p) }

// --- open / item action -------------------------------------------------

// open is open: removal when busy, then mount 84 at the main
// modal target (tracked), switch the side tab to inventory,
// and render.
func open(p *game.Player) bool {
	if p == nil {
		return true
	}
	s := senderOf(p)
	if game.PlayerBusy(p) && s != nil {
		s.SendInterfaceRemoval()
	}
	p.SetInterfaceId(interfaceID)
	p.SetAttribute(preserveOnEquipAttribute, interfaceID)
	if s != nil {
		s.SendVarbit(busyVarbit, 1)
		s.SendSubInterface(mainModalTargetUID, interfaceID, 0)
		s.SendClientScript(sideButtonSwitchScript, game.ClientScriptInt(inventoryTab))
	}
	update(p)
	return true
}

// handleItemAction is handleItemAction: worn-slot clicks on
// the open screen unequip (action 1) or examine (action 10).
func handleItemAction(e *plugins.InterfaceActionClickEvent) bool {
	p := e.Player
	if p == nil || p.GetInterfaceId() != interfaceID {
		return false
	}
	slot, ok := slotByComponent[e.ButtonID]
	if !ok {
		return false
	}
	item := p.Equipment().ItemAt(slot)
	if item.ID() <= 0 {
		return true
	}
	switch e.Action {
	case 1:
		listeners.Unequip(p, slot)
	case 10:
		if src, ok := p.ItemDefinitions().(game.ShopItemDefinitionSource); ok {
			game.ExamineItem(p, item.ID(), item.Amount(), src)
		}
	}
	return true
}

// onEquipmentChanged is onEquipmentChanged: set text always,
// screen refresh while open.
func onEquipmentChanged(payload any) {
	ev, ok := payload.(*game.EquipmentChangedEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	sendSetText(ev.Player)
	if ev.Player.GetInterfaceId() == interfaceID {
		update(ev.Player)
	}
}

// Plugin is the registered EquipmentStats plugin (register()
// in TS, same order).
var Plugin = plugins.Plugin{
	Name:        "EquipmentStats",
	Description: "Equipment stats screen opened from the worn-items tab, with the inventory beside it, so gear can be compared and swapped.",
	Register: func(api *plugins.Api) {
		pluginAPI = api
		api.OnInterfaceActionButton([]int{openButton},
			func(e *plugins.InterfaceActionClickEvent) bool { return open(e.Player) })
		slotButtons := make([]int, 0, len(slotComponents))
		for _, sc := range slotComponents {
			slotButtons = append(slotButtons, sc.component)
		}
		api.OnInterfaceActionButton(slotButtons, handleItemAction)
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
			if e.Player != nil && e.Player.GetInterfaceId() == interfaceID {
				update(e.Player)
			}
		})
		api.OnCustomEvent("equipment:changed", onEquipmentChanged)
		// Login sends the worn set too: restored equipment
		// does not go through a change (onLogin).
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { sendSetText(e.Player) })
		api.OnCustomEvent(game.EquipmentEffectsEventName, addDataSetTexts)
	},
}

func init() {
	plugins.Register(Plugin)
}
