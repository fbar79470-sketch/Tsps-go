package interfaces

import (
	"fmt"
	"math"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// BuffTimers (BuffTimers.plugin.js, 323 lines): pushes the
// effect countdowns to the buff bar's vars and the client's
// antifire/teleblock/stamina infobox timers, read from the
// real state every tick and sent only on change (login
// forces the infobox set and resends nonzero effects).
//
// Go state homes: dragonfire protection rides the
// combat:dragonfire:* attributes (content/dragonfire),
// teleblock is the tele-block:until cycle (game), the rest
// are the potion/spell attributes their owners write. The
// God Wars altar cooldown is godwars.json's altarCooldownMs
// transcribed (600000).

const (
	buffAntifireSecondsVarp  = 7990
	buffAntifireTypeVarp     = 7991
	buffTeleblockSecondsVarp = 7992
	buffStaminaSecondsVarp   = 7993

	buffAntifireVarbit       = 3981
	buffAntifireStepTicks    = 30
	buffSuperAntifireVarbit  = 6101
	buffSuperAntifireStep    = 20
	buffTeleblockVarbit      = 4163
	buffStaminaDuration      = 24
	buffStaminaStepTicks     = 10
	buffStaminaActiveVarbit  = 25
	buffChargeVarp           = 272
	buffChargeStepTicks      = 2
	buffGodwarsAltarVarbit   = 4099
	buffGodwarsAltarStep     = 100
	buffGodwarsAltarCooldown = 600000
	buffMagicImbueVarbit     = 5438
	buffMagicImbueStep       = 10
	buffStatRenewalVarbit    = 14448
	buffStatRenewalStep      = 25
	buffPrayerEnhanceTier    = 12397
	buffPrayerEnhanceTimer   = 5417
	buffPrayerEnhanceRate    = 5419
	buffPrayerEnhanceStep    = 6
	buffRaidOverloadTier     = 5420
	buffRaidOverloadTimer    = 5418
	buffRaidOverloadStep     = 25
	buffCorruptionVarbit     = 12136
	buffResurrectionVarbit   = 12413
	buffAmmoTypeVarp         = 3158
	buffAmmoAmountVarp       = 3159
	buffAmmoWeaponVarp       = 3160
	buffGroupGatheringVarp   = 4007
	buffGroupWoodcutting     = 96
	buffGroupPlayersVarbit   = 15347
	buffGroupValueVarbit     = 15348
	buffDivineAttackBase     = 8434
)

var (
	buffDivineSkillVarbits = [][2]int{{0, 8429}, {2, 8430}, {1, 8431}, {4, 8432}, {6, 8433}}
	buffDivineCombined     = []struct {
		varbit int
		skills []int
	}{{13663, []int{0, 2, 1}}, {13664, []int{4, 1}}, {13665, []int{6, 1}}}
	buffArceuusCooldowns = []struct {
		varbit int
		key    string
	}{
		{12288, "arceuus:corruption-cooldown"},
		{12291, "arceuus:shadow-veil-cooldown"},
		{12293, "arceuus:ward-cooldown"},
		{12290, "arceuus:thrall-until"},
	}
)

// buffTimerValue is one [kind, id, value] send.
type buffTimerValue struct {
	varbit bool
	id     int
	value  int
}

func buffMillisUntil(endsAt, now int64) int64 {
	if endsAt > now {
		return endsAt - now
	}
	return 0
}

func buffSeconds(ms int64) int { return int(math.Ceil(float64(ms) / 1000)) }
func buffTicks(ms int64) int   { return int(math.Ceil(float64(ms) / tickMillis)) }
func buffSteps(ms int64, stepTicks int) int {
	return int(math.Ceil(float64(buffTicks(ms)) / float64(stepTicks)))
}

func buffCyclesUntil(until any, cycle int64) int64 {
	value, ok := attrInt64(until)
	if !ok || value <= cycle {
		return 0
	}
	return value - cycle
}

// buffAntifire is getAntifire: [ms left, type 1|2].
func buffAntifire(p *game.Player, now int64) (int64, int) {
	if state := attrMapOf(p, "combat:dragonfire:protection"); state != nil {
		endsAt, _ := attrInt64(state["endsAt"])
		ms := buffMillisUntil(endsAt, now)
		if ms == 0 {
			return 0, 0
		}
		tier, _ := attrInt(state["tier"])
		if tier >= 2 {
			return ms, 2
		}
		return ms, 1
	}
	timer := p.GetCombat().FireImmunityTimer()
	secondsLeft := timer.SecondsRemaining()
	if secondsLeft == 0 {
		return 0, 0
	}
	ms := timer.MillisRemaining()
	if ms == 0 {
		ms = int64(secondsLeft) * 1000
	}
	tier := 0
	if saved := attrMapOf(p, "combat:dragonfire:tier"); saved != nil {
		tier, _ = attrInt(saved["tier"])
	}
	if tier >= 2 {
		return ms, 2
	}
	return ms, 1
}

// buffTeleblock is getTeleblock over the cycle deadline:
// [whole seconds, ms] left.
func (s *state) buffTeleblock(p *game.Player) (int, int64) {
	until, ok := attrInt64(p.GetAttribute("tele-block:until"))
	if !ok {
		return 0, 0
	}
	ticks := until - s.cycle()
	if ticks <= 0 {
		return 0, 0
	}
	ms := ticks * tickMillis
	return int(ms / 1000), ms
}

func (s *state) buffTimerState(p *game.Player, now int64) []buffTimerValue {
	antifireMs, antifireType := buffAntifire(p, now)
	teleblockSeconds, teleblockMs := s.buffTeleblock(p)
	staminaEnd, _ := attrInt64(p.GetAttribute("potions:stamina:end"))
	staminaMs := buffMillisUntil(staminaEnd, now)
	antifire, superAntifire := 0, 0
	if antifireType == 1 {
		antifire = buffSteps(antifireMs, buffAntifireStepTicks)
	}
	if antifireType == 2 {
		superAntifire = buffSteps(antifireMs, buffSuperAntifireStep)
	}
	return []buffTimerValue{
		{false, buffAntifireSecondsVarp, buffSeconds(antifireMs)},
		{false, buffAntifireTypeVarp, antifireType},
		{false, buffTeleblockSecondsVarp, teleblockSeconds},
		{false, buffStaminaSecondsVarp, buffSeconds(staminaMs)},
		{true, buffAntifireVarbit, antifire},
		{true, buffSuperAntifireVarbit, superAntifire},
		{true, buffTeleblockVarbit, buffSteps(teleblockMs, 1)},
		{true, buffStaminaDuration, buffSteps(staminaMs, buffStaminaStepTicks)},
		{true, buffStaminaActiveVarbit, boolInt(staminaMs > 0)},
	}
}

func (s *state) buffSpellTimers(p *game.Player, now, cycle int64) []buffTimerValue {
	altarAt, _ := attrInt64(p.GetAttribute("godwars:altar-prayed-at"))
	altarMs := buffMillisUntil(altarAt+buffGodwarsAltarCooldown, now)
	if p.GetAttribute("godwars:altar-prayed-at") == nil {
		altarMs = 0
	}
	corruption := 0
	if total, ok := attrInt(p.GetAttribute("arceuus:corruption")); ok {
		switch total {
		case 6:
			corruption = 1
		case 12:
			corruption = 2
		}
	}
	out := []buffTimerValue{
		{false, buffChargeVarp, int(math.Ceil(float64(buffCyclesUntil(p.GetAttribute("charge:until"), cycle)) / buffChargeStepTicks))},
		{true, buffGodwarsAltarVarbit, buffSteps(altarMs, buffGodwarsAltarStep)},
		{true, buffMagicImbueVarbit, int(math.Ceil(float64(buffCyclesUntil(p.GetAttribute("lunar:magic-imbue-until"), cycle)) / buffMagicImbueStep))},
		{true, buffCorruptionVarbit, corruption},
	}
	for _, cooldown := range buffArceuusCooldowns {
		out = append(out, buffTimerValue{true, cooldown.varbit,
			boolInt(buffCyclesUntil(p.GetAttribute(cooldown.key), cycle) > 0)})
	}
	out = append(out, buffTimerValue{true, buffResurrectionVarbit,
		boolInt(p.GetAttribute("arceuus:thrall") != nil)})
	return out
}

func buffDivineTimers(p *game.Player, now int64) []buffTimerValue {
	state := attrMapOf(p, "potions:divine:state")
	ends := map[int]int64{}
	attackBase := 0
	if state != nil {
		stateEnds, _ := attrInt64(state["endsAt"])
		if targets, ok := state["targets"].([]any); ok {
			for _, raw := range targets {
				entry, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				endsAt, has := attrInt64(entry["endsAt"])
				if !has {
					endsAt = stateEnds
				}
				if buffMillisUntil(endsAt, now) <= 0 {
					continue
				}
				skill, ok := attrInt(entry["skillIndex"])
				if !ok {
					continue
				}
				ends[skill] = endsAt
				if skill == buffDivineSkillVarbits[0][0] {
					if base, ok := attrInt(entry["base"]); ok {
						attackBase = base
					}
				}
			}
		}
	}
	leftOf := func(skill int) int {
		if endsAt, ok := ends[skill]; ok {
			return buffTicks(endsAt - now)
		}
		return 0
	}
	out := []buffTimerValue{}
	for _, pair := range buffDivineSkillVarbits {
		out = append(out, buffTimerValue{true, pair[1], leftOf(pair[0])})
	}
	for _, combined := range buffDivineCombined {
		// A combined potion locks its skills with one
		// deadline: two other potions covering them don't
		// count.
		value := 0
		first, ok := ends[combined.skills[0]]
		same := ok
		for _, skill := range combined.skills[1:] {
			if ends[skill] != first {
				same = false
			}
		}
		if same {
			value = leftOf(combined.skills[0])
		}
		out = append(out, buffTimerValue{true, combined.varbit, value})
	}
	out = append(out, buffTimerValue{true, buffDivineAttackBase, attackBase})
	return out
}

// buffTiered is a tiered raid potion's [tier, ms left].
func buffTiered(state map[string]any, now int64) (int, int64) {
	if state == nil {
		return 0, 0
	}
	tier, _ := attrInt(state["tier"])
	if tier == 0 {
		return 0, 0
	}
	endsAt, _ := attrInt64(state["endsAt"])
	ms := buffMillisUntil(endsAt, now)
	if ms == 0 {
		return 0, 0
	}
	return tier, ms
}

func buffPotionTimers(p *game.Player, now int64) []buffTimerValue {
	enhanceTier, enhanceMs := buffTiered(attrMapOf(p, "potions:prayer-enhance"), now)
	overloadTier, overloadMs := buffTiered(attrMapOf(p, "potions:overload:state"), now)
	menaphiteEnds := int64(0)
	if state := attrMapOf(p, "potions:menaphite:state"); state != nil {
		menaphiteEnds, _ = attrInt64(state["endsAt"])
	}
	rate := 0
	if enhanceTier != 0 {
		rate = buffPrayerEnhanceStep
	}
	out := buffDivineTimers(p, now)
	return append(out,
		buffTimerValue{true, buffStatRenewalVarbit, buffSteps(buffMillisUntil(menaphiteEnds, now), buffStatRenewalStep)},
		buffTimerValue{true, buffPrayerEnhanceTier, enhanceTier},
		buffTimerValue{true, buffPrayerEnhanceRate, rate},
		buffTimerValue{true, buffPrayerEnhanceTimer, buffSteps(enhanceMs, buffPrayerEnhanceStep)},
		buffTimerValue{true, buffRaidOverloadTier, overloadTier},
		buffTimerValue{true, buffRaidOverloadTimer, buffSteps(overloadMs, buffRaidOverloadStep)},
	)
}

func buffAmmoTimers(p *game.Player) []buffTimerValue {
	ammo := p.Equipment().Get(game.AmmunitionSlot)
	id, amount := -1, 0
	if ammo.ID() > 0 && ammo.Amount() > 0 {
		id, amount = ammo.ID(), ammo.Amount()
	}
	return []buffTimerValue{
		{false, buffAmmoTypeVarp, id},
		{false, buffAmmoAmountVarp, amount},
		{false, buffAmmoWeaponVarp, -1},
	}
}

func (s *state) buffGroupGatheringTimers(p *game.Player) []buffTimerValue {
	request := &woodcutting.GroupBonusRequest{Player: p}
	s.emit("woodcutting:group-bonus", request)
	players := request.Players
	if players < 0 {
		players = 0
	}
	active := -1
	if players > 0 {
		active = buffGroupWoodcutting
	}
	value := players - 1
	if value < 0 {
		value = 0
	}
	return []buffTimerValue{
		{false, buffGroupGatheringVarp, active},
		{true, buffGroupPlayersVarbit, players},
		{true, buffGroupValueVarbit, value},
	}
}

func (s *state) buffEffectState(p *game.Player, now int64) []buffTimerValue {
	out := s.buffSpellTimers(p, now, s.cycle())
	out = append(out, buffPotionTimers(p, now)...)
	out = append(out, buffAmmoTimers(p)...)
	out = append(out, s.buffGroupGatheringTimers(p)...)
	return out
}

func buffSend(p *game.Player, value buffTimerValue) {
	s := senderOf(p)
	if s == nil {
		return
	}
	if value.varbit {
		s.SendVarbit(value.id, value.value)
	} else {
		s.SendVarp(value.id, value.value)
	}
}

// buffSyncEffects sends the effect timers that changed
// since the last tick; after a login, the ones that aren't
// 0 (the client starts every var at 0).
func (s *state) buffSyncEffects(p *game.Player, now int64) {
	s.mu.Lock()
	prior := s.buffEffectStates[p]
	s.mu.Unlock()
	next := map[string]int{}
	for _, value := range s.buffEffectState(p, now) {
		kind := "varp"
		if value.varbit {
			kind = "varbit"
		}
		key := fmt.Sprintf("%s:%d", kind, value.id)
		next[key] = value.value
		if prior[key] == value.value {
			continue
		}
		buffSend(p, value)
	}
	s.mu.Lock()
	s.buffEffectStates[p] = next
	s.mu.Unlock()
}

func (s *state) buffSync(p *game.Player, force bool) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	now := nowMillis()
	values := s.buffTimerState(p, now)
	s.mu.Lock()
	prior := s.buffTimerStates[p]
	s.buffTimerStates[p] = values
	if force {
		delete(s.buffEffectStates, p)
	}
	s.mu.Unlock()
	for i, value := range values {
		if !force && prior != nil && i < len(prior) && prior[i].value == value.value {
			continue
		}
		buffSend(p, value)
	}
	s.buffSyncEffects(p, now)
}

// BuffTimersPlugin is the BuffTimers entry (upstream name
// "Buff Timers").
var BuffTimersPlugin = plugins.Plugin{
	Name:        "Buff Timers",
	Description: "Sends the effect countdowns the buff bar reads (potions, spells, ammo, group woodcutting) and the client's antifire, Tele Block and stamina infobox timers.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { shared.buffSync(e.Player, true) })
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) { shared.buffSync(e.Player, false) })
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.mu.Lock()
			delete(shared.buffTimerStates, e.Player)
			delete(shared.buffEffectStates, e.Player)
			shared.mu.Unlock()
		})
	},
}
