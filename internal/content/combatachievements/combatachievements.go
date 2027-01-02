package combatachievements

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Plugin is the CombatAchievements entry (not members-gated
// upstream).
var Plugin = plugins.Plugin{
	Name:        "CombatAchievements",
	Description: "Combat Achievements: 655 tasks in six tiers with points, Ghommal's tier rewards, the five interfaces and boss kill counts.",
	Register: func(api *plugins.Api) {
		shared.api = api
		api.PersistAttribute(completedAttribute, make([]int, len(taskVarps)))
		api.PersistAttribute(claimedAttribute, []int{})
		api.PersistAttribute(killsAttribute, map[string]int{})
		api.PersistAttribute(viewAttribute, map[string]int{})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			shared.sendAll(event.Player, true)
			shared.restoreView(event.Player)
			shared.restoreKills(event.Player)
		})
		api.OnNpcDeath(shared.onNpcDeath)
		api.OnNpcDeath(shared.fightNpcDeath)
		api.OnPlayerDealtDamage(shared.onDealt)
		api.OnCombatHitResolved(shared.onHitResolved)
		api.OnBeforeNpcInteraction(shared.rememberInteraction)
		api.OnPlayerLogout(shared.rewardsLogout)
		api.OnNpcDialogueVariant(shared.dialogueVariant)
		api.OnNpcDialogueCondition(shared.dialogueCondition)
		api.OnCustomEvent("npc-dialogue:line", shared.dialogueLine)
		api.OnCustomEvent(thrallDurationEvt, shared.thrallDuration)
		api.OnItemActionNamed(antiqueLampName, map[string]plugins.ItemActionHandler{
			"Rub": shared.rubLamp,
		}, nil)
		shared.registerTaskUnits()
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if shared.click(event) {
				event.Handled = true
			}
		})
		api.OnCustomEvent("combat-achievements:complete", shared.onComplete)
		api.OnCustomEvent("combat-achievements:has-task", shared.onHasTask)
		api.OnCustomEvent("combat-achievements:failed", shared.onFailed)
		api.OnCustomEvent("combat-achievements:open", shared.onOpen)
		api.OnCustomEvent("combat-achievements:tier", shared.onTier)
		api.OnCustomEvent("combat-achievements:summary", shared.onSummary)
		api.OnCustomEvent("combat-achievements:kill", shared.onKill)
		api.OnCustomEvent("combat-achievements:count", shared.onCount)
		shared.registerScoreboard241(api)
		api.RegisterCommand("ca", shared.caCommand, game.RightsAdministrator,
			"Combat Achievements: ::ca complete <task> | kc <monster> <n> | reset")
	},
}

func init() { plugins.Register(Plugin) }

// --- payload helpers (map or struct, as other content emits) ---

func payloadPlayer(payload any) *game.Player {
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		return p
	}
	value := reflect.ValueOf(payload)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		if field := value.FieldByName("Player"); field.IsValid() {
			p, _ := field.Interface().(*game.Player)
			return p
		}
	}
	return nil
}

func payloadString(payload any, mapKey, field string) string {
	if m, ok := payload.(map[string]any); ok {
		v, _ := m[mapKey].(string)
		return v
	}
	value := reflect.ValueOf(payload)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return ""
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		if f := value.FieldByName(field); f.IsValid() && f.Kind() == reflect.String {
			return f.String()
		}
	}
	return ""
}

// setPayloadBool answers a query field on a map or struct
// payload when the field exists.
func setPayloadBool(payload any, mapKey, field string, value bool) {
	if m, ok := payload.(map[string]any); ok {
		m[mapKey] = value
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() && v.Elem().Kind() == reflect.Struct {
		if f := v.Elem().FieldByName(field); f.IsValid() && f.CanSet() && f.Kind() == reflect.Bool {
			f.SetBool(value)
		}
	}
}

func setPayloadInt(payload any, mapKey, field string, value int) {
	if m, ok := payload.(map[string]any); ok {
		m[mapKey] = value
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() && v.Elem().Kind() == reflect.Struct {
		if f := v.Elem().FieldByName(field); f.IsValid() && f.CanSet() && f.Kind() == reflect.Int {
			f.SetInt(int64(value))
		}
	}
}

func (s *state) resolveTask(ref any) *task {
	d := s.load()
	switch v := ref.(type) {
	case string:
		return d.taskNamed(v)
	case int:
		return d.tasks[v]
	case float64:
		return d.tasks[int(v)]
	}
	return nil
}

func (s *state) onComplete(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	var ref any
	if m, ok := payload.(map[string]any); ok {
		ref = m["task"]
	}
	if ref == nil {
		return
	}
	setPayloadBool(payload, "completed", "Completed", s.complete(p, s.resolveTask(ref), false))
}

func (s *state) onHasTask(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	var ref any
	if m, ok := payload.(map[string]any); ok {
		ref = m["task"]
	}
	if t := s.resolveTask(ref); t != nil {
		setPayloadBool(payload, "done", "Done", s.isComplete(p, t.id))
	}
}

func (s *state) onFailed(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	taskName, _ := m["task"].(string)
	reason, _ := m["reason"].(string)
	s.announceFailure(p, taskName, reason)
}

func (s *state) onOpen(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	if m, ok := payload.(map[string]any); ok {
		if category, ok := m["collectionLogCategory"].(string); ok && category != "" {
			s.openForCollectionLog(p, category)
			return
		}
	}
	s.open(p, s.currentScreen(p))
}

func (s *state) onTier(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	tr := s.load().tierNamed(payloadString(payload, "tier", "Tier"))
	if tr == nil {
		return
	}
	status := s.tierStatus(p, tr)
	setPayloadBool(payload, "unlocked", "Unlocked", status > 0)
	setPayloadBool(payload, "claimed", "Claimed", status == 2)
	setPayloadBool(payload, "currentThresholdMet", "CurrentThresholdMet",
		s.points(p) >= tr.threshold)
}

func (s *state) onSummary(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	done := s.completedTasks(p)
	speed := 0
	for _, t := range done {
		if t.typ == typeSpeed {
			speed++
		}
	}
	var monsters []string
	for _, m := range s.load().monsters {
		if len(m.tasks) > 0 && s.monsterCount(p, m) == len(m.tasks) {
			monsters = append(monsters, m.name)
		}
	}
	setPayloadInt(payload, "completed", "Completed", len(done))
	setPayloadInt(payload, "speed", "Speed", speed)
	if m, ok := payload.(map[string]any); ok {
		m["monsters"] = monsters
	}
}

func (s *state) onKill(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	monsterName, _ := m["monster"].(string)
	mon := s.load().monsterNamed(monsterName)
	if mon == nil {
		return
	}
	amount := 1
	if v, present := m["amount"]; present {
		amount = anyInt(v)
	}
	count, hasCount := 0, false
	if v, present := m["count"]; present {
		count, hasCount = anyInt(v), true
	}
	var announce func(int)
	if fn, ok := m["announce"].(func(int)); ok {
		announce = fn
	}
	s.addKill(p, mon, amount, count, hasCount, announce)
	m["total"] = s.killCount(p, mon)
}

func (s *state) onCount(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	monsterName, _ := m["monster"].(string)
	if mon := s.load().monsterNamed(monsterName); mon != nil {
		m["total"] = s.killCount(p, mon)
	}
}

const caUsage = "Usage: ::ca complete <task name|id> | ::ca kc <monster> <n> | ::ca reset"

func (s *state) caCommand(event *game.CommandEvent) bool {
	p := event.Player
	if len(event.Parts) < 2 {
		p.SendMessage(caUsage)
		return true
	}
	rest := event.Parts[2:]
	switch strings.ToLower(event.Parts[1]) {
	case "complete":
		text := strings.Join(rest, " ")
		var t *task
		if id, err := strconv.Atoi(text); err == nil {
			t = s.load().tasks[id]
		} else {
			t = s.load().taskNamed(text)
		}
		if t == nil {
			p.SendMessage(fmt.Sprintf("No combat task is called %q.", text))
		} else if !s.complete(p, t, false) {
			p.SendMessage(fmt.Sprintf("%s is already complete.", t.name))
		}
	case "kc":
		if len(rest) < 2 {
			p.SendMessage(caUsage)
			return true
		}
		count, err := strconv.Atoi(rest[len(rest)-1])
		mon := s.load().monsterNamed(strings.Join(rest[:len(rest)-1], " "))
		if err != nil || mon == nil {
			p.SendMessage(caUsage)
			return true
		}
		s.setCount(p, mon, count)
		s.checkTasks(p, mon, false)
		p.SendMessage(fmt.Sprintf("%s kill count: %d.", mon.name, count))
	case "reset":
		s.resetKills(p)
		s.resetProgress(p)
		p.SendMessage("Your Combat Achievements have been cleared.")
	default:
		p.SendMessage(caUsage)
	}
	return true
}
