package hunter

import (
	"fmt"
	"math"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Catching.Hunter.js — falconry (hire/catch), butterflies +
// moths, implings (catch/loot) and the released-butterfly boost
// (onItemOnPlayer), plus the falcon equipment gate.
// Citations are line numbers in Catching.Hunter.js.

// Catching constants (Catching.Hunter.js:10-35).
const (
	// implingCatchSound is Catching.Hunter.js IMPLING_CATCH_SOUND.
	implingCatchSound = 2623
	// caughtTicks is Catching.Hunter.js CAUGHT_TICKS.
	caughtTicks = 2
	// outsideRespawnTicks is Catching.Hunter.js OUTSIDE_RESPAWN_TICKS.
	outsideRespawnTicks = 100
	// jarMessage is Catching.Hunter.js JAR_MESSAGE.
	jarMessage = "You manage to catch the impling and squeeze it into a jar."
	// lootMessage is Catching.Hunter.js LOOT_MESSAGE.
	lootMessage = "You manage to catch the impling and acquire some loot."
	// noJarMessage is Catching.Hunter.js NO_JAR_MESSAGE.
	noJarMessage = "You don't have an empty impling jar in which to keep an impling."
	// lostPreyMessage is Catching.Hunter.js LOST_PREY_MESSAGE.
	lostPreyMessage = "Your falcon has left its prey. You see it heading back toward the falconer."
	// noSpaceMessage is Catching.Hunter.js NO_SPACE_MESSAGE.
	noSpaceMessage = "You'll need to clear some space in your pack to catch this impling without a jar."
	// releaseSound is Catching.Hunter.js RELEASE_SOUND.
	releaseSound = 7870
	// releaseDelay is Catching.Hunter.js RELEASE_DELAY.
	releaseDelay = 45
	// releaseHeight is Catching.Hunter.js RELEASE_HEIGHT.
	releaseHeight = 190
	// releasedTicks is Catching.Hunter.js RELEASED_TICKS.
	releasedTicks = 1
	// falconDueTicks is the falcon's 100-tick prey window
	// (Catching.Hunter.js catchFalcon: due H.tick + 100).
	falconDueTicks = 100
	// falconHireLevel is the Hunter level to borrow a falcon
	// (Catching.Hunter.js hire: requireLevel 43).
	falconHireLevel = 43
	// falconHireFee is the 500-coin hire fee
	// (Catching.Hunter.js hire).
	falconHireFee = 500
)

// falconState is one falcon out with its prey
// (Catching.Hunter.js catchFalcon: { falcon, player, def, due }).
type falconState struct {
	falcon *game.NPC
	player *game.Player
	def    *FalconryRow
	due    int64
	// spawned is the Hunter tick the falcon was spawned on.
	// TS spawnNpc registers synchronously (World.getNpcs().add,
	// PluginManager.ts:1080), so the TS process guard
	// (Catching.Hunter.js:364) never sees an unregistered
	// falcon. The Go spawner queues instead (QueueAddNPC,
	// drained in world phase 6, after the task-manager phase
	// that runs the Hunter tick), so a fresh falcon is
	// unregistered for the rest of its spawn tick — without
	// the grace in processCatching the state was deleted the
	// tick it was created and Retrieve fell through (found
	// live 2026-12-01).
	spawned int64
}

// catchingItemGamevals are the rev-242 obj gamevals for TS
// item keys this slice resolves that the Hunter tables'
// itemGamevals (aliases.go) does not carry. Each was verified
// against the seed cache (GetObjId / GetItem(id).Name):
//
//	imp_in_a_box_1_ -> magic_imp_box_half (10028, "Imp-in-a-box(1)")
//	butterfly_net -> hunting_butterfly_net (10010, "Butterfly net")
//	magic_butterfly_net -> ii_magic_butterfly_net (11259, "Magic butterfly net")
//	falconers_glove -> falcon_gloves (10023, "Falconer's glove")
//	falconers_glove_2 -> falcon_on_gloves (10024, "Falconer's glove")
//	grubby_key -> hosdun_grubby_key (23499, "Grubby key")
//	impling_jar -> ii_impling_jar (11260, "Impling jar")
//	unholy_symbol_3 -> ics_little_unholy_symbol (4683, "Unholy symbol")
var catchingItemGamevals = map[string]string{
	"imp_in_a_box_1_":     "magic_imp_box_half",
	"butterfly_net":       "hunting_butterfly_net",
	"magic_butterfly_net": "ii_magic_butterfly_net",
	"falconers_glove":     "falcon_gloves",
	"falconers_glove_2":   "falcon_on_gloves",
	"grubby_key":          "hosdun_grubby_key",
	"impling_jar":         "ii_impling_jar",
	"unholy_symbol_3":     "ics_little_unholy_symbol",
}

// catchingItemIDs are the TS Identifiers keys with no rev-242
// obj gameval at all (GetObjId finds nothing for them), so they
// are resolved by the TS ItemIdentifiers.ts numbers, each
// confirmed against the cache by name (GetItem(id).Name).
// The clue-scroll precedent is woodcutting clueScrollIDs
// (cluenests.go:103).
var catchingItemIDs = map[string]int{
	// ItemIdentifiers.ts:3770 — "Stick".
	"stick": 4179,
	// ItemIdentifiers.ts:2438 — "Lamp".
	"lamp": 2528,
	// ItemIdentifiers.ts:21372 — "Clue scroll (beginner)".
	"clue_scroll_beginner_": 23182,
	// ItemIdentifiers.ts:2579 — "Clue scroll (easy)".
	"clue_scroll_easy_": 2677,
	// ItemIdentifiers.ts:2679 — "Clue scroll (medium)".
	"clue_scroll_medium_": 2801,
	// ItemIdentifiers.ts:2624 — "Clue scroll (hard)".
	"clue_scroll_hard_": 2722,
	// ItemIdentifiers.ts:10538 — "Clue scroll (elite)".
	"clue_scroll_elite_": 12073,
	// ItemIdentifiers.ts:18263 — "Clue scroll (master)".
	"clue_scroll_master_": 19835,
	// ItemIdentifiers.ts:22444 — "Scroll box (beginner)".
	"scroll_box_beginner_": 24361,
	// ItemIdentifiers.ts:22445 — "Scroll box (easy)".
	"scroll_box_easy_": 24362,
	// ItemIdentifiers.ts:22446 — "Scroll box (medium)".
	"scroll_box_medium_": 24363,
	// ItemIdentifiers.ts:22447 — "Scroll box (hard)".
	"scroll_box_hard_": 24364,
	// ItemIdentifiers.ts:22448 — "Scroll box (elite)".
	"scroll_box_elite_": 24365,
	// ItemIdentifiers.ts:22449 — "Scroll box (master)".
	"scroll_box_master_": 24366,
}

// resolveItemID resolves a TS *Identifiers.ts item key to its
// rev-242 id through the tables' definitions, with the same
// direct-then-alias lookup LoadFromCache uses (tables.go obj):
// the Hunter tables never resolve the coins / nets / jars /
// glove / noose / ring / magic-box ids, so the catching slice
// resolves them here instead of editing tables.go. -1 when
// unresolved (fail closed).
func (s *shared) resolveItemID(key string) int {
	if !s.tablesOK() || s.tables.defs == nil {
		return -1
	}
	lower := strings.ToLower(key)
	if id, ok, _ := s.tables.defs.GetObjId(lower); ok && id > 0 {
		return id
	}
	if gv, ok := itemGamevals[lower]; ok {
		if id, ok, _ := s.tables.defs.GetObjId(gv); ok && id > 0 {
			return id
		}
	}
	if gv, ok := catchingItemGamevals[lower]; ok {
		if id, ok, _ := s.tables.defs.GetObjId(gv); ok && id > 0 {
			return id
		}
	}
	if id, ok := catchingItemIDs[lower]; ok {
		return id
	}
	return -1
}

// resolveNPCID resolves a TS NpcIdentifiers.ts key to its
// rev-242 id, direct then alias (the tables.go npc lookup).
// -1 when unresolved.
func (s *shared) resolveNPCID(key string) int {
	if !s.tablesOK() || s.tables.defs == nil {
		return -1
	}
	lower := strings.ToLower(key)
	if id, ok, _ := s.tables.defs.GetNpcId(lower); ok && id > 0 {
		return id
	}
	if gv, ok := npcGamevals[lower]; ok {
		if id, ok, _ := s.tables.defs.GetNpcId(gv); ok && id > 0 {
			return id
		}
	}
	return -1
}

// hunterItemID and hunterNPCID are Worker B's spellings of
// the same resolvers (broavs/traps call them); resolveLocID is
// Worker D's spelling of traps.go's hunterLocID. All three
// delegate so the package has one implementation each.
func (s *shared) hunterItemID(key string) int { return s.resolveItemID(key) }
func (s *shared) hunterNPCID(key string) int  { return s.resolveNPCID(key) }
func (s *shared) resolveLocID(key string) int { return s.hunterLocID(key) }

// npcName answers a cache NPC's display name, or "".
func (s *shared) npcName(id int) string {
	if !s.tablesOK() || s.tables.defs == nil {
		return ""
	}
	if def := s.tables.defs.GetNpc(id); def != nil {
		return def.Name
	}
	return ""
}

// hunterSendVarbit sends a varbit when the session supports it
// (the farming sendVarbit precedent). It lives here because
// the tracking slice needs it; Worker B's traps.go also calls
// it, so it must be declared exactly once in the package.
func hunterSendVarbit(p *game.Player, id, value int) {
	if p == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(interface{ SendVarbit(id, value int) }); ok {
		w.SendVarbit(id, value)
	}
}

// catchRoll is the catch roll for a def that is not a
// CreatureRow (falconry / butterfly / impling rows): the level
// gate, then the Wiki probability plus the caller's bonus plus
// the outfit bonus, answerable through "hunter:catch-chance".
// Context.chance takes a *CreatureRow only, so this restates
// it (context.go chance, :203-209) for the other row shapes
// rather than editing context.go.
func (s *shared) catchRoll(p *game.Player, low, high int, bonus float64, required, npcID int) bool {
	if p == nil {
		return false
	}
	l := level(p, game.SkillHunter)
	if l < required {
		return false
	}
	req := &catchChanceRequest{
		Player: p, NPCID: npcID,
		Chance: math.Min(1, probability(low, high, l)+bonus+s.outfitCatchBonus(p)),
	}
	s.emitEvent("hunter:catch-chance", req)
	return mathRandFloat64() < req.Chance
}

// catchingMaps lazily initialises the catching maps (newShared
// allocates the empty struct; registerCatching does the same).
func (s *shared) catchingMaps() {
	if s.catchingState == nil {
		s.catchingState = &catchingState{}
	}
	if s.catchingState.falcons == nil {
		s.catchingState.falcons = map[*game.Player]*falconState{}
	}
	if s.catchingState.caught == nil {
		s.catchingState.caught = map[*game.NPC]*falconState{}
	}
	if s.catchingState.gloved == nil {
		s.catchingState.gloved = map[*game.Player]bool{}
	}
	if s.catchingState.pendingLoot == nil {
		s.catchingState.pendingLoot = map[*game.Player]map[int][]itemAmount{}
	}
}

// registerCatching wires the Catching hooks
// (Hunter.plugin.js:27-127 — the entry's Catching rows).
func (s *shared) registerCatching(api *plugins.Api) {
	s.catchingMaps()
	api.OnNpcInteraction("Matthias", map[string]plugins.NpcInteractionHandler{
		"Quick-falcon": s.catchingHire,
		"Falconry":     s.catchingHire,
	})
	for _, name := range []string{"Butterfly net", "Magic butterfly net"} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Check totals": s.implingCheckTotals,
			"Check Totals": s.implingCheckTotals,
		}, nil)
	}
	for _, name := range []string{"Ruby harvest", "Sapphire glacialis", "Snowy knight", "Black warlock", "Sunlight moth", "Moonlight moth"} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Release": s.catchingRelease,
		}, nil)
	}
	for _, name := range []string{"Baby impling jar", "Young impling jar", "Gourmet impling jar", "Earth impling jar", "Essence impling jar", "Eclectic impling jar", "Nature impling jar", "Magpie impling jar", "Ninja impling jar", "Dragon impling jar", "Crystal impling jar", "Lucky impling jar"} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Loot": s.catchingLoot,
		}, nil)
	}
	for _, name := range []string{"Ferret", "Swamp lizard", "Orange salamander", "Red salamander", "Black salamander", "Tecu salamander", "Immature tecu salamander"} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Release": s.catchingReleaseItem,
		}, nil)
	}
	api.OnItemOnPlayer(s.catchingBoost, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	api.OnCanEquip(s.catchingEquipment)
	api.OnCanUnequip(s.catchingUnequip)
}

// processCatching advances the catching states on the Hunter tick
// (Catching.Hunter.js process).
func (s *shared) processCatching() {
	s.catchingMaps()
	for _, state := range s.catchingState.falcons {
		// Registration grace: the falcon registers at the
		// queue_add_npcs drain later in its spawn cycle, so
		// an unregistered falcon within 2 ticks of spawning
		// is pending, not gone (see falconState.spawned).
		if s.tick < state.due && (state.falcon.IsRegistered() || s.tick <= state.spawned+2) {
			continue
		}
		if s.tick >= state.due {
			state.player.SendMessage(lostPreyMessage)
		}
		s.removeFalcon(state)
	}
	for p := range s.catchingState.gloved {
		loc := p.Location()
		if !s.hasFalcon(p) {
			delete(s.catchingState.gloved, p)
		} else if loc.Z != 0 || loc.X < 2360 || loc.X > 2399 || loc.Y < 3570 || loc.Y > 3620 {
			s.cleanupCatching(p)
		}
	}
}

// cleanupCatching clears a player's catching state
// (Catching.Hunter.js cleanup).
func (s *shared) cleanupCatching(p *game.Player) {
	if p == nil {
		return
	}
	s.catchingMaps()
	if state := s.catchingState.falcons[p]; state != nil {
		s.removeFalcon(state)
	}
	if s.hasFalcon(p) {
		s.setGloves(p, -1)
	}
	delete(s.catchingState.pendingLoot, p)
}

// catchingLogin is Catching.Hunter.js login: a glove kept
// through a crash still needs taking back off the grounds.
func (s *shared) catchingLogin(p *game.Player) {
	if p == nil {
		return
	}
	if s.hasFalcon(p) {
		s.catchingMaps()
		s.catchingState.gloved[p] = true
	}
}

// setGloves is Catching.Hunter.js gloves: equip the glove id
// (or take it off for -1), tracking the gloved set, and refresh
// the equipment + appearance.
func (s *shared) setGloves(p *game.Player, id int) {
	if p == nil {
		return
	}
	s.catchingMaps()
	if id > 0 {
		s.catchingState.gloved[p] = true
	} else {
		delete(s.catchingState.gloved, p)
	}
	amount := 0
	if id > 0 {
		amount = 1
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(id, amount))
	p.Equipment().RefreshItems()
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

// hasFalcon is Catching.Hunter.js hasFalcon.
func (s *shared) hasFalcon(p *game.Player) bool {
	if p == nil {
		return false
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot).ID()
	return weapon > 0 && (weapon == s.resolveItemID("FALCONERS_GLOVE") || weapon == s.resolveItemID("FALCONERS_GLOVE_2"))
}

// catchingHire is Catching.Hunter.js hire.
func (s *shared) catchingHire(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if s.hasFalcon(p) {
		s.cleanupCatching(p)
		p.SendMessage("You return the falcon to Matthias.")
		return true
	}
	if !requireLevel(p, falconHireLevel, game.SkillHunter) {
		return true
	}
	if p.Equipment().ItemAt(game.WeaponSlot).ID() > 0 ||
		p.Equipment().ItemAt(game.ShieldSlot).ID() > 0 ||
		p.Equipment().ItemAt(game.HandsSlot).ID() > 0 {
		p.SendMessage("Remove your weapon, shield and gloves before borrowing a falcon.")
		return true
	}
	// Wiki (Falconry): an investor borrows falcons without the
	// 500-coin fee.
	if !s.matthiasInvested(p) && !s.exchange(p, []itemAmount{{ID: s.resolveItemID("COINS"), Amount: falconHireFee}}, nil, true) {
		p.SendMessage("It costs 500 coins to borrow a falcon.")
		return true
	}
	s.setGloves(p, s.resolveItemID("FALCONERS_GLOVE_2"))
	s.players[p] = true
	p.SendMessage("Matthias lends you a falcon. Catch a kebbit, then retrieve the falcon and its prey.")
	return true
}

// catchFalcon is Catching.Hunter.js catchFalcon.
func (s *shared) catchFalcon(p *game.Player, npc *game.NPC, def *FalconryRow) {
	if p == nil || npc == nil || def == nil {
		return
	}
	if !s.hasFalcon(p) {
		p.SendMessage("Borrow a falcon from Matthias first.")
		return
	}
	s.catchingMaps()
	if _, out := s.catchingState.falcons[p]; out || p.Equipment().ItemAt(game.WeaponSlot).ID() != s.resolveItemID("FALCONERS_GLOVE_2") {
		p.SendMessage("Retrieve your falcon before sending it out again.")
		return
	}
	if !requireLevel(p, def.Level, game.SkillHunter) || !s.nearbyNPC(p, npc, 8) || !s.available(npc) {
		return
	}
	s.reserve(npc)
	cancel := func() {
		s.releaseReservation(npc)
		if s.hasFalcon(p) {
			s.setGloves(p, s.resolveItemID("FALCONERS_GLOVE_2"))
		}
	}
	if !s.begin(p, 2, animFalcon, func() {
		s.releaseReservation(npc)
		if !s.hasFalcon(p) || !s.available(npc) || !s.nearbyNPC(p, npc, 8) || !requireLevel(p, def.Level, game.SkillHunter) {
			cancel()
			return
		}
		if !s.catchRoll(p, def.Low, def.High, 0, def.Level, def.NPC) {
			cancel()
			p.SendMessage("The kebbit evades your falcon.")
			return
		}
		falcon := (*game.NPC)(nil)
		if s.api != nil {
			falcon = s.api.SpawnNpc(def.Falcon, npc.Location(), p)
		}
		if falcon == nil {
			cancel()
			return
		}
		falcon.MovementQueue().SetBlockMovement(true)
		if combat := falcon.GetCombat(); combat != nil {
			combat.SetUntargetable(true)
		}
		state := &falconState{falcon: falcon, player: p, def: def, due: s.tick + falconDueTicks, spawned: s.tick}
		s.catchingState.falcons[p] = state
		s.catchingState.caught[falcon] = state
		s.hide(npc, 10, 0)
		p.SendMessage("Your falcon catches the kebbit. Retrieve it to collect the catch.")
	}, cancel) {
		cancel()
	} else {
		s.setGloves(p, s.resolveItemID("FALCONERS_GLOVE"))
	}
}

// falconPrey is Catching.Hunter.js prey: bones and fur always,
// plus a raw dashing kebbit from the dashing kebbit.
func (s *shared) falconPrey(def *FalconryRow) []itemAmount {
	out := []itemAmount{
		{ID: s.resolveItemID("BONES"), Amount: 1},
		{ID: def.Fur, Amount: 1},
	}
	if def.Meat > 0 {
		out = append(out, itemAmount{ID: def.Meat, Amount: 1})
	}
	return out
}

// falconCollect is Catching.Hunter.js collect: the prey goes
// through "npc-drops:generated" first (a bonecrusher takes the
// bones, as for a kill); unhandled, each drop goes through
// catchExchange.
func (s *shared) falconCollect(p *game.Player, npc *game.NPC, def *FalconryRow) {
	drops := make([]npcdrops.Drop, 0, 3)
	for _, prey := range s.falconPrey(def) {
		drops = append(drops, npcdrops.Drop{ItemID: prey.ID, Amount: prey.Amount})
	}
	generated := &npcdrops.GeneratedEvent{Killer: p, NPC: npc, NpcID: def.NPC, Drops: drops}
	s.emitEvent("npc-drops:generated", generated)
	if generated.Handled {
		return
	}
	for _, drop := range generated.Drops {
		s.catchExchange(p, nil, []itemAmount{{ID: drop.ItemID, Amount: drop.Amount}}, true)
	}
}

// catchingRetrieve is Catching.Hunter.js retrieve, wired by
// Hunter.plugin.js as the "Retrieve" action of
// onAnyNpcInteraction.
func (s *shared) catchingRetrieve(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	s.catchingMaps()
	state, ok := s.catchingState.caught[event.NPC]
	if !ok {
		return false
	}
	p := event.Player
	if state.player != p {
		p.SendMessage("This isn't your falcon.")
		return true
	}
	if !s.nearbyNPC(p, event.NPC) {
		return true
	}
	npc := event.NPC
	s.begin(p, 1, animPickup, func() {
		if s.catchingState.caught[npc] != state {
			return
		}
		s.falconCollect(p, npc, state.def)
		s.xp(p, state.def.XP, "falconry", state.def.NPC, nil)
		s.removeFalcon(state)
	}, nil)
	return true
}

// removeFalcon is Catching.Hunter.js removeFalcon.
func (s *shared) removeFalcon(state *falconState) {
	if state == nil {
		return
	}
	s.catchingMaps()
	delete(s.catchingState.caught, state.falcon)
	delete(s.catchingState.falcons, state.player)
	if s.removeNPC != nil {
		s.removeNPC(state.falcon)
	}
	if area := state.falcon.PrivateArea(); area != nil {
		area.Detach(state.falcon)
	}
	if s.hasFalcon(state.player) {
		s.setGloves(state.player, s.resolveItemID("FALCONERS_GLOVE_2"))
	}
}

// catchingCatchNpc is Catching.Hunter.js catchNpc, the Catching
// step of the runtime catch dispatch: falconry first, then
// impling, then butterfly/moth.
func (s *shared) catchingCatchNpc(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil || !s.tablesOK() {
		return false
	}
	if falcon := s.tables.FalconryByNPC[event.NpcID]; falcon != nil {
		s.catchFalcon(event.Player, event.NPC, falcon)
		return true
	}
	if impling := s.implingByNPC(event.NpcID); impling != nil {
		s.catchImpling(event.Player, event.NPC, event.NpcID, impling)
		return true
	}
	butterfly := s.tables.ButterflyByNPC[event.NpcID]
	if butterfly == nil {
		return false
	}
	s.catchButterfly(event.Player, event.NPC, event.NpcID, butterfly)
	return true
}

// implingByNPC answers the impling row whose NPC variants
// include npcID, or nil (the tables carry no ImplingByNPC
// index — the variants live on the row).
func (s *shared) implingByNPC(npcID int) *ImplingRow {
	for _, row := range s.tables.Implings {
		for _, id := range row.NPCs {
			if id == npcID {
				return row
			}
		}
	}
	return nil
}

// butterflyByJar answers the butterfly/moth row whose jar is
// itemID, or nil (the tables carry no ButterflyByJar index).
func (s *shared) butterflyByJar(itemID int) *ButterflyRow {
	for _, row := range s.tables.Butterflies {
		if row.Jar == itemID {
			return row
		}
	}
	return nil
}

// creatureName is Catching.Hunter.js creatureName: "snowy
// knight butterfly", "moonlight moth" — the creature as catch
// lines name it.
func (s *shared) creatureName(def *ButterflyRow) string {
	name := strings.ToLower(s.npcName(def.NPC))
	if strings.HasSuffix(name, " moth") {
		return name
	}
	return name + " butterfly"
}

// catchButterfly is the butterfly/moth branch of
// Catching.Hunter.js catchNpc.
func (s *shared) catchButterfly(p *game.Player, npc *game.NPC, npcID int, def *ButterflyRow) {
	if !s.available(npc) || !s.nearbyNPC(p, npc) {
		return
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot).ID()
	net := weapon == s.resolveItemID("BUTTERFLY_NET") || weapon == s.resolveItemID("MAGIC_BUTTERFLY_NET")
	name := s.creatureName(def)
	required := def.Level
	if !net {
		required = def.Hands
	}
	if level(p, game.SkillHunter) < required {
		kind := "butterfly"
		if strings.HasSuffix(name, " moth") {
			kind = "moth"
		}
		barehanded := ""
		if !net {
			barehanded = " barehanded"
		}
		p.SendMessage(fmt.Sprintf("You need a Hunter level of at least %d to catch this %s%s.", required, kind, barehanded))
		return
	}
	if !net {
		s.catchBarehanded(p, npc, npcID, def, name)
		return
	}
	jar := s.resolveItemID("BUTTERFLY_JAR")
	jarred := p.Inventory().Contains(jar)
	var inputs, outputs []itemAmount
	if jarred {
		inputs = []itemAmount{{ID: jar, Amount: 1}}
		outputs = []itemAmount{{ID: def.Jar, Amount: 1}}
	}
	if !s.exchange(p, inputs, outputs, false) {
		p.Inventory().Full()
		return
	}
	animation := animButterfly
	if weapon == s.resolveItemID("MAGIC_BUTTERFLY_NET") {
		animation = animNet
	}
	s.begin(p, 2, animation, func() {
		if !s.available(npc) || !s.nearbyNPC(p, npc) || !requireLevel(p, required, game.SkillHunter) ||
			p.Equipment().ItemAt(game.WeaponSlot).ID() != weapon {
			return
		}
		improved := weapon == s.resolveItemID("MAGIC_BUTTERFLY_NET")
		low, high := def.Low, def.High
		if improved && def.HandsLow != 0 {
			low, high = def.HandsLow, def.HandsHigh
		}
		catchBonus := 0.0
		if improved && (def.HandsLow == 0 || def.Boost == "restore") {
			catchBonus = 20.0 / 256
		}
		if !s.catchRoll(p, low, high, catchBonus, required, npcID) {
			p.SendMessage("The creature slips away.")
			return
		}
		if !s.exchange(p, inputs, outputs, true) {
			return
		}
		s.xp(p, def.XP, "butterfly", npcID, nil)
		if !jarred {
			s.freed(p, def)
		}
		if jarred {
			p.SendMessage("You catch the creature in a jar.")
		} else {
			p.SendMessage("You catch the creature in your net and release it.")
		}
	}, nil)
}

// catchBarehanded is Catching.Hunter.js catchBarehanded: the
// grab, the creature's out-of-hands graphic and sound, and the
// spam line on the tick the player reaches it; it is gone a
// tick later.
func (s *shared) catchBarehanded(p *game.Player, npc *game.NPC, npcID int, def *ButterflyRow, name string) {
	if !active(p) || playerBusy(p) {
		return
	}
	s.cancel(p)
	p.Skills().StopSkillable()
	p.PerformAnimation(animImplingHands, 0)
	low, high := def.Low, def.High
	if def.HandsLow != 0 {
		low, high = def.HandsLow, def.HandsHigh
	}
	catchBonus := 0.0
	if def.HandsLow == 0 {
		catchBonus = 20.0 / 256
	}
	if !s.catchRoll(p, low, high, catchBonus, def.Hands, npcID) {
		p.SendMessage("The creature slips away.")
		return
	}
	if def.Release > 0 {
		p.PerformGraphic(def.Release, releaseHeight, releaseDelay)
	}
	game.SendSoundEffect(p, releaseSound, 1, releaseDelay, 1)
	p.SendTypedMessage(protocol.ChatTypeSpam, fmt.Sprintf("You catch and release the %s.", name), "")
	s.xp(p, def.HandsXP, "butterfly", npcID, nil)
	s.freed(p, def)
	s.hide(npc, releasedTicks+10, releasedTicks)
}

// freed is Catching.Hunter.js freed: a butterfly let go
// straight from the hands or net gives its boost (sunlight
// moths also restore run energy).
func (s *shared) freed(p *game.Player, def *ButterflyRow) {
	s.butterflyBonus(p, def)
	if def.Boost == "restore" {
		p.SetRunEnergy(math.Min(100, p.GetRunEnergy()+5))
	}
}

// butterflyBonus is Catching.Hunter.js bonus.
func (s *shared) butterflyBonus(p *game.Player, def *ButterflyRow) {
	if p == nil || def == nil {
		return
	}
	skills := p.Skills()
	if skills == nil {
		return
	}
	if def.Boost == "restore" {
		for skill := 0; skill < game.SkillCount; skill++ {
			if skill == game.SkillHitpoints || skill == game.SkillPrayer {
				continue
			}
			max := skills.MaxLevel(skill)
			current := skills.CurrentLevel(skill)
			if current < max {
				skills.SetCurrentLevels(skill, minInt(max, current+6+int(math.Floor(float64(max-current)*0.2))))
			}
		}
		hp := game.SkillHitpoints
		skills.SetCurrentLevels(hp, minInt(skills.MaxLevel(hp), skills.CurrentLevel(hp)+8))
		return
	}
	skill := def.BoostSkill
	if skill < 0 {
		return
	}
	max := skills.MaxLevel(skill)
	current := skills.CurrentLevel(skill)
	switch skill {
	case game.SkillPrayer:
		skills.SetCurrentLevels(skill, minInt(max, current+22))
	case game.SkillHitpoints:
		skills.SetCurrentLevels(skill, minInt(max, current+8))
	default:
		// ConsumableEffects.js boostSkill(player, skill, 4,
		// 0.15): +floor(max * 0.15) + 4, capped at max + boost.
		boost := int(math.Floor(float64(max)*0.15)) + 4
		if current < max+boost {
			skills.IncreaseCurrentLevel(skill, boost, max+boost)
		}
	}
}

// inPuroPuro is Catching.Hunter.js inPuroPuro.
func inPuroPuro(p *game.Player) bool {
	if p == nil {
		return false
	}
	loc := p.Location()
	return loc.X >= 2560 && loc.X <= 2623 && loc.Y >= 4288 && loc.Y <= 4351
}

// catchImpling is Catching.Hunter.js catchImpling.
func (s *shared) catchImpling(p *game.Player, npc *game.NPC, npcID int, def *ImplingRow) {
	if !s.available(npc) || !s.nearbyNPC(p, npc) || !active(p) || playerBusy(p) {
		return
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot).ID()
	net := weapon == s.resolveItemID("BUTTERFLY_NET") || weapon == s.resolveItemID("MAGIC_BUTTERFLY_NET")
	jarred := p.Inventory().Contains(s.resolveItemID("IMPLING_JAR"))
	puro := inPuroPuro(p)
	if !jarred && (net || puro) {
		p.SendMessage(noJarMessage)
		return
	}
	required := def.Level
	if !net {
		required = def.Hands
	}
	if level(p, game.SkillHunter) < required {
		barehanded := ""
		if !net {
			barehanded = " barehanded"
		}
		p.SendMessage(fmt.Sprintf("You need a Hunter level of at least %d to catch this impling%s.", required, barehanded))
		return
	}
	var inputs []itemAmount
	if jarred {
		inputs = []itemAmount{{ID: s.resolveItemID("IMPLING_JAR"), Amount: 1}}
	}
	var outputs []itemAmount
	if jarred {
		outputs = []itemAmount{{ID: def.Jar, Amount: 1}}
	} else {
		// Unjarred implings are looted immediately, rather than
		// silently discarding the catch.
		outputs = s.implingRewards(p, def)
		if outputs == nil {
			return
		}
	}
	if !s.exchange(p, inputs, outputs, false) {
		if jarred {
			p.Inventory().Full()
		} else {
			p.SendMessage(noSpaceMessage)
		}
		return
	}
	s.cancel(p)
	p.Skills().StopSkillable()
	animation := animImplingHands
	if net {
		animation = animOldNet
		if weapon == s.resolveItemID("MAGIC_BUTTERFLY_NET") {
			animation = animNet
		}
	}
	p.PerformAnimation(animation, 0)
	improved := !net || weapon == s.resolveItemID("MAGIC_BUTTERFLY_NET")
	catchBonus := 0.0
	if improved {
		catchBonus = 20.0 / 256
	}
	if !s.catchRoll(p, def.Low, def.High, catchBonus, required, npcID) {
		p.SendMessage("The creature slips away.")
		return
	}
	if !s.exchange(p, inputs, outputs, true) {
		return
	}
	game.SendSoundEffect(p, implingCatchSound, 1, 0, 1)
	if jarred {
		p.SendTypedMessage(protocol.ChatTypeSpam, jarMessage, "")
	} else {
		p.SendTypedMessage(protocol.ChatTypeSpam, lootMessage, "")
	}
	if puro {
		s.xp(p, def.PuroXP, "impling", npcID, nil)
	} else {
		s.xp(p, def.XP, "impling", npcID, nil)
	}
	npc.PerformAnimation(animImplingCaught, 0)
	// Roaming spawns (Puro-Puro's and the overworld's) manage
	// their own removal and respawn.
	event := &ImplingCaughtEvent{Player: p, NPC: npc, NpcID: npcID, Puro: puro}
	s.emitEvent("hunter:impling-caught", event)
	if !event.Handled {
		respawn := outsideRespawnTicks
		if puro {
			respawn = def.PuroRespawn
		}
		s.hide(npc, caughtTicks+respawn, caughtTicks)
	}
}

// implingClueChances is Catching.Hunter.js rewards' clue table:
// species key -> [tier, one-in] pairs.
var implingClueChances = map[string][]struct {
	tier string
	one  int
}{
	"BABY":     {{"BEGINNER", 50}, {"EASY", 100}},
	"YOUNG":    {{"BEGINNER", 25}, {"EASY", 50}},
	"GOURMET":  {{"EASY", 25}},
	"EARTH":    {{"MEDIUM", 100}},
	"ESSENCE":  {{"MEDIUM", 50}},
	"ECLECTIC": {{"MEDIUM", 25}},
	"NATURE":   {{"HARD", 100}},
	"MAGPIE":   {{"HARD", 50}},
	"NINJA":    {{"HARD", 25}},
	"DRAGON":   {{"ELITE", 50}},
	"CRYSTAL":  {{"ELITE", 50}},
}

// implingRewards is Catching.Hunter.js rewards: the loot roll
// for an unjarred catch (or a jar's Loot click).
func (s *shared) implingRewards(p *game.Player, def *ImplingRow) []itemAmount {
	if p == nil || def == nil || !s.tablesOK() {
		return nil
	}
	var result []itemAmount
	if def.Key == "LUCKY" {
		req := &LuckyLootRequest{Player: p}
		s.emitEvent("hunter:lucky-loot", req)
		if req.Rewards != nil {
			result = req.Rewards
		} else {
			result = s.luckyLootRoll()
		}
		if len(result) == 0 {
			return nil
		}
	} else {
		rows := s.tables.ImplingLoot[def.Key]
		dragonTips := s.resolveItemID("DRAGON_JAVELIN_TIPS")
		var total float64
		for _, row := range rows {
			if row.ItemID == dragonTips && dragonTips > 0 && !s.questComplete(p, "monkey_madness_ii") {
				continue
			}
			total += row.Weight
		}
		if total <= 0 {
			return nil
		}
		draw := roll(1, int(total))
		var picked *LootRow
		for i := range rows {
			row := &rows[i]
			if row.ItemID == dragonTips && dragonTips > 0 && !s.questComplete(p, "monkey_madness_ii") {
				continue
			}
			draw -= int(row.Weight)
			if draw <= 0 {
				picked = row
				break
			}
		}
		if picked == nil {
			return nil
		}
		if picked.ItemID < 0 {
			result = []itemAmount{}
		} else {
			id := picked.ItemID
			if picked.Noted {
				if obj := s.tables.defs.GetItem(id); obj != nil && obj.Note > 0 {
					id = obj.Note
				}
			}
			result = []itemAmount{{ID: id, Amount: roll(picked.Min, picked.Max)}}
		}
		if def.Key == "GOURMET" && roll(1, 500) == 1 {
			result = append(result, itemAmount{ID: s.resolveItemID("GRUBBY_KEY"), Amount: 1})
		}
		if def.Key == "CRYSTAL" && roll(1, 128) == 1 {
			result = append(result, itemAmount{ID: s.resolveItemID("ELVEN_SIGNET"), Amount: 1})
		}
	}
	// Content may change the jar's loot before its clue rolls
	// ("hunter:impling-loot", a league relic's doubled notes).
	req := &ImplingLootRequest{Player: p, Impling: def.Key, Rewards: result}
	s.emitEvent("hunter:impling-loot", req)
	result = req.Rewards
	for _, clue := range implingClueChances[def.Key] {
		key := "CLUE_SCROLL_" + clue.tier + "_"
		if s.questComplete(p, "x_marks_the_spot") {
			key = "SCROLL_BOX_" + clue.tier + "_"
		}
		id := s.resolveItemID(key)
		// Content may make the jar's clue likelier
		// ("hunter:impling-clue-chance", a league relic):
		// 1 in `oneIn`.
		chanceReq := &ImplingClueChanceRequest{Player: p, Impling: def.Key, Tier: strings.ToLower(clue.tier), OneIn: clue.one}
		s.emitEvent("hunter:impling-clue-chance", chanceReq)
		oneIn := clue.one
		if chanceReq.OneIn > 0 {
			oneIn = chanceReq.OneIn
		}
		if roll(1, oneIn) != 1 {
			continue
		}
		if id <= 0 {
			continue
		}
		// A hit the player cannot take is lost; the tier's
		// clue scroll warning mentions it.
		if s.ownsClue(p, clue.tier) {
			s.emitEvent("treasure-trails:missed-clue", map[string]any{"player": p, "tier": strings.ToLower(clue.tier)})
		} else {
			result = append(result, itemAmount{ID: id, Amount: 1})
		}
	}
	return result
}

// catchingLoot is Catching.Hunter.js loot: the Loot action on
// an impling jar.
func (s *shared) catchingLoot(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	def := s.tables.ImplingByJar[event.ItemID]
	if def == nil {
		return false
	}
	p := event.Player
	if !p.Inventory().Contains(event.ItemID) {
		return true
	}
	s.catchingMaps()
	pending := s.catchingState.pendingLoot[p]
	if pending == nil {
		pending = map[int][]itemAmount{}
		s.catchingState.pendingLoot[p] = pending
	}
	if _, ok := pending[event.ItemID]; !ok {
		result := s.implingRewards(p, def)
		if result == nil {
			return true
		}
		// Content may keep the jar whole ("hunter:jar-kept",
		// a league relic); one in ten breaks otherwise.
		jarReq := &JarKeptRequest{Player: p, Kept: roll(1, 10) != 1}
		s.emitEvent("hunter:jar-kept", jarReq)
		if jarReq.Kept {
			result = append(result, itemAmount{ID: s.resolveItemID("IMPLING_JAR"), Amount: 1})
		}
		pending[event.ItemID] = result
	}
	if s.exchange(p, []itemAmount{{ID: event.ItemID, Amount: 1}}, pending[event.ItemID], true) {
		delete(pending, event.ItemID)
	} else {
		p.Inventory().Full()
	}
	return true
}

// catchingRelease is Catching.Hunter.js release: the Release
// action on a butterfly/moth jar.
func (s *shared) catchingRelease(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	def := s.butterflyByJar(event.ItemID)
	if def == nil {
		return false
	}
	if s.exchange(event.Player, []itemAmount{{ID: event.ItemID, Amount: 1}}, []itemAmount{{ID: s.resolveItemID("BUTTERFLY_JAR"), Amount: 1}}, true) {
		s.butterflyBonus(event.Player, def)
		event.Player.SendMessage("You release the butterfly.")
	}
	return true
}

// catchingReleaseItem is the Release action on a ferret /
// salamander / swamp lizard: Runtime.Hunter.js release, which
// fires the release spam line when the item leaves the
// inventory (Hunter.plugin.js wires these names to
// Runtime.release).
func (s *shared) catchingReleaseItem(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.release(event.Player, event.ItemID)
}

// catchingBoost is Catching.Hunter.js boost: use a butterfly
// jar on another player (onItemOnPlayer).
func (s *shared) catchingBoost(event *plugins.PluginItemOnPlayerEvent) {
	if event == nil || event.Player == nil || event.Target == nil || !s.tablesOK() {
		return
	}
	def := s.butterflyByJar(event.ItemID)
	if def == nil {
		return
	}
	event.Handled = true
	p, target := event.Player, event.Target
	if !s.nearbyPlayer(p, target, 2) || target.GetAttribute("accept-aid") == false ||
		target.Skills() == nil || target.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
		!s.exchange(p, []itemAmount{{ID: def.Jar, Amount: 1}}, []itemAmount{{ID: s.resolveItemID("BUTTERFLY_JAR"), Amount: 1}}, true) {
		return
	}
	s.butterflyBonus(target, def)
	if s.inMulti(target) {
		var others []*game.Player
		for _, other := range target.LocalPlayers() {
			if other == target || other == p || !s.nearbyPlayer(target, other, 2) ||
				other.GetAttribute("accept-aid") == false || other.Skills() == nil ||
				other.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
				continue
			}
			others = append(others, other)
		}
		for i := 0; i < 3 && len(others) > 0; i++ {
			picked := others[roll(0, len(others)-1)]
			others = removePlayer(others, picked)
			s.butterflyBonus(picked, def)
		}
	}
	target.SendMessage("A butterfly restores your vigour.")
}

// nearbyPlayer is Context.Hunter.js nearby for two players:
// the same private area and within range (default 2).
func (s *shared) nearbyPlayer(a, b *game.Player, rng int) bool {
	if a == nil || b == nil || a.PrivateArea() != b.PrivateArea() {
		return false
	}
	return distance(a.Location(), b.Location()) <= float64(rng)
}

// inMulti answers the AreaManager's InMulti for the player, or
// false without one (the lunar resolveAreaManager precedent).
func (s *shared) inMulti(p *game.Player) bool {
	if s.api == nil || p == nil {
		return false
	}
	if am, ok := s.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
		return am.InMulti(p)
	}
	return false
}

func removePlayer(players []*game.Player, target *game.Player) []*game.Player {
	out := players[:0]
	for _, p := range players {
		if p != target {
			out = append(out, p)
		}
	}
	return out
}

// catchingEquipment is Catching.Hunter.js equipment (:351-355):
// the onCanEquip gate — block weapon/shield/hands equip while
// holding a falcon ("Return your falcon to Matthias first.").
func (s *shared) catchingEquipment(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if s.hasFalcon(event.Player) && (event.Slot == game.WeaponSlot || event.Slot == game.ShieldSlot || event.Slot == game.HandsSlot) {
		event.Allow = plugins.BoolPtr(false)
		event.Player.SendMessage("Return your falcon to Matthias first.")
	}
}

// catchingUnequip is the same gate for onCanUnequip
// (Catching.Hunter.js equipment; Runtime.equipment is wired
// to both gates in Hunter.plugin.js).
func (s *shared) catchingUnequip(event *plugins.CanUnequipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if s.hasFalcon(event.Player) && (event.Slot == game.WeaponSlot || event.Slot == game.ShieldSlot || event.Slot == game.HandsSlot) {
		event.Allow = plugins.BoolPtr(false)
		event.Player.SendMessage("Return your falcon to Matthias first.")
	}
}
