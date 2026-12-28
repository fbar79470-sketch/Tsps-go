package interfaces

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// BossHud (BossHud.plugin.js, 307 lines): the boss health
// HUD (interface 303) driven by boss-hud:* custom events,
// plus the standard health overlay for any other NPC a
// player attacks (combat:hit-rolled shows it,
// combat:damage-applied updates it, 8 idle ticks fade it).
//
// Boss events are map payloads, the TS request shape:
// {player, npcId, current, maximum, colours, force,
// fadeIn, fade, afterTicks, hidden}; absent numeric fields
// are "unchanged", colours is []int{back, sliding,
// remaining}. No Go boss emits them yet — the standard leg
// is live through the combat wiring.
//
// TS runs the delayed hide and the idle fade as
// TaskManager tasks; Go counts them on PlayerProcess
// (generation-guarded the same way), so the timing can sit
// a tick either side of the TS task phase.

const (
	bossHudGroup           = 303
	bossHudNPCVarp         = 1683
	bossHudCurrentVarbit   = 6099
	bossHudMaximumVarbit   = 6100
	bossHudBossVarbit      = 12401
	bossHudOpenScript      = 2376
	bossHudRedrawScript    = 2102
	bossHudFadeInScript    = 2887
	bossHudFadeOutScript   = 2889
	bossHudClearScript     = 2249
	bossHudHideAfterTicks  = 4
	bossHudShowFadeFrom    = 254
	bossHudFadeInFrom      = 255
	bossHudFadeOutFrom     = 0
	bossHudExtraVarp       = 5991
	bossHudExtraCurrent    = 16570
	bossHudExtraMaximum    = 16571
	bossHudExtraRedraw     = 10152
	bossHudStandardDisable = 12390
	bossHudStandardFade    = 8
)

func bossUID(child int) int { return (bossHudGroup << 16) | child }

var (
	bossHudHP           = bossUID(5)
	bossHudContainer    = bossUID(1)
	bossHudOpenParts    = bossUIDs(0, 2, 4, 5, 8, 10, 21, 14, 15, 16, 9, 6, 7, 12, 19, 20, 17, 18, 3)
	bossHudRedrawParts  = bossUIDs(5, 21, 14, 15, 16, 8, 9, 19, 20, 17, 18)
	bossHudFadeParts    = bossUIDs(5, 8, 6, 7, 9, 12, 14, 15, 16, 21, 19, 20, 17, 18)
	bossHudColourParts  = bossUIDs(14, 15, 16)
	bossHudExtraColours = bossUIDs(24, 25, 26)
	bossHudColours      = []int{25600, 576, 800}
)

func bossUIDs(children ...int) []int {
	out := make([]int, len(children))
	for i, child := range children {
		out[i] = bossUID(child)
	}
	return out
}

type bossHudExtra struct {
	current int
	maximum int
	colours []int
}

type bossHudState struct {
	npcID      int
	current    int
	maximum    int
	colours    []int
	generation int
	mode       string // "", "boss", "standard"
	npc        *game.NPC
	idleTicks  int
	hiding     bool
	extra      *bossHudExtra
	// hideIn counts PlayerProcess ticks to the delayed
	// clear; 0 is no pending hide. hideGeneration is the
	// generation that scheduled it.
	hideIn         int
	hideGeneration int
}

func (s *state) bossStateOf(p *game.Player) *bossHudState {
	st := s.bossHudStates[p]
	if st == nil {
		st = &bossHudState{npcID: -1, current: -1, maximum: -1}
		s.bossHudStates[p] = st
	}
	return st
}

// bossPayload is one boss-hud:* request, presence-aware.
type bossPayload struct {
	player     *game.Player
	npcID      *int
	current    *int
	maximum    *int
	colours    []int
	force      bool
	fadeIn     bool
	fade       bool
	hasFade    bool
	afterTicks *int
	hidden     bool
}

func parseBossPayload(payload any) bossPayload {
	m := payloadMap(payload)
	out := bossPayload{player: payloadPlayer(payload)}
	if m == nil {
		return out
	}
	intPtr := func(key string) *int {
		if value, ok := attrInt(m[key]); ok {
			return &value
		}
		return nil
	}
	out.npcID = intPtr("npcId")
	out.current = intPtr("current")
	out.maximum = intPtr("maximum")
	out.afterTicks = intPtr("afterTicks")
	out.force = m["force"] == true
	out.fadeIn = m["fadeIn"] == true
	out.hidden = m["hidden"] == true
	if fade, ok := m["fade"].(bool); ok {
		out.fade, out.hasFade = fade, true
	}
	switch colours := m["colours"].(type) {
	case []int:
		out.colours = colours
	case []any:
		for _, value := range colours {
			if n, ok := attrInt(value); ok {
				out.colours = append(out.colours, n)
			}
		}
	}
	return out
}

func bossSendColours(p *game.Player, parts, colours []int) {
	s := senderOf(p)
	if s == nil {
		return
	}
	for i, component := range parts {
		if i < len(colours) {
			s.SendInterfaceColour(component, colours[i])
		}
	}
}

// bossSendValues sends whichever of npc/current/maximum
// changed (all of them with force).
func bossSendValues(p *game.Player, st *bossHudState, npcID, current, maximum *int, force bool) {
	s := senderOf(p)
	if s == nil {
		return
	}
	if npcID != nil && (force || *npcID != st.npcID) {
		st.npcID = *npcID
		s.SendVarp(bossHudNPCVarp, st.npcID)
	}
	if current != nil && (force || *current != st.current) {
		st.current = *current
		if st.current < 0 {
			st.current = 0
		}
		s.SendVarbit(bossHudCurrentVarbit, st.current)
	}
	if maximum != nil && (force || *maximum != st.maximum) {
		st.maximum = *maximum
		s.SendVarbit(bossHudMaximumVarbit, st.maximum)
	}
}

func (s *state) bossUnwatch(p *game.Player, st *bossHudState) {
	if st.npc != nil {
		if set := s.bossWatchers[st.npc]; set != nil {
			delete(set, p)
		}
	}
	st.npc = nil
	st.hiding = false
}

func (s *state) bossShow(req bossPayload) {
	p := req.player
	if p == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.npcID != nil {
		s.bossNpcIDs[*req.npcID] = true
	}
	st := s.bossStateOf(p)
	s.bossUnwatch(p, st)
	st.mode = "boss"
	st.generation++
	st.hideIn = 0
	colours := req.colours
	if colours == nil {
		colours = bossHudColours
	}
	bossSendValues(p, st, req.npcID, req.current, req.maximum, true)
	sendVarbit(p, bossHudBossVarbit, 1)
	bossSendColours(p, bossHudColourParts, colours)
	st.colours = colours
	sendWidgetInts(p, bossHudOpenScript, bossHudOpenParts...)
	sendWidgetInts(p, bossHudFadeInScript, append(append([]int{}, bossHudFadeParts...), bossHudShowFadeFrom)...)
}

func coloursEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (s *state) bossUpdate(req bossPayload) {
	p := req.player
	if p == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.npcID != nil {
		s.bossNpcIDs[*req.npcID] = true
	}
	st := s.bossStateOf(p)
	bossSendValues(p, st, req.npcID, req.current, req.maximum, req.force)
	if req.colours != nil && (req.force || !coloursEqual(req.colours, st.colours)) {
		bossSendColours(p, bossHudColourParts, req.colours)
		st.colours = req.colours
		sendWidgetInts(p, bossHudRedrawScript, append(append([]int{}, bossHudRedrawParts...), 1)...)
	}
}

func bossFade(p *game.Player, fadeIn bool) {
	if fadeIn {
		sendWidgetInts(p, bossHudFadeInScript, append(append([]int{}, bossHudFadeParts...), bossHudFadeInFrom)...)
	} else {
		sendWidgetInts(p, bossHudFadeOutScript, append(append([]int{}, bossHudFadeParts...), bossHudFadeOutFrom)...)
	}
}

// bossClear clears the values (and the extra bar), hiding
// the hp component unless hideHP is false.
func (s *state) bossClear(p *game.Player, hideHP bool) {
	st := s.bossStateOf(p)
	s.bossUnwatch(p, st)
	st.npcID, st.current, st.maximum, st.colours, st.mode = -1, -1, -1, nil, ""
	sender := senderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarp(bossHudNPCVarp, -1)
	sender.SendVarbit(bossHudCurrentVarbit, 0)
	sender.SendVarbit(bossHudMaximumVarbit, 0)
	sender.SendVarbit(bossHudBossVarbit, 0)
	if st.extra != nil {
		st.extra = nil
		sender.SendVarp(bossHudExtraVarp, 0)
		sender.SendVarbit(bossHudExtraCurrent, 0)
		sender.SendVarbit(bossHudExtraMaximum, 0)
	}
	if hideHP {
		sender.SendInterfaceDisplayState(bossHudHP, true)
	}
}

func (s *state) bossHide(req bossPayload) {
	p := req.player
	if p == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.bossStateOf(p)
	st.generation++
	st.hiding = true
	fade := true
	if req.hasFade {
		fade = req.fade
	}
	if fade {
		bossFade(p, false)
	}
	afterTicks := bossHudHideAfterTicks
	if req.afterTicks != nil {
		afterTicks = *req.afterTicks
	}
	if afterTicks <= 0 {
		st.hideIn = 0
		s.bossClear(p, !fade)
		return
	}
	st.hideIn = afterTicks
	st.hideGeneration = st.generation
}

func (s *state) bossReset(req bossPayload) {
	p := req.player
	if p == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.bossStateOf(p)
	s.bossUnwatch(p, st)
	st.mode = ""
	if sender := senderOf(p); sender != nil {
		sender.SendInterfaceDisplayState(bossHudHP, true)
	}
	sendWidgetInts(p, bossHudClearScript, bossHudContainer)
}

func (s *state) bossExtra(req bossPayload) {
	p := req.player
	if p == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.bossStateOf(p)
	sender := senderOf(p)
	if sender == nil {
		return
	}
	if req.hidden {
		if st.extra == nil {
			return
		}
		st.extra = nil
		sender.SendVarp(bossHudExtraVarp, 0)
		sender.SendVarbit(bossHudExtraCurrent, 0)
		sender.SendVarbit(bossHudExtraMaximum, 0)
		return
	}
	if st.extra == nil {
		st.extra = &bossHudExtra{current: -1, maximum: -1}
	}
	extra := st.extra
	if req.maximum != nil && *req.maximum != extra.maximum {
		extra.maximum = *req.maximum
		sender.SendVarbit(bossHudExtraMaximum, extra.maximum)
	}
	if req.current != nil && *req.current != extra.current {
		extra.current = *req.current
		if extra.current < 0 {
			extra.current = 0
		}
		sender.SendVarbit(bossHudExtraCurrent, extra.current)
	}
	sender.SendVarp(bossHudExtraVarp, 1)
	if req.colours != nil && !coloursEqual(req.colours, extra.colours) {
		bossSendColours(p, bossHudExtraColours, req.colours)
		extra.colours = req.colours
	}
	sender.SendClientScript(bossHudExtraRedraw, game.ClientScriptInt(0))
}

// bossHitRolled is the standard overlay's show/keep leg.
func (s *state) bossHitRolled(payload any) {
	event, ok := payload.(*game.CombatHitRolledEvent)
	if !ok || event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	npc := event.Target.AsNPC()
	if p == nil || npc == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.bossStateOf(p)
	if st.mode == "boss" {
		return
	}
	if st.mode == "standard" && st.npc == npc && !st.hiding {
		st.idleTicks = 0
		return
	}
	if s.bossNpcIDs[npc.ID] || getVarbit(p, bossHudStandardDisable) != 0 {
		return
	}
	if st.mode == "standard" && st.npc != npc {
		target := p.GetCombat().Target()
		if target == nil || target.AsNPC() != npc {
			return
		}
	}
	s.bossShowStandard(p, st, npc)
}

func (s *state) bossShowStandard(p *game.Player, st *bossHudState, npc *game.NPC) {
	s.bossUnwatch(p, st)
	st.generation++
	st.hideIn = 0
	st.mode = "standard"
	st.npc = npc
	st.idleTicks = 0
	set := s.bossWatchers[npc]
	if set == nil {
		set = map[*game.Player]bool{}
		s.bossWatchers[npc] = set
	}
	set[p] = true
	npcID := npc.ID
	current := npc.CurrentHitpoints()
	maximum := npc.Definition().Hitpoints()
	bossSendValues(p, st, &npcID, &current, &maximum, true)
	sendVarbit(p, bossHudBossVarbit, 0)
	bossSendColours(p, bossHudColourParts, bossHudColours)
	st.colours = bossHudColours
	sendWidgetInts(p, bossHudOpenScript, bossHudOpenParts...)
	sendWidgetInts(p, bossHudFadeInScript, append(append([]int{}, bossHudFadeParts...), bossHudShowFadeFrom)...)
}

// bossDamageApplied updates every standard HUD showing
// the hit NPC.
func (s *state) bossDamageApplied(payload any) {
	event, ok := payload.(*game.CombatDamageAppliedEvent)
	if !ok || event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	set := s.bossWatchers[npc]
	if len(set) == 0 {
		return
	}
	npcID := npc.ID
	current := npc.CurrentHitpoints()
	for p := range set {
		st := s.bossStateOf(p)
		if st.mode == "standard" && st.npc == npc {
			bossSendValues(p, st, &npcID, &current, nil, false)
		}
	}
}

// bossProcess counts the delayed hide and the standard
// overlay's idle ticks (the TS tasks).
func (s *state) bossProcess(p *game.Player) {
	s.mu.Lock()
	st := s.bossHudStates[p]
	if st == nil {
		s.mu.Unlock()
		return
	}
	if st.hideIn > 0 {
		st.hideIn--
		if st.hideIn == 0 && st.generation == st.hideGeneration {
			s.bossClear(p, true)
		}
		s.mu.Unlock()
		return
	}
	if st.mode != "standard" || st.hiding {
		s.mu.Unlock()
		return
	}
	st.idleTicks++
	idle := st.idleTicks
	s.mu.Unlock()
	if idle >= bossHudStandardFade {
		s.bossHide(bossPayload{player: p})
	}
}

// BossHudPlugin is the BossHud entry.
var BossHudPlugin = plugins.Plugin{
	Name:        "BossHud",
	Description: "The boss health bar overlay, driven by custom events from boss plugins for health, colours, fade and hide, and the normal health overlay for any other NPC a player attacks.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("boss-hud:show", func(payload any) { shared.bossShow(parseBossPayload(payload)) })
		api.OnCustomEvent("boss-hud:update", func(payload any) { shared.bossUpdate(parseBossPayload(payload)) })
		api.OnCustomEvent("boss-hud:fade", func(payload any) {
			req := parseBossPayload(payload)
			if req.player != nil {
				bossFade(req.player, req.fadeIn)
			}
		})
		api.OnCustomEvent("boss-hud:hide", func(payload any) { shared.bossHide(parseBossPayload(payload)) })
		api.OnCustomEvent("boss-hud:reset", func(payload any) { shared.bossReset(parseBossPayload(payload)) })
		api.OnCustomEvent("boss-hud:extra", func(payload any) { shared.bossExtra(parseBossPayload(payload)) })
		api.OnCustomEvent("combat:hit-rolled", shared.bossHitRolled)
		api.OnCustomEvent("combat:damage-applied", shared.bossDamageApplied)
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) { shared.bossProcess(e.Player) })
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.mu.Lock()
			if st := shared.bossHudStates[e.Player]; st != nil {
				shared.bossUnwatch(e.Player, st)
				delete(shared.bossHudStates, e.Player)
			}
			shared.mu.Unlock()
		})
	},
}
