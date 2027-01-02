package interfaces

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// BankPin (BankPin.plugin.js + bankpin/): settings, keypad,
// bank lock, guard. Fail-closed without cache definitions:
// the interfaces/components resolve by gameval name, and an
// unresolved PIN screen never opens (the bank lock still
// denies, so a set PIN cannot be bypassed by missing defs).

type bankPinData struct {
	Interfaces map[string]string         `json:"interfaces"`
	Components map[string]map[string]any `json:"components"`
	Keypad     struct {
		BankTitle     string `json:"bankTitle"`
		SettingsTitle string `json:"settingsTitle"`
		Instruction   string `json:"instruction"`
		Again         string `json:"again"`
	} `json:"keypad"`
	GuardTitles         map[string]string `json:"guardTitles"`
	GuardShops          map[string]string `json:"guardShops"`
	Delays              []int             `json:"delays"`
	DefaultDelay        int               `json:"defaultDelay"`
	Lockout             map[string]int    `json:"lockout"`
	OfflineGraceMinutes int               `json:"offlineGraceMinutes"`
	Texts               map[string]string `json:"texts"`
	Messages            map[string]string `json:"messages"`
}

var pinData bankPinData
var pinDataOK = decodeData(bankPinJSON, &pinData)

const (
	pinHashAttr        = "bank-pin:hash"
	pinPendingHashAttr = "bank-pin:pending-hash"
	pinPendingAtAttr   = "bank-pin:pending-at"
	pinDeleteAtAttr    = "bank-pin:delete-at"
	pinDelayAttr       = "bank-pin:delay-days"
	pinStayAttr        = "bank-pin:stay-unlocked"
	pinFailuresAttr    = "bank-pin:failures"
	pinLockedUntilAttr = "bank-pin:locked-until"
	pinLogoutAtAttr    = "bank-pin:logout-at"
)

const msPerDay = 24 * 60 * 60 * 1000

var (
	pinUnlocked   = map[*game.Player]bool{}
	pinKeypadOpen = map[*game.Player]*pinKeypad{}
	pinConfirming = map[*game.Player]bool{}
	// pinClock is Date.now; tests replace it.
	pinClock = nowMillis
)

type pinKeypad struct {
	onPin       func(string)
	onForgotten func()
}

func pinGet(p *game.Player, key string) any { return p.GetAttribute(key) }
func pinSet(p *game.Player, key string, value any) {
	p.SetAttribute(key, value)
}

func pinAttrInt(p *game.Player, key string) int64 {
	switch n := pinGet(p, key).(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return 0
}

func pinHash(p *game.Player, pin string) string {
	sum := sha256.Sum256([]byte("bank-pin:" + strings.ToLower(p.Username) + ":" + pin))
	return hex.EncodeToString(sum[:])
}

func pinDelayDays(p *game.Player) int {
	days := int(pinAttrInt(p, pinDelayAttr))
	for _, delay := range pinData.Delays {
		if delay == days {
			return days
		}
	}
	return pinData.DefaultDelay
}

func pinFill(text string, values map[string]any) string {
	for key, value := range values {
		text = strings.ReplaceAll(text, "["+key+"]", fmt.Sprint(value))
	}
	return text
}

func pinSettle(p *game.Player) {
	if pendingAt := pinAttrInt(p, pinPendingAtAttr); pendingAt != 0 && pinClock() >= pendingAt {
		pinSet(p, pinHashAttr, pinGet(p, pinPendingHashAttr))
		pinSet(p, pinPendingHashAttr, "")
		pinSet(p, pinPendingAtAttr, 0)
		p.SendMessage(pinData.Messages["active"])
	}
	if deleteAt := pinAttrInt(p, pinDeleteAtAttr); deleteAt != 0 && pinClock() >= deleteAt {
		pinSet(p, pinHashAttr, "")
		pinSet(p, pinDeleteAtAttr, 0)
		shared.mu.Lock()
		delete(pinUnlocked, p)
		shared.mu.Unlock()
		p.SendMessage(pinData.Messages["removed"])
	}
}

func pinHas(p *game.Player) bool {
	hash, _ := pinGet(p, pinHashAttr).(string)
	return hash != ""
}
func pinPending(p *game.Player) bool    { return pinAttrInt(p, pinPendingAtAttr) > 0 }
func pinPendingDel(p *game.Player) bool { return pinAttrInt(p, pinDeleteAtAttr) > 0 }
func pinIsUnlocked(p *game.Player) bool {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	return pinUnlocked[p]
}
func pinUnlock(p *game.Player) {
	shared.mu.Lock()
	pinUnlocked[p] = true
	shared.mu.Unlock()
}
func pinLock(p *game.Player) {
	shared.mu.Lock()
	delete(pinUnlocked, p)
	shared.mu.Unlock()
}

// pinIDs resolves the settings/keypad groups and component
// uids from the cache; ok=false fail-closed.
func pinIDs() (groups map[string]int, uids map[string]map[string]int, ok bool) {
	if !pinDataOK {
		return nil, nil, false
	}
	shared.mu.Lock()
	defs := shared.defs
	shared.mu.Unlock()
	if defs == nil {
		return nil, nil, false
	}
	groups = map[string]int{}
	for key, name := range pinData.Interfaces {
		id, found, err := defs.GetInterfaceId(name)
		if err != nil || !found {
			return nil, nil, false
		}
		groups[key] = id
	}
	uids = map[string]map[string]int{}
	for key, refs := range pinData.Components {
		uids[key] = map[string]int{}
		for name, ref := range refs {
			if child, isNumber := ref.(float64); isNumber {
				uids[key][name] = (groups[key] << 16) | int(child)
				continue
			}
			refName, _ := ref.(string)
			uid, found, err := defs.GetComponentId(pinData.Interfaces[key] + ":" + refName)
			if err != nil || !found {
				return nil, nil, false
			}
			uids[key][name] = uid
		}
	}
	return groups, uids, true
}

func pinLockedSeconds(p *game.Player) int {
	until := pinAttrInt(p, pinLockedUntilAttr)
	seconds := int(math.Ceil(float64(until-pinClock()) / 1000))
	if seconds < 0 {
		return 0
	}
	return seconds
}

// pinShowKeypad opens the keypad (Keypad.show).
func pinShowKeypad(p *game.Player, title string, onPin func(string), onForgotten func(), instruction string) bool {
	if seconds := pinLockedSeconds(p); seconds > 0 {
		p.SendMessage(pinFill(pinData.Messages["lockedOut"], map[string]any{"seconds": seconds}))
		return false
	}
	groups, uids, ok := pinIDs()
	if !ok {
		return false
	}
	s := senderOf(p)
	if s == nil {
		return false
	}
	if instruction == "" {
		instruction = pinData.Keypad.Instruction
	}
	s.SendInterfaceRemoval()
	s.SendInterface(groups["keypad"])
	s.SendString(title, uids["keypad"]["title"])
	s.SendString(instruction, uids["keypad"]["instruction"])
	s.SendInterfaceDisplayState(uids["keypad"]["forgotten"], onForgotten == nil)
	shared.mu.Lock()
	pinKeypadOpen[p] = &pinKeypad{onPin: onPin, onForgotten: onForgotten}
	shared.mu.Unlock()
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			shared.mu.Lock()
			pending := pinKeypadOpen[p]
			delete(pinKeypadOpen, p)
			shared.mu.Unlock()
			if pending == nil {
				return
			}
			if s := senderOf(p); s != nil {
				s.SendInterfaceRemoval()
			}
			if amount == 54321 {
				if pending.onForgotten != nil {
					pending.onForgotten()
				}
				return
			}
			if amount == 12345 || amount < 0 || amount > 9999 {
				return
			}
			pending.onPin(fmt.Sprintf("%04d", amount))
		},
	})
	return true
}

// pinCheck is Keypad.check: count failures, start lockouts.
func pinCheck(p *game.Player, pin string) bool {
	if stored, _ := pinGet(p, pinHashAttr).(string); pinHash(p, pin) == stored {
		pinSet(p, pinFailuresAttr, 0)
		pinSet(p, pinLockedUntilAttr, 0)
		return true
	}
	failures := int(pinAttrInt(p, pinFailuresAttr)) + 1
	pinSet(p, pinFailuresAttr, failures)
	p.SendMessage(pinData.Messages["wrong"])
	steps := []int{}
	for key := range pinData.Lockout {
		if step, err := strconv.Atoi(key); err == nil {
			steps = append(steps, step)
		}
	}
	sort.Ints(steps)
	step := -1
	for _, candidate := range steps {
		if failures >= candidate {
			step = candidate
		}
	}
	if step >= 0 {
		seconds := pinData.Lockout[strconv.Itoa(step)]
		pinSet(p, pinLockedUntilAttr, pinClock()+int64(seconds)*1000)
		p.SendMessage(pinFill(pinData.Messages["lockedOut"], map[string]any{"seconds": seconds}))
	}
	return false
}

func pinForgot(p *game.Player) {
	if !pinHas(p) || pinPendingDel(p) {
		return
	}
	pinSet(p, pinDeleteAtAttr, pinClock()+int64(pinDelayDays(p))*msPerDay)
	p.SendMessage(pinFill(pinData.Messages["forgot"], map[string]any{"days": pinDelayDays(p)}))
}

func pinShowSettings(p *game.Player, message string) {
	pinSettle(p)
	groups, uids, ok := pinIDs()
	if !ok {
		return
	}
	s := senderOf(p)
	if s == nil {
		return
	}
	u := uids["settings"]
	has := pinHas(p)
	pending := pinPending(p) || pinPendingDel(p)
	s.SendInterfaceRemoval()
	s.SendInterface(groups["settings"])
	s.SendInterfaceDisplayState(u["root"], false)
	s.SendInterfaceDisplayState(u["warning"], true)
	status := pinData.Texts["noPin"]
	switch {
	case pinPendingDel(p):
		status = pinData.Texts["pendingDelete"]
	case pinPending(p):
		status = pinData.Texts["pendingPin"]
	case has:
		status = pinData.Texts["hasPin"]
	}
	s.SendString(status, u["status"])
	s.SendString(pinFill(pinData.Texts["days"], map[string]any{"days": pinDelayDays(p)}), u["delay"])
	logoutText := pinData.Texts["alwaysLock"]
	if pinGet(p, pinStayAttr) == true {
		logoutText = pinData.Texts["lockAfter"]
	}
	s.SendString(logoutText, u["logout"])
	if message == "" {
		switch {
		case pinPendingDel(p):
			message = pinFill(pinData.Texts["pendingDeleteMessage"], map[string]any{"days": pinDelayDays(p)})
		case pinPending(p):
			message = pinFill(pinData.Texts["pendingMessage"], map[string]any{"days": pinDelayDays(p)})
		default:
			message = pinData.Texts["message"]
		}
	}
	s.SendString(message, u["message"])
	s.SendInterfaceDisplayState(u["noPin"], pending || has)
	s.SendInterfaceDisplayState(u["hasPin"], pending || !has)
	s.SendInterfaceDisplayState(u["pending"], !pending)
}

func pinEnterNew(p *game.Player, title string, done func(string)) {
	pinShowKeypad(p, title, func(first string) {
		shared.later(1, func() {
			pinShowKeypad(p, title, func(second string) {
				if first != second {
					pinShowSettings(p, pinData.Messages["mismatch"])
					return
				}
				done(first)
			}, nil, pinData.Keypad.Again)
		})
	}, nil, "")
}

func pinVerify(p *game.Player, then func()) {
	pinShowKeypad(p, pinData.Keypad.SettingsTitle, func(pin string) {
		if pinCheck(p, pin) {
			shared.later(1, then)
		} else {
			pinShowSettings(p, "")
		}
	}, func() { pinForgot(p) }, "")
}

func pinGuarded(p *game.Player, action func()) {
	if pinHas(p) {
		pinVerify(p, action)
	} else {
		action()
	}
}

func pinToggleDelay(p *game.Player) {
	delays := pinData.Delays
	index := 0
	for i, delay := range delays {
		if delay == pinDelayDays(p) {
			index = i
		}
	}
	if len(delays) > 0 {
		pinSet(p, pinDelayAttr, delays[(index+1)%len(delays)])
	}
	pinShowSettings(p, "")
}

// pinGuardRequest is the normalized bank-pin:guard payload
// (map and struct-pointer emitters both occur in Go).
type pinGuardRequest struct {
	player  *game.Player
	feature string
	resume  func()
	delay   int
	locked  bool
	setLock func()
}

func normalizePinGuard(payload any) *pinGuardRequest {
	if m := payloadMap(payload); m != nil {
		request := &pinGuardRequest{delay: 1}
		request.player, _ = m["player"].(*game.Player)
		request.feature, _ = m["feature"].(string)
		request.resume, _ = m["resume"].(func())
		request.locked, _ = m["locked"].(bool)
		if delay, ok := attrInt(m["delay"]); ok && delay >= 0 {
			request.delay = delay
		}
		request.setLock = func() { m["locked"] = true }
		return request
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() && value.Elem().Kind() == reflect.Struct {
		elem := value.Elem()
		request := &pinGuardRequest{delay: 1}
		if field := elem.FieldByName("Player"); field.IsValid() {
			request.player, _ = field.Interface().(*game.Player)
		}
		if field := elem.FieldByName("Feature"); field.IsValid() {
			request.feature, _ = field.Interface().(string)
		}
		if field := elem.FieldByName("Resume"); field.IsValid() && !field.IsNil() {
			request.resume, _ = field.Interface().(func())
		}
		if field := elem.FieldByName("Locked"); field.IsValid() {
			request.locked = field.Bool()
			request.setLock = func() { field.SetBool(true) }
		}
		return request
	}
	return nil
}

func pinGuard(request *pinGuardRequest) {
	if request == nil || request.player == nil || request.locked {
		return
	}
	p := request.player
	pinSettle(p)
	if !pinHas(p) || pinIsUnlocked(p) {
		return
	}
	request.locked = true
	if request.setLock != nil {
		request.setLock()
	}
	title := pinData.GuardTitles[request.feature]
	if title == "" {
		title = pinData.Keypad.BankTitle
	}
	pinShowKeypad(p, title, func(pin string) {
		if !pinCheck(p, pin) {
			return
		}
		pinUnlock(p)
		p.SendMessage(pinData.Messages["correct"])
		if request.resume == nil {
			return
		}
		if request.delay == 0 {
			request.resume()
		} else {
			shared.later(request.delay, request.resume)
		}
	}, func() { pinForgot(p) }, "")
}

// BankPinPlugin is BankPin.plugin.js.
var BankPinPlugin = plugins.Plugin{
	Name:        "BankPin",
	Description: "The Bank PIN: the Banker settings, the keypad, the bank lock, and the guard on other PIN-protected actions.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(pinHashAttr, "")
		api.PersistAttribute(pinPendingHashAttr, "")
		api.PersistAttribute(pinPendingAtAttr, 0)
		api.PersistAttribute(pinDeleteAtAttr, 0)
		api.PersistAttribute(pinDelayAttr, pinData.DefaultDelay)
		api.PersistAttribute(pinStayAttr, false)
		api.PersistAttribute(pinFailuresAttr, 0)
		api.PersistAttribute(pinLockedUntilAttr, 0)
		api.PersistAttribute(pinLogoutAtAttr, 0)

		api.OnCustomEvent("interface:closed", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			p := payloadPlayer(payload)
			interfaceID, _ := attrInt(m["interfaceId"])
			groups, _, ok := pinIDs()
			if p == nil || !ok {
				return
			}
			shared.mu.Lock()
			if interfaceID == groups["keypad"] {
				delete(pinKeypadOpen, p)
			}
			if interfaceID == groups["settings"] {
				delete(pinConfirming, p)
			}
			shared.mu.Unlock()
		})
		api.OnCustomEvent("bank-pin:guard", func(payload any) {
			pinGuard(normalizePinGuard(payload))
		})
		api.OnCanShop(func(event *plugins.CanShopEvent) {
			feature := pinData.GuardShops[strconv.Itoa(event.ShopID)]
			if feature == "" || !event.HasShopID {
				return
			}
			request := &pinGuardRequest{
				player: event.Player, feature: feature, delay: 1,
				resume: func() { openGuardedShop(event.Player, event.ShopID) },
			}
			pinGuard(request)
			if request.locked {
				event.Allow = plugins.BoolPtr(false)
			}
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event.Action != "open_interface" || event.Target != "Bank PIN" {
				return
			}
			event.Handled = true
			event.End = true
			p := event.Player
			shared.later(1, func() { pinShowSettings(p, "") })
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			groups, uids, ok := pinIDs()
			if !ok || !event.HasGroupID || event.GroupID != groups["settings"] {
				return
			}
			p := event.Player
			event.Handled = true
			if p.GetInterfaceId() != groups["settings"] {
				return
			}
			pinSettle(p)
			u := uids["settings"]
			uid := (groups["settings"] << 16) | event.ChildID
			has := pinHas(p)
			pending := pinPending(p) || pinPendingDel(p)
			layer := "noPin"
			if pending {
				layer = "pending"
			} else if has {
				layer = "hasPin"
			}
			type entry struct {
				needs  string
				action func()
			}
			actions := map[int]entry{
				u["setPin"]: {"noPin", func() {
					pinEnterNew(p, pinData.Keypad.SettingsTitle, func(pin string) {
						pinSet(p, pinPendingHashAttr, pinHash(p, pin))
						pinSet(p, pinPendingAtAttr, pinClock()+int64(pinDelayDays(p))*msPerDay)
						line := pinFill(pinData.Messages["set"], map[string]any{"days": pinDelayDays(p)})
						p.SendMessage(line)
						pinShowSettings(p, line)
					})
				}},
				u["noPinDelay"]:  {"noPin", func() { pinToggleDelay(p) }},
				u["hasPinDelay"]: {"hasPin", func() { pinGuarded(p, func() { pinToggleDelay(p) }) }},
				u["changePin"]: {"hasPin", func() {
					pinVerify(p, func() {
						pinEnterNew(p, pinData.Keypad.SettingsTitle, func(pin string) {
							pinSet(p, pinHashAttr, pinHash(p, pin))
							p.SendMessage(pinData.Messages["changed"])
							pinShowSettings(p, pinData.Messages["changed"])
						})
					})
				}},
				u["deletePin"]: {"hasPin", func() {
					pinVerify(p, func() {
						pinShowSettings(p, "")
						if s := senderOf(p); s != nil {
							s.SendInterfaceDisplayState(u["warning"], false)
							s.SendString(pinData.Texts["deleteQuestion"], u["question"])
						}
						shared.mu.Lock()
						pinConfirming[p] = true
						shared.mu.Unlock()
					})
				}},
				u["logoutToggle"]: {"hasPin", func() {
					pinGuarded(p, func() {
						stay := pinGet(p, pinStayAttr) != true
						pinSet(p, pinStayAttr, stay)
						message := pinData.Texts["alwaysLockMessage"]
						if stay {
							message = pinData.Texts["lockAfterMessage"]
						}
						pinShowSettings(p, message)
					})
				}},
				u["cancelPending"]: {"pending", func() {
					pinGuarded(p, func() {
						pinSet(p, pinPendingHashAttr, "")
						pinSet(p, pinPendingAtAttr, 0)
						pinSet(p, pinDeleteAtAttr, 0)
						p.SendMessage(pinData.Messages["cancelled"])
						pinShowSettings(p, pinData.Messages["cancelled"])
					})
				}},
				u["yes"]: {"", func() { pinConfirmDelete(p, true) }},
				u["no"]:  {"", func() { pinConfirmDelete(p, false) }},
			}
			found, exists := actions[uid]
			if !exists || (found.needs != "" && found.needs != layer) {
				return
			}
			found.action()
		})
		api.OnCustomEvent("bank-pin:status", func(payload any) {
			if m := payloadMap(payload); m != nil {
				if p := payloadPlayer(payload); p != nil {
					pinSettle(p)
					m["set"] = pinHas(p)
				}
			}
		})
		api.OnCanBank(func(event *plugins.CanBankEvent) {
			p := event.Player
			if event.Source == "deposit-box" || event.Source == "seed-vault" || game.BankIsOpen(p) {
				return
			}
			pinSettle(p)
			if !pinHas(p) || pinIsUnlocked(p) {
				return
			}
			event.Allow = plugins.BoolPtr(false)
			if event.Source != "open" {
				p.SendMessage(pinData.Messages["enterFirst"])
				return
			}
			pinShowKeypad(p, pinData.Keypad.BankTitle, func(pin string) {
				if !pinCheck(p, pin) {
					return
				}
				pinUnlock(p)
				p.SendMessage(pinData.Messages["correct"])
				shared.later(1, func() { game.BankOpen(p) })
			}, func() { pinForgot(p) }, "")
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			p := event.Player
			pinSettle(p)
			logoutAt := pinAttrInt(p, pinLogoutAtAttr)
			graceMs := int64(pinData.OfflineGraceMinutes) * 60 * 1000
			if pinGet(p, pinStayAttr) == true && logoutAt != 0 && pinClock()-logoutAt < graceMs {
				pinUnlock(p)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			p := event.Player
			if pinIsUnlocked(p) {
				pinSet(p, pinLogoutAtAttr, pinClock())
			} else {
				pinSet(p, pinLogoutAtAttr, 0)
			}
			pinLock(p)
		})
		api.OnCustomEvent("agent:advance-time", func(payload any) {
			// The producer emits a typed advance-time request
			// (Player/Ms/HandledBy, read by reflection as the
			// other listeners do); the map shape is kept.
			p, ms, mark := advanceTime210(payload)
			if p == nil {
				return
			}
			moved := false
			for _, key := range []string{pinPendingAtAttr, pinDeleteAtAttr, pinLockedUntilAttr, pinLogoutAtAttr} {
				if at := pinAttrInt(p, key); at != 0 {
					pinSet(p, key, at-int64(ms))
					moved = true
				}
			}
			if !moved {
				return
			}
			pinSettle(p)
			if mark != nil {
				mark()
			}
		})
	},
}

func pinConfirmDelete(p *game.Player, yes bool) {
	shared.mu.Lock()
	confirming := pinConfirming[p]
	delete(pinConfirming, p)
	shared.mu.Unlock()
	if !confirming {
		return
	}
	if yes {
		pinSet(p, pinHashAttr, "")
		pinSet(p, pinDeleteAtAttr, 0)
		pinLock(p)
		p.SendMessage(pinData.Messages["deleted"])
		pinShowSettings(p, pinData.Messages["deleted"])
		return
	}
	pinShowSettings(p, "")
}

// openGuardedShop reopens a PIN-guarded shop through the
// injected shop opener; unwired, the resume is a no-op
// (named gap: ShopManager.open seam).
func openGuardedShop(p *game.Player, shopID int) {
	shared.mu.Lock()
	opener := shared.shopOpener
	shared.mu.Unlock()
	if opener != nil {
		opener(p, shopID)
	}
}
