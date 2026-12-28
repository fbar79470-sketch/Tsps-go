// Package areas is the Go port of nine plugins/areas units
// (Phase 120, PHASE120_PLAN.md census of all 53): AgilityPyramid
// (107), AncientPyramidMummies (74), Burthorpe (136),
// DesertQuarry (229 + data/desert-quarry.json 67),
// DraynorGuardTree (305), HouseOnTheHillChest (202),
// McGruborsWood (46), Misthalin (248) and WhiteWolfMountain
// (181). Data transcribed to Go literals with source refs; no
// verbatim JSON import. Identifier ids are transcribed from
// upstream elvarg/util/{Npc,Object,Item}Identifiers.ts; gameval
// names resolve through the cache definitions installed by
// SetDefinitions (karamja precedent), fail-closed when absent.
//
// Named gaps: Go has no NPC blocks-players flag (pyramid
// blocks slide and push but do not stop player pathing), and
// no Fossil Island note book (chest note ownership reads
// inventory/equipment/bank only, upstream's own gap).
package areas

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type sender interface {
	SendSound(soundID, volume, delay int)
	SendVarbit(id, value int)
	SendInterfaceRemoval()
	SendEnterAmountPrompt(title string)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type state struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	prompt func(player *game.Player, title string, pairs ...any) bool
	defs   *cache.CacheDefinitions
	rand   func() float64

	// World seams (SetWorldSeams; tests set directly).
	npcs    func() []*game.NPC
	players func() []*game.Player
	tasks   *game.TaskManager // test override
	objects plugins.ObjectManagerAPI
	ground  *game.GroundItemManager // test override

	mu        sync.Mutex
	ids       resolvedIDs
	idsDone   bool
	burthorpe burthorpeState
	clearing  map[game.Location]bool
	pyramidOn bool
	burthOn   bool

	// Phase 122 batch 3 seams and state.
	regions        *game.RegionManager
	dialogues      *definition.DialogueData
	spawnNPC       func(id int, loc game.Location, owner *game.Player) *game.NPC
	removeNPC      func(npc *game.NPC) bool
	ventPasses     map[*game.Player]*ventPass
	skullGames     map[*game.Player]*skullGame
	skullTick      int64
	skullOn        bool
	fossilCleaning map[*game.Player]int
}

var shared = &state{rand: rand.Float64, clearing: map[game.Location]bool{}}

// SetDefinitions installs the cache definitions used to resolve
// gameval names (Drew, the grinder, the guard tree, rock-slide
// locs, chat seqs, the wom_bankjob varbit). Nil in NoCache
// mode: those handlers fail closed.
func SetDefinitions(defs *cache.CacheDefinitions) { shared.defs = defs }

// SetWorldSeams installs the world NPC/player lists the
// pyramid blocks, Burthorpe soldiers and rock-slide footprint
// read (godwars precedent).
func SetWorldSeams(npcs func() []*game.NPC, players func() []*game.Player) {
	shared.npcs = npcs
	shared.players = players
}

// SetRegions installs the collision manager WerewolfSkullball
// rolls its ball against (RegionManager.canMove/blocked).
func SetRegions(regions *game.RegionManager) { shared.regions = regions }

// SetDialogueData installs the transcript catalogue the
// Skullball Trainer overhead lines read.
func SetDialogueData(data *definition.DialogueData) { shared.dialogues = data }

type resolvedIDs struct {
	drewNPC     int
	grinderLoc  int
	bucketEmpty int
	bucketCert  int
	sandCert    int
	sandstone   map[int]int // item id -> buckets of sand
	treeLoc     int
	guardNPC    int
	stew        int
	bowl        int
	coins       int
	bankJobVB   int
	slideLoc    int
	slideStage1 int
	slideStage2 int
	seqs        map[string]int
}

func (s *state) resolveIDs() resolvedIDs {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idsDone {
		return s.ids
	}
	ids := resolvedIDs{
		drewNPC: -1, grinderLoc: -1, bucketEmpty: -1, bucketCert: -1,
		sandCert: -1, sandstone: map[int]int{}, treeLoc: -1,
		guardNPC: -1, stew: -1, bowl: -1, coins: 995, bankJobVB: -1,
		slideLoc: -1, slideStage1: -1, slideStage2: -1,
		seqs: map[string]int{},
	}
	if s.defs == nil {
		return ids
	}
	obj := func(name string, dst *int) {
		if id, ok, err := s.defs.GetObjId(name); err == nil && ok {
			*dst = id
		}
	}
	loc := func(name string, dst *int) {
		if id, ok, err := s.defs.GetLocId(name); err == nil && ok {
			*dst = id
		}
	}
	if id, ok, err := s.defs.GetNpcId("grinder_drew"); err == nil && ok {
		ids.drewNPC = id
	}
	if id, ok, err := s.defs.GetNpcId("wom_bankguard"); err == nil && ok {
		ids.guardNPC = id
	}
	loc("grinder_machine", &ids.grinderLoc)
	loc("wom_tree", &ids.treeLoc)
	loc("herorockslide", &ids.slideLoc)
	loc("rockslide2", &ids.slideStage1)
	loc("rockslide4", &ids.slideStage2)
	obj("bucket_empty", &ids.bucketEmpty)
	obj("cert_bucket_empty", &ids.bucketCert)
	obj("cert_bucket_sand", &ids.sandCert)
	obj("stew", &ids.stew)
	obj("bowl_empty", &ids.bowl)
	obj("coins", &ids.coins)
	for name, per := range map[string]int{
		"enakh_sandstone_tiny": 1, "enakh_sandstone_small": 2,
		"enakh_sandstone_medium": 4, "enakh_sandstone_large": 8,
	} {
		if id, ok, err := s.defs.GetObjId(name); err == nil && ok {
			ids.sandstone[id] = per
		}
	}
	for _, name := range chatSeqNames {
		if id, ok, err := s.defs.GetSeqId(name); err == nil && ok {
			ids.seqs[name] = id
		}
	}
	if names, err := s.defs.GetVarbitNames(); err == nil {
		for id, name := range names {
			if name == "wom_bankjob" {
				ids.bankJobVB = id
			}
		}
	}
	s.ids, s.idsDone = ids, true
	return ids
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *state) taskManager() *game.TaskManager {
	if s.tasks != nil {
		return s.tasks
	}
	if s.api != nil {
		return s.api.GetTaskManager()
	}
	return nil
}

// after runs fn ticks later (upstream Task(ticks) one-shot).
func (s *state) after(ticks int, fn func()) {
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(ticks, func(int64) bool { fn(); return true }))
	}
}

// everyTick starts a repeating 1-tick task (upstream Task(1)).
func (s *state) everyTick(fn func()) {
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(1, func(int64) bool { fn(); return false }))
	}
}

func (s *state) objectManager() plugins.ObjectManagerAPI {
	if s.objects != nil {
		return s.objects
	}
	if s.api != nil {
		return s.api.GetObjectManager()
	}
	return nil
}

func (s *state) groundManager() *game.GroundItemManager {
	if s.ground != nil {
		return s.ground
	}
	if s.api != nil {
		return s.api.GetItemOnGroundManager()
	}
	return nil
}

// dropForPlayer is ItemOnGroundManager.registerLocation(player,
// item, loc): an owner-only stack at loc.
func (s *state) dropForPlayer(p *game.Player, itemID int, loc game.Location) {
	s.dropForPlayerDespawn(p, itemID, loc, 0)
}

// dropForPlayerDespawn is dropForPlayer with the stack's own
// despawn delay in ticks (0 keeps the default).
func (s *state) dropForPlayerDespawn(p *game.Player, itemID int, loc game.Location, despawnTicks int) {
	manager := s.groundManager()
	if manager == nil || p == nil {
		return
	}
	item := game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, loc, itemID, 1,
		nil, true, -1, false, nil)
	if despawnTicks > 0 {
		item.SetDespawnDelay(despawnTicks)
	}
	manager.Register(item)
}

func (s *state) npcsNear(center game.Location, radius int) []*game.NPC {
	if s.npcs == nil {
		return nil
	}
	var found []*game.NPC
	for _, npc := range s.npcs() {
		if npc == nil || !npc.IsRegistered() {
			continue
		}
		at := npc.Location()
		if at.Z != center.Z {
			continue
		}
		if max(abs(at.X-center.X), abs(at.Y-center.Y)) <= radius {
			found = append(found, npc)
		}
	}
	return found
}

func (s *state) allPlayers() []*game.Player {
	if s.players == nil {
		return nil
	}
	return s.players()
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// dialogueLine is one conversation line; speaker "player" or an
// NPC id with optional name override. Anim 0 = default calm.
type dialogueLine struct {
	player bool
	npcID  int
	name   string
	text   string
	anim   int
}

// say plays lines in order, then after (built with the next
// index) or an EndDialogue.
func say(p *game.Player, lines []dialogueLine, after func(index int) game.Dialogue) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	for i, line := range lines {
		if line.player {
			d := game.NewPlayerDialogue(i, line.text)
			if line.anim != 0 {
				d.WithExpression(game.DialogueExpression(line.anim))
			}
			chain.Add(d)
		} else {
			d := game.NewNpcDialogue(i, line.npcID, line.text)
			if line.name != "" {
				d.WithSpeakerName(line.name)
			}
			if line.anim != 0 {
				d.WithExpression(game.DialogueExpression(line.anim))
			}
			chain.Add(d)
		}
	}
	if after != nil {
		chain.Add(after(len(lines)))
	} else {
		chain.Add(game.NewEndDialogue(len(lines)))
	}
	p.GetDialogueManager().StartDialogues(chain)
}

type optionAction func(option game.DialogueOption)

func (f optionAction) ExecuteOption(option game.DialogueOption) { f(option) }

// chooseEntry is an OptionDialogue whose handler receives the
// resume path's one-based index (1 = first), as upstream.
func chooseEntry(index int, title string, options []string, run func(chosen int)) game.Dialogue {
	d := game.NewOptionDialogue(index, optionAction(func(option game.DialogueOption) {
		run(int(option) - 1)
	}), options...)
	if title != "" {
		d.SetTitle(title)
	}
	return d
}

func closeDialogue(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
}

func attrBool(p *game.Player, key string) bool {
	v, _ := p.GetAttribute(key).(bool)
	return v
}

func attrInt(p *game.Player, key string) int {
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func registerShared(api *plugins.Api) {
	shared.api = api
	shared.emit = api.EmitCustomEvent
	shared.prompt = api.SendMultiChatboxPrompt
	shared.spawnNPC = api.SpawnNpc
	shared.removeNPC = api.RemoveNpc
}

func init() {
	plugins.Register(AgilityPyramidPlugin)
	plugins.Register(AncientPyramidMummiesPlugin)
	plugins.Register(BurthorpePlugin)
	plugins.Register(DesertQuarryPlugin)
	plugins.Register(DraynorGuardTreePlugin)
	plugins.Register(HouseOnTheHillChestPlugin)
	plugins.Register(McGruborsWoodPlugin)
	plugins.Register(MisthalinPlugin)
	plugins.Register(WhiteWolfMountainPlugin)
	plugins.Register(ForthosDungeonPlugin)
	plugins.Register(KalphiteCavePlugin)
	plugins.Register(RellekkaPlugin)
	plugins.Register(SulphurMinePlugin)
	plugins.Register(TrollheimPlugin)
	plugins.Register(WyvernCavePlugin)
	plugins.Register(DorgeshuunGuidesPlugin)
	plugins.Register(WyrmscraigPlugin)
	plugins.Register(KeldagrimPlugin)
	plugins.Register(PortPhasmatysGhostsPlugin)
	plugins.Register(ResourceAreaPlugin)
	plugins.Register(CatacombsOfKourendPlugin)
	plugins.Register(ColossalWyrmAgilityPlugin)
	plugins.Register(DorgeshKaanLampsPlugin)
	plugins.Register(MorUiRekPlugin)
	plugins.Register(WerewolfAgilityPlugin)
	plugins.Register(WerewolfSkullballPlugin)
	plugins.Register(PortPhasmatysBarrierPlugin)
	plugins.Register(FossilStoragePlugin)
	plugins.Register(RevenantCavesPlugin)
	plugins.Register(WildernessObelisksPlugin)
	plugins.Register(FeroxEnclavePlugin)
	plugins.Register(WildernessRemainderPlugin)
	plugins.Register(DeathsOfficePlugin)
	plugins.Register(FossilIslandUnderwaterPlugin)
	plugins.Register(MotherlodeMinePlugin)
}
