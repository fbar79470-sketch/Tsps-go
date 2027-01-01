package smallbatch

// Phase 190 world: SulphurNagua, UndeadDruids,
// SkeletalWyvern, Wyrms, CamdozaalGolems, ShiloCart,
// CountDraynor, SirVyvin, SirRenitee, PlayerHitSounds.
// See batch190.go header for named gaps. NPC combat-XP
// multipliers (nagua 1.05, Count 0.025) and Count's garlic
// stat override have no Go seam and stay inert; the garlic
// max-hit bonus and silent HP cut do land.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared helpers -------------------------------------------------------

func mobileSize190(m *game.Mobile) int {
	if m == nil {
		return 1
	}
	if npc := m.AsNPC(); npc != nil && npc.Size() > 0 {
		return npc.Size()
	}
	return 1
}

// gap190 is the Chebyshev gap between footprints (0 overlap,
// 1 edge/diagonal adjacency), 99 cross-plane.
func gap190(a, b *game.Mobile) int {
	if a == nil || b == nil {
		return 99
	}
	from, to := a.Location(), b.Location()
	if from.Z != to.Z {
		return 99
	}
	aSize, bSize := mobileSize190(a), mobileSize190(b)
	dx := max(to.X-(from.X+aSize-1), from.X-(to.X+bSize-1), 0)
	dy := max(to.Y-(from.Y+aSize-1), from.Y-(to.Y+bSize-1), 0)
	return max(dx, dy)
}

// beside190 reports edge adjacency (not diagonal, not under).
func beside190(a, b *game.Mobile) bool {
	if a == nil || b == nil || a.Location().Z != b.Location().Z {
		return false
	}
	from, to := a.Location(), b.Location()
	aSize, bSize := mobileSize190(a), mobileSize190(b)
	dx := max(to.X-(from.X+aSize-1), from.X-(to.X+bSize-1), 0)
	dy := max(to.Y-(from.Y+aSize-1), from.Y-(to.Y+bSize-1), 0)
	return (dx == 1 && dy == 0) || (dx == 0 && dy == 1)
}

func npcDefInt190(npc *game.NPC, maxHit bool) int {
	if npc == nil {
		return 0
	}
	if maxHit {
		if def, ok := npc.Definition().(interface{ MaxHit() int }); ok {
			return def.MaxHit()
		}
		return 0
	}
	if def, ok := npc.Definition().(interface{ AttackSpeed() int }); ok {
		return def.AttackSpeed()
	}
	return 0
}

func npcSpeed190(attacker *game.Mobile) int {
	if npc := attacker.AsNPC(); npc != nil {
		if speed := npcDefInt190(npc, false); speed > 0 {
			return speed
		}
	}
	return 4
}

// scaleHit190 scales a rolled hit down to a style maximum
// when the definition maximum is higher, preserving the
// protection-prayer stage that follows.
func scaleHit190(hit *game.PendingHit, attacker *game.Mobile, styleMax int) {
	npc := attacker.AsNPC()
	defMax := npcDefInt190(npc, true)
	if defMax <= styleMax || styleMax < 0 {
		return
	}
	for _, splat := range hit.Hits() {
		splat.SetDamage(splat.Damage() * styleMax / defMax)
	}
	hit.UpdateTotalDamage()
}

func cacheSeq190(name string, fallback int) int {
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetSeqId(name); err == nil && ok {
			return id
		}
	}
	return fallback
}

func cacheSpot190(name string, fallback int) int {
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetSpotanimId(name); err == nil && ok {
			return id
		}
	}
	return fallback
}

func questStage190(from string, p *game.Player, key string) int {
	req := map[string]any{"player": p, "key": key, "stage": nil}
	instance.emit(from, "quest:get-stage", req)
	return attrNumber(req["stage"])
}

func questStarted190(from string, p *game.Player, key string) bool {
	req := map[string]any{"player": p, "key": key, "started": false}
	instance.emit(from, "quest:is-started", req)
	started, _ := req["started"].(bool)
	return started
}

// --- SulphurNagua ---------------------------------------------------------

type naguaMethod190 struct {
	game.BaseCombatMethod
	count   int
	special bool
}

func (m *naguaMethod190) Type() game.CombatType { return game.CombatTypeMelee }
func (m *naguaMethod190) AttackDistance(*game.Mobile) int {
	return 1
}
func (m *naguaMethod190) AttackSpeed(attacker *game.Mobile) int {
	if m.special {
		return 6
	}
	return npcSpeed190(attacker)
}
func (m *naguaMethod190) Start(attacker, target *game.Mobile) {
	m.special = m.count >= 5
	if !m.special {
		m.count++
		if npc := attacker.AsNPC(); npc != nil {
			attacker.PerformAnimation(attacker.GetAttackAnim(target), 0)
		}
		return
	}
	m.count = 0
	attacker.PerformAnimation(cacheSeq190("npc_djinn_01_magic", -1), 0)
	attacker.PerformGraphic(cacheSpot190("lizardshaman_spawn_explode", -1), 150, 75)
	victim := target.AsPlayer()
	if victim == nil {
		return
	}
	schedule189("SulphurNagua", 3, func(int) bool {
		if victim.IsRegistered() && gap190(attacker, &victim.Mobile) == 1 &&
			victim.Skills() != nil {
			victim.Skills().DecreaseCurrentLevel(game.SkillPrayer, 5, 0)
			dmg := game.NewHitDamage(5, game.HitMaskBlue).SetSplatTypes(59, 59)
			if combat := victim.GetCombat(); combat != nil && combat.HitQueue() != nil {
				combat.HitQueue().AddPendingDamage([]*game.HitDamage{dmg})
			}
		}
		return true
	})
}
func (m *naguaMethod190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if m.special {
		return []*game.PendingHit{}
	}
	return []*game.PendingHit{game.NewPendingHitConfig(attacker, target, m,
		game.PendingHitConfig{Delay: 1, HitAmount: 2, HitMaximumSplitCount: 2})}
}

var SulphurNaguaPlugin = plugins.Plugin{
	Name:        "SulphurNagua",
	Description: "Sulphur nagua: twin-splat melee, every sixth attack a prayer-draining special.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SulphurNagua", api)
		api.RegisterNpcCombatMethodProvider([]int{13033},
			func(*game.NPC) any { return &naguaMethod190{} }, false)
	},
}

// --- UndeadDruids ---------------------------------------------------------

type druidMethod190 struct {
	game.BaseCombatMethod
	magic bool
	dist  int
}

func druidMagicDelay190(dist int) int { return 2 + (1+dist)/3 }

func (m *druidMethod190) Type() game.CombatType {
	if m.magic {
		return game.CombatTypeMagic
	}
	return game.CombatTypeMelee
}
func (m *druidMethod190) AttackDistance(*game.Mobile) int {
	if m.magic {
		return 10
	}
	return 1
}
func (m *druidMethod190) AttackSpeed(attacker *game.Mobile) int {
	return npcSpeed190(attacker)
}
func (m *druidMethod190) Start(attacker, target *game.Mobile) {
	m.dist = gap190(attacker, target)
	m.magic = !beside190(attacker, target)
	if !m.magic {
		attacker.PerformAnimation(attacker.GetAttackAnim(target), 0)
		return
	}
	attacker.PerformAnimation(5571, 0)
	attacker.PerformGraphic(1678, 0, 0)
	if npc := attacker.AsNPC(); npc != nil {
		if victim := target.AsPlayer(); victim != nil {
			game.CreateProjectile(npc, victim, 1679, 61, 61+m.dist*10, 37, 30).
				WithAngle(10).WithProgress(96).SendProjectile()
		}
	}
}
func (m *druidMethod190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if !m.magic {
		hit := game.NewPendingHit(attacker, target, m, 1)
		scaleHit190(hit, attacker, 11)
		return []*game.PendingHit{hit}
	}
	hit := game.NewPendingHit(attacker, target, m, druidMagicDelay190(m.dist))
	scaleHit190(hit, attacker, 22)
	return []*game.PendingHit{hit}
}
func (m *druidMethod190) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.magic && hit != nil && hit.Target() != nil {
		hit.Target().PerformGraphic(1681, 0, 0)
		game.SendSound(hit.Target(), game.NewSound(135, 1, 0, 1))
	}
}

var UndeadDruidsPlugin = plugins.Plugin{
	Name:        "UndeadDruids",
	Description: "Undead druids fight hybrid: melee in reach, otherwise a magic bolt.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("UndeadDruids", api)
		api.RegisterNpcCombatMethodProvider([]int{2145},
			func(*game.NPC) any { return &druidMethod190{} }, false)
	},
}

// --- SkeletalWyvern -------------------------------------------------------

const (
	wyvernMelee190 = iota
	wyvernIceball190
	wyvernBreath190
)

type wyvernMethod190 struct {
	game.BaseCombatMethod
	attack int
	tail   bool
}

func wyvernChoice190(canMelee bool, dist int, roll float64) int {
	if canMelee {
		switch {
		case roll < 0.5:
			return wyvernMelee190
		case roll < 0.75:
			return wyvernIceball190
		default:
			return wyvernBreath190
		}
	}
	if dist > 5 {
		return wyvernIceball190
	}
	if roll < 0.5 {
		return wyvernIceball190
	}
	return wyvernBreath190
}

var wyvernShields190 = map[string]bool{
	"elemental shield": true, "mind shield": true,
	"dragonfire shield": true, "dragonfire ward": true,
	"ancient wyvern shield": true,
}

func wyvernShield190(p *game.Player) (shield, ancient bool) {
	if p == nil {
		return false, false
	}
	name := strings.ToLower(itemName189(p, wornID(p, game.ShieldSlot)))
	return wyvernShields190[name], name == "ancient wyvern shield"
}

func wyvernBreathMax190(p *game.Player) int {
	shield, _ := wyvernShield190(p)
	switch {
	case shield:
		return 10
	case p != nil && game.PrayerActive(&p.Mobile, game.PrayerProtectFromMagic):
		return 20
	default:
		return 50
	}
}

func (m *wyvernMethod190) Type() game.CombatType {
	switch m.attack {
	case wyvernIceball190:
		return game.CombatTypeRanged
	case wyvernBreath190:
		return game.CombatTypeMagic
	default:
		return game.CombatTypeMelee
	}
}
func (m *wyvernMethod190) AttackDistance(*game.Mobile) int {
	switch m.attack {
	case wyvernIceball190:
		return 6
	case wyvernBreath190:
		return 5
	default:
		return 1
	}
}
func (m *wyvernMethod190) AttackSpeed(attacker *game.Mobile) int {
	return npcSpeed190(attacker)
}
func (m *wyvernMethod190) Start(attacker, target *game.Mobile) {
	m.attack = wyvernChoice190(beside190(attacker, target),
		gap190(attacker, target), randFloat190())
	npc := attacker.AsNPC()
	victim := target.AsPlayer()
	switch m.attack {
	case wyvernMelee190:
		anim := 2985
		if m.tail {
			anim = 2986
		}
		m.tail = !m.tail
		attacker.PerformAnimation(anim, 0)
	case wyvernIceball190:
		attacker.PerformAnimation(2989, 0)
		attacker.PerformGraphic(499, 0, 0)
		if npc != nil && victim != nil {
			end := game.ArrivalCycles(attacker, target, 40, 10)
			game.CreateProjectile(npc, victim, 500, 40, end, 43, 31).SendProjectile()
		}
	case wyvernBreath190:
		attacker.PerformAnimation(2988, 0)
		if npc != nil && victim != nil {
			end := game.ArrivalCycles(attacker, target, 40, 10)
			game.CreateProjectile(npc, victim, 501, 40, end, 43, 31).SendProjectile()
		}
	}
}
func (m *wyvernMethod190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	switch m.attack {
	case wyvernBreath190:
		noAccuracy := false
		hit := game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{
			Delay:        game.TicksToLand(game.ArrivalCycles(attacker, target, 40, 10)),
			RollAccuracy: &noAccuracy,
		})
		maxHit := wyvernBreathMax190(target.AsPlayer())
		damage := int(randFloat190() * float64(maxHit+1))
		if damage > maxHit {
			damage = maxHit
		}
		for _, splat := range hit.Hits() {
			splat.SetDamage(damage)
		}
		hit.UpdateTotalDamage()
		hit.MarkProtectionBypassed()
		return []*game.PendingHit{hit}
	case wyvernIceball190:
		hit := game.NewPendingHit(attacker, target, m,
			game.TicksToLand(game.ArrivalCycles(attacker, target, 40, 10)))
		scaleHit190(hit, attacker, 13)
		return []*game.PendingHit{hit}
	default:
		hit := game.NewPendingHit(attacker, target, m, 1)
		scaleHit190(hit, attacker, 13)
		return []*game.PendingHit{hit}
	}
}
func (m *wyvernMethod190) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.attack != wyvernBreath190 || hit == nil || hit.Target() == nil {
		return
	}
	target := hit.Target()
	target.PerformGraphic(502, 0, 0)
	p := target.AsPlayer()
	shield, ancient := wyvernShield190(p)
	if ancient {
		return
	}
	protected := shield || (p != nil &&
		game.PrayerActive(target, game.PrayerProtectFromMagic))
	if protected && randFloat190() >= 1.0/7 {
		return
	}
	game.FreezeTicks(target, 11, nil, hit.Attacker(), "ice")
}

var SkeletalWyvernPlugin = plugins.Plugin{
	Name:        "SkeletalWyvern",
	Description: "Skeletal wyverns bite, spit iceballs and breathe freezing breath that shields blunt.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SkeletalWyvern", api)
		api.RegisterNpcCombatMethodProvider([]int{465, 466, 467, 468},
			func(*game.NPC) any { return &wyvernMethod190{} }, false)
	},
}

// --- Wyrms ----------------------------------------------------------------

type wyrmMethod190 struct {
	game.BaseCombatMethod
	wyrm  bool
	magic bool
}

func (m *wyrmMethod190) Type() game.CombatType {
	if m.magic {
		return game.CombatTypeMagic
	}
	return game.CombatTypeMelee
}
func (m *wyrmMethod190) AttackDistance(*game.Mobile) int {
	if m.magic {
		return 10
	}
	return 1
}
func (m *wyrmMethod190) AttackSpeed(attacker *game.Mobile) int {
	return npcSpeed190(attacker)
}
func (m *wyrmMethod190) Start(attacker, target *game.Mobile) {
	m.magic = m.wyrm && !beside190(attacker, target)
	if !m.magic {
		attacker.PerformAnimation(8270, 0)
		return
	}
	attacker.PerformAnimation(8271, 0)
	if npc := attacker.AsNPC(); npc != nil {
		if victim := target.AsPlayer(); victim != nil {
			end := game.ArrivalCycles(attacker, target, 46, 10)
			game.CreateProjectile(npc, victim, 1634, 51, end, 43, 22).SendProjectile()
		}
	}
}
func (m *wyrmMethod190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if !m.magic {
		hit := game.NewPendingHit(attacker, target, m, 1)
		if m.wyrm {
			scaleHit190(hit, attacker, 10)
		} else {
			scaleHit190(hit, attacker, 5)
		}
		return []*game.PendingHit{hit}
	}
	hit := game.NewPendingHit(attacker, target, m,
		game.TicksToLand(game.ArrivalCycles(attacker, target, 46, 10)))
	scaleHit190(hit, attacker, 13)
	return []*game.PendingHit{hit}
}
func (m *wyrmMethod190) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.magic && hit != nil && hit.Target() != nil && hit.IsAccurate() {
		hit.Target().PerformGraphic(1635, 100, 0)
	}
}

var WyrmsPlugin = plugins.Plugin{
	Name:        "Wyrms",
	Description: "Wyrms bite beside their target and cast otherwise; wyrmlings only bite.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Wyrms", api)
		api.RegisterNpcCombatMethodProvider([]int{8610, 8611},
			func(*game.NPC) any { return &wyrmMethod190{wyrm: true} }, false)
		api.RegisterNpcCombatMethodProvider([]int{13031, 13032, 16296, 16297},
			func(*game.NPC) any { return &wyrmMethod190{} }, false)
	},
}

// --- CamdozaalGolems ------------------------------------------------------

var camdozaalRocks190 = map[string]struct {
	golem   string
	members bool
}{
	"camdozaal_golem_flawed_rock": {"camdozaal_golem_flawed", false},
	"camdozaal_golem_mind_rock":   {"camdozaal_golem_mind", false},
	"camdozaal_golem_body_rock":   {"camdozaal_golem_body", false},
	"camdozaal_golem_chaos_rock":  {"camdozaal_golem_chaos", true},
}

var camdozaalAwake190 sync.Map  // *game.Player -> *game.NPC
var camdozaalRising190 sync.Map // *game.NPC -> bool

func camdozaalDisintegrate190(npc *game.NPC) {
	if npc == nil {
		return
	}
	owner := npc.Owner()
	if owner != nil {
		if current, ok := camdozaalAwake190.Load(owner); ok && current == npc {
			camdozaalAwake190.Delete(owner)
		}
	}
	rising, _ := camdozaalRising190.LoadAndDelete(npc)
	npc.SetOwner(nil)
	if rising == true {
		return
	}
	if combat := npc.GetCombat(); combat != nil {
		combat.Reset()
		combat.ClearDamageMap()
	}
	npc.SetHitpoints(0)
}

func camdozaalAwaken190(event *plugins.NpcInteractionEvent) bool {
	p, npc := event.Player, event.NPC
	if p == nil || npc == nil {
		return false
	}
	if _, awake := camdozaalAwake190.Load(p); awake || npc.Owner() != nil {
		p.SendMessage("You're already in combat with a golem. There's no time to awaken another.")
		return true
	}
	// Resolve the rock through the cache by content id.
	var rock struct {
		golem   string
		members bool
	}
	found := false
	if cacheDefs != nil {
		for name, entry := range camdozaalRocks190 {
			if id, ok, err := cacheDefs.GetNpcId(name); err == nil && ok &&
				id == npc.ContentID() {
				rock, found = entry, true
				break
			}
		}
	}
	if !found {
		return true // cache-less Awaken refuses
	}
	api := instance.apis["CamdozaalGolems"]
	if rock.members && (api == nil || !api.MembersWorld()) {
		p.SendMessage("You need to be on a members' world to awaken this golem.")
		return true
	}
	golemID, ok, err := cacheDefs.GetNpcId(rock.golem)
	if err != nil || !ok {
		return true
	}
	npc.SetOwner(p)
	camdozaalAwake190.Store(p, npc)
	camdozaalRising190.Store(npc, true)
	if q := npc.MovementQueue(); q != nil {
		q.Reset(true)
		q.SetBlockMovement(true)
	}
	npc.PerformAnimation(cacheSeq190("ancient_guardian_awaken", 8944), 0)
	schedule189("CamdozaalGolems", 4, func(int) bool {
		camdozaalRising190.Delete(npc)
		if npc.Owner() != p {
			return true
		}
		npc.SetNpcTransformationID(golemID)
		if def := npc.Definition(); def != nil && def.Hitpoints() > 0 {
			npc.SetHitpoints(def.Hitpoints())
		}
		if q := npc.MovementQueue(); q != nil {
			q.SetBlockMovement(false)
		}
		if p.IsRegistered() {
			if combat := npc.GetCombat(); combat != nil {
				combat.Attack(&p.Mobile)
			}
		}
		return true
	})
	return true
}

var CamdozaalGolemsPlugin = plugins.Plugin{
	Name:        "CamdozaalGolems",
	Description: "Awaken Camdozaal rubble into a golem that fights its awakener and crumbles when they leave.",
	Register: func(api *plugins.Api) {
		instance.remember("CamdozaalGolems", api)
		api.OnNpcInteraction("<col=00ffff>Rubble</col>",
			map[string]plugins.NpcInteractionHandler{"Awaken": camdozaalAwaken190})
		area := game.NewArea("Camdozaal", []game.Boundary{
			game.NewBoundary(2897, 3047, 5757, 5869, 0),
		})
		area.ProcessHook = func(actor game.AreaActor) {
			p := actor.AsPlayer()
			if p == nil {
				return
			}
			instance.emit("CamdozaalGolems", "camdozaal:area-process",
				map[string]any{"player": p})
			if npcAny, ok := camdozaalAwake190.Load(p); ok {
				npc := npcAny.(*game.NPC)
				if npc.Location().Z != p.Location().Z ||
					gap190(&p.Mobile, &npc.Mobile) > 16 {
					camdozaalDisintegrate190(npc)
				}
			}
		}
		area.PostEnterHook = func(actor game.AreaActor) {
			if p := actor.AsPlayer(); p != nil {
				instance.emit("CamdozaalGolems", "camdozaal:area-enter",
					map[string]any{"player": p})
			}
		}
		area.PostLeaveHook = func(actor game.AreaActor, _ bool) {
			p := actor.AsPlayer()
			if p == nil {
				return
			}
			instance.emit("CamdozaalGolems", "camdozaal:area-leave",
				map[string]any{"player": p})
			if npcAny, ok := camdozaalAwake190.Load(p); ok {
				camdozaalDisintegrate190(npcAny.(*game.NPC))
			}
		}
		api.RegisterArea(area)
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NPC != nil {
				if owner := event.NPC.Owner(); owner != nil {
					if current, ok := camdozaalAwake190.Load(owner); ok &&
						current == event.NPC {
						camdozaalAwake190.Delete(owner)
					}
				}
				camdozaalRising190.Delete(event.NPC)
				event.NPC.SetOwner(nil)
			}
		})
	},
}

// --- ShiloCart ------------------------------------------------------------

type shiloDriver190 struct {
	npcID       int
	destination string
	landing     game.Location
	cartID      int
	before      string
	normal      string
	elite       string
}

var shiloDrivers190 = []shiloDriver190{
	{5356, "Shilo Village", game.Location{X: 2834, Y: 2951}, 2230,
		"standard-dialogue-before-shilo-village",
		"standard-dialogue-after-shilo-village-if-the-player-hasn-t-completed-the-elite-karamja-diary",
		"standard-dialogue-after-shilo-village-if-the-player-has-completed-the-elite-karamja-diary"},
	{5357, "Brimhaven", game.Location{X: 2776, Y: 3214}, 2265,
		"talking-to-vigroy-before-completing-shilo-village",
		"standard-dialogue-if-the-player-hasn-t-completed-the-elite-karamja-diary",
		"standard-dialogue-if-the-player-has-completed-the-elite-karamja-diary"},
}

var shiloFares190 sync.Map // *game.Player -> int

func shiloFare190(coins int) int {
	return min(max(coins*5/100, 10), 200)
}

func shiloQuoted190(p *game.Player) int {
	if fare, ok := shiloFares190.Load(p); ok {
		return fare.(int)
	}
	coins := 0
	if p.Inventory() != nil {
		coins = p.Inventory().GetAmount(coinsID189)
	}
	fare := shiloFare190(coins)
	shiloFares190.Store(p, fare)
	return fare
}

func shiloDriverByID190(id int) *shiloDriver190 {
	for i := range shiloDrivers190 {
		if shiloDrivers190[i].npcID == id {
			return &shiloDrivers190[i]
		}
	}
	return nil
}

func shiloRide190(p *game.Player, driver *shiloDriver190, fare int, payFare bool) {
	if !questComplete189("ShiloCart", p, "shilo_village") {
		p.SendMessage("You must complete Shilo Village before using the cart service.")
		return
	}
	if diaryComplete189("ShiloCart", p, "karamja", "elite") {
		fare = 0
	}
	if fare > 0 {
		if p.Inventory() == nil || p.Inventory().GetAmount(coinsID189) < fare {
			return
		}
		p.Inventory().DeleteNumber(coinsID189, fare)
		p.Inventory().RefreshItems()
	}
	from := p.Location()
	p.SetLocation(driver.landing)
	if payFare {
		p.SendMessage("You feel tired from the journey, but at least you didn't have to walk all that distance.")
	}
	instance.emit("ShiloCart", "shilo-cart:arrived", map[string]any{
		"player": p, "from": from, "to": driver.landing,
	})
}

var ShiloCartPlugin = plugins.Plugin{
	Name:        "ShiloCart",
	Description: "Hajedy and Vigroy cart you between Brimhaven and Shilo Village for a fare, free with the elite Karamja diary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ShiloCart", api)
		api.OnNpcDialogueVariant(func(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if ctx == nil || ctx.Player == nil {
				return nil
			}
			driver := shiloDriverByID190(ctx.NpcID)
			if driver == nil {
				return nil
			}
			shiloFares190.Delete(ctx.Player)
			if !questComplete189("ShiloCart", ctx.Player, "shilo_village") {
				return plugins.DialogueVariant(driver.before)
			}
			shiloQuoted190(ctx.Player)
			if diaryComplete189("ShiloCart", ctx.Player, "karamja", "elite") {
				return plugins.DialogueVariant(driver.elite)
			}
			return plugins.DialogueVariant(driver.normal)
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil ||
				shiloDriverByID190(event.NpcID) == nil {
				return nil
			}
			coins := 0
			if event.Player.Inventory() != nil {
				coins = event.Player.Inventory().GetAmount(coinsID189)
			}
			var answer bool
			switch event.Text {
			case "If the player has enough coins:":
				answer = coins >= shiloQuoted190(event.Player)
			case "If the player doesn't have enough coins:":
				answer = coins < shiloQuoted190(event.Player)
			default:
				return nil
			}
			return &answer
		})
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if !ok || event == nil || event.Player == nil ||
				shiloDriverByID190(event.NPCID) == nil {
				return
			}
			event.Text = strings.ReplaceAll(event.Text, "[amount]",
				fmt.Sprintf("%d", shiloQuoted190(event.Player)))
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil || event.Player == nil {
				return
			}
			driver := shiloDriverByID190(event.NPCID)
			if driver == nil ||
				event.Text != "The player is transported to "+driver.destination {
				return
			}
			event.Handled = true
			shiloRide190(event.Player, driver, shiloQuoted190(event.Player), false)
		})
		for i := range shiloDrivers190 {
			driver := &shiloDrivers190[i]
			api.OnObjectFirstClick([]int{driver.cartID},
				func(event *plugins.ObjectInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					if strings.Contains(strings.ToLower(event.Option), "pay") {
						shiloRide190(event.Player, driver, 200, true)
						return true
					}
					req := map[string]any{
						"player": event.Player, "npcId": driver.npcID, "handled": false,
					}
					instance.emit("ShiloCart", "npc-dialogue:start", req)
					return true
				})
		}
		for _, name := range []string{"Hajedy", "Vigroy"} {
			api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
				"Pay-fare": func(event *plugins.NpcInteractionEvent) bool {
					if driver := shiloDriverByID190(event.NpcID); driver != nil {
						shiloRide190(event.Player, driver, 200, true)
						return true
					}
					return false
				},
			})
		}
	},
}

// --- CountDraynor ---------------------------------------------------------

const (
	countCoffin190   = 46237
	countRisingID190 = 3482
	countID190       = 3481
	garlicID190      = 1550
	countWeakened190 = "count-draynor:weakened-until"
	countPending190  = "count_draynor:pending_instance"
)

var countEncounters190 sync.Map // *game.Player -> *game.NPC
var countOnce190 sync.Once

func countGarlic190(p *game.Player) bool {
	return p != nil && p.Inventory() != nil &&
		p.Inventory().GetAmount(garlicID190) > 0
}

func countDisplay190(p *game.Player, coffin plugins.GameObject, id int) plugins.GameObject {
	api := instance.apis["CountDraynor"]
	if api == nil || coffin == nil {
		return coffin
	}
	return replaceTree(api, coffin, id)
}

func countClaim190(p *game.Player, coffin plugins.GameObject) {
	if npcAny, ok := countEncounters190.Load(p); ok {
		npc := npcAny.(*game.NPC)
		if npc.CurrentHitpoints() > 0 {
			if combat := npc.GetCombat(); combat != nil {
				combat.Attack(&p.Mobile)
			}
			return
		}
		countEncounters190.Delete(p)
	}
	if questComplete189("CountDraynor", p, "vampyre_slayer") ||
		!questStarted190("CountDraynor", p, "vampyre_slayer") {
		p.SendMessage("The coffin is empty.")
		return
	}
	api := instance.apis["CountDraynor"]
	if api == nil {
		return
	}
	current := coffin
	var rising, count *game.NPC
	schedule189("CountDraynor", 1, func(tick int) bool {
		switch tick {
		case 1:
			current = countDisplay190(p, current, 11208)
		case 5:
			if objects := api.GetObjectManager(); objects != nil && current != nil {
				objects.Deregister(current, true)
			}
			rising = api.SpawnNpc(countRisingID190,
				game.Location{X: 3077, Y: 9775}, p)
			if rising != nil {
				rising.SetOwner(p)
				rising.SetOwnerOnly(true)
				rising.PerformAnimation(3114, 0)
			}
		case 9:
			current = game.NewGameObject(countCoffin190,
				game.Location{X: 3077, Y: 9774}, 10, 0, p.PrivateArea())
			if objects := api.GetObjectManager(); objects != nil {
				objects.Register(current, true)
			}
		case 10:
			if rising != nil {
				api.RemoveNpc(rising)
			}
			count = api.SpawnNpc(countID190, game.Location{X: 3078, Y: 9774}, p)
			if count != nil {
				count.SetOwner(p)
				count.SetOwnerOnly(true)
				count.PerformAnimation(3115, 0)
				countEncounters190.Store(p, count)
			}
			current = countDisplay190(p, current, 2615)
		case 11:
			if count != nil {
				if combat := count.GetCombat(); combat != nil {
					combat.Attack(&p.Mobile)
				}
				// Regen 1 HP every 5 ticks while alive.
				schedule189("CountDraynor", 5, func(int) bool {
					if count.CurrentHitpoints() <= 0 {
						return true
					}
					maxHP := count.Definition().Hitpoints()
					if count.CurrentHitpoints() < maxHP {
						count.SetHitpoints(count.CurrentHitpoints() + 1)
					}
					return false
				})
			}
		case 14:
			countDisplay190(p, current, countCoffin190)
			return true
		}
		return false
	})
}

var CountDraynorPlugin = plugins.Plugin{
	Name:        "CountDraynor",
	Description: "Count Draynor rises from his coffin during Vampyre Slayer; garlic weakens him.",
	Register: func(api *plugins.Api) {
		instance.remember("CountDraynor", api)
		countOnce190.Do(func() {
			bonus := func(attacker *game.Mobile, maxHit int) int {
				p := attacker.AsPlayer()
				if p == nil || !countGarlic190(p) {
					return maxHit
				}
				if combat := attacker.GetCombat(); combat != nil {
					if target := combat.Target(); target != nil {
						if npc := target.AsNPC(); npc != nil &&
							npc.ContentID() == countID190 {
							return maxHit + 1
						}
					}
				}
				return maxHit
			}
			game.RegisterMeleeHitModifier(bonus)
			game.RegisterRangedHitModifier(bonus)
			game.RegisterMagicHitModifier(bonus)
		})
		api.OnCustomEvent("ladders:climb", func(payload any) {
			event, ok := payload.(*ladders.ClimbClaimEvent)
			if !ok || event == nil || event.Handled || event.Player == nil {
				return
			}
			var name string
			var dest game.Location
			switch event.ObjectID {
			case 2616:
				name, dest = "ladders:climbDown", game.Location{X: 3077, Y: 9772}
			case 2617:
				name, dest = "ladders:climbUp", game.Location{X: 3116, Y: 3356}
			default:
				return
			}
			event.Handled = true
			event.Player.SetAttribute(countPending190, true)
			instance.emit("CountDraynor", name, &ladders.ClimbEvent{
				Player: event.Player, ObjectID: event.ObjectID, Destination: &dest,
			})
		})
		api.OnCustomEvent("count-draynor:arriving", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if p, _ := req["player"].(*game.Player); p != nil {
					p.SetAttribute(countPending190, true)
				}
			}
		})
		api.OnObjectFirstClick([]int{countCoffin190},
			func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				countClaim190(event.Player, event.Object)
				return true
			})
		api.OnCombatHitRoll(func(event *plugins.CombatHitRollEvent) {
			if event == nil || event.Attacker == nil || event.Target == nil {
				return
			}
			p := event.Attacker.AsPlayer()
			npc := event.Target.AsNPC()
			if p == nil || npc == nil || npc.ContentID() != countID190 ||
				!countGarlic190(p) {
				return
			}
			if npc.CurrentHitpoints() < npc.Definition().Hitpoints() {
				return
			}
			if int64(attrNumber(npc.GetAttribute(countWeakened190))) >
				cycle190("CountDraynor") {
				return
			}
			if event.CombatType == plugins.CombatTypeMagic {
				if combat := p.GetCombat(); combat == nil ||
					combat.AutoCastSpell() == nil {
					return
				}
			}
			npc.SetAttribute(countWeakened190,
				int(cycle190("CountDraynor")+50))
			if npc.CurrentHitpoints() > 1 {
				npc.SetHitpoints(max(1, npc.CurrentHitpoints()-10))
			}
			p.SendMessage("The vampyre seems to weaken.")
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == countID190 && event.NPC != nil {
				if owner := event.NPC.Owner(); owner != nil {
					countEncounters190.Delete(owner)
				}
			}
		})
		api.OnCustomEvent("bestiary:encounters", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if ids, ok := req["npcIds"].(map[int]bool); ok {
					ids[countID190] = true
				}
			}
		})
	},
}

// --- SirVyvin -------------------------------------------------------------

const (
	vyvinScore190    = "white-knights:kill-score"
	vyvinRanked190   = "white-knights:was-ranked"
	vyvinBonus190    = "white-knights:wanted-bonus"
	vyvinHighest190  = "white-knights:highest-rank"
	vyvinMaxScore190 = 1300
)

var vyvinRanks190 = []struct {
	name  string
	score int
	shop  int
}{
	{"Novice", 100, 1381}, {"Peon", 200, 1380}, {"Page", 300, 1379},
	{"Noble", 500, 1378}, {"Adept", 800, 1377}, {"Master", 1300, 1376},
}

var vyvinStepShops190 = map[string]int{
	"1dwanl": 1380, "Vp8GI7": 1379, "dv77EL": 1378,
	"mNB6dJ": 1377, "v6AAxZ": 1376,
}

func vyvinRankIndex190(score int) int {
	index := -1
	for i, rank := range vyvinRanks190 {
		if score >= rank.score {
			index = i
		}
	}
	return index
}

func vyvinScoreOf190(p *game.Player) int {
	return min(max(attrNumber(p.GetAttribute(vyvinScore190)), 0), vyvinMaxScore190)
}

func vyvinAddScore190(p *game.Player, delta int, announce bool) {
	before := vyvinRankIndex190(vyvinScoreOf190(p))
	score := min(max(vyvinScoreOf190(p)+delta, 0), vyvinMaxScore190)
	p.SetAttribute(vyvinScore190, score)
	after := vyvinRankIndex190(score)
	if after >= 0 {
		p.SetAttribute(vyvinRanked190, true)
		if after > attrNumber(p.GetAttribute(vyvinHighest190))-1 {
			p.SetAttribute(vyvinHighest190, after+1)
		}
	}
	if announce && after > before && after >= 0 &&
		after+1 >= attrNumber(p.GetAttribute(vyvinHighest190)) {
		p.SendMessage(fmt.Sprintf(
			"Congratulations! You are now a White Knight %s!",
			vyvinRanks190[after].name))
	}
}

func vyvinWantedBonus190(p *game.Player, announce bool) {
	if done, _ := p.GetAttribute(vyvinBonus190).(bool); done {
		return
	}
	if !questComplete189("SirVyvin", p, "wanted") {
		return
	}
	p.SetAttribute(vyvinBonus190, true)
	vyvinAddScore190(p, 100, announce)
}

func vyvinKillValue190(npc *game.NPC, score int) int {
	if npc == nil || npc.ContentID() == 1545 || npc.ContentID() == 4331 {
		return 0
	}
	name := strings.ToLower(npcName189(npc))
	switch {
	case name == "elite black knight":
		return 12
	case name == "elite dark warrior" || name == "elite dark ranger" ||
		name == "elite dark mage":
		return 6
	case name == "black knight" || name == "black knight ":
		return 1
	case name == "white knight":
		if vyvinRankIndex190(score) >= len(vyvinRanks190)-1 {
			return 0
		}
		return -1
	}
	return 0
}

var SirVyvinPlugin = plugins.Plugin{
	Name:        "SirVyvin",
	Description: "Sir Vyvin ranks White Knights by black-knight kills after Wanted! and opens the rank armoury.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SirVyvin", api)
		api.PersistAttribute(vyvinScore190, 0)
		api.PersistAttribute(vyvinRanked190, false)
		api.PersistAttribute(vyvinBonus190, false)
		api.PersistAttribute(vyvinHighest190, 0)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil {
				vyvinWantedBonus190(event.Player, false)
			}
		})
		api.OnCustomEvent("quest:completed", func(payload any) {
			if event, ok := payload.(*game.QuestCompletedEvent); ok &&
				event != nil && event.Key == "wanted" && event.Player != nil {
				vyvinWantedBonus190(event.Player, true)
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil || event.NPC == nil {
				return
			}
			p := event.Killer
			value := vyvinKillValue190(event.NPC, vyvinScoreOf190(p))
			if value == 0 {
				return
			}
			if value > 0 && questStage190("SirVyvin", p, "wanted") < 4 &&
				!questComplete189("SirVyvin", p, "wanted") {
				return
			}
			vyvinAddScore190(p, value, true)
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil || event.NpcID != 4736 {
				return nil
			}
			p := event.Player
			if !questComplete189("SirVyvin", p, "wanted") {
				return nil
			}
			text := strings.ToLower(event.Text)
			rank := vyvinRankIndex190(vyvinScoreOf190(p))
			wasRanked, _ := p.GetAttribute(vyvinRanked190).(bool)
			var answer bool
			switch {
			case strings.Contains(text, "unrated") || strings.Contains(text, "become unranked"):
				answer = wasRanked && rank < 0
			case strings.Contains(text, "unranked"):
				answer = rank < 0
			default:
				matched := false
				for i, r := range vyvinRanks190 {
					if strings.Contains(text, strings.ToLower(r.name)+" rank") {
						answer, matched = rank == i, true
					}
				}
				if !matched {
					return nil
				}
			}
			return &answer
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil || event.Player == nil || event.NPCID != 4736 ||
				event.Action != "open_interface" {
				return
			}
			shopID, known := vyvinStepShops190[event.StepID]
			p := event.Player
			rank := vyvinRankIndex190(vyvinScoreOf190(p))
			if !known || rank < 0 || vyvinRanks190[rank].shop != shopID ||
				!questComplete189("SirVyvin", p, "wanted") {
				return
			}
			event.Handled = true
			at := p.Location()
			schedule189("SirVyvin", 1, func(int) bool {
				if p.Location() != at {
					return true
				}
				if api := instance.apis["SirVyvin"]; api != nil && api.Core() != nil {
					if manager := api.Core().ShopManager(); manager != nil &&
						manager.HasShop(shopID) {
						manager.Open(p, shopID, true)
					}
				}
				return true
			})
		})
	},
}

// --- SirRenitee -----------------------------------------------------------

const (
	reniteeCrest190 = "heraldry:crest"
	reniteeCost190  = 5000
	reniteeMoney190 = 500000
	reniteeNPCID190 = 3100
)

var reniteeCrests190 = []string{
	"Shield of Arrav", "Asgarnia", "Dorgeshuun symbol", "Dragon",
	"Fairy", "Guthix", "HAM", "Horse", "Jogre", "Kandarin",
	"Misthalin", "Money", "Saradomin", "Skull", "Varrock", "Zamorak",
}

var reniteeNames190 = map[string]string{
	"Shield of Arrav":   "the Shield of Arrav",
	"Asgarnia":          "the symbol of Asgarnia",
	"Dorgeshuun symbol": "the Dorgeshuun symbol",
	"Dragon":            "a dragon",
	"Fairy":             "a fairy",
	"Guthix":            "the symbol of Guthix",
	"HAM":               "the symbol of the HAM cult",
	"Horse":             "a horse",
	"Jogre":             "a jungle ogre",
	"Kandarin":          "the symbol of Kandarin",
	"Misthalin":         "the symbol of Misthalin",
	"Money":             "a money bag",
	"Saradomin":         "the symbol of Saradomin",
	"Skull":             "a skull",
	"Varrock":           "the symbol of Varrock",
	"Zamorak":           "the symbol of Zamorak",
}

var reniteeConfirm190 = map[string]string{
	"Asgarnia":          "Ah, splendid, splendid.",
	"Dorgeshuun symbol": "Ah yes, our new neighbours under Lumbridge.",
	"Dragon":            "I see you are a mighty dragon-slayer!",
	"Fairy":             "Hmm, mmm, yes, everyone likes pretty fairies.",
	"Guthix":            "Guthix, god of balance!",
	"HAM":               "Hmm, I'm not sure I like that HAM group",
	"Horse":             "Ah, I see you've brought a toy horse",
	"Jogre":             "A Jungle Ogre, eh?",
	"Kandarin":          "Our neighbours in the west?",
	"Misthalin":         "Ah, the fair land of Lumbridge and Varrock.",
	"Money":             "Thank you very much! You may now use a money-bag",
	"Saradomin":         "Ah, the great god Saradomin!",
	"Skull":             "Of... of course you can have a skull symbol",
	"Varrock":           "Ah, Varrock, a fine city!",
	"Zamorak":           "The god of Chaos?",
}

var reniteePending190 sync.Map // *game.Player -> string

func reniteeCostOf190(crest string) int {
	if crest == "Money" {
		return reniteeMoney190
	}
	return reniteeCost190
}

func reniteeCrestFor190(p *game.Player) string {
	if saved, _ := p.GetAttribute(reniteeCrest190).(string); reniteeNames190[saved] != "" {
		return saved
	}
	index := int(randFloat190() * float64(len(reniteeCrests190)))
	if index >= len(reniteeCrests190) {
		index = len(reniteeCrests190) - 1
	}
	crest := reniteeCrests190[index]
	p.SetAttribute(reniteeCrest190, crest)
	return crest
}

func reniteeChange190(p *game.Player, crest string) bool {
	cost := reniteeCostOf190(crest)
	if p.Inventory() == nil || p.Inventory().GetAmount(coinsID189) < cost {
		p.SendMessage("I don't have that much money on me.")
		return false
	}
	previous := reniteeCrestFor190(p)
	p.Inventory().DeleteNumber(coinsID189, cost)
	p.Inventory().RefreshItems()
	p.SetAttribute(reniteeCrest190, crest)
	reniteePending190.Delete(p)
	instance.emit("SirRenitee", "sir-renitee:crest-changed", map[string]any{
		"player": p, "crest": crest, "previous": previous,
	})
	return true
}

func reniteeCoins190(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(coinsID189)
}

func reniteeHasHorse190(p *game.Player) bool {
	if p.Inventory() == nil {
		return false
	}
	for _, id := range []int{2520, 2521, 2522, 2523, 2524, 2525, 2526, 2527,
		14304, 14305, 14306, 14307} {
		if p.Inventory().GetAmount(id) > 0 {
			return true
		}
	}
	return false
}

var SirReniteePlugin = plugins.Plugin{
	Name:        "SirRenitee",
	Description: "Sir Renitee, Falador's herald: reports a player's family crest and repaints it for a fee.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SirRenitee", api)
		api.PersistAttribute(reniteeCrest190)
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil || event.NpcID != reniteeNPCID190 ||
				!event.HasStepID {
				return nil
			}
			p := event.Player
			var answer bool
			switch event.StepID {
			case "PgNKW-":
				answer = p.Skills() != nil &&
					p.Skills().CurrentLevel(game.SkillConstruction) < 16
			case "bWcmMN":
				answer = reniteeCoins190(p) < reniteeCost190
			case "lz_O44":
				answer = reniteeCoins190(p) >= reniteeCost190
			case "OIPV81":
				answer = reniteeCoins190(p) < reniteeMoney190
			case "5tDf73":
				answer = reniteeCoins190(p) >= reniteeMoney190
			case "rS9uI_", "MybEzI", "DLb4xv":
				answer = p.Skills() != nil &&
					p.Skills().MaxLevel(game.SkillPrayer) < 70
			case "hXd87x", "m7Lfzz", "pSHrf2":
				answer = p.Skills() != nil &&
					p.Skills().MaxLevel(game.SkillPrayer) >= 70
			case "j62EZO":
				answer = !questComplete189("SirRenitee", p, "shield_of_arrav")
			case "ymQodA":
				answer = questComplete189("SirRenitee", p, "shield_of_arrav")
			case "PejgPW":
				answer = !questComplete189("SirRenitee", p, "the_lost_tribe")
			case "dKyN-7":
				answer = questComplete189("SirRenitee", p, "the_lost_tribe")
			case "qg8aZe":
				answer = !questComplete189("SirRenitee", p, "dragon_slayer_i")
			case "irbW7_":
				answer = questComplete189("SirRenitee", p, "dragon_slayer_i")
			case "_aZ7ih":
				answer = !questComplete189("SirRenitee", p, "lost_city")
			case "gB8hQ4":
				answer = questComplete189("SirRenitee", p, "lost_city")
			case "aSgK_x":
				answer = !reniteeHasHorse190(p)
			case "dtgqEg":
				answer = reniteeHasHorse190(p)
			case "ihsYOW":
				answer = !p.IsSkulled()
			case "FjSslP":
				answer = p.IsSkulled()
			default:
				return nil
			}
			return &answer
		})
		api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
			event, ok := payload.(*game.NpcDialogueChoiceEvent)
			if !ok || event == nil || event.Player == nil ||
				event.NPCID != reniteeNPCID190 {
				return
			}
			if reniteeNames190[event.Option] != "" {
				reniteePending190.Store(event.Player, event.Option)
			}
		})
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if !ok || event == nil || event.Player == nil ||
				event.NPCID != reniteeNPCID190 {
				return
			}
			p := event.Player
			if pendingAny, ok := reniteePending190.Load(p); ok {
				pending := pendingAny.(string)
				if confirm := reniteeConfirm190[pending]; confirm != "" &&
					strings.Contains(event.Text, confirm) {
					event.After = func() {
						reniteeChange190(p, pending)
						if manager := p.GetDialogueManager(); manager != nil {
							manager.Reset()
						}
						if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
							sender.SendInterfaceRemoval()
						}
					}
					return
				}
			}
			if !strings.Contains(strings.ToLower(event.Text), "[current family crest]") {
				return
			}
			crest := reniteeCrestFor190(p)
			// Case-insensitive blank fill.
			lower := strings.ToLower(event.Text)
			for {
				index := strings.Index(lower, "[current family crest]")
				if index < 0 {
					break
				}
				event.Text = event.Text[:index] + reniteeNames190[crest] +
					event.Text[index+len("[current family crest]"):]
				lower = strings.ToLower(event.Text)
			}
			event.After = func() {
				instance.emit("SirRenitee", "sir-renitee:crest-identified",
					map[string]any{"player": p})
			}
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil || event.Player == nil ||
				event.NPCID != reniteeNPCID190 || event.StepID != "rD0rPf" ||
				event.Action != "give" {
				return
			}
			pendingAny, ok := reniteePending190.Load(event.Player)
			if !ok {
				return
			}
			crest := pendingAny.(string)
			if crest == "Money" {
				return
			}
			event.Handled = true
			reniteeChange190(event.Player, crest)
		})
	},
}

// --- PlayerHitSounds ------------------------------------------------------

const (
	hitSoundsSetting190 = 382
	hitSoundsVarbit190  = 10731
	hitSoundsAttr190    = "hit-sounds:type"
)

var hitSoundsA190 = []int{518, 519, 520, 521}
var hitSoundsB190 = []int{509, 510}

func hitSoundsType190(p *game.Player) int {
	if chosen, ok := p.GetAttribute(hitSoundsAttr190).(int); ok {
		return chosen
	}
	if chosen := attrNumber(p.GetAttribute(hitSoundsAttr190)); chosen != 0 {
		return chosen
	}
	if p.Appearance() != nil && !p.Appearance().IsMale() {
		return 1
	}
	return 0
}

func hitSoundsVoice190(p *game.Player) int {
	voices := hitSoundsA190
	if hitSoundsType190(p) == 1 {
		voices = hitSoundsB190
	}
	index := int(randFloat190() * float64(len(voices)))
	if index >= len(voices) {
		index = len(voices) - 1
	}
	return voices[index]
}

func hitSoundsPlay190(listener, target *game.Player) {
	if listener == nil || listener.IsPlayerBot() || !listener.IsRegistered() {
		return
	}
	if listener != target {
		if listener.PrivateArea() != target.PrivateArea() ||
			gap190(&listener.Mobile, &target.Mobile) > 15 {
			return
		}
	}
	game.SendSoundEffect(listener, hitSoundsVoice190(target), 1, 20, 1)
}

var PlayerHitSoundsPlugin = plugins.Plugin{
	Name:        "PlayerHitSounds",
	Description: "Plays the chosen hurt voice when a player takes damage, with the Type A/B setting.",
	Register: func(api *plugins.Api) {
		instance.remember("PlayerHitSounds", api)
		api.PersistAttribute(hitSoundsAttr190)
		api.OnCustomEvent("settings:option-chosen", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok || req["handled"] == true {
				return
			}
			if attrNumber(req["settingId"]) != hitSoundsSetting190 {
				return
			}
			option := attrNumber(req["option"])
			p, _ := req["player"].(*game.Player)
			if p == nil || (option != 0 && option != 1) {
				return
			}
			req["handled"] = true
			p.SetAttribute(hitSoundsAttr190, option)
			game.SendVarbit(p, hitSoundsVarbit190, option)
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil &&
				hitSoundsType190(event.Player) == 1 {
				game.SendVarbit(event.Player, hitSoundsVarbit190, 1)
			}
		})
		// Phase 191 gap fix: rebounds land here (they skip
		// the resolved-hit hooks).
		api.OnCustomEvent("combat:reflected-damage", func(payload any) {
			event, ok := payload.(*game.ReflectedDamageEvent)
			if !ok || event == nil || event.Taken <= 0 ||
				event.Target == nil || event.Source == nil {
				return
			}
			target := event.Target.AsPlayer()
			if target == nil {
				return
			}
			hitSoundsPlay190(target, target)
			if source := event.Source.AsPlayer(); source != nil &&
				source != target {
				hitSoundsPlay190(source, target)
			}
		})
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Target == nil {
				return
			}
			target := event.Target.AsPlayer()
			hit, _ := event.Hit.(*game.PendingHit)
			if target == nil || hit == nil {
				return
			}
			if hit.TotalDamage() <= 0 {
				game.SendSound(target, game.SoundDefenceBlock)
				return
			}
			for _, splat := range hit.Hits() {
				if splat.Damage() <= 0 || splat.IsReflected() {
					continue
				}
				if splat.Mask() != game.HitMaskRed && splat.Mask() != game.HitMaskBlue {
					continue
				}
				splat.OnApplied(func(taken int) {
					if taken <= 0 {
						return
					}
					hitSoundsPlay190(target, target)
					if event.Attacker != nil {
						if attacker := event.Attacker.AsPlayer(); attacker != nil &&
							attacker != target {
							hitSoundsPlay190(attacker, target)
						}
					}
				})
			}
		})
	},
}
