package smallbatch

// Phase 187 items (see batch187.go header): VolcanicForge,
// CrystalRecolour, NeverKeptOnDeath,
// QuestRewardDeathCoins, EternalTeleportCrystal,
// AvernicDefender, Chronicle, Emblems, EmptyContainers.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- VolcanicForge ----------------------------------------------------

const volcanicForgeLoc = "wilderness_volcanoforge"
const volcanicForgeMessage = "You forge the shield pieces together in the chambers of fire and are blown back by the intense heat."

var wardShardSets = []struct {
	ward   int
	shards [3]int
}{
	{11926, [3]int{11928, 11929, 11930}}, // ODIUM_WARD + shards
	{11924, [3]int{11931, 11932, 11933}}, // MALEDICTION_WARD + shards
}

var VolcanicForgePlugin = plugins.Plugin{
	Name:        "VolcanicForge",
	Description: "Lets players combine the three Odium or Malediction ward shards at the Volcanic Forge in the Wilderness.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("VolcanicForge", api)
		api.OnItemOnObject(itemOnVolcanicForge, nil)
	},
}

// forgeSetFor is upstream forgeSetFor.
func forgeSetFor(itemID int, inv interface{ GetAmount(int) int }) (int, bool) {
	for _, set := range wardShardSets {
		isShard := false
		for _, shard := range set.shards {
			if shard == itemID {
				isShard = true
			}
		}
		if !isShard {
			continue
		}
		for _, shard := range set.shards {
			if inv == nil || inv.GetAmount(shard) <= 0 {
				return 0, false
			}
		}
		return set.ward, true
	}
	return 0, false
}

func itemOnVolcanicForge(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Handled || event.Player == nil || cacheDefs == nil {
		return
	}
	forgeID, ok, err := cacheDefs.GetLocId(volcanicForgeLoc)
	if err != nil || !ok || event.ObjectID != forgeID {
		return
	}
	inv := event.Player.Inventory()
	ward, ok := forgeSetFor(event.ItemID, inv)
	if !ok {
		return
	}
	event.Handled = true
	for _, set := range wardShardSets {
		if set.ward == ward {
			for _, shard := range set.shards {
				inv.DeleteNumber(shard, 1)
			}
		}
	}
	inv.Adds(ward, 1)
	inv.RefreshItems()
	event.Player.SendMessage(volcanicForgeMessage)
}

// --- CrystalRecolour ----------------------------------------------------

var crystalClans = []string{
	"ithell", "iorwerth", "trahaearn", "cadarn",
	"crwys", "meilyr", "hefin", "amlodd",
}

const (
	crystalRecolourSeq     = "human_xbow_enchant_arrowtip"
	crystalRecolourGraphic = "xbows_enchanting_tips_spot"
	crystalRecolourSound   = 144
)

// crystalFamilies maps item id -> clan -> recoloured id,
// built from cache gamevals on first use.
var (
	crystalFamilyByID  map[int]map[string]int
	crystalClanByID    map[int]string
	crystalFamiliesSet bool
)

func buildCrystalFamilies() {
	if crystalFamiliesSet || cacheDefs == nil {
		return
	}
	crystalFamiliesSet = true
	crystalFamilyByID = map[int]map[string]int{}
	crystalClanByID = map[int]string{}
	addFamily := func(base, baseClan string) {
		baseID, ok, err := cacheDefs.GetObjId(base)
		if err != nil || !ok {
			return
		}
		family := map[string]int{baseClan: baseID}
		for _, clan := range append(append([]string{}, crystalClans...), "deadman") {
			if clan == baseClan {
				continue
			}
			if id, ok, err := cacheDefs.GetObjId(base + "_" + clan); err == nil && ok {
				family[clan] = id
			}
		}
		for _, id := range family {
			crystalFamilyByID[id] = family
		}
	}
	for _, piece := range []string{"crystal_helmet", "crystal_chestplate", "crystal_platelegs"} {
		addFamily(piece, "meilyr")
		addFamily(piece+"_inactive", "meilyr")
	}
	for _, weapon := range []string{"blade_of_saeldor_infinite", "bow_of_faerdhinen_infinite"} {
		addFamily(weapon, "hefin")
	}
	for _, clan := range crystalClans {
		if id, ok, err := cacheDefs.GetObjId("prif_clan_crystal_" + clan); err == nil && ok {
			crystalClanByID[id] = clan
		}
	}
}

var CrystalRecolourPlugin = plugins.Plugin{
	Name:        "CrystalRecolour",
	Description: "Crystal equipment recolours: the Elven Clan crystals recolour crystal armour and the corrupted blade of Saeldor and bow of Faerdhinen, keeping their charges.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CrystalRecolour", api)
		noted := false
		api.OnItemOnItem(useClanCrystal, &plugins.ItemUseFilter{Noted: &noted})
	},
}

// crystalPair is upstream pairOf: crystal slot, target
// slot and clan, either way round.
func crystalPair(event *plugins.PluginItemOnItemEvent) (crystalSlot, targetSlot int, clan string, ok bool) {
	buildCrystalFamilies()
	if _, isCrystal := crystalClanByID[event.UsedItemID]; isCrystal {
		crystalSlot, targetSlot = event.UsedItemSlot, event.UsedWithItemSlot
		clan = crystalClanByID[event.UsedItemID]
	} else if _, isCrystal := crystalClanByID[event.UsedWithItemID]; isCrystal {
		crystalSlot, targetSlot = event.UsedWithItemSlot, event.UsedItemSlot
		clan = crystalClanByID[event.UsedWithItemID]
	} else {
		return 0, 0, "", false
	}
	targetID := event.UsedWithItemID
	if targetSlot == event.UsedItemSlot {
		targetID = event.UsedItemID
	}
	family := crystalFamilyByID[targetID]
	nextID, has := family[clan]
	if !has || nextID == targetID {
		return 0, 0, "", false
	}
	return crystalSlot, targetSlot, clan, true
}

func useClanCrystal(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	crystalSlot, targetSlot, clan, ok := crystalPair(event)
	if !ok {
		return
	}
	event.Handled = true
	p := event.Player
	inv := p.Inventory()
	if inv == nil {
		return
	}
	name := p.ItemName(inv.ItemAt(targetSlot).ID())
	api := instance.apis["CrystalRecolour"]
	if api == nil {
		return
	}
	api.SendMultiChatboxPrompt(p,
		fmt.Sprintf("Are you sure you wish to recolour your %s?", name),
		"Yes", func() { recolourCrystal(p, crystalSlot, targetSlot, clan, name) },
		"No", func() {})
}

// recolourCrystal is upstream recolour, re-locating both
// items by slot at Yes time.
func recolourCrystal(p *game.Player, crystalSlot, targetSlot int, clan, name string) bool {
	inv := p.Inventory()
	if inv == nil || crystalSlot < 0 || targetSlot < 0 ||
		crystalSlot >= inv.Capacity() || targetSlot >= inv.Capacity() {
		return false
	}
	crystal := inv.ItemAt(crystalSlot)
	target := inv.ItemAt(targetSlot)
	if crystalClanByID[crystal.ID()] != clan {
		return false
	}
	nextID, has := crystalFamilyByID[target.ID()][clan]
	if !has {
		return false
	}
	crystalID := crystal.ID()
	inv.DeleteAtSlot(crystalSlot, 1, false)
	recoloured := target.Clone()
	recoloured.SetID(nextID)
	inv.SetItem(targetSlot, recoloured)
	inv.RefreshItems()
	if cacheDefs != nil {
		if seq, ok, err := cacheDefs.GetSeqId(crystalRecolourSeq); err == nil && ok {
			p.PerformAnimation(seq, 0)
		}
		if graphic, ok, err := cacheDefs.GetSpotanimId(crystalRecolourGraphic); err == nil && ok {
			p.PerformGraphic(graphic, 0, 0)
		}
	}
	game.SendSound(p, game.NewSound(crystalRecolourSound, 1, 0, 0))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewDoubleItemStatementDialogue(0, nextID, crystalID,
				fmt.Sprintf("You use the crystal to colour your %s.", name))))
	}
	return true
}

// --- NeverKeptOnDeath ---------------------------------------------------

var neverKeptNames = func() map[string]bool {
	names := map[string]bool{}
	for _, name := range []string{
		"Clue box", "Chronicle", "Flamtaer bag", "Lunar helm",
		"Lunar torso", "Lunar legs", "Lunar gloves", "Lunar boots",
		"Lunar cape", "Lunar amulet", "Lunar ring", "Lunar staff",
		"Ring of charos", "Ring of charos(a)", "Steel gauntlets",
		"Cooking gauntlets", "Goldsmith gauntlets", "Chaos gauntlets",
		"Magic butterfly net", "Amulet of the damned",
	} {
		names[strings.ToLower(name)] = true
	}
	for _, league := range []string{
		"Twisted", "Trailblazer", "Shattered relics",
		"Trailblazer reloaded", "Raging echoes",
	} {
		for _, tier := range []string{
			"bronze", "iron", "steel", "mithril", "adamant", "rune", "dragon",
		} {
			names[strings.ToLower(league+" "+tier+" trophy")] = true
		}
	}
	return names
}()

var NeverKeptOnDeathPlugin = plugins.Plugin{
	Name:        "NeverKeptOnDeath",
	Description: "Destroys the items that are never kept on death (the clue box, League trophies, the Chronicle, items with no ground state) on an unsafe death, instead of keeping, dropping or graving them.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("NeverKeptOnDeath", api)
		api.OnShouldKeepItemOnDeath(neverKeptItem)
		api.OnPlayerDeathItemDrop(neverKeptLost)
		api.OnCustomEvent("items:never-kept-on-death", answerNeverKept)
	},
}

// isNeverKept is upstream isNeverKept; the name reads
// through the player's item definitions, and a noted copy
// is a tradeable stack, not the item meant.
func isNeverKept(p *game.Player, item game.Item) bool {
	if p == nil || !item.IsValid() {
		return false
	}
	if src := p.ItemDefinitions(); src != nil && src.IsNoted(item.ID()) {
		return false
	}
	return neverKeptNames[strings.ToLower(p.ItemName(item.ID()))]
}

func neverKeptItem(event *plugins.ShouldKeepItemOnDeathEvent) {
	if event != nil && isNeverKept(event.Player, event.Item) {
		no := false
		event.Keep = &no
	}
}

func neverKeptLost(event *plugins.PlayerDeathItemDropEvent) {
	if event == nil || event.Kept || !event.ShouldDropItems {
		return
	}
	if isNeverKept(event.Player, event.Item) {
		event.Handled = true
	}
}

func answerNeverKept(payload any) {
	query, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := query["player"].(*game.Player)
	item, _ := query["item"].(game.Item)
	if isNeverKept(p, item) {
		query["neverKept"] = true
	}
}

// --- QuestRewardDeathCoins ----------------------------------------------

var questRewardDeathCoins = map[int]int{
	7462:  78000,  // BARROWS_GLOVES
	10887: 230000, // BARRELCHEST_ANCHOR
}

const coinsID187 = 995

var QuestRewardDeathCoinsPlugin = plugins.Plugin{
	Name:        "QuestRewardDeathCoins",
	Description: "Turns the barrelchest anchor and barrows gloves into coins for the killer on a PvP death.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("QuestRewardDeathCoins", api)
		api.OnPlayerDeathItemDrop(questRewardToCoins)
	},
}

// questRewardToCoins is upstream toCoinsOnPvpDeath; the
// coins ride ExtraDrops (the death flow drops them for
// the loot owner, Ironman rule included).
func questRewardToCoins(event *plugins.PlayerDeathItemDropEvent) {
	if event == nil || event.Kept || !event.ShouldDropItems ||
		event.Killer == nil || event.Killer == event.Player {
		return
	}
	if event.Item.IsPresetItem() || event.Item.IsUntradeable() {
		return
	}
	if src := event.Player.ItemDefinitions(); src != nil && src.IsTradeable(event.Item.ID()) {
		return
	}
	coins := questRewardDeathCoins[event.Item.ID()]
	if coins <= 0 {
		return
	}
	event.Handled = true
	event.ExtraDrops = append(event.ExtraDrops, game.NewItem(coinsID187, coins))
}

// --- EternalTeleportCrystal ---------------------------------------------

const (
	eternalToggleAttribute = "elven-teleport-crystal:prifddinas-default"
	eternalToggleVarbit    = "mourning_teleport_destination_toggle"
	eternalTeleportedEvent = "elven-teleport-crystal:teleported"
	eternalPrifMessage     = "Your enchanted teleport crystals will now default to Prifddinas."
)

var (
	eternalLletyaTile     = game.Location{X: 2328, Y: 3170, Z: 0}
	eternalPrifddinasTile = game.Location{X: 3264, Y: 6066, Z: 0}
)

var EternalTeleportCrystalPlugin = plugins.Plugin{
	Name:        "EternalTeleportCrystal",
	Description: "Eternal teleport crystal: unlimited Lletya and Prifddinas teleports, with Toggle swapping the left-click destination.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("EternalTeleportCrystal", api)
		api.PersistAttribute(eternalToggleAttribute, false)
		api.OnItemActionNamed("Eternal teleport crystal",
			map[string]plugins.ItemActionHandler{
				"Lletya": eternalTeleport, "Prifddinas": eternalTeleport,
				"Toggle": eternalToggle,
			}, nil)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				sendEternalToggle(event.Player)
			}
		})
		api.OnCustomEvent("adminpanel:teleport-destinations", describeEternalTeleports)
	},
}

func eternalPrifDefault(p *game.Player) bool {
	return p != nil && p.GetAttribute(eternalToggleAttribute) == true
}

func sendEternalToggle(p *game.Player) {
	if p == nil || p.Session == nil || cacheDefs == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId(eternalToggleVarbit)
	if err != nil || !ok {
		return
	}
	value := 0
	if eternalPrifDefault(p) {
		value = 1
	}
	if reader, ok := p.Session.(varbitReader); ok && reader.GetVarbit(id) == value {
		return
	}
	if sender, ok := p.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

// eternalDestination is upstream destinationFor.
func eternalDestination(p *game.Player, clickType int) string {
	if (clickType == 1) == eternalPrifDefault(p) {
		return "prifddinas"
	}
	return "lletya"
}

func eternalTile(destination string) game.Location {
	if destination == "lletya" {
		return eternalLletyaTile
	}
	offset := func() int { return int(randFloat187()*5) - 2 }
	return game.Location{
		X: eternalPrifddinasTile.X + offset(),
		Y: eternalPrifddinasTile.Y + offset(),
		Z: 0,
	}
}

func eternalTeleport(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	destination := eternalDestination(p, event.ClickType)
	tile := eternalTile(destination)
	if !game.CheckTeleportReqs(p, tile, 20, "") {
		return true
	}
	itemID := event.ItemID
	game.ConfirmTeleport(p, tile, func(*game.Item) {
		game.Teleport(p, tile, game.TeleportTypeNormal, func() {
			instance.emit("EternalTeleportCrystal", eternalTeleportedEvent,
				map[string]any{"player": p, "itemId": itemID, "destination": destination})
		}, nil)
	}, 20, game.TeleportConfirmOptions{Item: itemID})
	return true
}

func eternalToggle(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	toPrif := !eternalPrifDefault(p)
	p.SetAttribute(eternalToggleAttribute, toPrif)
	sendEternalToggle(p)
	if toPrif {
		p.SendMessage(eternalPrifMessage)
	}
	return true
}

func describeEternalTeleports(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	request["list"] = append(list,
		map[string]any{
			"path": []string{"Items", "Eternal teleport crystal"},
			"key":  "lletya", "name": "Lletya",
			"tile": [3]int{eternalLletyaTile.X, eternalLletyaTile.Y, eternalLletyaTile.Z},
		},
		map[string]any{
			"path": []string{"Items", "Eternal teleport crystal"},
			"key":  "prifddinas", "name": "Prifddinas (landing area centre)",
			"tile": [3]int{eternalPrifddinasTile.X, eternalPrifddinasTile.Y, eternalPrifddinasTile.Z},
		})
}

// --- AvernicDefender ----------------------------------------------------

const (
	avernicDefenderID = 22322 // AVERNIC_DEFENDER
	avernicHiltID     = 22477 // AVERNIC_DEFENDER_HILT
	dragonDefenderID  = 12954 // DRAGON_DEFENDER
	avernicPresetText = "Preset items cannot be used for this."
	avernicInspect    = "You raise the hilt, inspecting each section carefully. It looks as though it could combine with a powerful parrying dagger."
)

var AvernicDefenderPlugin = plugins.Plugin{
	Name:        "AvernicDefender",
	Description: "Avernic defender: combine the hilt with a dragon defender, dismantle it back, and inspect the hilt, with confirmations and preset-item protection.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AvernicDefender", api)
		noted := false
		api.OnItemOnItemNamed("Avernic defender hilt", "Dragon defender",
			combineAvernic, &plugins.ItemUseFilter{Noted: &noted})
		api.OnItemActionNamed("Avernic defender",
			map[string]plugins.ItemActionHandler{"Dismantle": dismantleAvernic}, nil)
		api.OnItemActionNamed("Avernic defender hilt",
			map[string]plugins.ItemActionHandler{"Inspect": inspectAvernicHilt}, nil)
	},
}

// plainSlot187 is upstream plainSlot.
func plainSlot187(p *game.Player, itemID int) int {
	inv := p.Inventory()
	if inv == nil {
		return -1
	}
	for slot, item := range inv.Items() {
		if item.ID() == itemID && !restricted187(item) {
			return slot
		}
	}
	return -1
}

func combineAvernic(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if restricted187(event.UsedItem) || restricted187(event.UsedWithItem) {
		p.SendMessage(avernicPresetText)
		return true
	}
	api := instance.apis["AvernicDefender"]
	if api == nil {
		return false
	}
	api.SendMultiChatboxPrompt(p, "Combine the hilt with your dragon defender?",
		"Yes, make an Avernic defender.", func() {
			inv := p.Inventory()
			hilt := plainSlot187(p, avernicHiltID)
			defender := plainSlot187(p, dragonDefenderID)
			if inv == nil || hilt < 0 || defender < 0 {
				return
			}
			inv.DeleteAtSlot(hilt, 1, false)
			inv.DeleteAtSlot(defender, 1, false)
			inv.Add(game.NewItem(avernicDefenderID, 1), true)
			p.SendMessage("You combine the hilt with the dragon defender to make an Avernic defender.")
		},
		"No, I'll keep them as they are.", func() {})
	return true
}

func dismantleAvernic(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	inv := p.Inventory()
	if inv == nil || event.Slot < 0 || event.Slot >= inv.Capacity() {
		return false
	}
	if restricted187(inv.ItemAt(event.Slot)) {
		p.SendMessage(avernicPresetText)
		return true
	}
	api := instance.apis["AvernicDefender"]
	if api == nil {
		return false
	}
	api.SendMultiChatboxPrompt(p, "Dismantling will destroy the hilt. Really dismantle it?",
		"Yes, dismantle it.", func() {
			defender := plainSlot187(p, avernicDefenderID)
			if defender < 0 {
				return
			}
			inv.DeleteAtSlot(defender, 1, false)
			inv.Add(game.NewItem(dragonDefenderID, 1), true)
			p.SendMessage("You dismantle the defender. The hilt crumbles to dust.")
		},
		"No.", func() {})
	return true
}

func inspectAvernicHilt(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Player.SendMessage(avernicInspect)
	return true
}

// --- Chronicle ----------------------------------------------------------

const (
	chronicleMaxCharges  = 1000
	chronicleChargesAttr = "chronicle:charges"
	teleportCardID       = 13658 // TELEPORT_CARD
)

var chronicleLanding = game.Location{X: 3201, Y: 3355, Z: 0}

var ChroniclePlugin = plugins.Plugin{
	Name:        "Chronicle",
	Description: "Chronicle: teleports to the Champions' Guild for one charge, charged with teleport cards up to 1,000, with Check charges.",
	Register: func(api *plugins.Api) {
		instance.remember("Chronicle", api)
		api.OnCustomEvent("adminpanel:teleport-destinations", describeChronicleTeleport)
		api.PersistAttribute(chronicleChargesAttr, 0)
		api.OnItemActionNamed("Chronicle", map[string]plugins.ItemActionHandler{
			"Teleport": chronicleTeleport, "Check charges": chronicleCheck,
			"Check Charges": chronicleCheck,
		}, nil)
		noted := false
		api.OnItemOnItemNamed("Teleport card", "Chronicle",
			chronicleCharge, &plugins.ItemUseFilter{Noted: &noted})
	},
}

func chronicleCharges(p *game.Player) int {
	if p == nil {
		return 0
	}
	n := attrNumber(p.GetAttribute(chronicleChargesAttr))
	if n < 0 {
		return 0
	}
	if n > chronicleMaxCharges {
		return chronicleMaxCharges
	}
	return n
}

func format187(n int) string {
	s := fmt.Sprintf("%d", n)
	if n < 1000 {
		return s
	}
	return s[:len(s)-3] + "," + s[len(s)-3:]
}

func chronicleCharge(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	before := chronicleCharges(p)
	if before >= chronicleMaxCharges {
		p.SendMessage(fmt.Sprintf("Your book is fully charged! It has %s charges already.", format187(chronicleMaxCharges)))
		return true
	}
	inv := p.Inventory()
	if inv == nil {
		return true
	}
	added := inv.GetAmount(teleportCardID)
	if added > chronicleMaxCharges-before {
		added = chronicleMaxCharges - before
	}
	if added <= 0 {
		return true
	}
	inv.DeleteNumber(teleportCardID, added)
	p.SetAttribute(chronicleChargesAttr, before+added)
	inv.RefreshItems()
	switch {
	case added > 1:
		p.SendMessage(fmt.Sprintf("You add %s charges to your book. It now has %s charges.", format187(added), format187(before+added)))
	case before == 0:
		p.SendMessage("You add a single charge to your book. It now has one charge.")
	default:
		p.SendMessage(fmt.Sprintf("You add a single charge to your book. It now has %s charges.", format187(before+added)))
	}
	return true
}

func chronicleCheck(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	switch left := chronicleCharges(p); {
	case left == 0:
		p.SendMessage("Your book has run out of charges.")
	case left == 1:
		p.SendMessage("You have one charge left in your book.")
	default:
		p.SendMessage(fmt.Sprintf("Your book has %s charges left.", format187(left)))
	}
	return true
}

func chronicleLandingMessage(left int) string {
	switch {
	case left == 0:
		return "Your book has run out of charges."
	case left == 1:
		return "You have one charge left in your book."
	default:
		return fmt.Sprintf("You have %s charges left in your book.", format187(left))
	}
}

func chronicleTeleport(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	// Wilderness.isIn reads through the levelled strips
	// (no content seam for the zone form).
	if (&game.Wilderness{}).LevelAt(p.Location().X, p.Location().Y) > 0 {
		p.SendMessage("The book's powers do not work in the Wilderness.")
		return true
	}
	if chronicleCharges(p) <= 0 {
		p.SendMessage("Your book does not have any charges. Purchase some Teleport Cards from Diango.")
		return true
	}
	// Landing tile: the 2-tile square's centre; upstream
	// tries random free tiles in it (no region-blocked
	// seam reaches smallbatch), a named deviation.
	destination := chronicleLanding
	if game.CheckTeleportReqs(p, destination, 0, "") {
		game.ConfirmTeleport(p, destination, func(*game.Item) {
			game.Teleport(p, destination, game.TeleportTypeNormal, func() {
				left := chronicleCharges(p) - 1
				if left < 0 {
					left = 0
				}
				p.SetAttribute(chronicleChargesAttr, left)
				p.SendMessage("<col=ef1020>" + chronicleLandingMessage(left) + "</col>")
			}, nil)
		}, 0, game.TeleportConfirmOptions{})
	}
	return true
}

func describeChronicleTeleport(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	request["list"] = append(list, map[string]any{
		"path": []string{"Items", "Chronicle"},
		"key":  "champions-guild", "name": "Champions' Guild (landing area centre)",
		"tile": [3]int{chronicleLanding.X, chronicleLanding.Y, 0},
	})
}

// --- Emblems --------------------------------------------------------------

var emblemIDs = map[int]bool{
	12746: true, 12748: true, 12749: true, 12750: true, 12751: true,
	12752: true, 12753: true, 12754: true, 12755: true, 12756: true,
}

var EmblemsPlugin = plugins.Plugin{
	Name:        "Emblems",
	Description: "Mysterious emblems: they downgrade a tier when you die to a player and are dropped on the ground instead of kept.",
	Register: func(api *plugins.Api) {
		instance.remember("Emblems", api)
		api.OnShouldKeepItemOnDeath(func(event *plugins.ShouldKeepItemOnDeathEvent) {
			if event != nil && emblemIDs[event.Item.ID()] {
				no := false
				event.Keep = &no
			}
		})
		api.OnPlayerDeathItemDrop(emblemDeathDrop)
	},
}

// downgradedEmblem is upstream resolveDowngradedEmblemId.
func downgradedEmblem(itemID int) (int, bool) {
	if !emblemIDs[itemID] || itemID == 12746 {
		return 0, false
	}
	if itemID == 12748 {
		return itemID - 2, true
	}
	return itemID - 1, true
}

func emblemDeathDrop(event *plugins.PlayerDeathItemDropEvent) {
	if event == nil || !emblemIDs[event.Item.ID()] || !event.ShouldDropItems {
		return
	}
	event.Handled = true
	downgraded, ok := downgradedEmblem(event.Item.ID())
	if !ok || event.Killer == nil {
		return
	}
	// ExtraDrops drops for the loot owner (upstream
	// registerNonGlobals with lootOwner).
	event.ExtraDrops = append(event.ExtraDrops, game.NewItem(downgraded, 1))
	name := event.Killer.ItemName(downgraded)
	if name == "" {
		name = "Mysterious emblem"
	}
	event.Killer.SendMessage(fmt.Sprintf("@red@%s dropped a %s!",
		event.Player.GetDisplayName(), name))
}

// --- EmptyContainers ------------------------------------------------------

type emptyableContainer struct {
	name, empty, message string
	sound                int
}

var emptyableContainers = []emptyableContainer{
	{"Bucket of water", "bucket_empty", "You empty the contents of the bucket on the floor.", 4951},
	{"Bucket of sand", "bucket_empty", "You empty the contents of the bucket on the floor.", 2584},
	{"Bucket of milk", "bucket_empty", "You empty the contents of the bucket on the floor.", 2401},
	{"Bucket of slime", "bucket_empty", "You empty the contents of the bucket on the floor.", 2401},
	{"Compost", "bucket_empty", "You empty the bucket of compost.", 0},
	{"Supercompost", "bucket_empty", "You empty the bucket of supercompost.", 0},
	{"Ultracompost", "bucket_empty", "You empty the bucket of ultracompost.", 0},
	{"Pot of flour", "pot_empty", "You empty the contents of the pot on the floor.", 2584},
	{"Jug of water", "jug_empty", "You empty the contents of the jug on the floor.", 2401},
	{"Bowl of water", "bowl_empty", "You empty the contents of the bowl on the floor.", 2401},
	{"Plant cure", "vial_empty", "You empty the contents of the vial on the floor.", 2401},
}

var EmptyContainersPlugin = plugins.Plugin{
	Name:        "EmptyContainers",
	Description: "Empty option on filled buckets, pots, jugs, bowls and plant cure: leaves the empty container and sends the captured message and sound.",
	Register: func(api *plugins.Api) {
		instance.remember("EmptyContainers", api)
		for _, container := range emptyableContainers {
			c := container
			api.OnItemActionNamed(c.name, map[string]plugins.ItemActionHandler{
				"Empty": func(event *plugins.PluginItemActionEvent) bool {
					return emptyContainer(event, c)
				},
			}, nil)
		}
		api.OnItemActionNamed("Pot of cornflour", map[string]plugins.ItemActionHandler{
			"Empty": emptyCornflour,
		}, nil)
	},
}

func emptyContainer(event *plugins.PluginItemActionEvent, container emptyableContainer) bool {
	if event == nil || event.Player == nil || cacheDefs == nil {
		return false
	}
	p := event.Player
	emptyID, ok, err := cacheDefs.GetObjId(container.empty)
	inv := p.Inventory()
	if err != nil || !ok || inv == nil || event.Slot < 0 || event.Slot >= inv.Capacity() {
		return false
	}
	held := inv.ItemAt(event.Slot)
	if held.ID() != event.ItemID {
		return false
	}
	empty := game.NewItemWithMeta(emptyID, 1, held.Meta())
	inv.SetItem(event.Slot, empty)
	inv.RefreshItems()
	if container.sound != 0 {
		game.SendSound(p, game.NewSound(container.sound, 1, 0, 0))
	}
	p.SendTypedMessage(105, container.message, "") // ChatType.SPAM
	return true
}

func emptyCornflour(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, itemID := event.Player, event.ItemID
	api := instance.apis["EmptyContainers"]
	if api == nil {
		return false
	}
	api.SendMultiChatboxPrompt(p, "Are you sure you want to empty that pot?",
		"Yes", func() {
			inv := p.Inventory()
			if inv == nil || cacheDefs == nil || inv.GetAmount(itemID) <= 0 {
				return
			}
			potID, ok, err := cacheDefs.GetObjId("pot_empty")
			if err != nil || !ok {
				return
			}
			inv.DeleteNumber(itemID, 1)
			inv.AddItem(game.NewItem(potID, 1))
			p.SendMessage("You empty the contents of the pot on the floor.")
		},
		"No", func() {})
	return true
}
