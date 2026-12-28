package areas

import (
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// DraynorGuardTree.plugin.js: the tree west of Draynor bank
// (wom_tree) with a guard (wom_bankguard) hiding in it.
// Chop down swings then stops as he complains (no logs, never
// felled); Talk to branches on the heard-robbery attribute
// (set by the bank guard's line via npc-dialogue:line, synced
// to the wom_bankjob varbit); stew for 30 coins, empty bowl
// dropped 25 ticks later; other items waved away.
const (
	guardHeardAttr    = "draynor-bank-robbery:heard"
	guardEatingAttr   = "draynor-guard-tree:eating"
	guardChoppingAttr = "draynor-guard-tree:chopping"
	guardStewReward   = 30
	guardEatingTicks  = 25
	guardChopTicks    = 2
	guardRobberyLine  = "Someone smashed the wall when they were robbing the bank."
)

// guardBowlTiles are the recorded tiles the empty bowl lands
// on beside the tree, one at random; it is owner-only and
// despawns after 75 ticks, never turning public.
var guardBowlTiles = []game.Location{
	{X: 3084, Y: 3245, Z: 0}, {X: 3083, Y: 3244, Z: 0}, {X: 3083, Y: 3246, Z: 0},
}

const guardBowlDespawnTicks = 75

var guardChopLines = []string{
	"Ooooch!",
	"Oi!",
	"Watch what you're doing with that axe, you nit!",
	"You'll blow my cover! I'm meant to be hidden!",
	"Will you stop that?",
	"Don't draw attention to me!",
	"Hey - gerroff me!",
	"Ow! That really hurt!",
}

var chatSeqNames = []string{
	"chatneu1", "chatneu2", "chatcon1", "chatlaugh1", "chatang1",
	"chatang2", "chatsad1", "chatsad2", "chatquiz1", "chatquiz3",
	"chathap1", "chathap2", "chatshifty1", "chatshock1",
}

// guardLine is [speaker, text, chathead seq name].
type guardLine struct {
	player bool
	text   string
	seq    string
}

func (s *state) guardLines(lines []guardLine) []dialogueLine {
	ids := s.resolveIDs()
	out := make([]dialogueLine, len(lines))
	for i, line := range lines {
		out[i] = dialogueLine{
			player: line.player, npcID: ids.guardNPC, name: "Guard",
			text: line.text, anim: ids.seqs[line.seq],
		}
	}
	return out
}

func (s *state) guardSay(p *game.Player, lines []guardLine, after func(index int) game.Dialogue) {
	say(p, s.guardLines(lines), after)
}

type guardOption struct {
	text string
	run  func(p *game.Player)
}

func (s *state) guardChoose(p *game.Player, options []guardOption) func(index int) game.Dialogue {
	labels := make([]string, len(options))
	for i, option := range options {
		labels[i] = option.text
	}
	return func(index int) game.Dialogue {
		return chooseEntry(index, "What would you like to say?", labels, func(chosen int) {
			if chosen < 0 || chosen >= len(options) {
				closeDialogue(p)
				return
			}
			options[chosen].run(p)
		})
	}
}

func (s *state) guardRobberyQuestions() []guardOption {
	return []guardOption{
		{"This is about the bank robbery, right?", func(p *game.Player) {
			s.guardSay(p, []guardLine{
				{true, "This is about the bank robbery, right?", "chatneu1"},
				{false, "Yes, that's right. We're keeping the suspect under tight observation for the moment.", "chatneu2"},
				{true, "Can't you just... I dunno... arrest him?", "chatcon1"},
				{false, "I'm not meant to discuss the case. You know what confidentiality rules are like.", "chatneu2"},
				{true, "Fair enough.", "chatneu1"},
			}, nil)
		}},
		{"You're not being very subtle up there.", func(p *game.Player) {
			s.guardSay(p, []guardLine{
				{true, "You're not being very subtle up there.", "chatlaugh1"},
				{false, "I'd be doing a lot better if nits like you didn't come crowding around me all day!", "chatang2"},
				{true, "But your legs are hanging down!", "chatlaugh1"},
				{false, "Go away!", "chatang1"},
				{true, "Please yourself!", "chatsad1"},
			}, nil)
		}},
		{"Can I do anything to help?", func(p *game.Player) {
			s.guardSay(p, []guardLine{
				{true, "Can I do anything to help?", "chatquiz1"},
				{false, "That's very kind of you. I'd rather like a nice bowl of stew, if you could fetch me one. I don't get many meal breaks.", "chatquiz3"},
				{true, "You want a bowl of stew?", "chatcon1"},
				{false, "If you wouldn't mind...", "chathap1"},
				{true, "I'll think about it!", "chatshifty1"},
			}, nil)
		}},
	}
}

var guardNotHeardLines = []guardLine{
	{true, "What's this all about?", "chatquiz1"},
	{false, "Hadn't you heard? You'd better go and talk to the other guard, the one by the bank door. He'll tell you all about it.", "chatneu1"},
	{false, "Go on, ask him what's wrong with the bank wall. He loves when people ask him that.", "chatneu1"},
	{true, "Ok, if you say so..", "chatneu1"},
}

func (s *state) guardStartThanks(p *game.Player, lines []guardLine) {
	lines = append(lines, guardLine{false,
		"Gosh, that's very kind of you! Here, have a few coins for your trouble...", "chathap2"})
	s.guardSay(p, lines, func(index int) game.Dialogue {
		return game.NewActionDialogue(index, game.DialogueActionFunc(func() {
			s.guardTakeStew(p)
		}))
	})
}

func (s *state) guardTakeStew(p *game.Player) {
	ids := s.resolveIDs()
	closeDialogue(p)
	if attrBool(p, guardEatingAttr) || !p.Inventory().Contains(ids.stew) {
		return
	}
	p.Inventory().DeleteNumber(ids.stew, 1)
	p.Inventory().Adds(ids.coins, guardStewReward)
	game.SendSound(p, game.SoundFoodEat)
	p.SetAttribute(guardEatingAttr, true)
	s.after(guardEatingTicks, func() { s.guardDropBowl(p) })
}

func (s *state) guardDropBowl(p *game.Player) {
	p.SetAttribute(guardEatingAttr, false)
	if !p.IsRegistered() {
		return
	}
	p.SendMessage("The guard drops the empty bowl out of the tree!")
	tile := guardBowlTiles[0]
	if s.rand != nil {
		tile = guardBowlTiles[int(s.rand()*float64(len(guardBowlTiles)))%len(guardBowlTiles)]
	}
	s.dropForPlayerDespawn(p, s.resolveIDs().bowl, tile, guardBowlDespawnTicks)
	game.SendSound(p, game.SoundDropItem)
}

func (s *state) guardTalkTo(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	p.SetAttribute(guardChoppingAttr, nil)
	ids := s.resolveIDs()
	if attrBool(p, guardEatingAttr) {
		s.guardSay(p, []guardLine{
			{true, "I think I should leave him in peace to finish his stew!", "chatneu1"},
		}, nil)
		return true
	}
	if ids.stew >= 0 && p.Inventory().Contains(ids.stew) {
		s.guardSay(p, []guardLine{
			{true, "Hello?", "chatquiz1"},
			{false, "Yes, what do you... I say, is that stew for me?", "chatneu1"},
		}, s.guardChoose(p, []guardOption{
			{"Ok, take the stew!", func(p *game.Player) {
				s.guardStartThanks(p, []guardLine{{true, "Ok, take the stew!", "chathap1"}})
			}},
			{"No, I want to keep this stew!", func(p *game.Player) {
				s.guardSay(p, []guardLine{
					{true, "No, I want to keep this stew!", "chatneu1"},
					{false, "Fair enough. But if you change your mind, I'll probably still be here.", "chatsad2"},
				}, nil)
			}},
		}))
		return true
	}
	opening := []guardLine{
		{true, "Hello?", "chatquiz1"},
		{false, "Ssshhh! What do you want?", "chatang1"},
		{true, "Well, it's not every day you see a man up a tree.", "chatquiz1"},
		{false, "I'm trying to observe a suspect. Leave me alone!", "chatang1"},
	}
	if attrBool(p, guardHeardAttr) {
		s.guardSay(p, opening, s.guardChoose(p, s.guardRobberyQuestions()))
	} else {
		s.guardSay(p, append(opening, guardNotHeardLines...), nil)
	}
	return true
}

func (s *state) guardChopDown(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	request := &woodcutting.AxeRequest{Player: p}
	s.emitEvent("woodcutting:axe", request)
	if request.Axe == nil {
		p.SendMessage(woodcutting.NoAxeMessage)
		return true
	}
	if p.GetAttribute(guardChoppingAttr) != nil {
		return true
	}
	swing := &struct{}{}
	p.SetAttribute(guardChoppingAttr, swing)
	at := p.Location()
	if event.Object != nil {
		loc := event.Object.Location()
		p.SetPositionToFace(&loc)
	}
	p.PerformAnimation(request.Axe.AnimationID, 0)
	s.after(guardChopTicks, func() {
		if p.GetAttribute(guardChoppingAttr) != swing {
			return
		}
		p.SetAttribute(guardChoppingAttr, nil)
		if !p.IsRegistered() || p.Location() != at {
			return
		}
		p.PerformAnimation(-1, 0)
		game.SendSound(p, game.SoundPlayerGettingHit)
		line := guardChopLines[int(s.rand()*float64(len(guardChopLines)))]
		s.guardSay(p, []guardLine{{false, line, "chatshock1"}}, nil)
	})
	return true
}

func (s *state) guardUseItem(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.ObjectID != s.resolveIDs().treeLoc {
		return
	}
	event.Handled = true
	p := event.Player
	p.SetAttribute(guardChoppingAttr, nil)
	if attrBool(p, guardEatingAttr) {
		s.guardSay(p, []guardLine{
			{true, "I think I should leave him in peace to finish his stew!", "chatneu1"},
		}, nil)
		return
	}
	if event.ItemID == s.resolveIDs().stew {
		s.guardStartThanks(p, []guardLine{{true, "Here's some stew.", "chathap1"}})
		return
	}
	s.guardSay(p, []guardLine{
		{false, "Why the demoninikin are you waving THAT at me?", "chatang1"},
		{true, "Sorry, I thought you'd like it.", "chatneu1"},
		{false, "Erm... No thanks! Now, if you don't mind, I'm trying to observe this suspect!", "chatang1"},
		{true, "Sorry!", "chatneu1"},
	}, nil)
}

// guardBankGuardLine: the bank guard's robbery story marks
// the player as having heard about it.
func (s *state) guardBankGuardLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != s.resolveIDs().guardNPC || event.Text != guardRobberyLine {
		return
	}
	if attrBool(event.Player, guardHeardAttr) {
		return
	}
	event.Player.SetAttribute(guardHeardAttr, true)
	s.guardSendBankJob(event.Player)
}

func (s *state) guardSendBankJob(p *game.Player) {
	if p == nil || !attrBool(p, guardHeardAttr) {
		return
	}
	if vb := s.resolveIDs().bankJobVB; vb >= 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(vb, 1)
		}
	}
}

// DraynorGuardTreePlugin is the registered plugin value.
var DraynorGuardTreePlugin = plugins.Plugin{
	Name:        "DraynorGuardTree",
	Description: "The Draynor Village tree with a guard hiding in it: Chop down gets a complaint instead of logs, Talk to and the stew he asks for.",
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.PersistAttribute(guardHeardAttr, false)
		// Definitions install before hub Load (pluginwiring);
		// without cache the tree id is unknown and the click
		// hooks fail closed (item-on-tree still checks live).
		if treeID := shared.resolveIDs().treeLoc; treeID >= 0 {
			api.OnObjectFirstClick([]int{treeID}, shared.guardChopDown)
			api.OnObjectSecondClick([]int{treeID}, shared.guardTalkTo)
		}
		api.OnItemOnObject(shared.guardUseItem, nil)
		api.OnCustomEvent("npc-dialogue:line", shared.guardBankGuardLine)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			shared.guardSendBankJob(event.Player)
		})
	},
}
