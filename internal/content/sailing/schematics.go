// The boat schematics (schematics/): parts and facilities
// whose schematic is unread can't be built. Schematics are
// dug up in lockboxes (schematics_acquisition.go) and
// handed out by Ava and Elder Raley
// (schematics_sources.go); reading one learns it.
package sailing

import (
	"encoding/json"
	"fmt"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

const (
	attrSchematicsKey   = "sailing:schematics"
	soundSchematicRead  = 2655
	inventoryInterface  = 3214
	ballisticSchematic  = "ballistic_attractor"
	bosunsSchematic     = "bosuns_workbench"
	schematicNeededText = "You need to find and read the relevant schematic before you can build that."
)

// schematicResolved is one schematic row with its cache
// ids resolved (schematics/Common.Schematics.js).
type schematicResolved struct {
	row          *SchematicRow
	learnedVB    int
	buildRowIDs  []int
	boxClosed    int
	boxOpen      int
	boxUnlocked  int
	hintItemID   int
	hintItemName string
	keyItemID    int
}

// schematicsState is the persistent {learned, opened}
// attribute (schematics/Common.Schematics.js).
type schematicsState struct {
	Learned []string `json:"learned"`
	Opened  []string `json:"opened"`
}

// resolveSchematics resolves every schematic row's cache
// ids once (unresolved pieces stay -1).
func (s *shared) resolveSchematics() []schematicResolved {
	st := s.shipyardState
	if st.schematicsResolved {
		return st.schematics
	}
	st.schematicsResolved = true
	st.seqDig, st.seqOpenChest, st.inventoryItemsUID = -1, -1, -1
	if !s.ready() || s.tables.defs == nil {
		return nil
	}
	defs := s.tables.defs
	varbit := func(name string) int {
		if id, ok, err := defs.GetVarbitId(name); err == nil && ok {
			return id
		}
		return -1
	}
	loc := func(name string) int {
		if id, ok, err := defs.GetLocId(name); err == nil && ok {
			return id
		}
		return -1
	}
	obj := func(name string) int {
		if id, ok, err := defs.GetObjId(name); err == nil && ok {
			return id
		}
		return -1
	}
	for i := range s.tables.Schematics {
		row := &s.tables.Schematics[i]
		resolved := schematicResolved{
			row:         row,
			learnedVB:   varbit(row.Learned),
			boxClosed:   loc(row.Box.Closed),
			boxOpen:     loc(row.Box.Open),
			boxUnlocked: varbit(row.Box.Unlocked),
			hintItemID:  obj(row.Box.HintItem),
			keyItemID:   obj(row.Box.KeyItem),
		}
		for _, buildRow := range row.BuildRows {
			if id, ok, err := defs.GetDbRowId(buildRow); err == nil && ok {
				resolved.buildRowIDs = append(resolved.buildRowIDs, id)
			}
		}
		if resolved.hintItemID >= 0 {
			if item := defs.GetItem(resolved.hintItemID); item != nil {
				resolved.hintItemName = item.Name
			}
		}
		st.schematics = append(st.schematics, resolved)
	}
	if id, ok, err := defs.GetSeqId("human_dig"); err == nil && ok {
		st.seqDig = id
	}
	if id, ok, err := defs.GetSeqId("human_openchest"); err == nil && ok {
		st.seqOpenChest = id
	}
	if id, ok, err := defs.GetComponentId("inventory:items"); err == nil && ok {
		st.inventoryItemsUID = id
	}
	return st.schematics
}

// schematicStateOf reads the player's schematics attribute.
func schematicStateOf(p *game.Player) schematicsState {
	state := schematicsState{}
	value := p.GetAttribute(attrSchematicsKey)
	if value == nil {
		return state
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return state
	}
	_ = json.Unmarshal(raw, &state)
	return state
}

// saveSchematicState writes the schematics attribute.
func saveSchematicState(p *game.Player, state schematicsState) {
	p.SetAttribute(attrSchematicsKey, map[string]any{
		"learned": stringsOrEmpty(state.Learned),
		"opened":  stringsOrEmpty(state.Opened),
	})
}

func stringsOrEmpty(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func hasKey(values []string, key string) bool {
	for _, value := range values {
		if value == key {
			return true
		}
	}
	return false
}

// schematicLearned reports whether a schematic is learned.
func schematicLearned(p *game.Player, row *SchematicRow) bool {
	return hasKey(schematicStateOf(p).Learned, row.Key)
}

// schematicOpened reports whether a schematic's box was
// opened.
func schematicOpened(p *game.Player, row *SchematicRow) bool {
	return hasKey(schematicStateOf(p).Opened, row.Key)
}

// markSchematicLearned learns a schematic: the attribute
// and its varbit (schematics/Common.Schematics.js markLearned).
func (s *shared) markSchematicLearned(p *game.Player, resolved schematicResolved) {
	state := schematicStateOf(p)
	if !hasKey(state.Learned, resolved.row.Key) {
		state.Learned = append(state.Learned, resolved.row.Key)
		saveSchematicState(p, state)
	}
	if resolved.learnedVB >= 0 {
		sendVarbit(p, resolved.learnedVB, 1)
	}
}

// markSchematicOpened marks a schematic's box opened: the
// attribute and its unlocked varbit (markOpened).
func (s *shared) markSchematicOpened(p *game.Player, resolved schematicResolved) {
	state := schematicStateOf(p)
	if !hasKey(state.Opened, resolved.row.Key) {
		state.Opened = append(state.Opened, resolved.row.Key)
		saveSchematicState(p, state)
	}
	if resolved.boxUnlocked >= 0 {
		sendVarbit(p, resolved.boxUnlocked, 1)
	}
}

// restoreSchematicVarbits sends the learned and opened
// varbits (schematics/Common.Schematics.js restore).
func (s *shared) restoreSchematicVarbits(p *game.Player) {
	state := schematicStateOf(p)
	for _, resolved := range s.resolveSchematics() {
		if resolved.learnedVB >= 0 {
			value := 0
			if hasKey(state.Learned, resolved.row.Key) {
				value = 1
			}
			sendVarbit(p, resolved.learnedVB, value)
		}
		if resolved.row.Box.Closed != "" && resolved.boxUnlocked >= 0 {
			value := 0
			if hasKey(state.Opened, resolved.row.Key) {
				value = 1
			}
			sendVarbit(p, resolved.boxUnlocked, value)
		}
	}
}

// ownsItem reports whether the player has an item: in the
// inventory, in any bank tab, or worn
// (schematics/Common.Schematics.js has).
func ownsItem(p *game.Player, itemID int) bool {
	if itemID < 0 {
		return false
	}
	if inventory := p.Inventory(); inventory != nil && inventory.GetAmount(itemID) > 0 {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	if equipment := p.Equipment(); equipment != nil && equipment.GetAmount(itemID) > 0 {
		return true
	}
	return false
}

// canItemRead reports whether an item click can read a
// schematic: from the inventory, the clicked slot holding
// it, and the player free (schematics/Common.Schematics.js
// canItemRead).
func (s *shared) canItemRead(event *plugins.PluginItemActionEvent, itemID int) bool {
	p := event.Player
	if p == nil || playerBusy(p) {
		return false
	}
	s.resolveSchematics()
	if event.InterfaceID != inventoryInterface && event.InterfaceID != s.shipyardState.inventoryItemsUID {
		return false
	}
	inventory := p.Inventory()
	if inventory == nil {
		return false
	}
	held := inventory.ItemAt(event.Slot)
	return held.ID() == itemID && held.Amount() > 0
}

// schematicItemBox shows an item box dialogue
// (schematics/Common.Schematics.js itemBox).
func schematicItemBox(p *game.Player, itemID int, text string) {
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, text)))
}

// readSchematic is a schematic's Read: learn it and
// discard it (schematics/Unlocks.Schematics.js readSchematic).
func (s *shared) readSchematic(resolved schematicResolved) plugins.ItemActionHandler {
	return func(event *plugins.PluginItemActionEvent) bool {
		p := event.Player
		if !s.canItemRead(event, resolved.row.ItemID) {
			return true
		}
		if schematicLearned(p, resolved.row) {
			p.SendMessage("You already know everything this schematic can teach you.")
			return true
		}
		p.Inventory().DeleteAtSlot(event.Slot, 1, false)
		s.markSchematicLearned(p, resolved)
		p.Inventory().RefreshItems()
		sendSoundVol(p, soundSchematicRead, 1, 0)
		schematicItemBox(p, resolved.row.ItemID, fmt.Sprintf(
			"You read the schematic. It details how to build <col=000080>%s<col=000000> on boats. You take in everything the schematic covers and then discard it.",
			resolved.row.Part))
		return true
	}
}

// readHint is a hint item's Read: the box's directions
// (schematics/Unlocks.Schematics.js directions).
func (s *shared) readHint(event *plugins.PluginItemActionEvent) bool {
	for _, resolved := range s.resolveSchematics() {
		if resolved.hintItemID == event.ItemID {
			if s.canItemRead(event, event.ItemID) {
				schematicItemBox(event.Player, event.ItemID, resolved.row.Box.Directions)
			}
			return true
		}
	}
	return false
}

// schematicCanBuild answers sailing:schematic-can-build: a
// row whose schematic is unread can't be built
// (schematics/Unlocks.Schematics.js canBuild).
func (s *shared) schematicCanBuild(payload any) {
	request, ok := payload.(*schematicCanBuildEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	for _, resolved := range s.resolveSchematics() {
		for _, buildRowID := range resolved.buildRowIDs {
			if buildRowID != request.Row {
				continue
			}
			if schematicLearned(request.Player, resolved.row) {
				return
			}
			allow := false
			request.Allow = &allow
			request.Player.SendMessage(schematicNeededText)
			return
		}
	}
}

// destroyItemPromptEvent is the "destroy-item:prompt"
// query. No destroy-item producer exists in Go yet (the
// hunter pouches precedent), so the answer is registered
// for it and noted as a residual.
type destroyItemPromptEvent struct {
	Player  *game.Player
	ItemID  int
	Warning string
}

// destroyItemPrompt answers the destroy prompt for
// schematics and their keys (schematics/Unlocks.Schematics.js).
func (s *shared) destroyItemPrompt(payload any) {
	request, ok := payload.(*destroyItemPromptEvent)
	if !ok || request == nil {
		return
	}
	for _, resolved := range s.resolveSchematics() {
		if resolved.row.ItemID != request.ItemID && resolved.keyItemID != request.ItemID {
			continue
		}
		switch resolved.row.Key {
		case ballisticSchematic:
			request.Warning = "You'll need to speak to Ava to get another."
		case bosunsSchematic:
			request.Warning = "You'll need to speak to Elder Raley on The Great Conch to get another."
		default:
			request.Warning = "You'll need to find the relevant lockbox again."
		}
		return
	}
}

// collectionLogObtainEvent is the "collection-log:obtain"
// emit (no collection log in Go yet; the emit is kept).
type collectionLogObtainEvent struct {
	Player *game.Player
	ItemID int
	Amount int
	Ensure bool
}

// registerSchematics wires the schematics (schematics/
// Schematics.Schematics.js register).
func (s *shared) registerSchematics() {
	s.api.PersistAttribute(attrSchematicsKey, map[string]any{
		"learned": []string{}, "opened": []string{},
	})
	for _, resolved := range s.resolveSchematics() {
		s.api.OnItemActionNamed(resolved.row.Name, map[string]plugins.ItemActionHandler{
			"Read": s.readSchematic(resolved),
		}, nil)
		if resolved.hintItemName != "" {
			s.api.OnItemActionNamed(resolved.hintItemName, map[string]plugins.ItemActionHandler{
				"Read": s.readHint,
			}, nil)
		}
	}
	s.api.OnCustomEvent("sailing:schematic-can-build", s.schematicCanBuild)
	s.api.OnCustomEvent("destroy-item:prompt", s.destroyItemPrompt)
	s.api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			s.restoreSchematicVarbits(event.Player)
		}
	})
	s.api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		switch event := payload.(type) {
		case *game.Player:
			s.restoreSchematicVarbits(event)
		case game.Player:
			s.restoreSchematicVarbits(&event)
		}
	})
	s.registerSchematicAcquisition()
	s.registerSchematicSources()
}
