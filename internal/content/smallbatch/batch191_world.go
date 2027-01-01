package smallbatch

// Phase 191 world entries: ChaosFanatic, ElderChaosDruid,
// DerangedArchaeologist, ChaosElemental and
// CrazyArchaeologist. Behaviour reimplemented from the
// upstream plugins; nothing copied verbatim.
//
// Named gaps: the Elder Chaos druid pull runs on the
// druid's own attack turns and on player process ticks
// rather than a dedicated pre-combat task; tile
// projectiles use the shared projectile sender.

import (
	"sort"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// region191 is the world collision surface, installed by
// cmd/server (SetRegionManager). Nil means unclipped.
var region191 *game.RegionManager

// SetRegionManager installs the region collision surface.
func SetRegionManager(region *game.RegionManager) {
	region191 = region
}

func blocked191(loc game.Location, area *game.PrivateArea) bool {
	if region191 == nil {
		return false
	}
	if area != nil {
		return region191.BlockedInArea(loc, area)
	}
	return region191.Blocked(loc)
}

func canMove191(from, to game.Location, area *game.PrivateArea) bool {
	if region191 == nil {
		return true
	}
	if area != nil {
		return region191.CanMoveInArea(from.X, from.Y, to.X, to.Y,
			from.Z, 1, 1, area)
	}
	return region191.CanMove(from.X, from.Y, to.X, to.Y, from.Z, 1, 1)
}

func randInt191(max int) int {
	if max <= 0 {
		return 0
	}
	value := int(randFloat191() * float64(max+1))
	if value > max {
		return max
	}
	return value
}

func playersWithin191(from string, npc *game.NPC,
	distance int) []*game.Player {
	api := instance.api(from)
	if api == nil || npc == nil {
		return nil
	}
	var out []*game.Player
	for _, p := range api.WorldPlayers() {
		if p == nil || !p.IsRegistered() {
			continue
		}
		if p.Location().Distance(npc.Location()) <= distance {
			out = append(out, p)
		}
	}
	return out
}

func tileProjectile191(npc *game.NPC, from, to game.Location,
	projectileID int) {
	game.NewProjectile(from, to, nil, projectileID, 40, 80,
		31, 43, nil).SendProjectile()
	_ = npc
}

func splashDamage191(p *game.Player, damage int) {
	if p == nil || damage < 0 {
		return
	}
	if combat := p.GetCombat(); combat != nil &&
		combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(damage, game.HitMaskRed),
		})
	}
}

func disarmSlot191(p *game.Player, slot int) bool {
	item := p.Equipment().Get(slot)
	if item.ID() <= 0 || item.Amount() <= 0 {
		return false
	}
	if p.Inventory().GetFreeSlots() <= 0 &&
		!(p.ItemDefinitions() != nil && p.ItemDefinitions().IsStackable(item.ID()) && p.Inventory().Contains(item.ID())) {
		return false
	}
	p.Equipment().Set(slot, game.NewItem(-1, 0))
	p.Inventory().Add(item, false)
	return true
}

func refreshDisarm191(p *game.Player) {
	p.Equipment().RefreshItems()
	p.Inventory().RefreshItems()
	game.AssignWeaponInterface(p)
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

// --- ChaosFanatic -----------------------------------------------------

const (
	fanaticStandard191 = iota
	fanaticExplosion191
	fanaticDisarm191
)

var fanaticQuotes191 = []string{
	"BURN!",
	"WEUGH!",
	"Devilish Oxen Roll!!",
	"All your wilderness are belong to them!",
	"AhehHeheuhHhahueHuUEehEahAH!",
	"I shall call him squidgy and he shall be my squidgy!!",
}

func fanaticChoice191(cooldown, roll int) (attack, next int) {
	if cooldown > 0 {
		return fanaticStandard191, cooldown - 1
	}
	switch {
	case roll < 10:
		return fanaticStandard191, 0
	case roll < 14:
		return fanaticExplosion191, 12
	default:
		return fanaticDisarm191, 0
	}
}

func explosionTiles191(centre game.Location) []game.Location {
	around := []game.Location{}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			around = append(around, game.Location{
				X: centre.X + dx, Y: centre.Y + dy, Z: centre.Z,
			})
		}
	}
	tiles := []game.Location{centre}
	for len(tiles) < 3 && len(around) > 0 {
		index := randInt191(len(around) - 1)
		tiles = append(tiles, around[index])
		around = append(around[:index], around[index+1:]...)
	}
	return tiles
}

type fanaticMethod191 struct {
	game.BaseCombatMethod
	attack  int
	landing int
}

func (m *fanaticMethod191) Type() game.CombatType {
	return game.CombatTypeMagic
}
func (m *fanaticMethod191) AttackDistance(*game.Mobile) int {
	return 8
}
func (m *fanaticMethod191) AttackSpeed(attacker *game.Mobile) int {
	return npcSpeed190(attacker)
}
func (m *fanaticMethod191) Hits(attacker,
	target *game.Mobile) []*game.PendingHit {
	if m.attack != fanaticStandard191 {
		return nil
	}
	delay := m.landing
	if delay <= 0 {
		delay = 2
	}
	return []*game.PendingHit{
		game.NewPendingHit(attacker, target, m, delay),
	}
}
func (m *fanaticMethod191) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	victim := target.AsPlayer()
	if npc == nil || victim == nil {
		return
	}
	cooldown := attrNumber(
		attacker.GetAttribute("chaos-fanatic:cooldown-attacks"))
	attack, next := fanaticChoice191(cooldown, randInt191(14))
	m.attack = attack
	attacker.SetAttribute("chaos-fanatic:cooldown-attacks", next)
	attacker.PerformAnimation(811, 0)
	attacker.ForceChat(
		fanaticQuotes191[randInt191(len(fanaticQuotes191)-1)])
	switch attack {
	case fanaticStandard191:
		end := game.ArrivalCycles(attacker, target, 67, 10)
		m.landing = game.TicksToLand(end)
		game.CreateProjectile(npc, victim, 554, 62, end, 31, 43).
			SendProjectile()
		if randInt191(1) == 0 {
			schedule189("ChaosFanatic", m.landing, func(int) bool {
				target.PerformGraphic(305, 2, 0)
				return true
			})
		}
	case fanaticExplosion191:
		tiles := explosionTiles191(target.Location())
		for _, tile := range tiles {
			tileProjectile191(npc, attacker.Location(), tile, 551)
		}
		schedule189("ChaosFanatic", 4, func(int) bool {
			for _, tile := range tiles {
				game.SendGlobalGraphic(157, 1, 0, tile, nil)
				for _, p := range playersWithin191(
					"ChaosFanatic", npc, 10) {
					if p.Location().Equals(tile) {
						attacker.SetAttribute(
							"chaos-fanatic:explosion-hit", true)
						splashDamage191(p, randInt191(31))
					}
				}
			}
			return true
		})
		attacker.GetCombat().SetAttackDelay(5)
	case fanaticDisarm191:
		tileProjectile191(npc, attacker.Location(),
			target.Location(), 551)
		schedule189("ChaosFanatic", 4, func(int) bool {
			if victim.Inventory().GetFreeSlots() > 0 {
				slot := randInt191(13)
				if disarmSlot191(victim, slot) {
					victim.SendMessage("You have been disarmed!")
					refreshDisarm191(victim)
				}
			}
			return true
		})
	}
}

var ChaosFanaticPlugin = plugins.Plugin{
	Name:        "ChaosFanatic",
	Description: "The Chaos Fanatic's attack mix of explosions, a disarming projectile and standard magic.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ChaosFanatic", api)
		api.RegisterNpcCombatMethodProvider([]int{6619},
			func(*game.NPC) any { return &fanaticMethod191{} }, false)
	},
}

// --- ElderChaosDruid --------------------------------------------------

var activeDruids191 sync.Map // *game.NPC -> bool

func druidBlockWanted191(target *game.Mobile) bool {
	p := target.AsPlayer()
	if p == nil {
		return false
	}
	return !game.TeleBlockIsBlocked(p) ||
		game.TeleBlockRemainingSeconds(p) <= 12
}

type druidMethod191 struct {
	game.BaseCombatMethod
	teleBlock bool
	landing   int
}

func (m *druidMethod191) Type() game.CombatType {
	return game.CombatTypeMagic
}
func (m *druidMethod191) AttackDistance(*game.Mobile) int { return 10 }
func (m *druidMethod191) AttackSpeed(*game.Mobile) int    { return 4 }
func (m *druidMethod191) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	victim := target.AsPlayer()
	if npc == nil || victim == nil {
		return
	}
	activeDruids191.Store(npc, true)
	m.teleBlock = druidBlockWanted191(target)
	if m.teleBlock {
		attacker.PerformAnimation(1819, 0)
		m.landing = 69
		game.CreateProjectile(npc, victim, 1299, 30, 69, 172, 124).
			WithAngle(16).WithProgress(64).SendProjectile()
		game.SendSound(attacker, game.NewSound(202, 1, 0, 0))
		return
	}
	attacker.PerformAnimation(11429, 0)
	attacker.PerformGraphic(158, 92, 0)
	distance := gap190(attacker, target)
	end := max(60, 32+10*distance)
	m.landing = end
	game.CreateProjectile(npc, victim, 159, 32, end, 172, 124).
		WithAngle(16).WithProgress(64).SendProjectile()
	game.SendSound(attacker, game.NewSound(222, 1, 0, 0))
}
func (m *druidMethod191) Hits(attacker,
	target *game.Mobile) []*game.PendingHit {
	delay := game.TicksToLand(m.landing)
	hit := game.NewPendingHit(attacker, target, m, delay)
	if m.teleBlock {
		if hit.IsAccurate() {
			if victim := target.AsPlayer(); victim != nil {
				target.PerformGraphic(345, 0, 69)
				game.SendSound(target,
					game.NewSound(203, 1, 69, 0))
				game.TeleBlockApply(victim, "an Elder Chaos druid")
			}
		}
		return []*game.PendingHit{hit.WithoutHitsplat()}
	}
	return []*game.PendingHit{hit}
}
func (m *druidMethod191) HandleAfterHitEffects(
	hit *game.PendingHit) {
	if hit == nil || hit.Target() == nil {
		return
	}
	if m.teleBlock {
		return
	}
	if hit.IsAccurate() {
		hit.Target().PerformGraphic(158, 92, 0)
		game.SendSound(hit.Target(), game.NewSound(227, 1, 0, 0))
		return
	}
	hit.Target().PerformGraphic(85, 0, 0)
}

func druidFlees191(npc *game.NPC, p *game.Player) bool {
	if p == nil || !p.IsRegistered() ||
		mobileHitpoints191(&p.Mobile) <= 0 {
		return false
	}
	if p.PrivateArea() != npc.PrivateArea() {
		return false
	}
	if p.GetCombat().Target() != nil {
		return false
	}
	distance := npc.Location().Distance(p.Location())
	if distance > 20 || distance < 0 {
		return false
	}
	for _, tile := range besideTiles191(npc.Location()) {
		if tile.Equals(p.Location()) {
			return false
		}
	}
	return p.MovementQueue() != nil && p.MovementQueue().Size() > 0
}

func besideTiles191(at game.Location) []game.Location {
	return []game.Location{
		{X: at.X, Y: at.Y - 1, Z: at.Z},
		{X: at.X - 1, Y: at.Y, Z: at.Z},
		{X: at.X + 1, Y: at.Y, Z: at.Z},
		{X: at.X, Y: at.Y + 1, Z: at.Z},
	}
}

func druidLanding191(npc *game.NPC, p *game.Player) (game.Location, bool) {
	at := npc.Location()
	var open []game.Location
	for _, tile := range besideTiles191(at) {
		if !blocked191(tile, npc.PrivateArea()) &&
			canMove191(at, tile, npc.PrivateArea()) {
			open = append(open, tile)
		}
	}
	if len(open) == 0 {
		return game.Location{}, false
	}
	sort.SliceStable(open, func(i, j int) bool {
		return open[i].Distance(p.Location()) <
			open[j].Distance(p.Location())
	})
	return open[0], true
}

func druidPull191(npc *game.NPC) {
	if npc == nil || !npc.IsRegistered() ||
		mobileHitpoints191(&npc.Mobile) <= 0 {
		activeDruids191.Delete(npc)
		return
	}
	combat := npc.GetCombat()
	if combat == nil || combat.GetAttackDelay() > 0 {
		return
	}
	entries := combat.RecentDamagerEntries()
	if combat.Target() == nil && len(entries) == 0 {
		activeDruids191.Delete(npc)
		return
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Damage > entries[j].Damage
	})
	for _, entry := range entries {
		p := entry.Player
		if !druidFlees191(npc, p) {
			continue
		}
		if !game.CanProjectileAttackBounds(npc.Location(),
			npc.Size(), npc.Size(), p.Location(), 1, 1) {
			continue
		}
		destination, ok := druidLanding191(npc, p)
		if !ok {
			return
		}
		event := map[string]any{
			"npc": npc, "player": p,
			"destination": destination, "blocked": false,
		}
		instance.emit("ElderChaosDruid",
			"combat:npc-teleports-player", event)
		if blocked, _ := event["blocked"].(bool); blocked {
			return
		}
		npc.ForceChat("You dare run from us!")
		p.SetLocation(destination)
		combat.SetAttackDelay(4)
		if combat.Target() == nil {
			combat.Attack(&p.Mobile)
		}
		return
	}
}

var ElderChaosDruidPlugin = plugins.Plugin{
	Name:        "ElderChaosDruid",
	Description: "Elder Chaos druids cast Wind Wave and Tele Block and teleport fleeing players back beside them.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ElderChaosDruid", api)
		api.RegisterNpcCombatMethodProvider([]int{6607, 7995},
			func(*game.NPC) any { return &druidMethod191{} }, false)
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			activeDruids191.Range(func(key, _ any) bool {
				if npc, ok := key.(*game.NPC); ok {
					druidPull191(npc)
				}
				return true
			})
		})
	},
}

// --- DerangedArchaeologist --------------------------------------------

const (
	derangedSpecial191 = iota
	derangedRanged191
	derangedMelee191
)

var derangedLines191 = []string{
	"Round and round and round and round!",
	"The plants! They're alive!",
	"They came from the ground! They came from the ground!!!",
	"The doors won't stay closed forever!",
	"They're cheering! Why are they cheering?",
	"Time is running out! She will rise again!!!",
}

func derangedChoice191(adjacent, ready bool, roll int) int {
	if adjacent {
		return derangedMelee191
	}
	if ready && roll == 0 {
		return derangedSpecial191
	}
	return derangedRanged191
}

func scatterTiles191(centre game.Location, count, radius int,
	taken []game.Location) []game.Location {
	seen := map[[2]int]bool{{centre.X, centre.Y}: true}
	for _, tile := range taken {
		seen[[2]int{tile.X, tile.Y}] = true
	}
	var tiles []game.Location
	for guard := 0; len(tiles) < count && guard < 50; guard++ {
		tile := game.Location{
			X: centre.X + randInt191(radius*2) - radius,
			Y: centre.Y + randInt191(radius*2) - radius,
			Z: centre.Z,
		}
		key := [2]int{tile.X, tile.Y}
		if seen[key] {
			continue
		}
		seen[key] = true
		tiles = append(tiles, tile)
	}
	return tiles
}

func explosionDamage191(tile, player game.Location,
	direct, splash int) int {
	distance := max(abs191(tile.X-player.X), abs191(tile.Y-player.Y))
	switch distance {
	case 0:
		return randInt191(direct)
	case 1:
		return randInt191(splash)
	default:
		return 0
	}
}

type derangedMethod191 struct {
	game.BaseCombatMethod
	attack  int
	landing int
}

func (m *derangedMethod191) Type() game.CombatType {
	if m.attack == derangedMelee191 {
		return game.CombatTypeMelee
	}
	return game.CombatTypeRanged
}
func (m *derangedMethod191) AttackDistance(*game.Mobile) int {
	if m.attack == derangedMelee191 {
		return 1
	}
	return 10
}
func (m *derangedMethod191) AttackSpeed(attacker *game.Mobile) int {
	return npcSpeed190(attacker)
}
func (m *derangedMethod191) Hits(attacker,
	target *game.Mobile) []*game.PendingHit {
	if m.attack == derangedSpecial191 {
		return nil
	}
	delay := m.landing
	if m.attack == derangedMelee191 {
		delay = 0
	} else if delay <= 0 {
		delay = 2
	}
	return []*game.PendingHit{
		game.NewPendingHit(attacker, target, m, delay),
	}
}
func (m *derangedMethod191) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	victim := target.AsPlayer()
	if npc == nil || victim == nil {
		return
	}
	adjacent := target.Location().Distance(attacker.Location()) < 2 &&
		target.Location().Distance(attacker.Location()) >= 0
	readyCycle := int64(attrNumber(attacker.GetAttribute(
		"deranged-archaeologist:special-ready-cycle")))
	ready := cycle190("DerangedArchaeologist") >= readyCycle
	m.attack = derangedChoice191(adjacent, ready, randInt191(2))
	switch m.attack {
	case derangedMelee191:
		attacker.PerformAnimation(425, 0)
		attacker.ForceChat(
			derangedLines191[randInt191(len(derangedLines191)-1)])
	case derangedSpecial191:
		attacker.SetAttribute(
			"deranged-archaeologist:special-ready-cycle",
			int(cycle190("DerangedArchaeologist")+25))
		attacker.PerformAnimation(3353, 0)
		attacker.ForceChat("Learn to Read!")
		centre := target.Location()
		opened := append([]game.Location{centre},
			scatterTiles191(centre, 2, 2, nil)...)
		for _, tile := range opened {
			tileProjectile191(npc, attacker.Location(), tile, 1260)
		}
		schedule189("DerangedArchaeologist", 4, func(int) bool {
			explodeDeranged191(npc, opened)
			burst := scatterTiles191(centre, 2, 2, opened)
			for _, tile := range burst {
				tileProjectile191(npc, centre, tile, 1260)
			}
			schedule189("DerangedArchaeologist", 4, func(int) bool {
				explodeDeranged191(npc, burst)
				return true
			})
			return true
		})
		attacker.GetCombat().SetAttackDelay(3)
	default:
		attacker.PerformAnimation(3353, 0)
		attacker.ForceChat(
			derangedLines191[randInt191(len(derangedLines191)-1)])
		end := game.ArrivalCycles(attacker, target, 45, 5)
		m.landing = game.TicksToLand(end)
		game.CreateProjectile(npc, victim, 1259, 40, end, 31, 43).
			SendProjectile()
		schedule189("DerangedArchaeologist", m.landing,
			func(int) bool {
				target.PerformGraphic(305, 2, 0)
				return true
			})
	}
}

func explodeDeranged191(npc *game.NPC, tiles []game.Location) {
	viewers := playersWithin191("DerangedArchaeologist", npc, 12)
	for _, tile := range tiles {
		game.SendGlobalGraphic(157, 1, 0, tile, nil)
	}
	for _, tile := range tiles {
		for _, p := range viewers {
			if damage := explosionDamage191(
				tile, p.Location(), 56, 18); damage > 0 {
				splashDamage191(p, damage)
			}
		}
	}
}

var DerangedArchaeologistPlugin = plugins.Plugin{
	Name:        "DerangedArchaeologist",
	Description: "The Deranged archaeologist: melee up close, ranged books at distance, and the exploding-book special.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DerangedArchaeologist", api)
		api.RegisterNpcCombatMethodProvider([]int{7806},
			func(*game.NPC) any { return &derangedMethod191{} }, false)
		api.OnNpcBeforeDeath(func(event *plugins.NpcBeforeDeathEvent) {
			if event != nil && event.NPC != nil && event.NPC.ID == 7806 {
				event.NPC.ForceChat("Oh!")
			}
		})
	},
}

// --- ChaosElemental ---------------------------------------------------

const (
	elementalDiscord191  = 558
	elementalDisarm191   = 551
	elementalTeleport191 = 554
)

func elementalChoice191(roll, typeRoll int) (attack int,
	combatType game.CombatType) {
	if roll == 0 {
		return elementalTeleport191, game.CombatTypeMagic
	}
	if roll <= 3 {
		return elementalDisarm191, game.CombatTypeMagic
	}
	types := []game.CombatType{
		game.CombatTypeMelee, game.CombatTypeRanged,
		game.CombatTypeMagic,
	}
	return elementalDiscord191, types[typeRoll%len(types)]
}

func markElementalPlayer191(npc *game.NPC, attribute string,
	p *game.Player) {
	if npc == nil || p == nil {
		return
	}
	players, _ := npc.GetAttribute(attribute).(map[*game.Player]bool)
	if players == nil {
		players = map[*game.Player]bool{}
	}
	players[p] = true
	npc.SetAttribute(attribute, players)
}

type elementalMethod191 struct {
	game.BaseCombatMethod
	attack     int
	combatType game.CombatType
	landing    int
}

func (m *elementalMethod191) Type() game.CombatType {
	if m.combatType == 0 {
		return game.CombatTypeMagic
	}
	return m.combatType
}
func (m *elementalMethod191) AttackDistance(*game.Mobile) int {
	return 8
}
func (m *elementalMethod191) AttackSpeed(attacker *game.Mobile) int {
	return npcSpeed190(attacker)
}
func (m *elementalMethod191) Hits(attacker,
	target *game.Mobile) []*game.PendingHit {
	if m.attack != elementalDiscord191 {
		return nil
	}
	delay := m.landing
	if delay <= 0 {
		delay = 2
	}
	return []*game.PendingHit{
		game.NewPendingHit(attacker, target, m, delay),
	}
}
func (m *elementalMethod191) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	victim := target.AsPlayer()
	if npc == nil || victim == nil {
		return
	}
	m.attack, m.combatType = elementalChoice191(
		randInt191(19), randInt191(2))
	attacker.PerformAnimation(attacker.GetAttackAnim(target), 0)
	end := game.ArrivalCycles(attacker, target, 45, 10)
	m.landing = game.TicksToLand(end)
	game.CreateProjectile(npc, victim, m.attack, 40, end, 31, 43).
		SendProjectile()
	if m.attack != elementalDiscord191 {
		attack := m.attack
		schedule189("ChaosElemental", m.landing, func(int) bool {
			applyElementalSpecial191(attack, npc, victim)
			return true
		})
	}
}
func (m *elementalMethod191) HandleAfterHitEffects(
	hit *game.PendingHit) {
	if hit == nil || hit.Target() == nil {
		return
	}
	if victim := hit.Target().AsPlayer(); victim != nil &&
		hit.TotalDamage() > 0 {
		if npc := hit.Attacker().AsNPC(); npc != nil {
			markElementalPlayer191(npc,
				"chaos-elemental:damaged-players", victim)
		}
	}
	graphic := 868
	switch m.combatType {
	case game.CombatTypeMelee:
		graphic = 869
	case game.CombatTypeRanged:
		graphic = 867
	}
	hit.Target().PerformGraphic(graphic, 0, 0)
}

func applyElementalSpecial191(attack int, npc *game.NPC,
	p *game.Player) {
	if p == nil {
		return
	}
	if attack == elementalDisarm191 {
		if disarmElemental191(p) {
			markElementalPlayer191(npc,
				"chaos-elemental:disarmed-players", p)
		}
		return
	}
	if attack == elementalTeleport191 {
		if destination, ok := elementalDestination191(npc, p); ok {
			p.SetLocation(destination)
			p.SendMessage("The Chaos elemental has teleported you.")
		}
	}
}

func disarmElemental191(p *game.Player) bool {
	var slots []int
	if p.Equipment().Get(game.WeaponSlot).ID() > 0 {
		slots = append(slots, game.WeaponSlot)
	}
	var rest []int
	for slot := 0; slot < 14; slot++ {
		if slot != game.WeaponSlot &&
			p.Equipment().Get(slot).ID() > 0 {
			rest = append(rest, slot)
		}
	}
	for i := len(rest) - 1; i > 0; i-- {
		j := randInt191(i)
		rest[i], rest[j] = rest[j], rest[i]
	}
	slots = append(slots, rest...)
	removed := 0
	for _, slot := range slots {
		if removed >= 4 {
			break
		}
		if disarmSlot191(p, slot) {
			removed++
		}
	}
	if removed == 0 {
		return false
	}
	refreshDisarm191(p)
	p.SendMessage("The Chaos elemental disarms you.")
	return true
}

func elementalDestination191(npc *game.NPC,
	p *game.Player) (game.Location, bool) {
	current := p.Location()
	var preferred, fallback []game.Location
	currentDistance := -1
	if npc != nil {
		currentDistance = current.Distance(npc.Location())
	}
	for dx := -4; dx <= 4; dx++ {
		for dy := -4; dy <= 4; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			candidate := game.Location{
				X: current.X + dx, Y: current.Y + dy, Z: current.Z,
			}
			if blocked191(candidate, p.PrivateArea()) {
				continue
			}
			if npc != nil && candidate.Equals(npc.Location()) {
				continue
			}
			if npc != nil &&
				candidate.Distance(npc.Location()) > currentDistance {
				preferred = append(preferred, candidate)
			} else {
				fallback = append(fallback, candidate)
			}
		}
	}
	choices := preferred
	if len(choices) == 0 {
		choices = fallback
	}
	if len(choices) == 0 {
		return game.Location{}, false
	}
	return choices[randInt191(len(choices)-1)], true
}

var ChaosElementalPlugin = plugins.Plugin{
	Name:        "ChaosElemental",
	Description: "The Chaos Elemental's special attacks: discord, disarm and teleport.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ChaosElemental", api)
		api.RegisterNpcCombatMethodProvider(
			[]int{2054, 2055, 5907, 6505},
			func(*game.NPC) any {
				return &elementalMethod191{
					attack:     elementalDiscord191,
					combatType: game.CombatTypeMagic,
				}
			}, false)
	},
}

// --- CrazyArchaeologist ------------------------------------------------

const (
	crazySpecial191 = iota
	crazyRanged191
	crazyMelee191
)

var crazyQuotes191 = []string{
	"You belong in a museum!",
	"I'm Bellock - respect me!",
	"Get off my site!",
	"These ruins are mine!",
	"Taste my knowledge!",
	"No-one messes with Bellock's dig!",
}

func crazyChoice191(adjacent bool, meleeRoll, specialRoll int) int {
	attack := crazyRanged191
	if adjacent && meleeRoll == 0 {
		attack = crazyMelee191
	}
	if specialRoll < 3 {
		attack = crazySpecial191
	}
	return attack
}

func coversTile191(book, tile game.Location) bool {
	return max(abs191(book.X-tile.X), abs191(book.Y-tile.Y)) <= 1
}

type crazyMethod191 struct {
	game.BaseCombatMethod
	attack  int
	landing int
}

func (m *crazyMethod191) Type() game.CombatType {
	if m.attack == crazyMelee191 {
		return game.CombatTypeMelee
	}
	return game.CombatTypeRanged
}
func (m *crazyMethod191) AttackDistance(*game.Mobile) int {
	switch m.attack {
	case crazyMelee191:
		return 1
	case crazySpecial191:
		return 8
	default:
		return 6
	}
}
func (m *crazyMethod191) AttackSpeed(attacker *game.Mobile) int {
	if m.attack == crazyMelee191 {
		return 3
	}
	return npcSpeed190(attacker)
}
func (m *crazyMethod191) Hits(attacker,
	target *game.Mobile) []*game.PendingHit {
	if m.attack == crazySpecial191 {
		return nil
	}
	delay := m.landing
	if m.attack == crazyMelee191 {
		delay = 0
	} else if delay <= 0 {
		delay = 2
	}
	return []*game.PendingHit{
		game.NewPendingHit(attacker, target, m, delay),
	}
}
func (m *crazyMethod191) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	victim := target.AsPlayer()
	if npc == nil || victim == nil {
		return
	}
	distance := target.Location().Distance(attacker.Location())
	m.attack = crazyChoice191(distance >= 0 && distance < 2,
		randInt191(1), randInt191(10))
	attacker.ForceChat(crazyQuotes191[randInt191(len(crazyQuotes191)-1)])
	switch m.attack {
	case crazyMelee191:
		attacker.PerformAnimation(423, 0)
	case crazySpecial191:
		attacker.PerformAnimation(3353, 0)
		attacker.ForceChat("Rain of knowledge!")
		centre := target.Location()
		opened := append([]game.Location{centre},
			scatterTiles191(centre, 2, 1, nil)...)
		for _, tile := range opened {
			tileProjectile191(npc, attacker.Location(), tile, 1260)
		}
		schedule189("CrazyArchaeologist", 4, func(int) bool {
			explodeCrazy191(npc, opened)
			burst := scatterTiles191(centre, 2, 1, opened)
			for _, tile := range burst {
				tileProjectile191(npc, centre, tile, 1260)
			}
			schedule189("CrazyArchaeologist", 2, func(int) bool {
				explodeCrazy191(npc, burst)
				return true
			})
			return true
		})
		attacker.GetCombat().SetAttackDelay(6)
	default:
		attacker.PerformAnimation(3353, 0)
		end := game.ArrivalCycles(attacker, target, 45, 5)
		m.landing = game.TicksToLand(end)
		game.CreateProjectile(npc, victim, 1259, 40, end, 31, 43).
			SendProjectile()
		schedule189("CrazyArchaeologist", m.landing, func(int) bool {
			target.PerformGraphic(305, 2, 0)
			return true
		})
	}
}

func explodeCrazy191(npc *game.NPC, tiles []game.Location) {
	players := playersWithin191("CrazyArchaeologist", npc, 10)
	for _, tile := range tiles {
		game.SendGlobalGraphic(157, 1, 0, tile, nil)
		damage := randInt191(24)
		for _, p := range players {
			if coversTile191(tile, p.Location()) {
				npc.SetAttribute(
					"crazy-archaeologist:rain-hit-tick",
					int(cycle190("CrazyArchaeologist")))
				splashDamage191(p, damage)
			}
		}
	}
}

var CrazyArchaeologistPlugin = plugins.Plugin{
	Name:        "CrazyArchaeologist",
	Description: "The Crazy archaeologist's ranged and exploding-book attacks, with his shouted quotes and death lines.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CrazyArchaeologist", api)
		api.RegisterNpcCombatMethodProvider([]int{6618},
			func(*game.NPC) any {
				return &crazyMethod191{attack: crazyRanged191}
			}, false)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			game.SetNpcRespawnTicks(6618, 15)
		})
		api.OnNpcBeforeDeath(func(event *plugins.NpcBeforeDeathEvent) {
			if event != nil && event.NPC != nil && event.NPC.ID == 6618 {
				event.NPC.ForceChat("Ow!")
			}
		})
	},
}
