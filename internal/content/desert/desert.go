// Package desert is the Go port of Waterskins
// (plugins/items/Waterskins.plugin.js, 155 lines, members),
// DesertHeat (plugins/areas/DesertHeat.plugin.js, 236 lines,
// members, plus areas/data/desert-heat.json, 71 lines,
// transcribed below — no verbatim import) and WaterSources
// (plugins/world/WaterSources.plugin.js, 109 lines; Phase 106,
// PHASE106_PLAN.md).
//
// A waterskin holds four drinks for the Kharidian Desert heat.
// It is topped up by cutting a Kharidian cactus, by pouring a
// bucket/bowl/jug/vial of water into it, or filled outright at
// a water source. Outside the desert towns a heat timer runs;
// when it strikes, a Desert amulet 4 shrugs it off, a circlet
// of water spends a charge (desert-heat:protect, unanswered
// until CircletOfWater lands), a waterskin gives a drink, a
// choc-ice is eaten, and otherwise the player takes 1-10
// damage.
package desert

import (
	"math/rand"
	"reflect"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// waterskins holds the waterskin ids by doses, 0 to 4
// (ItemIdentifiers WATERSKIN_0_ .. WATERSKIN_4_).
var waterskins = [5]int{1831, 1829, 1827, 1825, 1823}

func dosesOf(itemID int) int {
	for doses, id := range waterskins {
		if id == itemID {
			return doses
		}
	}
	return -1
}

// emptiestSkinSlot is the emptiest waterskin that isn't full,
// as its inventory slot, or -1 (Waterskins emptiestSkinSlot).
func emptiestSkinSlot(player *game.Player) int {
	for doses := 0; doses < len(waterskins)-1; doses++ {
		if slot := player.Inventory().GetSlotForItemID(waterskins[doses]); slot >= 0 {
			return slot
		}
	}
	return -1
}

type shared struct {
	api  *plugins.Api
	emit func(name string, payload any)
	rand func() float64
	// objects is a test override; production resolves lazily
	// through the hub (installed after plugin Load).
	objects plugins.ObjectManagerAPI
	// tasks is a test override for the task manager.
	tasks *game.TaskManager

	// Desert heat state (DesertHeat nearHeat / timers /
	// sentInterval).
	nearHeat     map[*game.Player]bool
	timers       map[*game.Player]int
	sentInterval map[*game.Player]int
	taskStarted  bool
}

var instance = &shared{
	rand:         rand.Float64,
	nearHeat:     map[*game.Player]bool{},
	timers:       map[*game.Player]int{},
	sentInterval: map[*game.Player]int{},
}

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
	if s.tasks != nil {
		return s.tasks
	}
	if s.api != nil {
		return s.api.GetTaskManager()
	}
	return nil
}

func (s *shared) emitEvent(name string, payload any) {
	if s != nil && s.emit != nil {
		s.emit(name, payload)
	}
}

func spam(player *game.Player, message string) {
	player.SendTypedMessage(protocol.ChatTypeSpam, message, "")
}

func privateAreaOf(obj plugins.GameObject) *game.PrivateArea {
	if concrete, ok := obj.(*game.GameObject); ok && concrete != nil {
		return concrete.PrivateArea()
	}
	return nil
}

// DiaryTaskEvent is the "diary:task" payload.
type DiaryTaskEvent struct {
	Player *game.Player
	Diary  string
	Task   string
}

// ---- Waterskins ----

const (
	knifeID         = 946
	knifeAnimation  = 911 // human_knife_chop
	weaponAnimation = 395 // human_axe_hack
	cutSound        = 2500
	fillSound       = 2401
	cactusRegrow    = 100 // ticks; Wiki: healthy again after 1 minute
	cutSuccessXP    = 10
	// cutFailXP is 0.4 upstream; the integer XP store
	// truncates it to 0, so no XP is granted on a fail.
	slashBonusIndex = 1
)

// fullCactusToDry maps a healthy cactus id to its dry version
// (desert_cactus_full(_alt) -> desert_cactus_empty(_alt)).
var fullCactusToDry = map[int]int{2670: 2671, 44029: 44030}

// cutChance is the Wiki (Mod Ash) direct Woodcutting roll:
// about 12% at level 1 to 99% at 99.
func cutChance(level int) float64 {
	if level < 1 {
		level = 1
	}
	if level > 99 {
		level = 99
	}
	return 0.12 + (0.99-0.12)*float64(level-1)/98
}

// slashesWithWeapon reports whether the wielded weapon has a
// positive slash attack bonus.
func slashesWithWeapon(player *game.Player) bool {
	if player.Equipment() == nil {
		return false
	}
	id := player.Equipment().ItemAt(game.WeaponSlot).ID()
	if id <= 0 {
		return false
	}
	src, ok := player.ItemDefinitions().(game.ItemBonusSource)
	if !ok || src == nil {
		return false
	}
	bonuses := src.ItemBonuses(id)
	return len(bonuses) > slashBonusIndex && bonuses[slashBonusIndex] > 0
}

// dryCactus swaps the healthy cactus for its dry version and
// regrows it after cactusRegrow ticks (Waterskins dryCactus).
func (s *shared) dryCactus(cactus plugins.GameObject, dryID int) {
	objects := s.objectManager()
	if objects == nil {
		return
	}
	dry := game.NewGameObject(dryID, cactus.Location(), cactus.Type(), cactus.Face(), privateAreaOf(cactus))
	objects.Deregister(cactus, true)
	objects.Register(dry, true)
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(cactusRegrow, func(int64) bool {
			if current := objects.Get(dryID, dry.Location()); current != nil {
				objects.Deregister(current, true)
			}
			objects.Register(cactus, true)
			return true
		}))
	}
}

// finishCut is the cut landing a tick after arrival: anim,
// sound, the cactus dries whatever the outcome, then the roll
// (Waterskins finishCut).
func (s *shared) finishCut(player *game.Player, cactus plugins.GameObject, dryID, animation int) {
	player.PerformAnimation(animation, 0)
	game.SendSoundEffect(player, cutSound, 1, 15, 1)
	s.dryCactus(cactus, dryID)
	skills := player.Skills()
	if s.rand() >= cutChance(skills.CurrentLevel(game.SkillWoodcutting)) {
		spam(player, "You fail to cut the cactus correctly and it gives no water this time.")
		return
	}
	skills.AddExperiences(game.SkillWoodcutting, cutSuccessXP)
	slot := emptiestSkinSlot(player)
	if slot < 0 {
		player.SendMessage("You have no empty waterskins to put the water in.")
		return
	}
	doses := dosesOf(player.Inventory().ItemAt(slot).ID())
	player.Inventory().SetItem(slot, game.NewItemWithMeta(waterskins[doses+1], 1, player.Inventory().Get(slot).Meta()))
	player.Inventory().RefreshItems()
	game.SendSoundEffect(player, fillSound, 1, 0, 1)
	spam(player, "You top up your skin with water from the cactus.")
	s.emitEvent("diary:task", DiaryTaskEvent{
		Player: player, Diary: "desert",
		Task: "cut-a-desert-cactus-open-to-fill-a-waterskin",
	})
}

func (s *shared) cutCactus(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Object == nil || e.Player == nil {
		return false
	}
	dryID, ok := fullCactusToDry[e.Object.ID()]
	if !ok {
		return false
	}
	player, object := e.Player, e.Object
	loc := object.Location()
	player.SetPositionToFace(&loc)
	knife := player.Inventory().Contains(knifeID)
	if !knife && !slashesWithWeapon(player) {
		player.SendMessage("You need a knife or other slashing weapon to cut the cactus...")
		return true
	}
	animation := weaponAnimation
	if knife {
		animation = knifeAnimation
	}
	at := player.Location()
	if tm := s.taskManager(); tm != nil {
		// Upstream keys the task to the player's index so
		// walking off cancels; Go checks the tile instead
		// (a same-tile click does not cancel — named gap).
		tm.Schedule(game.NewTask(1, func(int64) bool {
			if !player.IsRegistered() || player.Location() != at {
				return true
			}
			current := object
			if objects := s.objectManager(); objects != nil {
				current = objects.Get(object.ID(), object.Location())
			}
			if current != nil {
				s.finishCut(player, current, dryID, animation)
			}
			return true
		}))
	}
	return true
}

// pours maps a container of water to its empty version and the
// doses it pours into a waterskin (Wiki: Waterskin).
var pours = map[int]struct {
	empty int
	doses int
}{
	1929: {empty: 1925, doses: 4}, // bucket of water -> bucket
	1921: {empty: 1923, doses: 3}, // bowl of water -> bowl
	1937: {empty: 1935, doses: 2}, // jug of water -> jug
	227:  {empty: 229, doses: 1},  // vial of water -> vial
}

// pourIntoSkin pours a container of water into a waterskin
// that isn't full, either item order (Waterskins pourIntoSkin).
func (s *shared) pourIntoSkin(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil {
		return
	}
	usedIsSkin := dosesOf(e.UsedItemID) >= 0
	skinID, containerID := e.UsedWithItemID, e.UsedItemID
	skinSlot, containerSlot := e.UsedWithItemSlot, e.UsedItemSlot
	if usedIsSkin {
		skinID, containerID = e.UsedItemID, e.UsedWithItemID
		skinSlot, containerSlot = e.UsedItemSlot, e.UsedWithItemSlot
	}
	pour, ok := pours[containerID]
	doses := dosesOf(skinID)
	if !ok || doses < 0 || doses >= len(waterskins)-1 {
		return
	}
	e.Handled = true
	filled := doses + pour.doses
	if filled > len(waterskins)-1 {
		filled = len(waterskins) - 1
	}
	// Each keeps its own meta, so a preset skin or
	// container stays preset.
	skinMeta := e.Player.Inventory().Get(skinSlot).Meta()
	containerMeta := e.Player.Inventory().Get(containerSlot).Meta()
	e.Player.Inventory().SetItem(skinSlot, game.NewItemWithMeta(waterskins[filled], 1, skinMeta))
	e.Player.Inventory().SetItem(containerSlot, game.NewItemWithMeta(pour.empty, 1, containerMeta))
	e.Player.Inventory().RefreshItems()
	game.SendSoundEffect(e.Player, fillSound, 1, 0, 1)
	e.Player.SendMessage("You fill the waterskin.")
}

// WaterskinsPlugin is the registered Waterskins plugin value.
var WaterskinsPlugin = plugins.Plugin{
	Name:        "Waterskins",
	Description: "Lets players fill waterskins from a Kharidian cactus or by pouring in a bucket, bowl, jug or vial of water, for desert heat.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.OnObjectInteractionNamed("Kharidian cactus (Healthy)", map[string]plugins.ObjectInteractionHandler{
			"Cut": instance.cutCactus,
		})
		api.OnItemOnItem(instance.pourIntoSkin, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	},
}

// ---- Desert heat ----

const (
	heatIntervalVarbit = 13137 // buff_bar_desert_heat_timer_iteration
	drinkAnimation     = 829   // human_eat
	drinkSound         = 2401
	chocIceID          = 6794
	chocIceHeal        = 7
	desertAmulet4ID    = 13136
	heatBaseTicks      = 150
	heatMinDamage      = 1
	heatMaxDamage      = 10
)

// heatBox is an inclusive [minX, maxX, minY, maxY, minPlane,
// maxPlane] box (desert-heat.json heat.boxes, transcribed).
type heatBox struct{ minX, maxX, minY, maxY, minPlane, maxPlane int }

var heatBoxes = []heatBox{
	{3136, 3519, 2688, 3115, 0, 0},
	{3330, 3519, 3116, 3116, 0, 0},
	{3136, 3231, 3116, 3132, 0, 0},
	{3352, 3382, 2824, 2854, 1, 3},
	{3036, 3052, 4690, 4702, 2, 3},
}

// townBoxes are the shaded towns inside the heat, plane 0
// (desert-heat.json towns.boxes, transcribed).
var townBoxes = []heatBox{
	{3398, 3452, 2875, 2942, 0, 0}, // Nardah
	{3330, 3380, 2958, 3010, 0, 0}, // Pollnivneach
	{3274, 3324, 2748, 2806, 0, 0}, // Sophanem
	{3196, 3262, 2742, 2806, 0, 0}, // Menaphos
	{3136, 3194, 2805, 2880, 0, 0}, // Ruins of Unkah
	{3160, 3190, 3020, 3055, 0, 0}, // Bedabin Camp
}

func inBox(box heatBox, x, y int) bool {
	return x >= box.minX && x <= box.maxX && y >= box.minY && y <= box.maxY
}

// inHeat reports whether the heat reaches this tile: inside
// the desert's boxes, outside its towns (DesertHeat inHeat).
func inHeat(loc game.Location) bool {
	heated := false
	for _, box := range heatBoxes {
		if inBox(box, loc.X, loc.Y) && loc.Z >= box.minPlane && loc.Z <= box.maxPlane {
			heated = true
			break
		}
	}
	if !heated {
		return false
	}
	if loc.Z != 0 {
		return true
	}
	for _, box := range townBoxes {
		if inBox(box, loc.X, loc.Y) {
			return false
		}
	}
	return true
}

// heatSquares is every 64x64 map square holding some heat.
var heatSquares = func() map[[2]int]bool {
	squares := map[[2]int]bool{}
	for _, box := range heatBoxes {
		for x := box.minX >> 6; x <= box.maxX>>6; x++ {
			for y := box.minY >> 6; y <= box.maxY>>6; y++ {
				squares[[2]int{x, y}] = true
			}
		}
	}
	return squares
}()

// armourSlots: ticks taken off for a worn item of this cache
// category in this slot (desert-heat.json armour, transcribed;
// Mod Ash: hat 10, torso 40, legs 30, hands 10, shield 10,
// boots 10).
var armourSlots = []struct {
	slot, category, ticks int
}{
	{game.HeadSlot, 2, 10},
	{game.BodySlot, 7, 40},
	{game.LegSlot, 8, 30},
	{game.HandsSlot, 16, 10},
	{game.ShieldSlot, 18, 10},
	{game.FeetSlot, 17, 10},
}

// resistantItems: ticks added by a worn item of this name;
// such an item never counts as armour (desert-heat.json
// resistant.items, transcribed).
var resistantItems = map[string]int{
	"Circlet of water":             20,
	"Circlet of water (uncharged)": 20,
	"Fez":                          20,
	"Desert top":                   20,
	"Desert robes":                 20,
	"Desert legs":                  20,
	"Desert disguise":              20,
	"Desert shirt":                 20,
	"Desert robe":                  20,
	"Desert boots":                 10,
	"Slave shirt":                  10,
	"Slave robe":                   10,
	"Slave boots":                  5,
	"Robe of Elidinis":             20,
	"Menaphite purple hat":         20,
	"Menaphite purple top":         20,
	"Menaphite purple robe":        20,
	"Menaphite purple kilt":        20,
	"Menaphite red hat":            20,
	"Menaphite red top":            20,
	"Menaphite red robe":           20,
	"Menaphite red kilt":           20,
	"Prospector helmet":            10,
	"Prospector jacket":            20,
	"Prospector legs":              20,
	"Prospector boots":             10,
	"Golden prospector helmet":     10,
	"Golden prospector jacket":     20,
	"Golden prospector legs":       20,
	"Golden prospector boots":      10,
}

// heatInterval is the timer length in ticks: base 150, less
// armour worn, plus heat-resistant clothing (DesertHeat
// heatInterval).
func heatInterval(player *game.Player) int {
	ticks := heatBaseTicks
	if player.Equipment() == nil {
		return ticks
	}
	categories, _ := player.ItemDefinitions().(game.ItemCategorySource)
	for _, armour := range armourSlots {
		id := player.Equipment().ItemAt(armour.slot).ID()
		if id <= 0 {
			continue
		}
		if bonus, ok := resistantItems[player.ItemName(id)]; ok {
			ticks += bonus
		} else if categories != nil && categories.ItemCategory(id) == armour.category {
			ticks -= armour.ticks
		}
	}
	return ticks
}

func (s *shared) startTimer(player *game.Player) {
	interval := heatInterval(player)
	s.timers[player] = interval
	if s.sentInterval[player] != interval {
		s.sentInterval[player] = interval
		game.SendVarbit(player, heatIntervalVarbit, interval)
	}
}

// heatBusy: the heat holds off while a dialogue box or an
// interruptible interface is open (DesertHeat busy).
func heatBusy(player *game.Player) bool {
	if player.Busy() {
		return true
	}
	if dm := player.GetDialogueManager(); dm != nil && dm.IsActive() {
		return true
	}
	return player.HasInterruptibleInterface()
}

// drinkWaterskin drinks from the emptiest waterskin that
// still holds water (DesertHeat drinkWaterskin).
func drinkWaterskin(player *game.Player) bool {
	for doses := 1; doses < len(waterskins); doses++ {
		slot := player.Inventory().GetSlotForItemID(waterskins[doses])
		if slot < 0 {
			continue
		}
		player.Inventory().SetItem(slot, game.NewItem(waterskins[doses-1], 1))
		player.Inventory().RefreshItems()
		spam(player, "You take a drink of water.")
		player.PerformAnimation(drinkAnimation, 0)
		game.SendSoundEffect(player, drinkSound, 1, 0, 1)
		return true
	}
	return false
}

// eatChocIce eats a choc-ice, healing 7, when there are no
// waterskins (DesertHeat eatChocIce).
func eatChocIce(player *game.Player) bool {
	if !player.Inventory().Contains(chocIceID) {
		return false
	}
	player.Inventory().DeleteNumber(chocIceID, 1)
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillHitpoints)
	healed := current + chocIceHeal
	if max := skills.MaxLevel(game.SkillHitpoints); healed > max {
		healed = max
	}
	if healed < current {
		healed = current
	}
	skills.SetCurrentLevel(game.SkillHitpoints, healed, true)
	spam(player, "You eat a choc ice.")
	player.PerformAnimation(drinkAnimation, 0)
	return true
}

func (s *shared) thirst(player *game.Player) {
	player.SendMessage("You should get a waterskin for any travelling in the desert.")
	spam(player, "You start dying of thirst while you're in the desert.")
	damage := heatMinDamage + int(s.rand()*float64(heatMaxDamage-heatMinDamage+1))
	if combat := player.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	}
}

// ProtectRequest is the "desert-heat:protect" query payload:
// a charged circlet of water sets Protected (CircletOfWater
// protect, unported — unanswered reads unprotected).
type ProtectRequest struct {
	Player    *game.Player
	Protected bool
}

func (s *shared) strike(player *game.Player) {
	if player.Equipment() != nil && player.Equipment().Contains(desertAmulet4ID) {
		return
	}
	request := &ProtectRequest{Player: player}
	s.emitEvent("desert-heat:protect", request)
	if request.Protected || drinkWaterskin(player) || eatChocIce(player) {
		return
	}
	s.thirst(player)
}

// heatTick visits only the players near heat (DesertHeat
// heatTick).
func (s *shared) heatTick() {
	for player := range s.nearHeat {
		if !player.IsRegistered() || !inHeat(player.Location()) {
			delete(s.timers, player)
			continue
		}
		left, ok := s.timers[player]
		if !ok {
			s.startTimer(player)
			continue
		}
		if left > 1 {
			s.timers[player] = left - 1
			continue
		}
		s.timers[player] = 0
		if heatBusy(player) || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			continue
		}
		s.strike(player)
		s.startTimer(player)
	}
}

// ensureTask schedules the 1-tick DesertHeat task once
// (upstream onServerStartup startTicking; also retried from
// followHeat until a task manager exists).
func (s *shared) ensureTask() {
	if s.taskStarted {
		return
	}
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(int64) bool {
		s.heatTick()
		return false
	})
	task.Name = "DesertHeatTask"
	tm.Schedule(task)
	s.taskStarted = true
}

// followHeat tracks whether the player stands in a map square
// that holds some heat (DesertHeat followHeat).
func (s *shared) followHeat(player *game.Player) {
	if player == nil {
		return
	}
	loc := player.Location()
	if heatSquares[[2]int{loc.X >> 6, loc.Y >> 6}] {
		s.nearHeat[player] = true
		s.ensureTask()
	} else {
		delete(s.nearHeat, player)
		delete(s.timers, player)
	}
}

// advanceTime is the agent:advance-time test hook: brings the
// next strike closer (DesertHeat advanceTime). The payload is
// farming's AdvanceTimeRequest, read by reflection (the
// hunter precedent, no import cycle).
func (s *shared) advanceTime(payload any) {
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return
	}
	playerField := value.FieldByName("Player")
	msField := value.FieldByName("Ms")
	if !playerField.IsValid() || !msField.IsValid() {
		return
	}
	player, _ := playerField.Interface().(*game.Player)
	if player == nil {
		return
	}
	left, ok := s.timers[player]
	if !ok {
		return
	}
	left -= int(msField.Int() / 600)
	if left < 1 {
		left = 1
	}
	s.timers[player] = left
	if handled := value.FieldByName("HandledBy"); handled.IsValid() && handled.CanSet() {
		handled.Set(reflect.Append(handled, reflect.ValueOf("DesertHeat")))
	}
}

// DesertHeatPlugin is the registered DesertHeat plugin value.
var DesertHeatPlugin = plugins.Plugin{
	Name:        "DesertHeat",
	Description: "Kharidian Desert heat: a timer that hurts players outside the towns unless a waterskin, Desert amulet 4, circlet of water or choc-ice helps.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { instance.ensureTask() })
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { instance.followHeat(e.Player) })
		api.OnPlayerMapSquareChange(func(e *plugins.PlayerMapSquareChangeEvent) { instance.followHeat(e.Player) })
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			delete(instance.nearHeat, e.Player)
			delete(instance.timers, e.Player)
			delete(instance.sentInterval, e.Player)
		})
		api.OnCustomEvent("agent:advance-time", instance.advanceTime)
	},
}

// ---- Water sources ----

const (
	fillAnimation   = 832 // human_pickuptable
	fillSoundID     = 2609
	wellFillSoundID = 2615
)

// waterSources maps a loc name (lowercase) to the words after
// "You fill the <container>"; "" is a pump's bare message.
var waterSources = map[string]string{
	"fountain":       "from the fountain",
	"sink":           "from the sink",
	"gold sink":      "from the sink",
	"well":           "from the well",
	"tap":            "from the tap",
	"water barrel":   "from the water barrel",
	"water pump":     "",
	"waterpump":      "",
	"pump and drain": "",
	"pump and tub":   "",
}

type container struct {
	filled int
	noun   string
}

// filledByEmpty maps an empty container to its filled version
// (WaterSources defineContainers). A water source refills a
// waterskin to four doses, whatever it held.
var filledByEmpty = map[int]container{
	1935: {filled: 1937, noun: "jug"},
	229:  {filled: 227, noun: "vial"},
	1925: {filled: 1929, noun: "bucket"},
	1923: {filled: 1921, noun: "bowl"},
	1980: {filled: 4458, noun: "cup"},
	6667: {filled: 6668, noun: "fishbowl"},
	7688: {filled: 7690, noun: "kettle"},
	1831: {filled: 1823, noun: "waterskin"},
	1829: {filled: 1823, noun: "waterskin"},
	1827: {filled: 1823, noun: "waterskin"},
	1825: {filled: 1823, noun: "waterskin"},
}

// WaterFilledEvent is the "water-source:filled" payload.
type WaterFilledEvent struct {
	Player   *game.Player
	ObjectID int
	Name     string
	ItemID   int
	FilledID int
	Location game.Location
}

// fillOne swaps the first empty container for a full one;
// false once none are left (WaterSources fillOne). The filled
// container keeps the empty one's meta.
func fillOne(player *game.Player, emptyID int, c container, sound int) bool {
	slot := player.Inventory().GetSlotForItemID(emptyID)
	if slot < 0 {
		return false
	}
	meta := player.Inventory().ItemAt(slot).Meta()
	player.Inventory().SetItem(slot, game.NewItemWithMeta(c.filled, 1, meta))
	player.Inventory().RefreshItems()
	player.PerformAnimation(fillAnimation, 0)
	game.SendSoundEffect(player, sound, 1, 0, 1)
	return true
}

func (s *shared) fillFromWaterSource(e *plugins.ItemOnObjectEvent) {
	if e == nil || e.Player == nil {
		return
	}
	c, ok := filledByEmpty[e.ItemID]
	if !ok {
		return
	}
	name := ""
	if s.api != nil {
		if def := s.api.ObjectDefinition(e.ObjectID, e.Player); def != nil {
			name = strings.ToLower(def.Name())
		}
	}
	from, ok := waterSources[name]
	if !ok {
		return
	}
	e.Handled = true
	player := e.Player
	sound := fillSoundID
	if name == "well" {
		sound = wellFillSoundID
	}
	if !fillOne(player, e.ItemID, c, sound) {
		return
	}
	if from != "" {
		spam(player, "You fill the "+c.noun+" "+from+".")
	} else {
		spam(player, "You fill the "+c.noun+".")
	}
	s.emitEvent("water-source:filled", WaterFilledEvent{
		Player: player, ObjectID: e.ObjectID, Name: name,
		ItemID: e.ItemID, FilledID: c.filled, Location: e.Location,
	})
	// One fill per tick until none are left or the player
	// moves. Upstream keys the task to the player's index so
	// another click also cancels; Go checks the tile (named
	// gap).
	at := player.Location()
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(1, func(int64) bool {
			if !player.IsRegistered() || player.Location() != at {
				return true
			}
			return !fillOne(player, e.ItemID, c, sound)
		}))
	}
}

// WaterSourcesPlugin is the registered WaterSources plugin
// value. The Fallback filter runs it after quest/minigame
// handlers for one particular source, matching upstream's
// plugins/world load order.
var WaterSourcesPlugin = plugins.Plugin{
	Name:        "WaterSources",
	Description: "Using an empty jug, vial, bucket, bowl, cup, fishbowl or waterskin on a fountain, sink, well, pump or tap fills them one per tick.",
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.OnItemOnObject(instance.fillFromWaterSource, &plugins.ItemUseFilter{
			Noted: plugins.BoolPtr(false), Fallback: true,
		})
	},
}

func init() {
	plugins.Register(WaterskinsPlugin)
	plugins.Register(DesertHeatPlugin)
	plugins.Register(WaterSourcesPlugin)
}
