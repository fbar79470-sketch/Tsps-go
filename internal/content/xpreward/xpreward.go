// Package xpreward is the Go port of XpReward.plugin.js: the
// "Choose the stat you wish to be advanced!" interface (240)
// experience lamps use. Content opens it with the xpreward:open
// custom event carrying an *OpenRequest; the confirmed slot
// comes back as a resume on 240:0.
package xpreward

import (
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	interfaceID    = 240
	universeChild  = 0
	titleChild     = 26
	slots          = 24
	pauseButton    = 1
	minLevelVarp   = 261
	availableVarp  = 262
	busyVarbit     = 12393
	slotToStatEnum = 681
	statNameEnum   = 680
	statBitEnum    = 81
	defaultTitle   = "Choose the stat you wish to be advanced!"
)

// OpenRequest is the xpreward:open payload. OnConfirm returns
// the message-box text, or nil when the grant is refused (the
// lamp is kept). Opened reports the interface was shown.
type OpenRequest struct {
	Player    *game.Player
	MinLevel  int
	Title     string
	Skills    []int // skill indexes; nil offers every skill
	OnConfirm func(skill int, statName string) *string
	Opened    bool
}

// enumSource is the cache surface the enums come from;
// *cache.CacheDefinitions satisfies it, tests fake it.
type enumSource interface {
	GetEnumValues(id int) (cache.ParamsMap, error)
}

type state struct {
	mu      sync.Mutex
	api     *plugins.Api
	enums   enumSource
	pending map[*game.Player]*OpenRequest
}

var shared = &state{pending: map[*game.Player]*OpenRequest{}}

// SetCacheDefinitions installs the cache definitions the enums
// resolve through, before hub Load (the equipmentstats
// precedent). Nil leaves skillForSlot unable to resolve: the
// confirm then does nothing, fail-closed.
func SetCacheDefinitions(defs *cache.CacheDefinitions) {
	shared.mu.Lock()
	if defs == nil {
		shared.enums = nil
	} else {
		shared.enums = defs
	}
	shared.mu.Unlock()
}

// setEnumSource is the test seam.
func setEnumSource(source enumSource) {
	shared.mu.Lock()
	shared.enums = source
	shared.mu.Unlock()
}

func (s *state) enumValues(id int) cache.ParamsMap {
	s.mu.Lock()
	source := s.enums
	s.mu.Unlock()
	if source == nil {
		return nil
	}
	values, err := source.GetEnumValues(id)
	if err != nil {
		return nil
	}
	return values
}

// statName is enum 680 by client id, else the skill name.
func (s *state) statName(skill int) string {
	if values := s.enumValues(statNameEnum); values != nil {
		if name, ok := values[game.SkillClientID(skill)].(string); ok {
			return name
		}
	}
	return game.SkillName(skill)
}

// availableMask: each offered stat's bit from enum 81.
func (s *state) availableMask(skills []int) int {
	mask := 0
	for stat, rawBit := range s.enumValues(statBitEnum) {
		bit, ok := rawBit.(int32)
		if !ok {
			if n, isInt := rawBit.(int); isInt {
				bit, ok = int32(n), true
			}
		}
		if !ok {
			continue
		}
		if skills == nil {
			mask |= 1 << uint(bit)
			continue
		}
		for _, skill := range skills {
			if game.SkillClientID(skill) == stat {
				mask |= 1 << uint(bit)
			}
		}
	}
	return mask
}

// skillForSlot: enum 681 key slot+1 gives the stat (client id).
func (s *state) skillForSlot(slot int) (int, bool) {
	stat, ok := cache.ParamInt(s.enumValues(slotToStatEnum), slot+1)
	if !ok {
		return 0, false
	}
	for skill := 0; skill < game.SkillCount; skill++ {
		if game.SkillClientID(skill) == stat {
			return skill, true
		}
	}
	return 0, false
}

type sender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendString(text string, uid int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, from, to, flags int)
}

func senderOf(p *game.Player) sender {
	if p == nil {
		return nil
	}
	send, _ := p.Session.(sender)
	return send
}

func (s *state) open(payload any) {
	request, _ := payload.(*OpenRequest)
	if request == nil || request.Player == nil || request.OnConfirm == nil {
		return
	}
	send := senderOf(request.Player)
	if send == nil {
		return
	}
	s.mu.Lock()
	s.pending[request.Player] = request
	s.mu.Unlock()
	send.SendVarp(minLevelVarp, request.MinLevel)
	send.SendVarp(availableVarp, s.availableMask(request.Skills))
	send.SendVarbit(busyVarbit, 1)
	send.SendInterface(interfaceID)
	send.SendInterfaceFlagsRange((interfaceID<<16)|universeChild, 0, slots-1, pauseButton)
	title := request.Title
	if title == "" {
		title = defaultTitle
	}
	send.SendString(title, (interfaceID<<16)|titleChild)
	request.Opened = true
}

// lockedMessage is script 3809's unlock checks; "" when the
// skill can be chosen.
func (s *state) lockedMessage(player *game.Player, skill int) string {
	stage := func(key string) int {
		value, _ := player.GetAttribute("quest." + key + ".stage").(float64)
		if n, ok := player.GetAttribute("quest." + key + ".stage").(int); ok {
			return n
		}
		return int(value)
	}
	switch skill {
	case game.SkillHerblore:
		if stage("druidic_ritual") < 4 {
			return "You need to complete the Druidic Ritual quest to choose that option."
		}
	case game.SkillRunecrafting:
		if stage("rune_mysteries") < 6 {
			return "You need to complete the Rune Mysteries quest to choose that option."
		}
	case game.SkillSailing:
		if stage("pandemonium") < 50 {
			return "You need to complete the Pandemonium quest to choose that option."
		}
	case game.SkillConstruction:
		house := map[string]any{"player": player, "owns": true}
		if s.api != nil {
			s.api.EmitCustomEvent("construction:owns-house", house)
		}
		if owns, _ := house["owns"].(bool); !owns {
			return "You must own a house to choose that option."
		}
	}
	return ""
}

func (s *state) confirm(event *plugins.InterfaceActionClickEvent) {
	groupID, childID := event.GroupID, event.ChildID
	if !event.HasGroupID {
		groupID = event.ButtonID >> 16
	}
	if !event.HasChildID {
		childID = event.ButtonID & 0xffff
	}
	if groupID != interfaceID || childID != universeChild {
		return
	}
	event.Handled = true
	player := event.Player
	s.mu.Lock()
	request := s.pending[player]
	s.mu.Unlock()
	skill, ok := s.skillForSlot(event.Action)
	if request == nil || !ok {
		return
	}
	if request.Skills != nil {
		offered := false
		for _, candidate := range request.Skills {
			if candidate == skill {
				offered = true
			}
		}
		if !offered {
			return
		}
	}
	if player.Skills().MaxLevel(skill) < request.MinLevel {
		return
	}
	if locked := s.lockedMessage(player, skill); locked != "" {
		player.SendMessage(locked)
		return
	}
	s.mu.Lock()
	delete(s.pending, player)
	s.mu.Unlock()
	send := senderOf(player)
	text := request.OnConfirm(skill, s.statName(skill))
	if send != nil {
		send.SendInterfaceRemoval()
	}
	if text == nil {
		if send != nil {
			send.SendVarbit(busyVarbit, 0)
		}
		return
	}
	game.SendSoundEffect(player, game.SoundXpReward.ID(), 1, 0, 1)
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, *text))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		if send != nil {
			send.SendVarbit(busyVarbit, 0)
			send.SendInterfaceRemoval()
		}
	})))
	player.GetDialogueManager().StartDialogues(chain)
}

func (s *state) closed(payload any) {
	var player *game.Player
	var id int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		player, id = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			player, id = event.Player, event.InterfaceID
		}
	}
	if player == nil || id != interfaceID {
		return
	}
	s.mu.Lock()
	_, pending := s.pending[player]
	if pending {
		delete(s.pending, player)
	}
	s.mu.Unlock()
	if pending {
		if send := senderOf(player); send != nil {
			send.SendVarbit(busyVarbit, 0)
		}
	}
}

// Plugin is the XpReward plugin entry.
var Plugin = plugins.Plugin{
	Name:        "XpReward",
	Description: "The 'Choose the stat you wish to be advanced' interface used by experience lamps, with level and unlock checks before granting the XP.",
	Register: func(api *plugins.Api) {
		shared.api = api
		api.OnCustomEvent("xpreward:open", shared.open)
		api.OnInterfaceActionClick(shared.confirm)
		api.OnCustomEvent("interface:closed", shared.closed)
	},
}

func init() { plugins.Register(Plugin) }
