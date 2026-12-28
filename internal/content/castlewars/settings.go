package castlewars

// Lanthus' practice settings (Settings.CastleWars.js):
// Talk-to opens the settings prompts while the lobby is
// empty and idle; Join practice queues the player under
// those settings. The practice bots themselves are slice 3,
// so a practice join currently queues player-only and the
// opponent/team-size settings only take effect through the
// barricade limit and the join cap below. The castle shove
// rule (no binding immunity after a shove) is registered
// for the combat:shove-rules emit, which Go does not have
// yet.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// castleWarsShoveRulesEvent is the combat:shove-rules
// payload (Shove.SpecialAttack.js rules object).
type castleWarsShoveRulesEvent struct {
	Attacker            *game.Player
	Target              *game.Player
	Allow               bool
	Chain               bool
	Animate             bool
	FreezeImmunityTicks int
	AttackDelay         int
}

func (s *state) registerSettings(api *plugins.Api) {
	api.OnCustomEvent("combat:shove-rules", s.castleShoveRules)
	// The practice flag ends with its match: castlewars:reset
	// fires at start (phase playing) and at end (phase idle).
	api.OnCustomEvent("castlewars:reset", func(any) {
		s.mu.Lock()
		playing := s.phase == phasePlaying
		s.mu.Unlock()
		if !playing {
			sup := s.sup()
			sup.mu.Lock()
			sup.practice = false
			sup.mu.Unlock()
		}
	})
}

// settingsEditable reports whether the settings may change:
// no game or countdown running and nobody queued.
func (s *state) settingsEditable(p *game.Player) bool {
	counts := s.queueCounts()
	s.mu.Lock()
	phase := s.phase
	s.mu.Unlock()
	if phase != phaseIdle || counts[teamSaradomin] > 0 || counts[teamZamorak] > 0 {
		if p != nil {
			p.SendMessage("Castle Wars settings are locked until the lobby is empty.")
		}
		return false
	}
	return true
}

func (s *state) practiceSettings() cwSettings {
	sup := s.sup()
	sup.mu.Lock()
	defer sup.mu.Unlock()
	return sup.settings
}

func (s *state) isPractice() bool {
	sup := s.sup()
	sup.mu.Lock()
	defer sup.mu.Unlock()
	return sup.practice
}

// hasPracticeBots reports whether any in-game player is a
// bot (Settings hasPracticeBots).
func (s *state) hasPracticeBots() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.inGame {
		if p.IsPlayerBot() {
			return true
		}
	}
	return false
}

// barricadeLimit is the per-team barricade cap: Lanthus'
// configured limit only for a practice match with practice
// bots, the standard cap otherwise (Settings
// getBarricadeLimit). Worker A's barricades and the status
// overlay read it from here.
func (s *state) barricadeLimit() int {
	if s.isPractice() && s.hasPracticeBots() {
		return s.practiceSettings().barricades
	}
	return maxBarricades
}

// settingsContext is one settings-prompt session: who is
// editing, and where Join practice sends them.
type settingsContext struct {
	player        *game.Player
	requestedTeam team // teamNone balances, as the Guthix portal
	portalGod     string
}

// openSettingsFromLanthus is Lanthus' Talk-to option.
func (s *state) openSettingsFromLanthus(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return true
	}
	s.openSettings(settingsContext{
		player: e.Player, requestedTeam: teamNone, portalGod: "guthix",
	})
	return true
}

func (s *state) openSettings(ctx settingsContext) {
	if s.api == nil || !s.settingsEditable(ctx.player) {
		return
	}
	settings := s.practiceSettings()
	s.api.SendMultiChatboxPrompt(ctx.player, "Castle Wars practice settings",
		"Join practice", plugins.PromptCallback(func(*game.Player, int, string) {
			s.joinPractice(ctx)
		}),
		fmt.Sprintf("Teams: %d vs %d", settings.teamSize, settings.teamSize),
		plugins.PromptCallback(func(*game.Player, int, string) {
			s.chooseSetting(ctx, "Players per team", []settingChoice{
				{"1 vs 1", func(c *cwSettings) { c.teamSize = 1 }},
				{"3 vs 3", func(c *cwSettings) { c.teamSize = 3 }},
				{"5 vs 5", func(c *cwSettings) { c.teamSize = 5 }},
				{"10 vs 10", func(c *cwSettings) { c.teamSize = 10 }},
				{"30 vs 30", func(c *cwSettings) { c.teamSize = 30 }},
			}, s.openSettings)
		}),
		"Bots: "+settings.opponent,
		plugins.PromptCallback(func(*game.Player, int, string) {
			s.chooseSetting(ctx, "Practice opponent", []settingChoice{
				{"None", func(c *cwSettings) { c.opponent = "none" }},
				{"Mixed team", func(c *cwSettings) { c.opponent = "mixed" }},
				{"Scorer (magic defence)", func(c *cwSettings) { c.opponent = "scorer" }},
				{"Defender (magic)", func(c *cwSettings) { c.opponent = "defender" }},
			}, s.openSettings)
		}),
		"More settings", plugins.PromptCallback(func(*game.Player, int, string) {
			s.openMoreSettings(ctx)
		}),
		"Reset defaults", plugins.PromptCallback(func(*game.Player, int, string) {
			if !s.settingsEditable(ctx.player) {
				return
			}
			sup := s.sup()
			sup.mu.Lock()
			sup.settings = defaultCWSettings()
			sup.mu.Unlock()
			s.openSettings(ctx)
		}))
}

func (s *state) openMoreSettings(ctx settingsContext) {
	if s.api == nil || !s.settingsEditable(ctx.player) {
		return
	}
	settings := s.practiceSettings()
	botCombat := settings.botTier
	if botCombat == "maxed" {
		botCombat = "Maxed (126)"
	}
	tiers := []settingChoice{
		{"Maxed (126)", func(c *cwSettings) { c.botTier = "maxed" }},
	}
	for _, tier := range botTierOptions {
		label, value := tier[0], tier[1]
		tiers = append(tiers, settingChoice{label, func(c *cwSettings) { c.botTier = value }})
	}
	s.api.SendMultiChatboxPrompt(ctx.player, "More Castle Wars practice settings",
		fmt.Sprintf("Barricades per team: %d", settings.barricades),
		plugins.PromptCallback(func(*game.Player, int, string) {
			s.chooseSetting(ctx, "Barricades per team", []settingChoice{
				{"10", func(c *cwSettings) { c.barricades = 10 }},
				{"20", func(c *cwSettings) { c.barricades = 20 }},
			}, s.openMoreSettings)
		}),
		"Bot combat: "+botCombat,
		plugins.PromptCallback(func(*game.Player, int, string) {
			s.chooseSetting(ctx, "Practice bot combat", tiers, s.openMoreSettings)
		}),
		"Bracelet charges", plugins.PromptCallback(func(*game.Player, int, string) {
			s.showBraceletCharges(ctx.player)
		}),
		"Back", plugins.PromptCallback(func(*game.Player, int, string) {
			s.openSettings(ctx)
		}))
}

type settingChoice struct {
	label string
	apply func(*cwSettings)
}

// chooseSetting shows one settings sub-prompt and returns
// to the prompt that opened it (Settings choose).
func (s *state) chooseSetting(ctx settingsContext, title string, choices []settingChoice, back func(settingsContext)) {
	if s.api == nil || !s.settingsEditable(ctx.player) {
		return
	}
	pairs := make([]any, 0, len(choices)*2)
	for _, choice := range choices {
		choice := choice
		pairs = append(pairs, choice.label,
			plugins.PromptCallback(func(*game.Player, int, string) {
				if !s.settingsEditable(ctx.player) {
					return
				}
				sup := s.sup()
				sup.mu.Lock()
				choice.apply(&sup.settings)
				sup.mu.Unlock()
				back(ctx)
			}))
	}
	s.api.SendMultiChatboxPrompt(ctx.player, title, pairs...)
}

// joinPractice queues the player under the practice
// settings (Settings Join practice -> Lobby joinWaitingRoom
// with practice set). The team-size cap is a practice
// setting; public games have none. Bots spawn in slice 3.
func (s *state) joinPractice(ctx settingsContext) {
	if !s.settingsEditable(ctx.player) {
		return
	}
	settings := s.practiceSettings()
	counts := s.queueCounts()
	if chosen, ok := chooseTeam(counts, ctx.requestedTeam); ok &&
		counts[chosen] >= settings.teamSize {
		ctx.player.SendMessage("That Castle Wars team is full.")
		return
	}
	s.prepareWaitingForm(ctx.player, ctx.portalGod)
	if s.joinWaitingRoomSeed(ctx.player, ctx.requestedTeam, false) {
		sup := s.sup()
		sup.mu.Lock()
		sup.practice = true
		sup.mu.Unlock()
		// Bots fill both teams around the human (slice 3);
		// a nil spawn seam leaves the practice player-only.
		s.populateBots(s.teamOf(ctx.player), settings)
	}
}

// castleShoveRules is the castle shove rule: inside a game
// a shove prevents chaining but adds no binding immunity
// (Settings castleShove).
func (s *state) castleShoveRules(payload any) {
	event, ok := payload.(*castleWarsShoveRulesEvent)
	if !ok || event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	if !s.isPlaying(event.Attacker) || !s.isPlaying(event.Target) {
		return
	}
	if event.Attacker.Area() != s.gameArea || event.Target.Area() != s.gameArea {
		return
	}
	event.FreezeImmunityTicks = 0
}
