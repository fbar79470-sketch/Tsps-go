package hunter

import (
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ImplingTracker.Hunter.js + Overworld.Hunter.js + LuckyLoot.Hunter.js
// — the overworld impling spawns, the catch totals and the lucky
// loot. Citations are line numbers in those files.

// ImplingCaughtEvent is the payload of "hunter:impling-caught"
// (Catching.Hunter.js catchImpling: { player, npc, npcId, puro,
// handled }). Overworld.caught and ImplingTracker.caught both
// answer it.
type ImplingCaughtEvent struct {
	Player  *game.Player
	NPC     *game.NPC
	NpcID   int
	Puro    bool
	Handled bool
}

// LuckyLootRequest is the payload of "hunter:lucky-loot"
// (Catching.Hunter.js rewards: { player, rewards }); the
// LuckyLoot answerer fills Rewards.
type LuckyLootRequest struct {
	Player  *game.Player
	Rewards []itemAmount
}

// ImplingLootRequest is the payload of "hunter:impling-loot"
// (Catching.Hunter.js rewards: { player, impling, rewards });
// content may change the jar's loot before its clue rolls.
type ImplingLootRequest struct {
	Player  *game.Player
	Impling string
	Rewards []itemAmount
}

// ImplingClueChanceRequest is the payload of
// "hunter:impling-clue-chance" (Catching.Hunter.js rewards:
// { player, impling, tier, oneIn }); content may make the
// clue likelier by lowering OneIn.
type ImplingClueChanceRequest struct {
	Player  *game.Player
	Impling string
	Tier    string
	OneIn   int
}

// JarKeptRequest is the payload of "hunter:jar-kept"
// (Catching.Hunter.js loot: { player, kept }); content may
// keep the jar whole.
type JarKeptRequest struct {
	Player *game.Player
	Kept   bool
}

// Overworld constants (Overworld.Hunter.js:8-15).
const (
	// overworldCycleTicks is Overworld.Hunter.js CYCLE_TICKS.
	overworldCycleTicks = 3000
	// overworldManifestTicks is Overworld.Hunter.js MANIFEST_TICKS.
	overworldManifestTicks = 200
	// overworldCaughtTicks is Overworld.Hunter.js CAUGHT_TICKS.
	overworldCaughtTicks = 2
	// overworldHighCount is Overworld.Hunter.js HIGH_COUNT.
	overworldHighCount = 4
)

// overworldSpawn is one Overworld.Hunter.js spawned entry:
// { visibleAt, removeAt }.
type overworldSpawn struct {
	visibleAt int64
	removeAt  int64
}

// implingMaps lazily initialises the impling maps.
func (s *shared) implingMaps() {
	if s.implingState == nil {
		s.implingState = &implingState{}
	}
	if s.implingState.spawned == nil {
		s.implingState.spawned = map[*game.NPC]*overworldSpawn{}
	}
}

// registerImplings wires the Implings hooks
// (Hunter.plugin.js: the "hunter:impling-caught" listeners and
// the "hunter:lucky-loot" answerer).
func (s *shared) registerImplings(api *plugins.Api) {
	s.implingMaps()
	api.OnCustomEvent("hunter:impling-caught", s.overworldCaught)
	api.OnCustomEvent("hunter:impling-caught", s.implingTrackerCaught)
	api.OnCustomEvent("hunter:lucky-loot", s.luckyLootAnswer)
}

// processOverworld advances the overworld impling spawns on the
// Hunter tick (Overworld.Hunter.js process).
func (s *shared) processOverworld() {
	s.implingMaps()
	if s.tick%overworldCycleTicks == 1 {
		s.overworldCycle()
	}
	for npc, state := range s.implingState.spawned {
		if state.visibleAt != 0 && s.tick >= state.visibleAt {
			state.visibleAt = 0
			npc.Visible = true
		}
		if state.removeAt != 0 && s.tick >= state.removeAt {
			s.removeOverworldNPC(npc)
			delete(s.implingState.spawned, npc)
		}
	}
}

// clearOverworld clears the overworld impling spawns at shutdown
// (Overworld.Hunter.js clear).
func (s *shared) clearOverworld() {
	s.implingMaps()
	for npc := range s.implingState.spawned {
		s.removeOverworldNPC(npc)
	}
	s.implingState.spawned = map[*game.NPC]*overworldSpawn{}
}

func (s *shared) removeOverworldNPC(npc *game.NPC) {
	if npc == nil {
		return
	}
	if s.removeNPC != nil {
		s.removeNPC(npc)
	}
}

// overworldWeighted is Overworld.Hunter.js weighted: one key
// from a weight table. Keys iterate sorted so the draw is
// stable for a seeded roll (the distribution is the same in
// any order).
func overworldWeighted(table map[string]int) string {
	if len(table) == 0 {
		return ""
	}
	keys := make([]string, 0, len(table))
	total := 0
	for key, weight := range table {
		keys = append(keys, key)
		total += weight
	}
	sort.Strings(keys)
	draw := roll(1, total)
	for _, key := range keys {
		draw -= table[key]
		if draw <= 0 {
			return key
		}
	}
	return keys[len(keys)-1]
}

// overworldCycle is Overworld.Hunter.js cycle: every 30 minutes
// the wandering implings despawn and new ones appear at random
// spawn points, invisible for two minutes. Four come from the
// high table, N (5-10) rolls on the mid table and 2N on the low
// table. Prifddinas gets one crystal impling on the same timer.
func (s *shared) overworldCycle() {
	if !s.tablesOK() {
		return
	}
	s.clearOverworld()
	keys := []string{}
	for i := 0; i < overworldHighCount; i++ {
		keys = append(keys, overworldWeighted(s.tables.ImplingSpawnTables["high"]))
	}
	mids := roll(5, 10)
	for i := 0; i < mids; i++ {
		keys = append(keys, overworldWeighted(s.tables.ImplingSpawnTables["mid"]))
	}
	for i := 0; i < mids*2; i++ {
		keys = append(keys, overworldWeighted(s.tables.ImplingSpawnTables["low"]))
	}
	for _, key := range keys {
		if len(s.tables.ImplingSpawnPoints) == 0 {
			continue
		}
		s.overworldSpawn(key, s.tables.ImplingSpawnPoints[roll(0, len(s.tables.ImplingSpawnPoints)-1)])
	}
	s.overworldSpawn("CRYSTAL", s.tables.ImplingSpawnPrifddinas)
}

// overworldSpawn is Overworld.Hunter.js spawn.
//
// DEVIATION: Api.SpawnNpc carries no wander radius, so the
// spawned impling does not wander (Overworld.Hunter.js
// WANDER_RADIUS 8 is an estimate — the Wiki does not give the
// wander range — and the Go spawn seam has nowhere to put it).
func (s *shared) overworldSpawn(key string, at game.Location) {
	if !s.tablesOK() || s.api == nil {
		return
	}
	row := s.tables.ImplingByKey[key]
	if row == nil || len(row.NPCs) == 0 {
		return
	}
	npc := s.api.SpawnNpc(row.NPCs[0], at, nil)
	if npc == nil {
		return
	}
	npc.Visible = false
	s.implingMaps()
	s.implingState.spawned[npc] = &overworldSpawn{visibleAt: s.tick + overworldManifestTicks}
}

// overworldCaught is Overworld.Hunter.js caught: takes over a
// caught overworld impling — it is removed after its animation
// and not replaced until the next cycle.
func (s *shared) overworldCaught(payload any) {
	event, ok := payload.(*ImplingCaughtEvent)
	if !ok || event == nil || event.NPC == nil {
		return
	}
	s.implingMaps()
	state, ok := s.implingState.spawned[event.NPC]
	if !ok {
		return
	}
	event.Handled = true
	state.removeAt = s.tick + overworldCaughtTicks
	if combat := event.NPC.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
}

// ---- ImplingTracker.Hunter.js ----

// Tracker constants (ImplingTracker.Hunter.js:12-20).
const (
	// trackerMainModalOpenScript is MAINMODAL_OPEN_SCRIPT.
	trackerMainModalOpenScript = 2524
	// trackerBuildScript is TRACKER_BUILD_SCRIPT.
	trackerBuildScript = 1327
)

// trackerImplings is ImplingTracker.Hunter.js IMPLINGS: the
// tracker's labels in live's order.
var trackerImplings = []string{"Baby", "Young", "Gourmet", "Earth", "Essence", "Eclectic", "Nature", "Magpie", "Ninja", "Crystal", "Dragon", "Lucky"}

// trackerPuroAbsent is ImplingTracker.Hunter.js PURO_ABSENT:
// crystal implings are never in Puro-Puro.
var trackerPuroAbsent = map[string]bool{"Crystal": true}

// trackerIndexByNPCName maps "<label> impling" to its list
// index (ImplingTracker.Hunter.js INDEX_BY_NPC_NAME).
func trackerIndexByNPCName(name string) (int, bool) {
	for i, label := range trackerImplings {
		if name == label+" impling" {
			return i, true
		}
	}
	return 0, false
}

// implingTotals reads a player's persisted impling totals
// (ImplingTracker.Hunter.js totals): surface and puro counts
// in trackerImplings order. The attribute stores
// {surface: [...], puro: [...]}; numbers read back as int,
// int64 or float64 depending on the persist round-trip.
func (s *shared) implingTotals(p *game.Player) (surface, puro []int) {
	surface = make([]int, len(trackerImplings))
	puro = make([]int, len(trackerImplings))
	if p == nil {
		return surface, puro
	}
	read := func(v any, dst []int) {
		switch list := v.(type) {
		case []int:
			for i := range dst {
				if i < len(list) && list[i] > 0 {
					dst[i] = list[i]
				}
			}
		case []any:
			for i := range dst {
				if i < len(list) {
					switch n := list[i].(type) {
					case int:
						if n > 0 {
							dst[i] = n
						}
					case int64:
						if n > 0 {
							dst[i] = int(n)
						}
					case float64:
						if n > 0 {
							dst[i] = int(n)
						}
					}
				}
			}
		}
	}
	switch saved := p.GetAttribute(implingTotalsAttribute).(type) {
	case map[string]any:
		read(saved["surface"], surface)
		read(saved["puro"], puro)
	case map[string][]int:
		read(saved["surface"], surface)
		read(saved["puro"], puro)
	}
	return surface, puro
}

// implingTrackerCaught is ImplingTracker.Hunter.js caught
// (hunter:impling-caught): one more of that impling on the tab
// where it was caught.
func (s *shared) implingTrackerCaught(payload any) {
	event, ok := payload.(*ImplingCaughtEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	index, ok := trackerIndexByNPCName(s.npcName(event.NpcID))
	if !ok {
		return
	}
	surface, puro := s.implingTotals(event.Player)
	if event.Puro {
		puro[index]++
	} else {
		surface[index]++
	}
	event.Player.SetAttribute(implingTotalsAttribute, map[string]any{"surface": surface, "puro": puro})
}

// trackerList is ImplingTracker.Hunter.js list: one
// "<Name>:<br><col=ffffff><count>" entry per impling, joined
// with "|"; absent entries (Puro-Puro crystal) render greyed
// with no count.
func trackerList(counts []int, absent map[string]bool) string {
	parts := make([]string, len(trackerImplings))
	for i, label := range trackerImplings {
		if absent[label] {
			parts[i] = fmt.Sprintf("<col=a46c19>%s:<br><col=a49f99>-", label)
		} else {
			parts[i] = fmt.Sprintf("%s:<br><col=ffffff>%d", label, counts[i])
		}
	}
	return strings.Join(parts, "|")
}

// trackerSender is the session surface checkTotals needs
// (the farming interfaceSender precedent).
type trackerSender interface {
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

// implingCheckTotals is ImplingTracker.Hunter.js checkTotals:
// the butterfly net's "Check totals" (worn: "Check Totals"),
// which opens the Impling Tracker (ii_tracker, 180) as the
// main modal, then runs ii_tracker_build (1327) with the
// Surface World list, the Puro-Puro list and the two tabs'
// components (scroll layer, text layer, model layer,
// scrollbar: 180:4/6/5/3 and 180:8/10/9/7).
func (s *shared) implingCheckTotals(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	p := event.Player
	group, ok, _ := s.tables.defs.GetInterfaceId("ii_tracker")
	if !ok || group <= 0 {
		return false
	}
	surface, puro := s.implingTotals(p)
	sender, ok := p.Session.(trackerSender)
	if !ok {
		// No session to render into; the click is still
		// claimed (a bot / headless player has no modal).
		return true
	}
	sender.SendInterfaceScriptWithArgs(trackerMainModalOpenScript, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	p.SendInterface(group)
	args := []game.ClientScriptArg{
		game.ClientScriptString(trackerList(surface, nil)),
		game.ClientScriptString(trackerList(puro, trackerPuroAbsent)),
	}
	for _, child := range []int{4, 6, 5, 3} {
		args = append(args, game.ClientScriptInt((group<<16)|child))
	}
	for _, child := range []int{8, 10, 9, 7} {
		args = append(args, game.ClientScriptInt((group<<16)|child))
	}
	sender.SendClientScript(trackerBuildScript, args...)
	return true
}

// ---- LuckyLoot.Hunter.js ----

// luckyLootAnswer answers "hunter:lucky-loot" with
// LuckyLoot.Hunter.js roll.
func (s *shared) luckyLootAnswer(payload any) {
	req, ok := payload.(*LuckyLootRequest)
	if !ok || req == nil {
		return
	}
	req.Rewards = s.luckyLootRoll()
}

// luckyLootRoll is LuckyLoot.Hunter.js roll: one tier at
// random, then one weighted row from it (Wiki reward-casket
// per-roll tables; Lucky never rolls mimic/tertiary rewards).
// Tiers iterate sorted so the draw is stable for a seeded
// roll.
func (s *shared) luckyLootRoll() []itemAmount {
	if !s.tablesOK() || len(s.tables.LuckyLoot) == 0 {
		return nil
	}
	tiers := make([]string, 0, len(s.tables.LuckyLoot))
	for tier := range s.tables.LuckyLoot {
		tiers = append(tiers, tier)
	}
	sort.Strings(tiers)
	table := s.tables.LuckyLoot[tiers[roll(0, len(tiers)-1)]]
	if len(table) == 0 {
		return nil
	}
	var total float64
	for _, row := range table {
		total += row.Weight
	}
	draw := mathRandFloat64() * total
	picked := table[len(table)-1]
	for _, row := range table {
		draw -= row.Weight
		if draw < 0 {
			picked = row
			break
		}
	}
	id := picked.ItemID
	if id < 0 {
		return nil
	}
	if picked.Noted {
		if obj := s.tables.defs.GetItem(id); obj != nil && obj.Note > 0 {
			id = obj.Note
		}
	}
	return []itemAmount{{ID: id, Amount: roll(picked.Min, picked.Max)}}
}
