package smallbatch

// Phase 188 world: TableItems, Wyson, WineOfZamorak,
// DairyCow, BerryBushes, NoteExchange, RejuvenationPool,
// MithrilSeeds, HoopSnake, Pennant. See batch188.go
// header for named gaps.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// --- TableItems -----------------------------------------------------------

const (
	tableInventoryInterfaceID = 149
	tableDespawnTicks         = 1000
)

var tableExclusions188 = []string{
	"charred remains of a table", "table blockade", "table hotspot",
	"table parts", "table saw", "table space",
}

var TableItemsPlugin = plugins.Plugin{
	Name:        "TableItems",
	Description: "Lets a tradeable, droppable item be put on a table, one at a time, where it sits for ten minutes.",
	Register: func(api *plugins.Api) {
		instance.remember("TableItems", api)
		api.OnItemOnObject(placeOnTable188, &plugins.ItemUseFilter{Fallback: true})
	},
}

func isTable188(name string) bool {
	lower := strings.ToLower(name)
	for _, excluded := range tableExclusions188 {
		if lower == excluded {
			return false
		}
	}
	for _, word := range strings.FieldsFunc(lower, func(r rune) bool {
		return r < 'a' || r > 'z'
	}) {
		if word == "table" {
			return true
		}
	}
	return false
}

func placeOnTable188(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	api := instance.apis["TableItems"]
	if api == nil {
		return
	}
	def := api.ObjectDefinition(event.ObjectID, p)
	if def == nil || !isTable188(def.Name()) {
		return
	}
	defs := p.ItemDefinitions()
	inv := p.Inventory()
	if defs == nil || inv == nil {
		return
	}
	current := inv.ItemAt(event.ItemSlot)
	if current.ID() != event.ItemID || current.Amount() < 1 {
		return
	}
	if !current.IsTradeable(defs) || !current.IsDropable(defs) {
		return
	}
	event.Handled = true
	loc := event.Location
	if event.Object != nil {
		loc = event.Object.Location()
	}
	manager := api.GetItemOnGroundManager()
	if manager != nil {
		for _, ground := range manager.Items() {
			if ground.Position == loc && !ground.PendingRemoval {
				p.SendMessage("There is already an item on the table.")
				return
			}
		}
	}
	before := current.Amount()
	policy := &plugins.ItemDropEvent{
		Player: p, InterfaceID: tableInventoryInterfaceID, Item: current,
		ItemID: current.ID(), Slot: event.ItemSlot, DropToGround: true,
	}
	api.EmitItemDropPolicy(policy)
	after := inv.ItemAt(event.ItemSlot)
	if policy.Handled || !policy.DropToGround || after.ID() != current.ID() {
		if after.ID() == current.ID() && after.Amount() < before {
			placed := current.Clone()
			placed.SetAmount(1)
			instance.emit("TableItems", game.ItemDiscardedEventName,
				&game.ItemDiscardedEvent{Player: p, Item: placed})
		}
		return
	}
	placed := current.Clone()
	placed.SetAmount(1)
	inv.DeleteAtSlot(event.ItemSlot, 1, true)
	if manager != nil {
		ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username, loc,
			placed.ID(), 1, metaMap188(placed), true, -1, false, nil)
		ground.SetDespawnDelay(tableDespawnTicks)
		manager.Register(ground)
	}
	instance.emit("TableItems", game.ItemDiscardedEventName,
		&game.ItemDiscardedEvent{Player: p, Item: placed})
}

func metaMap188(item game.Item) map[string]any {
	raw := item.Meta()
	if len(raw) == 0 {
		return nil
	}
	out := map[string]any{}
	for key, value := range raw {
		out[key] = value
	}
	return out
}

// --- Wyson ----------------------------------------------------------------

const (
	wysonNPCID           = 5422 // WYSON_THE_GARDENER
	woadLeafID           = 1793
	moleClawID           = 7416
	moleSkinID           = 7418
	immaculateMoleSkinID = 33382
	seedNestID           = 22800
	ringNestID           = 5074
	emptyNestID          = 5075
	coinsID188           = 995
)

var wysonReceivePrices = map[string][2]int{"bywQsQ": {15, 1}, "F6m-S9": {20, 2}}
var wysonTradeSteps = map[string]bool{"T0rsOq": true, "XwNH58": true}
var wysonCoinConditions = map[string]int{
	"If the player has at least 15 coins:": 15,
	"If the player doesn't have 15 coins:": -15,
	"If the player has at least 20 coins:": 20,
	"If the player doesn't have 20 coins:": -20,
}

var WysonPlugin = plugins.Plugin{
	Name:        "Wyson",
	Description: "Wyson the gardener sells woad leaves and, on members worlds, trades mole parts for bird nests.",
	Register: func(api *plugins.Api) {
		instance.remember("Wyson", api)
		api.OnNpcDialogueVariant(wysonVariant188)
		api.OnNpcDialogueCondition(wysonCondition188)
		api.OnCustomEvent("npc-dialogue:action", wysonAction188)
	},
}

func isWyson188(npcID int, page string) bool {
	return npcID == wysonNPCID && page == "Wyson the gardener"
}

func wysonVariant188(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	page := ""
	for _, entry := range ctx.Pages {
		if entry.Page == "Wyson the gardener" {
			page = entry.Page
		}
	}
	if !isWyson188(ctx.NpcID, page) {
		return nil
	}
	api := instance.apis["Wyson"]
	if api == nil || !api.MembersWorld() {
		return nil
	}
	inv := ctx.Player.Inventory()
	if inv == nil {
		return nil
	}
	if inv.GetAmount(immaculateMoleSkinID) > 0 {
		return plugins.DialogueVariant("standard-dialogue-talking-to-wyson-with-immaculate-mole-skin-in-inventory")
	}
	if inv.GetAmount(moleClawID)+inv.GetAmount(moleSkinID) > 0 {
		return plugins.DialogueVariant("standard-dialogue-talking-to-wyson-with-mole-parts-in-inventory")
	}
	return nil
}

func wysonCondition188(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	page := ""
	for _, entry := range event.Pages {
		if entry.Page == "Wyson the gardener" {
			page = entry.Page
		}
	}
	if !isWyson188(event.NpcID, page) {
		return nil
	}
	threshold, known := wysonCoinConditions[event.Text]
	if !known || event.Player.Inventory() == nil {
		return nil
	}
	coins := event.Player.Inventory().GetAmount(coinsID188)
	answer := coins < -threshold
	if threshold > 0 {
		answer = coins >= threshold
	}
	return &answer
}

func wysonAction188(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	page := ""
	for _, entry := range event.Pages {
		if entry.Page == "Wyson the gardener" {
			page = entry.Page
		}
	}
	if !isWyson188(event.NPCID, page) {
		return
	}
	p := event.Player
	if sale, known := wysonReceivePrices[event.StepID]; known {
		price, leaves := sale[0], sale[1]
		event.Handled = true
		if p.Inventory().GetAmount(coinsID188) < price {
			event.Steps = []definition.DialogueStep{
				{PlayerText: "I don't have enough coins to buy the leaves. I'll come back later.", HasPlayer: true},
				{Type: "end"},
			}
			return
		}
		p.Inventory().DeleteNumber(coinsID188, price)
		before := p.Inventory().GetAmount(woadLeafID)
		p.Inventory().Adds(woadLeafID, leaves)
		given := p.Inventory().GetAmount(woadLeafID) - before
		if given != leaves {
			if given > 0 {
				p.Inventory().DeleteNumber(woadLeafID, given)
			}
			p.Inventory().Adds(coinsID188, price)
			p.SendMessage("You don't have enough inventory space.")
			event.End = true
		}
		return
	}
	if wysonTradeSteps[event.StepID] {
		event.Handled = true
		api := instance.apis["Wyson"]
		if api == nil || !api.MembersWorld() {
			p.SendMessage("To use this item please login to a members' world.")
			event.End = true
			return
		}
		tradeMoleParts188(p)
	}
}

func wysonNestRoll188() int {
	roll := randFloat188() * 100
	switch {
	case roll < 72:
		return seedNestID
	case roll < 92:
		return ringNestID
	default:
		return emptyNestID
	}
}

func tradeMoleParts188(p *game.Player) {
	inv := p.Inventory()
	partSlots, immaculateSlots := 0, 0
	for _, item := range inv.Items() {
		switch item.ID() {
		case moleClawID, moleSkinID:
			partSlots++
		case immaculateMoleSkinID:
			immaculateSlots++
		}
	}
	traded := immaculateSlots
	if most := inv.GetFreeSlots() / 4; traded > most {
		traded = most
	}
	if traded < 0 {
		traded = 0
	}
	if partSlots > 0 {
		inv.DeleteNumber(moleClawID, inv.GetAmount(moleClawID))
		inv.DeleteNumber(moleSkinID, inv.GetAmount(moleSkinID))
	}
	if traded > 0 {
		inv.DeleteNumber(immaculateMoleSkinID, traded)
	}
	for n := 0; n < partSlots+traded*5; n++ {
		inv.Adds(wysonNestRoll188(), 1)
	}
	refresh188(p)
	if traded < immaculateSlots {
		p.SendMessage("You don't have enough inventory space to trade all of your immaculate mole skins.")
	}
}

// --- WineOfZamorak ----------------------------------------------------------

const (
	wineOfZamorakID      = 245
	wineOfZamorakNotedID = 23489
	wineGuardRange       = 12
)

type wineSpawn struct {
	tile          game.Location
	itemID        int
	punishTake    bool
	punishGrab    bool
	handGuards    bool // take allowed only when guards dead
	handNever     bool
	noted         bool
	robesCalmGrab bool
}

var wineSpawns188 = []wineSpawn{
	{game.Location{X: 2930, Y: 3515}, wineOfZamorakID, true, true, true, false, false, false},
	{game.Location{X: 2938, Y: 3517, Z: 1}, wineOfZamorakID, true, true, true, false, false, true},
	{game.Location{X: 2950, Y: 3824}, wineOfZamorakID, false, true, false, true, true, false},
	{game.Location{X: 3018, Y: 10353}, wineOfZamorakNotedID, false, false, false, true, true, false},
}

var WineOfZamorakPlugin = plugins.Plugin{
	Name:        "WineOfZamorak",
	Description: "Wine of Zamorak spawns: stealing one drains stats and provokes the Monks of Zamorak; noted wine after Wilderness Hard.",
	Register: func(api *plugins.Api) {
		instance.remember("WineOfZamorak", api)
		api.OnGroundItemPickup(takeWine188)
		api.OnCustomEvent("magic:telekinetic-grab-cast", grabWine188)
		api.OnCustomEvent("ground-items:reward", noteWine188)
	},
}

func wineSpawnFor188(ground *game.ItemOnGround) (wineSpawn, bool) {
	if ground == nil || !ground.StaticSpawn {
		return wineSpawn{}, false
	}
	for _, spawn := range wineSpawns188 {
		if spawn.tile == ground.Position && spawn.itemID == ground.ItemID {
			return spawn, true
		}
	}
	return wineSpawn{}, false
}

func wineGuards188(p *game.Player, spawn wineSpawn) []*game.NPC {
	var guards []*game.NPC
	for _, npc := range worldNPCs189(instance.apis["WineOfZamorak"], p) {
		loc := npc.Location()
		if loc.Z != spawn.tile.Z || npc.CurrentHitpoints() <= 0 || npc.Dying {
			continue
		}
		if abs188(loc.X-spawn.tile.X) > wineGuardRange || abs188(loc.Y-spawn.tile.Y) > wineGuardRange {
			continue
		}
		if npcName188(npc) == "Monk of Zamorak" {
			guards = append(guards, npc)
		}
	}
	return guards
}

func npcName188(npc *game.NPC) string {
	if cacheDefs != nil {
		if def := cacheDefs.GetNpc(npc.ID); def != nil {
			return def.Name
		}
	}
	return ""
}

func punishWine188(p *game.Player) {
	p.SendMessage("STOP STEALING MY WINE! GAH!")
	p.PerformGraphic(78, 0, 0)
	game.SendSoundEffect(p, 229, 1, 0, 255)
	for _, skill := range []int{game.SkillAttack, game.SkillDefence, game.SkillStrength,
		game.SkillRanged, game.SkillPrayer, game.SkillMagic} {
		current := p.Skills().CurrentLevel(skill)
		p.Skills().DecreaseCurrentLevel(skill, current/20+1, 0)
	}
	hit := p.Skills().MaxLevel(game.SkillHitpoints)/20 + 1
	api := instance.apis["WineOfZamorak"]
	land := func() {
		if p.IsRegistered() && p.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
			p.GetCombat().HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(hit, game.HitMaskRed)})
		}
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool { land(); return true }))
	} else {
		land()
	}
}

func provokeWineGuards188(p *game.Player, guards []*game.NPC) {
	for _, guard := range guards {
		if guard.GetCombat().Target() != &p.Mobile {
			guard.GetCombat().Attack(&p.Mobile)
		}
	}
}

var winePendingTakes sync.Map // *game.Player -> bool

func takeWine188(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	spawn, ok := wineSpawnFor188(event.GroundItem)
	if !ok {
		return
	}
	event.Handled = true
	p := event.Player
	if _, pending := winePendingTakes.LoadOrStore(p, true); pending {
		return
	}
	guards := wineGuards188(p, spawn)
	allowed := !spawn.handNever && (!spawn.handGuards || len(guards) == 0)
	if spawn.punishTake {
		punishWine188(p)
		provokeWineGuards188(p, guards)
	}
	if !allowed {
		winePendingTakes.Delete(p)
		return
	}
	api := instance.apis["WineOfZamorak"]
	ground := event.GroundItem
	tile := p.Location()
	collect := func() {
		winePendingTakes.Delete(p)
		if p.Location() != tile || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			return
		}
		if p.Inventory().GetAddableAmount(game.NewItem(ground.ItemID, ground.Amount)) < ground.Amount {
			p.Inventory().Full()
			return
		}
		if api != nil {
			if manager := api.GetItemOnGroundManager(); manager != nil {
				manager.Deregister(ground)
			}
		}
		p.Inventory().Adds(ground.ItemID, ground.Amount)
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool { collect(); return true }))
	} else {
		collect()
	}
}

func wineRobes188(p *game.Player) bool {
	body := p.ItemName(wornID(p, game.BodySlot))
	legs := p.ItemName(wornID(p, game.LegSlot))
	top := body == "Zamorak monk top" || body == "Zamorak robe top"
	bottom := legs == "Zamorak monk bottom" || legs == "Zamorak robe legs"
	return top && bottom
}

func grabWine188(payload any) {
	// Typed emitter payload (Phase 189 gap fix); the map
	// form stays for tests/callers that ask by map.
	var p *game.Player
	var ground *game.ItemOnGround
	switch request := payload.(type) {
	case *listeners.TelekineticGrabCastEvent:
		if request == nil {
			return
		}
		p, ground = request.Player, request.GroundItem
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		ground, _ = request["groundItem"].(*game.ItemOnGround)
	default:
		return
	}
	if p == nil {
		return
	}
	spawn, known := wineSpawnFor188(ground)
	if !known || !spawn.punishGrab {
		return
	}
	if spawn.robesCalmGrab && wineRobes188(p) {
		return
	}
	punishWine188(p)
	provokeWineGuards188(p, wineGuards188(p, spawn))
}

func noteWine188(payload any) {
	// Typed emitter payload (Phase 189 gap fix); the map
	// form stays for tests/callers that ask by map.
	var p *game.Player
	var ground *game.ItemOnGround
	setNoted := func() {}
	switch request := payload.(type) {
	case *listeners.GroundItemsRewardEvent:
		if request == nil {
			return
		}
		p, ground = request.Player, request.GroundItem
		setNoted = func() { request.Noted = true }
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		ground, _ = request["groundItem"].(*game.ItemOnGround)
		setNoted = func() { request["noted"] = true }
	default:
		return
	}
	if p == nil {
		return
	}
	spawn, known := wineSpawnFor188(ground)
	if !known || !spawn.noted {
		return
	}
	query := map[string]any{"player": p, "diary": "wilderness", "tier": "hard", "complete": false}
	instance.emit("WineOfZamorak", "diary:is-complete", query)
	if complete, _ := query["complete"].(bool); complete {
		setNoted()
	}
}

// --- DairyCow ---------------------------------------------------------------

const (
	bucketID188       = 1925
	bucketOfMilkID    = 1927
	cowbellAmuletID   = 33103
	cowbellAmulet2ID  = 33104
	cowbellsID        = 10593
	milkAnimation     = 2305
	stealCowbellAnim  = 881
	cowbellThievingXP = 16
)

var DairyCowPlugin = plugins.Plugin{
	Name:        "DairyCow",
	Description: "Dairy cows: Milk fills a bucket (faster with a cowbell amulet), Steal-cowbell after Cold War, bottomless bucket support.",
	Register: func(api *plugins.Api) {
		instance.remember("DairyCow", api)
		for _, name := range []string{"Dairy cow", "Dairy Cow"} {
			api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
				"Milk":          milkCow188,
				"Steal-cowbell": stealCowbell188,
			})
			noted := false
			api.OnItemOnObjectNamed("Bucket", name, bucketOnCow188,
				&plugins.ItemUseFilter{Noted: &noted})
			api.OnItemOnObjectNamed("Bottomless milk bucket", name, bottomlessOnCow188,
				&plugins.ItemUseFilter{Noted: &noted})
			api.OnItemOnObjectNamed("Bottomless milk bucket (empty)", name, bottomlessOnCow188,
				&plugins.ItemUseFilter{Noted: &noted})
		}
		api.OnCustomEvent("player:interaction-cleared", stopMilking188)
	},
}

var milking188 sync.Map // *game.Player -> *int token

func milkTicks188(p *game.Player) int {
	amulet := wornID(p, game.AmuletSlot)
	if amulet == cowbellAmuletID || amulet == cowbellAmulet2ID {
		return 6
	}
	return 7
}

func milkCow188(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.Player.Inventory().GetAmount(bucketID188) <= 0 {
		return bottomlessMilk188(event.Player, event.Location)
	}
	startMilking188(event.Player, event.Location)
	return true
}

func bucketOnCow188(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	startMilking188(event.Player, event.Location)
	return true
}

func bottomlessOnCow188(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return bottomlessMilk188(event.Player, event.Location)
}

func startMilking188(p *game.Player, cow game.Location) {
	token := new(int)
	milking188.Store(p, token)
	p.PerformAnimation(milkAnimation, 0)
	tile := p.Location()
	api := instance.apis["DairyCow"]
	finish := func() {
		if current, _ := milking188.Load(p); current != token {
			return
		}
		milking188.Delete(p)
		p.PerformAnimation(-1, 0)
		if p.Location() != tile || p.Inventory().GetAmount(bucketID188) <= 0 {
			return
		}
		p.Inventory().DeleteNumber(bucketID188, 1)
		p.Inventory().Adds(bucketOfMilkID, 1)
		p.SendTypedMessage(105, "You milk the cow.", "")
		_ = cow
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(milkTicks188(p), func(int64) bool {
			finish()
			return true
		}))
	} else {
		finish()
	}
}

func bottomlessMilk188(p *game.Player, cow game.Location) bool {
	query := map[string]any{"player": p, "bucket": nil, "full": false}
	instance.emit("DairyCow", "bottomless-milk:fillable", query)
	bucket, _ := query["bucket"].(game.Item)
	if bucket.ID() == 0 {
		if full, _ := query["full"].(bool); full {
			p.SendMessage("Your bottomless milk bucket, surprisingly, is full.")
		} else {
			p.SendMessage("You'll need an empty bucket to collect the milk.")
		}
		return true
	}
	token := new(int)
	milking188.Store(p, token)
	tile := p.Location()
	api := instance.apis["DairyCow"]
	var step func() bool
	step = func() bool {
		if current, _ := milking188.Load(p); current != token || p.Location() != tile {
			return true
		}
		add := map[string]any{"player": p, "bucket": bucket, "added": false, "full": false}
		instance.emit("DairyCow", "bottomless-milk:add-milk", add)
		added, _ := add["added"].(bool)
		full, _ := add["full"].(bool)
		if !added || full {
			milking188.Delete(p)
			return true
		}
		if api != nil && api.GetTaskManager() != nil {
			api.GetTaskManager().Schedule(game.NewTask(milkTicks188(p), func(int64) bool { return step() }))
		}
		return true
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(milkTicks188(p), func(int64) bool { return step() }))
	}
	_ = cow
	return true
}

func stopMilking188(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	if _, milking := milking188.LoadAndDelete(p); milking {
		p.PerformAnimation(-1, 0)
	}
}

func cowbellStealChance188(level int) float64 {
	chance := 0.5 + 0.28*float64(level-1)/98
	if chance > 0.78 {
		return 0.78
	}
	return chance
}

func stealCowbell188(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	query := map[string]any{"player": p, "key": "cold_war", "started": false}
	instance.emit("DairyCow", "quest:is-started", query)
	if started, _ := query["started"].(bool); !started {
		p.SendMessage("You need to have started Cold War to steal a cowbell.")
		return true
	}
	level := p.Skills().CurrentLevel(game.SkillThieving)
	if level < 15 {
		p.SendMessage("You need a Thieving level of at least 15 to do this.")
		return true
	}
	if !p.ClickDelayElapsed(1000) || p.GetTimers().Has(game.TimerKeyStun) {
		return true
	}
	if p.Inventory().IsFull() {
		p.Inventory().Full()
		return true
	}
	loc := event.Location
	p.SetPositionToFace(&loc)
	p.PerformAnimation(stealCowbellAnim, 0)
	api := instance.apis["DairyCow"]
	resolve := func() {
		if randFloat188() < cowbellStealChance188(level) {
			p.Inventory().Adds(cowbellsID, 1)
			p.Skills().AddExperiences(game.SkillThieving, cowbellThievingXP)
			p.SendMessage("You steal a cowbell.")
			return
		}
		p.SendMessage("You fail to steal a cowbell.")
		p.SendMessage("The cow kicks you and stuns you!")
		game.SendSound(p, game.SoundThievingStunned)
		p.PerformGraphic(245, 124, 0)
		game.StunTicks(&p.Mobile, 8, false, false)
		p.MovementQueue().Reset(true)
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(2, func(int64) bool { resolve(); return true }))
	} else {
		resolve()
	}
	return true
}

// --- BerryBushes --------------------------------------------------------------

const berryRegrowTicks = 200

type berryBush struct {
	stages []int // full .. empty
	itemID int
}

var berryBushes188 = []berryBush{
	{[]int{23628, 23629, 23630}, 1951},       // Redberry bush
	{[]int{23625, 23626, 23627, 33183}, 753}, // Cadava bush (+ full multiloc)
}

var BerryBushesPlugin = plugins.Plugin{
	Name:        "BerryBushes",
	Description: "Redberry and cadava bushes: Pick-from takes berries stage by stage and the bush regrows.",
	Register: func(api *plugins.Api) {
		instance.remember("BerryBushes", api)
		for _, name := range []string{"Redberry bush", "Cadava bush"} {
			api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
				"Pick-from": pickBerries188,
			})
		}
	},
}

func berryStage188(objectID int) (berryBush, int, bool) {
	for _, bush := range berryBushes188 {
		for stage, id := range bush.stages {
			if id == objectID {
				// The cadava multiloc is a full stage.
				if objectID == 33183 {
					return bush, 0, true
				}
				return bush, stage, true
			}
		}
	}
	return berryBush{}, 0, false
}

type berryState struct {
	original   plugins.GameObject
	current    plugins.GameObject
	generation int
}

var berryStates188 sync.Map  // tile key -> *berryState
var berryPicking188 sync.Map // tile key -> bool

func pickBerries188(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	bush, stage, known := berryStage188(event.ObjectID)
	if !known {
		return false
	}
	p := event.Player
	empty := stage == len(bush.stages)-1 && event.ObjectID != 33183
	if empty {
		p.SendMessage("There are no berries on this bush at the moment.")
		return true
	}
	if p.Inventory().IsFull() {
		p.SendMessage("Your inventory is too full to pick the berries from the bush.")
		return true
	}
	key := treeKey(event.Object.Location())
	if _, picking := berryPicking188.LoadOrStore(key, true); picking {
		return true
	}
	loc := event.Object.Location()
	p.SetPositionToFace(&loc)
	if cacheDefs != nil {
		if seq, ok, err := cacheDefs.GetSeqId("picking_low"); err == nil && ok {
			p.PerformAnimation(seq, 0)
		}
	}
	api := instance.apis["BerryBushes"]
	finish := func() {
		berryPicking188.Delete(key)
		if p.Inventory().IsFull() {
			p.SendMessage("Your inventory is too full to pick the berries from the bush.")
			return
		}
		p.Inventory().Adds(bush.itemID, 1)
		game.SendSound(p, game.SoundPick)
		nextStage := stage + 1
		if event.ObjectID == 33183 {
			nextStage = 1
		}
		nextID := bush.stages[nextStage]
		stateAny, _ := berryStates188.LoadOrStore(key, &berryState{original: event.Object})
		state := stateAny.(*berryState)
		state.generation++
		generation := state.generation
		state.current = replaceTree(api, event.Object, nextID)
		scheduleBerryRegrow188(api, key, state, bush, nextStage, generation)
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool { finish(); return true }))
	} else {
		finish()
	}
	return true
}

func scheduleBerryRegrow188(api *plugins.Api, key string, state *berryState, bush berryBush, stage, generation int) {
	if api == nil || api.GetTaskManager() == nil {
		return
	}
	api.GetTaskManager().Schedule(game.NewTask(berryRegrowTicks, func(int64) bool {
		currentAny, ok := berryStates188.Load(key)
		if !ok {
			return true
		}
		current := currentAny.(*berryState)
		if current.generation != generation {
			return true
		}
		if stage <= 0 {
			berryStates188.Delete(key)
			if objects := api.GetObjectManager(); objects != nil {
				objects.Deregister(current.current, true)
				objects.Register(current.original, true)
			}
			return true
		}
		previous := stage - 1
		current.current = replaceTree(api, current.current, bush.stages[previous])
		scheduleBerryRegrow188(api, key, current, bush, previous, generation)
		return true
	}))
}

// --- NoteExchange -------------------------------------------------------------

const (
	noteExchangeLastXAttr = "note-exchange:last-x"
	noteExchangeSound     = 2417
)

type noteMerchant struct {
	npcID       int
	name        string
	fee         int
	members     bool
	converts    string
	notAccepted string
	notBanknote string
	noCoins     string
	accepts     func(p *game.Player, unnotedID int) bool
	rememberX   bool
}

var virilisBones188 = map[string]bool{
	"Bones": true, "Bat bones": true, "Big bones": true, "Zogre bones": true,
	"Babydragon bones": true, "Wyrmling bones": true, "Dragon bones": true,
	"Lava dragon bones": true, "Wyvern bones": true, "Superior dragon bones": true,
	"Wyrm bones": true, "Drake bones": true, "Hydra bones": true,
	"Fayrg bones": true, "Raurg bones": true, "Ourg bones": true,
	"Strykewyrm bones": true, "Frost dragon bones": true, "Dagannoth bones": true,
	"Burnt bones": true,
}

func buryable188(p *game.Player, unnotedID int) bool {
	if cacheDefs != nil {
		if def := cacheDefs.GetItem(unnotedID); def != nil {
			for _, action := range def.InventoryActions {
				if action == "Bury" {
					return true
				}
			}
			return false
		}
	}
	return virilisBones188[p.ItemName(unnotedID)]
}

var noteMerchants188 = []noteMerchant{
	{npcID: 1614, name: "Phials", fee: 5},
	{npcID: 2133, name: "Tiles", fee: 5, members: true},
	{npcID: 2134, name: "Aisles", fee: 5, members: true},
	{npcID: 1615, name: "Banknote Exchange Merchant", fee: 5, members: true,
		converts: "The Banknote Exchange Merchant converts your banknotes."},
	{npcID: 15393, name: "Biles", fee: 5, members: true},
	{npcID: 7995, name: "Elder Chaos druid", fee: 50, rememberX: true,
		notAccepted: "I only exchange items that can be offered as a sacrifice to The Dark Lord's altar.",
		accepts:     buryable188},
	{npcID: 13346, name: "Virilis", fee: 10, members: true,
		notAccepted: "I only exchange bones that you can bless at Ralos' altar.",
		notBanknote: "I'm afraid I can only exchange bank notes for real items.",
		noCoins:     "I require {fee} coins for exchanging each banknote.",
		accepts: func(p *game.Player, unnotedID int) bool {
			return virilisBones188[p.ItemName(unnotedID)]
		}},
}

var NoteExchangePlugin = plugins.Plugin{
	Name:        "NoteExchange",
	Description: "Note-exchange merchants un-note banknotes for a fee per note: Phials, Tiles, Aisles, Biles, the Elder Chaos druid and Virilis.",
	Register: func(api *plugins.Api) {
		instance.remember("NoteExchange", api)
		api.PersistAttribute(noteExchangeLastXAttr, 0)
		api.OnItemOnNpc(noteExchange188, nil)
	},
}

func noteMerchantFor188(npcID int) (noteMerchant, bool) {
	for _, merchant := range noteMerchants188 {
		if merchant.npcID == npcID {
			return merchant, true
		}
	}
	return noteMerchant{}, false
}

func noteExchangeable188(requested, notes, coins, fee, freeSlots int, stackable bool) int {
	amount := requested
	if amount > notes {
		amount = notes
	}
	if affordable := coins / fee; amount > affordable {
		amount = affordable
	}
	if stackable {
		if amount < 0 {
			return 0
		}
		return amount
	}
	room := freeSlots
	if notes-amount == 0 {
		room++
	}
	if coins-amount*fee == 0 && amount > 0 {
		room++
	}
	for amount > room && amount > 0 {
		amount--
		room = freeSlots
		if notes-amount == 0 {
			room++
		}
		if coins-amount*fee == 0 && amount > 0 {
			room++
		}
	}
	if amount < 0 {
		return 0
	}
	return amount
}

func noteRefuse188(p *game.Player, merchant noteMerchant, line string) {
	dialogueBox188(p, game.NewNpcDialogue(0, merchant.npcID, line))
}

func noteExchange188(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	merchant, known := noteMerchantFor188(event.NpcID)
	if !known {
		return
	}
	api := instance.apis["NoteExchange"]
	if merchant.members && (api == nil || !api.MembersWorld()) {
		return
	}
	p := event.Player
	event.Handled = true
	defs := p.ItemDefinitions()
	if defs == nil || !defs.IsNoted(event.ItemID) {
		line := merchant.notBanknote
		if line == "" {
			line = "I exchange banknotes for real items. That's not a banknote."
		}
		noteRefuse188(p, merchant, line)
		return
	}
	unnoted := defs.UnNote(event.ItemID)
	if merchant.accepts != nil && !merchant.accepts(p, unnoted) {
		noteRefuse188(p, merchant, merchant.notAccepted)
		return
	}
	notes := p.Inventory().GetAmount(event.ItemID)
	coins := p.Inventory().GetAmount(coinsID188)
	if coins < merchant.fee {
		line := merchant.noCoins
		if line == "" {
			line = "I charge {fee} coins for exchanging each banknote."
		}
		noteRefuse188(p, merchant, strings.ReplaceAll(line, "{fee}", fmt.Sprint(merchant.fee)))
		return
	}
	stackable := defs.IsStackable(unnoted)
	exchangeable := func(requested int) int {
		return noteExchangeable188(requested, notes, coins, merchant.fee,
			p.Inventory().GetFreeSlots(), stackable)
	}
	if exchangeable(notes) <= 0 {
		noteRefuse188(p, merchant, "Your inventory is too full.")
		return
	}
	shortcut := 5
	if merchant.rememberX {
		if remembered := attrNumber(p.GetAttribute(noteExchangeLastXAttr)); remembered > 0 {
			shortcut = remembered
		}
	}
	exchange := func(requested int) {
		amount := exchangeable(requested)
		if amount <= 0 {
			noteRefuse188(p, merchant, "Your inventory is too full.")
			return
		}
		p.Inventory().DeleteNumber(event.ItemID, amount)
		p.Inventory().DeleteNumber(coinsID188, amount*merchant.fee)
		p.Inventory().Adds(unnoted, amount)
		game.SendSoundEffect(p, noteExchangeSound, 1, 0, 255)
		line := merchant.converts
		if line == "" {
			line = merchant.name + " converts your banknotes."
		}
		dialogueBox188(p, game.NewItemStatementDialogue(0, unnoted, line))
	}
	option := game.NewOptionDialogue(0, recoilOptionAction{fn: func(chosen game.DialogueOption) {
		switch int(chosen) {
		case 1:
			exchange(1)
		case 2:
			exchange(shortcut)
		case 3:
			exchange(notes)
		case 4:
			enteredAmount188(p, "Enter amount:", func(amount int) {
				if merchant.rememberX && amount > 0 {
					p.SetAttribute(noteExchangeLastXAttr, amount)
				}
				exchange(amount)
			})
		default:
			sendInterfaceRemoval188(p)
		}
	}},
		fmt.Sprintf("Exchange 1 (%d coins).", merchant.fee),
		fmt.Sprintf("Exchange %d (%d coins).", shortcut, shortcut*merchant.fee),
		fmt.Sprintf("Exchange all (%d coins).", notes*merchant.fee),
		"Exchange X.", "Cancel.").SetTitle("Exchanging: " + p.ItemName(unnoted))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(option))
	}
}

// --- RejuvenationPool ---------------------------------------------------------

var rejuvenationPools188 = map[string]int{
	"Pool of Restoration": 0, "Pool of Revitalisation": 1,
	"Pool of Rejuvenation": 2, "Fancy pool of Rejuvenation": 3,
	"Ornate pool of Rejuvenation": 4, "Frozen Pool of Rejuvenation": 2,
	"Frozen fancy pool of Rejuvenation": 3, "Frozen ornate pool of Rejuvenation": 4,
	"Fiery Ornate Pool of Rejuvenation": 4,
}

const poolCooldownAttr = "rejuvenation-pool:last-drink-cycle"

var RejuvenationPoolPlugin = plugins.Plugin{
	Name:        "RejuvenationPool",
	Description: "POH rejuvenation pools restore special attack, run energy, prayer, stats and hitpoints by tier.",
	Register: func(api *plugins.Api) {
		instance.remember("RejuvenationPool", api)
		for name := range rejuvenationPools188 {
			api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
				"Drink": drinkPool188,
			})
		}
	},
}

func poolInPvPCombat188(p *game.Player) bool {
	combat := p.GetCombat()
	for _, other := range []*game.Mobile{combat.Target(), combat.Attacker()} {
		if other == nil {
			continue
		}
		if opponent := other.AsPlayer(); opponent != nil && opponent.IsRegistered() &&
			opponent.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
			return true
		}
	}
	return false
}

func drinkPool188(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Definition == nil {
		return false
	}
	tier, known := rejuvenationPools188[event.Definition.Name()]
	if !known {
		return false
	}
	p := event.Player
	if poolInPvPCombat188(p) {
		p.SendMessage("You can't drink from the pool during combat.")
		return true
	}
	api := instance.apis["RejuvenationPool"]
	if api != nil && api.Core() != nil {
		cycle := api.Core().Cycle()
		if last := int64(attrNumber(p.GetAttribute(poolCooldownAttr))); cycle-last < 2 && last != 0 {
			return true
		}
		p.SetAttribute(poolCooldownAttr, int(cycle))
	}
	restorePool188(p, tier)
	p.PerformAnimation(7305, 0)
	instance.emit("RejuvenationPool", "rejuvenation-pool:restored",
		map[string]any{"player": p, "tier": tier})
	return true
}

func restorePool188(p *game.Player, tier int) {
	combat := p.GetCombat()
	combat.SetSpecialPercentage(100)
	combat.SetSpecialActivated(false)
	if tier >= 1 {
		p.SetRunEnergyUnits(game.RunEnergyMaxUnits)
		p.SendRunEnergy(p.GetRunEnergyUnits(), p.IsRunning(), p.GetWeightKg(), p.StaminaTicks())
	}
	if tier >= 2 {
		p.Skills().SetCurrentLevel(game.SkillPrayer, p.Skills().MaxLevel(game.SkillPrayer), true)
		game.ResetPrayerDrain(p)
	}
	if tier >= 3 {
		for skill := 0; skill < game.SkillCount; skill++ {
			if skill == game.SkillHitpoints || skill == game.SkillPrayer {
				continue
			}
			if current, max := p.Skills().CurrentLevel(skill), p.Skills().MaxLevel(skill); current < max {
				p.Skills().SetCurrentLevel(skill, max, true)
			}
		}
	}
	if tier >= 4 {
		p.Skills().SetCurrentLevel(game.SkillHitpoints, p.Skills().MaxLevel(game.SkillHitpoints), true)
		p.SetPoisonDamage(0)
		p.SetVenomed(false)
		if api := instance.apis["RejuvenationPool"]; api != nil && api.GetTaskManager() != nil {
			if key := p.GetAttribute("combat:bleed:task-key"); key != nil {
				api.GetTaskManager().CancelTasks(key)
			}
		}
	}
}

// --- MithrilSeeds -------------------------------------------------------------

const (
	mithrilSeedsID   = 299
	plantedFlowersID = 2986
	mithrilExpiry    = 499
)

type mithrilReward struct {
	itemID int
	weight int
}

var mithrilRewards188 = []mithrilReward{
	{2472, 150}, {2462, 150}, {2466, 150}, {2464, 150},
	{2470, 150}, {2468, 148}, {2460, 100}, {2476, 2}, {2474, 1},
}

var MithrilSeedsPlugin = plugins.Plugin{
	Name:        "MithrilSeeds",
	Description: "Plant mithril seeds to grow flowers, then pick them for a random bouquet.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MithrilSeeds", api)
		api.OnItemActionNamed("Mithril seeds",
			map[string]plugins.ItemActionHandler{"Plant": plantMithrilSeed188}, nil)
		api.OnObjectInteractionNamed("Flowers", map[string]plugins.ObjectInteractionHandler{
			"Pick": pickPlantedFlowers188,
		})
	},
}

func mithrilReward188() int {
	roll := int(randFloat188() * 1001)
	for _, reward := range mithrilRewards188 {
		if roll < reward.weight {
			return reward.itemID
		}
		roll -= reward.weight
	}
	return mithrilRewards188[len(mithrilRewards188)-1].itemID
}

type plantedFlowers struct {
	object     plugins.GameObject
	owner      *game.Player
	active     bool
	choiceOpen bool
}

var plantedFlowers188 sync.Map // tile key -> *plantedFlowers

func plantMithrilSeed188(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if p.Inventory().ItemAt(event.Slot).ID() != mithrilSeedsID {
		return true
	}
	api := instance.apis["MithrilSeeds"]
	loc := p.Location()
	if api != nil {
		if objects := api.GetObjectManager(); objects != nil {
			if len(objects.ObjectsAt(loc)) > 0 || len(objects.MapObjectsAt(loc)) > 0 {
				p.SendMessage("You cannot plant a seed right here.")
				return true
			}
		}
	}
	for _, npc := range p.LocalNPCs() {
		if npc.Location() == loc {
			p.SendMessage("You cannot plant a seed right here.")
			return true
		}
	}
	p.MovementQueue().Reset(true)
	flowers := game.NewGameObject(plantedFlowersID, loc, 10, 0, p.PrivateArea())
	if api != nil {
		if objects := api.GetObjectManager(); objects != nil {
			objects.Register(flowers, true)
		}
	}
	p.Inventory().DeleteAtSlot(event.Slot, 1, true)
	state := &plantedFlowers{object: flowers, owner: p, active: true, choiceOpen: true}
	plantedFlowers188.Store(treeKey(loc), state)
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(mithrilExpiry, func(int64) bool {
			if state.active {
				state.active = false
				plantedFlowers188.Delete(treeKey(loc))
				if objects := api.GetObjectManager(); objects != nil {
					objects.Deregister(flowers, true)
				}
			}
			return true
		}))
	}
	for _, step := range []game.Location{
		{X: loc.X - 1, Y: loc.Y, Z: loc.Z}, {X: loc.X + 1, Y: loc.Y, Z: loc.Z},
		{X: loc.X, Y: loc.Y - 1, Z: loc.Z}, {X: loc.X, Y: loc.Y + 1, Z: loc.Z},
	} {
		p.MovementQueue().RequestWalk(step, nil)
		break
	}
	p.SetPositionToFace(&loc)
	p.SendMessage("You open the small mithril case.<br>You drop a seed by your feet.")
	askPickFlowers188(p, state)
	return true
}

func askPickFlowers188(p *game.Player, state *plantedFlowers) {
	option := game.NewOptionDialogue(0, recoilOptionAction{fn: func(chosen game.DialogueOption) {
		state.choiceOpen = false
		sendInterfaceRemoval188(p)
		if int(chosen) != 1 || !state.active {
			return
		}
		if p.Inventory().IsFull() {
			p.SendMessage("Your inventory is too full to hold any more.")
			state.choiceOpen = true
			askPickFlowers188(p, state)
			return
		}
		state.active = false
		plantedFlowers188.Delete(treeKey(state.object.Location()))
		p.PerformAnimation(827, 0)
		p.Inventory().Adds(mithrilReward188(), 1)
		if api := instance.apis["MithrilSeeds"]; api != nil {
			if objects := api.GetObjectManager(); objects != nil {
				objects.Deregister(state.object, true)
			}
		}
	}}, "Pick the flowers.", "Leave the flowers.")
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(option))
	}
}

func pickPlantedFlowers188(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Object == nil {
		return false
	}
	if event.ObjectID != plantedFlowersID {
		return false
	}
	// Planted flowers are picked through the plant dialogue;
	// claim the click so no generic handler runs.
	return true
}

// --- HoopSnake ----------------------------------------------------------------

const (
	hoopSnakeItemID     = 21624
	stunnedHoopSnakeID  = 7803
	hoopSnakeStunChance = 0.4
	hoopSnakeWakeTicks  = 10
	hoopSnakeRespawn    = 17
	hoopSnakeRollTiles  = 7
)

var HoopSnakePlugin = plugins.Plugin{
	Name:        "HoopSnake",
	Description: "Hoop snakes: stun one with a blunt attack, pick it up, then roll or release it.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("HoopSnake", api)
		api.OnNpcInteraction("Hoop Snake", map[string]plugins.NpcInteractionHandler{
			"Stun": stunHoopSnake188,
		})
		api.OnNpcInteraction("Stunned Hoop Snake", map[string]plugins.NpcInteractionHandler{
			"Pick-up": pickUpHoopSnake188,
		})
		api.OnItemActionNamed("Hoop snake", map[string]plugins.ItemActionHandler{
			"Roll": rollHoopSnake188, "Release": releaseHoopSnake188,
		}, nil)
	},
}

type hoopSnakeState struct {
	held  bool
	taken bool
}

var hoopSnakes188 sync.Map // *game.NPC -> *hoopSnakeState

func hoopState188(npc *game.NPC) *hoopSnakeState {
	state, _ := hoopSnakes188.LoadOrStore(npc, &hoopSnakeState{})
	return state.(*hoopSnakeState)
}

func bluntAttack188(p *game.Player) bool {
	fightType := p.GetCombat().FightType()
	return fightType != nil && fightType.BonusType == game.BonusAttackCrush
}

func stunHoopSnake188(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	state := hoopState188(npc)
	if !npc.IsRegistered() || !npc.Visible || state.held {
		return true
	}
	if !bluntAttack188(p) {
		p.SendMessage("You need to use a blunt attack to stun the snake.")
		return true
	}
	if randFloat188() >= hoopSnakeStunChance {
		p.SendMessage("The movement of the snake causes you to miss.")
		return true
	}
	state.held = true
	npc.MovementQueue().Reset(true)
	npc.MovementQueue().SetBlockMovement(true)
	npc.GetCombat().Reset()
	npc.GetCombat().SetUntargetable(true)
	npc.SetNpcTransformationID(stunnedHoopSnakeID)
	npc.PerformGraphic(80, 0, 0)
	api := instance.apis["HoopSnake"]
	wake := func() {
		if state.taken {
			return
		}
		state.held = false
		npc.SetNpcTransformationID(-1)
		npc.SetLocation(npc.Spawn)
		npc.MovementQueue().SetBlockMovement(false)
		npc.GetCombat().SetUntargetable(false)
		npc.Visible = true
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(hoopSnakeWakeTicks, func(int64) bool {
			wake()
			return true
		}))
	}
	return true
}

func pickUpHoopSnake188(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	state := hoopState188(npc)
	if !state.held || state.taken || !npc.IsRegistered() || !npc.Visible {
		return true
	}
	state.taken = true
	if p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(hoopSnakeItemID, 1)
	} else if api := instance.apis["HoopSnake"]; api != nil {
		if manager := api.GetItemOnGroundManager(); manager != nil {
			manager.Register(game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username,
				npc.Location(), hoopSnakeItemID, 1, nil, true, -1, false, nil))
		}
	}
	p.PerformAnimation(827, 0)
	game.SendSoundEffect(p, 2582, 1, 10, 255)
	npc.Visible = false
	api := instance.apis["HoopSnake"]
	respawn := func() {
		state.held = false
		state.taken = false
		npc.SetNpcTransformationID(-1)
		npc.SetLocation(npc.Spawn)
		npc.MovementQueue().SetBlockMovement(false)
		npc.GetCombat().SetUntargetable(false)
		if npc.Definition() != nil {
			npc.SetHitpoints(npc.Definition().Hitpoints())
		}
		npc.SetPoisonDamage(0)
		npc.Visible = true
	}
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(hoopSnakeRespawn, func(int64) bool {
			respawn()
			return true
		}))
	}
	return true
}

func hoopRollTarget188(p *game.Player) game.Location {
	loc := p.Location()
	dx, dy := 0, -1 // south when no facing
	switch p.Facing {
	case game.DirNorth:
		dx, dy = 0, 1
	case game.DirNorthEast:
		dx, dy = 1, 1
	case game.DirEast:
		dx, dy = 1, 0
	case game.DirSouthEast:
		dx, dy = 1, -1
	case game.DirSouth:
		dx, dy = 0, -1
	case game.DirSouthWest:
		dx, dy = -1, -1
	case game.DirWest:
		dx, dy = -1, 0
	case game.DirNorthWest:
		dx, dy = -1, 1
	}
	return game.Location{X: loc.X + dx*hoopSnakeRollTiles, Y: loc.Y + dy*hoopSnakeRollTiles, Z: loc.Z}
}

func rollHoopSnake188(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	api := instance.apis["HoopSnake"]
	if api == nil {
		return false
	}
	slot := event.Slot
	api.SendMultiChatboxPrompt(p, "Roll the hoop snake forward?",
		"Yes.", func() {
			if p.Inventory().ItemAt(slot).ID() != hoopSnakeItemID {
				return
			}
			p.Inventory().DeleteAtSlot(slot, 1, true)
			p.PerformAnimation(827, 0)
			game.NewProjectile(p.Location(), hoopRollTarget188(p), nil, 1408, 0, 105, 0, 0, nil).
				WithAngle(127).WithProgress(0).SendProjectile()
		},
		"No.", func() {})
	return true
}

func releaseHoopSnake188(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if p.Inventory().ItemAt(event.Slot).ID() != hoopSnakeItemID {
		return true
	}
	p.Inventory().DeleteAtSlot(event.Slot, 1, true)
	p.SendMessage("You let the snake go.")
	return true
}

// --- Pennant ------------------------------------------------------------------

const crystalAcornID = 23661

type pennantSeed struct {
	key, name string
	id        int
}

var pennantSeeds188 = []pennantSeed{
	{"weapon", "Crystal weapon seed", 4207},
	{"armour", "Crystal armour seed", 23956},
	{"tool", "Crystal tool seed", 23953},
}

var pennantNoSeedSteps = map[string]bool{"ALgg5h": true, "-X_0_Y": true}
var pennantHasSeedSteps = map[string]bool{"seWDU3": true, "Yg10Dx": true}
var pennantMissingSteps = map[string]bool{"-N8YQe": true, "jmiq6v": true}

var PennantPlugin = plugins.Plugin{
	Name:        "Pennant",
	Description: "Pennant trades a crystal seed for a crystal acorn in Prifddinas.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Pennant", api)
		api.OnNpcDialogueCondition(pennantCondition188)
		api.OnCustomEvent("npc-dialogue:action", pennantAction188)
	},
}

func pennantHeldSeed188(p *game.Player) (pennantSeed, bool) {
	for _, seed := range pennantSeeds188 {
		if p.Inventory().GetAmount(seed.id) > 0 {
			return seed, true
		}
	}
	return pennantSeed{}, false
}

func pennantCondition188(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	_, held := pennantHeldSeed188(event.Player)
	switch {
	case pennantNoSeedSteps[event.StepID]:
		answer := !held
		return &answer
	case pennantHasSeedSteps[event.StepID]:
		return &held
	}
	return nil
}

func pennantSeedByKey188(key string) (pennantSeed, bool) {
	for _, seed := range pennantSeeds188 {
		if seed.key == key {
			return seed, true
		}
	}
	return pennantSeed{}, false
}

func pennantAction188(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if pennantMissingSteps[event.StepID] {
		event.Handled = true
		seed, held := pennantHeldSeed188(p)
		if !held {
			event.Steps = []definition.DialogueStep{
				{PlayerText: "Actually... I don't think I've got any crystal seeds to trade, right now.", HasPlayer: true},
				{Type: "end"},
			}
			return
		}
		event.Steps = []definition.DialogueStep{{
			Type: "choice", Text: "Select an option", HasText: true,
			Options: []definition.DialogueOptionStep{
				{Text: "Offer " + seed.name + ".", Steps: []definition.DialogueStep{
					{Type: "action", Action: "pennant-offer", Target: seed.key}}},
				{Text: "Cancel.", Steps: []definition.DialogueStep{{Type: "end"}}},
			},
		}}
		return
	}
	switch event.Action {
	case "pennant-offer":
		seed, known := pennantSeedByKey188(event.Target)
		if !known {
			seed, known = pennantHeldSeed188(p)
			if !known {
				return
			}
		}
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{crystalAcornID}}
		event.Steps = []definition.DialogueStep{
			{Type: "message", Text: "You are about to trade 1 x " + seed.name + " for 1 x Crystal acorn.", HasText: true},
			{Type: "choice", Text: "Are you sure you wish to continue?", HasText: true,
				Options: []definition.DialogueOptionStep{
					{Text: "Yes.", Steps: []definition.DialogueStep{
						{Type: "action", Action: "pennant-trade", Target: seed.key}}},
					{Text: "Yes, and don't ask again.", Steps: []definition.DialogueStep{
						{Type: "action", Action: "pennant-trade", Target: seed.key}}},
					{Text: "No.", Steps: []definition.DialogueStep{{Type: "end"}}},
				}},
		}
	case "pennant-trade":
		seed, known := pennantSeedByKey188(event.Target)
		if !known {
			seed, known = pennantHeldSeed188(p)
			if !known {
				return
			}
		}
		event.Handled = true
		if p.Inventory().GetAmount(seed.id) <= 0 {
			return
		}
		if p.Inventory().GetAddableAmount(game.NewItem(crystalAcornID, 1)) < 1 &&
			p.Inventory().GetFreeSlots() <= 0 {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		p.Inventory().DeleteNumber(seed.id, 1)
		p.Inventory().Adds(crystalAcornID, 1)
		instance.emit("Pennant", "pennant:crystal-acorn",
			map[string]any{"player": p, "itemId": crystalAcornID})
	}
}
