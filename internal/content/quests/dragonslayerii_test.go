package quests

import (
	"io"
	"log"
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type ds2Harness struct {
	rt  *runtime
	hub *plugins.Hub
	q   *dragonSlayerII
}

var ds2StubQuests = []string{
	"legends_quest", "dream_mentor", "a_tail_of_two_cats",
	"animal_magnetism", "ghosts_ahoy", "bone_voyage", "client_of_kourend",
}

func newDS2Harness(t *testing.T, withStubs bool) *ds2Harness {
	t.Helper()
	h := &ds2Harness{rt: newRuntime()}
	plugin := plugins.Plugin{
		Name: "DS2Test",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			if withStubs {
				for _, key := range ds2StubQuests {
					h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
						StartedValue: intPtr(1), CompletionValue: intPtr(100)})
				}
			}
			h.q = registerDragonSlayerII(h.rt, api)
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(game.NewTaskManager())
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.GetCombat()
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	h.hub.SetObjectManager(ds2ObjectManager{})
	h.hub.Load()
	return h
}

type ds2ObjectManager struct{}

func (ds2ObjectManager) Register(obj plugins.GameObject, playerUpdate bool)   {}
func (ds2ObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {}
func (ds2ObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (ds2ObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (ds2ObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (ds2ObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (ds2ObjectManager) Exists(id int, loc game.Location) bool { return false }
func (ds2ObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (ds2ObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (ds2ObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (ds2ObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (ds2ObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (ds2ObjectManager) RemovePluginObjects() int             { return 0 }
func (ds2ObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func ds2MeetRequirements(h *ds2Harness, p *game.Player) {
	akdLevel(p, game.SkillMagic, 75)
	akdLevel(p, game.SkillSmithing, 70)
	akdLevel(p, game.SkillMining, 68)
	akdLevel(p, game.SkillCrafting, 62)
	akdLevel(p, game.SkillAgility, 60)
	akdLevel(p, game.SkillThieving, 60)
	akdLevel(p, game.SkillConstruction, 50)
	akdLevel(p, game.SkillHitpoints, 50)
	p.SetAttribute(ds2QuestPointsAttr, 200)
	for _, key := range ds2StubQuests {
		if stub := h.rt.questByKey(key); stub != nil {
			stub.SetStage(p, 100)
		}
	}
}

func TestDragonSlayerIIRegistration(t *testing.T) {
	h := newDS2Harness(t, false)
	p, _ := newTestPlayer("ds2reg")
	if h.q.quest == nil || h.rt.questByKey("dragon_slayer_ii") != h.q.quest {
		t.Fatal("quest not registered")
	}
	if h.q.quest.def.QuestPoints != 5 {
		t.Fatalf("QP=%d want 5", h.q.quest.def.QuestPoints)
	}
	if got := h.q.quest.VarbitValue(ds2StageComplete, p); got != 215 {
		t.Fatalf("complete varbit=%d want 215", got)
	}
	if got := h.q.quest.VarbitValue(ds2StageStart, p); got != 5 {
		t.Fatalf("start varbit=%d want 5", got)
	}
	// Assault milestones.
	p.SetAttribute(ds2AttrDefended, true)
	p.SetAttribute(ds2AttrAssaultIndex, 7)
	if got := h.q.varbitValue(ds2StageFleet, p); got != 190 {
		t.Fatalf("assault varbit=%d want 190", got)
	}
}

func TestDragonSlayerIIStartGate(t *testing.T) {
	h := newDS2Harness(t, false)
	p, _ := newTestPlayer("ds2gate")
	ds2MeetRequirements(h, p)
	event := &plugins.NpcInteractionEvent{Player: p, NpcID: ds2AlecNPC}
	h.q.talkAlec(event)
	if h.q.stageOf(p) != 0 {
		t.Fatalf("started without prereqs, stage=%d", h.q.stageOf(p))
	}

	h = newDS2Harness(t, true)
	p, _ = newTestPlayer("ds2start")
	ds2MeetRequirements(h, p)
	if met, message := h.q.startRequirements(p); !met {
		t.Fatalf("requirements unmet: %s", message)
	}
	event = &plugins.NpcInteractionEvent{Player: p, NpcID: ds2AlecNPC}
	h.q.talkAlec(event)
	if h.q.stageOf(p) != ds2StageStart {
		t.Fatalf("stage=%d want start", h.q.stageOf(p))
	}
	// Dallas advances to the blockage.
	h.q.talkDallas(&plugins.NpcInteractionEvent{Player: p, NpcID: ds2DallasNPC})
	if h.q.stageOf(p) != ds2StageKaramja {
		t.Fatalf("stage=%d want karamja", h.q.stageOf(p))
	}
	h.q.talkDallas(&plugins.NpcInteractionEvent{Player: p, NpcID: ds2DallasNPC})
	if h.q.stageOf(p) != ds2StageTunnel || ds2Count(p, ds2AttrBlockage) != 15 {
		t.Fatalf("stage=%d blockage=%d", h.q.stageOf(p), ds2Count(p, ds2AttrBlockage))
	}
}

func TestDragonSlayerIIMapPuzzle(t *testing.T) {
	h := newDS2Harness(t, true)
	p, _ := newTestPlayer("ds2map")
	h.q.quest.SetStage(p, ds2StageMap)
	// Hand in all 24 pieces.
	for _, piece := range ds2MapPieces {
		p81Give(p, piece, 1)
	}
	if got := h.q.handInMapPieces(p); got != 24 {
		t.Fatalf("handed=%d want 24", got)
	}
	// Puzzle-ready action.
	h.q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "dragon-slayer-ii:fossil-map-complete"})
	if !ds2Flag(p, ds2AttrMapReady) {
		t.Fatal("map not ready")
	}
	if got := h.q.varbitValue(ds2StageMap, p); got != 45 {
		t.Fatalf("map varbit=%d want 45", got)
	}
	// Begin, then solve by writing the solved state and
	// making one no-op rotation pair (rotate forth/back).
	h.q.beginMapPuzzle(p)
	positions := make([]int, 36)
	rotations := make([]int, 36)
	tile := 1
	for index, varbit := range ds2MapPosVarbits {
		if varbit >= 0 {
			positions[index] = tile
			tile++
		}
	}
	p.SetAttribute(ds2AttrMapPos, positions)
	p.SetAttribute(ds2AttrMapRot, rotations)
	// Rotate cell 0 by +1 then -1 via script args
	// (zigzag varints: turn,index-ish args [turn,?,index]).
	encode := func(values ...int) []byte {
		var out []byte
		for _, value := range values {
			raw := uint32((value << 1) ^ (value >> 31))
			for raw >= 0x80 {
				out = append(out, byte(raw&0x7f)|0x80)
				raw >>= 7
			}
			out = append(out, byte(raw))
		}
		return out
	}
	click := func(turn int) {
		h.q.handleMapPuzzleClick(&plugins.InterfaceActionClickEvent{
			Player: p, GroupID: ds2MapInterface, HasGroupID: true,
			ArgsData: encode(turn, 0, 0),
		})
	}
	click(1)
	if ds2Flag(p, ds2AttrMapSolved) {
		t.Fatal("solved after one rotation")
	}
	click(2)
	if !ds2Flag(p, ds2AttrMapSolved) {
		t.Fatal("not solved after restoring rotation")
	}
	if h.q.stageOf(p) != ds2StageToLithkren {
		t.Fatalf("stage=%d want to-lithkren", h.q.stageOf(p))
	}
}

func TestDragonSlayerIIRowboat(t *testing.T) {
	h := newDS2Harness(t, true)
	p, _ := newTestPlayer("ds2boat")
	akdLevel(p, game.SkillConstruction, 50)
	h.q.quest.SetStage(p, ds2StageToLithkren)
	p81Give(p, ds2HammerItem, 1)
	p81Give(p, ds2SawItems[0], 1)
	p81Give(p, ds2OakPlank, 8)
	p81Give(p, ds2SwampPaste, 10)
	p81Give(p, ds2NailItems[2], 12)
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ds2RowboatSpace,
		Location: game.Location{X: 3658, Y: 3848, Z: 0},
	}
	if !h.q.buildRowboat(event) || !ds2Flag(p, ds2AttrRowboat) {
		t.Fatal("rowboat not built")
	}
	if p.Inventory().GetAmount(ds2OakPlank) != 0 {
		t.Fatal("planks not consumed")
	}
	if got := h.q.varbitValue(ds2StageToLithkren, p); got != 65 {
		t.Fatalf("rowboat varbit=%d want 65", got)
	}
}

func TestDragonSlayerIIForgeAndKey(t *testing.T) {
	h := newDS2Harness(t, true)
	p, _ := newTestPlayer("ds2forge")
	h.q.quest.SetStage(p, ds2StageForge)
	for _, part := range ds2KeyParts {
		p81Give(p, part, 1)
	}
	p81Give(p, ds2AncientKey, 1)
	p81Give(p, ds2HammerItem, 1)
	// Anvil refuses while heads are cold.
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 2031, Location: game.Location{X: 1545, Y: 4880, Z: 0},
	}
	h.q.handleObject(event)
	if h.q.stageOf(p) != ds2StageForge || p81Has(p, ds2DragonKeyItem, 1) {
		t.Fatal("key reforged with cold forge")
	}
	// Kindle all three heads with Fire Wave.
	p.GetCombat()
	for headID := range ds2ForgeHeads {
		head := game.NewNPC(headID, p.Location())
		head.GetCombat()
		spell := ds2FakeSpell{id: 1189} // Fire Wave
		h.q.kindleForge(&game.MagicHitEffectsPayload{
			Attacker: &p.Mobile, Target: &head.Mobile, Spell: spell,
		})
	}
	if ds2Count(p, ds2AttrForgeHeads) != 7 {
		t.Fatalf("heads=%d want 7", ds2Count(p, ds2AttrForgeHeads))
	}
	// Head damage is zeroed.
	head := game.NewNPC(7506, p.Location())
	head.GetCombat()
	damage := game.NewHitDamage(30, game.HitMaskRed)
	h.q.protectForgeHead(&plugins.CombatHitDamageEvent{
		Target: &head.Mobile, Damage: damage,
	})
	if damage.Damage() != 0 {
		t.Fatal("forge head took damage")
	}
	// Now the anvil works.
	h.q.handleObject(event)
	if h.q.stageOf(p) != ds2StageLithkren || !p81Has(p, ds2DragonKeyItem, 1) {
		t.Fatalf("stage=%d key=%v", h.q.stageOf(p), p81Has(p, ds2DragonKeyItem, 1))
	}
}

func TestDragonSlayerIICryptPuzzle(t *testing.T) {
	h := newDS2Harness(t, true)
	p, _ := newTestPlayer("ds2crypt")
	h.q.quest.SetStage(p, ds2StageKeys)
	p.SetAttribute(ds2AttrCryptReady, true)
	// Enter the crypt instance.
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ds2CryptEntrance,
		Location: game.Location{X: 1483, Y: 3548, Z: 0},
	}
	if !h.q.enterCrypt(event) || !h.q.inScene(p, "dragon-slayer-ii-crypt") {
		t.Fatal("crypt not entered")
	}
	// Inspect the tomb to learn the order.
	scene := h.q.scenes.Get(p)
	tombTile := h.q.scenes.TileFor(scene, SourceTile{X: 1503, Y: 9938, Z: 1})
	h.q.handleCryptObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 29901, Location: tombTile,
	})
	order := ds2IntSlice(p, ds2AttrCryptOrder)
	if len(order) != 4 {
		t.Fatalf("order=%v", order)
	}
	// Place all four correctly: north, south, west, east.
	directions := []string{"north", "south", "west", "east"}
	for i, direction := range directions {
		plinth := ds2CryptPlinths[direction]
		p81Give(p, order[i], 1)
		tile := h.q.scenes.TileFor(scene, SourceTile{X: plinth.x, Y: plinth.y, Z: 1})
		place := &plugins.ItemOnObjectEvent{
			Player: p, ObjectID: plinth.id, ItemID: order[i], Location: tile,
		}
		if !h.q.placeCryptBust(place) {
			t.Fatalf("placing %s bust failed", direction)
		}
	}
	if len(ds2CryptPlaced(p)) != 4 {
		t.Fatalf("placed=%v", ds2CryptPlaced(p))
	}
	// Search the tomb for the key piece.
	h.q.handleCryptObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 29901, Location: tombTile,
	})
	if !p81Has(p, ds2KeyPiece4Item, 1) {
		t.Fatal("crypt key piece not granted")
	}
	if ds2Count(p, ds2AttrParts)&(1<<3) == 0 {
		t.Fatal("parts bit not set")
	}
}

func TestDragonSlayerIIAssaultAndGalvek(t *testing.T) {
	h := newDS2Harness(t, true)
	p, _ := newTestPlayer("ds2fleet")
	h.q.quest.SetStage(p, ds2StageFleet)
	h.q.startAssault(p)
	if !ds2Flag(p, ds2AttrDefense) || !h.q.inFleetScene(p) {
		t.Fatal("defense not started")
	}
	// Run the defense out.
	state := h.q.assaultOf(p)
	for i := 0; i < 400; i++ {
		state.integrity = 100 // crew keeps her afloat
		h.q.processAssaultShip(p)
	}
	if !ds2Flag(p, ds2AttrDefended) || h.q.boss[p] == nil {
		t.Fatal("defense did not finish into dragons")
	}
	if h.q.boss[p].ID != ds2AssaultDragons[0].id {
		t.Fatalf("boss=%d want first dragon", h.q.boss[p].ID)
	}
	// Kill through to Galvek.
	for index := 0; index < len(ds2AssaultDragons); index++ {
		boss := h.q.boss[p]
		h.q.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NPC: boss, NpcID: boss.ID,
		})
	}
	if h.q.stageOf(p) != ds2StageGalvek {
		t.Fatalf("stage=%d want galvek", h.q.stageOf(p))
	}
	if h.q.boss[p] == nil || h.q.boss[p].ID != ds2GalvekNPC {
		t.Fatal("Galvek not spawned")
	}
	if h.q.boss[p].CurrentHitpoints() != 1200 {
		t.Fatalf("Galvek HP=%d want 1200", h.q.boss[p].CurrentHitpoints())
	}
	// Phase transform at 900.
	h.q.boss[p].SetHitpoints(900)
	h.q.processGalvek(p, h.q.boss[p])
	if h.q.assaultOf(p).galvekPhase != 1 {
		t.Fatalf("phase=%d want 1", h.q.assaultOf(p).galvekPhase)
	}
	// Kill Galvek, then complete via Alec action.
	galvek := h.q.boss[p]
	h.q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: galvek, NpcID: galvek.ID})
	if !ds2Flag(p, ds2AttrGalvekDead) {
		t.Fatal("galvek-defeated not set")
	}
	before := ds2Count(p, ds2QuestPointsAttr)
	smithingBefore := p.Skills().Experience(game.SkillSmithing)
	h.q.handleDialogueAction(&game.NpcDialogueActionEvent{Player: p, StepID: "b5j1wa"})
	if !h.q.quest.IsComplete(p) {
		t.Fatal("quest did not complete")
	}
	if got := ds2Count(p, ds2QuestPointsAttr) - before; got != 5 {
		t.Fatalf("QP gained=%d want 5", got)
	}
	if !p81Has(p, ds2LocatorOrb, 1) {
		t.Fatal("locator orb not granted")
	}
	if got := p.Skills().Experience(game.SkillSmithing) - smithingBefore; got != 80000 {
		t.Fatalf("smithing XP=%d want 80000", got)
	}
}

func TestDragonSlayerIIUngaelLabTimer(t *testing.T) {
	h := newDS2Harness(t, true)
	p, _ := newTestPlayer("ds2lab")
	h.q.quest.SetStage(p, ds2StageKeys)
	p.SetAttribute(ds2AttrVorkath, true)
	now := time.Unix(1700000000, 0)
	h.q.now = func() time.Time { return now }
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ds2UngaelCave,
		Location: game.Location{X: 2248, Y: 4077, Z: 0},
	}
	if !h.q.enterUngaelLab(event) || !h.q.inScene(p, "dragon-slayer-ii-ungael") {
		t.Fatal("lab not entered")
	}
	scene := h.q.scenes.Get(p)
	lever := h.q.scenes.TileFor(scene, SourceTile{X: 2260, Y: 10464, Z: 0})
	p.SetRunEnergy(100)
	h.q.handleUngaelLab(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ds2LeverObj, Location: lever,
	})
	chest := h.q.scenes.TileFor(scene, SourceTile{X: 2292, Y: 10466, Z: 0})
	// Too late: door shut.
	now = now.Add(31 * time.Second)
	h.q.handleUngaelLab(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ds2StoneChestObj, Location: chest,
	})
	if p81Has(p, ds2KeyPiece3Item, 1) {
		t.Fatal("chest looted after timer")
	}
	// Pull again and hurry.
	h.q.handleUngaelLab(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ds2LeverObj, Location: lever,
	})
	h.q.handleUngaelLab(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ds2StoneChestObj, Location: chest,
	})
	if !p81Has(p, ds2KeyPiece3Item, 1) || !p81Has(p, ds2AncientKey, 1) {
		t.Fatal("chest did not grant piece + ancient key")
	}
}

// ds2FakeSpell is a CombatSpell carrying only an id; the
// spell registry is not installed in quest tests.
type ds2FakeSpell struct{ id int }

func (s ds2FakeSpell) SpellID() int          { return s.id }
func (s ds2FakeSpell) MaximumHit() int       { return 20 }
func (s ds2FakeSpell) BaseExperience() int   { return 0 }
func (s ds2FakeSpell) SplashExperience() int { return 0 }
func (s ds2FakeSpell) AttackSpeed() int      { return 5 }
func (s ds2FakeSpell) HitDelay() int         { return 1 }
func (s ds2FakeSpell) SpellRadius() int      { return 0 }

func (s ds2FakeSpell) CanCast(caster *game.Player, consume bool) bool { return true }

func (s ds2FakeSpell) CanCastOnTarget(caster *game.Player, target *game.Mobile) bool {
	return true
}
func (s ds2FakeSpell) StartCast(caster *game.Mobile, target *game.Mobile) {}
func (s ds2FakeSpell) FinishCast(attacker, target *game.Mobile, accurate bool, damage int) {
}
