package construction

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C2 — play rooms, dungeon, menagerie (PHASE60_PLAN.md
// §1.4 C2): the games-room hub plus the shared seams every C2
// unit builds on. Each unit file owns its own state and its
// registerXxx method; this file owns only what the units share.
//
// GAPS (Slice B / engine seams that do not exist yet — the
// units fail closed on them, never invent engine code):
//   - Furniture positions: Slice B's house instance maps the
//     save's rooms grid to world tiles (getFurnitureAt,
//     furnitureEntries, roomCorner). C2 identifies furniture
//     by its loc id through Tables.BuildableByKey (the
//     furniture.json objectIds are transcribed in Slice A),
//     and reads which room a piece sits in from the save grid
//     (furnitureCells), but it cannot place an NPC on a piece
//     except at an event's own location. Rebuild-time spawns
//     (dungeon guards, roaming pets) therefore wait for Slice
//     B's refresh hooks.
//   - house.enter/leave, hideFurniture/showFurniture,
//     redrawFurniture, addExtraObject: no Go form yet. A
//     spawned game NPC stands on its furniture instead of
//     replacing it, and a dungeon door opens logically
//     (recorded) without a visual swap.
//   - NPC removal: no RemoveNpc seam in internal/plugins.
//     SetConstructionNpcRemoveSeam installs the farming
//     precedent (cmd/server passes world.QueueRemoveNPC);
//     until it is installed, removeC2NPC is a no-op and ended
//     games leave their NPC standing (state is dropped, so
//     the NPC is inert).
//   - No spell-on-NPC hook exists in Go (OnSpellCast carries
//     no target), so elemental-balance casts cannot land yet;
//     castOnBalance is ported and waits for that hook.
//   - No before-death hook exists (plan §1.3), so a player
//     beaten in a combat ring cannot be rescued pre-death;
//     the ring defeat is a documented gap.
//   - No RegionManager / collision seam exists for content,
//     so clockwork toys walk blind and the treasure hunt has
//     no free-tile source; both fail closed as documented in
//     their files.

// ---------------------------------------------------------------------------
// C2 cache ids (the Ids.Construction.js rule: ids come from the
// rev-242 cache, never hardcoded; a name the cache lacks
// resolves to -1 and the feature using it fails closed).
// ---------------------------------------------------------------------------

// c2IDs is every cache id Slice C2 needs, resolved lazily from
// the Slice A tables' definitions.
type c2IDs struct {
	// Combat room.
	dummyNPC, undeadDummyNPC int
	dummyPickupSeq           int

	// Combat rings.
	redGloves, blueGloves, woodenSword, woodenShield, pugel int
	climbNone, climbRed, climbBlue                          int
	beamGetUp, beamFallOff, beamJumpOff                     int
	beamEndL, beamEndR, beamMiddle                          int
	ringRopes                                               map[string][]int
	ringInside                                              map[string][]int

	// Ranging games.
	rangingIface, rangingHUDUID int
	hoopThrow1, hoopThrow2      int
	dartThrow, bowThrow         int
	hoopProj, dartProj          int
	arrowProj                   int
	hoopHitLoc, dartHitLoc      int
	archeryHitLoc               int

	// Elemental balance: tier key -> forms.
	balanceForms map[string]balanceTierIDs

	// Attack stone: stone -> digits ("000".."333") -> NPC id,
	// plus the destroyed form per stone.
	stoneForms     map[string]map[string]int
	stoneDestroyed map[string]int

	// Menagerie.
	menagerieIface        int
	menagerieVarps        [3]int
	menagerieClosedVarbit int

	// Dungeon.
	monsterNPCs map[string]int
	doorOpen    map[string][2]int
	cageOpen    map[string]int
	lockpick    int

	// Treasure hunt.
	treasureStone, treasureFairy int
	treasureDanceSeq             int

	// Prizes.
	prizeKey int

	// Hangman.
	hangmanIface int
	hangmanForms [10]int

	// Jester.
	jesterNPC          int
	jesterElevateSeq   int
	jesterBoxOpensSpot int
	jesterOpenBoxLoc   int
	jesterEmotes       []int

	// Clockwork toys: kind -> id.
	toyUnwound, toyWound, toyNPC map[string]int
	toyFallSeq                   int
	clockworkRecentVarbit        int
}

// balanceTierIDs is one elemental-balance tier's NPC forms
// (ElementalBalance.Construction.js balanceForms): the white
// form plus six shades per colour.
type balanceTierIDs struct {
	white int
	red   [6]int
	blue  [6]int
	green [6]int
	cyan  [6]int
	start int
}

var (
	c2IDsCache    *c2IDs
	c2IDsOnce     sync.Once
	c2IDsOverride *c2IDs
)

// c2ids returns the resolved C2 ids, or nil when the tables
// are uninstalled (handlers degrade to a no-op). Tests inject
// ids through c2IDsOverride.
func c2ids() *c2IDs {
	if c2IDsOverride != nil {
		return c2IDsOverride
	}
	c2IDsOnce.Do(func() {
		c2IDsCache = resolveC2IDs()
	})
	return c2IDsCache
}

// c2Tables returns the installed tables, or nil.
func c2Tables() *Tables {
	if plugin == nil {
		return nil
	}
	return plugin.tables
}

// resolveC2IDs resolves every C2 id from the tables'
// definitions. A missing name leaves -1; nothing here fails
// the load — each handler fails closed on its own ids.
func resolveC2IDs() *c2IDs {
	t := c2Tables()
	if t == nil || t.defs == nil {
		return nil
	}
	defs := t.defs
	ids := &c2IDs{
		ringRopes:      map[string][]int{},
		ringInside:     map[string][]int{},
		balanceForms:   map[string]balanceTierIDs{},
		stoneForms:     map[string]map[string]int{},
		stoneDestroyed: map[string]int{},
		monsterNPCs:    map[string]int{},
		doorOpen:       map[string][2]int{},
		cageOpen:       map[string]int{},
		toyUnwound:     map[string]int{},
		toyWound:       map[string]int{},
		toyNPC:         map[string]int{},
	}
	npc := func(name string) int { return cacheID(defs.GetNpcId(name)) }
	loc := func(name string) int { return cacheID(defs.GetLocId(name)) }
	obj := func(name string) int { return cacheID(defs.GetObjId(name)) }
	seq := func(name string) int { return cacheID(defs.GetSeqId(name)) }
	spot := func(name string) int { return cacheID(defs.GetSpotanimId(name)) }
	iface := func(name string) int { return cacheID(defs.GetInterfaceId(name)) }
	comp := func(name string) int { return cacheID(defs.GetComponentId(name)) }
	vb := func(name string) int { return cacheID(defs.GetVarbitId(name)) }
	vp := func(name string) int { return cacheID(defs.GetVarpId(name)) }

	ids.dummyNPC = npc("poh_combat_dummy_npc")
	ids.undeadDummyNPC = npc("poh_combat_dummy_undeadslayer_npc")
	ids.dummyPickupSeq = seq("human_pickuptable")

	ids.redGloves = obj("poh_boxing_gloves_red")
	ids.blueGloves = obj("poh_boxing_gloves_blue")
	ids.woodenSword = obj("poh_wooden_sword")
	ids.woodenShield = obj("poh_wooden_shield")
	ids.pugel = obj("poh_pugel")
	ids.climbNone = seq("human_get_over_combatring_nogloves")
	ids.climbRed = seq("human_get_over_combatring_redgloves")
	ids.climbBlue = seq("human_get_over_combatring_bluegloves")
	ids.beamGetUp = seq("balance_beam_getup")
	ids.beamFallOff = seq("balance_beam_falloff")
	ids.beamJumpOff = seq("balance_beam_jumpoff")
	ids.beamEndL = loc("poh_balancebeam_endl")
	ids.beamEndR = loc("poh_balancebeam_endr")
	ids.beamMiddle = loc("poh_balancebeam_middle")
	ids.ringRopes["boxing"] = []int{loc("poh_boxing_ringwall_white"), loc("poh_boxing_ringwall_corner"), loc("poh_boxing_ringwall_red"), loc("poh_boxing_ringwall_blue")}
	ids.ringInside["boxing"] = []int{loc("poh_boxing_ring_mat_corner"), loc("poh_boxing_ring_mat_middle"), loc("poh_boxing_ring_mat_side")}
	ids.ringRopes["fencing"] = []int{loc("poh_fencing_ringwall")}
	ids.ringInside["fencing"] = []int{loc("poh_fencing_ring_mat_side"), loc("poh_fencing_ring_mat_corner"), loc("poh_fencing_ring_mat_middle")}
	ids.ringRopes["combat"] = []int{loc("poh_combat_ringwall")}
	ids.ringInside["combat"] = []int{loc("poh_combat_mat_corner"), loc("poh_combat_mat_side"), loc("poh_combat_mat_middle")}
	ids.ringRopes["ranging"] = []int{loc("poh_magic_circle_wall")}
	ids.ringInside["ranging"] = []int{loc("poh_magic_circle_mat")}

	ids.rangingIface = iface("poh_ranging")
	ids.rangingHUDUID = comp("toplevel_osrs_stretch:overlay_hud")
	ids.hoopThrow1 = seq("human_throw_hoop1")
	ids.hoopThrow2 = seq("human_throw_hoop2")
	ids.dartThrow = seq("snakeboss_blowpipe_attack")
	ids.bowThrow = seq("human_bow")
	ids.hoopProj = spot("poh_hoop_projectile")
	ids.dartProj = spot("poh_dart_projectile")
	ids.arrowProj = spot("poh_arrow_projectile")
	ids.hoopHitLoc = loc("poh_stick+hoop2")
	ids.dartHitLoc = loc("poh_dartboard2")
	ids.archeryHitLoc = loc("poh_archery_target2")

	for tier, start := range map[string]int{"LESSER_MAGICAL_BALANCE": 3, "MEDIUM_MAGICAL_BALANCE": 5, "GREATER_MAGICAL_BALANCE": 6} {
		num := map[string]int{"LESSER_MAGICAL_BALANCE": 1, "MEDIUM_MAGICAL_BALANCE": 2, "GREATER_MAGICAL_BALANCE": 3}[tier]
		forms := balanceTierIDs{white: npc("poh_elemental_balance_" + itoa(num)), start: start}
		for colour, dst := range map[string]*[6]int{"red": &forms.red, "blue": &forms.blue, "green": &forms.green, "cyan": &forms.cyan} {
			for i := 0; i < 6; i++ {
				dst[i] = npc("poh_elemental_balance_" + itoa(num) + "_" + colour + itoa(i+1))
			}
		}
		ids.balanceForms[tier] = forms
	}

	for _, stone := range []string{"clay", "limestone", "marble"} {
		forms := map[string]int{}
		for crack := 0; crack < 64; crack++ {
			digits := string(rune('0'+(crack>>4))) + string(rune('0'+((crack>>2)&3))) + string(rune('0'+(crack&3)))
			forms[digits] = npc("poh_tbt_" + stone + "_" + digits)
		}
		ids.stoneForms[stone] = forms
		ids.stoneDestroyed[stone] = npc("poh_tbt_" + stone + "_destroyed")
	}

	ids.menagerieIface = iface("poh_menagerie")
	ids.menagerieVarps = [3]int{vp("prayer20"), vp("menagerie_contents2"), vp("menagerie_contents3")}
	ids.menagerieClosedVarbit = vb("poh_menagerie_closed")

	for key, name := range map[string]string{
		"SKELETON_GUARD": "poh_skeleton", "GUARD_DOG": "poh_guarddog", "HOBGOBLIN": "poh_hobgoblin",
		"TROLL_GUARD": "poh_troll", "HUGE_SPIDER": "poh_giantspider", "HELLHOUND": "poh_hellhound",
		"BABY_RED_DRAGON": "poh_babyreddragon", "KALPHITE_SOLDIER": "poh_kalphite_soldier",
		"STEEL_DRAGON": "poh_steel_dragon", "DAGANNOTH": "poh_dagganoth", "TOK_XIL": "poh_tok_xil",
		"DEMON": "poh_demon", "ROCNAR": "poh_oub_monster1", "RUNE_DRAGON": "poh_rune_dragon",
	} {
		ids.monsterNPCs[key] = npc(name)
	}
	ids.doorOpen["oak"] = [2]int{loc("poh_dungeon_ldoor_oak_open"), loc("poh_dungeon_rdoor_oak_open")}
	ids.doorOpen["steel"] = [2]int{loc("poh_dungeon_ldoor_steel_open"), loc("poh_dungeon_rdoor_steel_open")}
	ids.doorOpen["marble"] = [2]int{loc("poh_dungeon_ldoor_marble_open"), loc("poh_dungeon_rdoor_marble_open")}
	ids.cageOpen["oak"] = loc("poh_cage_dungeon_oak_door_open")
	ids.cageOpen["oak+steel"] = loc("poh_cage_dungeon_oak+steel_door_open")
	ids.cageOpen["steel"] = loc("poh_cage_dungeon_steel_door_open")
	ids.cageOpen["steel+spikes"] = loc("poh_cage_dungeon_steel+spikes_door_open")
	ids.cageOpen["bones"] = loc("poh_cage_dungeon_bones_door_open")
	ids.lockpick = obj("lockpick")

	ids.treasureStone = obj("poh_treasure_hunt_stone")
	ids.treasureFairy = npc("poh_treasure_hunt_fairy")
	ids.treasureDanceSeq = seq("emote_dance")

	ids.prizeKey = obj("poh_prize_key")

	ids.hangmanIface = iface("poh_hangman")
	for i := 0; i < 10; i++ {
		ids.hangmanForms[i] = npc("poh_hangman_armour" + itoa(i+1))
	}

	ids.jesterNPC = npc("poh_mimic")
	ids.jesterElevateSeq = seq("poh_jester_elevate")
	ids.jesterBoxOpensSpot = spot("poh_jester_box_opens")
	ids.jesterOpenBoxLoc = loc("poh_mime_jester2")
	for _, emote := range []string{"yes", "no", "bow", "angry", "think", "wave", "shrug", "cheer", "beckon", "laugh", "jump_with_joy", "yawn", "dance", "dance_scottish", "dance_spin", "dance_headbang", "cry", "blow_kiss", "panic", "ya_boo_sucks", "clap", "fremmenik_salute"} {
		ids.jesterEmotes = append(ids.jesterEmotes, seq("emote_"+emote))
	}

	for _, toy := range []string{"soldier", "doll", "mouse"} {
		ids.toyUnwound[toy] = obj("poh_toy_" + toy + "_unwound")
		ids.toyWound[toy] = obj("poh_toy_" + toy + "_wound")
		ids.toyNPC[toy] = npc("poh_toy_" + toy)
	}
	ids.toyFallSeq = seq("poh_toy_soldier_fallover")
	ids.clockworkRecentVarbit = vb("poh_clockwork_recentdrop")
	return ids
}

// cacheID turns a cache name lookup into an id, or -1 when the
// name is absent or the lookup failed (the fail-closed rule).
func cacheID(id int, ok bool, err error) int {
	if err != nil || !ok || id <= 0 {
		return -1
	}
	return id
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// ---------------------------------------------------------------------------
// NPC removal seam (the farming SetNpcSpawnSeams precedent).
// ---------------------------------------------------------------------------

var c2RemoveNPCFunc func(*game.NPC)

// SetConstructionNpcRemoveSeam installs the runtime NPC
// removal seam on the Construction package (cmd/server passes
// a world.QueueRemoveNPC closure, as it does for farming).
// Until installed, removeC2NPC is a no-op and ended games
// leave their NPC standing.
func SetConstructionNpcRemoveSeam(remove func(*game.NPC)) {
	c2RemoveNPCFunc = remove
}

// removeC2NPC removes a spawned NPC through the installed
// seam, or does nothing when no seam is installed.
func removeC2NPC(n *game.NPC) {
	if n != nil && c2RemoveNPCFunc != nil {
		c2RemoveNPCFunc(n)
	}
}

// spawnC2NPC spawns an NPC through the Api seam, or returns
// nil when none is installed. The NPC stands on its furniture
// tile: house.enter has no Go form yet, so the spawn is a
// world spawn at the given location.
func spawnC2NPC(id int, at game.Location, owner *game.Player) *game.NPC {
	if plugin == nil || plugin.api == nil || id < 0 {
		return nil
	}
	npc := plugin.api.SpawnNpc(id, at, owner)
	if npc == nil {
		return nil
	}
	npc.MovementCoordinator().SetRadius(0)
	return npc
}

// ---------------------------------------------------------------------------
// Shared house helpers.
// ---------------------------------------------------------------------------

// buildableKeyForObjectID returns the buildable key whose
// transcribed objectIds contain id, or "" (Slice A tables).
func buildableKeyForObjectID(id int) string {
	t := c2Tables()
	if t == nil || id < 0 {
		return ""
	}
	for _, b := range t.Buildables {
		for _, oid := range b.ObjectIDs {
			if oid == id {
				return b.Key
			}
		}
	}
	return ""
}

// occupantsOf returns the players whose active house is h
// (the activeHouses registry is the only occupants list until
// Slice B lands its own).
func occupantsOf(h *House) []*game.Player {
	if h == nil {
		return nil
	}
	var out []*game.Player
	for p, house := range activeHouses {
		if house == h {
			out = append(out, p)
		}
	}
	return out
}

// tellHouse sends a message to every occupant of h.
func tellHouse(h *House, text string) {
	for _, p := range occupantsOf(h) {
		p.SendMessage(text)
	}
}

// furnitureCell is one built piece's place in the save grid:
// the room cell (floor, x, y) and the room key there.
type furnitureCell struct {
	floor, x, y int
	roomKey     string
}

// furnitureCells finds every cell of a house save holding a
// piece with buildable key (the save grid is the only
// furniture index until Slice B lands).
func furnitureCells(save map[string]any, key string) []furnitureCell {
	if save == nil || key == "" {
		return nil
	}
	var out []furnitureCell
	floors, _ := save["rooms"].([]any)
	for floor, grid := range floors {
		xs, _ := grid.([]any)
		for x, row := range xs {
			ys, _ := row.([]any)
			for y, cell := range ys {
				m, _ := cell.(map[string]any)
				if m == nil {
					continue
				}
				furniture, _ := m["furniture"].(map[string]any)
				if furniture == nil {
					continue
				}
				for _, v := range furniture {
					if s, ok := v.(string); ok && s == key {
						roomKey, _ := m["roomKey"].(string)
						out = append(out, furnitureCell{floor: floor, x: x, y: y, roomKey: roomKey})
						break
					}
				}
			}
		}
	}
	return out
}

// scheduleC2 submits a one-shot task after delay ticks, or
// does nothing without a TaskManager (the herblore
// taskManager precedent via shared.taskManager).
func scheduleC2(delay int, name string, action func(cycle int64) bool) {
	tm := plugin.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(delay, action)
	task.Name = name
	tm.Schedule(task)
}

// repeatC2 submits a repeating task every delay ticks until
// the action returns true.
func repeatC2(delay int, name string, action func(cycle int64) bool) *game.Task {
	tm := plugin.taskManager()
	if tm == nil {
		return nil
	}
	task := game.NewTask(delay, action)
	task.Name = name
	tm.Schedule(task)
	return task
}

// ---------------------------------------------------------------------------
// Session senders (the farming session-sender precedent: the
// SessionPort may not implement an extension, so every send
// degrades to a no-op).
// ---------------------------------------------------------------------------

type c2StringSender interface {
	SendString(text string, uid int)
	SendInterface(id int)
	SendChatboxInterface(groupID int, unclamp bool)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfaceFlagsRange(uid, from, to, setting int)
}

type c2SoundSender interface{ SendSound(id, loops, delay int) }
type c2VarbitSender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
}

func c2Session(p *game.Player) (c2StringSender, bool) {
	if p == nil || p.Session == nil {
		return nil, false
	}
	s, ok := p.Session.(c2StringSender)
	return s, ok
}

func sendC2String(p *game.Player, text string, uid int) {
	if s, ok := c2Session(p); ok {
		s.SendString(text, uid)
	}
}

func sendC2Interface(p *game.Player, id int) {
	if s, ok := c2Session(p); ok {
		s.SendInterface(id)
	}
}

func sendC2Chatbox(p *game.Player, id int) {
	if s, ok := c2Session(p); ok {
		s.SendChatboxInterface(id, false)
	}
}

func closeC2Interface(p *game.Player) {
	if s, ok := c2Session(p); ok {
		s.SendInterfaceRemoval()
	}
}

func sendC2Sound(p *game.Player, id int) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if s, ok := p.Session.(c2SoundSender); ok {
		s.SendSound(id, 1, 0)
	}
}

// sendC2SoundEffect is the area-sound approximation: the sound
// plays for one player (there is no Go area-sound seam for
// content; the engine's area sounds are packet-level).
func sendC2SoundEffect(p *game.Player, id int) {
	if p == nil || id < 0 {
		return
	}
	game.SendSound(p, game.NewSound(id, 1, 0, 0))
}

func sendC2Varbit(p *game.Player, id, value int) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if s, ok := p.Session.(c2VarbitSender); ok {
		s.SendVarbit(id, value)
	}
}

func sendC2Varp(p *game.Player, id, value int) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if s, ok := p.Session.(c2VarbitSender); ok {
		s.SendVarp(id, value)
	}
}

// dialogueOptionActionFunc adapts a function to
// game.DialogueOptionAction (the farming precedent: no func
// adapter exists in the game package).
type dialogueOptionActionFunc func(game.DialogueOption)

// ExecuteOption runs the function.
func (fn dialogueOptionActionFunc) ExecuteOption(option game.DialogueOption) {
	if fn != nil {
		fn(option)
	}
}

// sayC2 opens a statement dialogue (the Dungeon/Prizes say()
// helper: DialogueChainBuilder + StatementDialogue, no
// speaker — the Phase 54 speaker rule applies to NPC
// dialogue, not to player statements).
func sayC2(p *game.Player, text string) {
	if p == nil {
		return
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// ---------------------------------------------------------------------------
// Games-room hub (GamesRoom.Construction.js).
// ---------------------------------------------------------------------------

// resetGamesRoom packs every game away when the house enters
// building mode (GamesRoom.Construction.js resetGames:14-21 —
// only while buildingMode; callers check that first).
func resetGamesRoom(h *House) {
	if h == nil || !h.BuildingMode {
		return
	}
	resetRangingGames(h)
	resetHangman(h)
	resetBalance(h)
	resetStone(h)
	resetJester(h)
	resetHunt(h)
}

// leftGamesRoom runs the games-room leave hooks
// (GamesRoom.Construction.js leftGamesRoom:24-27).
func leftGamesRoom(p *game.Player, h *House) {
	if p == nil || h == nil {
		return
	}
	leftRangingGames(p, h)
	leftHunt(p)
	leftCombatRoom(p)
}

// castOnGame is the Instance.canCastOnNpc hook for games-room
// NPCs (GamesRoom.Construction.js castOnGame:30-32): only the
// elemental balance intercepts casts. There is no spell-on-NPC
// hook in Go (OnSpellCast carries no target), so this is
// currently uncalled — the balance's cast path is ported in
// elementalbalance.go and waits for that hook. It returns
// false when the cast must not proceed as a normal hit, true
// to let it through, and reports whether it handled the cast
// at all through the handled return.
func castOnGame(p *game.Player, npc *game.NPC, spellID int) (handled bool, allow bool) {
	return castOnBalance(p, npc, spellID)
}

// registerGamesRoom wires the games-room hub
// (GamesRoom.Construction.js attachGamesRoom:34-42). The hub
// itself owns no hooks: each game unit self-registers through
// its own registerXxx, and the coordinator wires those at
// merge — so this method takes the api and does nothing else.
func (s *shared) registerGamesRoom(api *plugins.Api) {}
