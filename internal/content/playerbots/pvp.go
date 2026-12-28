package playerbots

// Slice 4 (Phase 128): PvP. Reduced Go form of
// brain/pvp/PvpController (1,409) + behaviours/pvp
// (Assignment/Chatter/LoadoutRegistry/ProfileRegistry/
// TargetFilters/TierLoadouts/RegionDensity/
// WildernessHotspotRegistry) + behaviours/policies
// (Loadout/Pressure/SpecialAttack/TargetSelection/Timing)
// + nodes/pvp + EatFood. Data: bot-sites.json hotspots/pool
// and pvp-bot-loadouts.json (combatdata.go), sha256 in
// PHASE128_PLAN.md. Deviation named there: upstream ships
// hotspots enabled + botPool 845; Go spawns PvP bots only
// on PlayerBots:sites opt-in, counts operator-capped.

import (
	"strings"

	"osrs-go-server/internal/game"
)

// pvpProfile is one PvpProfileRegistry profile (key params).
type pvpProfile struct {
	ID             string
	EatAtRatio     float64
	RetreatRatio   float64
	SpecUseChance  float64
	SpecPressure   float64 // target HP ratio to spec under
	SmiteChance    float64
	ComboEatChance float64
	ChaseTiles     int
	RiskTolerance  float64
	ConfidenceTier int
	ReactionTicks  int // combatActionMs midpoint, ticks
}

var pvpProfiles = map[string]pvpProfile{
	"novice":   {"novice", 0.35, 0.28, 0.4, 0.22, 0.04, 0.08, 7, 0.15, 1, 2},
	"standard": {"standard", 0.4, 0.24, 0.62, 0.28, 0.1, 0.16, 9, 0.3, 2, 2},
	"veteran":  {"veteran", 0.47, 0.21, 0.8, 0.34, 0.18, 0.26, 12, 0.5, 3, 1},
	"elite":    {"elite", 0.39, 0.14, 0.98, 0.5, 0.44, 0.62, 18, 0.88, 4, 1},
}

// profileWeights: BOT_CONFIG.pvp.profileWeights.
var profileWeights = []struct {
	ID     string
	Weight int
}{{"novice", 18}, {"standard", 48}, {"veteran", 24}, {"elite", 10}}

// Hotspot is one bot-sites.json PvP site.
type Hotspot struct {
	ID        string
	Enabled   bool
	X, Y      int
	Radius    int
	Bots      int
	Area      *[4]int // minX,maxX,minY,maxY (varrock_ditch)
	Style     string
	SmiteOnly bool
	CombatMin int
	CombatMax int
	Profiles  []string
	Weights   map[string]float64 // seek/bait/fight/escape
	Roam      int
	LingerMs  int
	MaxFights int
}

// DefaultHotspots mirrors shipped bot-sites.json PvP sites;
// Enabled=false in Go (opt-in deviation, PHASE128_PLAN.md).
func DefaultHotspots() []Hotspot {
	edge := map[string]float64{"seek": 0.03, "bait": 0.32, "fight": 0.02, "escape": 0.63}
	return []Hotspot{
		{ID: "edge_low", X: 3073, Y: 3531, Radius: 5, Bots: 5, Style: "pure",
			SmiteOnly: true, CombatMin: 55, CombatMax: 85,
			Profiles: []string{"novice", "standard", "veteran"},
			Weights:  edge, Roam: 4, LingerMs: 30000, MaxFights: 2},
		{ID: "edge_mid", X: 3090, Y: 3531, Radius: 5, Bots: 5, Style: "mid",
			SmiteOnly: true, CombatMin: 88, CombatMax: 100,
			Profiles: []string{"standard", "veteran"},
			Weights:  edge, Roam: 4, LingerMs: 30000, MaxFights: 2},
		{ID: "edge_mains", X: 3108, Y: 3531, Radius: 5, Bots: 5, Style: "main",
			SmiteOnly: true, CombatMin: 115, CombatMax: 126,
			Profiles: []string{"standard", "veteran", "elite"},
			Weights:  edge, Roam: 4, LingerMs: 30000, MaxFights: 2},
		{ID: "varrock_ditch", X: 3243, Y: 3526, Bots: 10, Style: "f2p",
			Area:    &[4]int{3228, 3262, 3525, 3542},
			Weights: map[string]float64{"seek": 0.35, "bait": 0.2, "fight": 0.12, "escape": 0.33},
			Roam:    3, LingerMs: 12000, MaxFights: 8},
	}
}

// smiteOnlyRegions: bot-sites.json pvp.smiteOnlyRegions.
var smiteOnlyRegions = map[string]bool{
	"0:47:54": true, "0:48:54": true, "0:47:55": true, "0:48:55": true,
}

func regionKey(loc game.Location) string {
	return itoa(loc.Z) + ":" + itoa(loc.X>>6) + ":" + itoa(loc.Y>>6)
}

// usesSmiteOnly: hotspot flag or smite-only region.
func usesSmiteOnly(h *Hotspot, loc game.Location) bool {
	return (h != nil && h.SmiteOnly) || smiteOnlyRegions[regionKey(loc)]
}

// archetypeCombatLevel: stats [atk,def,str,hp,range,pray,magic].
func archetypeCombatLevel(a *pvpArchetype) int {
	levels := make([]int, 7)
	levels[game.SkillAttack] = a.Stats[0]
	levels[game.SkillDefence] = a.Stats[1]
	levels[game.SkillStrength] = a.Stats[2]
	levels[game.SkillHitpoints] = a.Stats[3]
	levels[game.SkillRanged] = a.Stats[4]
	levels[game.SkillPrayer] = a.Stats[5]
	levels[game.SkillMagic] = a.Stats[6]
	return game.CalculateCombatLevel(levels)
}

func archetypeByID(id string) *pvpArchetype {
	for i := range pvpArchetypes {
		if pvpArchetypes[i].ID == id {
			return &pvpArchetypes[i]
		}
	}
	return nil
}

// loadoutsForStyle: siteToHotspot tag rule (f2p gear only on
// f2p sites; non-f2p sites exclude f2p-tagged loadouts).
func loadoutsForStyle(style string) []pvpLoadout {
	var out []pvpLoadout
	for _, l := range pvpLoadouts {
		has := func(tag string) bool {
			for _, t := range l.Tags {
				if t == tag {
					return true
				}
			}
			return false
		}
		if has(style) && (style == "f2p" || !has("f2p")) {
			out = append(out, l)
		}
	}
	return out
}

type pvpState struct {
	hotspot     *Hotspot
	profile     pvpProfile
	loadoutID   string
	archetypeID string
	mode        string // seek | bait | fight | escape
	target      *game.Player
	fights      int
	stateTill   int64
	lingerTill  int64
	eatAt       int64
	chatterAt   int64
	respawnAt   int64
	regional    bool
	region      string
	engaged     bool
}

// pickProfile rolls by upstream weights, filtered to allowed.
func (s *state) pickProfile(allowed []string) pvpProfile {
	total := 0
	for _, w := range profileWeights {
		if len(allowed) == 0 || contains(allowed, w.ID) {
			total += w.Weight
		}
	}
	roll := s.rand() * float64(total)
	for _, w := range profileWeights {
		if len(allowed) > 0 && !contains(allowed, w.ID) {
			continue
		}
		roll -= float64(w.Weight)
		if roll < 0 {
			return pvpProfiles[w.ID]
		}
	}
	return pvpProfiles["standard"]
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// pickArchetype chooses loadout+archetype for a hotspot:
// style tags, combat band, minimum profiles, weighted.
func (s *state) pickArchetype(h *Hotspot, profile pvpProfile) (string, *pvpArchetype) {
	type choice struct {
		loadout string
		arch    *pvpArchetype
	}
	var pool []choice
	for _, l := range loadoutsForStyle(h.Style) {
		for _, id := range l.Archetypes {
			a := archetypeByID(id)
			if a == nil {
				continue
			}
			if len(a.MinProfiles) > 0 && !contains(a.MinProfiles, profile.ID) {
				continue
			}
			if h.CombatMax > 0 {
				lvl := archetypeCombatLevel(a)
				if lvl < h.CombatMin || lvl > h.CombatMax {
					continue
				}
			}
			pool = append(pool, choice{l.ID, a})
		}
	}
	if len(pool) == 0 {
		return "", nil
	}
	total := 0
	for _, c := range pool {
		total += c.arch.Weight
	}
	roll := s.rand() * float64(total)
	for _, c := range pool {
		roll -= float64(c.arch.Weight)
		if roll < 0 {
			return c.loadout, c.arch
		}
	}
	last := pool[len(pool)-1]
	return last.loadout, last.arch
}

// applyArchetype sets stats/gear/inventory from an archetype.
func (s *state) applyArchetype(b *bot, a *pvpArchetype) {
	sm := b.player.Skills()
	skills := []int{game.SkillAttack, game.SkillDefence, game.SkillStrength,
		game.SkillHitpoints, game.SkillRanged, game.SkillPrayer, game.SkillMagic}
	for i, skill := range skills {
		sm.SetLevel(skill, a.Stats[i])
		sm.SetCurrentLevel(skill, a.Stats[i], true)
	}
	sm.SetLevel(game.SkillAgility, 99)
	switch a.Spellbook {
	case "ANCIENT":
		b.player.SetSpellbook(game.SpellbookAncient)
	case "LUNAR":
		b.player.SetSpellbook(game.SpellbookLunar)
	default:
		b.player.SetSpellbook(game.SpellbookNormal)
	}
	for slot, choices := range a.Equipment {
		amount := 1
		if slot == "ammo" && a.AmmoAmount > 0 {
			amount = a.AmmoAmount
		}
		s.equipChoice(b, slot, choices, amount)
	}
	for _, entry := range a.Inventory {
		amount := entry.Amount
		repeat := entry.Repeat
		if repeat < 1 {
			repeat = 1
		}
		for r := 0; r < repeat; r++ {
			for _, key := range entry.Keys {
				if s.giveKey(b, key, amount) {
					break
				}
			}
		}
	}
	// Fill remaining slots with the fill food.
	if id := s.resolveKey(a.Fill); id > 0 {
		for !b.player.Inventory().IsFull() {
			b.player.Inventory().Adds(id, 1)
		}
	}
	if a.Autocast != "" {
		if spell := game.GetCombatSpellByName(a.Autocast); spell != nil {
			game.SetAutocast(b.player, spell)
		}
	}
}

// assignPvp gives a bot its hotspot profile/loadout/kit.
func (s *state) assignPvp(b *bot, h *Hotspot) {
	profile := s.pickProfile(h.Profiles)
	loadoutID, arch := s.pickArchetype(h, profile)
	b.pvp = &pvpState{hotspot: h, profile: profile, loadoutID: loadoutID,
		mode: "bait", stateTill: s.tick + 20}
	if arch != nil {
		b.pvp.archetypeID = arch.ID
		s.applyArchetype(b, arch)
	}
	b.work, b.train = nil, nil
}

// chatter lines (PvpChatter categories, subset transcribed).
var chatterLines = map[string][]string{
	"start": {"Good luck", "GL", "Ready?", "Kk", "Risk?", "Don't spec and run"},
	"fight": {"Str lvl?", "Range lvl?", "Prayer lvl?", "Noob", "Nice", "Don't tele",
		"Don't run", "Wow", "Nice hits", "You're easy", "Ez", "Nice spec", "GF bank"},
	"prayer": {"Pray off", "Why u gotta pray?", "Stop praying", "Plz no pray"},
	"safing": {"Safer", "Stop safing", "Why are you safing?", "Panic eating"},
	"kill":   {"Ez", "Rekt", "GG", "Gf", "Good fight", "Ty for bank", "Sit kid", "Back to lumby"},
	"death":  {"Nooo", "Aww", "Dang gg", "Lucky hits", "I'll be back", "whatever"},
}

func (s *state) chatter(b *bot, category string) {
	if s.tick < b.pvp.chatterAt {
		return
	}
	lines := chatterLines[category]
	if len(lines) == 0 {
		return
	}
	b.player.ForceChat(lines[int(s.rand()*float64(len(lines)))%len(lines)])
	b.pvp.chatterAt = s.tick + 30 + int64(s.rand()*40)
}

// wilderness resolves game.Wilderness lazily (wilderness
// package precedent); nil = no PvP target selection.
func (s *state) wilderness() *game.Wilderness {
	if s.wild != nil {
		return s.wild
	}
	if s.api != nil {
		if am, ok := s.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			s.wild = am.Wilderness()
		}
	}
	return s.wild
}

// canAttackTarget is the wilderness level-range rule
// (TargetSelection + Wilderness canAttack): both in the
// Wilderness, combat difference within the lower level.
func (s *state) canAttackTarget(b *bot, target *game.Player) bool {
	if target == nil || target == b.player {
		return false
	}
	wild := s.wilderness()
	if wild == nil {
		// No wilderness installed (tests): fall back to
		// hotspot-area membership only.
		return s.inHotspot(b.pvp.hotspot, target.Location())
	}
	bl, tl := b.player.Location(), target.Location()
	if !wild.IsInLocation(bl) || !wild.IsInLocation(tl) {
		return false
	}
	if wild.IsInSafeBuilding(bl) || wild.IsInSafeBuilding(tl) {
		return false
	}
	range_ := wild.LevelAt(bl.X, bl.Y)
	if l := wild.LevelAt(tl.X, tl.Y); l < range_ || range_ == 0 {
		range_ = l
	}
	if range_ == 0 {
		return true
	}
	diff := b.player.Skills().CombatLevel() - target.Skills().CombatLevel()
	if diff < 0 {
		diff = -diff
	}
	return diff <= range_
}

func (s *state) inHotspot(h *Hotspot, loc game.Location) bool {
	if h.Area != nil {
		return loc.X >= h.Area[0] && loc.X <= h.Area[1] && loc.Y >= h.Area[2] && loc.Y <= h.Area[3]
	}
	return chebyshev(loc, game.Location{X: h.X, Y: h.Y}) <= h.Radius+6
}

// pickTarget: nearest attackable player (real players first,
// then other PvP bots), preferring unengaged targets.
func (s *state) pickTarget(b *bot) *game.Player {
	if s.players == nil {
		return nil
	}
	loc := b.player.Location()
	var best *game.Player
	bestScore := 1 << 30
	for _, p := range s.players() {
		if p == nil || p == b.player || hpRatio(p) <= 0 {
			continue
		}
		d := chebyshev(loc, p.Location())
		if d > 24 || !s.canAttackTarget(b, p) {
			continue
		}
		score := d
		if p.IsBot {
			score += 12 // prefer real players
		}
		if p.GetCombat().Target() != nil && p.GetCombat().Target() != &b.player.Mobile {
			score += 6 // already fighting someone else
		}
		if score < bestScore {
			best, bestScore = p, score
		}
	}
	return best
}

// rollMode picks seek/bait/fight/escape by hotspot weights.
func (s *state) rollMode(b *bot) string {
	w := b.pvp.hotspot.Weights
	roll := s.rand()
	for _, mode := range []string{"seek", "bait", "fight", "escape"} {
		roll -= w[mode]
		if roll < 0 {
			return mode
		}
	}
	return "bait"
}

// stepPvp runs the PvP controller for one bot.
func (s *state) stepPvp(b *bot) bool {
	pv := b.pvp
	if pv == nil {
		return false
	}
	// Death: respawn at hotspot with a fresh kit (replenish).
	if hpRatio(b.player) <= 0 {
		if pv.respawnAt == 0 {
			pv.respawnAt = s.tick + 20
			s.chatter(b, "death")
			return true
		}
		if s.tick < pv.respawnAt {
			return true
		}
		pv.respawnAt = 0
		pv.fights = 0
		pv.target = nil
		pv.engaged = false
		b.player.SetLocation(game.Location{X: pv.hotspot.X, Y: pv.hotspot.Y, Z: 0})
		b.player.GetCombat().Reset()
		s.assignPvp(b, pv.hotspot)
		return true
	}
	ratio := hpRatio(b.player)
	// Eat policy (EatFood + profile eatAtHpRatio).
	if ratio < pv.profile.EatAtRatio && s.tick >= pv.eatAt {
		if s.eatOnce(b) {
			pv.eatAt = s.tick + 3
			if s.rand() < pv.profile.ComboEatChance {
				s.eatOnce(b) // combo eat
			}
			ratio = hpRatio(b.player)
		} else {
			pv.eatAt = s.tick + 20
		}
	}
	// Retreat policy: below profile ratio, run south to anchor.
	if ratio < pv.profile.RetreatRatio && pv.target != nil {
		pv.mode = "escape"
	}
	target := pv.target
	if target != nil && (hpRatio(target) <= 0 || chebyshev(b.player.Location(), target.Location()) > 32) {
		if hpRatio(target) <= 0 && pv.engaged {
			pv.fights++
			s.chatter(b, "kill")
			pv.lingerTill = s.tick + int64(pv.hotspot.LingerMs/500)
		}
		pv.target, pv.engaged = nil, false
		target = nil
		b.player.GetCombat().Reset()
	}
	if target != nil && pv.mode != "escape" {
		// Fight: stay on target, spec/prayer policies.
		if b.player.GetCombat().Target() != &target.Mobile {
			b.player.GetCombat().Attack(&target.Mobile)
		}
		if !pv.engaged {
			pv.engaged = true
			s.chatter(b, "start")
		}
		s.pvpPrayer(b, target)
		if hpRatio(target) < pv.profile.SpecPressure && s.rand() < pv.profile.SpecUseChance {
			b.player.GetCombat().SetSpecialActivated(true)
		}
		if hpRatio(target) > 0.8 && ratio < 0.6 {
			s.chatter(b, "safing")
		}
		return true
	}
	if pv.mode == "escape" {
		pv.target, pv.engaged = nil, false
		b.player.GetCombat().Reset()
		anchor := game.Location{X: pv.hotspot.X, Y: pv.hotspot.Y - 8, Z: 0}
		if chebyshev(b.player.Location(), anchor) > 2 {
			if !b.player.MovementQueue().IsMoving() {
				s.walkLeg(b, anchor)
			}
			return true
		}
		// Safe: heal up, fresh kit after maxFights.
		if pv.fights >= pv.hotspot.MaxFights {
			pv.fights = 0
			s.assignPvp(b, pv.hotspot)
		} else {
			sm := b.player.Skills()
			sm.SetCurrentLevel(game.SkillHitpoints, sm.MaxLevel(game.SkillHitpoints), true)
			pv.mode = "bait"
			pv.stateTill = s.tick + 20
		}
		return true
	}
	// Idle states: seek hunts, bait/fight wait near anchor.
	if s.tick >= pv.stateTill {
		pv.mode = s.rollMode(b)
		pv.stateTill = s.tick + 20 + int64(s.rand()*40)
	}
	if pv.mode == "seek" || pv.mode == "fight" {
		if t := s.pickTarget(b); t != nil {
			pv.target = t
			pv.mode = "fight"
			return true
		}
	}
	if s.tick >= b.idleTill {
		roam := pv.hotspot.Roam
		if roam < 1 {
			roam = 3
		}
		dest := game.Location{
			X: pv.hotspot.X + int(s.rand()*float64(2*roam+1)) - roam,
			Y: pv.hotspot.Y + int(s.rand()*float64(2*roam+1)) - roam, Z: 0}
		if pv.hotspot.Area != nil {
			dest.X = clamp(dest.X, pv.hotspot.Area[0], pv.hotspot.Area[1])
			dest.Y = clamp(dest.Y, pv.hotspot.Area[2], pv.hotspot.Area[3])
		}
		s.walkLeg(b, dest)
		b.idleTill = s.tick + 10 + int64(s.rand()*20)
	}
	return true
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// pvpPrayer: smite at smite-only spots, else protection by
// opponent weapon guess (ranged ammo -> missiles, staff ->
// magic, else melee), gated by profile smite chance for
// non-smite-only overheads.
func (s *state) pvpPrayer(b *bot, target *game.Player) {
	if b.player.Skills().CurrentLevel(game.SkillPrayer) <= 0 {
		return
	}
	if usesSmiteOnly(b.pvp.hotspot, b.player.Location()) {
		game.ActivatePrayer(b.player, game.PrayerSmite)
		return
	}
	prayer := game.PrayerProtectFromMelee
	if target.Equipment().ItemAt(game.AmmunitionSlot).ID() > 0 {
		prayer = game.PrayerProtectFromMissiles
	} else if name := strings.ToLower(target.ItemName(target.Equipment().GetWeapon().ID())); strings.Contains(name, "staff") {
		prayer = game.PrayerProtectFromMagic
	}
	game.ActivatePrayer(b.player, prayer)
	if s.rand() < b.pvp.profile.SmiteChance {
		s.chatter(b, "prayer")
	}
}

// spawnPvpBot spawns one hotspot bot (staggered by tick).
func (s *state) spawnPvpBot(h *Hotspot, regional bool, region string) {
	if s.spawn == nil {
		return
	}
	name := BotName(s.config(), 2000+s.pvpSpawned)
	s.pvpSpawned++
	loc := game.Location{X: h.X + int(s.rand()*5) - 2, Y: h.Y + int(s.rand()*5) - 2, Z: 0}
	p := s.spawn(name, loc)
	if p == nil {
		return
	}
	p.IsBot = true
	b := &bot{player: p, place: Place{ID: h.ID, Name: h.ID, X: h.X, Y: h.Y}, idleTill: s.tick}
	s.assignPvp(b, h)
	b.pvp.regional = regional
	b.pvp.region = region
	s.bots = append(s.bots, b)
	s.log("playerbots: pvp %s (%s/%s) at %s", name, b.pvp.profile.ID, b.pvp.archetypeID, h.ID)
}

// regionalTick maintains the opt-in regional pool: up to
// perRegion bots around each real player's wilderness
// region (3x3 active regions), capped by pool; despawn
// when the region empties (RegionDensity reduced form).
func (s *state) regionalTick(cfg SitesConfig) {
	if !cfg.PvpPoolEnabled || s.players == nil {
		return
	}
	wild := s.wilderness()
	want := map[string]int{}
	anchors := map[string]game.Location{}
	for _, p := range s.players() {
		if p == nil || p.IsBot {
			continue
		}
		loc := p.Location()
		if wild != nil && !wild.IsInLocation(loc) {
			continue
		}
		key := regionKey(loc)
		per := cfg.PvpPerRegion
		if override, ok := cfg.RegionOverrides[key]; ok {
			per = override
		}
		if per > want[key] {
			want[key] = per
			anchors[key] = loc
		}
	}
	have := map[string]int{}
	regional := 0
	for _, b := range s.bots {
		if b.pvp != nil && b.pvp.regional {
			have[b.pvp.region]++
			regional++
		}
	}
	// Despawn bots whose region emptied.
	if s.despawn != nil {
		kept := s.bots[:0]
		for _, b := range s.bots {
			if b.pvp != nil && b.pvp.regional && want[b.pvp.region] == 0 {
				s.despawn(b.player)
				regional--
				continue
			}
			kept = append(kept, b)
		}
		s.bots = kept
	}
	// Spawn toward targets, one per call (stagger).
	for key, per := range want {
		if have[key] >= per || regional >= cfg.PvpPool {
			continue
		}
		anchor := anchors[key]
		h := nearestHotspot(cfg.Hotspots, anchor)
		hotspot := *h
		hotspot.X, hotspot.Y = anchor.X, anchor.Y
		s.spawnPvpBot(&hotspot, true, key)
		return
	}
}

func nearestHotspot(hotspots []Hotspot, loc game.Location) *Hotspot {
	best := &hotspots[0]
	bestD := 1 << 30
	for i := range hotspots {
		d := chebyshev(loc, game.Location{X: hotspots[i].X, Y: hotspots[i].Y})
		if d < bestD {
			best, bestD = &hotspots[i], d
		}
	}
	return best
}
