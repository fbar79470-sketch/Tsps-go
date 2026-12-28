package interfaces

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// SkillLevelUp (SkillLevelUp.plugin.js).

var skillNames = []string{
	"Attack", "Defence", "Strength", "Hitpoints", "Ranged", "Prayer",
	"Magic", "Cooking", "Woodcutting", "Fletching", "Fishing",
	"Firemaking", "Crafting", "Smithing", "Mining", "Herblore",
	"Agility", "Thieving", "Slayer", "Farming", "Runecrafting",
	"Construction", "Hunter", "Sailing",
}

var skillLayers = []int{6, 17, 49, 30, 40, 38, 34, 12, 53, 25, 23, 21,
	14, 47, 36, 28, 4, 51, 45, 19, 43, 9, 32, 57}

var skillJingles = map[string][2]int{
	"Attack": {29, 30}, "Defence": {37, 38}, "Ranged": {57, 58},
	"Prayer": {55, 56}, "Magic": {51, 52}, "Runecrafting": {59, 60},
	"Crafting": {35, 36}, "Mining": {53, 54}, "Smithing": {63, 64},
	"Fishing": {41, 42}, "Cooking": {33, 34}, "Firemaking": {39, 40},
	"Woodcutting": {69, 70}, "Herblore": {45, 46}, "Thieving": {67, 68},
	"Fletching": {43, 44}, "Slayer": {61, 62}, "Farming": {10, 11},
	"Agility": {28, 28}, "Hitpoints": {47, 48}, "Strength": {65, 66},
	"Construction": {31, 32}, "Hunter": {49, 50}, "Sailing": {831, 832},
}

type unlockCondition struct {
	All   []*unlockCondition `json:"all"`
	Any   []*unlockCondition `json:"any"`
	Quest string             `json:"quest"`
	Skill string             `json:"skill"`
	Min   int                `json:"min"`
	Not   bool               `json:"not"`
}

type unlockEntry struct {
	Text      string           `json:"text"`
	Items     []int            `json:"items"`
	Spellbook string           `json:"spellbook"`
	When      *unlockCondition `json:"when"`
}

var unlockMessages map[string]map[string][]json.RawMessage
var unlockPictures map[string]map[string][]string
var levelUpDataOK = decodeData(levelUpMessagesData, &unlockMessages) &&
	decodeData(levelUpPicturesData, &unlockPictures)

func conditionHolds(api *plugins.Api, p *game.Player, condition *unlockCondition) bool {
	if condition == nil {
		return true
	}
	if len(condition.All) > 0 {
		for _, child := range condition.All {
			if !conditionHolds(api, p, child) {
				return false
			}
		}
		return true
	}
	if len(condition.Any) > 0 {
		for _, child := range condition.Any {
			if conditionHolds(api, p, child) {
				return true
			}
		}
		return false
	}
	if condition.Quest != "" {
		request := &game.QuestStateRequest{Player: p, Key: condition.Quest}
		api.EmitCustomEvent("quest:is-complete", request)
		if condition.Not {
			return !request.Complete
		}
		return request.Complete
	}
	for index, name := range skillNames {
		if name == condition.Skill {
			level := 0
			if p.Skills() != nil {
				level = p.Skills().MaxLevel(index)
			}
			if condition.Not {
				return level < condition.Min
			}
			return level >= condition.Min
		}
	}
	return false
}

func spellbookKey(p *game.Player) string {
	switch p.Spellbook() {
	case game.SpellbookAncient:
		return "ancient"
	case game.SpellbookLunar:
		return "lunar"
	case game.SpellbookArceuus:
		return "arceuus"
	}
	return "standard"
}

func unlockEntries(api *plugins.Api, p *game.Player, skill, from, to int) []unlockEntry {
	entries := []unlockEntry{}
	if skill < 0 || skill >= len(skillNames) {
		return entries
	}
	book := ""
	for level := from + 1; level <= to; level++ {
		for _, raw := range unlockMessages[skillNames[skill]][strconv.Itoa(level)] {
			var text string
			if json.Unmarshal(raw, &text) == nil {
				entries = append(entries, unlockEntry{Text: text})
				continue
			}
			var entry unlockEntry
			if json.Unmarshal(raw, &entry) != nil {
				continue
			}
			if entry.Spellbook != "" {
				if book == "" {
					book = spellbookKey(p)
				}
				if entry.Spellbook != book {
					continue
				}
			}
			if entry.When == nil || conditionHolds(api, p, entry.When) {
				entries = append(entries, entry)
			}
		}
	}
	return entries
}

func unlockLines(api *plugins.Api, p *game.Player, skill, from, to int) []string {
	lines := []string{}
	for _, entry := range unlockEntries(api, p, skill, from, to) {
		lines = append(lines, entry.Text)
	}
	return lines
}

type levelUpQueued struct {
	skill, from, to int
	boxed           bool
}

type levelUpAction struct{ resume, cancel func() }

type levelUpState struct {
	actions           map[any]levelUpAction
	queue             []levelUpQueued
	current           *levelUpQueued
	location          game.Location
	replacing         bool
	awaitingUnlockBox bool
}

var levelUpPending = map[*game.Player]*levelUpState{}

func celebrate(p *game.Player, message string, graphicID int) {
	p.SendMessage(message)
	p.PerformGraphic(graphicID, 124, 0)
	at := p.Location()
	for _, sound := range []struct{ id, delay int }{{2396, 0}, {2384, 25}} {
		game.PlayAreaSound(game.PlayAreaSoundOptions{
			SoundID: sound.id, Delay: sound.delay, X: at.X, Y: at.Y, Level: at.Z, Radius: 1,
		})
	}
}

func openLevelPopup(p *game.Player, layer int, line1, line2 string) {
	shared.mu.Lock()
	state := levelUpPending[p]
	shared.mu.Unlock()
	if state != nil {
		state.replacing = true
		defer func() { state.replacing = false }()
	}
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendInterfaceRemoval()
	s.SendClientScript(2379)
	s.SendChatboxInterface(233, false)
	s.SendString("<col=000080>"+line1, (233<<16)|1)
	s.SendString(line2, (233<<16)|2)
	s.SendString("Click here to continue", (233<<16)|3)
	for _, icon := range append(append([]int{}, skillLayers...), 55) {
		s.SendInterfaceDisplayState((233<<16)|icon, icon != layer)
	}
}

func showSkillPopup(p *game.Player, queued levelUpQueued) {
	shared.mu.Lock()
	if state := levelUpPending[p]; state != nil {
		current := queued
		state.current = &current
	}
	shared.mu.Unlock()
	name := skillNames[queued.skill]
	article := "a"
	if strings.ContainsRune("AEIOU", rune(name[0])) {
		article = "an"
	}
	now := fmt.Sprintf("Your %s level is now %d.", name, queued.to)
	if name == "Hitpoints" {
		now = fmt.Sprintf("Your Hitpoints are now %d.", queued.to)
	}
	openLevelPopup(p, skillLayers[queued.skill],
		fmt.Sprintf("Congratulations, you just advanced %s %s level.", article, name), now)
}

func openSkillPopup(api *plugins.Api, p *game.Player, queued levelUpQueued) {
	shared.mu.Lock()
	state := levelUpPending[p]
	if state == nil {
		state = &levelUpState{actions: map[any]levelUpAction{}, location: p.Location()}
		levelUpPending[p] = state
		shared.mu.Unlock()
	} else {
		state.queue = append(state.queue, queued)
		shared.mu.Unlock()
		return
	}
	api.EmitCustomEvent(skillactions.LevelUpPopupOpenedEventName, &skillactions.LevelUpPopupOpenedPayload{
		Player: p, Skill: queued.skill,
		Pause: func(action any, resume, cancel func()) {
			state.actions[action] = levelUpAction{resume, cancel}
		},
	})
	if len(state.actions) == 0 && p.Skills() != nil {
		p.Skills().StopSkillable()
	}
	if combat := p.GetCombat(); combat == nil || (combat.Target() == nil && combat.Attacker() == nil) {
		p.PerformAnimation(game.ResetAnimationID, 0)
	}
	showSkillPopup(p, queued)
}

func picturesFor(api *plugins.Api, p *game.Player, skill, level int) []int {
	if names := unlockPictures[skillNames[skill]][strconv.Itoa(level)]; len(names) > 0 {
		shared.mu.Lock()
		defs := shared.defs
		shared.mu.Unlock()
		items := []int{}
		if defs != nil {
			for _, name := range names {
				if id, ok, err := defs.GetObjId(name); err == nil && ok {
					items = append(items, id)
				}
			}
		}
		if len(items) > 2 {
			items = items[:2]
		}
		return items
	}
	entries := unlockEntries(api, p, skill, level-1, level)
	if len(entries) == 1 {
		items := entries[0].Items
		if len(items) > 2 {
			items = items[:2]
		}
		return items
	}
	return nil
}

func showUnlockBox(api *plugins.Api, p *game.Player, state *levelUpState, queued levelUpQueued) bool {
	chain := game.NewDialogueChainBuilder()
	texts := 0
	for level := queued.from + 1; level <= queued.to; level++ {
		lines := unlockLines(api, p, queued.skill, level-1, level)
		if len(lines) == 0 {
			continue
		}
		text := strings.Join(lines, "<br>")
		items := picturesFor(api, p, queued.skill, level)
		switch len(items) {
		case 2:
			chain.Add(game.NewDoubleItemStatementDialogue(texts, items[0], items[1], text))
		case 1:
			chain.Add(game.NewItemStatementDialogue(texts, items[0], text))
		default:
			chain.Add(game.NewStatementDialogue(texts, text))
		}
		texts++
	}
	if texts == 0 {
		return false
	}
	chain.Add(game.NewEndDialogue(texts))
	if state != nil {
		state.replacing = true
		defer func() { state.replacing = false }()
	}
	if s := senderOf(p); s != nil {
		s.SendInterfaceDisplayState((233<<16)|skillLayers[queued.skill], true)
		s.SendClientScript(2379)
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
	return true
}

func finishPending(p *game.Player, state *levelUpState) {
	shared.mu.Lock()
	delete(levelUpPending, p)
	shared.mu.Unlock()
	if s := senderOf(p); s != nil {
		s.CloseInterface(233)
	}
	if state == nil {
		return
	}
	resume := p.IsRegistered() && p.Skills() != nil &&
		p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
		p.Location() == state.location &&
		(p.MovementQueue() == nil || p.MovementQueue().Size() == 0) &&
		p.ForceMovement() == nil
	for _, action := range state.actions {
		if resume {
			if action.resume != nil {
				action.resume()
			}
		} else if action.cancel != nil {
			action.cancel()
		}
	}
}

func showNextLevelUp(p *game.Player, state *levelUpState) {
	if state != nil && len(state.queue) > 0 {
		next := state.queue[0]
		state.queue = state.queue[1:]
		showSkillPopup(p, next)
		return
	}
	if from, ok := attrInt(p.GetAttribute("level-up:combat-popup-from")); ok {
		p.SetAttribute("level-up:combat-popup-from", nil)
		level := 0
		if p.Skills() != nil {
			level = p.Skills().CombatLevel()
		}
		gained := level - from
		what := "a combat level"
		if gained != 1 {
			what = fmt.Sprintf("%d combat levels", gained)
		}
		openLevelPopup(p, 55,
			"Congratulations, you just advanced "+what+".",
			fmt.Sprintf("Your combat level is now %d.", level))
		return
	}
	finishPending(p, state)
}

func cancelPending(api *plugins.Api, p *game.Player) {
	shared.mu.Lock()
	state := levelUpPending[p]
	if state == nil || state.replacing {
		shared.mu.Unlock()
		return
	}
	delete(levelUpPending, p)
	shared.mu.Unlock()
	p.SetAttribute("level-up:combat-popup-from", nil)
	if state.current != nil && state.current.boxed {
		for _, line := range unlockLines(api, p, state.current.skill, state.current.from, state.current.to) {
			p.SendMessage(line)
		}
	}
	for _, queued := range state.queue {
		if queued.boxed {
			for _, line := range unlockLines(api, p, queued.skill, queued.from, queued.to) {
				p.SendMessage(line)
			}
		}
	}
	for _, action := range state.actions {
		if action.cancel != nil {
			action.cancel()
		}
	}
}

func announceLevelUp(api *plugins.Api, event *plugins.PlayerLevelUpEvent) {
	p := event.Player
	if p == nil || event.Skill < 0 || event.Skill >= len(skillNames) || p.Skills() == nil {
		return
	}
	name := skillNames[event.Skill]
	if event.NewLevel >= 99 {
		celebrate(p, fmt.Sprintf("Congratulations, you've reached the highest possible %s level of 99.", name), 1388)
		news := fmt.Sprintf("<shad=15536940>News: %s has just achieved the highest possible level in %s!",
			p.GetDisplayName(), name)
		for _, other := range shared.players() {
			other.SendMessage(news)
		}
	} else {
		celebrate(p, fmt.Sprintf("Congratulations, you've just advanced your %s level. You are now level %d.",
			name, event.NewLevel), 199)
	}
	popupOpens := getVarbit(p, 20157) != 1 &&
		api.GetPluginConfig("SkillLevelUp:interruptActions", true) != false
	boxed := popupOpens && getVarbit(p, 4371) == 1
	if !boxed && getVarbit(p, 20158) == 1 {
		for _, line := range unlockLines(api, p, event.Skill, event.OldLevel, event.NewLevel) {
			p.SendMessage(line)
		}
	}
	if jingles, ok := skillJingles[name]; ok {
		second := false
		switch name {
		case "Hitpoints", "Strength":
			second = event.NewLevel >= 50
		case "Construction":
			second = event.NewLevel%10 == 0
		case "Hunter":
			second = event.NewLevel%2 == 1
		case "Sailing":
			second = event.NewLevel == 99
		default:
			second = getVarbit(p, 20159) != 1 &&
				len(unlockEntries(api, p, event.Skill, event.NewLevel-1, event.NewLevel)) > 0
		}
		jingle := jingles[0]
		if second {
			jingle = jingles[1]
		}
		if s := senderOf(p); s != nil {
			s.SendJingle(jingle, 0)
		}
	}
	total := p.Skills().TotalLevel()
	reached := total / 25 * 25
	if reached > total-(event.NewLevel-event.OldLevel) {
		p.SendMessage(fmt.Sprintf("Congratulations, you've reached a total level of %d.", reached))
	}
	previous, hadPrevious := attrInt(p.GetAttribute("level-up:combat-level"))
	combat := p.Skills().CombatLevel()
	p.SetAttribute("level-up:combat-level", combat)
	combatGained := hadPrevious && combat > previous
	if combatGained {
		shared.later(1, func() {
			if !p.IsRegistered() || p.Skills() == nil {
				return
			}
			celebrate(p, fmt.Sprintf(
				"Congratulations, you've just advanced your Combat level. You are now level %d.",
				p.Skills().CombatLevel()), 199)
			if s := senderOf(p); s != nil {
				s.SendJingle(299, 0)
			}
		})
	}
	if !popupOpens {
		return
	}
	if combatGained {
		if _, queued := attrInt(p.GetAttribute("level-up:combat-popup-from")); !queued {
			p.SetAttribute("level-up:combat-popup-from", previous)
		}
	}
	openSkillPopup(api, p, levelUpQueued{
		skill: event.Skill, from: event.OldLevel, to: event.NewLevel, boxed: boxed,
	})
}

// SkillLevelUpPlugin is SkillLevelUp.plugin.js.
var SkillLevelUpPlugin = plugins.Plugin{
	Name:        "SkillLevelUp",
	Description: "Level-up feedback: chat message, unlock messages, graphic, sound and the level-up pop-up, which pauses skilling until you press Continue.",
	Config: map[string]plugins.ConfigDeclaration{
		"SkillLevelUp:interruptActions": {
			Type: "boolean", Label: "Level-ups interrupt actions", Default: true, HasDefault: true,
			Help: "Follows each player's pop-up preference. Turn off to keep skilling and fighting through level-ups: the blocking pop-ups are skipped, chat messages, sounds and graphics stay.",
		},
	},
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event.Player.Skills() != nil {
				event.Player.SetAttribute("level-up:combat-level", event.Player.Skills().CombatLevel())
			}
		})
		api.OnPlayerLevelUp(func(event *plugins.PlayerLevelUpEvent) {
			// A plugin's option menu resets the dialogue chain
			// that showed it, but the conversation is still
			// open until the player picks an option: wait for
			// both to end before announcing.
			inConversation := func() bool {
				if manager := event.Player.GetDialogueManager(); manager != nil && manager.IsActive() {
					return true
				}
				if prompts := api.MultiChatboxPrompt(); prompts != nil {
					_, _, pending := prompts.GetPending(event.Player)
					return pending
				}
				return false
			}
			if inConversation() {
				var wait func()
				wait = func() {
					if !event.Player.IsRegistered() {
						return
					}
					if inConversation() {
						shared.later(1, wait)
						return
					}
					announceLevelUp(api, event)
				}
				shared.later(1, wait)
				return
			}
			announceLevelUp(api, event)
		})
		api.OnInterfaceActionButton([]int{(233 << 16) | 3},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				if s := senderOf(p); s == nil || !s.IsChatboxInterface(233) {
					return false
				}
				shared.mu.Lock()
				state := levelUpPending[p]
				var current *levelUpQueued
				if state != nil {
					current = state.current
					state.current = nil
				}
				shared.mu.Unlock()
				if current != nil && current.boxed && showUnlockBox(api, p, state, *current) {
					state.awaitingUnlockBox = true
					return true
				}
				showNextLevelUp(p, state)
				return true
			})
		api.OnCustomEvent("player:world-input", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				cancelPending(api, p)
			}
		})
		api.OnCustomEvent("interface:closed", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			p := payloadPlayer(payload)
			if p == nil {
				return
			}
			interfaceID, _ := attrInt(m["interfaceId"])
			if interfaceID == 233 {
				cancelPending(api, p)
				return
			}
			if interfaceID != 193 && interfaceID != 11 && interfaceID != 229 {
				return
			}
			shared.mu.Lock()
			state := levelUpPending[p]
			shared.mu.Unlock()
			if state == nil || !state.awaitingUnlockBox {
				return
			}
			if s := senderOf(p); s != nil &&
				(s.IsChatboxInterface(193) || s.IsChatboxInterface(11) || s.IsChatboxInterface(229)) {
				return
			}
			state.awaitingUnlockBox = false
			showNextLevelUp(p, state)
		})
		api.OnCanUseItem(func(event *plugins.CanUseItemEvent) {
			if event.Action != "bonus" {
				cancelPending(api, event.Player)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			cancelPending(api, event.Player)
		})
		api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
			cancelPending(api, event.Player)
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			cancelPending(api, event.Player)
		})
	},
}
