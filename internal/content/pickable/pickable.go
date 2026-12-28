// Package pickable is the Go port of Pickable
// (plugins/objects/Pickable.plugin.js, 154 lines, plus
// plugins/objects/data/pickables.json, 60 lines, transcribed
// below — no verbatim import; Phase 98, PHASE98_PLAN.md).
//
// Pickable scenery (Wheat, Potato, Onion, Cabbage, Sweetcorn,
// Flax, Nettles), matched by object name + "Pick", so
// decorative variants without the option fall through. As in
// rsprox captures: the pick animation (827) plays on the tick
// the player is beside the plant; a tick later come the
// message, the item, sound 2581 and, when the plant depletes,
// its removal for everyone (or its "empty" version), until it
// respawns.
package pickable

import (
	"math/rand"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	pickAnimation   = 827
	pickSound       = 2581 // Sound.PICK
	nettleDamageMax = 2
	fullMessage     = "Your inventory is too full to hold any more."
	stungMessage    = "You have been stung by the nettles!"
)

type gloveRule struct {
	names []string
	also  []string
	not   []string
}

type row struct {
	name        string
	item        int
	message     string
	deplete     float64
	respawnMin  int
	respawnMax  int // 0 = flat respawnMin
	empty       map[int]int
	needsGloves *gloveRule
	// pickTicks is ticks from animation to item (default 1;
	// nettles 2); startSound plays the pick sound with the
	// animation too (nettles).
	pickTicks  int
	startSound bool
}

func (r *row) ticks() int {
	if r.pickTicks > 0 {
		return r.pickTicks
	}
	return 1
}

// rows is pickables.json's pickables table, transcribed.
var rows = []row{
	{name: "Wheat", item: 1947, message: "You pick some grain.", deplete: 1, respawnMin: 20},
	{name: "Potato", item: 1942, message: "You pick a potato.", deplete: 1, respawnMin: 50},
	{name: "Onion", item: 1957, message: "You pick an onion.", deplete: 1, respawnMin: 50},
	{name: "Cabbage", item: 1965, message: "You pick a cabbage.", deplete: 1, respawnMin: 40, respawnMax: 80},
	{name: "Sweetcorn", item: 5986, message: "You pick some sweetcorn.", deplete: 1, respawnMin: 20,
		empty: map[int]int{51829: 51831, 51830: 51832}},
	{name: "Flax", item: 1779, message: "You pick some flax.", deplete: 0.1875, respawnMin: 10},
	{name: "Nettles", item: 4241, message: "You pick a handful of nettles.", deplete: 1, respawnMin: 15, pickTicks: 2, startSound: true,
		needsGloves: &gloveRule{
			names: []string{"glove", "gauntlet", "vambrace", "vambs", "bracers"},
			also:  []string{"Bunny paws", "Crab claw", "Crabclaw hook", "Holy wraps", "Pirate's hook", "Regen bracelet"},
			not:   []string{"Beekeeper's gloves"},
		}},
}

var byName = func() map[string]*row {
	m := make(map[string]*row, len(rows))
	for i := range rows {
		m[rows[i].name] = &rows[i]
	}
	return m
}()

type shared struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	picked map[string]bool
	rand   func() float64
	// objects is a test override; production resolves lazily
	// through the hub (installed after plugin Load).
	objects plugins.ObjectManagerAPI
}

var instance = &shared{picked: map[string]bool{}, rand: rand.Float64}

func (s *shared) objectManager() plugins.ObjectManagerAPI {
	if s.objects != nil {
		return s.objects
	}
	if s.api != nil {
		return s.api.GetObjectManager()
	}
	return nil
}

func (s *shared) taskManager() *game.TaskManager {
	if s.api == nil {
		return nil
	}
	return s.api.GetTaskManager()
}

func (s *shared) emitEvent(name string, payload any) {
	if s != nil && s.emit != nil {
		s.emit(name, payload)
	}
}

// plantKey is upstream's key: tile only, no id/private area.
func plantKey(obj plugins.GameObject) string {
	loc := obj.Location()
	return itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(loc.Z)
}

func itoa(n int) string { return strconv.Itoa(n) }

func (s *shared) respawnTicks(r *row) int {
	if r.respawnMax > 0 {
		return r.respawnMin + int(s.rand()*float64(r.respawnMax-r.respawnMin+1))
	}
	return r.respawnMin
}

// wearsGloves: hands items whose name says
// glove/gauntlet/vambrace/bracers, or one of the also names
// (the Regen bracelet is the Wiki list's only bracelet),
// never the not names (Beekeeper's).
func wearsGloves(player *game.Player, rule *gloveRule) bool {
	if player == nil || player.Equipment() == nil {
		return false
	}
	id := player.Equipment().ItemAt(game.HandsSlot).ID()
	if id <= 0 {
		return false
	}
	name := strings.ToLower(player.ItemName(id))
	base := name
	if i := strings.LastIndex(name, " ("); i >= 0 && strings.HasSuffix(name, ")") {
		base = name[:i]
	}
	named := func(list []string) bool {
		for _, entry := range list {
			e := strings.ToLower(entry)
			if name == e || base == e {
				return true
			}
		}
		return false
	}
	if named(rule.not) {
		return false
	}
	if named(rule.also) {
		return true
	}
	for _, word := range rule.names {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

func privateAreaOf(obj plugins.GameObject) *game.PrivateArea {
	if concrete, ok := obj.(*game.GameObject); ok && concrete != nil {
		return concrete.PrivateArea()
	}
	return nil
}

// deplete removes the plant for everyone (or swaps in its
// empty version) until it respawns. The respawn counts from
// the pick's first tick; the removal comes pickTicks after it.
func (s *shared) deplete(obj plugins.GameObject, r *row) {
	key := plantKey(obj)
	s.picked[key] = true
	objects := s.objectManager()
	var empty *game.GameObject
	if emptyID, ok := r.empty[obj.ID()]; ok {
		empty = game.NewGameObject(emptyID, obj.Location(), obj.Type(), obj.Face(), privateAreaOf(obj))
	}
	if objects != nil {
		objects.Deregister(obj, true)
		if empty != nil {
			objects.Register(empty, true)
		}
	}
	delay := s.respawnTicks(r) - r.ticks()
	if delay < 1 {
		delay = 1
	}
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(delay, func(int64) bool {
			if objects != nil {
				if empty != nil {
					objects.Deregister(empty, true)
				}
				objects.Register(obj, true)
			}
			delete(s.picked, key)
			return true
		}))
	} else {
		delete(s.picked, key)
	}
}

// pickSecondTick is the pick's last tick: what the plant
// gives, and whether it goes.
func (s *shared) pickSecondTick(player *game.Player, obj plugins.GameObject, r *row) {
	key := plantKey(obj)
	if player == nil || !player.IsRegistered() {
		delete(s.picked, key)
		return
	}
	if r.needsGloves != nil && !wearsGloves(player, r.needsGloves) {
		delete(s.picked, key)
		player.SendMessage(stungMessage)
		// Green hitsplat, similar to poison, but no poison.
		if combat := player.GetCombat(); combat != nil && combat.HitQueue() != nil {
			damage := 1 + int(s.rand()*nettleDamageMax)
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskGreen)})
		}
		return
	}
	player.Inventory().Adds(r.item, 1)
	player.SendTypedMessage(105, r.message, "") // ChatType.SPAM
	// "world:picked" { player, itemId, plant }.
	s.emitEvent("world:picked", map[string]any{
		"player": player, "itemId": r.item, "plant": r.name,
	})
	game.SendSound(player, game.NewSound(pickSound, 10, 0, 0))
	if s.rand() < r.deplete {
		s.deplete(obj, r)
	} else {
		delete(s.picked, key)
	}
}

func (s *shared) pick(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Object == nil || e.Player == nil {
		return false
	}
	name := ""
	if e.Definition != nil {
		name = e.Definition.Name()
	}
	r := byName[name]
	if r == nil {
		return false
	}
	key := plantKey(e.Object)
	if s.picked[key] {
		return true
	}
	if e.Player.Inventory().GetFreeSlots() <= 0 {
		e.Player.SendMessage(fullMessage)
		return true
	}
	s.picked[key] = true
	loc := e.Object.Location()
	e.Player.SetPositionToFace(&loc)
	e.Player.PerformAnimation(pickAnimation, 0)
	if r.startSound {
		game.SendSound(e.Player, game.NewSound(pickSound, 10, 0, 0))
	}
	player, obj := e.Player, e.Object
	// Not keyed to the player: a new click must not lose a
	// pick already under way.
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(r.ticks(), func(int64) bool {
			s.pickSecondTick(player, obj, r)
			return true
		}))
	} else {
		delete(s.picked, key)
	}
	return true
}

// Plugin is the registered Pickable plugin value.
var Plugin = plugins.Plugin{
	Name:        "Pickable",
	Description: "Picking wheat, potatoes, onions, cabbages, sweetcorn, flax and nettles from the fields, with respawn timers and nettle stings.",
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		if instance.picked == nil {
			instance.picked = map[string]bool{}
		}
		for i := range rows {
			api.OnObjectInteractionNamed(rows[i].name, map[string]plugins.ObjectInteractionHandler{
				"Pick": instance.pick, "pick": instance.pick, "pick-flax": instance.pick,
			})
		}
	},
}

func init() { plugins.Register(Plugin) }
