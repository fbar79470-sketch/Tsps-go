package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Curse of the Empty Lord (CurseOfTheEmptyLord.Quest.js,
// 314 lines, members miniquest). Six mysterious ghosts,
// visible only through a ring of visibility and heard only
// with a ghostspeak amulet or Morytania legs 2+, tell
// their story in turn: Valdez, Rennard, Kharrim, Lennissa,
// Dhalak, Viggora. Each gives a ghostly robe piece. Valdez
// draws one of three sequences of spots; every ghost stands
// at all three spots, but only its spot in the player's
// sequence progresses the miniquest.
//
// Progress is varbit 13713 "curseofzaros" (varp 520 bits
// 15-17), complete at 6. The sequence is varbit 815
// "secret_ghost_randomiser" (1-3, persisted attribute);
// varbits 816-821 mark each story heard. The sixteen
// spawned ghosts are secret_ghost1..16. Speech is the
// imported miniquest transcript plus the ghosts' own NPC
// pages. Historian Minas's report/lamp live in Museum;
// Viggora's master clue part asks through
// "curse-of-the-empty-lord:viggora".
//
// Gaps (upstream's own, kept): talking to a ghost before
// the previous one sent the player plays the "wrong
// location" chatter; the reclaim chooser is the native
// item chooser with the six pieces; Desert Treasure /
// Restless Ghost give the ring/amulet so no separate start
// check; 31 Prayer is left to the Edgeville Monastery
// floor's own check.

const (
	celVarp              = 520
	celVarbitProgress    = 13713
	celVarbitSequence    = 815
	celVarbitFirstStory  = 816
	celStageComplete     = 6
	celSequenceAttr      = "curse-of-the-empty-lord:sequence"
	celViggoraEvent      = "curse-of-the-empty-lord:viggora"
	celPage              = "Curse of the Empty Lord"
	celReclaimInterface  = "Ghostly robes reclaim interface"
	celViggoraLastLine   = "He was Zaros."
	celGhostspeakAmulet  = 552  // GHOSTSPEAK_AMULET
	celGhostspeakAmulet2 = 4250 // GHOSTSPEAK_AMULET_2
)

// ROBES in story order: top, gloves, boots, bottom, hood,
// cloak.
var celRobes = []int{6107, 6110, 6106, 6108, 6109, 6111}

var celMoryLegs = map[int]bool{13113: true, 13114: true, 13115: true}

type celGhost struct {
	name     string
	npcID    int
	spawns   []int
	here     []string
	amuletAt int // spawn id where Morytania legs don't work (0 = none)
}

var celGhosts = []celGhost{
	{name: "Valdez", npcID: 3452, spawns: []int{6104}},
	{name: "Rennard", npcID: 3450, spawns: []int{6105, 6106, 6107},
		here: []string{"near the Pirates' Hideout", "in the Wilderness Bandit Camp", "in The Big Heist Lodge"}},
	{name: "Kharrim", npcID: 3453, spawns: []int{6111, 6112, 6113},
		here: []string{"in the Chaos Temple (church)", "in the Graveyard of Shadows", "in the Lava Maze"}},
	{name: "Lennissa", npcID: 3454, spawns: []int{6114, 6115, 6116}, amuletAt: 6114,
		here: []string{"in the Entrana church", "in Port Sarim", "in the Tree Gnome Stronghold"}},
	{name: "Dhalak", npcID: 3451, spawns: []int{6108, 6109, 6110},
		here: []string{"in the Wizards' Tower", "in the Edgeville Monastery", "in the Falador Party Room"}},
	{name: "Viggora", npcID: 3455, spawns: []int{6117, 6122, 6123},
		here: []string{"in the Rogues' Castle", "in the Slayer Tower", "in the Edgeville Dungeon"}},
}

const celViggoraIndex = 5

type celSpawn struct {
	ghost    celGhost
	index    int
	sequence int // 0 for Valdez (null upstream)
}

func celSpawnOf(spawnID int) (celSpawn, bool) {
	for index, ghost := range celGhosts {
		for spot, spawn := range ghost.spawns {
			if spawn == spawnID {
				seq := spot + 1
				if index == 0 {
					seq = 0
				}
				return celSpawn{ghost: ghost, index: index, sequence: seq}, true
			}
		}
	}
	return celSpawn{}, false
}

func celGhostIndexByNPC(npcID int) (int, bool) {
	for index, ghost := range celGhosts {
		if ghost.npcID == npcID {
			return index, true
		}
	}
	return 0, false
}

type curseOfTheEmptyLord struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	telling map[*game.Player]int
}

func (c *curseOfTheEmptyLord) sequenceOf(p *game.Player) int {
	return p81Attr(p, celSequenceAttr)
}

func celWorn(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return 0
	}
	return p.Equipment().ItemAt(slot).ID()
}

func (c *curseOfTheEmptyLord) hears(p *game.Player, spawnID int) bool {
	amulet := celWorn(p, game.AmuletSlot)
	if amulet == celGhostspeakAmulet || amulet == celGhostspeakAmulet2 {
		return true
	}
	found, ok := celSpawnOf(spawnID)
	if ok && found.ghost.amuletAt == spawnID {
		return false
	}
	return celMoryLegs[celWorn(p, game.LegSlot)]
}

func (c *curseOfTheEmptyLord) sendNativeState(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(celVarbitSequence, c.sequenceOf(p))
	stage := c.quest.GetStage(p)
	for index := range celGhosts {
		value := 0
		if stage > index {
			value = 1
		}
		sender.SendVarbit(celVarbitFirstStory+index, value)
	}
}

func celGive(p *game.Player, itemID, amount int) {
	for i := 0; i < amount; i++ {
		if p81FreeSlots(p) > 0 {
			p81Give(p, itemID, 1)
		} else {
			giveReward(p, itemID, 1)
		}
	}
}

// storyTold: robe piece, backstory bit, next stage.
func (c *curseOfTheEmptyLord) storyTold(p *game.Player, index int) {
	if c.quest.GetStage(p) != index {
		return
	}
	delete(c.telling, p)
	celGive(p, celRobes[index], 1)
	if index == celViggoraIndex {
		c.quest.Complete(p, CompleteOptions{})
	} else {
		c.quest.SetStage(p, index+1)
	}
	c.sendNativeState(p)
}

func (c *curseOfTheEmptyLord) drawSequence(p *game.Player) {
	if c.sequenceOf(p) != 0 {
		return
	}
	p.SetAttribute(celSequenceAttr, 1+p81RandInt(3))
	c.sendNativeState(p)
}

type celRoute struct {
	page    string
	variant string
	telling int
	hasTell bool
}

func (c *curseOfTheEmptyLord) variantFor(p *game.Player, spawnID int) (celRoute, bool) {
	found, ok := celSpawnOf(spawnID)
	if !ok {
		return celRoute{}, false
	}
	ghost, index := found.ghost, found.index
	stage := c.quest.GetStage(p)
	own := found.sequence == 0 || found.sequence == c.sequenceOf(p)
	slug := strings.ToLower(ghost.name)
	if !c.hears(p, spawnID) {
		return celRoute{page: ghost.name, variant: "without-a-ghostspeak-amulet"}, true
	}
	if c.quest.IsComplete(p) {
		if own {
			return celRoute{page: ghost.name, variant: "after-curse-of-the-empty-lord"}, true
		}
		return celRoute{page: ghost.name, variant: "speaking-to-the-wrong-" + slug}, true
	}
	if index > stage {
		return celRoute{page: celPage, variant: "talking-to-any-mysterious-ghost-in-the-wrong-location"}, true
	}
	if !own {
		return celRoute{page: ghost.name, variant: "speaking-to-the-wrong-" + slug}, true
	}
	if index == stage {
		return celRoute{page: celPage, variant: "talking-to-" + slug, telling: index, hasTell: true}, true
	}
	return celRoute{page: celPage, variant: "talking-to-" + slug + "-talking-to-" + slug + "-again"}, true
}

func (c *curseOfTheEmptyLord) talkToGhost(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	spawnID := event.NpcID
	route, ok := c.variantFor(p, spawnID)
	if !ok {
		return false
	}
	found, _ := celSpawnOf(spawnID)
	if (found.index == 0 && route.hasTell && route.telling == 0) || c.quest.GetStage(p) > 0 {
		c.drawSequence(p)
	}
	if route.hasTell {
		c.telling[p] = route.telling
	} else {
		delete(c.telling, p)
	}
	return c.rt.startTranscript(p, found.ghost.npcID, route.page, route.variant, event.NPC)
}

func (c *curseOfTheEmptyLord) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if _, ok := celGhostIndexByNPC(event.NpcID); !ok {
		return nil
	}
	switch event.Text {
	case "If the player has level 99 Magic:":
		return p81Answer(event.Player.Skills().MaxLevel(game.SkillMagic) >= 99)
	case "If the player does not have level 99 Magic:":
		return p81Answer(event.Player.Skills().MaxLevel(game.SkillMagic) < 99)
	}
	for _, ghost := range celGhosts[1:] {
		for spot, place := range ghost.here {
			if event.Text == "If "+ghost.name+" is "+place+":" {
				return p81Answer(spot+1 == c.sequenceOf(event.Player))
			}
		}
	}
	return nil
}

// locationGiven: reaching the next ghost's location branch
// in a first talk means the story was told.
func (c *curseOfTheEmptyLord) locationGiven(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	index, telling := c.telling[event.Player]
	if !telling || index == celViggoraIndex {
		return
	}
	if npcIndex, ok := celGhostIndexByNPC(event.NPCID); !ok || npcIndex != index {
		return
	}
	if strings.HasPrefix(event.Text, "If "+celGhosts[index+1].name+" is ") {
		c.storyTold(event.Player, index)
	}
}

func (c *curseOfTheEmptyLord) viggoraFinished(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if index, telling := c.telling[event.Player]; !telling || index != celViggoraIndex {
		return
	}
	if event.NPCID != celGhosts[celViggoraIndex].npcID || strings.TrimSpace(event.Text) != celViggoraLastLine {
		return
	}
	previous := event.After
	player := event.Player
	event.After = func() {
		if previous != nil {
			previous()
		}
		c.storyTold(player, celViggoraIndex)
	}
}

func celGiveFitting(p *game.Player, itemID, amount int) {
	if amount <= 0 {
		return
	}
	count := min(amount, p81FreeSlots(p))
	if count == 0 {
		p.Inventory().Full()
		return
	}
	celGive(p, itemID, count)
}

func (c *curseOfTheEmptyLord) openReclaimMenu(p *game.Player) {
	free := p81FreeSlots(p)
	maxAmount := max(1, free)
	lastAmount := 1
	menu := game.NewCreationMenu("Which piece do you want?", celRobes,
		func(itemID, amount int) { celGiveFitting(p, itemID, amount) },
		game.CreationMenuOptions{MaxAmount: &maxAmount, LastAmount: &lastAmount})
	if p.Session != nil {
		if sender, ok := p.Session.(game.CreationMenuSender); ok {
			lastItem, hasLast := p.CreationMenuLastItem()
			sender.SendCreationMenu(menu, p.ItemName, lastItem, hasLast)
		}
	}
}

func (c *curseOfTheEmptyLord) askRobeTops(p *game.Player) {
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { celGiveFitting(p, celRobes[0], amount) },
	})
	if sender := p81SenderOf(p); sender != nil {
		sender.SendClientScript(108, game.ClientScriptString("How many robe tops do you want?"))
	}
}

var celRobeTopPattern = regexp.MustCompile(`(?i)robe \(top\)`)

func (c *curseOfTheEmptyLord) reclaimRobes(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if _, ok := celGhostIndexByNPC(event.NPCID); !ok || !c.quest.IsComplete(event.Player) {
		return
	}
	player := event.Player
	if event.Action == "open_interface" && event.Target == celReclaimInterface {
		event.Handled = true
		event.End = true
		c.rt.p81Later(player, 1, func() { c.openReclaimMenu(player) })
		return
	}
	if event.Action == "receive" && event.NPCID == celGhosts[0].npcID &&
		celRobeTopPattern.MatchString(event.Text) {
		event.Handled = true
		event.End = true
		c.rt.p81Later(player, 1, func() { c.askRobeTops(player) })
	}
}

func (c *curseOfTheEmptyLord) answerViggora(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	player, _ := request["player"].(*game.Player)
	if player == nil {
		return
	}
	request["ready"] = c.quest.GetStage(player) >= celViggoraIndex
	sequence := c.sequenceOf(player)
	npc, _ := request["npc"].(*game.NPC)
	request["here"] = npc == nil ||
		(sequence > 0 && npc.ContentID() == celGhosts[celViggoraIndex].spawns[sequence-1])
}

var celJournalSteps = []string{
	"Valdez told me how the thief Rennard stole the Staff of Armadyl from him.",
	"Rennard told me how he sold the staff to Kharrim the messenger.",
	"Kharrim told me how the spy Lennissa learned of the staff.",
	"Lennissa told me how she reported to her superior, Dhalak.",
	"Dhalak sent me to find the swordsman Viggora.",
	"Viggora told me how Zamorak betrayed the Empty Lord, Zaros.",
}

var celNextHints = []string{
	"I should find the thief <col=800000>Rennard</col>; Valdez told me where he went.",
	"I should find <col=800000>Kharrim</col>; Rennard told me where he went.",
	"I should find <col=800000>Lennissa</col>; Kharrim told me where she went.",
	"I should find <col=800000>Dhalak</col>; Lennissa told me where she went.",
	"I should find <col=800000>Viggora</col>; Dhalak told me where he went.",
}

func (c *curseOfTheEmptyLord) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage == 0 {
		return []string{
			"I can start this miniquest by talking to the <col=800000>mysterious ghost</col>",
			"at the entrance of <col=800000>Glarial's Tomb</col>, wearing a ring of",
			"visibility and a ghostspeak amulet.",
		}
	}
	lines := make([]string, 0, stage+2)
	for _, line := range celJournalSteps[:min(stage, len(celJournalSteps))] {
		lines = append(lines, "<str>"+line+"</str>")
	}
	if stage >= celStageComplete {
		return append(lines, "", "<col=ff0000>MINIQUEST COMPLETE!</col>")
	}
	return append(lines, "", celNextHints[stage-1])
}

func registerCurseOfTheEmptyLord(rt *runtime, api *plugins.Api) *curseOfTheEmptyLord {
	c := &curseOfTheEmptyLord{rt: rt, api: api, telling: map[*game.Player]int{}}
	c.quest = rt.registerQuest(api, QuestDef{
		Key:             "curse_of_the_empty_lord",
		Name:            celPage,
		VarpID:          celVarp,
		HasVarp:         true,
		VarbitID:        celVarbitProgress,
		HasVarbit:       true,
		StartedValue:    intPtr(1),
		CompletionValue: intPtr(celStageComplete),
		QuestPoints:     0,
		OtherRewards:    []string{"A set of ghostly robes"},
		BuildJournal:    c.journal,
	})
	api.PersistAttribute(celSequenceAttr, 0)
	api.OnNpcInteraction("Mysterious ghost", map[string]plugins.NpcInteractionHandler{
		"Talk-To": c.talkToGhost,
		"Talk-to": c.talkToGhost,
	})
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:condition", c.locationGiven)
	api.OnCustomEvent("npc-dialogue:line", c.viggoraFinished)
	api.OnCustomEvent("npc-dialogue:action", c.reclaimRobes)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if player := bootstrapPlayer(payload); player != nil {
			c.sendNativeState(player)
		}
	})
	api.OnCustomEvent(celViggoraEvent, c.answerViggora)
	return c
}
