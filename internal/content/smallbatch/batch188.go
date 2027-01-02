package smallbatch

// Phase 188 (docs/phases/PHASE188_PLAN.md), twenty-four
// more entries: AggressionToggle, SaveEvents, Retribution,
// PvpStatistics, ExactMoveCommand and
// HeadbarColourCommands in this file; PegasianBoots,
// AvernicTreads, WeaponPoison, OrnateMaulHandle,
// GiantsoulAmulet, CrystalHalberd, Arclight and
// SoulreaperAxe in batch188_items.go; TableItems, Wyson,
// WineOfZamorak, DairyCow, BerryBushes, NoteExchange,
// RejuvenationPool, MithrilSeeds, HoopSnake and Pennant
// in batch188_world.go. Transcribed/reimplemented from
// tsps-main server/plugins; ids transcribed from upstream
// ItemIdentifiers/NpcIdentifiers/ObjectIdentifiers. No
// verbatim imports (the weapon-poison family table and
// note-exchange merchant list are transcribed data).
//
// Named gaps: ExactMoveCommand's glide is a plain move
// (no NPC exact-move visual seam in Go) and
// HeadbarColourCommands' headbar shows nothing (no NPC
// headbar state in Go; ::ifcolour is live). SaveEvents'
// valuable check has no GE-value definition surface, so
// it reads the collection-log answer and the discard
// tradeable/dropable terms only. PvpStatistics counts
// an NPC killer as an other death (upstream);
// PlayerDyingEvent.KillerNPC carries it since Phase 190.

import (
	"math"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// randFloat188 is the batch's random source; tests pin it.
var randFloat188 = func() float64 { return randFloat187() }

func abs188(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func attrInt188(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	return attrNumber(p.GetAttribute(key))
}

// --- AggressionToggle ---------------------------------------------------

const ignoreToleranceAttr = "npc-aggression:ignore-tolerance"

var AggressionTogglePlugin = plugins.Plugin{
	Name:        "AggressionToggle",
	Description: "Adds the ::aggro command, an administrator cheat that keeps monsters aggressive after the ten-minute tolerance, usable by all if commands allow.",
	Register: func(api *plugins.Api) {
		instance.remember("AggressionToggle", api)
		api.PersistAttribute(ignoreToleranceAttr, false)
		api.RegisterCommand("aggro", toggleTolerance188, game.RightsAdministrator,
			"Toggle monsters staying aggressive after ten minutes")
		api.OnNpcAggressionTolerance(keepAggressive188)
	},
}

func toggleTolerance188(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	ignoring := p.GetAttribute(ignoreToleranceAttr) != true
	p.SetAttribute(ignoreToleranceAttr, ignoring)
	if ignoring {
		p.SendMessage("Monsters will stay aggressive towards you.")
	} else {
		p.SendMessage("Monsters will grow tolerant of you again after ten minutes.")
	}
	return true
}

func keepAggressive188(event *plugins.NpcAggressionToleranceEvent) {
	if event == nil || event.Player == nil || event.Override != nil {
		return
	}
	if event.Player.GetAttribute(ignoreToleranceAttr) == true {
		event.Override = plugins.BoolPtr(true)
	}
}

// --- SaveEvents ---------------------------------------------------------

const valuableItemCoins188 = 10_000_000

var SaveEventsPlugin = plugins.Plugin{
	Name:        "SaveEvents",
	Description: "Requests an immediate player save after important events: quest completions, reward-shop purchases, valuable discards and valuable drops.",
	Register: func(api *plugins.Api) {
		instance.remember("SaveEvents", api)
		api.OnCustomEvent("persistence:save", saveRequest188)
		api.OnCustomEvent("quest:completed", func(payload any) {
			if event, ok := payload.(*game.QuestCompletedEvent); ok && event != nil {
				requestSave188(event.Player, "quest-completion")
			}
		})
		api.OnCustomEvent("shop:purchase", saveShopPurchase188)
		api.OnCustomEvent("item:discarded", saveDiscarded188)
		api.OnCustomEvent("npc-drops:roll", saveLoot188)
	},
}

// requestSave188 is upstream request: through the
// CombatHooks.RequestSave seam cmd/server wires to the
// save coordinator. Nil seam means no save (tests).
func requestSave188(p *game.Player, reason string) {
	if p != nil && game.Hooks.RequestSave != nil {
		game.Hooks.RequestSave(p, reason)
	}
}

func saveRequest188(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := query["player"].(*game.Player)
	reason, _ := query["reason"].(string)
	requestSave188(p, reason)
}

func saveShopPurchase188(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	currency, _ := query["currency"].(string)
	if currency == "" || currency == "COINS" {
		return
	}
	p, _ := query["player"].(*game.Player)
	requestSave188(p, "reward-shop")
}

// valuable188 is upstream valuable, minus the GE-value
// term (no definition surface; see header): a discard of
// an untradeable/undroppable item, or a collection-log
// item, is valuable.
func valuable188(p *game.Player, item game.Item, discard bool) bool {
	if discard && p != nil {
		defs := p.ItemDefinitions()
		if !item.IsTradeable(defs) || !item.IsDropable(defs) {
			return true
		}
	}
	query := map[string]any{"itemId": item.ID(), "logged": false}
	instance.emit("SaveEvents", "collection-log:is-item", query)
	logged, _ := query["logged"].(bool)
	return logged
}

func saveDiscarded188(payload any) {
	event, ok := payload.(*game.ItemDiscardedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if valuable188(event.Player, event.Item, true) {
		requestSave188(event.Player, "valuable-item-discard")
	}
}

func saveLoot188(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := query["player"].(*game.Player)
	if p == nil {
		if killer, _ := query["killer"].(*game.Player); killer != nil {
			p = killer
		}
	}
	if p == nil {
		return
	}
	drops, _ := query["drops"].([]any)
	for _, raw := range drops {
		drop, _ := raw.(map[string]any)
		if drop == nil {
			continue
		}
		id := attrNumber(drop["itemId"])
		if id == 0 {
			id = attrNumber(drop["id"])
		}
		amount := attrNumber(drop["amount"])
		if id > 0 && amount > 0 && valuable188(p, game.NewItem(id, amount), false) {
			requestSave188(p, "rare-drop")
			return
		}
	}
}

// --- Retribution ----------------------------------------------------------

const (
	retributionGraphic       = 437
	retributionGraphicDelay  = 30
	retributionProjectile    = 438
	retributionSound         = 159
	retributionSoundRadius   = 5
	retributionMostNPCSize   = 9
	retributionPrayerDivisor = 4
)

var retributionNeighbours = [][2]int{
	{0, 1}, {1, 0}, {0, -1}, {-1, 0},
	{1, 1}, {1, -1}, {-1, -1}, {-1, 1},
}

var RetributionPlugin = plugins.Plugin{
	Name:        "Retribution",
	Description: "The Retribution prayer: when its user dies, nearby enemies take damage up to a quarter of their Prayer level, with its graphic and sound.",
	Register: func(api *plugins.Api) {
		instance.remember("Retribution", api)
		api.OnCustomEvent(game.PlayerDyingEventName, retribute188)
	},
}

func retributionMaxHit(p *game.Player) int {
	return p.Skills().MaxLevel(game.SkillPrayer) / retributionPrayerDivisor
}

// retributionSetsOff is upstream setsOff: prayer active,
// killing blow not reflected, retribution:trigger allows.
func retributionSetsOff(p *game.Player) bool {
	if p == nil || !game.PrayerActive(&p.Mobile, game.PrayerRetribution) {
		return false
	}
	var blow *game.HitDamage
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		blow = combat.HitQueue().LastAppliedHit()
	}
	if blow != nil && blow.IsReflected() {
		return false
	}
	query := map[string]any{"player": p, "hit": blow, "allow": true}
	instance.emit("Retribution", "retribution:trigger", query)
	allow, _ := query["allow"].(bool)
	return allow
}

// retributionReach is upstream reach: tiles from centre
// to the nearest tile a mobile covers.
func retributionReach(centre game.Location, at game.Location, size int) int {
	if size < 1 {
		size = 1
	}
	dx := max188(0, at.X-centre.X, centre.X-(at.X+size-1))
	dy := max188(0, at.Y-centre.Y, centre.Y-(at.Y+size-1))
	return max188(dx, dy)
}

func max188(values ...int) int {
	best := values[0]
	for _, v := range values[1:] {
		if v > best {
			best = v
		}
	}
	return best
}

// retributionIsEnemy is upstream isEnemy, minus the
// packet-sender mute (Go policy sends nothing itself).
func retributionIsEnemy(dying *game.Player, target *game.Mobile) bool {
	if dying == nil || target == nil || target == &dying.Mobile {
		return false
	}
	if !target.IsRegistered() {
		return false
	}
	if npc := target.AsNPC(); npc != nil {
		if npc.Dying || npc.CurrentHitpoints() <= 0 {
			return false
		}
		def := npc.Definition()
		if def == nil {
			return false
		}
		if attackable, ok := def.(interface{ IsAttackable() bool }); ok && !attackable.IsAttackable() {
			return false
		}
	} else if other := target.AsPlayer(); other != nil {
		if other.Dueling() != nil && other.Dueling().InDuel() {
			return false
		}
		if other.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			return false
		}
	} else {
		return false
	}
	return game.CanAttackByPolicy(&dying.Mobile, target, nil) == game.CanAttackOK
}

func retribute188(payload any) {
	event, ok := payload.(*game.PlayerDyingEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !retributionSetsOff(p) {
		return
	}
	centre := p.Location()
	most := retributionMaxHit(p)
	p.PerformGraphic(retributionGraphic, 0, retributionGraphicDelay)
	game.PlayAreaSound(game.PlayAreaSoundOptions{SoundID: retributionSound, X: centre.X, Y: centre.Y, Level: centre.Z, Radius: retributionSoundRadius, Source: p})
	for _, d := range retributionNeighbours {
		end := game.Location{X: centre.X + d[0], Y: centre.Y + d[1], Z: centre.Z}
		proj := game.NewProjectile(centre, end, nil, retributionProjectile,
			36, 48, 23.0/4, 23.0/4, nil)
		proj.WithAngle(0).WithProgress(0).SendProjectile()
	}
	// Land when the projectiles do: ticksToLand(48) = 1
	// (48 cycles at 30/cycle, rounded as upstream).
	land := func() { retributionLand(p, centre, most) }
	if api := instance.apis["Retribution"]; api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool {
			land()
			return true
		}))
	} else {
		land()
	}
}

func retributionLand(p *game.Player, centre game.Location, most int) {
	api := instance.apis["Retribution"]
	if api == nil {
		return
	}
	var targets []*game.Mobile
	for _, other := range api.WorldPlayers() {
		if other == nil || other.Location().Z != centre.Z {
			continue
		}
		if retributionReach(centre, other.Location(), 1) == 1 {
			targets = append(targets, &other.Mobile)
		}
	}
	// NPC occupants read the world NPC list (Phase 189
	// gap fix), falling back to the player's local list.
	for _, npc := range worldNPCs189(api, p) {
		if npc == nil || npc.Location().Z != centre.Z {
			continue
		}
		if retributionReach(centre, npc.Location(), npc.Size()) == 1 {
			targets = append(targets, &npc.Mobile)
		}
	}
	for _, target := range targets {
		if !retributionIsEnemy(p, target) {
			continue
		}
		damage := int(randFloat188() * float64(most+1))
		if damage > most {
			damage = most
		}
		hit := game.NewHitDamage(damage, game.HitMaskRed).MarkReflected().SetSource(&p.Mobile)
		if combat := target.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{hit})
		}
	}
}

// --- PvpStatistics --------------------------------------------------------

const (
	pvpPlayerKillsAttr  = "pvp:player-kills"
	pvpBotKillsAttr     = "pvp:bot-kills"
	pvpDeathsAttr       = "pvp:deaths"
	pvpBotDeathsAttr    = "pvp:bot-deaths"
	pvpOtherDeathsAttr  = "pvp:other-deaths"
	pvpEloAttr          = "pvp:elo"
	pvpKillstreakAttr   = "pvp:killstreak"
	pvpPlayerStreakAttr = "pvp:player-killstreak"
	pvpBotStreakAttr    = "pvp:bot-killstreak"
	pvpInitialElo       = 1000
	pvpEloK             = 32
)

var PvpStatisticsPlugin = plugins.Plugin{
	Name:        "PvpStatistics",
	Description: "Tracks PvP kills, deaths, kill streaks and Elo rating, separating player and bot opponents.",
	Register: func(api *plugins.Api) {
		instance.remember("PvpStatistics", api)
		api.PersistAttribute(pvpPlayerKillsAttr, 0)
		api.PersistAttribute(pvpDeathsAttr, 0)
		api.PersistAttribute(pvpBotDeathsAttr, 0)
		api.PersistAttribute(pvpBotKillsAttr, 0)
		api.PersistAttribute(pvpPlayerStreakAttr, 0)
		api.PersistAttribute(pvpBotStreakAttr, 0)
		api.PersistAttribute(pvpOtherDeathsAttr, 0)
		api.PersistAttribute(pvpEloAttr, pvpInitialElo)
		api.OnCustomEvent(game.PlayerDyingEventName, recordPvpDeath188)
		api.OnCustomEvent("pvp:stats", queryPvpStats188)
		registerPvpScoreboard243(api)
	},
}

func realPlayer188(p *game.Player) bool {
	return p != nil && !p.IsPlayerBot()
}

func pvpCount188(p *game.Player, key string, fallback int) int {
	if p == nil {
		return fallback
	}
	if _, ok := p.GetAttribute(key).(float64); ok || p.GetAttribute(key) != nil {
		if v := attrInt188(p, key); v >= 0 {
			return v
		}
		return fallback
	}
	return fallback
}

func pvpElo188(p *game.Player) int {
	if p == nil || p.GetAttribute(pvpEloAttr) == nil {
		return pvpInitialElo
	}
	return attrInt188(p, pvpEloAttr)
}

func pvpStats188(p *game.Player) map[string]any {
	playerKills := pvpCount188(p, pvpPlayerKillsAttr, 0)
	pvpDeaths := pvpCount188(p, pvpDeathsAttr, 0)
	return map[string]any{
		"playerKills":      playerKills,
		"botKills":         pvpCount188(p, pvpBotKillsAttr, 0),
		"pvpDeaths":        pvpDeaths,
		"botDeaths":        pvpCount188(p, pvpBotDeathsAttr, 0),
		"otherDeaths":      pvpCount188(p, pvpOtherDeathsAttr, 0),
		"kdr":              float64(playerKills) / float64(max188(1, pvpDeaths)),
		"elo":              pvpElo188(p),
		"killstreak":       pvpCount188(p, pvpKillstreakAttr, 0),
		"playerKillstreak": pvpCount188(p, pvpPlayerStreakAttr, 0),
		"botKillstreak":    pvpCount188(p, pvpBotStreakAttr, 0),
	}
}

func queryPvpStats188(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, _ := query["player"].(*game.Player); realPlayer188(p) {
		query["stats"] = pvpStats188(p)
	}
}

func savePvpStats188(p *game.Player) {
	instance.emit("PvpStatistics", "persistence:save",
		map[string]any{"player": p, "reason": "pvp-statistics"})
	instance.emit("PvpStatistics", "pvp:stats-changed",
		map[string]any{"player": p})
}

func recordPvpDeath188(payload any) {
	event, ok := payload.(*game.PlayerDyingEvent)
	if !ok || event == nil {
		return
	}
	victim, killer := event.Player, event.Killer
	victimReal := realPlayer188(victim)
	killerReal := killer != victim && realPlayer188(killer)
	if !victimReal && !killerReal {
		return
	}
	eligibility := map[string]any{"killer": killer, "killerNpc": event.KillerNPC, "victim": victim, "allow": true}
	instance.emit("PvpStatistics", "pvp:count-stats", eligibility)
	if allow, _ := eligibility["allow"].(bool); !allow {
		return
	}
	if victimReal {
		victim.SetAttribute(pvpPlayerStreakAttr, 0)
		victim.SetAttribute(pvpBotStreakAttr, 0)
	}
	switch {
	case victimReal && killerReal:
		winnerElo, loserElo := pvpElo188(killer), pvpElo188(victim)
		expected := 1 / (1 + math.Pow(10, float64(loserElo-winnerElo)/400))
		change := int(math.Round(pvpEloK * (1 - expected)))
		if change > loserElo {
			change = loserElo
		}
		killer.SetAttribute(pvpPlayerKillsAttr, pvpCount188(killer, pvpPlayerKillsAttr, 0)+1)
		killer.SetAttribute(pvpPlayerStreakAttr, pvpCount188(killer, pvpPlayerStreakAttr, 0)+1)
		victim.SetAttribute(pvpDeathsAttr, pvpCount188(victim, pvpDeathsAttr, 0)+1)
		killer.SetAttribute(pvpEloAttr, winnerElo+change)
		victim.SetAttribute(pvpEloAttr, loserElo-change)
		savePvpStats188(killer)
		savePvpStats188(victim)
	case victimReal:
		attr := pvpOtherDeathsAttr
		if killer != nil && killer.IsPlayerBot() {
			attr = pvpBotDeathsAttr
		}
		victim.SetAttribute(attr, pvpCount188(victim, attr, 0)+1)
		savePvpStats188(victim)
	case victim != nil && victim.IsPlayerBot() && killerReal:
		killer.SetAttribute(pvpBotKillsAttr, pvpCount188(killer, pvpBotKillsAttr, 0)+1)
		killer.SetAttribute(pvpBotStreakAttr, pvpCount188(killer, pvpBotStreakAttr, 0)+1)
		savePvpStats188(killer)
	}
}

// --- ExactMoveCommand -----------------------------------------------------

const (
	exactMoveDefaultNPC   = 14709
	exactMoveDefaultTiles = 4
	exactMoveDefaultLaps  = 1
	exactMoveMaxTiles     = 10
	exactMoveMaxLaps      = 5
)

var exactMoveDirections = [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}}

var ExactMoveCommandPlugin = plugins.Plugin{
	Name:        "ExactMoveCommand",
	Description: "Developer ::exactmove command that makes a spawned NPC glide across tiles, to test exact moves.",
	Register: func(api *plugins.Api) {
		instance.remember("ExactMoveCommand", api)
		api.RegisterCommand("exactmove", exactMove188, game.RightsDeveloper,
			"Test NPC exact movement")
	},
}

func commandArg188(parts []string, index, fallback, max int) int {
	if index >= len(parts) {
		return fallback
	}
	value, err := strconv.Atoi(parts[index])
	if err != nil || value <= 0 {
		return fallback
	}
	if value > max {
		return max
	}
	return value
}

func exactMoveHops188(tiles, laps int) [][2]int {
	var list [][2]int
	for lap := 0; lap < laps; lap++ {
		for _, d := range exactMoveDirections {
			list = append(list,
				[2]int{d[0] * tiles, d[1] * tiles},
				[2]int{-d[0] * tiles, -d[1] * tiles})
		}
	}
	return list
}

func exactMove188(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	api := instance.apis["ExactMoveCommand"]
	if api == nil {
		return false
	}
	p := event.Player
	npcID := commandArg188(event.Parts, 1, exactMoveDefaultNPC, 0x3fff)
	tiles := commandArg188(event.Parts, 2, exactMoveDefaultTiles, exactMoveMaxTiles)
	laps := commandArg188(event.Parts, 3, exactMoveDefaultLaps, exactMoveMaxLaps)
	snap := false
	for _, part := range event.Parts {
		if part == "snap" {
			snap = true
		}
	}
	at := p.Location()
	npc := api.SpawnNpc(npcID, game.Location{X: at.X, Y: at.Y + 3, Z: at.Z}, nil)
	if npc == nil {
		p.SendMessage("Couldn't spawn NPC " + strconv.Itoa(npcID) + ".")
		return true
	}
	npc.SetSkipDefaultRespawn(true)
	if queue := npc.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	hops := exactMoveHops188(tiles, laps)
	verb := "Gliding"
	if snap {
		verb = "Teleporting"
	}
	p.SendMessage(verb + " NPC " + strconv.Itoa(npcID) + " " +
		strconv.Itoa(tiles) + " tiles a tick, " + strconv.Itoa(len(hops)) + " hops.")
	tick := 0
	if tm := api.GetTaskManager(); tm != nil {
		tm.Schedule(game.NewTask(1, func(int64) bool {
			tick++
			if !npc.IsRegistered() {
				return true
			}
			if tick-2 >= 0 && tick-2 < len(hops) {
				hop := hops[tick-2]
				from := npc.Location()
				// Named gap: no NPC exact-move visual seam;
				// glide and snap both move plainly.
				npc.SetLocation(game.Location{
					X: from.X + hop[0], Y: from.Y + hop[1], Z: from.Z})
				return false
			}
			if tick >= len(hops)+4 {
				api.RemoveNpc(npc)
				return true
			}
			return false
		}))
	}
	return true
}

// --- HeadbarColourCommands --------------------------------------------------

const (
	headbarDefaultNPC    = 14707
	headbarDefaultBar    = 81
	headbarDefaultCycles = 390
	headbarHoldTicks     = 3
)

var headbarWidths188 = map[int]int{11: 120, 20: 120, 81: 100}

var HeadbarColourCommandsPlugin = plugins.Plugin{
	Name:        "HeadbarColourCommands",
	Description: "Developer commands ::headbar and ::ifcolour, to try NPC headbars and recolour interface components.",
	Register: func(api *plugins.Api) {
		instance.remember("HeadbarColourCommands", api)
		api.RegisterCommand("headbar", headbar188, game.RightsDeveloper,
			"Test NPC health-bar animations")
		api.RegisterCommand("ifcolour", ifColour188, game.RightsDeveloper,
			"Set a widget colour")
	},
}

func headbarArg188(parts []string, index, fallback, max int) int {
	if index >= len(parts) {
		return fallback
	}
	value, err := strconv.Atoi(parts[index])
	if err != nil || value < 0 {
		return fallback
	}
	if value > max {
		return max
	}
	return value
}

func headbar188(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	api := instance.apis["HeadbarColourCommands"]
	if api == nil {
		return false
	}
	p := event.Player
	npcID := headbarArg188(event.Parts, 1, headbarDefaultNPC, 0x3fff)
	barID := headbarArg188(event.Parts, 2, headbarDefaultBar, 0x7ffe)
	cycles := headbarArg188(event.Parts, 3, headbarDefaultCycles, 6000)
	if cycles < 1 {
		cycles = 1
	}
	width, known := headbarWidths188[barID]
	if !known {
		width = 30
	}
	at := p.Location()
	npc := api.SpawnNpc(npcID, game.Location{X: at.X, Y: at.Y + 3, Z: at.Z}, nil)
	if npc == nil {
		p.SendMessage("Couldn't spawn NPC " + strconv.Itoa(npcID) + ".")
		return true
	}
	npc.SetSkipDefaultRespawn(true)
	if queue := npc.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	fillTicks := (cycles + 29) / 30
	half := 2 + fillTicks + 1
	removed := half + headbarHoldTicks
	gone := removed + headbarHoldTicks
	p.SendMessage("Headbar " + strconv.Itoa(barID) + " (" + strconv.Itoa(width) +
		" wide) over NPC " + strconv.Itoa(npcID) + ": filling over " +
		strconv.Itoa(cycles) + " cycles.")
	tick := 0
	if tm := api.GetTaskManager(); tm != nil {
		tm.Schedule(game.NewTask(1, func(int64) bool {
			tick++
			if !npc.IsRegistered() {
				return true
			}
			// Named gap: no NPC headbar state in Go, so the
			// fill/half/remove steps show nothing; the NPC
			// still spawns and is removed on schedule.
			if tick >= gone {
				api.RemoveNpc(npc)
				return true
			}
			_ = half
			_ = removed
			return false
		}))
	}
	return true
}

type interfaceColourSender interface {
	SendInterfaceColour(uid, colour int)
}

func ifColour188(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if len(event.Parts) < 4 {
		p.SendMessage("Usage: ::ifcolour <groupId> <childId> <rgb15>")
		return true
	}
	groupID, err1 := strconv.Atoi(event.Parts[1])
	childID, err2 := strconv.Atoi(event.Parts[2])
	colour, err3 := strconv.Atoi(event.Parts[3])
	if err1 != nil || err2 != nil || err3 != nil {
		p.SendMessage("Usage: ::ifcolour <groupId> <childId> <rgb15>")
		return true
	}
	if sender, ok := p.Session.(interfaceColourSender); ok {
		sender.SendInterfaceColour((groupID<<16)|childID, colour)
	}
	p.SendMessage("Coloured " + strconv.Itoa(groupID) + ":" +
		strconv.Itoa(childID) + " " + strconv.Itoa(colour) + ".")
	return true
}
