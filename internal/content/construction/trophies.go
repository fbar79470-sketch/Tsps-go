package construction

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Trophies.Construction.js (287 lines): the skill
// hall trophy cases — mount heads, XP (trophy-experience.json,
// trophyExperience in tables_data.go).
//
// The menu lists each trophy under Basic, Superior or Elite
// by level and reads varps if1 (the display's wood, 1-3),
// if2 (the trophy shown), if3 (2 for heads, 4 for fish) and
// if4 (a bit per trophy the owner has mounted). A stuffed
// item clicked in the side panel is mounted for good (its
// experience, the display shows it); Display shows a mounted
// one again; Examine gives "<name>: Requires level #
// Construction." Boss heads offer their combat experience
// first.

// trophyDisplay is one trophy display buildable.
type trophyDisplay struct {
	kind string // "head" or "fish"
	tier int    // 1-3
}

var trophyDisplays = map[string]trophyDisplay{
	"HEAD_DISPLAY_TEAK":     {kind: "head", tier: 1},
	"HEAD_DISPLAY_MAHOGANY": {kind: "head", tier: 2},
	"HEAD_DISPLAY_GILDED":   {kind: "head", tier: 3},
	"FISH_DISPLAY_OAK":      {kind: "fish", tier: 1},
	"FISH_DISPLAY_TEAK":     {kind: "fish", tier: 2},
	"FISH_DISPLAY_MAHOGANY": {kind: "fish", tier: 3},
}

// trophyWoods are the display woods by kind, in tier order
// (Trophies.Construction.js:18).
var trophyWoods = map[string][]string{
	"head": {"teak", "mahogany", "gilded"},
	"fish": {"oak", "teak", "mahogany"},
}

// trophy is one menu trophy (Trophies.Construction.js:27-44).
type trophy struct {
	key        int
	row        int
	name       string
	display    string // "head" or "fish"
	item       int    // the stuffed item id
	menuItem   int
	level      int
	locs       map[int]int // tier -> shown loc id
	experience TrophyXP
}

// trophyList caches the menu trophies, built from enum 5215
// + the furniture DB table.
var trophyList struct {
	sync.Mutex
	loaded bool
	byKey  map[int]*trophy
	byItem map[int]*trophy
	list   []*trophy
}

// trophies builds (once) the menu trophy list
// (Trophies.Construction.js:24-44).
func (s *shared) trophies() []*trophy {
	trophyList.Lock()
	defer trophyList.Unlock()
	if trophyList.loaded {
		return trophyList.list
	}
	trophyList.loaded = true
	trophyList.byKey = map[int]*trophy{}
	trophyList.byItem = map[int]*trophy{}
	defs := s.defs()
	if defs == nil {
		return nil
	}
	fishVals, _ := defs.GetEnumValues(5214)
	fish := map[int]bool{}
	for _, v := range fishVals {
		if id, ok := v.(int32); ok {
			fish[int(id)] = true
		} else if id, ok := v.(int); ok {
			fish[id] = true
		}
	}
	values, err := defs.GetEnumValues(5215)
	if err != nil {
		return nil
	}
	keys := make([]int, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	furnitureTable, _, _ := defs.GetDbTableId("furniture")
	materialCol, _, _ := defs.GetDbColumn(furnitureTable, "material_cost")
	nameCol, _, _ := defs.GetDbColumn(furnitureTable, "name")
	modelCol, _, _ := defs.GetDbColumn(furnitureTable, "model_obj")
	levelCol, _, _ := defs.GetDbColumn(furnitureTable, "level_requirement")
	planks := map[int]bool{}
	for _, name := range []string{"plank_oak", "plank_teak", "plank_mahogany", "gold_leaf", "any_nails"} {
		if id, ok, _ := defs.GetObjId(name); ok {
			planks[id] = true
		}
	}
	for _, key := range keys {
		rowID, ok := cache.ParamInt(values, key)
		if !ok {
			continue
		}
		row, err := defs.GetDbRow(rowID)
		if err != nil || row == nil {
			continue
		}
		rowName, _, _ := defs.GetDbRowName(rowID)
		display := "head"
		if fish[key] {
			display = "fish"
		}
		base := strings.TrimPrefix(rowName, "poh_trophy_")
		base = strings.TrimSuffix(base, "_head")
		locs := map[int]int{}
		for tier, wood := range trophyWoods[display] {
			if id, ok, _ := defs.GetLocId(fmt.Sprintf("poh_trophy_%s_%s", base, wood)); ok && id > 0 {
				locs[tier+1] = id
			}
		}
		materials := row.Column(materialCol)
		item := -1
		for i := 0; i+1 < len(materials); i += 2 {
			if id := numInt(materials[i]); !planks[id] {
				item = id
			}
		}
		name := base
		if cols := row.Column(nameCol); len(cols) > 0 {
			if str, ok := cols[0].(string); ok && str != "" {
				name = str
			}
		}
		menuItem := -1
		if cols := row.Column(modelCol); len(cols) > 0 {
			menuItem = numInt(cols[0])
		}
		level := 1
		if cols := row.Column(levelCol); len(cols) > 1 {
			level = numInt(cols[1])
		}
		t := &trophy{
			key: key, row: rowID, name: name, display: display,
			item: item, menuItem: menuItem, level: level, locs: locs,
		}
		if xp, ok := trophyExperience[rowName]; ok {
			t.experience = xp
		}
		trophyList.list = append(trophyList.list, t)
		trophyList.byKey[key] = t
		if item > 0 {
			trophyList.byItem[item] = t
		}
	}
	return trophyList.list
}

// lowestTrophyTier is the lowest wood tier that shows a
// trophy (Trophies.Construction.js lowestTier).
func lowestTrophyTier(t *trophy) int {
	lowest := 0
	for tier := range t.locs {
		if lowest == 0 || tier < lowest {
			lowest = tier
		}
	}
	return lowest
}

// mountedTrophies returns the player's mounted trophy keys
// (Trophies.Construction.js:81-83).
func mountedTrophies(p *game.Player) map[int]bool {
	out := map[int]bool{}
	raw, _ := p.GetAttribute("construction:trophies").([]any)
	for _, v := range raw {
		out[numInt(v)] = true
	}
	return out
}

func setMountedTrophies(p *game.Player, mounted map[int]bool) {
	keys := make([]any, 0, len(mounted))
	for k := range mounted {
		keys = append(keys, k)
	}
	p.SetAttribute("construction:trophies", keys)
}

// trophyMenu is a player's open trophy menu.
type trophyMenu struct {
	house   *House
	pos     RoomPosition
	room    *RoomSave
	hotspot string
	display trophyDisplay
}

// trophyMenus are the open trophy menus, keyed by player.
var trophyMenus sync.Map // *game.Player -> *trophyMenu

// displayAt returns the trophy display an event clicked
// (Trophies.Construction.js:111-116).
func (s *shared) displayAt(ev *plugins.ObjectInteractionEvent) *trophyMenu {
	if ev == nil || ev.Player == nil {
		return nil
	}
	house, pos, room, b, hotspot := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return nil
	}
	display, ok := trophyDisplays[b.Key]
	if !ok {
		return nil
	}
	return &trophyMenu{house: house, pos: pos, room: room, hotspot: hotspot, display: display}
}

// trophiesOption opens the trophy menu
// (Trophies.Construction.js:118-125).
func (s *shared) trophiesOption(ev *plugins.ObjectInteractionEvent) bool {
	found := s.displayAt(ev)
	if found == nil {
		return false
	}
	p := ev.Player
	if found.house.Owner != p {
		p.SendMessage("Only the owner of the house can change the trophies.")
		return true
	}
	s.openTrophyMenu(p, found)
	return true
}

// openTrophyMenu opens poh_trophy_menu + poh_trophy_side
// (Trophies.Construction.js:127-138).
func (s *shared) openTrophyMenu(p *game.Player, found *trophyMenu) {
	trophyMenus.Store(p, found)
	mounted := mountedTrophies(p)
	bits := 0
	for key := range mounted {
		bits |= 1 << key
	}
	shown := numInt(extraMap(found.house.Save, "c1-trophy")[furnitureKey(found.pos, found.hotspot)])
	if shown == 0 {
		shown = -1
	}
	sendVarp(p, s.varpID("if1"), found.display.tier)
	sendVarp(p, s.varpID("if2"), shown)
	typeID := 2
	if found.display.kind == "fish" {
		typeID = 4
	}
	sendVarp(p, s.varpID("if3"), typeID)
	sendVarp(p, s.varpID("if4"), bits)
	p.SendInterface(s.ifaceID("poh_trophy_menu"))
	if w, ok := p.Session.(interface {
		SendSubInterface(targetUID, groupID, typ int)
	}); ok {
		w.SendSubInterface(s.componentID("toplevel_osrs_stretch:sidemodal"), s.ifaceID("poh_trophy_side"), 3)
	}
}

// closeTrophyMenu closes a trophy menu
// (Trophies.Construction.js:140-145).
func (s *shared) closeTrophyMenu(p *game.Player) {
	trophyMenus.Delete(p)
	p.CloseInterface(s.ifaceID("poh_trophy_menu"))
	p.CloseInterface(s.ifaceID("poh_trophy_side"))
}

// trophyInterfaceClick handles the menu tiers and the side
// panel (Trophies.Construction.js:147-166).
func (s *shared) trophyInterfaceClick(ev *plugins.InterfaceActionClickEvent) {
	if ev == nil || ev.Player == nil || !ev.HasGroupID {
		return
	}
	menuIface := s.ifaceID("poh_trophy_menu")
	sideIface := s.ifaceID("poh_trophy_side")
	isMenu := ev.GroupID == menuIface && ev.HasChildID && (ev.ChildID == 4 || ev.ChildID == 5 || ev.ChildID == 6)
	isSide := ev.GroupID == sideIface && ev.HasChildID && ev.ChildID == 0
	if !isMenu && !isSide {
		return
	}
	ev.Handled = true
	p := ev.Player
	raw, ok := trophyMenus.Load(p)
	if !ok {
		return
	}
	found := raw.(*trophyMenu)
	if houseFor(p) != found.house {
		s.closeTrophyMenu(p)
		return
	}
	if isSide {
		trophyList.Lock()
		t, ok := trophyList.byItem[ev.ItemID]
		trophyList.Unlock()
		if !ok || t == nil {
			p.SendMessage("You can't mount that here.")
			return
		}
		s.mountTrophy(p, found, t)
		return
	}
	trophyList.Lock()
	var t *trophy
	for _, entry := range trophyList.list {
		if entry.menuItem == ev.ItemID {
			t = entry
			break
		}
	}
	trophyList.Unlock()
	if t == nil {
		return
	}
	op := ev.OpID
	if !ev.HasOpID {
		op = ev.Action
	}
	if op == 0 {
		op = 1
	}
	if op > 1 {
		p.SendMessage(fmt.Sprintf("%s: Requires level %d Construction.", t.name, t.level))
		return
	}
	if !mountedTrophies(p)[t.key] {
		p.SendMessage(fmt.Sprintf("You haven't mounted %s yet.", strings.ToLower(t.name)))
		return
	}
	s.showTrophy(p, found, t)
}

// needWood refuses a trophy the display's wood cannot show
// (Trophies.Construction.js:168-171).
func (s *shared) needWood(p *game.Player, display trophyDisplay, t *trophy) {
	wood := trophyWoods[display.kind][lowestTrophyTier(t)-1]
	kind := "head"
	if display.kind == "fish" {
		kind = "fish"
	}
	p.SendMessage(fmt.Sprintf("You'd need a %s mount to display that %s.", wood, kind))
}

// showTrophy displays a mounted trophy
// (Trophies.Construction.js:173-183).
func (s *shared) showTrophy(p *game.Player, found *trophyMenu, t *trophy) {
	if t.display != found.display.kind {
		p.SendMessage("That doesn't go on this display.")
		return
	}
	loc, ok := t.locs[found.display.tier]
	if !ok {
		s.needWood(p, found.display, t)
		return
	}
	s.closeTrophyMenu(p)
	p.PerformAnimation(s.seqID("reach_forward_high"), 0)
	extraMap(found.house.Save, "c1-trophy")[furnitureKey(found.pos, found.hotspot)] = t.key
	extraMap(found.house.Save, "c1-trophy-display")[furnitureKey(found.pos, found.hotspot)] = loc
}

// mountTrophy mounts a stuffed item
// (Trophies.Construction.js:185-200).
func (s *shared) mountTrophy(p *game.Player, found *trophyMenu, t *trophy) {
	if t.display != found.display.kind {
		p.SendMessage("That doesn't go on this display.")
		return
	}
	if skillLevel(p, game.SkillConstruction) < t.level {
		p.SendMessage(fmt.Sprintf("You need a Construction level of %d to mount that.", t.level))
		return
	}
	if _, ok := t.locs[found.display.tier]; !ok {
		if t.experience.Combat != nil {
			s.combatOffer(p, found, t, func() { s.needWood(p, found.display, t) })
			return
		}
		s.needWood(p, found.display, t)
		return
	}
	if t.experience.Combat == nil {
		s.installTrophy(p, found, t, true)
		return
	}
	s.closeTrophyMenu(p)
	s.combatOffer(p, found, t, func() {
		pairs := []any{
			"Yes", func() { s.installTrophy(p, found, t, true) },
			"No", func() { s.installTrophy(p, found, t, false) },
		}
		s.multiPrompt(p, "Take the combat experience?", pairs...)
	})
}

// combatOffer shows the boss-head combat XP offer
// (Trophies.Construction.js:202-209).
func (s *shared) combatOffer(p *game.Player, found *trophyMenu, t *trophy, then func()) {
	s.closeTrophyMenu(p)
	xp := 0
	if t.experience.Combat != nil {
		xp = t.experience.Combat["ATTACK"]
	}
	chain := game.NewDialogueChainBuilder().Add(
		game.NewItemStatementDialogue(0, t.item,
			fmt.Sprintf("You can get %d XP in Defence, Attack, Strength,<br>Ranged and Magic for installing that head.", xp)))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() { then() })))
	p.GetDialogueManager().StartDialogues(chain)
}

// installTrophy installs a mounted trophy
// (Trophies.Construction.js:210-227).
func (s *shared) installTrophy(p *game.Player, found *trophyMenu, t *trophy, withCombat bool) {
	if houseFor(p) != found.house || !p.Inventory().Contains(t.item) {
		return
	}
	p.Inventory().Delete(t.item, 1)
	p.Inventory().RefreshItems()
	if t.experience.Construction != nil {
		p.Skills().AddExperiences(game.SkillConstruction, *t.experience.Construction)
	}
	if t.experience.Slayer != nil {
		p.Skills().AddExperiences(game.SkillSlayer, *t.experience.Slayer)
	}
	if t.experience.Fishing != nil {
		p.Skills().AddExperiences(game.SkillFishing, *t.experience.Fishing)
	}
	if withCombat && t.experience.Combat != nil {
		for name, xp := range t.experience.Combat {
			if skill, ok := combatSkillByName(name); ok {
				p.Skills().AddExperiences(skill, xp)
			}
		}
	}
	mounted := mountedTrophies(p)
	mounted[t.key] = true
	setMountedTrophies(p, mounted)
	s.showTrophy(p, found, t)
	s.schedule(2, func() {
		if houseFor(p) == found.house {
			s.openTrophyMenu(p, found)
		}
	})
}

// combatSkillByName maps a combat skill name to its id.
func combatSkillByName(name string) (int, bool) {
	switch strings.ToUpper(name) {
	case "ATTACK":
		return game.SkillAttack, true
	case "DEFENCE":
		return game.SkillDefence, true
	case "STRENGTH":
		return game.SkillStrength, true
	case "RANGED":
		return game.SkillRanged, true
	case "MAGIC":
		return game.SkillMagic, true
	}
	return 0, false
}

// talkToTrophy talks to a mounted Kurask / KQ head
// (Trophies.Construction.js:229-247).
func (s *shared) talkToTrophy(ev *plugins.ObjectInteractionEvent) bool {
	found := s.displayAt(ev)
	if found == nil {
		return false
	}
	shown := numInt(extraMap(found.house.Save, "c1-trophy")[furnitureKey(found.pos, found.hotspot)])
	if shown == 0 {
		return false
	}
	trophyList.Lock()
	t := trophyList.byKey[shown]
	trophyList.Unlock()
	if t == nil {
		return false
	}
	p := ev.Player
	switch t.name {
	case "Kurask head":
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewNpcDialogue(0, s.npcID("slayer_kursk_1"), "I KILL YOU!!!")))
		return true
	case "KQ head":
		s.talkToKQHead(p, found.house)
		return true
	}
	return false
}

// talkToKQHead plays the mounted KQ head's transcript
// (Trophies.Construction.js:250-287). The owner gets the
// desert diary task; a guest is answered with the owner's
// kill. Named-playback speakers carry DefinitionName +
// DefinitionID via NewNpcDialogue's definition resolution
// (the Phase 54 lesson).
func (s *shared) talkToKQHead(p *game.Player, house *House) {
	kq := s.npcID("kalphite_queen")
	chain := game.NewDialogueChainBuilder()
	if house.Owner == p {
		s.emitEvent("diary:task", map[string]any{"player": p, "diary": "desert", "task": "speak-to-the-kq-head-in-your-poh"})
		chain.Add(game.NewNpcDialogue(0, kq, "Soft-thing! How dare you approach the queen of the kalphite?"))
		chain.Add(game.NewPlayerDialogue(1, "I killed you, remember?"))
		chain.Add(game.NewNpcDialogue(2, kq, "Yes, you killed this queen, but by now another will have risen up! One kalphite may die but the hive goes on!"))
		chain.Add(game.NewNpcDialogue(3, kq, "The kalphite race grows stronger every day, and our young feed on the blood of the soft-things that invade from above!"))
		chain.Add(game.NewNpcDialogue(4, kq, "Someday we will overrun the world again and all soft creatures will die. But we will reserve the worst fate for those who have killed a queen and hung her head in their house."))
		chain.Add(game.NewNpcDialogue(5, kq, "We will lay our eggs in your brain and you will not die until it explodes and a million kalphite emerge to make a grand hive of all the world!"))
		chain.Add(game.NewOptionDialogue(6, &kqHeadChoice{player: p, npcID: kq},
			"You don't scare me!", "Please don't kill me!"))
	} else {
		owner := "The owner"
		if house.Owner != nil {
			owner = house.Owner.GetDisplayName()
		}
		chain.Add(game.NewNpcDialogue(0, kq, "Soft-thing! How dare you approach the queen of the kalphite?"))
		chain.Add(game.NewPlayerDialogue(1, fmt.Sprintf("%s killed you! I can do what I like.", owner)))
		chain.Add(game.NewNpcDialogue(2, kq, fmt.Sprintf("%s killed me but you could not. My successor will be as strong as me. Come down to meet her, she is unafraid.", owner)))
		chain.Add(game.NewEndDialogue(3))
	}
	p.GetDialogueManager().StartDialogues(chain)
}

// kqHeadChoice answers the KQ head's option
// (Trophies.Construction.js:267-283). Go delivers options
// 0-based (DialogueOptionFirst is the first line), so brave
// is the first option.
type kqHeadChoice struct {
	player *game.Player
	npcID  int
}

func (c *kqHeadChoice) ExecuteOption(option game.DialogueOption) {
	brave := option == game.DialogueOptionFirst
	p := c.player
	chain := game.NewDialogueChainBuilder()
	if brave {
		chain.Add(game.NewPlayerDialogue(0, "You don't scare me!"))
		chain.Add(game.NewNpcDialogue(1, c.npcID, "Your pitiful misplaced confidence is irrelevant. You will all die!"))
	} else {
		chain.Add(game.NewPlayerDialogue(0, "Please don't kill me!"))
		chain.Add(game.NewNpcDialogue(1, c.npcID, "Ha ha ha! It is too late for pleading now, pathetic mammal! Your fate is sealed!"))
	}
	chain.Add(game.NewEndDialogue(2))
	p.GetDialogueManager().StartDialogues(chain)
}

// registerTrophies wires the trophy displays
// (Trophies.Construction.js attachTrophies:289-295).
func (s *shared) registerTrophies(api *plugins.Api) {
	api.PersistAttribute("construction:trophies", []any{})
	names := map[string]bool{
		"Teak display": true, "Mahogany display": true,
		"Gilded display": true, "Oak display": true,
	}
	// The mounted locs' own names ("Vorkath head") differ
	// from the menu's ("Vorkath's Head"); they are added
	// once the trophy list is built from the cache.
	for _, t := range s.trophies() {
		for _, loc := range t.locs {
			if defs := s.defs(); defs != nil {
				if obj := defs.GetObject(loc); obj != nil && obj.Name != "" {
					names[obj.Name] = true
				}
			}
		}
	}
	for name := range names {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Trophies": func(ev *plugins.ObjectInteractionEvent) bool { return s.trophiesOption(ev) },
			"Talk-to":  func(ev *plugins.ObjectInteractionEvent) bool { return s.talkToTrophy(ev) },
		})
	}
	api.OnInterfaceActionClick(func(ev *plugins.InterfaceActionClickEvent) {
		s.trophyInterfaceClick(ev)
	})
	api.OnCustomEvent("interface:close", func(payload any) {
		if m, ok := payload.(map[string]any); ok {
			if p, ok := m["player"].(*game.Player); ok {
				s.closeTrophyMenu(p)
			}
		}
	})
}
