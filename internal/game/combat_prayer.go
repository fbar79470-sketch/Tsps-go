package game

import "strconv"

// Prayer: the combat-facing surface of PrayerHandler.ts (739
// lines). Ported: the 30-prayer state array, activation with
// conflict groups, protection-prayer reads, the head hint, the
// drain loop, the Deadeye / Mystic Vigour upgrades, the
// prayer-book interface layer (CanUsePrayer level gates,
// varbit glow sends, the prayer:activated event, activation
// sounds — phase 52). NOT ported: the quick-prayer selection
// UI (orb + selection runtime — a follow-up; the save shape
// already exists).
// Activation is driven by content/listeners calling
// ActivatePrayer; nothing in core activates a prayer on its
// own. Prayer state is SESSION-ONLY: active prayers are not
// saved (only the quick-prayer selection persists, already
// handled in bootstrap); see the save finding in combat.go.
//
// TS stores the prayer array on Mobile (Mobile.ts
// getPrayerActive, lazy). Go stores it on Combat — the only
// per-Mobile holder available without editing entity.go —
// reached through prayerStateFor. The deviation is invisible
// to callers: every read/write goes through the helpers here.

// Prayer ids (PrayerHandler.ts, Prayer enum order).
const (
	PrayerThickSkin           = 0
	PrayerBurstOfStrength     = 1
	PrayerClarityOfThought    = 2
	PrayerSharpEye            = 3
	PrayerMysticWill          = 4
	PrayerRockSkin            = 5
	PrayerSuperhumanStrength  = 6
	PrayerImprovedReflexes    = 7
	PrayerRapidRestore        = 8
	PrayerRapidHeal           = 9
	PrayerProtectItem         = 10
	PrayerHawkEye             = 11
	PrayerMysticLore          = 12
	PrayerSteelSkin           = 13
	PrayerUltimateStrength    = 14
	PrayerIncredibleReflexes  = 15
	PrayerProtectFromMagic    = 16
	PrayerProtectFromMissiles = 17
	PrayerProtectFromMelee    = 18
	PrayerEagleEye            = 19
	PrayerMysticMight         = 20
	PrayerRetribution         = 21
	PrayerRedemption          = 22
	PrayerSmite               = 23
	PrayerPreserve            = 24
	PrayerChivalry            = 25
	PrayerPiety               = 26
	PrayerRigour              = 27
	PrayerAugury              = 28
	PrayerZeal                = 29
)

// PrayerCount is the size of the prayer array (Prayer.values()
// length, 30).
const PrayerCount = 30

// prayerData is one row of PrayerData (PrayerHandler.ts): the
// level requirement, the drain effect, the button id, and the
// config id. Button/config ids are carried for grounding; Go
// sends no prayer interface packets (milestone 8).
// Name is the prayer's formatted name (PrayerData.getPrayerName,
// PrayerHandler.ts:684-686, derived from the enum key at
// :726-728: capitalizeWords with " of "/" from " lowercased —
// e.g. PROTECT_FROM_MELEE reads "Protect from Melee").
type prayerData struct {
	requirement int
	drainEffect int
	buttonID    int
	configID    int
	hint        int // head-hint value, -1 when none
	name        string
}

var prayerTable = [PrayerCount]prayerData{
	PrayerThickSkin:           {1, 1, 5609, 4104, -1, "Thick Skin"},
	PrayerBurstOfStrength:     {4, 1, 5610, 4105, -1, "Burst of Strength"},
	PrayerClarityOfThought:    {7, 1, 5611, 4106, -1, "Clarity of Thought"},
	PrayerSharpEye:            {8, 1, 19812, 4122, -1, "Sharp Eye"},
	PrayerMysticWill:          {9, 1, 19814, 4123, -1, "Mystic Will"},
	PrayerRockSkin:            {10, 6, 5612, 4107, -1, "Rock Skin"},
	PrayerSuperhumanStrength:  {13, 6, 5613, 4108, -1, "Superhuman Strength"},
	PrayerImprovedReflexes:    {16, 6, 5614, 4109, -1, "Improved Reflexes"},
	PrayerRapidRestore:        {19, 1, 5615, 4110, -1, "Rapid Restore"},
	PrayerRapidHeal:           {22, 2, 5616, 4111, -1, "Rapid Heal"},
	PrayerProtectItem:         {25, 2, 5617, 4112, -1, "Protect Item"},
	PrayerHawkEye:             {26, 6, 19816, 4124, -1, "Hawk Eye"},
	PrayerMysticLore:          {27, 6, 19818, 4125, -1, "Mystic Lore"},
	PrayerSteelSkin:           {28, 12, 5618, 4113, -1, "Steel Skin"},
	PrayerUltimateStrength:    {31, 12, 5619, 4114, -1, "Ultimate Strength"},
	PrayerIncredibleReflexes:  {34, 12, 5620, 4115, -1, "Incredible Reflexes"},
	PrayerProtectFromMagic:    {37, 12, 5621, 4116, 2, "Protect from Magic"},
	PrayerProtectFromMissiles: {40, 12, 5622, 4117, 1, "Protect from Missiles"},
	PrayerProtectFromMelee:    {43, 12, 5623, 4118, 0, "Protect from Melee"},
	PrayerEagleEye:            {44, 12, 19821, 4126, -1, "Eagle Eye"},
	PrayerMysticMight:         {45, 12, 19823, 4127, -1, "Mystic Might"},
	PrayerRetribution:         {46, 3, 683, 4119, 4, "Retribution"},
	PrayerRedemption:          {49, 6, 684, 4120, 5, "Redemption"},
	PrayerSmite:               {52, 18, 685, 4121, 6, "Smite"},
	PrayerPreserve:            {55, 2, 28001, 5466, -1, "Preserve"},
	PrayerChivalry:            {60, 12, 19825, 4128, -1, "Chivalry"},
	PrayerPiety:               {70, 24, 19827, 4129, -1, "Piety"},
	PrayerRigour:              {74, 24, 28004, 5464, -1, "Rigour"},
	PrayerAugury:              {77, 24, 28007, 5465, -1, "Augury"},
	PrayerZeal:                {84, 24, -1, 16577, -1, "Zeal"},
}

// Prayer conflict groups (PrayerHandler.ts): activating a
// prayer resets the other members of its groups. Overhead
// prayers conflict with each other; the stat groups conflict
// within themselves.
var (
	prayerDefenceGroup    = []int{PrayerThickSkin, PrayerRockSkin, PrayerSteelSkin, PrayerChivalry, PrayerPiety, PrayerRigour, PrayerAugury, PrayerZeal}
	prayerStrengthGroup   = []int{PrayerBurstOfStrength, PrayerSuperhumanStrength, PrayerUltimateStrength, PrayerChivalry, PrayerPiety, PrayerZeal}
	prayerAttackGroup     = []int{PrayerClarityOfThought, PrayerImprovedReflexes, PrayerIncredibleReflexes, PrayerChivalry, PrayerPiety, PrayerZeal}
	prayerRangedGroup     = []int{PrayerSharpEye, PrayerHawkEye, PrayerEagleEye, PrayerRigour}
	prayerMagicGroup      = []int{PrayerMysticWill, PrayerMysticLore, PrayerMysticMight, PrayerAugury}
	prayerOverheadGroup   = []int{PrayerProtectFromMagic, PrayerProtectFromMissiles, PrayerProtectFromMelee, PrayerRetribution, PrayerRedemption, PrayerSmite}
	prayerProtectionGroup = []int{PrayerProtectFromMagic, PrayerProtectFromMissiles, PrayerProtectFromMelee}
)

// prayerGroupsFor returns the conflict groups a prayer belongs
// to (PrayerHandler.ts activatePrayer switch). Chivalry/Piety/
// Zeal sit in defence, strength, and attack groups; Rigour in
// defence and ranged; Augury in defence and magic.
func prayerGroupsFor(prayer int) [][]int {
	switch prayer {
	case PrayerThickSkin, PrayerRockSkin, PrayerSteelSkin:
		return [][]int{prayerDefenceGroup}
	case PrayerBurstOfStrength, PrayerSuperhumanStrength, PrayerUltimateStrength:
		return [][]int{prayerStrengthGroup}
	case PrayerClarityOfThought, PrayerImprovedReflexes, PrayerIncredibleReflexes:
		return [][]int{prayerAttackGroup}
	case PrayerSharpEye, PrayerHawkEye, PrayerEagleEye:
		return [][]int{prayerRangedGroup}
	case PrayerMysticWill, PrayerMysticLore, PrayerMysticMight:
		return [][]int{prayerMagicGroup}
	case PrayerChivalry, PrayerPiety, PrayerZeal:
		return [][]int{prayerDefenceGroup, prayerStrengthGroup, prayerAttackGroup}
	case PrayerRigour:
		return [][]int{prayerDefenceGroup, prayerRangedGroup}
	case PrayerAugury:
		return [][]int{prayerDefenceGroup, prayerMagicGroup}
	case PrayerProtectFromMagic, PrayerProtectFromMissiles, PrayerProtectFromMelee,
		PrayerRetribution, PrayerRedemption, PrayerSmite:
		return [][]int{prayerOverheadGroup}
	default:
		return nil
	}
}

// PrayerRunOutMessage is RUN_OUT_MESSAGE (PrayerHandler.ts):
// sent when the drain empties the Prayer level.
const PrayerRunOutMessage = "You have run out of prayer points, you can recharge at an altar."

// PrayerState is one fighter's prayer state: the active array,
// the drain accumulator, and the drain flags (PrayerHandler.ts
// fields on Mobile/Player: prayerActive, pointDrain, draining,
// activatedThisTick).
type PrayerState struct {
	active            [PrayerCount]bool
	pointDrain        float64
	draining          bool
	activatedThisTick bool
}

// prayerStateFor returns the PrayerState for m, allocating it
// on first use (Mobile.ts getPrayerActive lazy shape). Nil
// Mobile yields a throwaway state (reads false, writes lost);
// callers that need persistence pass a real Mobile.
func prayerStateFor(m *Mobile) *PrayerState {
	if m == nil {
		return &PrayerState{}
	}
	c := m.GetCombat()
	if c.prayer == nil {
		c.prayer = &PrayerState{}
	}
	return c.prayer
}

// PrayerActive reports whether prayer is active for m
// (PrayerHandler.isActivated). Out-of-range ids answer false.
func PrayerActive(m *Mobile, prayer int) bool {
	if prayer < 0 || prayer >= PrayerCount {
		return false
	}
	return prayerStateFor(m).active[prayer]
}

// ProtectingPrayer returns the protection prayer id for a
// combat type (PrayerHandler.getProtectingPrayer): MELEE -> 18,
// MAGIC -> 16, RANGED -> 17. TS throws for other types; Go has
// only the three.
func ProtectingPrayer(t CombatType) int {
	switch t {
	case CombatTypeMagic:
		return PrayerProtectFromMagic
	case CombatTypeRanged:
		return PrayerProtectFromMissiles
	default:
		return PrayerProtectFromMelee
	}
}

// IsProtectingAgainst reports whether m has the protection
// prayer for combat type t active.
func IsProtectingAgainst(m *Mobile, t CombatType) bool {
	return PrayerActive(m, ProtectingPrayer(t))
}

// HeadHint returns the overhead-prayer head hint for m
// (PrayerHandler.getHeadHint): melee 0, missiles 1, magic 2,
// retribution 3, smite 4, redemption 5, else -1. The check
// order is the TS order; conflicts keep at most one overhead
// prayer active.
func HeadHint(m *Mobile) int {
	s := prayerStateFor(m)
	switch {
	case s.active[PrayerProtectFromMelee]:
		return 0
	case s.active[PrayerProtectFromMissiles]:
		return 1
	case s.active[PrayerProtectFromMagic]:
		return 2
	case s.active[PrayerRetribution]:
		return 3
	case s.active[PrayerSmite]:
		return 4
	case s.active[PrayerRedemption]:
		return 5
	default:
		return -1
	}
}

// IsDeadeye reports whether m has the Deadeye upgrade: Eagle
// Eye active and the prayer:deadeye-unlocked attribute strictly
// true (PrayerHandler.ts Deadeye handling; varbit 16090, level
// 62 — the varbit send is milestone 8).
func IsDeadeye(m *Mobile) bool {
	return PrayerActive(m, PrayerEagleEye) && m != nil && m.GetAttribute("prayer:deadeye-unlocked") == true
}

// IsMysticVigour reports whether m has the Mystic Vigour
// upgrade: Mystic Might active and the
// prayer:mystic-vigour-unlocked attribute strictly true
// (varbit 16091, level 63).
func IsMysticVigour(m *Mobile) bool {
	return PrayerActive(m, PrayerMysticMight) && m != nil && m.GetAttribute("prayer:mystic-vigour-unlocked") == true
}

// isProtectionPrayer reports whether prayer is one of the
// three protection prayers (16/17/18).
func isProtectionPrayer(prayer int) bool {
	return prayer == PrayerProtectFromMagic || prayer == PrayerProtectFromMissiles || prayer == PrayerProtectFromMelee
}

// prayerUpgrade is one learnt-upgrade row (PrayerHandler.ts
// UPGRADES, :59-65): the prayer slot it stands for, the
// attribute that records the scroll read, the upgrade's own
// varbit, the Prayer level the upgrade needs, and its name.
type prayerUpgrade struct {
	attribute string
	varbit    int
	level     int
	name      string
}

// prayerUpgrades maps a prayer slot to its upgrade, when it
// has one: Eagle Eye stands for Deadeye (varbit 16090,
// level 62), Mystic Might for Mystic Vigour (varbit 16091,
// level 63).
var prayerUpgrades = map[int]prayerUpgrade{
	PrayerEagleEye:    {attribute: "prayer:deadeye-unlocked", varbit: 16090, level: 62, name: "Deadeye"},
	PrayerMysticMight: {attribute: "prayer:mystic-vigour-unlocked", varbit: 16091, level: 63, name: "Mystic Vigour"},
}

// prayerUpgradeLearnt reports whether player has learnt the
// upgrade for prayer: the upgrade row exists and its
// attribute is strictly true (PrayerHandler.upgradeOf,
// PrayerHandler.ts:68-72). A prayer with no upgrade row, or
// an unlearnt upgrade, answers false.
func prayerUpgradeLearnt(player *Player, prayer int) (prayerUpgrade, bool) {
	up, ok := prayerUpgrades[prayer]
	if !ok || player == nil {
		return prayerUpgrade{}, false
	}
	if player.GetAttribute(up.attribute) != true {
		return prayerUpgrade{}, false
	}
	return up, true
}

// prayerVarbitSender is the optional SessionPort extension
// for varbit sends (PacketSender.sendVarbit), following the
// bankSendVarbit precedent (bankstate.go): the session
// implements SendVarbit, a session-less player drops the
// send.
type prayerVarbitSender interface {
	SendVarbit(id, value int)
}

// prayerSendVarbit sends one varbit through the player's
// session, or drops it when the player is nil or the session
// does not implement the extension.
func prayerSendVarbit(p *Player, id, value int) {
	if p == nil {
		return
	}
	if sender, ok := p.Session.(prayerVarbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

// SendVarbit sends one varbit to player through the
// session, or drops it when the player is nil or the session
// does not implement the extension. It is the exported form
// of prayerSendVarbit, for the widget-action prayer branch
// (which sends the glow-off varbit on a canUse refusal —
// see CanUsePrayer).
func SendVarbit(p *Player, id, value int) {
	prayerSendVarbit(p, id, value)
}

// PrayerConfigID returns the config (varbit) id that lights
// a prayer's glow, or -1 for an out-of-range prayer
// (PrayerData.configId, PrayerHandler.ts:600-630).
func PrayerConfigID(prayer int) int {
	if prayer < 0 || prayer >= PrayerCount {
		return -1
	}
	return prayerTable[prayer].configID
}

// PrayerName returns a prayer's formatted name
// (PrayerData.getPrayerName, PrayerHandler.ts:684-686:
// "Protect from Melee", "Rigour"), or "" for an
// out-of-range prayer. Content refusal messages name
// prayers through it (e.g. the King's Ransom lock line)
// without restating the table.
func PrayerName(prayer int) string {
	if prayer < 0 || prayer >= PrayerCount {
		return ""
	}
	return prayerTable[prayer].name
}

// SyncPrayerUpgrade lights a learnt upgrade's own varbit
// when its slot prayer is already on
// (PrayerHandler.syncUpgrade, PrayerHandler.ts:85-89):
// Deadeye's 16090 over Eagle Eye, Mystic Vigour's 16091
// over Mystic Might. It sends 1 only when the upgrade is
// learnt and the slot is active; an unlearnt upgrade, an
// inactive slot, and a prayer with no upgrade row send
// nothing (the deactivate path already sent 0 —
// prayerGlowOff). The upgrade varbit ids stay unexported:
// content syncs through this helper after a scroll learn
// or a login unlock sync.
func SyncPrayerUpgrade(player *Player, prayer int) {
	if player == nil {
		return
	}
	up, ok := prayerUpgradeLearnt(player, prayer)
	if !ok {
		return
	}
	if PrayerActive(&player.Mobile, prayer) {
		prayerSendVarbit(player, up.varbit, 1)
	}
}

// PrayerForButton maps a prayer-book button (child) id to its
// prayer, reporting whether the button is a prayer button at
// all (PrayerData.actionButton, built from the same button
// ids — PrayerHandler.ts:31-36, NetworkBuilder.ts:1033).
// Zeal has no button (buttonId -1) and never maps.
func PrayerForButton(buttonID int) (int, bool) {
	if buttonID < 0 {
		return 0, false
	}
	for prayer, row := range prayerTable {
		if row.buttonID == buttonID {
			return prayer, true
		}
	}
	return 0, false
}

// prayerGlowOff sends the glow-off varbits for prayer: its
// config id, plus the upgrade varbit when the upgrade is
// learnt (PrayerHandler.deactivatePrayer,
// PrayerHandler.ts:401-418, which sends both 0).
func prayerGlowOff(player *Player, prayer int) {
	if prayer < 0 || prayer >= PrayerCount {
		return
	}
	prayerSendVarbit(player, prayerTable[prayer].configID, 0)
	if up, ok := prayerUpgradeLearnt(player, prayer); ok {
		prayerSendVarbit(player, up.varbit, 0)
	}
}

// prayerGlowOn sends the glow-on varbits for prayer: its
// config id 1, plus the upgrade varbit 1 when the upgrade is
// learnt and the slot is on (PrayerHandler.activatePrayer +
// syncUpgrade, PrayerHandler.ts:85-89, 285-286).
func prayerGlowOn(player *Player, prayer int) {
	if prayer < 0 || prayer >= PrayerCount {
		return
	}
	prayerSendVarbit(player, prayerTable[prayer].configID, 1)
	if up, ok := prayerUpgradeLearnt(player, prayer); ok {
		prayerSendVarbit(player, up.varbit, 1)
	}
}

// prayerActivationSound returns the sound an activation
// plays for prayer, or the zero Sound when none plays
// (PrayerHandler.getActivationSound,
// PrayerHandler.ts:135-171). Zeal has no activation sound
// (the default case returns null); Preserve reuses Rapid
// Restore's sound; Sharp Eye / Rigour share the Sharp Eye
// sound and Mystic Will / Augury share Mystic Will's.
func prayerActivationSound(prayer int) Sound {
	switch prayer {
	case PrayerThickSkin:
		return SoundPrayerThickSkin
	case PrayerBurstOfStrength:
		return SoundPrayerBurstOfStrength
	case PrayerClarityOfThought:
		return SoundPrayerClarityOfThought
	case PrayerRockSkin:
		return SoundPrayerRockSkin
	case PrayerSuperhumanStrength:
		return SoundPrayerSuperhumanStrength
	case PrayerImprovedReflexes:
		return SoundPrayerImprovedReflexes
	case PrayerRapidRestore, PrayerPreserve:
		return SoundPrayerRapidRestore
	case PrayerRapidHeal:
		return SoundPrayerRapidHeal
	case PrayerSteelSkin:
		return SoundPrayerSteelSkin
	case PrayerUltimateStrength:
		return SoundPrayerUltimateStrength
	case PrayerIncredibleReflexes:
		return SoundPrayerIncredibleReflexes
	case PrayerProtectFromMagic:
		return SoundPrayerProtectMagic
	case PrayerProtectFromMissiles:
		return SoundPrayerProtectRange
	case PrayerProtectFromMelee:
		return SoundPrayerProtectMelee
	case PrayerSharpEye, PrayerRigour:
		return SoundPrayerSharpEye
	case PrayerMysticWill, PrayerAugury:
		return SoundPrayerMysticWill
	case PrayerProtectItem:
		return SoundPrayerProtectItem
	case PrayerHawkEye:
		return SoundPrayerHawkEye
	case PrayerMysticLore:
		return SoundPrayerMysticLore
	case PrayerEagleEye:
		return SoundPrayerEagleEye
	case PrayerMysticMight:
		return SoundPrayerMysticMight
	case PrayerRetribution:
		return SoundPrayerRetribution
	case PrayerRedemption:
		return SoundPrayerRedemption
	case PrayerSmite:
		return SoundPrayerSmite
	case PrayerChivalry:
		return SoundPrayerChivalry
	case PrayerPiety:
		return SoundPrayerPiety
	default:
		return Sound{}
	}
}

// PrayerActivatedEventName is the custom event emitted after
// a prayer activates (PrayerHandler.ts:294).
const PrayerActivatedEventName = "prayer:activated"

// PrayerActivatedEvent is the payload of the
// prayer:activated custom event (PrayerHandler.ts:294):
// the player and the prayer id.
type PrayerActivatedEvent struct {
	Player   *Player
	PrayerID int
}

// prayerDisabledDefaultMessage is the refusal
// emitPrayerDisabled returns when a hook disables a prayer
// without giving a message (PluginManager.ts:1693). The
// hub emit already defaults an empty message; the game
// gate re-defaults so the seam contract holds for any
// Hooks.PrayerDisabled implementation, wired or direct.
const prayerDisabledDefaultMessage = "You cannot use that prayer here."

// prayerDisabledGate consults Hooks.PrayerDisabled (the
// onPrayerDisabled gate, PrayerHandler.ts:322): disabled
// true refuses the prayer, with the refusal message
// (defaulted when the hook gave none) and whether it
// shows in a statement dialogue. A nil hook disables
// nothing.
func prayerDisabledGate(player *Player, prayer int) (disabled bool, message string, messageBox bool) {
	if Hooks.PrayerDisabled == nil {
		return false, "", false
	}
	disabled, message, messageBox = Hooks.PrayerDisabled(player, prayer)
	if disabled && message == "" {
		message = prayerDisabledDefaultMessage
	}
	return disabled, message, messageBox
}

// prayerMessageBox shows a prayer refusal in the chatbox's
// messagebox (PrayerHandler.messageBox,
// PrayerHandler.ts:312-318): a one-entry statement chain
// through the dialogue manager, so "Click here to
// continue" closes it. A player with no dialogue manager
// (a zero-value Player) drops the box.
func prayerMessageBox(player *Player, text string) {
	if player == nil {
		return
	}
	if dm := player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(NewDialogueChainBuilder().Add(NewStatementDialogue(0, text)))
	}
}

// CanUsePrayer reports whether player may use prayer,
// returning the refusal message for the widget branch to
// send ("" when the refusal carries no message). It ports
// the canUse checks the widget branch needs
// (PrayerHandler.canUse, PrayerHandler.ts:320-399), in TS
// order: FIRST the onPrayerDisabled gate (the lock
// refusal beats every level refusal, :322-329), then the
// Prayer level requirement, the Deadeye 62 / Mystic
// Vigour 63 upgrade levels, Chivalry Defence 65, Piety /
// Rigour / Augury Defence 70, and Protect Item with a red
// skull. The prayer-block and duel checks live in
// ActivatePrayer and are NOT duplicated here. Levels are
// max levels (TS getMaxLevel). On refusal the caller sends
// the message and sendVarbit(configId, 0) (TS canUse with
// msg=true); a messageBox refusal is the one exception —
// CanUsePrayer opens the statement dialogue itself and
// returns "", so the caller sends only the glow-off
// varbit and never also a chat line. The Protect Item +
// red skull refusal is silent (the statement dialogue is
// commented out in TS, :379), so it returns an empty
// refusal string.
func CanUsePrayer(player *Player, prayer int) (bool, string) {
	if player == nil || prayer < 0 || prayer >= PrayerCount {
		return false, ""
	}
	if refused, message, messageBox := prayerUseRefusal(player, prayer, false); refused {
		if messageBox {
			prayerMessageBox(player, message)
			return false, ""
		}
		return false, message
	}
	return true, ""
}

// prayerUseRefusal runs the PrayerHandler.canUse checks in
// TS order (PrayerHandler.ts:320-399), returning the refusal
// without sending anything: the onPrayerDisabled gate, the
// level requirements, Protect Item with a red skull (silent:
// empty message), and — when includeBlockDuel — the
// protection-prayer block and the duel NO_PRAYER rule
// (silent). CanUsePrayer is the widget branch's level-half
// form; canUsePrayerFull is the whole check with TS's msg
// sends, for Quick Prayers.
func prayerUseRefusal(player *Player, prayer int, includeBlockDuel bool) (refused bool, message string, messageBox bool) {
	if disabled, msg, box := prayerDisabledGate(player, prayer); disabled {
		return true, msg, box
	}
	skills := player.Skills()
	row := prayerTable[prayer]
	if skills.MaxLevel(SkillPrayer) < row.requirement {
		return true, "You need a Prayer level of at least " + strconv.Itoa(row.requirement) + " to use " + row.name + ".", false
	}
	if up, ok := prayerUpgradeLearnt(player, prayer); ok && skills.MaxLevel(SkillPrayer) < up.level {
		return true, "You need a Prayer level of at least " + strconv.Itoa(up.level) + " to use " + up.name + ".", false
	}
	if prayer == PrayerChivalry && skills.MaxLevel(SkillDefence) < 65 {
		return true, "You need a Defence level of at least 65 to use Chivalry.", false
	}
	if prayer == PrayerPiety && skills.MaxLevel(SkillDefence) < 70 {
		return true, "You need a Defence level of at least 70 to use Piety.", false
	}
	if (prayer == PrayerRigour || prayer == PrayerAugury) && skills.MaxLevel(SkillDefence) < 70 {
		return true, "You need a Defence level of at least 70 to use that prayer.", false
	}
	if prayer == PrayerProtectItem && player.IsSkulled() && player.SkullType() == SkullTypeRed {
		return true, "", false
	}
	if includeBlockDuel {
		if isProtectionPrayer(prayer) && !player.GetCombat().PrayerBlockFinished() {
			return true, "You have been disabled and can no longer use protection prayers.", false
		}
		if dueling := player.Dueling(); dueling.InDuel() && dueling.RuleSet(DuelRuleNoPrayer) {
			return true, "", false
		}
	}
	return false, "", false
}

// canUsePrayerFull is PrayerHandler.canUse whole
// (PrayerHandler.ts:320-399): with msg, a refusal sends the
// glow-off varbit first, then the message (chat, or the
// statement dialogue when messageBox; silent refusals send
// only the varbit). Quick Prayers consults it for selection
// toggles and the preset's blocked check.
func canUsePrayerFull(player *Player, prayer int, msg bool) bool {
	if player == nil || prayer < 0 || prayer >= PrayerCount {
		return false
	}
	refused, message, messageBox := prayerUseRefusal(player, prayer, true)
	if !refused {
		return true
	}
	if msg {
		prayerSendVarbit(player, prayerTable[prayer].configID, 0)
		if messageBox {
			prayerMessageBox(player, message)
		} else if message != "" {
			player.SendMessage(message)
		}
	}
	return false
}

// ActivatePrayer activates prayer for player
// (PrayerHandler.activatePrayer): the conflict groups reset,
// the drain starts, and the head hint updates. It returns
// false (with a message) when the prayer is disabled by
// content, when a protection prayer is blocked by the prayer
// block, or when the player has no Prayer points. The
// onPrayerDisabled gate is consulted here as well as in
// CanUsePrayer: direct content callers reach ActivatePrayer
// without the widget branch's CanUsePrayer first, and TS
// reaches canUse from activatePrayer itself
// (PrayerHandler.ts:222-224). The widget path therefore
// consults the gate twice (once per function); the gate is
// a pure query, so the second consult only re-answers. The
// per-prayer LEVEL requirements in TS canUse (Prayer level,
// and Defence 70 for some prayers) are NOT checked here —
// they are enforced by the interface layer (CanUsePrayer,
// phase 52), which the widget branch calls first. On
// activation the varbit glow lights (config id 1, plus the
// upgrade varbit 1 when the upgrade is learnt), the
// activation sound plays, and the prayer:activated event
// fires (PrayerHandler.ts:285-294). On refusal the glow
// goes off (TS canUse with msg=true sends varbit 0), a
// disabled refusal then shows its message (chat, or the
// statement dialogue when messageBox — TS order: varbit
// first, then the message, :326-328), and the no-points
// refusal also plays PRAYER_INSUFFICIENT
// (PrayerHandler.ts:218-222). Player-only: the function
// takes a *Player, so NPC paths never send varbits or
// sounds. The conflict reset sends the displaced prayers'
// glow off silently (resetPrayersC → deactivatePrayer
// audible=false, PrayerHandler.ts:566-571).
func ActivatePrayer(player *Player, prayer int) bool {
	if player == nil || prayer < 0 || prayer >= PrayerCount {
		return false
	}
	if disabled, message, messageBox := prayerDisabledGate(player, prayer); disabled {
		prayerGlowOff(player, prayer)
		if messageBox {
			prayerMessageBox(player, message)
		} else {
			player.SendMessage(message)
		}
		return false
	}
	// PrayerHandler.canUse: while the prayer block (from
	// Sever / disableProtectionPrayers) is active, protection
	// prayers cannot activate.
	if isProtectionPrayer(prayer) && !player.GetCombat().PrayerBlockFinished() {
		player.SendMessage("You have been disabled and can no longer use protection prayers.")
		prayerGlowOff(player, prayer)
		return false
	}
	if player.Skills().CurrentLevel(SkillPrayer) <= 0 {
		prayerGlowOff(player, prayer)
		player.SendMessage("You do not have enough Prayer points.")
		SendSound(player, SoundPrayerInsufficient)
		return false
	}
	// PrayerHandler.canUse, last check (PrayerHandler.ts:391-397):
	// in a duel with the NO_PRAYER rule, no prayer activates.
	// TS sends only the varbit glow (interface layer, not
	// ported) and a commented-out statement dialogue (not
	// ported), so the refusal is silent here.
	if dueling := player.Dueling(); dueling.InDuel() && dueling.RuleSet(DuelRuleNoPrayer) {
		prayerGlowOff(player, prayer)
		return false
	}
	s := prayerStateFor(&player.Mobile)
	for _, group := range prayerGroupsFor(prayer) {
		for _, other := range group {
			if other != prayer && s.active[other] {
				prayerGlowOff(player, other)
				s.active[other] = false
				// TS resetPrayersC deactivates through
				// deactivatePrayer, which checks the
				// quick-prayer preset (PrayerHandler.ts:418).
				checkQuickPrayersActive(player)
			}
		}
	}
	s.active[prayer] = true
	s.activatedThisTick = true
	s.draining = true
	prayerGlowOn(player, prayer)
	if sound := prayerActivationSound(prayer); sound.ID() > 0 {
		SendSound(player, sound)
	}
	if player.EmitCustomEvent != nil {
		player.EmitCustomEvent(PrayerActivatedEventName, &PrayerActivatedEvent{Player: player, PrayerID: prayer})
	}
	syncPrayerHeadHint(player)
	return true
}

// TogglePrayer toggles one prayer for player
// (PrayerHandler.togglePrayer, PrayerHandler.ts:31-36): an
// active prayer deactivates, an inactive one activates. The
// TS form takes a button child id and maps it to a prayer id
// through the prayer-book interface data; this port takes the
// prayer id directly (the button mapping is interface
// runtime, milestone 8).
func TogglePrayer(player *Player, prayer int) bool {
	if player == nil || prayer < 0 || prayer >= PrayerCount {
		return false
	}
	if PrayerActive(&player.Mobile, prayer) {
		DeactivatePrayer(player, prayer)
		return true
	}
	return ActivatePrayer(player, prayer)
}

// DeactivatePrayer deactivates one prayer for player
// (PrayerHandler.deactivatePrayer, PrayerHandler.ts:401-418),
// updating the head hint. A prayer that is not active is a
// no-op (TS returns early). Deactivation sends both varbits
// 0 and plays PRAYER_TURN_OFF (audible by default). When no
// prayer remains active the drain stops.
func DeactivatePrayer(player *Player, prayer int) {
	if player == nil || prayer < 0 || prayer >= PrayerCount {
		return
	}
	s := prayerStateFor(&player.Mobile)
	if !s.active[prayer] {
		return
	}
	s.active[prayer] = false
	prayerGlowOff(player, prayer)
	SendSound(player, SoundPrayerTurnOff)
	if !s.anyActive() {
		s.stopDrain()
	}
	syncPrayerHeadHint(player)
	// PrayerHandler.deactivatePrayer checks the quick-prayer
	// preset (PrayerHandler.ts:418).
	checkQuickPrayersActive(player)
}

// DeactivatePrayers deactivates every prayer for m
// (PrayerHandler.deactivatePrayers / resetPrayer), stopping
// the drain. Used by death, disableProtectionPrayers, and the
// drain-empty path. The glow goes off for every prayer that
// was active (resetAll, PrayerHandler.ts:443-459); no sound
// plays (TS deactivatePrayers(player, false) at the drain /
// death call sites, :508).
func DeactivatePrayers(m *Mobile) {
	if m == nil {
		return
	}
	s := prayerStateFor(m)
	var player *Player
	if p := combatantFor(m).Player(); p != nil {
		player = p
	}
	for i := range s.active {
		if s.active[i] {
			s.active[i] = false
			prayerGlowOff(player, i)
		}
	}
	s.stopDrain()
	if player != nil {
		syncPrayerHeadHint(player)
		// deactivatePrayers clears the quick-prayer preset
		// state (PrayerHandler.ts:435-436).
		setQuickPrayersEnabledOff(player)
	}
}

// DeactivateProtectionPrayers resets only the three protection
// prayers (PrayerHandler.resetProtectionPrayers, used by
// disableProtectionPrayers). The glow goes off for every
// protection prayer that was active; no sound plays.
func DeactivateProtectionPrayers(m *Mobile) {
	if m == nil {
		return
	}
	s := prayerStateFor(m)
	var player *Player
	if pl := combatantFor(m).Player(); pl != nil {
		player = pl
	}
	for _, p := range prayerProtectionGroup {
		if s.active[p] {
			s.active[p] = false
			prayerGlowOff(player, p)
		}
	}
	if !s.anyActive() {
		s.stopDrain()
	}
	if player != nil {
		syncPrayerHeadHint(player)
	}
}

func (s *PrayerState) anyActive() bool {
	for _, a := range s.active {
		if a {
			return true
		}
	}
	return false
}

func (s *PrayerState) stopDrain() {
	s.draining = false
	s.pointDrain = 0
}

// ResetPrayerDrain resets the drain accumulator to 0
// (PrayerHandler.ts setPrayerPointDrain(0), called by
// handlePrayerAltar after recharging at an altar: "praying at an
// altar resets the timer on Prayer point draining effects", Wiki:
// Prayer). The drain loop itself keeps running while prayers are
// active — only the accumulated fraction is cleared.
func ResetPrayerDrain(player *Player) {
	if player == nil {
		return
	}
	prayerStateFor(&player.Mobile).pointDrain = 0
}

// StartDrain starts the drain loop (PrayerHandler.startDrain).
// ActivatePrayer calls it implicitly; content that sets prayer
// state directly calls it explicitly.
func StartDrain(m *Mobile) {
	if m == nil {
		return
	}
	prayerStateFor(m).draining = true
}

// ProcessDrain runs one drain tick for player
// (PrayerHandler.processDrain, called from the player turn):
// the activation tick is free; an empty Prayer level
// deactivates everything with the run-out message; otherwise
// the active drain effects accumulate against the resistance
// (60 + 2 x prayer bonus, minimum 1) and whole points are
// subtracted. The coordinator wires this into Player.Process
// (player.go is owned by other work — see the report). NPCs
// never drain: TS drains players only.
func ProcessDrain(player *Player) {
	if player == nil {
		return
	}
	s := prayerStateFor(&player.Mobile)
	if !s.draining {
		return
	}
	if s.activatedThisTick {
		// The tick a prayer is activated is free
		// (PrayerHandler.ts: the activated-this-tick consume).
		s.activatedThisTick = false
		return
	}
	skills := player.Skills()
	if skills.CurrentLevel(SkillPrayer) <= 0 {
		DeactivatePrayers(&player.Mobile)
		player.SendMessage(PrayerRunOutMessage)
		return
	}
	drainEffect := 0
	for i, active := range s.active {
		if active {
			drainEffect += prayerTable[i].drainEffect
		}
	}
	if combatantFor(&player.Mobile).Hitpoints() <= 0 || drainEffect <= 0 {
		s.stopDrain()
		return
	}
	// Resistance: max(1, 60 + 2 x prayer bonus)
	// (PrayerHandler.ts processDrain).
	resistance := 60 + 2*combatantFor(&player.Mobile).OtherBonus(OtherBonusPrayer)
	if resistance < 1 {
		resistance = 1
	}
	// Plugin drain-rate modifiers are identity in Go (no
	// hook field: the rate event is content-only).
	s.pointDrain += float64(drainEffect)
	threshold := int(s.pointDrain/float64(resistance) + 1e-9)
	if threshold >= 1 {
		skills.DecreaseCurrentLevel(SkillPrayer, threshold, 0)
		s.pointDrain -= float64(threshold * resistance)
		if s.pointDrain < 0 {
			s.pointDrain = 0
		}
	}
}

// DrainPrayer subtracts amount Prayer levels directly
// (PrayerHandler.drainPrayer, used by Smite): floored at 0,
// no drain-loop interaction.
func DrainPrayer(player *Player, amount int) {
	if player == nil || amount <= 0 {
		return
	}
	player.Skills().DecreaseCurrentLevel(SkillPrayer, amount, 0)
}

// syncPrayerHeadHint pushes the head hint into the player's
// appearance (PrayerHandler.ts: the appearance head hint is
// how overhead prayers reach the client). Appearance exists
// for every player; a nil appearance is tolerated.
func syncPrayerHeadHint(player *Player) {
	if player == nil {
		return
	}
	if app := player.Appearance(); app != nil {
		app.SetHeadHint(HeadHint(&player.Mobile))
	}
}
