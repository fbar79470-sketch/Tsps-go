package smallbatch

// Phase 190 (docs/phases/PHASE190_PLAN.md), twenty-four
// more entries. This file: AnimationStalls,
// NaturesRecurve, EclipseAtlatl, Frostweaver, VsHelm,
// DrygoreBlowpipe, KingsBarrage, Chinchompas.
// batch190_items.go: RingOfSuffering, Salamanders,
// SerpentineHelm, RingOfEndurance, AmuletOfBloodFury,
// GiantEggSac. batch190_world.go: SulphurNagua,
// UndeadDruids, SkeletalWyvern, Wyrms, CamdozaalGolems,
// ShiloCart, CountDraynor, SirVyvin, SirRenitee,
// PlayerHitSounds. Transcribed/reimplemented from
// tsps-main server/plugins; ids transcribed from upstream
// identifiers. No verbatim imports.
//
// Named gaps: league-gated entries (NaturesRecurve,
// VsHelm, KingsBarrage, DrygoreBlowpipe) stay inert until
// LeagueMode answers league:profile (and league:pact-
// echo-hit); weapon profiles (atlatl/barrage/drygore
// animation/projectile, King's barrage impact graphics)
// have no Go registry — cache data carries the shot;
// combat:bolt-proc-chance / combat:extra-hit /
// combat:ranged-ice-* have no Go askers, so the ice bolt
// is answered inline; eclipse-atlatl:full-set and
// serpentine-helm:protection have no Go askers yet;
// CountDraynor's private instance is an owner-only spawn
// without the PrivateArea canAttack gate; Camdozaal golem
// ids resolve through the cache (cache-less Awaken
// refuses); PlayerHitSounds' reflected-damage leg awaits
// a combat:reflected-damage emitter. None
// live/phone-verified (server down).

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// randFloat190 is the batch's random source; tests pin it.
var randFloat190 = rand.Float64

// leagueSix190 asks league:profile for a Leagues VI
// character; unanswered reads not-in-league.
func leagueSix190(from string, p *game.Player) bool {
	if p == nil {
		return false
	}
	query := map[string]any{"player": p, "league": nil}
	instance.emit(from, "league:profile", query)
	switch league := query["league"].(type) {
	case int:
		return league == 6
	case float64:
		return int(league) == 6
	}
	return false
}

// pactEcho190 asks league:pact-echo-hit.
func pactEcho190(from string, hit *game.PendingHit) bool {
	query := map[string]any{"hit": hit, "echo": false}
	instance.emit(from, "league:pact-echo-hit", query)
	echo, _ := query["echo"].(bool)
	return echo
}

// cycle190 is the world process cycle through the api.
func cycle190(from string) int64 {
	if api := instance.apis[from]; api != nil && api.Core() != nil {
		return api.Core().Cycle()
	}
	return 0
}

// --- AnimationStalls ------------------------------------------------------

type stallRow190 struct {
	kind      string
	ticks     int
	hasTicks  bool
	holdsHits bool
	hasHolds  bool
}

// The upstream row table is empty: a row needs a
// live-verified full stall the seq config cannot express.
var (
	stallByAnimation190 = map[int]stallRow190{}
	stallByWeapon190    = map[int]stallRow190{}
)

var AnimationStallsPlugin = plugins.Plugin{
	Name:        "AnimationStalls",
	Description: "Holds a place for fully stalling animations, where movement and hits freeze, that the cache cannot express. It has no entries yet.",
	Register: func(api *plugins.Api) {
		instance.remember("AnimationStalls", api)
		api.OnAnimationStall(applyStall190)
	},
}

func applyStall190(event *game.AnimationStallEvent) {
	if event == nil || event.Player == nil {
		return
	}
	row, ok := stallByAnimation190[event.AnimationID]
	if !ok {
		row, ok = stallByWeapon190[wornID(event.Player, game.WeaponSlot)]
	}
	if !ok {
		return
	}
	if row.kind != "" {
		event.Kind = row.kind
	}
	if row.hasTicks {
		event.Ticks = row.ticks
	}
	if row.hasHolds {
		event.HoldsHits = row.holdsHits
	}
}

// --- NaturesRecurve -------------------------------------------------------

const naturesRecurveID = 33245 // NATURES_RECURVE

var NaturesRecurvePlugin = plugins.Plugin{
	Name:        "NaturesRecurve",
	Description: "Nature's recurve: a Leagues VI shortbow whose landed hits may restore Hitpoints and Prayer by a tenth of the damage dealt.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("NaturesRecurve", api)
		api.OnCombatHitResolved(recurveHit190)
	},
}

func recurveRestore190(p *game.Player, skill, amount, cap int) {
	if p.Skills() == nil || amount <= 0 || p.Skills().CurrentLevel(skill) >= cap {
		return
	}
	p.Skills().IncreaseCurrentLevel(skill, amount, cap)
}

func recurveHit190(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)
	if p == nil || hit == nil || hit.CombatType() != game.CombatTypeRanged ||
		!hit.IsAccurate() {
		return
	}
	shot := hit.FiredRangedShot()
	if shot == nil || shot.Weapon == nil || shot.Weapon.ID() != naturesRecurveID {
		return
	}
	var splats []*game.HitDamage
	for _, splat := range hit.Hits() {
		if splat.Damage() > 0 {
			splats = append(splats, splat)
		}
	}
	if len(splats) == 0 || !leagueSix190("NaturesRecurve", p) ||
		pactEcho190("NaturesRecurve", hit) {
		return
	}
	if randFloat190() >= 0.5 {
		return
	}
	waiting := len(splats)
	taken := 0
	for _, splat := range splats {
		splat.OnApplied(func(damageTaken int) {
			if damageTaken > 0 {
				taken += damageTaken
			}
			waiting--
			if waiting != 0 || taken <= 0 || p.Skills() == nil {
				return
			}
			amount := (taken + 9) / 10 // ceil(10%)
			hpCap := p.Skills().MaxLevel(game.SkillHitpoints)
			if hpCap > 99 {
				hpCap = 99
			}
			recurveRestore190(p, game.SkillHitpoints, amount, hpCap)
			recurveRestore190(p, game.SkillPrayer, amount,
				p.Skills().MaxLevel(game.SkillPrayer))
			if cacheDefs != nil {
				if graphic, ok, err := cacheDefs.GetSpotanimId("vfx_natures_recurve_spotanim_01"); err == nil && ok {
					p.PerformGraphic(graphic, 0, 0)
				}
			}
		})
	}
}

// --- EclipseAtlatl --------------------------------------------------------

var (
	eclipseAtlatlIDs190 = map[int]bool{29000: true, 29851: true}
	eclipseHelm190      = map[int]bool{29010: true, 29035: true, 29842: true}
	eclipseChest190     = map[int]bool{29004: true, 29031: true, 29840: true}
	eclipseLegs190      = map[int]bool{29007: true, 29033: true, 29841: true}
)

func eclipseFullSet190(p *game.Player) bool {
	return p != nil && eclipseHelm190[wornID(p, game.HeadSlot)] &&
		eclipseChest190[wornID(p, game.BodySlot)] &&
		eclipseLegs190[wornID(p, game.LegSlot)]
}

type eclipseMethod190 struct{ game.CombatMethod }

var eclipseSetHits190 sync.Map // *game.PendingHit -> bool

func (m eclipseMethod190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := m.CombatMethod.Hits(attacker, target)
	if p := attacker.AsPlayer(); p != nil && eclipseFullSet190(p) {
		for _, hit := range hits {
			eclipseSetHits190.Store(hit, true)
		}
	}
	return hits
}

func (m eclipseMethod190) HandleAfterHitEffects(hit *game.PendingHit) {
	if hit == nil || !hit.IsAccurate() || hit.Target() == nil {
		return
	}
	hit.Target().PerformGraphic(2796, 0, 0) // vfx_atlatl_impact_01
	if _, set := eclipseSetHits190.LoadAndDelete(hit); set && randFloat190() < 0.2 {
		instance.emit("EclipseAtlatl", "combat:burn", map[string]any{
			"attacker": hit.Attacker(), "target": hit.Target(),
			"damage": 10, "severity": "strong",
		})
	}
}

var eclipseOnce190 sync.Once

var EclipseAtlatlPlugin = plugins.Plugin{
	Name:        "EclipseAtlatl",
	Description: "Eclipse atlatl: a short-range thrown weapon using atlatl darts, with its own attack speed and combat method and the Eclipse Moon set bonus.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("EclipseAtlatl", api)
		eclipseOnce190.Do(func() {
			game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
				if attacker == nil || !eclipseAtlatlIDs190[wornID(attacker, game.WeaponSlot)] {
					return nil
				}
				if attacker.GetCombat() != nil && attacker.GetCombat().IsSpecialActivated() {
					return nil
				}
				return eclipseMethod190{game.RangedMethod}
			})
			previous := game.Hooks.OnAttackSpeed
			game.Hooks.OnAttackSpeed = func(event *game.AttackSpeedEvent) {
				if previous != nil {
					previous(event)
				}
				if event == nil || event.CombatType != game.CombatTypeRanged ||
					event.Attacker == nil || event.Target == nil {
					return
				}
				p := event.Attacker.AsPlayer()
				if p != nil && event.Target.AsPlayer() != nil &&
					eclipseAtlatlIDs190[wornID(p, game.WeaponSlot)] &&
					!eclipseFullSet190(p) {
					event.Speed++
				}
			}
		})
		api.OnCustomEvent("eclipse-atlatl:full-set", func(payload any) {
			query, ok := payload.(map[string]any)
			if !ok {
				return
			}
			if p, _ := query["player"].(*game.Player); p != nil {
				query["fullSet"] = eclipseFullSet190(p)
			}
		})
		api.OnCustomEvent("equipment:effects", func(payload any) {
			req, ok := payload.(*game.EquipmentEffectsRequest)
			if !ok || req == nil || req.Player == nil {
				return
			}
			if eclipseAtlatlIDs190[wornID(req.Player, game.WeaponSlot)] &&
				eclipseFullSet190(req.Player) {
				req.SetTexts = append(req.SetTexts, 43)
			}
		})
	},
}

// --- Frostweaver ----------------------------------------------------------

var (
	frostHelm190  = map[int]bool{29019: true, 29041: true, 29064: true, 29845: true}
	frostChest190 = map[int]bool{29013: true, 29037: true, 29058: true, 29843: true}
	frostLegs190  = map[int]bool{29016: true, 29039: true, 29061: true, 29844: true}
	frostSpear190 = map[int]bool{28988: true, 29849: true}
	// Bind/Snare/Entangle, Ancient ice, Arceuus grasps.
	frostSpellChance190 = map[int]float64{
		1572: 0.2, 1582: 0.2, 1592: 0.2,
		12861: 0.2, 12881: 0.2, 12871: 0.2, 12891: 0.2,
		21826: 0.5, 21829: 0.5, 21832: 0.5,
	}
)

const (
	frostEnabledAttr190 = "frostweaver:enabled"
	frostToggleVarbit   = 9870
	frostToggleButton   = (593 << 16) | 37
)

func frostWearsSet190(p *game.Player) bool {
	return p != nil && frostSpear190[wornID(p, game.WeaponSlot)] &&
		frostHelm190[wornID(p, game.HeadSlot)] &&
		frostChest190[wornID(p, game.BodySlot)] &&
		frostLegs190[wornID(p, game.LegSlot)]
}

var FrostweaverPlugin = plugins.Plugin{
	Name:        "Frostweaver",
	Description: "Blue Moon set effect: binding and ice casts sometimes add an instant spear attack.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Frostweaver", api)
		api.PersistAttribute(frostEnabledAttr190, false)
		api.OnInterfaceActionButton([]int{frostToggleButton},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				on, _ := p.GetAttribute(frostEnabledAttr190).(bool)
				on = !on
				p.SetAttribute(frostEnabledAttr190, on)
				value := 0
				if on {
					value = 1
				}
				game.SendVarbit(p, frostToggleVarbit, value)
				return true
			})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if on, _ := event.Player.GetAttribute(frostEnabledAttr190).(bool); on {
				game.SendVarbit(event.Player, frostToggleVarbit, 1)
			}
		})
		api.OnCustomEvent("magic:cast-committed", frostCommitted190)
		api.OnCustomEvent("equipment:effects", func(payload any) {
			req, ok := payload.(*game.EquipmentEffectsRequest)
			if ok && req != nil && frostWearsSet190(req.Player) {
				req.SetTexts = append(req.SetTexts, 42)
			}
		})
	},
}

// frostInReach190: footprints touch, diagonals included.
func frostInReach190(p *game.Player, target *game.Mobile) bool {
	if p.Location().Z != target.Location().Z {
		return false
	}
	size := 1
	if npc := target.AsNPC(); npc != nil && npc.Size() > size {
		size = npc.Size()
	}
	at, there := p.Location(), target.Location()
	dx := max(0, max(at.X-(there.X+size-1), there.X-at.X))
	dy := max(0, max(at.Y-(there.Y+size-1), there.Y-at.Y))
	return max(dx, dy) <= 1
}

func frostCommitted190(payload any) {
	event, ok := payload.(*game.MagicCastCommittedPayload)
	if !ok || event == nil || event.Player == nil || event.Spell == nil {
		return
	}
	p := event.Player
	if on, _ := p.GetAttribute(frostEnabledAttr190).(bool); !on {
		return
	}
	spell, ok := event.Spell.(interface{ SpellID() int })
	if !ok {
		return
	}
	chance, known := frostSpellChance190[spell.SpellID()]
	if !known || !frostWearsSet190(p) || p.GetCombat() == nil {
		return
	}
	target := p.GetCombat().Target()
	if target == nil || !target.IsRegistered() ||
		!frostInReach190(p, target) || randFloat190() >= chance {
		return
	}
	armed := p.GetCombat().IsSpecialActivated()
	if armed {
		p.GetCombat().SetSpecialActivated(false)
	}
	defer func() {
		if armed {
			p.GetCombat().SetSpecialActivated(true)
		}
	}()
	if game.CanAttackPermission(&p.Mobile, target, true, game.MeleeMethod) != game.CanAttackOK {
		return
	}
	game.AddPendingHit(game.NewPendingHitConfig(&p.Mobile, target,
		game.MeleeMethod, game.PendingHitConfig{Delay: 0}))
}

// --- VsHelm ---------------------------------------------------------------

const (
	vsHelmID            = 33247 // VS_HELM
	vsHelmFreeAttr190   = "vs-helm:free-special-until"
	vsHelmFreeTicks190  = 100
	vsHelmMessage190    = "V's helmet fills you with energy."
	vsHelmOrbVarbitName = "league_v_helm_special_active"
)

func vsHelmWorn190(p *game.Player) bool {
	return p != nil && wornID(p, game.HeadSlot) == vsHelmID &&
		leagueSix190("VsHelm", p)
}

func vsHelmStored190(p *game.Player) bool {
	return int64(attrNumber(p.GetAttribute(vsHelmFreeAttr190))) > cycle190("VsHelm")
}

func vsHelmOrb190(p *game.Player, shown bool) {
	if cacheDefs == nil {
		return
	}
	if varbit, ok, err := cacheDefs.GetVarbitId(vsHelmOrbVarbitName); err == nil && ok {
		value := 0
		if shown {
			value = 1
		}
		game.SendVarbit(p, varbit, value)
	}
}

func vsHelmClear190(p *game.Player) {
	p.SetAttribute(vsHelmFreeAttr190, 0)
	vsHelmOrb190(p, false)
}

var VsHelmPlugin = plugins.Plugin{
	Name:        "VsHelm",
	Description: "V's helm: a Leagues VI helm counting as an imbued slayer helmet, sometimes negating a hit and storing a free special attack.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("VsHelm", api)
		api.RegisterIncomingDamageModifier(vsHelmHit190)
		api.OnCustomEvent("combat-special:cost", vsHelmCost190)
		api.OnCustomEvent("slayer:helmet", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if p, _ := req["player"].(*game.Player); vsHelmWorn190(p) {
					req["worn"] = "imbued"
				}
			}
		})
	},
}

// vsHelmHit190 is the onPlayerHitModify leg over the
// incoming-damage modifier: 5% of a damaging hit becomes
// 0 and stores the free special (no stacking).
func vsHelmHit190(target *game.Mobile, hit *game.HitDamage, damage int) *int {
	if target == nil || damage < 1 {
		return nil
	}
	p := target.AsPlayer()
	if p == nil || !vsHelmWorn190(p) || randFloat190() >= 0.05 {
		return nil
	}
	hit.SetMask(game.HitMaskBlue)
	p.SendMessage(vsHelmMessage190)
	if !vsHelmStored190(p) {
		until := cycle190("VsHelm") + vsHelmFreeTicks190
		p.SetAttribute(vsHelmFreeAttr190, int(until))
		vsHelmOrb190(p, true)
		schedule189("VsHelm", vsHelmFreeTicks190, func(int) bool {
			if p.IsRegistered() &&
				int64(attrNumber(p.GetAttribute(vsHelmFreeAttr190))) == until {
				vsHelmClear190(p)
			}
			return true
		})
	}
	zero := 0
	return &zero
}

func vsHelmCost190(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := req["player"].(*game.Player)
	if p == nil || !vsHelmStored190(p) {
		return
	}
	req["cost"] = 0
	if req["phase"] == "drain" {
		vsHelmClear190(p)
	}
}

// --- DrygoreBlowpipe ------------------------------------------------------

const drygoreBlowpipeID = 30374 // DRYGORE_BLOWPIPE

// drygoreHitChance190 is the uniform-roll hit chance with
// the attack rolled `rolls` times, highest kept.
func drygoreHitChance190(attack, defence, rolls int) float64 {
	a := max(0, attack)
	d := max(0, defence)
	below := float64(min(d, a) + 1)
	var powerSum float64
	if rolls == 1 {
		powerSum = below * (below + 1) / 2
	} else {
		powerSum = below * (below + 1) * (2*below + 1) / 6
	}
	rest := float64(max(0, d-a)) * powInt190(float64(a+1), rolls)
	return 1 - (powerSum+rest)/(powInt190(float64(a+1), rolls)*float64(d+1))
}

func powInt190(base float64, exp int) float64 {
	out := 1.0
	for i := 0; i < exp; i++ {
		out *= base
	}
	return out
}

func drygoreWielded190(p *game.Player) bool {
	return p != nil && wornID(p, game.WeaponSlot) == drygoreBlowpipeID &&
		leagueSix190("DrygoreBlowpipe", p)
}

var DrygoreBlowpipePlugin = plugins.Plugin{
	Name:        "DrygoreBlowpipe",
	Description: "Drygore blowpipe: a Leagues VI blowpipe rolling accuracy twice and sometimes setting its target burning.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DrygoreBlowpipe", api)
		api.OnCombatHitRoll(drygoreRoll190)
		api.OnCombatHitResolved(drygoreBurn190)
	},
}

func drygoreRoll190(event *plugins.CombatHitRollEvent) {
	if event == nil || event.ForceAccurate ||
		event.CombatType != plugins.CombatTypeRanged ||
		event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	if !drygoreWielded190(p) {
		return
	}
	rolls := game.SpecialRollsMobiles(event.Attacker, event.Target,
		game.CombatTypeRanged, game.CombatTypeRanged, "")
	attack, defence := rolls.Attack, rolls.Defence
	single := drygoreHitChance190(attack, defence, 1)
	if single >= 1 {
		return
	}
	double := drygoreHitChance190(attack, defence, 2)
	if randFloat190() < (double-single)/(1-single) {
		event.ForceAccurate = true
	}
}

func drygoreBurn190(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)
	if p == nil || hit == nil || hit.CombatType() != game.CombatTypeRanged ||
		!hit.IsAccurate() || !hit.HandleAfterHitEffects() {
		return
	}
	shot := hit.FiredRangedShot()
	if shot == nil || shot.Weapon == nil || shot.Weapon.ID() != drygoreBlowpipeID ||
		!leagueSix190("DrygoreBlowpipe", p) || pactEcho190("DrygoreBlowpipe", hit) {
		return
	}
	if randFloat190() >= 0.25 {
		return
	}
	instance.emit("DrygoreBlowpipe", "combat:burn", map[string]any{
		"attacker": event.Attacker, "target": event.Target,
	})
}

// --- KingsBarrage ---------------------------------------------------------

const (
	kingsBarrageID        = 33251 // KINGS_BARRAGE
	kingsFreezeTicks190   = 24
	kingsFreezeAttr190    = "kings-barrage:freeze-disabled"
	kingsFreezeOnText190  = "The King's barrage will now freeze your targets."
	kingsFreezeOffText190 = "The King's barrage will now no longer freeze your target in place on hit."
)

var kingsIceHits190 sync.Map // *game.PendingHit -> bool

type kingsMethod190 struct{ game.CombatMethod }

func (m kingsMethod190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	p := attacker.AsPlayer()
	if p == nil {
		return m.CombatMethod.Hits(attacker, target)
	}
	delay := 1
	if hits := m.CombatMethod.Hits(attacker, target); len(hits) > 0 {
		delay = hits[0].Delay()
	}
	// Both bolts roll through the ranged method; the
	// halving modifier below reads the rolling marker.
	kingsRolling190.Store(p, false)
	bolt := game.NewPendingHitConfig(attacker, target, m,
		game.PendingHitConfig{Delay: delay})
	kingsRolling190.Store(p, true)
	ice := game.NewPendingHitConfig(attacker, target, m,
		game.PendingHitConfig{Delay: delay, ExperienceSkills: kingsIceSkills190(p)})
	kingsRolling190.Delete(p)
	kingsIceHits190.Store(ice, true)
	return []*game.PendingHit{bolt, ice}
}

// kingsIceSkills190 swaps Ranged for Magic in the XP
// skills (Longrange keeps Defence).
func kingsIceSkills190(p *game.Player) []int {
	if p.GetCombat() == nil {
		return []int{game.SkillMagic}
	}
	skills := p.GetCombat().FightType().Style.Skills(game.CombatTypeRanged)
	out := make([]int, 0, len(skills))
	for _, skill := range skills {
		if skill == game.SkillRanged {
			skill = game.SkillMagic
		}
		out = append(out, skill)
	}
	if len(out) == 0 {
		out = []int{game.SkillMagic}
	}
	return out
}

func (m kingsMethod190) HandleAfterHitEffects(hit *game.PendingHit) {
	if hit == nil {
		return
	}
	if _, ice := kingsIceHits190.LoadAndDelete(hit); !ice {
		return
	}
	p := hit.Attacker().AsPlayer()
	target := hit.Target()
	if p == nil || target == nil {
		return
	}
	if disabled, _ := p.GetAttribute(kingsFreezeAttr190).(bool); !disabled {
		game.FreezeTicks(target, kingsFreezeTicks190, nil, &p.Mobile, "ice")
	}
	instance.emit("KingsBarrage", "combat:ranged-ice-hit-landed",
		map[string]any{"attacker": p, "target": target, "hit": hit})
}

var (
	kingsRolling190 sync.Map // *game.Player -> bool (ice)
	kingsOnce190    sync.Once
)

var KingsBarragePlugin = plugins.Plugin{
	Name:        "KingsBarrage",
	Description: "King's barrage: a Leagues VI crossbow firing a bolt and a freezing ice bolt at once, each at half maximum hit.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("KingsBarrage", api)
		api.PersistAttribute(kingsFreezeAttr190, false)
		kingsOnce190.Do(func() {
			game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
				if attacker == nil || wornID(attacker, game.WeaponSlot) != kingsBarrageID ||
					!leagueSix190("KingsBarrage", attacker) {
					return nil
				}
				if attacker.GetCombat() != nil && attacker.GetCombat().IsSpecialActivated() {
					return nil
				}
				return kingsMethod190{game.RangedMethod}
			})
			game.RegisterRangedHitModifier(func(attacker *game.Mobile, maxHit int) int {
				p := attacker.AsPlayer()
				if p == nil {
					return maxHit
				}
				ice, rolling := kingsRolling190.Load(p)
				if !rolling {
					return maxHit
				}
				halved := maxHit / 2
				if ice == true {
					req := map[string]any{
						"attacker": p, "maxHit": halved, "baseMaxHit": halved,
					}
					instance.emit("KingsBarrage", "combat:ranged-ice-max-hit", req)
					if answered, ok := req["maxHit"].(int); ok {
						return answered
					}
				}
				return halved
			})
			game.RegisterRangedAccuracyModifier(func(attacker *game.Mobile, roll int) int {
				p := attacker.AsPlayer()
				if p == nil {
					return roll
				}
				if ice, rolling := kingsRolling190.Load(p); rolling && ice == true {
					req := map[string]any{
						"attacker": p, "attackRoll": roll, "baseAttackRoll": roll,
					}
					instance.emit("KingsBarrage", "combat:ranged-ice-attack-roll", req)
					if answered, ok := req["attackRoll"].(int); ok {
						return answered
					}
				}
				return roll
			})
		})
		api.OnCustomEvent("combat:bolt-proc-chance", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if p, _ := req["player"].(*game.Player); p != nil {
					if ice, rolling := kingsRolling190.Load(p); rolling && ice == true {
						req["chance"] = 0
					}
				}
			}
		})
		api.OnCustomEvent("combat:extra-hit", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if hit, _ := req["hit"].(*game.PendingHit); hit != nil {
					if _, ice := kingsIceHits190.Load(hit); ice {
						req["extra"] = true
					}
				}
			}
		})
		api.OnItemActionNamed("King's barrage",
			map[string]plugins.ItemActionHandler{
				"Toggle-Freeze": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					if !leagueSix190("KingsBarrage", p) {
						return true
					}
					disabled, _ := p.GetAttribute(kingsFreezeAttr190).(bool)
					p.SetAttribute(kingsFreezeAttr190, !disabled)
					if disabled {
						p.SendMessage(kingsFreezeOnText190)
					} else {
						p.SendMessage(kingsFreezeOffText190)
					}
					return true
				},
			}, nil)
	},
}

// --- Chinchompas ----------------------------------------------------------

var chinchompaIDs190 = map[int]bool{10033: true, 10034: true, 11959: true}

// Fuse accuracy by distance band (0-3, 4-6, 7+), by
// fight-type child id (short 0, medium 1, long 3).
var chinchompaFuse190 = map[int][3]int{
	0: {100, 75, 50},
	1: {75, 100, 75},
	3: {50, 75, 100},
}

type chinchompaMethod190 struct{ game.CombatMethod }

var (
	chinchompaSwinging190 sync.Map // *game.Player -> bool
	chinchompaPending190  sync.Map // *game.Player -> func()
)

func chinchompaPayPending190(p *game.Player) {
	if pay, ok := chinchompaPending190.LoadAndDelete(p); ok {
		pay.(func())()
	}
}

func (m chinchompaMethod190) Start(attacker, target *game.Mobile) {
	if p := attacker.AsPlayer(); p != nil {
		chinchompaPayPending190(p)
		chinchompaSwinging190.Store(p, true)
	}
	m.CombatMethod.Start(attacker, target)
}

func (m chinchompaMethod190) Finished(attacker, target *game.Mobile) {
	m.CombatMethod.Finished(attacker, target)
	if p := attacker.AsPlayer(); p != nil {
		chinchompaSwinging190.Delete(p)
		chinchompaPayPending190(p)
	}
}

func (m chinchompaMethod190) OnCombatEnded(fighter *game.Mobile) {
	if p := fighter.AsPlayer(); p != nil {
		chinchompaSwinging190.Delete(p)
		chinchompaPayPending190(p)
	}
	m.CombatMethod.OnCombatEnded(fighter)
}

func (m chinchompaMethod190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := m.CombatMethod.Hits(attacker, target)
	if len(hits) == 0 || !hits[0].IsAccurate() ||
		!game.AreaAttackSpreads(attacker, target) {
		return hits
	}
	p := attacker.AsPlayer()
	if p == nil {
		return hits
	}
	var candidates []*game.Mobile
	for _, npc := range p.LocalNPCs() {
		candidates = append(candidates, &npc.Mobile)
	}
	for _, other := range worldPlayers190(p) {
		candidates = append(candidates, &other.Mobile)
	}
	noRoll := false
	for _, candidate := range candidates {
		if game.CanAttackSecondaryTarget(attacker, target, candidate, 1) {
			hits = append(hits, game.NewPendingHitConfig(attacker, candidate, m,
				game.PendingHitConfig{Delay: hits[0].Delay(), RollAccuracy: &noRoll}))
		}
	}
	return hits
}

// worldPlayers190 is the world player list, falling back
// to the player's local list.
func worldPlayers190(p *game.Player) []*game.Player {
	if api := instance.apis["Chinchompas"]; api != nil {
		if players := api.WorldPlayers(); players != nil {
			return players
		}
	}
	return p.LocalPlayers()
}

func chinchompaWielded190(p *game.Player) (game.Item, bool) {
	if p == nil || p.Equipment() == nil {
		return game.Item{}, false
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot)
	return weapon, chinchompaIDs190[weapon.ID()]
}

var chinchompaOnce190 sync.Once

var ChinchompasPlugin = plugins.Plugin{
	Name:        "Chinchompas",
	Description: "Chinchompa weapons: fuse-based accuracy by distance, area explosion hitting nearby targets in multicombat, and one chinchompa used per throw.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Chinchompas", api)
		chinchompaOnce190.Do(func() {
			game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
				if _, ok := chinchompaWielded190(attacker); !ok {
					return nil
				}
				return chinchompaMethod190{game.RangedMethod}
			})
			game.RegisterRangedAccuracyModifier(func(attacker *game.Mobile, roll int) int {
				p := attacker.AsPlayer()
				if _, ok := chinchompaWielded190(p); !ok || p.GetCombat() == nil {
					return roll
				}
				fuse, known := chinchompaFuse190[p.GetCombat().FightType().ChildID]
				target := p.GetCombat().Target()
				if !known || target == nil {
					return roll
				}
				distance := max(abs190(p.Location().X-target.Location().X),
					abs190(p.Location().Y-target.Location().Y))
				band := 2
				if distance <= 3 {
					band = 0
				} else if distance <= 6 {
					band = 1
				}
				return roll * fuse[band] / 100
			})
			game.RegisterRangedAmmoHandler(nil, chinchompaConsume190)
		})
	},
}

func abs190(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func chinchompaConsume190(p *game.Player, _ game.Location, amount int) bool {
	weapon, ok := chinchompaWielded190(p)
	if !ok {
		return false
	}
	saving := map[string]any{
		"player": p, "itemId": weapon.ID(), "amount": amount,
		"saved": 0, "extra": 0,
	}
	instance.emit("Chinchompas", "ranged:ammo-saving", saving)
	saved := attrNumber(saving["saved"])
	if saved > amount {
		saved = amount
	}
	if saved < 0 {
		saved = 0
	}
	thrown := amount - saved
	extra := max(0, attrNumber(saving["extra"]))
	if thrown <= 0 && extra <= 0 {
		return true
	}
	pay := func() { chinchompaPay190(p, weapon, thrown, extra) }
	if _, swinging := chinchompaSwinging190.Load(p); swinging {
		chinchompaPending190.Store(p, pay)
	} else {
		pay()
	}
	return true
}

func chinchompaPay190(p *game.Player, weapon game.Item, thrown, extra int) {
	if p.Equipment() == nil {
		return
	}
	current := p.Equipment().ItemAt(game.WeaponSlot)
	if current.ID() != weapon.ID() {
		current = weapon
	}
	if thrown > 0 {
		current.DecrementAmountBy(thrown)
	}
	if extra > 0 {
		current.IncrementAmountBy(extra)
	}
	if current.Amount() <= 0 &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == weapon.ID() {
		p.SendMessage("You have run out of ammunition!")
		p.Equipment().SetItem(game.WeaponSlot, game.NewItem(-1, 0))
		game.AssignWeaponInterface(p)
	}
	p.Equipment().RefreshItems()
}
