package interfaces

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- PoisonTimer.plugin.js (49 lines) ---

const (
	poisonTimerSecondsVarp = 7996
	poisonTimerTypeVarp    = 7997
	poisonTickSeconds      = 18
)

func poisonTimerState(p *game.Player) [2]int {
	damage := p.PoisonDamage()
	if damage < 0 {
		damage = 0
	}
	if damage == 0 {
		return [2]int{0, 0}
	}
	if p.IsVenomed() {
		return [2]int{-1, 2}
	}
	return [2]int{damage * poisonTickSeconds, 1}
}

func (s *state) syncPoisonTimer(p *game.Player, force bool) {
	next := poisonTimerState(p)
	s.mu.Lock()
	prior, seen := s.poisonStates[p]
	s.poisonStates[p] = next
	s.mu.Unlock()
	if !force && seen && prior == next {
		return
	}
	p.SendVarp(poisonTimerSecondsVarp, next[0])
	p.SendVarp(poisonTimerTypeVarp, next[1])
}

// PoisonTimerPlugin is the PoisonTimer entry (upstream name
// "Poison Timer").
var PoisonTimerPlugin = plugins.Plugin{
	Name:        "Poison Timer",
	Description: "Sends the poison and venom state to the client so the poison timer shows the seconds until the next damage hit.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.syncPoisonTimer(e.Player, true)
		})
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
			shared.syncPoisonTimer(e.Player, false)
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.mu.Lock()
			delete(shared.poisonStates, e.Player)
			shared.mu.Unlock()
		})
	},
}

// --- FreezeTimer.plugin.js (53 lines) ---

const (
	freezeTimerSecondsVarp = 7998
	freezeTimerSpellVarp   = 7999
	tickMillis             = 600
)

type freezeState struct {
	ticks   int
	spellID int
}

func freezeTicks(p *game.Player) int {
	if p == nil {
		return 0
	}
	ticks := p.GetTimers().GetTicks(game.TimerKeyFreeze)
	if ticks < 0 {
		return 0
	}
	return ticks
}

func (s *state) syncFreezeTimer(p *game.Player, force bool) {
	ticks := freezeTicks(p)
	s.mu.Lock()
	spellID := 0
	if ticks > 0 {
		spellID = s.freezeSpell[p]
	}
	prior, seen := s.freezeStates[p]
	s.freezeStates[p] = freezeState{ticks: ticks, spellID: spellID}
	if ticks == 0 {
		delete(s.freezeSpell, p)
	}
	s.mu.Unlock()
	if !force && seen && prior.ticks == ticks && prior.spellID == spellID {
		return
	}
	seconds := int(math.Ceil(float64(ticks*tickMillis) / 1000))
	p.SendVarp(freezeTimerSecondsVarp, seconds)
	p.SendVarp(freezeTimerSpellVarp, spellID)
}

// FreezeTimerPlugin is the FreezeTimer entry (upstream name
// "Freeze Timer").
var FreezeTimerPlugin = plugins.Plugin{
	Name:        "Freeze Timer",
	Description: "Sends the remaining freeze time and spell for the client's freeze-timer overlay.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCombatHitResolved(func(e *plugins.CombatHitResolvedEvent) {
			target := e.Target.AsPlayer()
			if target == nil {
				return
			}
			shared.mu.Lock()
			prior := shared.freezeStates[target]
			shared.mu.Unlock()
			if prior.ticks > 0 || freezeTicks(target) == 0 {
				return
			}
			if e.Attacker == nil {
				return
			}
			if spell := e.Attacker.GetCombat().PreviousCast(); spell != nil {
				shared.mu.Lock()
				shared.freezeSpell[target] = spell.SpellID()
				shared.mu.Unlock()
			}
		})
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.syncFreezeTimer(e.Player, true)
		})
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
			shared.syncFreezeTimer(e.Player, false)
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.mu.Lock()
			delete(shared.freezeStates, e.Player)
			delete(shared.freezeSpell, e.Player)
			shared.mu.Unlock()
		})
	},
}

// --- VengeanceTimer.plugin.js (54 lines) ---

const (
	vengeanceTimeLimitVarbit = 2451
	vengeanceReboundVarbit   = 2450
	// The Lunar cooldown's Go home (lunar/cast.go): the cycle
	// a vengeance spell may next be cast at.
	vengeanceReadyAtAttribute = "lunar:vengeance-ready-at"
)

func (s *state) syncVengeanceTimer(p *game.Player, force bool) {
	readyAt, _ := attrInt(p.GetAttribute(vengeanceReadyAtAttribute))
	cooldown := int64(readyAt) > s.cycle()
	rebound := p.GetCombat().HasVengeance()
	next := [2]bool{cooldown, rebound}
	s.mu.Lock()
	prior, seen := s.vengeanceStates[p]
	s.vengeanceStates[p] = next
	s.mu.Unlock()
	if force || !seen || prior[0] != next[0] {
		sendVarbit(p, vengeanceTimeLimitVarbit, boolInt(cooldown))
	}
	if force || !seen || prior[1] != next[1] {
		sendVarbit(p, vengeanceReboundVarbit, boolInt(rebound))
	}
}

func boolInt(on bool) int {
	if on {
		return 1
	}
	return 0
}

// VengeanceTimerPlugin is the VengeanceTimer entry (upstream
// name "Vengeance Timer").
var VengeanceTimerPlugin = plugins.Plugin{
	Name:        "Vengeance Timer",
	Description: "Keeps the client's 30-second Vengeance cooldown overlay in sync with the player's cooldown.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.syncVengeanceTimer(e.Player, true)
		})
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
			shared.syncVengeanceTimer(e.Player, false)
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.mu.Lock()
			delete(shared.vengeanceStates, e.Player)
			shared.mu.Unlock()
		})
	},
}

// --- BuffBarStart.plugin.js (107 lines) ---

const (
	buffBarStartScript    = 5931
	sireStunStruct        = 3091
	freezeStruct          = 3092
	powerOfDeathStruct    = 3093
	poisonStruct          = 3740
	venomStruct           = 3741
	powerOfDeathTicks     = 100
	poisonPulseTicks      = 30
	powerOfDeathAttribute = "power-of-death:until"
)

type buffState struct {
	freeze       int
	powerOfDeath int
	poison       [2]int
}

func startBuff(p *game.Player, structure, value int) {
	if s := senderOf(p); s != nil {
		s.SendClientScript(buffBarStartScript,
			game.ClientScriptInt(structure), game.ClientScriptInt(value))
	}
}

// syncBuffBar is BuffBarStart.sync: the first tick after a
// login sends every running buff (and 0 for the others, since
// the varcs outlive a logout); later ticks send changes only.
// Poison/venom are only ever started, never cleared.
func (s *state) syncBuffBar(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	now := int(s.cycle())
	freeze := 0
	if ticks := freezeTicks(p); ticks > 0 {
		freeze = now + ticks
	}
	powerOfDeath := 0
	if until, ok := attrInt(p.GetAttribute(powerOfDeathAttribute)); ok && until > now {
		powerOfDeath = until - powerOfDeathTicks
	}
	s.mu.Lock()
	prior := s.buffSent[p]
	s.mu.Unlock()
	force := prior == nil
	var priorPoison [2]int
	if prior != nil {
		priorPoison = prior.poison
	}
	poison := [2]int{poisonStruct, 0}
	if p.PoisonDamage() > 0 {
		structure := poisonStruct
		if p.IsVenomed() {
			structure = venomStruct
		}
		ticksUntilPulse := p.GetCombat().PoisonClock().Snapshot().TicksUntilPulse
		if ticksUntilPulse <= 0 && priorPoison[0] == structure && priorPoison[1] > 0 {
			poison = priorPoison
		} else {
			poison = [2]int{structure, now + ticksUntilPulse - poisonPulseTicks}
		}
	}
	if force || prior.freeze != freeze {
		startBuff(p, freezeStruct, freeze)
	}
	if force || prior.powerOfDeath != powerOfDeath {
		startBuff(p, powerOfDeathStruct, powerOfDeath)
	}
	if poison[1] > 0 && (force || priorPoison != poison) {
		startBuff(p, poison[0], poison[1])
	}
	s.mu.Lock()
	s.buffSent[p] = &buffState{freeze: freeze, powerOfDeath: powerOfDeath, poison: poison}
	s.mu.Unlock()
}

// BuffBarStartPlugin is the BuffBarStart entry (upstream name
// "Buff Bar Start").
var BuffBarStartPlugin = plugins.Plugin{
	Name:        "Buff Bar Start",
	Description: "Starts the buff bar's freeze, Staff of the dead, poison and Abyssal Sire stun timers.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		// A login only forgets what was sent; the next tick,
		// after the gameframe is up, sends them all.
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.mu.Lock()
			delete(shared.buffSent, e.Player)
			shared.mu.Unlock()
		})
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
			shared.syncBuffBar(e.Player)
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.mu.Lock()
			delete(shared.buffSent, e.Player)
			shared.mu.Unlock()
		})
		api.OnCustomEvent("abyssal-sire:stunned", func(payload any) {
			if p := playerOf(payload); p != nil {
				startBuff(p, sireStunStruct, 1)
			}
		})
	},
}
