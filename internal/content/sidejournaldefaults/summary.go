package sidejournaldefaults

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The custom Character Summary (Layout/Summary
// .SideJournalDefaults.js), group 30015. It attaches only
// through the CustomCharacterSummary plugin (off unless
// enabled). DEVIATION: TS registers the group definition with
// registerCustomInterface; Go's hub has no custom-interface
// transport yet (plugins/interfaces.go), so the definition is
// not served and enabling the plugin mounts an undefined
// group. Everything else — resolve-content substitution,
// rendering, buttons, the combat-XP toggle and gate — is
// ported so the transport is the only missing piece.
const (
	summaryGroupID           = 30015
	combatXpLockedAttribute  = "skills:combat-xp-locked"
	allXpLockedAttribute     = "skills:xp-locked"
	summaryComponentUsername = 1
	summaryComponentXP       = 5
)

func summaryUID(component int) int { return (summaryGroupID << 16) | component }

type summaryButton struct {
	component int
	label     string
	command   string
	event     string
}

var summaryButtons = []summaryButton{
	{2, "Teleports", "teleports", "teleports:open"},
	{3, "Presets", "presets", "presets:open"},
	{4, "Commands", "commands", "commands:open"},
	{summaryComponentXP, "", "lockxp", ""},
}

type summaryRow struct {
	component int
	key       string
	label     string
	multiline bool
}

var summaryRows = []summaryRow{
	{21, "playerKills", "Player Kills", false},
	{22, "botKills", "Bot Kills", false},
	{23, "pvpDeaths", "Deaths against players", false},
	{42, "botDeaths", "Deaths against bots", false},
	{24, "otherDeaths", "Other Deaths", false},
	{25, "kdr", "PvP kill death ratio", false},
	{26, "elo", "Elo Rating", false},
	{27, "playerKillstreak", "Player Killstreak", false},
	{41, "botKillstreak", "Bot Killstreak", false},
	{29, "task", "Current task", true},
	{30, "remaining", "Kills left", false},
	{31, "slayerPoints", "Slayer points", false},
	{33, "bloodMoney", "Blood Money", false},
	{35, "bankValue", "Bank total value", true},
	{36, "bankCoins", "GP in bank", true},
	{37, "platinumTokens", "Platinum tokens", false},
	{38, "tokkul", "Tokkul", false},
	{39, "stardust", "Stardust", false},
	{40, "marksOfGrace", "Marks of grace", false},
}

type summaryPanel struct {
	text        map[int]string
	buttons     string
	nextRefresh int64
}

var combatSkills = map[int]bool{
	game.SkillAttack: true, game.SkillStrength: true, game.SkillDefence: true,
	game.SkillRanged: true, game.SkillMagic: true, game.SkillHitpoints: true,
	game.SkillPrayer: true,
}

func combatXpEnabled(player *game.Player) bool {
	return !attributeBool(player, combatXpLockedAttribute) &&
		!attributeBool(player, allXpLockedAttribute)
}

func (s *state) availableCommands(player *game.Player) map[string]bool {
	commands := map[string]bool{}
	if s.api != nil {
		for _, registered := range s.api.GetRegisteredCommands(player) {
			commands[registered.Command] = true
		}
	}
	return commands
}

func (s *state) renderButtons(player *game.Player, panel *summaryPanel) {
	commands := s.availableCommands(player)
	var signature []string
	for _, button := range summaryButtons {
		if commands[button.command] {
			signature = append(signature, fmt.Sprint(button.component))
		}
	}
	joined := strings.Join(signature, ",")
	if panel.buttons == joined {
		return
	}
	send := senderOf(player)
	if send == nil {
		return
	}
	for _, button := range summaryButtons {
		for _, offset := range []int{0, 6, 10} {
			send.SendInterfaceDisplayState(summaryUID(button.component+offset), !commands[button.command])
		}
	}
	var navigation []summaryButton
	for _, button := range summaryButtons {
		if button.event != "" && commands[button.command] {
			navigation = append(navigation, button)
		}
	}
	for i, button := range navigation {
		x := int(float64(i)*60 - float64(len(navigation)-1)/2*60)
		for _, offset := range []int{0, 6, 10} {
			send.SendInterfacePosition(summaryUID(button.component+offset), x, 28)
		}
	}
	panel.buttons = joined
}

// wealth item ids (ItemIdentifiers): coins, blood money,
// platinum token, TokKul, stardust, mark of grace.
const (
	coinsID         = 995
	bloodMoneyID    = 13307
	platinumTokenID = 13204
	tokkulID        = 6529
	stardustID      = 13727
	markOfGraceID   = 11849
)

func wealth(player *game.Player) map[string]int64 {
	balances := map[int]int64{}
	var bankValue, bankCoins int64
	defs := player.ItemDefinitions()
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		bank := player.Bank(tab)
		if bank == nil {
			continue
		}
		for _, item := range bank.Items() {
			if item.ID() < 0 || item.Amount() <= 0 {
				continue
			}
			balances[item.ID()] += int64(item.Amount())
			if item.ID() == coinsID {
				bankCoins += int64(item.Amount())
			}
			if ge, ok := defs.(interface {
				ItemHasGrandExchangeValue(int) bool
				ItemGrandExchangeValue(int) int
			}); ok && ge.ItemHasGrandExchangeValue(item.ID()) {
				if value := ge.ItemGrandExchangeValue(item.ID()); value > 0 {
					bankValue += int64(value) * int64(item.Amount())
				}
			}
		}
	}
	for _, item := range player.Inventory().GetValidItems() {
		balances[item.ID()] += int64(item.Amount())
	}
	return map[string]int64{
		"bankValue":      bankValue,
		"bankCoins":      bankCoins,
		"bloodMoney":     balances[bloodMoneyID],
		"platinumTokens": balances[platinumTokenID],
		"tokkul":         balances[tokkulID],
		"stardust":       balances[stardustID],
		"marksOfGrace":   balances[markOfGraceID],
	}
}

func escaped(value string) string {
	return strings.NewReplacer("<", "(", ">", ")").Replace(value)
}

func formatNumber(value int64) string {
	negative := value < 0
	if negative {
		value = -value
	}
	digits := fmt.Sprint(value)
	var b strings.Builder
	for i := 0; i < len(digits); i++ {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	if negative {
		return "-" + b.String()
	}
	return b.String()
}

func (s *state) renderSummary(player *game.Player) {
	s.mu.Lock()
	panel := s.panels[player]
	s.mu.Unlock()
	if panel == nil {
		return
	}
	pvp := map[string]any{"player": player, "stats": nil}
	slayer := map[string]any{"player": player, "task": nil, "points": 0}
	s.emit("pvp:stats", pvp)
	s.emit("slayer:current-task", slayer)

	values := map[string]string{}
	if stats, ok := pvp["stats"].(map[string]any); ok {
		for key, value := range stats {
			values[key] = formatValue(value)
		}
		if kdr, ok := stats["kdr"].(float64); ok {
			values["kdr"] = fmt.Sprintf("%.2f", kdr)
		}
	}
	if _, ok := values["kdr"]; !ok {
		values["kdr"] = "0.00"
	}
	for key, value := range wealth(player) {
		values[key] = formatNumber(value)
	}
	values["task"] = "None"
	if task, ok := slayer["task"].(map[string]any); ok {
		if name, ok := task["name"].(string); ok {
			values["task"] = escaped(name)
		}
		if count, ok := task["count"]; ok {
			values["remaining"] = formatValue(count)
		}
	}
	if _, ok := values["remaining"]; !ok {
		values["remaining"] = "N/A"
	}
	values["slayerPoints"] = formatValue(slayer["points"])

	send := senderOf(player)
	if send == nil {
		return
	}
	s.renderButtons(player, panel)
	sendText := func(component int, text string) {
		if panel.text[component] == text {
			return
		}
		send.SendString(text, summaryUID(component))
		panel.text[component] = text
	}
	sendText(summaryComponentUsername, escaped(player.GetDisplayName()))
	xpState := "<col=00ff00>On"
	if !combatXpEnabled(player) {
		xpState = "<col=ff5050>Off"
	}
	sendText(summaryComponentXP+10, "Combat XP: "+xpState+"</col>")
	for _, row := range summaryRows {
		value, ok := values[row.key]
		if !ok {
			value = "0"
		}
		separator := " "
		if row.multiline {
			separator = "<br>"
		}
		sendText(row.component, row.label+":"+separator+"<col=ffffff>"+value+"</col>")
	}
	panel.nextRefresh = s.now() + 2000
}

func formatValue(value any) string {
	switch v := value.(type) {
	case int:
		return formatNumber(int64(v))
	case int64:
		return formatNumber(v)
	case float64:
		return formatNumber(int64(v))
	case string:
		return escaped(v)
	case nil:
		return "0"
	}
	return escaped(fmt.Sprint(value))
}

func (s *state) resolveSummaryContent(payload any) {
	content, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if groupID, _ := content["groupId"].(int); groupID != characterSummaryID {
		return
	}
	player, _ := content["player"].(*game.Player)
	if player == nil {
		return
	}
	// TS closes a custom main modal first (the client runtime
	// owns one custom interface at a time); with no custom
	// transport the modal check cannot apply.
	content["groupId"] = summaryGroupID
}

func (s *state) summaryMounted(payload any) {
	player := payloadPlayer(payload)
	groupID, _ := payloadInt(payload, "groupId")
	if player == nil {
		return
	}
	s.mu.Lock()
	if groupID != summaryGroupID {
		delete(s.panels, player)
		s.mu.Unlock()
		return
	}
	s.panels[player] = &summaryPanel{text: map[int]string{}}
	s.mu.Unlock()
	s.renderSummary(player)
}

func (s *state) summaryInterfaceOpened(payload any) {
	player := payloadPlayer(payload)
	groupID, _ := payloadInt(payload, "GroupID")
	targetUID, _ := payloadInt(payload, "TargetUID")
	if player != nil && targetUID == tabContainerUID && groupID != summaryGroupID {
		s.mu.Lock()
		delete(s.panels, player)
		s.mu.Unlock()
	}
}

func (s *state) summaryClick(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	s.mu.Lock()
	_, hasPanel := s.panels[player]
	s.mu.Unlock()
	if !hasPanel {
		return false
	}
	component := event.ButtonID & 0xffff
	var button *summaryButton
	for i := range summaryButtons {
		if component == summaryButtons[i].component || component == summaryButtons[i].component+10 {
			button = &summaryButtons[i]
		}
	}
	if button == nil || !s.availableCommands(player)[button.command] {
		return false
	}
	if button.event != "" {
		shortcut := map[string]any{"player": player, "command": button.command, "handled": false}
		s.emit("side-journal:shortcut", shortcut)
		if handled, _ := shortcut["handled"].(bool); !handled {
			s.emit(button.event, map[string]any{"player": player})
		}
		return true
	}
	if component == summaryComponentXP || component == summaryComponentXP+10 {
		enable := !combatXpEnabled(player)
		player.SetAttribute(combatXpLockedAttribute, !enable)
		if enable && attributeBool(player, allXpLockedAttribute) {
			player.SetAttribute(allXpLockedAttribute, false)
		}
		s.emit("persistence:save", map[string]any{"player": player, "reason": "combat-xp-toggle"})
		state := "disabled"
		if enable {
			state = "enabled"
		}
		player.SendMessage("Combat experience is now " + state + ".")
		s.renderSummary(player)
		return true
	}
	return false
}

func (s *state) summaryCanGainExperience(event *plugins.CanGainExperienceEvent) {
	if attributeBool(event.Player, combatXpLockedAttribute) && combatSkills[event.Skill] {
		allow := false
		event.Allow = &allow
	}
}

// attachSummary is attachSummary minus registerCustomInterface
// (no Go transport; see the package deviation note).
func attachSummary(api *plugins.Api) {
	shared.api = api
	api.OnCustomEvent("side-journal:resolve-content", shared.resolveSummaryContent)
	api.OnCustomEvent("side-journal:mounted", shared.summaryMounted)
	api.OnCustomEvent("interface:opened", shared.summaryInterfaceOpened)
	api.OnCustomEvent("pvp:stats-changed", func(payload any) {
		if player := payloadPlayer(payload); player != nil {
			shared.renderSummary(player)
		}
	})
	var buttons []int
	for _, button := range summaryButtons {
		buttons = append(buttons, summaryUID(button.component), summaryUID(button.component+10))
	}
	api.OnInterfaceActionButton(buttons, shared.summaryClick)
	api.OnCanGainExperience(shared.summaryCanGainExperience)
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		shared.mu.Lock()
		panel := shared.panels[event.Player]
		shared.mu.Unlock()
		if panel != nil && shared.now() >= panel.nextRefresh {
			shared.renderSummary(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		shared.mu.Lock()
		delete(shared.panels, event.Player)
		shared.mu.Unlock()
	})
}

// CustomSummaryPlugin is the CustomCharacterSummary entry: off
// unless the world enables it, needs SideJournalDefaults.
var CustomSummaryPlugin = plugins.Plugin{
	Name:        "CustomCharacterSummary",
	Description: "Our own Character Summary tab for the side journal. Off unless the world turns it on; needs SideJournalDefaults.",
	Enabled:     boolPointer(false),
	DependsOn:   []string{"SideJournalDefaults"},
	Register:    attachSummary,
}

func boolPointer(value bool) *bool { return &value }

func init() { plugins.Register(CustomSummaryPlugin) }
