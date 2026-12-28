package magearena

import (
	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// magearenaii.go is MageArenaII.MageArena.js: the miniquest's
// state, shared by Kolodion, the Enchanted symbol and the three
// followers. The stage is the cache quest row's varbit
// ma2_progress (6067): 1 on accepting, 2 once Kolodion hands
// over the symbol, 3 once he holds all three remains, 4 when he
// imbues the first cape. The remains he holds are varbits
// 6063-6065 and their sum 6066 (bits 1/2/4); the first imbue
// clears them.

const (
	progressVarbitII    = 6067
	allComponentsVarbit = 6066
	componentsAttribute = "mage-arena-ii:components"
	allComponents       = 7
	mageArenaIIMagic    = 75
)

const (
	stageIINotStarted = 0
	stageIIStarted    = 1
	stageIIHunting    = 2
	stageIIAllRemains = 3
	stageIIComplete   = 4
)

// follower is one god's Mage Arena II follower and its remains
// / cape data.
type follower struct {
	god           *god
	bit           int
	varbit        int
	npcID         int
	spawningID    int // 0 = none (Porazdir)
	remainsID     int
	capeIDs       []int // unimbued forms Kolodion accepts
	imbuedID      int
	handedIn      string
	handInVariant string
	capeVariant   string
	destroyBeing  string
}

// followers in MageArenaII order (Saradomin, Guthix, Zamorak).
var followers = []follower{
	{god: godByKey("saradomin"), bit: 1, varbit: 6063,
		npcID: 7858, spawningID: 5977, remainsID: 21797,
		capeIDs: []int{2412, 15615}, imbuedID: 21791,
		handedIn:      "the Saradominist justiciar",
		handInVariant: "starting-off-bringing-kolodion-the-justiciar-s-hand",
		capeVariant:   "starting-off-using-unimbued-god-capes-on-kolodion-saradomin-cape",
		destroyBeing:  "Saradominist Justiciar"},
	{god: godByKey("guthix"), bit: 2, varbit: 6064,
		npcID: 7859, spawningID: 7513, remainsID: 21798,
		capeIDs: []int{2413, 15616}, imbuedID: 21793,
		handedIn:      "the Guthixian Ent",
		handInVariant: "starting-off-bringing-kolodion-the-ent-s-roots",
		capeVariant:   "starting-off-using-unimbued-god-capes-on-kolodion-guthix-cape",
		destroyBeing:  "Guthixian Ent"},
	{god: godByKey("zamorak"), bit: 4, varbit: 6065,
		npcID: 7860, spawningID: 0, remainsID: 21799,
		capeIDs: []int{2414, 15617}, imbuedID: 21795,
		handedIn:      "the Zamorakian Demon",
		handInVariant: "starting-off-bringing-kolodion-the-demon-s-heart",
		capeVariant:   "starting-off-using-unimbued-god-capes-on-kolodion-zamorak-cape",
		destroyBeing:  "Zamorakian Demon"},
}

func followerByKey(key string) *follower {
	for i := range followers {
		if followers[i].god.key == key {
			return &followers[i]
		}
	}
	return nil
}

func followerByNPC(npcID int) *follower {
	for i := range followers {
		if followers[i].npcID == npcID {
			return &followers[i]
		}
	}
	return nil
}

func followerByRemains(itemID int) *follower {
	for i := range followers {
		if followers[i].remainsID == itemID {
			return &followers[i]
		}
	}
	return nil
}

func followerByCape(itemID int) *follower {
	for i := range followers {
		for _, id := range followers[i].capeIDs {
			if id == itemID {
				return &followers[i]
			}
		}
	}
	return nil
}

func (s *shared) stageII(p *game.Player) int {
	if s.questII == nil {
		return stageIINotStarted
	}
	return s.questII.GetStage(p)
}

func (s *shared) setStageII(p *game.Player, stage int) {
	if s.questII != nil {
		s.questII.SetStage(p, stage)
	}
}

// completeII finishes the miniquest silently, as live.
func (s *shared) completeII(p *game.Player) bool {
	if s.questII == nil {
		return false
	}
	no := false
	return s.questII.Complete(p, quests.CompleteOptions{Scroll: &no, Announce: &no})
}

func componentsOf(p *game.Player) int {
	if p == nil {
		return 0
	}
	return attrInt(p.GetAttribute(componentsAttribute)) & allComponents
}

func holdsRemains(p *game.Player, f *follower) bool {
	return componentsOf(p)&f.bit != 0
}

// setComponents sets what Kolodion holds and its varbits.
func (s *shared) setComponents(p *game.Player, bits int) {
	value := bits & allComponents
	p.SetAttribute(componentsAttribute, value)
	s.sendComponents(p, value)
}

func (s *shared) sendComponents(p *game.Player, value int) {
	for i := range followers {
		held := 0
		if value&followers[i].bit != 0 {
			held = 1
		}
		sendVarbit(p, followers[i].varbit, held)
	}
	sendVarbit(p, allComponentsVarbit, value)
}

func carriesRemains(p *game.Player, f *follower) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().Contains(f.remainsID)
}

// ownsItem: owned anywhere — carried, worn or banked (only one
// enchanted symbol can be owned).
func ownsItem(p *game.Player, itemID int) bool {
	if p == nil {
		return false
	}
	if p.Inventory() != nil && p.Inventory().Contains(itemID) {
		return true
	}
	if p.Equipment() != nil && p.Equipment().Contains(itemID) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil && bank.Contains(itemID) {
			return true
		}
	}
	return false
}

func hasMageArenaMagic(p *game.Player) bool {
	return p != nil && p.Skills() != nil &&
		p.Skills().MaxLevel(game.SkillMagic) >= mageArenaIIMagic
}

const (
	journalIIStart = "I can start this miniquest by speaking to <col=800000>Kolodion</col> in the <col=800000>Mage Arena</col> bank."
	journalIIHunt  = "Kolodion has asked me to bring him the remains of three magical beings in the <col=800000>Wilderness</col>. The <col=800000>enchanted symbol</col> will guide me to them."
	journalIICape  = "Kolodion holds all three remains. I should hand him the <col=800000>god cape</col> I wish to have imbued."
)

func buildJournalII(_ *game.Player, _ *quests.Quest, stage int, _ *quests.Row) []string {
	switch {
	case stage >= stageIIComplete:
		return []string{
			"<str>" + journalIIHunt + "</str>",
			"<str>" + journalIICape + "</str>",
			"", "<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	case stage >= stageIIAllRemains:
		return []string{"<str>" + journalIIHunt + "</str>", journalIICape}
	case stage >= stageIIStarted:
		return []string{journalIIHunt}
	default:
		return []string{journalIIStart}
	}
}

// syncComponentsOnLogin sends Kolodion's held remains, which
// the client reads from their varbits.
func (s *shared) syncComponentsOnLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.sendComponents(event.Player, componentsOf(event.Player))
}

func (s *shared) registerMageArenaII(api *plugins.Api) {
	started, complete := stageIIStarted, stageIIComplete
	s.questII = quests.RegisterQuest(api, quests.QuestDef{
		Key:             "mage_arena_ii",
		Name:            "Mage Arena II",
		VarbitID:        progressVarbitII,
		HasVarbit:       true,
		StartedValue:    &started,
		CompletionValue: &complete,
		QuestPoints:     0,
		OtherRewards:    []string{"The ability to imbue the god capes"},
		BuildJournal:    buildJournalII,
	})
	api.PersistAttribute(componentsAttribute, 0)
	api.OnPlayerLogin(s.syncComponentsOnLogin)
}
