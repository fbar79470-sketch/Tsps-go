package construction

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Furniture build/remove, materials, chairs and doors: the
// Go port of the furniture flow in House.Construction.js
// (:1230-1700) and the chair/door handlers (:1595-1700).

// pendingFurnitureMenu is an open furniture build menu
// (House.Construction.js pendingFurnitureMenus).
type pendingFurnitureMenu struct {
	house   *House
	target  *furnitureTarget
	choices []*Buildable
}

// chairSeat is one seated player (House.Construction.js
// seatedPlayers): the house, the seat tile, the front tile,
// the object, the ready pose, the cycle to sit at, and
// whether the player is sitting.
type chairSeat struct {
	house     *House
	location  game.Location
	front     game.Location
	objectID  int
	typ       int
	buildable string
	ready     int
	sitCycle  int64
	sitting   bool
}

// chairTurnTicks is the ticks allowed for the half-turn
// before sitting (House.Construction.js CHAIR_TURN_TICKS = 2).
const chairTurnTicks = 2

// parlourChairs are the seven parlour chairs, in menu order
// (House.Construction.js FURNITURE_GROUPS.PARLOUR_CHAIRS).
var parlourChairs = []string{
	"CRUDE_WOODEN_CHAIR", "WOODEN_CHAIR", "ROCKING_CHAIR", "OAK_CHAIR",
	"OAK_ARMCHAIR", "TEAK_ARMCHAIR", "MAHOGANY_ARMCHAIR",
}

// thrones are the seven thrones, in menu order
// (House.Construction.js THRONES).
var thrones = []string{
	"OAK_THRONE", "TEAK_THRONE", "MAHOGANY_THRONE", "GILDED_THRONE",
	"SKELETON_THRONE", "CRYSTAL_THRONE", "DEMONIC_THRONE",
}

// diningBenches are the seven dining benches, in menu order
// (House.Construction.js DINING_BENCHES).
var diningBenches = []string{
	"WOODEN_BENCH", "OAK_BENCH", "CARVED_OAK_BENCH", "TEAK_BENCH",
	"CARVED_TEAK_BENCH", "MAHOGANY_BENCH", "GILDED_BENCH",
}

// toolStores are the tool-store tiers, in order
// (House.Construction.js TOOL_STORES).
var toolStores = []string{
	"TOOL_STORE_1", "TOOL_STORE_2", "TOOL_STORE_3", "TOOL_STORE_4", "TOOL_STORE_5",
}

// ---------------------------------------------------------------------------
// Materials (House.Construction.js :1230-1360)
// ---------------------------------------------------------------------------

// skillFromClientID returns the skill for a cache client
// stat id, or -1 (House.Construction.js getBuildMaterials:
// Skill.values().find(candidate => candidate.getClientId()
// === requirement.statId)).
func skillFromClientID(clientID int) int {
	for skill := 0; skill < 23; skill++ {
		if game.SkillClientID(skill) == clientID {
			return skill
		}
	}
	return -1
}

// getBuildMaterials returns what a build takes (item id ->
// amount), or why it can't happen: a string for the chat, or
// a messageBox (House.Construction.js getBuildMaterials
// :1230-1315). The second return is nil on success.
func (s *shared) getBuildMaterials(p *game.Player, house *House, target *furnitureTarget, buildable *Buildable) (map[int]int, any) {
	if buildable == nil {
		return nil, "This build has an unsupported skill requirement."
	}
	if buildable.InvalidLevels {
		return nil, "This build has an unsupported skill requirement."
	}
	if constructionLevel(p) < buildable.Level {
		return nil, fmt.Sprintf("You need Construction level %d to build that.", buildable.Level)
	}
	for _, requirement := range buildable.SecondaryLevels {
		skill := skillFromClientID(requirement.StatID)
		if skill < 0 || requirement.Level < 1 {
			return nil, "This build has an unsupported skill requirement."
		}
		if p.Skills().CurrentLevel(skill) < requirement.Level {
			return nil, fmt.Sprintf("You need %s level %d to build that.", skillName(skill), requirement.Level)
		}
	}
	// Natural teleports use a filled watering can instead.
	if buildable.Tool != "watering-can" && (!s.hasHammer(p) || !s.hasSaw(p)) {
		return nil, "You need a saw and a hammer in order to make furniture."
	}
	// A flatpack is made away from any hotspot: no furniture
	// there to upgrade.
	inst := s.houseInstance(house)
	var existing string
	if target != nil && inst != nil {
		if placement := inst.getFurnitureAtTarget(target); placement != nil {
			existing = placement.buildableKey
		}
	}
	previous := ""
	for _, material := range buildable.Materials {
		if _, ok := s.tables.BuildableByKey[material.Source]; ok {
			previous = material.Source
			break
		}
	}
	if existing != "" && existing != previous {
		if containsString(toolStores, existing) && containsString(toolStores, buildable.Key) {
			if indexOfString(toolStores, existing) >= indexOfString(toolStores, buildable.Key) {
				return nil, "You already have a tool store of that level in the room."
			}
			return nil, "That can only be built by upgrading the previous piece of furniture."
		}
		return nil, "That can only be built if the hotspot is empty."
	}
	if target != nil && previous != "" && existing != previous {
		return nil, "That can only be built by upgrading the previous piece of furniture."
	}
	// GAP: GardenPlants.refusal is Slice C1 (planting in the
	// garden); the plant check is skipped here.
	requiredItems := map[int]int{}
	type listedMaterial struct {
		material Material
		missing  bool
	}
	var listed []listedMaterial
	for _, material := range buildable.Materials {
		if material.Source == "NAILS" {
			remaining := material.Amount
			for _, id := range s.tables.NailIDs {
				reserved := requiredItems[id]
				amount := minInt(remaining, maxInt(0, p.Inventory().GetAmount(id)-reserved))
				if amount > 0 {
					requiredItems[id] = reserved + amount
				}
				remaining -= amount
				if remaining == 0 {
					break
				}
			}
			listed = append(listed, listedMaterial{material, remaining > 0})
		} else if material.ItemID != 0 {
			amount := requiredItems[material.ItemID] + material.Amount
			requiredItems[material.ItemID] = amount
			listed = append(listed, listedMaterial{material, p.Inventory().GetAmount(material.ItemID)+s.storedAmount(p, material.ItemID) < amount})
		} else if _, ok := s.tables.BuildableByKey[material.Source]; !ok {
			return nil, "This build has an unsupported material requirement."
		}
	}
	missing := false
	for _, entry := range listed {
		if entry.missing {
			missing = true
			break
		}
	}
	if missing {
		parts := make([]string, 0, len(listed))
		for _, entry := range listed {
			label := fmt.Sprintf("%d x %s", entry.material.Amount, s.materialName(entry.material))
			if entry.missing {
				label = "<col=ef1020>" + label + "</col>"
			}
			parts = append(parts, label)
		}
		return nil, messageBox("You don't have the right materials:<br>" + strings.Join(parts, ", "))
	}
	return requiredItems, nil
}

// hasHammer reports whether the player has a hammer carried
// or wielded (House.Construction.js hasHammer: either
// repaired Imcando variant works).
func (s *shared) hasHammer(p *game.Player) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	return s.hasTool(p, s.tables.Hammers)
}

// hasSaw reports whether the player has a saw carried or
// wielded (House.Construction.js hasSaw).
func (s *shared) hasSaw(p *game.Player) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	return s.hasTool(p, s.tables.Saws)
}

// hasTool reports whether the player carries or wields any
// of the given item ids (inventory, weapon slot, shield slot).
func (s *shared) hasTool(p *game.Player, ids []int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for _, id := range ids {
		if p.Inventory().Contains(id) {
			return true
		}
	}
	equipment := p.Equipment()
	if equipment == nil {
		return false
	}
	for _, id := range ids {
		if equipment.ItemAt(game.WeaponSlot).ID() == id || equipment.ItemAt(game.ShieldSlot).ID() == id {
			return true
		}
	}
	return false
}

// storedAmount returns what a carried container (the plank
// sack) holds of a material ("storage:amount",
// House.Construction.js storedAmount :1328-1332).
func (s *shared) storedAmount(p *game.Player, itemID int) int {
	if p == nil || s.emit == nil {
		return 0
	}
	request := StorageAmountRequest{Player: p, ItemID: itemID, Amount: 0}
	s.emit("storage:amount", &request)
	return request.Amount
}

// useMaterial uses one material: the inventory's share
// first, then the sack's ("storage:take",
// House.Construction.js useMaterial :1335-1341).
func (s *shared) useMaterial(p *game.Player, itemID, amount int) {
	if p == nil || amount <= 0 {
		return
	}
	held := minInt(amount, p.Inventory().GetAmount(itemID))
	if held > 0 {
		p.Inventory().Delete(itemID, held)
	}
	if amount > held && s.emit != nil {
		request := StorageTakeRequest{Player: p, ItemID: itemID, Amount: amount - held, Taken: 0}
		s.emit("storage:take", &request)
	}
	refreshInventory(p)
}

// useMaterials uses a build's materials (getBuildMaterials'
// map), as content may keep some of them
// ("construction:materials", House.Construction.js
// useMaterials :1346-1357): a listener may lower an amount,
// never raise it.
func (s *shared) useMaterials(p *game.Player, buildable *Buildable, materials map[int]int) {
	if p == nil || materials == nil {
		return
	}
	pairs := make([][2]int, 0, len(materials))
	for id, amount := range materials {
		pairs = append(pairs, [2]int{id, amount})
	}
	request := MaterialsRequest{Player: p, Buildable: buildable, Materials: pairs}
	if s.emit != nil {
		s.emit("construction:materials", &request)
	}
	for _, pair := range request.Materials {
		used := minInt(pair[1], materials[pair[0]])
		if used > 0 {
			s.useMaterial(p, pair[0], used)
		}
	}
}

// hammer plays the build animation with synth 938
// (House.Construction.js hammer :1359-1362). Pieces prayed
// into place (NoBuildSound) play no hammer sound.
func (s *shared) hammer(p *game.Player, buildable *Buildable) {
	if p == nil || buildable == nil {
		return
	}
	if buildable.BuildAnimationID >= 0 {
		p.PerformAnimation(buildable.BuildAnimationID, 0)
	}
	if !buildable.NoBuildSound {
		sendSound(p, BuildSound, 0, 0)
	}
}

// nailsOf returns a buildable's nail count
// (House.Construction.js nailsOf :1383-1385).
func nailsOf(buildable *Buildable) int {
	if buildable == nil {
		return 0
	}
	for _, material := range buildable.Materials {
		if material.Source == "NAILS" {
			return material.Amount
		}
	}
	return 0
}

// buildFurniture builds a piece: a piece without nails takes
// its materials and gives its XP on the pick, and shows a
// tick later; with nails, each tick after the pick hammers
// in one nail, and the last nail takes the rest
// (House.Construction.js buildFurniture :1370-1381).
func (s *shared) buildFurniture(p *game.Player, house *House, target *furnitureTarget, buildable *Buildable) {
	if p == nil || house == nil || buildable == nil || houseFor(p) != house || !isBuildingMode(p) {
		return
	}
	materials, problem := s.getBuildMaterials(p, house, target, buildable)
	if problem != nil {
		refuse(p, problem)
		return
	}
	// GAP: GardenPlants.animate is Slice C1; the hammer
	// plays here.
	s.hammer(p, buildable)
	if nailsOf(buildable) == 0 {
		s.completeFurniture(p, house, target, buildable, materials)
		return
	}
	s.hammerNails(p, buildable, house, target)
}

// hammerNails hammers a piece's nails in, one a tick from
// the tick after the pick (House.Construction.js hammerNails
// :1395-1422): "You use a nail." (spam), the best nails
// first, the build animation each time and the hammer sound
// on every second nail and on the last. Once the last nail
// is in, the rest of the materials are re-checked and the
// build completes.
func (s *shared) hammerNails(p *game.Player, buildable *Buildable, house *House, target *furnitureTarget) {
	nails := nailsOf(buildable)
	used := 0
	tm := s.taskManager()
	if tm == nil {
		// No task manager: complete at once, nails first.
		for used < nails {
			nail := -1
			for _, id := range s.tables.NailIDs {
				if p.Inventory().Contains(id) {
					nail = id
					break
				}
			}
			if nail < 0 {
				p.SendMessage("You don't have enough nails left.")
				return
			}
			p.Inventory().Delete(nail, 1)
			used++
		}
		refreshInventory(p)
		s.finishNailedBuild(p, house, target, buildable)
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		if !p.IsRegistered() || houseFor(p) != house || !isBuildingMode(p) {
			return true
		}
		nail := -1
		for _, id := range s.tables.NailIDs {
			if p.Inventory().Contains(id) {
				nail = id
				break
			}
		}
		if nail < 0 {
			p.SendMessage("You don't have enough nails left.")
			return true
		}
		p.Inventory().Delete(nail, 1)
		refreshInventory(p)
		p.SendTypedMessage(protocol.ChatTypeSpam, "You use a nail.", "")
		used++
		last := used >= nails
		if buildable.BuildAnimationID >= 0 {
			p.PerformAnimation(buildable.BuildAnimationID, 0)
		}
		if used%2 == 0 || last {
			sendSound(p, BuildSound, 0, 0)
		}
		if !last {
			return false
		}
		s.finishNailedBuild(p, house, target, buildable)
		return true
	})
	tm.Schedule(task)
}

// finishNailedBuild re-checks the non-nail materials after
// the last nail and completes the build
// (House.Construction.js hammerNails, the last-nail branch).
func (s *shared) finishNailedBuild(p *game.Player, house *House, target *furnitureTarget, buildable *Buildable) {
	withoutNails := *buildable
	var materials []Material
	for _, material := range buildable.Materials {
		if material.Source != "NAILS" {
			materials = append(materials, material)
		}
	}
	withoutNails.Materials = materials
	rest, problem := s.getBuildMaterials(p, house, target, &withoutNails)
	if problem != nil {
		refuse(p, problem)
		return
	}
	s.completeFurniture(p, house, target, buildable, rest)
}

// completeFurniture completes a build: the materials are
// used, the Construction XP (plus Farming / second-skill XP
// where the piece pays it) is granted, the piece is saved,
// the furniture-built event fires, and the house rebuilds a
// tick later (House.Construction.js completeFurniture
// :1424-1443).
func (s *shared) completeFurniture(p *game.Player, house *House, target *furnitureTarget, buildable *Buildable, materials map[int]int) {
	if p == nil || house == nil || buildable == nil || target == nil {
		return
	}
	s.useMaterials(p, buildable, materials)
	// GAP: the CarpenterOutfit bonus is Slice C1; the base XP
	// is paid here (tenths, as the Go skill manager keeps
	// them).
	p.Skills().AddExperiences(game.SkillConstruction, buildable.Experience)
	if buildable.FarmingExperience > 0 {
		p.Skills().AddExperiences(game.SkillFarming, buildable.FarmingExperience)
	}
	if buildable.SecondSkillExperience > 0 {
		for _, requirement := range buildable.SecondaryLevels {
			if skill := skillFromClientID(requirement.StatID); skill >= 0 {
				p.Skills().AddExperiences(skill, buildable.SecondSkillExperience)
			}
		}
	}
	// GAP: GardenPlants.complete is Slice C1.
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	inst.setFurniture(target, buildable)
	s.emitEvent("construction:furniture-built", FurnitureBuiltEvent{Player: p, Buildable: buildable})
	// Keyed to the house, so a click straight after the build
	// doesn't cancel the redraw.
	tm := s.taskManager()
	if tm == nil {
		s.rebuildHouse(p, house)
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		if houseFor(p) == house {
			s.rebuildHouse(p, house)
		}
		return true
	})
	tm.Schedule(task)
}

// materialName returns a material's display name
// (House.Construction.js materialName :1445-1451).
func (s *shared) materialName(material Material) string {
	if material.ItemID != 0 {
		if s.tablesOK() && s.tables.defs != nil {
			if def := s.tables.defs.GetItem(material.ItemID); def != nil {
				return def.Name
			}
		}
		return fmt.Sprintf("item %d", material.ItemID)
	}
	if material.Source == "NAILS" {
		return "Nails"
	}
	if _, ok := s.tables.BuildableByKey[material.Source]; ok {
		return formatBuildable(material.Source)
	}
	name := strings.TrimPrefix(material.Source, "Tool.")
	name = strings.ReplaceAll(name, "_", " ")
	return strings.ToLower(name)
}

// formatBuildable returns a buildable key as a lower-case
// name (House.Construction.js formatBuildable).
func formatBuildable(key string) string {
	return strings.ToLower(strings.ReplaceAll(key, "_", " "))
}

// furnitureCreationText returns the build menu's text for a
// piece (House.Construction.js furnitureCreationText
// :1453-1460): the cache's name, then up to four material
// lines, four lines whatever the count.
func (s *shared) furnitureCreationText(buildable *Buildable) string {
	name := buildable.Name
	if name == "" {
		name = formatBuildable(buildable.Key)
	}
	materials := make([]string, 0, 4)
	for i, material := range buildable.Materials {
		if i >= 4 {
			break
		}
		materials = append(materials, fmt.Sprintf("%s: %d", s.materialName(material), material.Amount))
	}
	for len(materials) < 4 {
		materials = append(materials, "")
	}
	return name + "|" + strings.Join(materials, "<br>")
}

// hotspotChoices returns what a hotspot offers in its build
// menu, named groups expanded
// (House.Construction.js hotspotChoices :1461-1466).
func (s *shared) hotspotChoices(hotspotKey string) []*Buildable {
	if !s.tablesOK() {
		return nil
	}
	hotspot := s.tables.HotspotByKey[hotspotKey]
	if hotspot == nil {
		return nil
	}
	var choices []*Buildable
	for _, key := range hotspot.Buildables {
		keys := furnitureGroups[key]
		if keys == nil {
			keys = []string{key}
		}
		for _, expanded := range keys {
			buildable := s.tables.BuildableByKey[expanded]
			if buildable != nil && buildable.MenuRowID != 0 {
				choices = append(choices, buildable)
			}
		}
	}
	return choices
}

// chooseFurniture opens the build menu for a hotspot
// (House.Construction.js chooseFurniture :1468-1495).
// CS2 TREATMENT: Go has no CS2 runner, so the list is
// driven with explicit frames, as the bank/shop interfaces
// do: the interface is sent, then client script 1404 once
// per choice (index+1, menuRowId, level, creation text,
// buildable?1:0) and script 1406 once (count, 0), with the
// flags range over the list. Scripts 1404/1406 are
// client-side scripts that resolve the preview item and name
// through furniture DB table 110 — they run on the client,
// not on the server, so no server CS2 is needed. Hidden
// pieces are only reached as an upgrade of what's there.
func (s *shared) chooseFurniture(p *game.Player, house *House, target *furnitureTarget) {
	if p == nil || house == nil || target == nil || !s.tablesOK() {
		return
	}
	inst := s.houseInstance(house)
	var existing string
	if inst != nil {
		if placement := inst.getFurnitureAtTarget(target); placement != nil {
			existing = placement.buildableKey
		}
	}
	var choices []*Buildable
	for _, buildable := range s.hotspotChoices(target.hotspotKey) {
		if buildable.Hidden {
			upgrades := false
			for _, material := range buildable.Materials {
				if material.Source == existing {
					upgrades = true
					break
				}
			}
			if !upgrades {
				continue
			}
		}
		choices = append(choices, buildable)
	}
	if len(choices) == 0 {
		sendInterfaceRemoval(p)
		p.SendMessage("This construction hotspot does not have a buildable configured yet.")
		return
	}
	sendInterface(p, s.tables.FurnitureBuildInterface)
	for i, buildable := range choices {
		_, problem := s.getBuildMaterials(p, house, target, buildable)
		buildableFlag := 1
		if problem != nil {
			buildableFlag = 0
		}
		sendClientScript(p, FurnitureEntryScript,
			game.ClientScriptInt(i+1),
			game.ClientScriptInt(buildable.MenuRowID),
			game.ClientScriptInt(buildable.Level),
			game.ClientScriptString(s.furnitureCreationText(buildable)),
			game.ClientScriptInt(buildableFlag))
	}
	sendClientScript(p, FurnitureListScript, game.ClientScriptInt(len(choices)), game.ClientScriptInt(0))
	sendInterfaceFlagsRange(p, s.tables.FurnitureBuildListUID, 1, len(choices), 1)
	s.pendingFurniture[p] = &pendingFurnitureMenu{house: house, target: target, choices: choices}
}

// closeFurnitureMenu handles the build menu closing
// (House.Construction.js closeFurnitureMenu :1497-1501):
// the list script suspends normal chat input while the
// number shortcuts are active, so closing restores it.
func (s *shared) closeFurnitureMenu(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if ptr, ok := payload.(*game.InterfaceClosedEvent); ok && ptr != nil {
			event = *ptr
		} else {
			return
		}
	}
	if event.Player == nil || !s.tablesOK() {
		return
	}
	if event.InterfaceID != s.tables.FurnitureBuildInterface {
		return
	}
	if _, ok := s.pendingFurniture[event.Player]; !ok {
		return
	}
	delete(s.pendingFurniture, event.Player)
	restoreChatInput(event.Player)
}

// selectFurnitureFromInterface handles a pick on the build
// menu (House.Construction.js selectFurnitureFromInterface
// :1503-1513): script 1405 sends a one-based choice index.
func (s *shared) selectFurnitureFromInterface(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if event.GroupID != s.tables.FurnitureBuildInterface || event.ChildID != 2 {
		return false
	}
	pending, ok := s.pendingFurniture[event.Player]
	if !ok || pending == nil {
		return false
	}
	if event.Action <= 0 || event.Action > len(pending.choices) {
		return false
	}
	choice := pending.choices[event.Action-1]
	if houseFor(event.Player) != pending.house || !isBuildingMode(event.Player) {
		return false
	}
	sendInterfaceRemoval(event.Player)
	s.buildFurniture(event.Player, pending.house, pending.target, choice)
	return true
}

// handleFurnitureInterface dispatches interface clicks to
// the furniture build menu.
func (s *shared) handleFurnitureInterface(event *plugins.InterfaceActionClickEvent) bool {
	return s.selectFurnitureFromInterface(event)
}

// openBuildMenu opens the build menu for a hotspot click
// (House.Construction.js openBuildMenu :1515-1523).
func (s *shared) openBuildMenu(p *game.Player, object plugins.GameObject) bool {
	if p == nil || object == nil {
		return false
	}
	house := houseFor(p)
	if house == nil || !isBuildingMode(p) {
		return false
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return false
	}
	target := inst.getFurnitureTarget(object.Location(), object.ID())
	if target == nil {
		return false
	}
	s.chooseFurniture(p, house, target)
	return true
}

// tryRemoveFurniture handles a "Remove" click on built
// furniture (House.Construction.js tryRemoveFurniture
// :1525-1553): "Really remove it?", and the Yes is silent.
// A piece whose removal costs the player something warns
// first (the portal nexus).
func (s *shared) tryRemoveFurniture(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if actionText(event) != "remove" {
		return false
	}
	p := event.Player
	house := houseFor(p)
	typ := 10
	if event.Object != nil {
		typ = event.Object.Type()
	}
	if house == nil || !isBuildingMode(p) {
		return false
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return false
	}
	placement := inst.getFurnitureAt(event.Location, event.ObjectID, typ)
	if placement == nil {
		return false
	}
	target := &furnitureTarget{
		position:       placement.position,
		hotspotKey:     placement.hotspotKey,
		sourceObjectID: placement.sourceObjectID,
		localX:         placement.localX,
		localY:         placement.localY,
		typ:            placement.typ,
		face:           placement.face,
	}
	if !inst.canRemoveFurniture(target) {
		refuse(p, messageBox("Your house must have at least one exit portal."))
		return true
	}
	confirm := func() {
		s.api.SendMultiChatboxPrompt(p, "Really remove it?",
			"Yes", plugins.PromptCallback(func(player *game.Player, index int, label string) {
				if houseFor(player) != house || !isBuildingMode(player) {
					return
				}
				if !inst.canRemoveFurniture(target) {
					refuse(player, messageBox("Your house must have at least one exit portal."))
					return
				}
				removed := inst.getFurnitureAtTarget(target)
				if removed == nil {
					return
				}
				removedBuildable := s.tables.BuildableByKey[removed.buildableKey]
				inst.removeFurniture(target)
				player.PerformAnimation(s.tables.RemoveAnimationID, 0)
				s.rebuildHouse(player, house)
				s.emitEvent("construction:furniture-removed", FurnitureRemovedEvent{Player: player, House: house, Furniture: removedBuildable})
			}),
			"No", plugins.PromptCallback(func(player *game.Player, index int, label string) {}))
	}
	removal := FurnitureRemovingEvent{Player: p, House: house, Furniture: s.tables.BuildableByKey[placement.buildableKey], Location: event.Location}
	s.emitEvent("construction:furniture-removing", &removal)
	if removal.Warning != "" {
		warn(p, removal.Warning, confirm)
		return true
	}
	confirm()
	return true
}

// actionText returns the clicked action's text, lower-cased
// (House.Construction.js handleFurnitureAction reads
// definition.getInteractions()[clickType-1]).
func actionText(event *plugins.ObjectInteractionEvent) string {
	if event == nil {
		return ""
	}
	if event.Option != "" {
		return strings.ToLower(event.Option)
	}
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			return strings.ToLower(interactions[event.ClickType-1])
		}
	}
	return ""
}

// onObject handles hotspot clicks: the garden centrepiece in
// normal mode exits the house; otherwise the build menu
// opens (House.Construction.js onObject :1555-1559).
func (s *shared) onObject(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if event.ObjectID == s.tables.GardenCenterpieceHotspotID && !isBuildingMode(event.Player) {
		s.exitHouse(event.Player)
		return true
	}
	return s.openBuildMenu(event.Player, event.Object)
}

// onItemOnObject handles items used on house objects
// (House.Construction.js onItemOnObject :1561-1570): altars
// and storage are Slice C1/D (fail closed here); a
// tinderbox or marren till on a burner lights it (Slice C1);
// a hammer or saw opens the build menu.
func (s *shared) onItemOnObject(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(event.Player) == nil {
		return false
	}
	if event.ItemID == s.tables.TinderboxID || event.ItemID == s.extraIDs().marrentill {
		// GAP: burners are Slice C1 (Altars.lightHouseBurner).
		event.Player.SendMessage("There is nothing to light here.")
		event.Handled = true
		return true
	}
	if !containsInt(s.tables.Hammers, event.ItemID) && event.ItemID != s.tables.SawID {
		return false
	}
	return s.openBuildMenu(event.Player, event.Object)
}

// handleFurnitureAction handles furniture actions: sit-on,
// remove, upgrade, and the Slice C1/D actions
// (House.Construction.js handleFurnitureAction :1572-1593).
func (s *shared) handleFurnitureAction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	house := houseFor(event.Player)
	if house == nil {
		return false
	}
	switch actionText(event) {
	case "sit-on":
		if s.sitOnChair(event) {
			event.Handled = true
			return true
		}
	case "remove":
		if s.tryRemoveFurniture(event) {
			event.Handled = true
			return true
		}
	case "upgrade":
		if !isBuildingMode(event.Player) {
			event.Player.SendMessage("Only the owner can upgrade furniture in building mode.")
			event.Handled = true
			return true
		}
		inst := s.houseInstance(house)
		if inst == nil {
			return false
		}
		typ := 10
		if event.Object != nil {
			typ = event.Object.Type()
		}
		saved := inst.getFurnitureAt(event.Location, event.ObjectID, typ)
		if saved == nil {
			return false
		}
		target := &furnitureTarget{
			position:       saved.position,
			hotspotKey:     saved.hotspotKey,
			sourceObjectID: saved.sourceObjectID,
			localX:         saved.localX,
			localY:         saved.localY,
			typ:            saved.typ,
			face:           saved.face,
		}
		s.chooseFurniture(event.Player, house, target)
		event.Handled = true
		return true
	}
	// GAP: Servants.useServantFurniture, Portals.useHousePortal,
	// Altars.lightHouseBurner, Storage.open/closeHouseFurniture
	// and Storage.openHouseStorage are Slice C1/D; those
	// actions fall through unhandled here.
	return false
}

// ---------------------------------------------------------------------------
// Chairs (House.Construction.js :1595-1690)
// ---------------------------------------------------------------------------

// isSeatedForDinner reports whether the player is sitting at
// a dining bench in their house
// (House.Construction.js isSeatedForDinner :1600-1604).
func (s *shared) isSeatedForDinner(p *game.Player) bool {
	seat := s.seated[p]
	if seat == nil || !seat.sitting {
		return false
	}
	if !containsString(diningBenches, seat.buildable) {
		return false
	}
	house := houseFor(p)
	return house != nil && house == seat.house && p.Location() == seat.location
}

// chairFront returns the tile in front of a chair: the
// diagonal offsets for type 11, else the cardinal ones
// (House.Construction.js chairFront :1606-1611).
func chairFront(object plugins.GameObject) game.Location {
	if object == nil {
		return game.Location{}
	}
	var offsets [][2]int
	if object.Type() == 11 {
		offsets = [][2]int{{-1, -1}, {-1, 1}, {1, 1}, {1, -1}}
	} else {
		offsets = [][2]int{{0, -1}, {-1, 0}, {0, 1}, {1, 0}}
	}
	dx, dy := offsets[object.Face()&3][0], offsets[object.Face()&3][1]
	loc := object.Location()
	return game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z}
}

// routeHouseChair routes a sit-on click to the chair's front
// (House.Construction.js routeHouseChair :1613-1618): the
// player stands first, and the destination becomes the
// chair's front for parlour chairs and dining benches.
func (s *shared) routeHouseChair(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.standFromChair(event.Player)
	if event.Definition == nil {
		return
	}
	interactions := event.Definition.Interactions()
	action := ""
	if event.ClickType >= 1 && event.ClickType <= len(interactions) {
		action = strings.ToLower(interactions[event.ClickType-1])
	}
	if action != "sit-on" {
		return
	}
	house := houseFor(event.Player)
	if house == nil || event.Object == nil {
		return
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	furniture := inst.getFurnitureAt(event.Object.Location(), event.ObjectID, event.Object.Type())
	if furniture == nil {
		return
	}
	if containsString(parlourChairs, furniture.buildableKey) || containsString(diningBenches, furniture.buildableKey) {
		front := chairFront(event.Object)
		event.Destination = &front
	}
}

// standFromChair stands the player up from a chair
// (House.Construction.js standFromChair :1620-1631). The Go
// engine has no skill-animation state (see appearance.go:
// "no skill-animation state exists in Go"), so the ready
// pose cannot be held as an idle override — the sit is
// driven by the chair_sit animation instead, and standing
// resets the animation.
func (s *shared) standFromChair(p *game.Player) {
	if p == nil {
		return
	}
	seat := s.seated[p]
	if seat == nil {
		return
	}
	delete(s.seated, p)
	if anim := p.Animation(); anim != nil && (anim.ID == s.extraIDs().chairSitAnim || anim.ID == seat.ready) {
		p.PerformAnimation(65535, 0)
	}
}

// sitOnChair sits the player on a parlour chair, throne or
// dining bench (House.Construction.js sitOnChair :1633-1664).
// The player must be standing at the chair's front; an
// occupied chair refuses.
func (s *shared) sitOnChair(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	house := houseFor(p)
	if house == nil {
		return false
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return false
	}
	furniture := inst.getFurnitureAt(event.Location, event.ObjectID, event.Object.Type())
	if furniture == nil {
		return false
	}
	chairIndex := indexOfString(parlourChairs, furniture.buildableKey)
	benchIndex := indexOfString(diningBenches, furniture.buildableKey)
	throneIndex := indexOfString(thrones, furniture.buildableKey)
	if chairIndex < 0 && benchIndex < 0 && throneIndex < 0 {
		return false
	}
	front := chairFront(event.Object)
	// ObjectActionPacketListener routes first; never seat a
	// distant or stale click.
	if p.Location() != front {
		return true
	}
	if seat := s.seated[p]; seat != nil && seat.location == event.Location && seat.objectID == event.ObjectID {
		return true
	}
	for other, seat := range s.seated {
		if other == p || seat == nil {
			continue
		}
		if seat.location != event.Location || seat.objectID != event.ObjectID {
			continue
		}
		otherLoc := seat.location
		if !seat.sitting {
			otherLoc = seat.front
		}
		if other.Location() == otherLoc {
			p.SendMessage("Someone is already sitting there.")
			return true
		}
	}
	s.standFromChair(p)
	ready := 0
	switch {
	case throneIndex >= 0 && throneIndex < len(s.extraIDs().throneReadyAnims):
		ready = s.extraIDs().throneReadyAnims[throneIndex]
	case benchIndex >= 0 && benchIndex < len(s.extraIDs().benchReadyAnims):
		ready = s.extraIDs().benchReadyAnims[benchIndex]
	case chairIndex >= 0 && chairIndex < len(s.extraIDs().chairReadyAnims):
		ready = s.extraIDs().chairReadyAnims[chairIndex]
	}
	s.seated[p] = &chairSeat{
		house:     house,
		location:  event.Location,
		front:     front,
		objectID:  event.ObjectID,
		typ:       event.Object.Type(),
		buildable: furniture.buildableKey,
		ready:     ready,
		sitCycle:  s.cycle() + chairTurnTicks,
	}
	face := game.Location{X: front.X + (front.X - event.Location.X), Y: front.Y + (front.Y - event.Location.Y), Z: front.Z}
	p.SetPositionToFace(&face)
	p.PerformAnimation(65535, 0)
	return true
}

// processChair runs once a tick for a seated player
// (House.Construction.js processChair :1666-1689): stands
// them when the seat is gone or they moved away, and seats
// them at the sit cycle. GAP: the ready pose is a skill
// animation in TS; Go has no skill-animation state, so the
// sit plays the chair_sit animation instead of holding the
// ready pose.
func (s *shared) processChair(p *game.Player) {
	if p == nil {
		return
	}
	seat := s.seated[p]
	if seat == nil {
		return
	}
	inst := s.houseInstance(seat.house)
	if inst == nil || inst.destroyed() {
		s.standFromChair(p)
		return
	}
	expected := seat.location
	if !seat.sitting {
		expected = seat.front
	}
	if p.Location() != expected {
		s.standFromChair(p)
		return
	}
	// TS compares the saved furniture object identity; the Go
	// save model records buildable keys, so the seat is gone
	// when the piece at its tile is gone or changed.
	if placement := inst.getFurnitureAt(seat.location, seat.objectID, seat.typ); placement == nil || placement.buildableKey != seat.buildable {
		s.standFromChair(p)
		return
	}
	if anim := p.Animation(); anim != nil && anim.ID != s.extraIDs().chairSitAnim && anim.ID != seat.ready && (seat.sitting || anim.ID != 65535) {
		s.standFromChair(p)
		return
	}
	if !seat.sitting && s.cycle() >= seat.sitCycle {
		seat.sitting = true
		game.MovePlayerTo(p, seat.location)
		p.SetPositionToFace(&seat.front)
		p.PerformAnimation(s.extraIDs().chairSitAnim, 0)
	}
}

// openHouseDoor toggles a house door (House.Construction.js
// openHouseDoor :1691-1695, the "door:toggle" half).
func (s *shared) openHouseDoor(event *doors.DoorToggleEvent) {
	if event == nil || event.Player == nil {
		return
	}
	inst := s.instanceFor(event.Player)
	if inst == nil {
		return
	}
	if inst.toggleDoor(event.ObjectID, event.Location) {
		event.Handled = true
	}
}

// ---------------------------------------------------------------------------
// Registration
// ---------------------------------------------------------------------------

// registerFurniture registers the furniture hooks
// (House.Construction.js attach :1963-1971: furniture clicks
// remove on first/second/fifth, hotspot clicks open the
// build menu on first/second/fifth, the generic furniture
// action handler, and the chair route). The coordinator
// wires register() to call this at merge; it is not called
// from anywhere in this slice.
func (s *shared) registerFurniture(api *plugins.Api) {
	// Without tables (NoCache mode) there are no hotspot or
	// furniture ids to bind; the hooks below still register
	// (the registerServants precedent).
	var hotspotIDs []int
	var furnitureIDs []int
	if s.tables != nil {
		for id := range s.tables.HotspotByObjectID {
			hotspotIDs = append(hotspotIDs, id)
		}
		for _, buildable := range s.tables.BuildableByKey {
			for _, id := range buildable.ObjectIDs {
				if id >= 0 && !containsInt(furnitureIDs, id) {
					furnitureIDs = append(furnitureIDs, id)
				}
			}
		}
	}
	// Empty id lists are an invalid registration (the hub logs
	// a warning and skips them), so bind the click hooks only
	// when there are ids — in NoCache mode there are none.
	if len(hotspotIDs) > 0 {
		api.OnObjectFirstClick(hotspotIDs, s.onObject)
		api.OnObjectSecondClick(hotspotIDs, s.onObject)
		api.OnObjectFifthClick(hotspotIDs, s.onObject)
	}
	if len(furnitureIDs) > 0 {
		api.OnObjectFirstClick(furnitureIDs, s.tryRemoveFurniture)
		api.OnObjectSecondClick(furnitureIDs, s.tryRemoveFurniture)
		api.OnObjectFifthClick(furnitureIDs, s.tryRemoveFurniture)
	}
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) { s.handleFurnitureAction(event) })
	api.OnObjectRoute(s.routeHouseChair)
	api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) { s.onItemOnObject(event) }, nil)
	api.OnCustomEvent("interface:closed", s.closeFurnitureMenu)
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func indexOfString(list []string, value string) int {
	for i, item := range list {
		if item == value {
			return i
		}
	}
	return -1
}

// minInt lives in servants.go (shared by every unit in this
// package).

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
