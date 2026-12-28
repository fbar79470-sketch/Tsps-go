// Package dragons is the Go port of Dragons.plugin.js
// (182 lines, TSPS commit bfd81e3): the combat method of
// the standard, brutal and metallic dragons — a melee
// bite, and dragonfire breath resolved through the
// dragonfire library (internal/content/dragonfire, the
// DragonfireProtection.js port). Brutal and metallic
// dragons breathe from up to 8 tiles away; metallic
// breath ignores Protect from Magic.
//
// The family id sets resolve from the cache the way TS
// resolves them over NpcIdentifiers: TS matches
// identifier keys (GREEN_DRAGON, GREEN_DRAGON_2, ...),
// which are the NPC display names uppercased with
// non-alphanumerics folded to underscores. LoadFromCache
// derives the same keys from the cache display names and
// applies the same prefix match. (The cache's gameval
// names differ — red_dragon2, brut_green_dragon — and
// would resolve a different, smaller set; a probe against
// the rev-242 seed cache verified the display-name
// derivation reproduces the TS sets exactly: 58 standard,
// 9 brutal, 20 metallic.)
package dragons

import (
	"math/rand/v2"
	"sort"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	dragonMeleeAnimation = 80
	dragonfireAnimation  = 81
	dragonfireProjectile = 393
	dragonfireImpactGfx  = 1
	dragonfireDelay      = 40
)

// Tables is the resolved dragon family id sets.
// cmd/server installs it before hub Load
// (installDragonsTables); without it the providers are
// not registered, as TS without the identifiers would
// find no dragons.
type Tables struct {
	Standard []int
	Brutal   []int
	Metallic []int
}

// The TS family keys (Dragons.plugin.js:19-41).
var (
	standardFamilies = []string{
		"GREEN_DRAGON", "BLUE_DRAGON", "RED_DRAGON", "BLACK_DRAGON",
		"LAVA_DRAGON", "REANIMATED_DRAGON", "FROST_DRAGON",
	}
	brutalFamilies = []string{
		"BRUTAL_GREEN_DRAGON", "BRUTAL_BLUE_DRAGON", "BRUTAL_RED_DRAGON", "BRUTAL_BLACK_DRAGON",
	}
	metallicFamilies = []string{
		"BRONZE_DRAGON", "IRON_DRAGON", "STEEL_DRAGON", "MITHRIL_DRAGON", "ADAMANT_DRAGON", "RUNE_DRAGON",
	}
)

// identifierKey derives a NpcIdentifiers-style key from a
// cache display name: uppercase, runs of non-alphanumerics
// folded to one underscore, edges trimmed ("Brutal green
// dragon" -> "BRUTAL_GREEN_DRAGON").
func identifierKey(display string) string {
	var b strings.Builder
	lastUnderscore := true
	for _, r := range strings.ToUpper(display) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

// inFamily is idsForFamilies' match: the key is the family
// or starts with the family and an underscore.
func inFamily(key string, families []string) bool {
	for _, family := range families {
		if key == family || strings.HasPrefix(key, family+"_") {
			return true
		}
	}
	return false
}

// LoadFromCache resolves the three family id sets from
// the cache NPC display names.
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	tables := &Tables{}
	if defs == nil {
		return tables, nil
	}
	count := defs.GetCounts().NPCs
	for id := 0; id < count; id++ {
		npc := defs.GetNpc(id)
		if npc == nil || npc.Name == "" || npc.Name == "null" {
			continue
		}
		key := identifierKey(npc.Name)
		switch {
		case inFamily(key, standardFamilies):
			tables.Standard = append(tables.Standard, id)
		case inFamily(key, brutalFamilies):
			tables.Brutal = append(tables.Brutal, id)
		case inFamily(key, metallicFamilies):
			tables.Metallic = append(tables.Metallic, id)
		}
	}
	sort.Ints(tables.Standard)
	sort.Ints(tables.Brutal)
	sort.Ints(tables.Metallic)
	return tables, nil
}

// state is the plugin's shared runtime state.
type state struct {
	tables *Tables
	rand   func() float64
}

var shared = &state{rand: rand.Float64}

// Plugin is the registered Dragons plugin value.
var Plugin = shared.plugin()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the family tables. cmd/server calls
// it before hub Load.
func SetTables(tables *Tables) {
	shared.tables = tables
}

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Dragons",
		Description: "Gives standard, brutal and metallic dragons their melee and dragonfire attacks, with long range for brutal and metallic ones.",
		Register:    s.register,
	}
}

// register wires the three combat-method providers
// (Dragons.plugin.js register): one method instance per
// NPC (singleton: false), and the dragonfire library's
// core access.
func (s *state) register(api *plugins.Api) {
	if api == nil {
		return
	}
	dragonfire.Init(api)
	if s.tables == nil {
		return
	}
	api.RegisterNpcCombatMethodProvider(s.tables.Standard, func(npc *game.NPC) any {
		return s.newMethod(false, true)
	}, false)
	api.RegisterNpcCombatMethodProvider(s.tables.Brutal, func(npc *game.NPC) any {
		return s.newMethod(true, true)
	}, false)
	api.RegisterNpcCombatMethodProvider(s.tables.Metallic, func(npc *game.NPC) any {
		return s.newMethod(true, false)
	}, false)
}

// dragonMethod is DragonCombatMethod: the selected attack
// (melee or dragonfire) is per-instance state, as in TS
// (one method per NPC).
type dragonMethod struct {
	game.BaseCombatMethod
	longRange      bool
	prayerProtects bool
	useDragonfire  bool
	attackType     game.CombatType
	rand           func() float64
}

func (s *state) newMethod(longRange, prayerProtects bool) *dragonMethod {
	return &dragonMethod{
		longRange:      longRange,
		prayerProtects: prayerProtects,
		attackType:     game.CombatTypeMelee,
		rand:           s.rand,
	}
}

// mobileSize is a mobile's footprint size (1 for players).
func mobileSize(mobile *game.Mobile) int {
	if mobile == nil {
		return 1
	}
	if npc := mobile.AsNPC(); npc != nil {
		if size := npc.Size(); size > 0 {
			return size
		}
		return 1
	}
	return 1
}

// calculateDistance is Mobile.calculateDistance: the
// Chebyshev gap between the two footprints (0 overlapping,
// 1 edge-to-edge). A missing mobile or a cross-floor pair
// reads far away (TS: ?? 99; cross-floor TS distance reads
// MAX_SAFE_INTEGER).
func calculateDistance(a, b *game.Mobile) int {
	if a == nil || b == nil {
		return 99
	}
	from, to := a.Location(), b.Location()
	if from.Z != to.Z {
		return 99
	}
	aSize, bSize := mobileSize(a), mobileSize(b)
	dx := max(to.X-(from.X+aSize-1), from.X-(to.X+bSize-1), 0)
	dy := max(to.Y-(from.Y+aSize-1), from.Y-(to.Y+bSize-1), 0)
	return max(dx, dy)
}

// dragonfireEnd is when the breath lands: 5 + 10 cycles a
// tile after launch (Projectile.arrivalCycles with the
// launch delay + 5).
func dragonfireEnd(attacker, target *game.Mobile) int {
	return game.ArrivalCycles(attacker, target, dragonfireDelay+5, 10)
}

// selectAttack picks melee or dragonfire for this attack:
// dragonfire needs a player target in breath reach —
// adjacent for standard dragons, up to 8 tiles for the
// long-range ones, who always breathe past melee range;
// in melee range the breath is one roll in six
// (Misc.randomInclusive(0, 5) === 0).
func (m *dragonMethod) selectAttack(attacker, target *game.Mobile) {
	distance := calculateDistance(attacker, target)
	canUseDragonfire := attacker != nil && target != nil && target.IsPlayer() &&
		(m.longRange || distance <= 1)
	roll := 0
	if m.rand != nil {
		roll = int(m.rand() * 6)
	}
	m.useDragonfire = canUseDragonfire && ((m.longRange && distance > 1) || roll == 0)
	if m.useDragonfire {
		m.attackType = game.CombatTypeMagic
	} else {
		m.attackType = game.CombatTypeMelee
	}
}

// Start selects the attack and plays its opening: the
// breath animation and projectile, or the melee swipe.
func (m *dragonMethod) Start(attacker, target *game.Mobile) {
	m.selectAttack(attacker, target)
	if attacker == nil {
		return
	}
	if m.useDragonfire {
		attacker.PerformAnimation(dragonfireAnimation, 0)
		if source := attacker.AsNPC(); source != nil {
			if victim := target.AsPlayer(); victim != nil {
				game.CreateProjectile(source, victim, dragonfireProjectile, dragonfireDelay,
					dragonfireEnd(attacker, target), 31, 43).SendProjectile()
			}
		}
		return
	}
	attacker.PerformAnimation(dragonMeleeAnimation, 0)
}

// AttackSpeed is 4 ticks.
func (m *dragonMethod) AttackSpeed(attacker *game.Mobile) int { return 4 }

// AttackDistance is 8 for the long-range dragons, else 1.
func (m *dragonMethod) AttackDistance(attacker *game.Mobile) int {
	if m.longRange {
		return 8
	}
	return 1
}

// Type is the selected attack's combat type.
func (m *dragonMethod) Type() game.CombatType { return m.attackType }

// Hits rolls the attack: a plain melee hit, or the breath
// — no accuracy roll, its damage resolved by the
// dragonfire library (max hit 50, prayer applied there
// unless metallic, so generic impact protection is
// bypassed), landing when the projectile does. Breath
// against an NPC deals 0.
func (m *dragonMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if !m.useDragonfire {
		return []*game.PendingHit{game.NewPendingHit(attacker, target, m, 1)}
	}
	noAccuracy := false
	hit := game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{
		Delay:        game.TicksToLand(dragonfireEnd(attacker, target)),
		RollAccuracy: &noAccuracy,
	})
	if player := target.AsPlayer(); player != nil {
		result := dragonfire.Resolve(attacker, player, dragonfire.ResolveOptions{
			MaxHit:            50,
			MaxHitSet:         true,
			PrayerProtects:    m.prayerProtects,
			PrayerProtectsSet: true,
		})
		hit.SetTotalDamage(result.Damage)
		// The resolver already applied the prayer (or
		// ignored it for metallic dragons); generic impact
		// protection must not reduce the breath twice.
		hit.MarkProtectionBypassed()
		dragonfire.SendMessages(player, result.Messages)
	} else {
		hit.SetTotalDamage(0)
	}
	return []*game.PendingHit{hit}
}

// HandleAfterHitEffects plays the breath's impact graphic
// on the target.
func (m *dragonMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if !m.useDragonfire {
		return
	}
	if hit != nil && hit.Target() != nil {
		hit.Target().PerformGraphic(dragonfireImpactGfx, 0, 0)
	}
}
