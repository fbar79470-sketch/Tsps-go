package smallbatch

// Phase 187 world/NPC entries (see batch187.go header):
// Chests, Caique, SwampBubbles, Tyss, RuniteGolem,
// Bartenders, Signposts, PlayerOnlineTimer and
// Monster Inspect.
//
// Named gaps: Chests' Clans/RandomEvents dependsOn names
// are not Go plugins (load order already puts quest and
// GiantLairs chest handlers first, and only cache
// chestclosed/chestopen pairs claim). Signposts' route
// has no approachRange field in Go, so a far click walks
// adjacent instead of stopping five tiles out; the
// projectile line check is not modelled. Monster
// Inspect's stats string reuses Lunar MonsterStats (the
// includeMaxHit/includeAttackStyle options are not
// modelled there) and its 30.5 XP truncates to 30 (engine
// int XP).

import (
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/lunar"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- Chests -------------------------------------------------------------

var (
	chestPairsMu  sync.Mutex
	chestOpenBy   map[int]int
	chestClosedBy map[int]int
	chestPairsSet bool
)

// buildChestPairs is upstream buildPairs over the cache
// loc gameval names.
func buildChestPairs() {
	chestPairsMu.Lock()
	defer chestPairsMu.Unlock()
	if chestPairsSet || cacheDefs == nil {
		return
	}
	chestPairsSet = true
	chestOpenBy = map[int]int{}
	chestClosedBy = map[int]int{}
	names, err := cacheDefs.GetLocNames()
	if err != nil {
		return
	}
	for id, name := range names {
		if name != "chestclosed" && !strings.HasPrefix(name, "chestclosed_") {
			continue
		}
		openID, ok, err := cacheDefs.GetLocId(strings.Replace(name, "chestclosed", "chestopen", 1))
		if err != nil || !ok {
			continue
		}
		chestOpenBy[id] = openID
		if _, seen := chestClosedBy[openID]; !seen {
			chestClosedBy[openID] = id
		}
	}
}

var ChestsPlugin = plugins.Plugin{
	Name:        "Chests",
	Description: "Generic household chests: Open and Shut swap between the closed and open locs, and searching an open one finds nothing.",
	Register: func(api *plugins.Api) {
		instance.remember("Chests", api)
		api.OnObjectInteractionNamed("Closed chest",
			map[string]plugins.ObjectInteractionHandler{"Open": openChest187})
		api.OnObjectInteractionNamed("Chest",
			map[string]plugins.ObjectInteractionHandler{
				"Open": openChest187, "Search": searchChest187,
				"Shut": shutChest187, "Close": shutChest187,
			})
		api.OnObjectInteractionNamed("Open chest",
			map[string]plugins.ObjectInteractionHandler{
				"Search": searchChest187, "Shut": shutChest187, "Close": shutChest187,
			})
	},
}

func swapChest(event *plugins.ObjectInteractionEvent, pairs map[int]int) bool {
	if event == nil || event.Object == nil {
		return false
	}
	buildChestPairs()
	nextID, ok := pairs[event.ObjectID]
	if !ok {
		return false
	}
	replaceTree(instance.apis["Chests"], event.Object, nextID)
	return true
}

func openChest187(event *plugins.ObjectInteractionEvent) bool {
	buildChestPairs()
	return swapChest(event, chestOpenBy)
}

func shutChest187(event *plugins.ObjectInteractionEvent) bool {
	buildChestPairs()
	return swapChest(event, chestClosedBy)
}

func searchChest187(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	buildChestPairs()
	if _, ok := chestClosedBy[event.ObjectID]; !ok {
		return false
	}
	event.Player.SendMessage("You search the chest, but find nothing of interest.")
	return true
}

// --- Caique ---------------------------------------------------------------

const (
	caiquePeckSound = 521
	caiquePecked    = "You try to pet the bird, but it pecks your hand in return."
)

var (
	caiqueMu      sync.Mutex
	caiquePetting = map[*game.Player]bool{}
)

var CaiquePlugin = plugins.Plugin{
	Name:        "Caique",
	Description: "Lets players pet the sitting caiques of Kastori and the Tlati Rainforest, which peck back for 1 damage with the captured animations.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Caique", api)
		api.OnNpcInteraction("Caique",
			map[string]plugins.NpcInteractionHandler{"Pet": petCaique})
	},
}

func setCaiqueBusy(p *game.Player, on bool) {
	if p == nil || p.Session == nil || cacheDefs == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId("busy")
	if err != nil || !ok {
		return
	}
	value := 0
	if on {
		value = 1
	}
	if sender, ok := p.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

func caiqueSeq(name string) (int, bool) {
	if cacheDefs == nil {
		return 0, false
	}
	id, ok, err := cacheDefs.GetSeqId(name)
	return id, err == nil && ok
}

// petCaique is upstream pet with its captured timeline.
func petCaique(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	caiqueMu.Lock()
	if caiquePetting[p] {
		caiqueMu.Unlock()
		return true
	}
	caiqueMu.Unlock()
	if q := p.MovementQueue(); q != nil && q.IsMovementBlocked() {
		return true
	}
	api := instance.apis["Caique"]
	if api == nil || api.GetTaskManager() == nil {
		return true
	}
	caiqueMu.Lock()
	caiquePetting[p] = true
	caiqueMu.Unlock()
	setCaiqueBusy(p, true)
	if q := p.MovementQueue(); q != nil {
		q.SetBlockMovement(true)
		q.Reset(true)
	}
	start := p.Location()
	tick := 0
	finish := func() {
		caiqueMu.Lock()
		delete(caiquePetting, p)
		caiqueMu.Unlock()
		if tick < 4 {
			setCaiqueBusy(p, false)
			if q := p.MovementQueue(); q != nil {
				q.SetBlockMovement(false)
			}
		}
	}
	api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool {
		if !p.IsRegistered() || p.Skills() == nil ||
			p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
			p.Location() != start {
			finish()
			return true
		}
		tick++
		switch tick {
		case 2:
			if seq, ok := caiqueSeq("vmq4_human_caique_pet"); ok {
				p.PerformAnimation(seq, 0)
			}
			if npc.IsRegistered() {
				if seq, ok := caiqueSeq("vmq4_caique_peck"); ok {
					npc.PerformAnimation(seq, 0)
				}
			}
		case 4:
			damage := 0
			mask := game.HitMaskBlue
			if p.Skills().CurrentLevel(game.SkillHitpoints) > 1 {
				damage, mask = 1, game.HitMaskRed
			}
			if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
				combat.HitQueue().AddPendingDamage(
					[]*game.HitDamage{game.NewHitDamage(damage, mask)})
			}
			game.SendSoundEffect(p, caiquePeckSound, 1, 20, 255)
			instance.emit("Caique", "caique:pecked",
				map[string]any{"player": p, "npc": npc})
			setCaiqueBusy(p, false)
			if q := p.MovementQueue(); q != nil {
				q.SetBlockMovement(false)
			}
		case 5:
			if manager := p.GetDialogueManager(); manager != nil {
				manager.StartDialogues(game.NewDialogueChainBuilder().
					Add(game.NewStatementDialogue(0, caiquePecked)).
					Add(game.NewPlayerDialogue(1, "Ouch!")).
					Add(game.NewEndDialogue(2)))
			}
		}
		if tick >= 5 {
			finish()
			return true
		}
		return false
	}))
	return true
}

// --- SwampBubbles ---------------------------------------------------------

const (
	swampNoBellows = "You don't have anything in your inventory to store the bubbles' fumes!"
	swampCollected = "You collect some gas from the swamp."
	ogreBellowsID  = 2871 // OGRE_BELLOWS
)

var SwampBubblesPlugin = plugins.Plugin{
	Name:        "SwampBubbles",
	Description: "Lets players Suck on swamp bubbles to fill their ogre bellows with swamp gas, as in Big Chompy Bird Hunting.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SwampBubbles", api)
		api.OnObjectInteractionNamed("Swamp bubbles",
			map[string]plugins.ObjectInteractionHandler{"Suck": suckSwampBubbles})
	},
}

func unfilledBellowsIDs() []int {
	ids := []int{ogreBellowsID}
	if cacheDefs != nil {
		for _, name := range []string{"filled_ogre_bellow1", "filled_ogre_bellow2"} {
			if id, ok, err := cacheDefs.GetObjId(name); err == nil && ok {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func bellowsToFill(p *game.Player) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, item := range inv.Items() {
		for _, id := range unfilledBellowsIDs() {
			if item.ID() == id {
				return true
			}
		}
	}
	return false
}

// fillBellows is upstream fill.
func fillBellows(p *game.Player) {
	inv := p.Inventory()
	if inv == nil || cacheDefs == nil {
		return
	}
	fullID, ok, err := cacheDefs.GetObjId("filled_ogre_bellow3")
	if err != nil || !ok {
		return
	}
	filled := 0
	for slot, item := range inv.Items() {
		for _, id := range unfilledBellowsIDs() {
			if item.ID() == id {
				inv.SetItem(slot, game.NewItem(fullID, 1))
				filled++
			}
		}
	}
	if filled == 0 {
		p.SendMessage(swampNoBellows)
		return
	}
	inv.RefreshItems()
	p.SendTypedMessage(105, swampCollected, "")
	if seq, ok, err := cacheDefs.GetSeqId("human_chompybird_ogrebellows"); err == nil && ok {
		p.PerformAnimation(seq, 30)
	}
	if graphic, ok, err := cacheDefs.GetSpotanimId("ogre_bellows_use"); err == nil && ok {
		p.PerformGraphic(graphic, 64, 30)
	}
	game.SendSoundEffect(p, 1454, 1, 30, 255)
	instance.emit("SwampBubbles", "swamp-bubbles:gas-collected",
		map[string]any{"player": p, "filled": filled})
}

func suckSwampBubbles(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !bellowsToFill(p) {
		p.SendMessage(swampNoBellows)
		return true
	}
	api := instance.apis["SwampBubbles"]
	if api == nil || api.GetTaskManager() == nil {
		fillBellows(p)
		return true
	}
	api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool {
		if p.IsRegistered() {
			fillBellows(p)
		}
		return true
	}))
	return true
}

// --- Tyss -----------------------------------------------------------------

const (
	tyssNPCID          = 7050
	tyssStartOption    = "Can I try the magicks myself?"
	tyssStopOption     = "I'd like to stop using your spellbook now."
	tyssNotOnStep      = "O63wRq"
	tyssOnStep         = "AQEl1l"
	tyssUnlockedAttr   = "tyss:arceuus-spellbook-unlocked"
	tyssUnlockedVarbit = "arceuus_spellbook_unlocked"
	// SpellbookLocks.ARCEUUS_UNLOCK_QUERY_EVENT upstream;
	// no Go asker yet (the Arceuus quest lock asks
	// magic:spell-unlocked), so the answer is inert until
	// one lands — a named gap.
	arceuusUnlockQuery = "arceuus:is-spellbook-unlocked"
)

var TyssPlugin = plugins.Plugin{
	Name:        "Tyss",
	Description: "Tyss at the Dark Altar toggles the Arceuus spellbook from his Spellbook option and two dialogue choices.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Tyss", api)
		api.OnNpcInteraction("Tyss",
			map[string]plugins.NpcInteractionHandler{"Spellbook": tyssSpellbookOption})
		api.OnNpcDialogueCondition(tyssCondition)
		api.OnCustomEvent("npc-dialogue:choice", tyssChoice)
		api.OnCustomEvent(arceuusUnlockQuery, tyssAnswerUnlock)
		api.OnPlayerLogin(tyssLogin)
		api.PersistAttribute(tyssUnlockedAttr, false)
	},
}

func onArceuusBook(p *game.Player) bool {
	return p != nil && p.Spellbook() == game.SpellbookArceuus
}

func arceuusUnlocked(p *game.Player) bool {
	return p != nil && (p.GetAttribute(tyssUnlockedAttr) == true || onArceuusBook(p))
}

func sendTyssUnlocked(p *game.Player) {
	if p == nil || p.Session == nil || cacheDefs == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId(tyssUnlockedVarbit)
	if err != nil || !ok {
		return
	}
	if sender, ok := p.Session.(varbitSender); ok {
		sender.SendVarbit(id, 1)
	}
}

func unlockArceuusBook(p *game.Player) {
	if p.GetAttribute(tyssUnlockedAttr) == true {
		return
	}
	p.SetAttribute(tyssUnlockedAttr, true)
	sendTyssUnlocked(p)
}

func tyssSwitchTo(p *game.Player, book game.Spellbook) bool {
	unlockArceuusBook(p)
	if p.Spellbook() == book {
		return false
	}
	if !game.ChangeSpellbook(p, book, false, nil) || p.Spellbook() != book {
		return false
	}
	if book == game.SpellbookArceuus {
		instance.emit("Tyss", "tyss:spellbook-switched", map[string]any{"player": p})
	}
	return true
}

func tyssSpellbookOption(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != tyssNPCID {
		return false
	}
	book := game.SpellbookArceuus
	if onArceuusBook(event.Player) {
		book = game.SpellbookNormal
	}
	tyssSwitchTo(event.Player, book)
	return true
}

func tyssCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != tyssNPCID || event.Player == nil {
		return nil
	}
	var answer bool
	switch event.StepID {
	case tyssNotOnStep:
		answer = !onArceuusBook(event.Player)
	case tyssOnStep:
		answer = onArceuusBook(event.Player)
	default:
		return nil
	}
	return &answer
}

func tyssChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.NPCID != tyssNPCID || event.Player == nil {
		return
	}
	switch strings.TrimSpace(event.Option) {
	case tyssStartOption:
		tyssSwitchTo(event.Player, game.SpellbookArceuus)
	case tyssStopOption:
		tyssSwitchTo(event.Player, game.SpellbookNormal)
	}
}

func tyssAnswerUnlock(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, _ := query["player"].(*game.Player); arceuusUnlocked(p) {
		query["unlocked"] = true
	}
}

func tyssLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if onArceuusBook(p) {
		p.SetAttribute(tyssUnlockedAttr, true)
	}
	if arceuusUnlocked(p) {
		sendTyssUnlocked(p)
	}
}

// --- RuniteGolem ----------------------------------------------------------

const (
	runiteGolemID     = 6600
	runiteRockID      = 6601
	runiteNoOreID     = 7722
	runiteRockTicks   = 100
	runiteRespawnTick = 500
)

var (
	runiteMu      sync.Mutex
	runiteKillers = map[*game.NPC]string{}
)

var RuniteGolemPlugin = plugins.Plugin{
	Name:        "RuniteGolem",
	Description: "Runite Golems in the Resource Area: a killed golem leaves a runite rock mineable for a minute, then respawns after five minutes.",
	Members:     true,
	DependsOn:   []string{"Mining"},
	Register: func(api *plugins.Api) {
		instance.remember("RuniteGolem", api)
		api.OnNpcDeath(runiteGolemDied)
		api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
			"Mine": mineRuniteRock,
		})
		api.OnCustomEvent("mining:npc-rock-mined", runiteRockMined)
	},
}

func runiteGolemDied(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || event.NPC.ID != runiteGolemID {
		return
	}
	npc := event.NPC
	event.Remains = &plugins.NpcDeathRemains{
		Ticks: runiteRockTicks, RespawnTicks: runiteRespawnTick,
		HasRespawnTicks: true,
	}
	killer := ""
	if event.Killer != nil {
		killer = event.Killer.Username
	}
	runiteMu.Lock()
	runiteKillers[npc] = killer
	runiteMu.Unlock()
	npc.SetHitpoints(1)
	npc.SetHitpointsLocked(true)
	npc.SetNpcTransformationID(runiteRockID)
}

func mineRuniteRock(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	npc := event.NPC
	if npc.ID != runiteGolemID || npc.ContentID() != runiteRockID ||
		event.ClickType != 1 {
		return false
	}
	instance.emit("RuniteGolem", "mining:mine-npc-rock", &mining.NpcRockRequest{
		Player: event.Player, NPC: npc, RockName: "Runite rocks",
		Stands: func() bool {
			return npc.IsRegistered() && npc.ContentID() == runiteRockID
		},
	})
	return true
}

func runiteRockMined(payload any) {
	event, ok := payload.(*mining.NpcRockMinedEvent)
	if !ok || event == nil || event.NPC == nil || event.Player == nil {
		return
	}
	npc := event.NPC
	if npc.ID != runiteGolemID {
		return
	}
	npc.SetNpcTransformationID(runiteNoOreID)
	runiteMu.Lock()
	killer := runiteKillers[npc]
	runiteMu.Unlock()
	spawn := npc.Spawn
	instance.emit("RuniteGolem", "runite-golem:mined", map[string]any{
		"player":   event.Player,
		"golem":    itoa187(spawn.X) + "," + itoa187(spawn.Y),
		"killedIt": killer != "" && killer == event.Player.Username,
	})
}

// --- Bartenders -----------------------------------------------------------

type drinkPurchase struct {
	page    string
	price   int
	itemID  int
	message bool
}

var drinkPurchases = map[string]drinkPurchase{
	"-P7usW": {"Bartender (Blue Moon Inn)", 2, 1917, false},
	"4ksfKE": {"Bartender (Dancing Donkey Inn)", 2, 1917, false},
	"dqIAGj": {"Bartender (The Sheared Ram)", 2, 1917, false},
	"x6UKzD": {"Bartender (Dragon Inn)", 10, 1909, true},
}

var coinConditions = map[string]struct {
	price  int
	enough bool
}{
	"if the player has at least two coins in their inventory:":           {2, true},
	"if the player does not have at least two coins in their inventory:": {2, false},
	"if the player has enough coins:":                                    {2, true},
	"if the player does not have enough coins:":                          {2, false},
	"if the player has 10 coins:":                                        {10, true},
	"if the player does not have 10 coins:":                              {10, false},
}

var BartendersPlugin = plugins.Plugin{
	Name:        "Bartenders",
	Description: "Makes the Blue Moon Inn, Dancing Donkey, Sheared Ram and Dragon Inn bartenders take coins and hand over a beer or Greenman's ale.",
	Register: func(api *plugins.Api) {
		instance.remember("Bartenders", api)
		api.OnNpcDialogueCondition(bartenderCoinsCondition)
		api.OnCustomEvent("npc-dialogue:action", bartenderBuyDrink)
		api.OnCustomEvent("npc-dialogue:action", bartenderPintMessage)
	},
}

func bartenderPage(pages []plugins.NpcDialoguePage, want string) bool {
	for _, page := range pages {
		if page.Page == want {
			return true
		}
	}
	return false
}

func bartenderActionPage(pages []game.TranscriptPageRef, want string) bool {
	for _, page := range pages {
		if page.Page == want {
			return true
		}
	}
	return false
}

func bartenderCoinsCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	condition, ok := coinConditions[strings.ToLower(event.Text)]
	if !ok {
		return nil
	}
	matched := false
	for _, purchase := range drinkPurchases {
		if purchase.price == condition.price && bartenderPage(event.Pages, purchase.page) {
			matched = true
		}
	}
	if !matched {
		return nil
	}
	coins := 0
	if inv := event.Player.Inventory(); inv != nil {
		coins = inv.GetAmount(coinsID187)
	}
	answer := coins < condition.price
	if condition.enough {
		answer = coins >= condition.price
	}
	return &answer
}

func canTakeDrink(inv interface {
	GetFreeSlots() int
}, coinAmount, price int) bool {
	free := inv.GetFreeSlots()
	if coinAmount == price {
		free++
	}
	return free >= 1
}

func bartenderRefuse(event *game.NpcDialogueActionEvent, message string) {
	event.Player.SendMessage(message)
	event.Handled = true
	event.End = true
}

func bartenderBuyDrink(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	purchase, ok := drinkPurchases[event.StepID]
	if !ok || !bartenderActionPage(event.Pages, purchase.page) {
		return
	}
	if purchase.message {
		if event.Kind != "message" {
			return
		}
	} else if event.Action != "receive" || event.Kind == "message" {
		return
	}
	inv := event.Player.Inventory()
	if inv == nil {
		return
	}
	coinAmount := inv.GetAmount(coinsID187)
	if coinAmount < purchase.price {
		bartenderRefuse(event, "You don't have enough coins.")
		return
	}
	if !canTakeDrink(inv, coinAmount, purchase.price) {
		bartenderRefuse(event, "You need a free inventory slot for the beer.")
		return
	}
	before := inv.GetAmount(purchase.itemID)
	inv.DeleteNumber(coinsID187, purchase.price)
	inv.Adds(purchase.itemID, 1)
	if inv.GetAmount(purchase.itemID) != before+1 {
		inv.Adds(coinsID187, purchase.price)
		bartenderRefuse(event, "You need a free inventory slot for the beer.")
		return
	}
	if !purchase.message {
		event.Handled = true
	}
}

func bartenderPintMessage(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Kind != "message" || event.StepID != "reFUlS" ||
		!bartenderActionPage(event.Pages, "Bartender (Blue Moon Inn)") {
		return
	}
	inv := event.Player.Inventory()
	if inv == nil {
		return
	}
	coinAmount := inv.GetAmount(coinsID187)
	if coinAmount >= 2 && !canTakeDrink(inv, coinAmount, 2) {
		bartenderRefuse(event, "You need a free inventory slot for the beer.")
	}
}

// --- Signposts --------------------------------------------------------------

type signpost187 struct {
	x, y, z                  int
	north, east, south, west string
}

// signposts187 transcribes the four recorded posts
// (upstream objects/data/signposts.json; rsprox
// 229/02346, 223/01318).
var signposts187 = []signpost187{
	{3235, 3228, 0,
		"Head north towards Fred's farm and the windmill.",
		"Cross the bridge and head east to Al Kharid or north to Varrock.",
		"South to the swamps of Lumbridge.",
		"West to the Lumbridge Castle and Draynor Village. Beware the goblins!"},
	{3261, 3230, 0,
		"North to farms and Varrock.",
		"East to Al Kharid - toll gate; bring some money.",
		"The River Lum lies to the south.",
		"West to Lumbridge."},
	{3107, 3296, 0,
		"North to Draynor Manor.",
		"East to Lumbridge.",
		"South to Draynor Village and the Wizards' Tower.",
		"West to Port Sarim, Falador and Rimmington."},
	{2983, 3278, 0,
		"North to the glorious White Knights' city of Falador.",
		"Follow the path east to Port Sarim and Draynor Village.",
		"Follow the path south to Rimmington.",
		"Follow the path west to the Crafting Guild."},
}

const signpostReadingAttr = "signposts:reading"

var SignpostsPlugin = plugins.Plugin{
	Name:        "Signposts",
	Description: "Reading a signpost shows the aide compass with that post's four direction texts and moves the camera to it.",
	Register: func(api *plugins.Api) {
		instance.remember("Signposts", api)
		api.OnObjectInteractionNamed("Signpost",
			map[string]plugins.ObjectInteractionHandler{"Read": readSignpost})
		api.OnObjectRoute(signpostRoute)
		api.OnCustomEvent("interface:closed", signpostClosed)
	},
}

func signpostAt(x, y, z int) (signpost187, bool) {
	for _, post := range signposts187 {
		if post.x == x && post.y == y && post.z == z {
			return post, true
		}
	}
	return signpost187{}, false
}

type signpostSender interface {
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendString(componentID int, text string)
	SendInterface(interfaceID int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func readSignpost(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil || cacheDefs == nil {
		return false
	}
	post, ok := signpostAt(event.Object.Location().X, event.Object.Location().Y, event.Object.Location().Z)
	if !ok {
		return false
	}
	p := event.Player
	sender, ok := p.Session.(signpostSender)
	if !ok {
		return false
	}
	sender.SendClientScript(143, game.ClientScriptInt(280), game.ClientScriptInt(0))
	localX := event.Object.Location().X - p.Location().X + 8
	localY := event.Object.Location().Y - p.Location().Y + 8
	motion := protocol.CameraMotion{Kind: protocol.CameraMotionRate, Rate: 255, Rate2: 255, HeightRelative: true}
	sender.SendCameraMoveTo(localX, localY, 1200, motion)
	sender.SendCameraLookAt(localX, localY, 0, motion)
	for _, side := range []struct{ component, text string }{
		{"aide_compass:aide_north_text_2", post.north},
		{"aide_compass:aide_east_text_2", post.east},
		{"aide_compass:aide_south_text_2", post.south},
		{"aide_compass:aide_west_text_2", post.west},
	} {
		if id, ok, err := cacheDefs.GetComponentId(side.component); err == nil && ok {
			sender.SendString(id, side.text)
		}
	}
	sender.SendClientScript(2524, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	if id, ok, err := cacheDefs.GetInterfaceId("aide_compass"); err == nil && ok {
		sender.SendInterface(id)
	}
	p.SetAttribute(signpostReadingAttr, true)
	return true
}

// signpostRoute: within five tiles the read happens where
// the player stands (upstream approachRange 5; the Go
// route event has no range field, so a far click walks
// adjacent — a named deviation).
func signpostRoute(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.Object == nil || cacheDefs == nil || event.ClickType != 1 {
		return
	}
	id, ok, err := cacheDefs.GetLocId("aide_signpost_1")
	if err != nil || !ok || event.ObjectID != id {
		return
	}
	if _, ok := signpostAt(event.Object.Location().X, event.Object.Location().Y, event.Object.Location().Z); !ok {
		return
	}
	dx := event.Player.Location().X - event.Object.Location().X
	dy := event.Player.Location().Y - event.Object.Location().Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	// The post is 2x2; distance to its nearest tile.
	if dx > 0 {
		dx--
	}
	if dy > 0 {
		dy--
	}
	if dx <= 5 && dy <= 5 {
		here := event.Player.Location()
		event.Destination = &here
	}
}

func signpostClosed(payload any) {
	var p *game.Player
	var interfaceID int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		p, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			p, interfaceID = event.Player, event.InterfaceID
		}
	}
	if p == nil || cacheDefs == nil || p.GetAttribute(signpostReadingAttr) != true {
		return
	}
	id, ok, err := cacheDefs.GetInterfaceId("aide_compass")
	if err != nil || !ok || interfaceID != id {
		return
	}
	p.SetAttribute(signpostReadingAttr, false)
	if sender, ok := p.Session.(interface{ SendCameraReset() }); ok {
		sender.SendCameraReset()
	}
}

// --- PlayerOnlineTimer ------------------------------------------------------

const (
	onlineLifetimeAttr   = "player-online:lifetime-seconds"
	onlineFoldTicks      = 100 // 60s at 600ms
	onlineSecondsQuery   = "player:online-seconds"
	lifetimeSecondsQuery = "player:lifetime-seconds"
)

type onlineSession struct {
	loginMs int64
	foldMs  int64
}

var (
	onlineMu       sync.Mutex
	onlineSessions = map[*game.Player]*onlineSession{}
	nowMs187       = func() int64 { return time.Now().UnixMilli() }
)

var PlayerOnlineTimerPlugin = plugins.Plugin{
	Name:        "PlayerOnlineTimer",
	Description: "Tracks each player's session and lifetime online time, folding into the saved lifetime every minute and on logout.",
	Register: func(api *plugins.Api) {
		instance.remember("PlayerOnlineTimer", api)
		api.PersistAttribute(onlineLifetimeAttr, 0)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil {
				onlineStart(event.Player)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil && event.Player != nil {
				onlineEnd(event.Player)
			}
		})
		api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) {
			onlineMu.Lock()
			players := make([]*game.Player, 0, len(onlineSessions))
			for p := range onlineSessions {
				players = append(players, p)
			}
			onlineMu.Unlock()
			for _, p := range players {
				onlineFold(p)
			}
		})
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			if api.GetTaskManager() == nil {
				return
			}
			api.GetTaskManager().Schedule(game.NewTask(onlineFoldTicks, func(int64) bool {
				onlineMu.Lock()
				players := make([]*game.Player, 0, len(onlineSessions))
				for p := range onlineSessions {
					players = append(players, p)
				}
				onlineMu.Unlock()
				for _, p := range players {
					onlineFold(p)
				}
				return false
			}))
		})
		api.OnCustomEvent(onlineSecondsQuery, answerOnlineSeconds)
		api.OnCustomEvent(lifetimeSecondsQuery, answerLifetimeSeconds)
	},
}

func onlineStart(p *game.Player) {
	now := nowMs187()
	onlineMu.Lock()
	onlineSessions[p] = &onlineSession{loginMs: now, foldMs: now}
	onlineMu.Unlock()
}

// onlineFold is upstream fold: whole seconds only, the
// partial second stays owed.
func onlineFold(p *game.Player) {
	onlineMu.Lock()
	session := onlineSessions[p]
	if session == nil {
		onlineMu.Unlock()
		return
	}
	seconds := (nowMs187() - session.foldMs) / 1000
	if seconds <= 0 {
		onlineMu.Unlock()
		return
	}
	session.foldMs += seconds * 1000
	onlineMu.Unlock()
	p.SetAttribute(onlineLifetimeAttr,
		attrNumber(p.GetAttribute(onlineLifetimeAttr))+int(seconds))
}

func onlineEnd(p *game.Player) {
	onlineFold(p)
	onlineMu.Lock()
	delete(onlineSessions, p)
	onlineMu.Unlock()
}

func onlineSessionSeconds(p *game.Player) int {
	onlineMu.Lock()
	defer onlineMu.Unlock()
	session := onlineSessions[p]
	if session == nil {
		return 0
	}
	return int((nowMs187() - session.loginMs) / 1000)
}

func answerOnlineSeconds(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, _ := query["player"].(*game.Player); p != nil {
		query["seconds"] = onlineSessionSeconds(p)
	}
}

func answerLifetimeSeconds(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, _ := query["player"].(*game.Player); p != nil {
		query["seconds"] = attrNumber(p.GetAttribute(onlineLifetimeAttr)) +
			onlineSessionSeconds(p) - foldedSessionSeconds(p)
	}
}

// foldedSessionSeconds is the part of this session already
// folded into the lifetime, so the lifetime answer does
// not count it twice.
func foldedSessionSeconds(p *game.Player) int {
	onlineMu.Lock()
	defer onlineMu.Unlock()
	session := onlineSessions[p]
	if session == nil {
		return 0
	}
	return int((session.foldMs - session.loginMs) / 1000)
}

// --- Monster Inspect --------------------------------------------------------

const (
	monsterInspectName      = "Monster Inspect"
	monsterInspectInterface = 522
	monsterInspectScript    = 1179
)

type monsterInspectSpell struct {
	level int
	runes []struct{ id, amount int }
}

func (s *monsterInspectSpell) BaseExperience() int { return 30 } // 30.5 upstream

func (s *monsterInspectSpell) CanCast(p *game.Player, consume bool) bool {
	if p == nil || p.Spellbook() != game.SpellbookNormal {
		return false
	}
	if p.Skills() != nil && p.Skills().CurrentLevel(game.SkillMagic) < s.level {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, req := range s.runes {
		if inv.GetAmount(req.id) < req.amount {
			return false
		}
	}
	if consume {
		for _, req := range s.runes {
			inv.DeleteNumber(req.id, req.amount)
		}
		inv.RefreshItems()
	}
	return true
}

func (s *monsterInspectSpell) CanCastOnTarget(p *game.Player, target *game.Mobile) bool {
	return true
}

func (s *monsterInspectSpell) StartCast(caster, target *game.Mobile) {
	if caster == nil {
		return
	}
	p := caster.AsPlayer()
	if p == nil {
		return
	}
	p.PerformAnimation(6293, 0)
	p.PerformGraphic(1059, 32, 0)
	game.SendSoundEffect(p, 3620, 1, 0, 255)
}

var MonsterInspectPlugin = plugins.Plugin{
	Name:        "Monster Inspect",
	Description: "Monster Inspect: the standard spellbook's NPC examine, showing the monster's stats interface.",
	Register: func(api *plugins.Api) {
		instance.remember("Monster Inspect", api)
		api.OnCustomEvent("magic:resolve-spell", resolveMonsterInspect)
		api.OnSpellOnNpc(castMonsterInspect)
	},
}

var monsterInspectInstance *monsterInspectSpell

func resolveMonsterInspect(payload any) {
	event, ok := payload.(*game.SpellResolveEvent)
	if !ok || event == nil || event.Spell != nil ||
		event.SpellName != monsterInspectName || cacheDefs == nil {
		return
	}
	ref, ok := cacheDefs.GetSpellByName(monsterInspectName)
	if !ok || event.SpellWidget != ref.WidgetID {
		return
	}
	requirements, ok := cacheDefs.GetSpellRequirements(monsterInspectName)
	if !ok {
		return
	}
	spell := &monsterInspectSpell{level: requirements.Level}
	for _, rune := range requirements.Runes {
		spell.runes = append(spell.runes, struct{ id, amount int }{rune.ID, rune.Amount})
	}
	monsterInspectInstance = spell
	event.Spell = spell
}

func castMonsterInspect(event *plugins.SpellOnNpcEvent) {
	if event == nil || event.Handled || event.Player == nil || event.NPC == nil ||
		monsterInspectInstance == nil || event.Spell != game.SpellCaster(monsterInspectInstance) {
		return
	}
	event.Handled = true
	p := event.Player
	query := map[string]any{
		"player": p, "npc": event.NPC,
		"spell": monsterInspectName, "refusal": "",
	}
	instance.emit("Monster Inspect", "magic:can-examine-npc", query)
	if refusal, _ := query["refusal"].(string); refusal != "" {
		p.SendMessage(refusal)
		return
	}
	if event.ConsumeRunes != nil && !event.ConsumeRunes() {
		return
	}
	if sender, ok := p.Session.(interface {
		SendMagicTabInterface(interfaceID int)
		SendClientScript(scriptID int, args ...game.ClientScriptArg)
	}); ok {
		sender.SendMagicTabInterface(monsterInspectInterface)
		sender.SendClientScript(monsterInspectScript,
			game.ClientScriptString(lunar.MonsterStats(event.NPC)))
	}
}
