package achievementdiaries

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Diary rewards that note an NPC's drops, marked on
// npc-drops:roll (NotedDrops.AchievementDiaries.js +
// NotedDrops.FremennikDiary.js; OSRS Wiki, each diary page
// and the NPC's own):
//   - Desert, easy: the goats and billy goats' horns.
//   - Falador, hard: the Giant Mole's skin and claw.
//   - Karamja, elite: red dragonhide from the red dragons,
//     and the bars of the bronze, iron and steel dragons, in
//     the Brimhaven Dungeon.
//   - Wilderness, elite: the dragon bones of dragons killed
//     in the Wilderness, except the King Black Dragon's.
//   - Fremennik, elite: the Dagannoth Kings' bones.
//   - Fremennik, hard: the adamantite bars of the God Wars
//     Dungeon's aviansie. Aviansie in the Wilderness (its God
//     Wars Dungeon) always drop them noted, whatever the
//     diary; anywhere else they drop unnoted.
//
// The Wiki also lets Pirate Jackie the Fruit switch the
// Karamja bars off, the Lesser Fanatic switch the Wilderness
// bones (and the lava dragon bones) off or on, and Thorodin
// switch the Dagannoth bones off; those toggles are not here
// (no capture of their lines, and the dialogue is
// generated), so the rewards are always on — as in TS.
//
// Tier completion is read from this package's own progress
// (TS asks diary:is-complete, which this package answers).
// Wilderness membership reads the levelled strips
// (wildernessLevelAt, the Wilderness diary precedent): the
// zero game.Wilderness has no zone boundaries installed, so
// IsInLocation would always answer false.
const (
	goatHornItemID       = 9735
	moleClawItemID       = 7416
	moleSkinItemID       = 7418
	redDragonhideItemID  = 1749
	bronzeBarItemID      = 2349
	ironBarItemID        = 2351
	steelBarItemID       = 2353
	dragonBonesItemID    = 536
	adamantiteBarItemID  = 2361
	dagannothBonesItemID = 6729
)

// Brimhaven Dungeon bounds for the Karamja elite reward
// (NotedDrops' box, wider than the diary task's).
var notedBrimhavenDungeon = area{2600, 2760, 9400, 9600, -1}

// notedDropRule is one NotedDrops rule: the diary tier that
// earns it, the drops it notes, and where/for whom (all
// optional).
type notedDropRule struct {
	diary      string
	tier       string
	npcs       map[string]bool
	exceptNPCs map[string]bool
	items      map[int]bool
	area       *area
	wilderness bool
}

var notedDropRules = []notedDropRule{
	{diary: "desert", tier: "easy",
		npcs:  map[string]bool{"Goat": true, "Billy Goat": true},
		items: map[int]bool{goatHornItemID: true}},
	{diary: "falador", tier: "hard",
		npcs:  map[string]bool{"Giant Mole": true},
		items: map[int]bool{moleSkinItemID: true, moleClawItemID: true}},
	{diary: "karamja", tier: "elite",
		npcs:  map[string]bool{"Red dragon": true},
		items: map[int]bool{redDragonhideItemID: true},
		area:  &notedBrimhavenDungeon},
	{diary: "karamja", tier: "elite",
		npcs: map[string]bool{
			"Bronze dragon": true, "Iron dragon": true, "Steel dragon": true,
		},
		items: map[int]bool{
			bronzeBarItemID: true, ironBarItemID: true, steelBarItemID: true,
		},
		area: &notedBrimhavenDungeon},
	{diary: "wilderness", tier: "elite",
		items:      map[int]bool{dragonBonesItemID: true},
		wilderness: true,
		exceptNPCs: map[string]bool{"King Black Dragon": true}},
}

// diaryTierComplete is the diary:is-complete answer for one
// tier, fail-closed without tables.
func (s *state) diaryTierComplete(player *game.Player, diaryKey, tier string) bool {
	t := s.tablesOrNil()
	if t == nil || player == nil {
		return false
	}
	diary := t.ByKey[diaryKey]
	if diary == nil {
		return false
	}
	return s.isTierComplete(player, diary, tier)
}

func (s *state) notedRuleApplies(rule notedDropRule, player *game.Player, npc *game.NPC, name string, itemID int) bool {
	if !rule.items[itemID] {
		return false
	}
	if rule.npcs != nil && !rule.npcs[name] {
		return false
	}
	if rule.exceptNPCs[name] {
		return false
	}
	at := npc.Location()
	if rule.area != nil && !insideAnyPlane(at, *rule.area) {
		return false
	}
	if rule.wilderness && wildernessLevelAt(at) <= 0 {
		return false
	}
	return s.diaryTierComplete(player, rule.diary, rule.tier)
}

// fremennikNotesDrop is NotedDrops.FremennikDiary's
// notesDrop: Dagannoth King bones (elite) and aviansie
// adamantite bars (hard; always in the Wilderness).
func (s *state) fremennikNotesDrop(player *game.Player, npc *game.NPC, npcID, itemID int) bool {
	switch {
	case itemID == dagannothBonesItemID && dagannothKingTaskByID[npcID] != "":
		return s.diaryTierComplete(player, fremennikDiary, "elite")
	case itemID == adamantiteBarItemID && npcDefinitionName(npc) == "Aviansie":
		at := npc.Location()
		if wildernessLevelAt(at) > 0 {
			return true
		}
		return inGodWarsDungeon(at) &&
			s.diaryTierComplete(player, fremennikDiary, "hard")
	}
	return false
}

// notedDropsRoll marks the rolled drops a completed diary
// tier notes, in place on the roll event.
func (s *state) notedDropsRoll(payload any) {
	event, ok := payload.(*npcdrops.RollEvent)
	if !ok || event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	player, npc := event.Killer, event.NPC
	npcID := event.NpcID
	if npcID == 0 {
		npcID = npc.ContentID()
	}
	name := npcDefinitionName(npc)
	for i := range event.Drops {
		drop := &event.Drops[i]
		if drop.Noted {
			continue
		}
		if s.fremennikNotesDrop(player, npc, npcID, drop.ItemID) {
			drop.Noted = true
			continue
		}
		for _, rule := range notedDropRules {
			if s.notedRuleApplies(rule, player, npc, name, drop.ItemID) {
				drop.Noted = true
				break
			}
		}
	}
}

// registerNotedDrops wires both NotedDrops modules' one
// npc-drops:roll listener.
func (s *state) registerNotedDrops(api *plugins.Api) {
	api.OnCustomEvent("npc-drops:roll", s.notedDropsRoll)
}
