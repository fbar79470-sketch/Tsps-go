package interfaces

import (
	"math/rand"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- WasdCamera.plugin.js (28 lines) ---

// WasdCameraPlugin is the WasdCamera entry.
var WasdCameraPlugin = plugins.Plugin{
	Name:        "WasdCamera",
	Description: "Lets web client players turn on WASD camera in All Settings > Controls: W, A, S and D turn the camera like the arrow keys, and Enter opens chat. Off for each player until they turn it on; turn the plugin off to remove the option.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			packet, err := protocol.EncodePluginMessage("wasd-camera", map[string]any{"available": true})
			if err != nil {
				return
			}
			if s := senderOf(e.Player); s != nil {
				s.SendPacket(packet)
			}
		})
	},
}

// --- BossKillCount.plugin.js (32 lines) ---

const bossKillCountFilteredVarbit = 4930

// SendBossKillCount is BossKillCount.sendBossKillCount: the
// kill-count line as filterable spam when the player's All
// Settings row asks for it, else an ordinary game message.
// Named gap: no Go boss content calls it yet.
func SendBossKillCount(p *game.Player, message string) {
	if getVarbit(p, bossKillCountFilteredVarbit) == 1 {
		p.SendTypedMessage(protocol.ChatTypeSpam, message, "")
		return
	}
	p.SendMessage(message)
}

// BossKillCountPlugin is the BossKillCount entry. Upstream
// resolves the spam chat type at server startup; Go's is a
// protocol constant, so registration only binds the api.
var BossKillCountPlugin = plugins.Plugin{
	Name:        "BossKillCount",
	Description: "Sends boss kill-count lines as filterable spam when the player's All Settings row asks for it.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {})
	},
}

// --- StaffCrowns.plugin.js (45 lines) ---

const (
	playerModeratorCrown = 0
	jagexModeratorCrown  = 1
)

// applyChatIcons is StaffCrowns.applyChatIcons: a staff crown
// from rights wins, else the account's icon answered through
// account:chat-icon.
func (s *state) applyChatIcons(p *game.Player) {
	if p == nil {
		return
	}
	s.mu.Lock()
	rights := s.rights
	s.mu.Unlock()
	rightsID := game.RightsNone
	if rights != nil {
		rightsID = rights(p)
	}
	switch rightsID {
	case game.RightsModerator:
		p.SetChatIcons([]int{playerModeratorCrown})
		return
	case game.RightsAdministrator, game.RightsOwner, game.RightsDeveloper:
		p.SetChatIcons([]int{jagexModeratorCrown})
		return
	}
	request := map[string]any{"player": p, "icon": nil}
	s.emit("account:chat-icon", request)
	if icon, ok := attrInt(request["icon"]); ok {
		p.SetChatIcons([]int{icon})
		return
	}
	p.SetChatIcons(nil)
}

// StaffCrownsPlugin is the StaffCrowns entry.
var StaffCrownsPlugin = plugins.Plugin{
	Name:        "StaffCrowns",
	Description: "Shows the right chat icon before a player's name: a moderator or admin crown from their rights, else the Ironman icon.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.applyChatIcons(e.Player)
		})
		api.OnCustomEvent("account:refresh-chat-icons", func(payload any) {
			if p := playerOf(payload); p != nil {
				shared.applyChatIcons(p)
			}
		})
	},
}

// --- LoginTips.plugin.js (33 lines) ---

const (
	didYouKnowChatType       = 117
	didYouKnowDisabledVarbit = 16235
	settingsValuesAttribute  = "settings:values"
)

// tipsDisabled reads the saved setting first (the greeting can
// come before Settings sends it back at login), else the live
// varbit.
func tipsDisabled(p *game.Player) bool {
	if saved, ok := p.GetAttribute(settingsValuesAttribute).(map[string]any); ok {
		if value, ok := attrInt(saved["varbit:16235"]); ok {
			return value == 1
		}
	}
	return getVarbit(p, didYouKnowDisabledVarbit) == 1
}

func sendLoginTip(p *game.Player, random func() float64) {
	if p == nil || p.IsPlayerBot() || tipsDisabled(p) {
		return
	}
	index := int(random() * float64(len(loginTips)))
	if index < 0 {
		index = 0
	}
	if index >= len(loginTips) {
		index = len(loginTips) - 1
	}
	p.SendTypedMessage(didYouKnowChatType, loginTips[index], "")
}

// LoginTipsPlugin is the LoginTips entry.
var LoginTipsPlugin = plugins.Plugin{
	Name:        "LoginTips",
	Description: "Sends a 'Did you know?' tip after the login greeting, following the All Settings row that turns them off.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("welcome-screen:greeted", func(payload any) {
			sendLoginTip(playerOf(payload), rand.Float64)
		})
	},
}

// --- WelcomeScreen.plugin.js (102 lines) ---

const (
	welcomeGroupID      = 378
	welcomePlayUID      = (welcomeGroupID << 16) | 72
	welcomeMotwUID      = (welcomeGroupID << 16) | 6
	welcomeFirstOption  = 1 << 1
	welcomeMotwConfig   = "WelcomeScreen:messageOfTheWeek"
	mobileClientAttr    = "mobile-client"
	xpDropsEnabledAttr  = "xp-drops:enabled"
	clientLayoutRootAtt = "client-layout-root"
	dataOrbsVarbit      = 4084
)

func (s *state) inWilderness(p *game.Player) bool {
	s.mu.Lock()
	check := s.wilderness
	s.mu.Unlock()
	return check != nil && check(p.Location())
}

// greetWelcome is WelcomeScreen.greet: the chatbox greeting as
// the welcome chat type, rewritable through
// welcome-screen:greeting, then welcome-screen:greeted (the
// LoginTips leg).
func (s *state) greetWelcome(p *game.Player) {
	s.mu.Lock()
	worldName := s.worldName
	s.mu.Unlock()
	greeting := map[string]any{
		"player": p, "worldName": worldName,
		"text": "Welcome to " + worldName + ".",
	}
	s.emit("welcome-screen:greeting", greeting)
	text, _ := greeting["text"].(string)
	p.SendTypedMessage(protocol.ChatTypeWelcome, text, "")
	s.emit("welcome-screen:greeted", map[string]any{"player": p})
}

func (s *state) welcomeLogin(e *plugins.PlayerLoginEvent) {
	p := e.Player
	s.greetWelcome(p)
	// Mobile, new accounts and Wilderness logins enter the
	// world directly.
	if e.IsNewAccount || p.IsPlayerBot() || s.inWilderness(p) ||
		p.GetAttribute(mobileClientAttr) == true {
		return
	}
	s.mu.Lock()
	s.welcomePending[p] = true
	s.mu.Unlock()
}

// showWelcomeScreen runs at player:bootstrap-complete, Go's
// post-bootstrap point (TS queueMicrotask after the synchronous
// login bootstrap).
func (s *state) showWelcomeScreen(p *game.Player) {
	s.mu.Lock()
	pending := s.welcomePending[p]
	delete(s.welcomePending, p)
	if pending {
		s.welcomeVisible[p] = true
	}
	worldName := s.worldName
	s.mu.Unlock()
	if !pending || s.inWilderness(p) {
		if pending {
			s.mu.Lock()
			delete(s.welcomeVisible, p)
			s.mu.Unlock()
		}
		return
	}
	sender := senderOf(p)
	if sender == nil {
		return
	}
	sender.SendPacket(protocol.EncodeWidgetSetRoot(welcomeGroupID))
	sender.SendInterfaceFlagsRange(welcomePlayUID, -1, -1, welcomeFirstOption)
	motw := "Welcome to " + worldName + "!"
	if api := s.pluginAPI(); api != nil {
		if configured, ok := api.GetPluginConfig(welcomeMotwConfig, motw).(string); ok {
			motw = configured
		}
	}
	sender.SendString(motw, welcomeMotwUID)
	s.emit("welcome-screen:shown", map[string]any{"player": p})
}

// gameframeRootOf is resolveGameframeRoot over the player's
// attributes: mobile 601, else the saved layout root when it
// names a standard root, else 161.
func gameframeRootOf(p *game.Player) int {
	if p.GetAttribute(mobileClientAttr) == true {
		return protocol.MobileGameframeRoot
	}
	if root, ok := attrInt(p.GetAttribute(clientLayoutRootAtt)); ok {
		switch root {
		case 548, 164, 161:
			return root
		}
	}
	return 161
}

func (s *state) welcomePlay(p *game.Player) bool {
	s.mu.Lock()
	visible := s.welcomeVisible[p]
	delete(s.welcomeVisible, p)
	label := s.worldLabel
	s.mu.Unlock()
	if !visible {
		return false
	}
	sender := senderOf(p)
	if sender == nil {
		return false
	}
	xpDrops := p.GetAttribute(xpDropsEnabledAttr) == true
	orbsShown := getVarbit(p, dataOrbsVarbit) != 1
	for _, packet := range protocol.EncodeGameframeBootstrap(
		p.Username, gameframeRootOf(p), xpDrops, label, orbsShown, int(s.cycle())) {
		sender.SendPacket(packet)
	}
	s.emit("gameframe:ready", map[string]any{"player": p})
	// TS returns false: the click falls through to the other
	// Play listeners (music, emotes, settings).
	return false
}

// welcomeEscape is the Esc leg: Esc on the welcome screen
// enters the game as Play does. TS rewrites the packet into a
// Play click; Go's packet is a value copy, so the click is
// claimed here and re-emitted as a Play interface-action click
// (every Play listener sees it, as upstream).
func (s *state) welcomeEscape(payload any) {
	event, ok := payload.(*plugins.WidgetActionEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	s.mu.Lock()
	visible := s.welcomeVisible[p]
	s.mu.Unlock()
	if !visible {
		return
	}
	packet, ok := event.Packet.(protocol.WidgetAction)
	if !ok || packet.ButtonNum != 1 {
		return
	}
	escUID, resolved := s.componentID("welcome_screen:esckey")
	if !resolved || int(packet.WidgetID) != escUID {
		return
	}
	event.Handled = true
	if api := s.pluginAPI(); api != nil {
		api.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
			Player: p, ButtonID: welcomePlayUID, Action: 1,
			GroupID: welcomeGroupID, HasGroupID: true,
			ChildID: 72, HasChildID: true,
		})
	}
}

func (s *state) clearWelcome(p *game.Player) {
	s.mu.Lock()
	delete(s.welcomePending, p)
	delete(s.welcomeVisible, p)
	s.mu.Unlock()
}

// WelcomeScreenPlugin is the WelcomeScreen entry.
var WelcomeScreenPlugin = plugins.Plugin{
	Name:        "WelcomeScreen",
	Description: "Welcome screen at login with the message of the week and a Play button, with the text set by the world's plugin config.",
	DependsOn:   []string{"Wilderness"},
	Config: map[string]plugins.ConfigDeclaration{
		welcomeMotwConfig: {
			Type:           "string",
			Label:          "Message of the week",
			DefaultText:    "Welcome to <world name>!",
			HasDefaultText: true,
			Help:           "Text on the scroll at the bottom of the welcome screen. Takes <col=rrggbb> and <br> tags. League worlds show their own message instead.",
		},
	},
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(shared.welcomeLogin)
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			if p := playerOf(payload); p != nil {
				shared.showWelcomeScreen(p)
			}
		})
		api.OnInterfaceActionButton([]int{welcomePlayUID},
			func(e *plugins.InterfaceActionClickEvent) bool {
				return shared.welcomePlay(e.Player)
			})
		api.OnCustomEvent("player:widget-action", shared.welcomeEscape)
		api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) {
			shared.clearWelcome(e.Player)
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.clearWelcome(e.Player)
		})
	},
}
