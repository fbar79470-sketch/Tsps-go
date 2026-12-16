package game

// Quick Prayers: the port of game/content/QuickPrayers.ts (426
// lines) — the preset selection, the setup interface, the orb
// toggle, and the active-state tracking. TS holds one
// QuickPrayers object per Player (Player.ts:120); Go holds the
// state on Combat beside PrayerState, reached through
// quickPrayerStateFor, the prayerStateFor precedent.
//
// The selection persists: the save shape already exists
// (persist.QuickPrayer, 30 positional slots) and bootstrap
// sends the selection mask at login; entry application loads
// the selection into this state and the save snapshot writes
// it back (cmd/server savewiring). Enabled/selecting are
// session-only, as in TS (setPrayers clears enabled; nothing
// saves either flag).
//
// Prayer ids are the PrayerHandler ids (combat_prayer.go);
// PRAYER_VALUES order is prayer-id order, so the TS
// prayers[index] array is selected[prayerID] here.

const (
	// quickPrayerToggleButton is TOGGLE_QUICK_PRAYERS
	// (QuickPrayers.ts:130), the legacy button id.
	quickPrayerToggleButton = 1500
	// quickPrayerSetupButton is SETUP_BUTTON (:131).
	quickPrayerSetupButton = 1506
	// quickPrayerConfirmButton is CONFIRM_BUTTON (:132).
	quickPrayerConfirmButton = 17232
	// quickPrayerTabInterfaceID is
	// QUICK_PRAYERS_TAB_INTERFACE_ID (:133): the legacy id
	// sendTabInterface(5, ...) maps to group 77.
	quickPrayerTabInterfaceID = 17200
	// prayerWidgetGroupID is PRAYER_WIDGET_GROUP_ID (:134).
	prayerWidgetGroupID = 541
	// quickPrayerWidgetChildID is
	// QUICK_PRAYER_WIDGET_CHILD_ID (:135): the quick-prayer
	// button on the prayer book.
	quickPrayerWidgetChildID = 4
	// quickPrayerSetupGroupID is SETUP_WIDGET_GROUP_ID
	// (:138); setupChildID / setupDoneChildID are
	// SETUP_WIDGET_CHILD_ID / SETUP_DONE_CHILD_ID (:139-140).
	quickPrayerSetupGroupID   = 77
	quickPrayerSetupChildID   = 4
	quickPrayerSetupDoneChild = 5
	// prayerAllActiveVarbit is PRAYER_ALL_ACTIVE_VARBIT
	// (:141): the preset's selected mask while it runs.
	prayerAllActiveVarbit = 4101
	// quickPrayerSelectedVarbit is
	// QUICK_PRAYER_SELECTED_VARBIT (:142): the selection
	// mask the setup interface checks.
	quickPrayerSelectedVarbit = 4102
	// quickPrayerStateVarbit is sendQuickPrayersState's
	// varbit (PacketSender.ts:389-391).
	quickPrayerStateVarbit = 4103
	// prayerTabInterfaceID is the prayer book's legacy tab
	// interface id (5608), restored when setup closes.
	prayerTabInterfaceID = 5608
	// tabSwitchScriptID is TAB_SWITCH_SCRIPT
	// (PacketSender.ts:116, toplevel_sidebutton_switch):
	// sendTab(id) runs it with the tab id.
	tabSwitchScriptID = 915
	// zealUnlockedAttribute is ZEAL_UNLOCKED_ATTRIBUTE
	// (PrayerHandler.ts:15), set by the Horn of Bran.
	zealUnlockedAttribute = "prayer:zeal-unlocked"
)

// ZealReplacesPietyEventName is the custom event bookPrayer
// consults (PrayerHandler.ts:91-93): plugins answer replaces
// for contexts where the client draws Zeal in Piety's slot
// without the unlock (a Last Man Standing game).
const ZealReplacesPietyEventName = "prayer:zeal-replaces-piety"

// ZealReplacesPietyEvent is that event's payload: the player
// and the replaces answer (default false).
type ZealReplacesPietyEvent struct {
	Player   *Player
	Replaces bool
}

// quickPrayerSlotByID is QUICK_PRAYER_SLOT_BY_ID
// (QuickPrayers.ts:143-146): the selection-mask slot per
// prayer id. Prayers past the end of the table (Zeal, 29)
// have no slot and cannot be shown as selected.
var quickPrayerSlotByID = []int{
	0, 1, 2, 18, 19, 3, 4, 5, 6, 7, 8, 20, 21, 9, 10,
	11, 12, 13, 14, 22, 23, 15, 16, 17, 28, 25, 26, 24, 27,
}

// prayerOrbIDs are the prayer orb component uids
// (PRAYER_ORB_COMPONENTS, QuickPrayers.ts:136-137:
// "orbs:prayerbutton" and "orbs_osm:prayerbutton"), resolved
// from the cache gamevals at boot and installed through
// SetPrayerOrbIDs. TS resolves them lazily through
// CacheDefinitions.getComponentId and drops unresolvable
// names; with no cache (NoCache mode, unit tests) the list
// stays empty and the orb route is inert — the prayer-book
// button and the setup interface still work.
var prayerOrbIDs []int

// SetPrayerOrbIDs installs the prayer orb component uids.
// Called once at boot by the server wiring; later calls
// replace the list.
func SetPrayerOrbIDs(ids []int) {
	prayerOrbIDs = append([]int(nil), ids...)
}

// isPrayerOrb reports whether uid is a prayer orb component
// (QuickPrayers.isPrayerOrb, QuickPrayers.ts:148-153).
func isPrayerOrb(uid int) bool {
	for _, id := range prayerOrbIDs {
		if id == uid {
			return true
		}
	}
	return false
}

// quickPrayerState is one player's quick-prayer state: the
// selection (QuickPrayers.prayers), the preset-running flag
// (enabled), and the setup-open flag (selectingPrayers).
type quickPrayerState struct {
	selected  [PrayerCount]bool
	enabled   bool
	selecting bool
}

// quickPrayerStateFor returns the player's quick-prayer
// state, allocating it on first use. A nil player yields a
// throwaway state (the prayerStateFor precedent).
func quickPrayerStateFor(p *Player) *quickPrayerState {
	if p == nil {
		return &quickPrayerState{}
	}
	c := p.GetCombat()
	if c.quickPrayers == nil {
		c.quickPrayers = &quickPrayerState{}
	}
	return c.quickPrayers
}

// QuickPrayerSelection returns a copy of the player's
// quick-prayer selection, one entry per prayer id
// (QuickPrayers.getPrayers). The save snapshot writes it
// back through this read.
func QuickPrayerSelection(p *Player) []bool {
	s := quickPrayerStateFor(p)
	out := make([]bool, PrayerCount)
	copy(out, s.selected[:])
	return out
}

// SetQuickPrayerSelection replaces the selection
// (QuickPrayers.setPrayers, QuickPrayers.ts:418-424): the
// input is normalized to PrayerCount entries (missing read
// unselected, extras dropped) and enabled clears. Entry
// application loads the saved selection through here.
func SetQuickPrayerSelection(p *Player, selected []bool) {
	s := quickPrayerStateFor(p)
	s.selected = [PrayerCount]bool{}
	for i := 0; i < PrayerCount && i < len(selected); i++ {
		s.selected[i] = selected[i]
	}
	s.enabled = false
}

// QuickPrayersEnabled reports whether the preset is running
// (QuickPrayers.enabled).
func QuickPrayersEnabled(p *Player) bool {
	return quickPrayerStateFor(p).enabled
}

// BookPrayer returns the prayer a book slot stands for
// (PrayerHandler.bookPrayer, PrayerHandler.ts:46-48): Zeal
// takes Piety's place once unlocked, or where a plugin
// answers the zeal-replaces-piety event.
func BookPrayer(p *Player, prayer int) int {
	if prayer == PrayerPiety && zealReplacesPiety(p) {
		return PrayerZeal
	}
	return prayer
}

// zealReplacesPiety is PrayerHandler.zealReplacesPiety
// (PrayerHandler.ts:89-94).
func zealReplacesPiety(p *Player) bool {
	if p == nil {
		return false
	}
	if v, ok := p.GetAttribute(zealUnlockedAttribute).(bool); ok && v {
		return true
	}
	event := &ZealReplacesPietyEvent{Player: p}
	if p.EmitCustomEvent != nil {
		p.EmitCustomEvent(ZealReplacesPietyEventName, event)
	}
	return event.Replaces
}

// quickPrayerSender is the session surface the setup
// interface sends through: the tab mount, the tab-switch
// script, and the setup flags range. The session implements
// all three (SendTabInterface, DialogueSender's
// SendClientScript/SendInterfaceFlagsRange).
type quickPrayerSender interface {
	SendTabInterface(tabID, interfaceID int)
	SendClientScript(scriptID int, args ...ClientScriptArg)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
}

func (p *Player) quickPrayerSender() quickPrayerSender {
	if p == nil {
		return nil
	}
	sender, _ := p.Session.(quickPrayerSender)
	return sender
}

// selectedPrayerMask is QuickPrayers.selectedPrayerMask
// (QuickPrayers.ts:173-181).
func (s *quickPrayerState) selectedPrayerMask() int {
	selected := 0
	for prayerID, on := range s.selected {
		if on && prayerID < len(quickPrayerSlotByID) {
			selected |= 1 << uint(quickPrayerSlotByID[prayerID])
		}
	}
	return selected
}

// sendChecks is QuickPrayers.sendChecks (:166-171).
func (s *quickPrayerState) sendChecks(p *Player) {
	prayerSendVarbit(p, quickPrayerSelectedVarbit, s.selectedPrayerMask())
}

// sendQuickPrayersState is PacketSender.sendQuickPrayersState
// (PacketSender.ts:389-391).
func sendQuickPrayersState(p *Player, activated bool) {
	value := 0
	if activated {
		value = 1
	}
	prayerSendVarbit(p, quickPrayerStateVarbit, value)
}

// SyncQuickPrayers is QuickPrayers.sync
// (QuickPrayers.ts:291-294): the selection mask, then the
// enabled state. Login bootstrap sends the same pair from
// the save; this is the live-state form.
func SyncQuickPrayers(p *Player) {
	s := quickPrayerStateFor(p)
	s.sendChecks(p)
	sendQuickPrayersState(p, s.enabled)
}

// uncheck is QuickPrayers.uncheck (:190-196): deselect one
// prayer, re-sending the checks when it was selected.
func (s *quickPrayerState) uncheck(p *Player, prayer int) {
	if prayer >= 0 && prayer < PrayerCount && s.selected[prayer] {
		s.selected[prayer] = false
		s.sendChecks(p)
	}
}

// uncheckSelect is QuickPrayers.uncheckSelect (:183-188).
func (s *quickPrayerState) uncheckSelect(p *Player, toDeselect []int, exception int) {
	for _, i := range toDeselect {
		if i == exception {
			continue
		}
		s.uncheck(p, i)
	}
}

// toggleSelection is QuickPrayers.toggle
// (QuickPrayers.ts:198-258): flip one prayer's selection,
// refusing through canUse (msg=true) and clearing the
// conflicting selections per the TS switch. The groups are
// PrayerHandler's DEFENCE/STRENGTH/ATTACK/RANGED/MAGIC/
// OVERHEAD_PRAYERS (combat_prayer.go's prayer*Group vars,
// which carry the same membership).
func (s *quickPrayerState) toggleSelection(p *Player, index int) {
	if index < 0 || index >= PrayerCount {
		return
	}
	if s.selected[index] {
		s.uncheck(p, index)
		return
	}
	if !canUsePrayerFull(p, index, true) {
		s.uncheck(p, index)
		return
	}
	s.selected[index] = true
	s.sendChecks(p)
	switch index {
	case PrayerThickSkin, PrayerRockSkin, PrayerSteelSkin:
		s.uncheckSelect(p, prayerDefenceGroup, index)
	case PrayerBurstOfStrength, PrayerSuperhumanStrength, PrayerUltimateStrength:
		s.uncheckSelect(p, prayerStrengthGroup, index)
		s.uncheckSelect(p, prayerRangedGroup, index)
		s.uncheckSelect(p, prayerMagicGroup, index)
	case PrayerClarityOfThought, PrayerImprovedReflexes, PrayerIncredibleReflexes:
		s.uncheckSelect(p, prayerAttackGroup, index)
		s.uncheckSelect(p, prayerRangedGroup, index)
		s.uncheckSelect(p, prayerMagicGroup, index)
	case PrayerSharpEye, PrayerHawkEye, PrayerEagleEye,
		PrayerMysticWill, PrayerMysticLore, PrayerMysticMight:
		s.uncheckSelect(p, prayerStrengthGroup, index)
		s.uncheckSelect(p, prayerAttackGroup, index)
		s.uncheckSelect(p, prayerRangedGroup, index)
		s.uncheckSelect(p, prayerMagicGroup, index)
	case PrayerChivalry, PrayerPiety, PrayerRigour, PrayerAugury:
		s.uncheckSelect(p, prayerDefenceGroup, index)
		s.uncheckSelect(p, prayerStrengthGroup, index)
		s.uncheckSelect(p, prayerAttackGroup, index)
		s.uncheckSelect(p, prayerRangedGroup, index)
		s.uncheckSelect(p, prayerMagicGroup, index)
	case PrayerProtectFromMagic, PrayerProtectFromMissiles, PrayerProtectFromMelee:
		s.uncheckSelect(p, prayerOverheadGroup, index)
	case PrayerRetribution, PrayerRedemption, PrayerSmite:
		s.uncheckSelect(p, prayerOverheadGroup, index)
	}
}

// checkQuickPrayersActive is QuickPrayers.checkActive
// (QuickPrayers.ts:260-277): while the preset runs, any
// divergence between the active prayers and the book-mapped
// selection turns the preset state off. PrayerHandler calls
// it from deactivatePrayer (:418); Go calls it from
// DeactivatePrayer and from ActivatePrayer's conflict resets
// (TS resetPrayersC deactivates each displaced prayer, which
// checks).
func checkQuickPrayersActive(p *Player) {
	if p == nil {
		return
	}
	s := quickPrayerStateFor(p)
	if !s.enabled {
		return
	}
	expected := make(map[int]bool)
	for prayerID, on := range s.selected {
		if on {
			expected[BookPrayer(p, prayerID)] = true
		}
	}
	for prayerID := 0; prayerID < PrayerCount; prayerID++ {
		if expected[prayerID] != PrayerActive(&p.Mobile, prayerID) {
			s.enabled = false
			sendQuickPrayersState(p, false)
			return
		}
	}
}

// setQuickPrayersEnabledOff is the deactivatePrayers/resetAll
// tail (PrayerHandler.ts:435-436, 457-458): the preset state
// clears and the client is told.
func setQuickPrayersEnabledOff(p *Player) {
	if p == nil {
		return
	}
	quickPrayerStateFor(p).enabled = false
	sendQuickPrayersState(p, false)
}

// openQuickPrayerSetup is QuickPrayers.openSetup
// (QuickPrayers.ts:296-309).
func (s *quickPrayerState) openSetup(p *Player) {
	s.sendChecks(p)
	if sender := p.quickPrayerSender(); sender != nil {
		sender.SendTabInterface(5, quickPrayerTabInterfaceID)
		sender.SendClientScript(tabSwitchScriptID, ClientScriptInt(5))
		sender.SendInterfaceFlagsRange(
			(quickPrayerSetupGroupID<<16)|quickPrayerSetupChildID,
			0, len(quickPrayerSlotByID)-1, 1<<1)
	}
	s.selecting = true
}

// closeQuickPrayerSetup restores the prayer book tab
// (sendTabInterface(5, 5608)) and clears selecting; withTab
// also sends sendTab(5) (the legacy setup-button close).
func (s *quickPrayerState) closeSetup(p *Player, withTab bool) {
	if sender := p.quickPrayerSender(); sender != nil {
		sender.SendTabInterface(5, prayerTabInterfaceID)
		if withTab {
			sender.SendClientScript(tabSwitchScriptID, ClientScriptInt(5))
		}
	}
	s.selecting = false
}

// toggleQuickPrayers is QuickPrayers.toggleQuickPrayers
// (QuickPrayers.ts:311-352).
func (s *quickPrayerState) toggleQuickPrayers(p *Player) {
	if p.Skills().CurrentLevel(SkillPrayer) <= 0 {
		p.SendMessage("You don't have enough Prayer points.")
		return
	}
	if s.enabled {
		// One off synth for the whole preset, then each
		// activation when re-enabled (TS comment :318).
		DeactivatePrayers(&p.Mobile)
		SendSound(p, SoundPrayerTurnOff)
		prayerSendVarbit(p, prayerAllActiveVarbit, 0)
		s.enabled = false
	} else {
		var bookIDs []int
		for prayerID, on := range s.selected {
			if on {
				bookIDs = append(bookIDs, BookPrayer(p, prayerID))
			}
		}
		blocked := -1
		for _, prayerID := range bookIDs {
			if !canUsePrayerFull(p, prayerID, false) {
				blocked = prayerID
				break
			}
		}
		switch {
		case len(bookIDs) == 0:
			p.SendMessage("You have not setup any quick-prayers yet.")
			s.enabled = false
		case blocked >= 0:
			canUsePrayerFull(p, blocked, true)
			s.enabled = false
		default:
			DeactivatePrayers(&p.Mobile)
			prayerSendVarbit(p, prayerAllActiveVarbit, s.selectedPrayerMask())
			for _, prayerID := range bookIDs {
				ActivatePrayer(p, prayerID)
			}
			s.enabled = true
			for _, prayerID := range bookIDs {
				if !PrayerActive(&p.Mobile, prayerID) {
					s.enabled = false
					break
				}
			}
		}
	}
	sendQuickPrayersState(p, s.enabled)
}

// HandleQuickPrayerWidgetAction is
// QuickPrayers.handleWidgetAction (QuickPrayers.ts:354-385):
// the prayer-book quick button, the prayer orb, and the
// setup interface. buttonNum is the click's button number
// (1 left, 2 right); slot/hasSlot carry the setup slot.
// Reports whether the click was claimed.
func HandleQuickPrayerWidgetAction(p *Player, groupID, childID, buttonNum, slot int, hasSlot bool) bool {
	if p == nil {
		return false
	}
	s := quickPrayerStateFor(p)
	if groupID == prayerWidgetGroupID && childID == quickPrayerWidgetChildID {
		if buttonNum == 2 {
			// Set the preset from the currently active
			// prayers (slot-mapped ids only), then sync.
			var selected [PrayerCount]bool
			for prayerID := 0; prayerID < PrayerCount; prayerID++ {
				if PrayerActive(&p.Mobile, prayerID) && prayerID < len(quickPrayerSlotByID) {
					selected[prayerID] = true
				}
			}
			s.selected = selected
			s.enabled = false
			SyncQuickPrayers(p)
		} else {
			s.toggleQuickPrayers(p)
		}
		return true
	}
	if isPrayerOrb((groupID << 16) | childID) {
		if buttonNum == 2 {
			s.openSetup(p)
		} else {
			s.toggleQuickPrayers(p)
		}
		return true
	}
	if groupID == quickPrayerSetupGroupID && childID == quickPrayerSetupChildID && hasSlot {
		prayerID := -1
		for id, prayerSlot := range quickPrayerSlotByID {
			if prayerSlot == slot {
				prayerID = id
				break
			}
		}
		if prayerID == -1 {
			return false
		}
		s.toggleSelection(p, prayerID)
		s.enabled = false
		sendQuickPrayersState(p, false)
		return true
	}
	if groupID == quickPrayerSetupGroupID && childID == quickPrayerSetupDoneChild {
		s.closeSetup(p, false)
		return true
	}
	return false
}

// HandleQuickPrayerButton is QuickPrayers.handleButton
// (QuickPrayers.ts:388-414), the legacy button-id route. TS
// returns true only for the selection range 17202-17230;
// the toggle/setup/confirm buttons act but return false, so
// the click falls through after acting — preserved here.
// Nothing calls handleButton in TS at bfd81e3 (grep: no
// caller in src or plugins), so nothing routes to it in Go
// either; it is ported for completeness and unit-covered.
func HandleQuickPrayerButton(p *Player, button int) bool {
	if p == nil {
		return false
	}
	s := quickPrayerStateFor(p)
	switch button {
	case quickPrayerToggleButton:
		s.toggleQuickPrayers(p)
	case quickPrayerSetupButton:
		if s.selecting {
			s.closeSetup(p, true)
		} else {
			s.openSetup(p)
		}
	case quickPrayerConfirmButton:
		if s.selecting {
			s.closeSetup(p, false)
		}
	}
	if button >= 17202 && button <= 17230 {
		if s.selecting {
			s.toggleSelection(p, button-17202)
		}
		return true
	}
	return false
}

// QuickPrayerSaveEntry is one selection slot in save form:
// the PrayerData fields the save carries per selected prayer
// (persist.QuickPrayer), or Selected false for a null slot.
// The cmd/server snapshot converts these to persist entries;
// game never imports persist.
type QuickPrayerSaveEntry struct {
	Selected    bool
	Requirement int
	ButtonID    int
	ConfigID    int
	DrainEffect int
	Hint        int
	PrayerID    int
	Name        string
}

// QuickPrayerSaveEntries returns the selection as save
// entries, one per prayer id (PlayerSave.fromPlayer:
// quickPrayers = [...player.getQuickPrayers().getPrayers()],
// PlayerSave.ts:808).
func QuickPrayerSaveEntries(p *Player) []QuickPrayerSaveEntry {
	s := quickPrayerStateFor(p)
	out := make([]QuickPrayerSaveEntry, PrayerCount)
	for prayerID, on := range s.selected {
		if !on {
			continue
		}
		row := prayerTable[prayerID]
		out[prayerID] = QuickPrayerSaveEntry{
			Selected:    true,
			Requirement: row.requirement,
			ButtonID:    row.buttonID,
			ConfigID:    row.configID,
			DrainEffect: row.drainEffect,
			Hint:        row.hint,
			PrayerID:    prayerID,
			Name:        row.name,
		}
	}
	return out
}

// PrayerForConfigID resolves a saved quick-prayer entry to
// its prayer id by config id, the hydration key
// (JsonPlayerPersistence.hydrateQuickPrayers/resolvePrayer).
// Reports false for an unknown config id.
func PrayerForConfigID(configID int) (int, bool) {
	for prayerID, row := range prayerTable {
		if row.configID == configID {
			return prayerID, true
		}
	}
	return 0, false
}
