package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Alfred Grimhand's Barcrawl (AlfredGrimhandsBarcrawl.Quest.js,
// 595 lines, members miniquest). The guard, the ten drinks and
// the card are played here because the imported transcripts
// have no executable hand-out for the card and several bar
// pages omit the Barcrawl option. Normal bar conversations are
// untouched: a bar is intercepted only while the player
// carries the card, is mid-crawl and has not yet been signed
// there. Per-bar signatures are a persisted attribute; varp 77
// and varbit 13714 are the native client/quest surfaces and
// are re-sent on login.
//
// Stages: 0 unstarted, 1 card held, 2 handed in. No journal
// upstream, 0 quest points; completion is silent (no scroll,
// no announcement).
//
// The hand-built step player below (p85Step) is shared with
// Enter the Abyss: upstream startDialogue steps ({npc},
// {player}, {type:"message"/"action"/"choice"}) played as a
// dialogue chain. A plain message step sends the chat message
// and runs on, exactly as transcript playback does; a message
// with an item shows the item statement box.

type p85StepKind int

const (
	p85StepNPC p85StepKind = iota
	p85StepPlayer
	p85StepMessage
	p85StepItemMessage
	p85StepStatement
	p85StepItemStatement
	p85StepOverhead
	p85StepAction
	p85StepChoice
)

type p85Option struct {
	text  string
	steps []p85Step
}

type p85Step struct {
	kind    p85StepKind
	npcID   int
	text    string
	itemID  int
	action  func(p *game.Player)
	options []p85Option
}

func p85NPC(npcID int, text string) p85Step {
	return p85Step{kind: p85StepNPC, npcID: npcID, text: text}
}
func p85Player(text string) p85Step { return p85Step{kind: p85StepPlayer, text: text} }
func p85Msg(text string) p85Step    { return p85Step{kind: p85StepMessage, text: text} }
func p85ItemMsg(itemID int, text string) p85Step {
	return p85Step{kind: p85StepItemMessage, itemID: itemID, text: text}
}
func p85Statement(text string) p85Step {
	return p85Step{kind: p85StepStatement, text: text}
}
func p85ItemStatement(itemID int, text string) p85Step {
	return p85Step{kind: p85StepItemStatement, itemID: itemID, text: text}
}
func p85Overhead(text string) p85Step {
	return p85Step{kind: p85StepOverhead, text: text}
}
func p85Act(fn func(p *game.Player)) p85Step {
	return p85Step{kind: p85StepAction, action: fn}
}
func p85Opt(text string, steps ...p85Step) p85Option {
	return p85Option{text: text, steps: steps}
}
func p85Choice(options ...p85Option) p85Step {
	return p85Step{kind: p85StepChoice, options: options}
}

// p85OptionAction adapts a func to DialogueOptionAction.
type p85OptionAction func(game.DialogueOption)

func (f p85OptionAction) ExecuteOption(option game.DialogueOption) { f(option) }

// p85Play plays hand-built steps as one dialogue chain. A
// choice branch plays its steps followed by whatever followed
// the choice. An action that opens a different dialogue (a
// statement hand-over) keeps it: the chain only advances when
// the action entry is still current.
func p85Play(p *game.Player, steps []p85Step) {
	if p == nil || len(steps) == 0 {
		return
	}
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	for i, step := range steps {
		index := i
		step := step
		rest := steps[i+1:]
		switch step.kind {
		case p85StepNPC:
			builder.Add(game.NewNpcDialogue(index, step.npcID, step.text))
		case p85StepPlayer:
			builder.Add(game.NewPlayerDialogue(index, step.text))
		case p85StepStatement:
			builder.Add(game.NewStatementDialogue(index, step.text))
		case p85StepItemMessage, p85StepItemStatement:
			builder.Add(game.NewItemStatementDialogue(index, step.itemID, step.text))
		case p85StepMessage, p85StepOverhead, p85StepAction:
			var entry game.Dialogue
			entry = game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				switch step.kind {
				case p85StepMessage:
					p.SendMessage(step.text)
				case p85StepOverhead:
					p.ForceChat(step.text)
				case p85StepAction:
					if step.action != nil {
						step.action(p)
					}
				}
				if manager.GetCurrent() == entry {
					manager.Advance()
				}
			})).WithSelfAdvancing(true)
			builder.Add(entry)
		case p85StepChoice:
			labels := make([]string, len(step.options))
			for j, option := range step.options {
				labels[j] = option.text
			}
			builder.Add(game.NewOptionDialogue(index, p85OptionAction(func(option game.DialogueOption) {
				// The resume carries a one-based child index
				// (DialogueManager.HandleResume); a direct
				// Execute carries the zero-based option.
				choice := int(option)
				if choice >= 1 && choice <= len(step.options) {
					choice--
				}
				if choice < 0 || choice >= len(step.options) {
					return
				}
				branch := append(append([]p85Step(nil), step.options[choice].steps...), rest...)
				if len(branch) == 0 {
					manager.Reset()
					return
				}
				p85Play(p, branch)
			}), labels...))
		}
	}
	manager.StartDialogues(builder)
}

const (
	barcrawlCardItemID       = 455
	barcrawlVarp             = 77
	barcrawlAutoSmashVarbit  = 5668
	barcrawlBarsAttr         = "alfred-grimhands-barcrawl:bars"
	barcrawlAutoSmashAttr    = "alfred-grimhands-barcrawl:auto-smash"
	barcrawlAutoSmashSetting = 380
	barcrawlAutoSmashLocked  = "You must have completed the Alfred Grimhand's Barcrawl miniquest to access this setting."
	barcrawlGuardPreNPCID    = 7285
	barcrawlGuardPostNPCID   = 7724
	barcrawlStageCard        = 1
	barcrawlStageComplete    = 2
)

var barbarianGateObjectIDs = map[int]bool{2115: true, 2116: true}

type barcrawlBar struct {
	key         string
	bit         int
	name        string
	npcs        []int
	drink       string
	cost        int
	offer       []p85Step // npcID filled at play time (0 placeholder)
	decline     string
	messages    []string
	overhead    string
	finalPlayer string
	signedByNPC bool
}

// barcrawlBars transcribes the upstream BARS table (208 coins
// in total). Offer steps carry npcID 0; the bartender's id is
// stamped in when the conversation is built.
var barcrawlBars = []barcrawlBar{
	{
		key: "blue-moon", bit: 1 << 0, name: "Blue Moon Inn", npcs: []int{1312},
		drink: "Uncle Humphrey's Gutrot", cost: 50,
		offer: []p85Step{
			p85NPC(0, "Oh no not another of you guys. These barbarian barcrawls cause too much damage to my bar."),
			p85NPC(0, "You're going to have to pay 50 gold for the Uncle Humphrey's Gutrot."),
		},
		decline: "I don't have 50 coins.",
		messages: []string{
			"You buy some Uncle Humphrey's Gutrot.",
			"You drink the Uncle Humphrey's Gutrot.",
			"Your insides feel terrible.",
			"The bartender signs your card.",
		},
		overhead: "Blearrgh!",
	},
	{
		key: "blurberry", bit: 1 << 1, name: "Blurberry Bar", npcs: []int{6531},
		drink: "Fire Toad Blast", cost: 10,
		offer: []p85Step{
			p85NPC(0, "Ah, you've come to the best stop on your list! I'll give you my famous Fire Toad Blast! It'll cost you 10 coins."),
		},
		decline: "I don't have 10 coins right now.",
		messages: []string{
			"You buy a Fire Toad Blast.",
			"Your mouth and throat burn as you gulp it down.",
			"Blurberry signs your card.",
		},
	},
	{
		key: "dead-mans-chest", bit: 1 << 2, name: "Dead Man's Chest", npcs: []int{1314},
		drink: "Supergrog", cost: 15,
		offer: []p85Step{
			p85NPC(0, "Haha time to be breaking out the old Supergrog. That'll be 15 coins please."),
		},
		decline: "Sorry I don't have 15 coins.",
		messages: []string{
			"The bartender serves you a glass of strange thick dark liquid.",
			"You wince and drink it.",
			"You stagger backwards.",
			"You think you see 2 bartenders signing 2 barcrawl cards.",
		},
	},
	{
		key: "dragon-inn", bit: 1 << 3, name: "Dragon Inn", npcs: []int{1320},
		drink: "Fire Brandy", cost: 12,
		offer: []p85Step{
			p85NPC(0, "I suppose you'll be wanting some Fire Brandy. That'll cost you 12 coins."),
		},
		decline: "Sorry, I don't have 12 coins.",
		messages: []string{
			"The bartender hands you a small glass and sets light to the contents.",
			"You blow out the flame and drink it.",
			"Your vision blurs and you stagger slightly.",
			"You can just about make out the bartender signing your barcrawl card.",
		},
	},
	{
		key: "flying-horse", bit: 1 << 4, name: "Flying Horse Inn", npcs: []int{1319},
		drink: "Heart Stopper", cost: 8,
		offer: []p85Step{
			p85NPC(0, "Fancy a bit of Heart Stopper then do you? It'll only be 8 coins."),
		},
		decline: "Sorry, I don't have 8 coins.",
		messages: []string{
			"The bartender hands you a shot of Heart Stopper.",
			"You grimace and drink it.",
			"You clutch your chest.",
			"Through your tears you see the bartender...",
			"signing your barcrawl card",
		},
	},
	{
		key: "foresters-arms", bit: 1 << 5, name: "Forester's Arms", npcs: []int{1318},
		drink: "Liverbane Ale", cost: 18,
		offer: []p85Step{
			p85NPC(0, "Oh you're a barbarian then. Now which of these barrels contained the Liverbane Ale? That'll be 18 coins please."),
		},
		decline: "Sorry, I don't have 18 coins.",
		messages: []string{
			"The bartender gives you a glass of Liverbane Ale.",
			"You gulp it down.",
			"The room seems to be swaying.",
			"The bartender scrawls his signature on your card.",
		},
	},
	{
		key: "jolly-boar", bit: 1 << 6, name: "Jolly Boar Inn", npcs: []int{1310},
		drink: "Olde Suspiciouse", cost: 10,
		offer: []p85Step{
			p85NPC(0, "Ah, there seems to be a fair few doing that one these days. My supply of Olde Suspiciouse is starting to run low, it'll cost you 10 coins."),
		},
		decline: "I don't have 10 coins right now.",
		messages: []string{
			"You buy a pint of Olde Suspiciouse.",
			"You gulp it down.",
			"Your head is spinning.",
			"The bartender signs your card.",
		},
		finalPlayer: "Thanksh very mush...",
	},
	{
		key: "karamja", bit: 1 << 7, name: "Karamja Spirits Bar", npcs: []int{13655},
		drink: "Ape Bite Liqueur", cost: 7,
		offer: []p85Step{
			p85NPC(0, "Ah, you'll be wanting some Ape Bite Liqueur then. It's got a lovely banana taste, and it'll only cost you 7 coins."),
		},
		decline: "I don't have 7 coins right now.",
		messages: []string{
			"You buy some Ape Bite Liqueur.",
			"You swirl it around and swallow it.",
			"Zembo signs your card.",
		},
		finalPlayer: "Mmmmm, dat was luverly...",
	},
	{
		key: "rising-sun", bit: 1 << 8, name: "Rising Sun", npcs: []int{1317, 10668, 1315, 1316},
		drink: "Hand of Death Cocktail", cost: 70,
		offer: []p85Step{
			p85NPC(0, "Heehee, this'll be fun!"),
			p85NPC(0, "You'll be after our Hand of Death cocktail, then. Lots of expensive parts to the cocktail, though, so it will cost you 70 coins."),
		},
		decline: "I don't have that much money on me.",
		messages: []string{
			"You buy a Hand of Death cocktail.",
			"You drink the cocktail.",
			"You stumble around the room.",
		},
		signedByNPC: true,
	},
	{
		key: "rusty-anchor", bit: 1 << 9, name: "Rusty Anchor", npcs: []int{1313},
		drink: "Black Skull Ale", cost: 8,
		offer: []p85Step{
			p85NPC(0, "Are you sure? You look a bit skinny for that."),
			p85Player("Just give me whatever I need to drink here."),
			p85NPC(0, "Ok one Black Skull Ale coming up, 8 coins please."),
		},
		decline: "I don't have 8 coins with me.",
		messages: []string{
			"You buy a Black Skull Ale.",
			"You drink your Black Skull Ale...",
			"Your vision blurs.",
			"The bartender signs your card.",
		},
		overhead: "Hiccup!",
	},
}

func barcrawlBarForNPC(npcID int) *barcrawlBar {
	for i := range barcrawlBars {
		for _, id := range barcrawlBars[i].npcs {
			if id == npcID {
				return &barcrawlBars[i]
			}
		}
	}
	return nil
}

type barcrawl struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (b *barcrawl) barMask(p *game.Player) int { return p81Attr(p, barcrawlBarsAttr) }

func (b *barcrawl) isSigned(p *game.Player, bar *barcrawlBar) bool {
	return b.barMask(p)&bar.bit != 0
}

func (b *barcrawl) signedCount(p *game.Player) int {
	count := 0
	for i := range barcrawlBars {
		if b.isSigned(p, &barcrawlBars[i]) {
			count++
		}
	}
	return count
}

func (b *barcrawl) sendVar(p *game.Player, stage int) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	value := 0
	if stage >= 2 {
		value = 2
	} else if stage >= 1 {
		value = 1
	}
	sender.SendVarp(barcrawlVarp, value)
	sender.SendVarbit(barcrawlProgressVarbit, value)
}

func (b *barcrawl) syncVars(p *game.Player) {
	if p == nil || b.quest == nil {
		return
	}
	b.sendVar(p, b.quest.GetStage(p))
	if sender := questSenderOf(p); sender != nil {
		on := 0
		if p81Flag(p, barcrawlAutoSmashAttr) {
			on = 1
		}
		sender.SendVarbit(barcrawlAutoSmashVarbit, on)
	}
}

func (b *barcrawl) giveCard(p *game.Player) {
	if !p81Has(p, barcrawlCardItemID, 1) {
		p81Give(p, barcrawlCardItemID, 1)
	}
}

func (b *barcrawl) startCrawl(p *game.Player) bool {
	if b.quest.GetStage(p) >= 1 || p81FreeSlots(p) < 1 {
		return false
	}
	p.SetAttribute(barcrawlBarsAttr, 0)
	b.quest.SetStage(p, 1)
	b.sendVar(p, 1)
	b.giveCard(p)
	return true
}

func (b *barcrawl) restartCrawl(p *game.Player) bool {
	if b.quest.GetStage(p) != 1 || p81FreeSlots(p) < 1 {
		return false
	}
	p.SetAttribute(barcrawlBarsAttr, 0)
	b.giveCard(p)
	return true
}

func (b *barcrawl) drinkAt(p *game.Player, bar *barcrawlBar) bool {
	if bar == nil || b.quest.GetStage(p) != 1 ||
		!p81Has(p, barcrawlCardItemID, 1) || b.isSigned(p, bar) {
		return false
	}
	if !p81Has(p, coinsItemID, bar.cost) {
		return false
	}
	p81Delete(p, coinsItemID, bar.cost)
	p.SetAttribute(barcrawlBarsAttr, b.barMask(p)|bar.bit)
	return true
}

func (b *barcrawl) setAutoSmash(p *game.Player, on bool) {
	p81SetFlag(p, barcrawlAutoSmashAttr, on)
	if sender := questSenderOf(p); sender != nil {
		value := 0
		if on {
			value = 1
		}
		sender.SendVarbit(barcrawlAutoSmashVarbit, value)
	}
}

// autoSmashSettingClicked answers settings:setting-clicked
// for setting 380 (the map payload the Go settings producer
// emits; a struct form is accepted too).
func (b *barcrawl) autoSmashSettingClicked(payload any) {
	var p *game.Player
	settingID := -1
	markHandled := func() {}
	switch event := payload.(type) {
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		settingID = attrInt(event["settingId"])
		markHandled = func() { event["handled"] = true }
	default:
		return
	}
	if p == nil || settingID != barcrawlAutoSmashSetting {
		return
	}
	markHandled()
	if b.quest.GetStage(p) < 2 {
		p.SendMessage(barcrawlAutoSmashLocked)
		return
	}
	b.setAutoSmash(p, !p81Flag(p, barcrawlAutoSmashAttr))
}

func (b *barcrawl) completeCrawl(p *game.Player) bool {
	if b.quest.GetStage(p) >= 2 {
		return false
	}
	if b.signedCount(p) != len(barcrawlBars) || !p81Has(p, barcrawlCardItemID, 1) {
		return false
	}
	p81Delete(p, barcrawlCardItemID, 1)
	b.sendVar(p, 2)
	no := false
	b.quest.Complete(p, CompleteOptions{Scroll: &no, Announce: &no})
	return true
}

func (b *barcrawl) completionSteps(guardID int) []p85Step {
	return []p85Step{
		p85NPC(guardID, "So, how's the Barcrawl coming along?"),
		p85Player("I tink I jusht 'bout done dem all... but I losht count..."),
		p85Msg("You give the card to the barbarian."),
		p85Act(func(p *game.Player) { b.completeCrawl(p) }),
		p85NPC(guardID, "Yep that seems fine, you can come in now. I never learned to read, but you look like you've drunk plenty. Also, one more thing..."),
		p85NPC(guardID, "Since you drink like a barbarian, I can show you how to smash your vials when you finish them. Do you want to do that?"),
		p85Choice(
			p85Opt("Yes please, I want to smash my vials.",
				p85Player("Yes please, I want to smash my vials."),
				p85NPC(guardID, "It's all part of drinking like a barbarian! Okay, you will now smash your vials as you drink your potions."),
				p85Act(func(p *game.Player) { b.setAutoSmash(p, true) }),
				p85Msg("Vial smashing is now turned on."),
			),
			p85Opt("No thank you, I'd rather keep my vials.",
				p85Player("No thank you, I'd rather keep my vials."),
			),
		),
	}
}

func (b *barcrawl) duringSteps(p *game.Player, guardID int) []p85Step {
	opening := p85NPC(guardID, "So, how's the Barcrawl coming along?")
	if p81Has(p, barcrawlCardItemID, 1) {
		if b.signedCount(p) == len(barcrawlBars) {
			return b.completionSteps(guardID)
		}
		return []p85Step{
			opening,
			p85Player("I haven't finished it yet."),
			p85NPC(guardID, "Well come back when you have, you lightweight."),
		}
	}
	if p83InBank(p, barcrawlCardItemID) {
		return []p85Step{
			opening,
			p85Player("Not too bad. I've got my barcrawl card stored somewhere for safe-keeping."),
			p85NPC(guardID, "You need to take it with you when you're going on a barcrawl."),
		}
	}
	if p81FreeSlots(p) < 1 {
		return []p85Step{
			opening,
			p85Player("I've lost my barcrawl card..."),
			p85Msg("You need more inventory space."),
		}
	}
	return []p85Step{
		opening,
		p85Player("I've lost my barcrawl card..."),
		p85NPC(guardID, "What are you like? You're gonna have to start all over now."),
		p85Act(func(who *game.Player) { b.restartCrawl(who) }),
		p85ItemMsg(barcrawlCardItemID, "The guard hands you a Barcrawl card."),
	}
}

func (b *barcrawl) preCrawlSteps(p *game.Player, guardID int) []p85Step {
	var barbarian []p85Step
	if p81FreeSlots(p) >= 1 {
		barbarian = []p85Step{
			p85Player("Looks can be deceiving, I am in fact a barbarian."),
			p85NPC(guardID, "If you're a barbarian you need to be able to drink like one. We barbarians like a good drink."),
			p85NPC(guardID, "I have the perfect challenge for you... The Alfred Grimhand Barcrawl! First completed by Alfred Grimhand."),
			p85Act(func(who *game.Player) { b.startCrawl(who) }),
			p85ItemMsg(barcrawlCardItemID, "The guard hands you a Barcrawl card."),
			p85NPC(guardID, "Take that card to each of the bars named on it. The bartenders will know what it means. We're kinda well known."),
			p85NPC(guardID, "They'll give you their strongest drink and sign your card. When you've done all that, we'll be happy to let you in."),
		}
	} else {
		barbarian = []p85Step{
			p85Player("Looks can be deceiving, I am in fact a barbarian."),
			p85NPC(guardID, "Are you, now? Free up some space so you can carry something, and we'll see how barbarian you really are."),
		}
	}
	return []p85Step{
		p85NPC(guardID, "Oi, whaddya want?"),
		p85Choice(
			p85Opt("I want to come through this gate.",
				p85Player("I want to come through this gate."),
				p85NPC(guardID, "Barbarians only. Are you a barbarian? You don't look like one."),
				p85Choice(
					p85Opt("Hmm, yep you've got me there.",
						p85Player("Hmm, yep you've got me there.")),
					p85Opt("Looks can be deceiving, I am in fact a barbarian.", barbarian...),
				),
			),
			p85Opt("I want some money.",
				p85Player("I want some money."),
				p85NPC(guardID, "Do I look like a bank to you?"),
			),
		),
	}
}

func (b *barcrawl) postCrawlSteps(p *game.Player, guardID int) []p85Step {
	if p81Flag(p, barcrawlAutoSmashAttr) {
		return []p85Step{
			p85NPC(guardID, "'Ello friend. I see you're drinking like a barbarian - do you want to stop smashing your vials when you finish them?"),
			p85Choice(
				p85Opt("Yes please, I want to stop smashing my vials.",
					p85Player("Yes please, I want to stop smashing my vials."),
					p85NPC(guardID, "You're a funny sort of barbarian! But okay, you will no longer smash your vials as you drink your potions."),
					p85Act(func(who *game.Player) { b.setAutoSmash(who, false) }),
					p85Msg("Vial smashing is now turned off."),
				),
				p85Opt("No thank you, I like smashing them.",
					p85Player("No thank you, I like smashing them."),
					p85NPC(guardID, "That's a proper barbarian spirit, that is."),
				),
			),
		}
	}
	return []p85Step{
		p85NPC(guardID, "'Ello friend. Do you want me to show you how to smash your vials when you finish drinking them?"),
		p85Choice(
			p85Opt("Yes please, I want to smash my vials.",
				p85Player("Yes please, I want to smash my vials."),
				p85NPC(guardID, "It's all part of drinking like a barbarian! Okay, you will now smash your vials as you drink your potions."),
				p85Act(func(who *game.Player) { b.setAutoSmash(who, true) }),
				p85Msg("Vial smashing is now turned on."),
			),
			p85Opt("No thank you, I'd rather keep my vials.",
				p85Player("No thank you, I'd rather keep my vials."),
			),
		),
	}
}

func (b *barcrawl) talkGuard(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := b.quest.GetStage(p)
	var steps []p85Step
	switch {
	case stage >= 2:
		steps = b.postCrawlSteps(p, event.NpcID)
	case stage == 1:
		steps = b.duringSteps(p, event.NpcID)
	default:
		steps = b.preCrawlSteps(p, event.NpcID)
	}
	p85Play(p, steps)
	return true
}

func (b *barcrawl) talkBar(event *plugins.NpcInteractionEvent, bar *barcrawlBar) bool {
	p := event.Player
	if b.quest.GetStage(p) != 1 || !p81Has(p, barcrawlCardItemID, 1) || b.isSigned(p, bar) {
		return false
	}
	steps := []p85Step{p85Player("I'm doing Alfred Grimhand's Barcrawl.")}
	for _, offer := range bar.offer {
		if offer.kind == p85StepNPC {
			offer.npcID = event.NpcID
		}
		steps = append(steps, offer)
	}
	if p81Has(p, coinsItemID, bar.cost) {
		steps = append(steps, p85Act(func(who *game.Player) { b.drinkAt(who, bar) }))
		for _, text := range bar.messages {
			steps = append(steps, p85Msg(text))
		}
		if bar.finalPlayer != "" {
			steps = append(steps, p85Player(bar.finalPlayer))
		}
		if bar.signedByNPC {
			name := event.DefinitionName
			if name == "" && b.rt != nil {
				name = b.rt.npcDefinitionName(event.NpcID, p)
			}
			steps = append(steps, p85Msg(name+" giggles and signs your card."))
		}
		if bar.overhead != "" {
			steps = append(steps, p85Overhead(bar.overhead))
		}
	} else {
		steps = append(steps, p85Player(bar.decline))
	}
	p85Play(p, steps)
	return true
}

// handleNpcInteraction is the plain onNpcInteraction claim:
// the guard (7285/7724, or any "Barbarian guard") and the ten
// bartenders, only in the states upstream intercepts.
func (b *barcrawl) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	option := p81NpcOptionOf(event)
	if event.NpcID == barcrawlGuardPreNPCID || event.NpcID == barcrawlGuardPostNPCID ||
		event.DefinitionName == "Barbarian guard" {
		if option == "Toggle-vials" {
			on := !p81Flag(event.Player, barcrawlAutoSmashAttr)
			b.setAutoSmash(event.Player, on)
			if on {
				event.Player.SendMessage("Vial smashing is now turned on.")
			} else {
				event.Player.SendMessage("Vial smashing is now turned off.")
			}
			return true
		}
		if option == "Talk-to" {
			return b.talkGuard(event)
		}
		return false
	}
	if bar := barcrawlBarForNPC(event.NpcID); bar != nil && option == "Talk-to" {
		return b.talkBar(event, bar)
	}
	return false
}

func (b *barcrawl) readCard(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil {
		return false
	}
	if b.quest.GetStage(p) >= 2 {
		p85Play(p, []p85Step{p85Statement("You are too drunk to be able to read the barcrawl card.")})
		return true
	}
	lines := make([]string, len(barcrawlBars))
	for i := range barcrawlBars {
		state := "not signed"
		if b.isSigned(p, &barcrawlBars[i]) {
			state = "signed"
		}
		lines[i] = barcrawlBars[i].name + ": " + state
	}
	pages := [][]string{lines[0:4], lines[4:8], lines[8:]}
	steps := make([]p85Step, len(pages))
	for i, page := range pages {
		steps[i] = p85Statement("Alfred Grimhand's Barcrawl<br>" + strings.Join(page, "<br>"))
	}
	p85Play(p, steps)
	return true
}

func (b *barcrawl) handleGateToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if !barbarianGateObjectIDs[request.ObjectID] {
		return
	}
	if b.quest.GetStage(request.Player) >= 2 {
		return
	}
	gate := request.Location
	if request.Object != nil {
		gate = request.Object.Location()
	}
	// The course is east of the gate: block a player on or
	// west of it (opening a gate walks the player onto its
	// west tile first, so == is still outside).
	if request.Player.Location().X > gate.X {
		return
	}
	request.Handled = true
	request.Player.SendMessage("You need to complete Alfred Grimhand's Barcrawl to enter.")
}

func registerBarcrawl(rt *runtime, api *plugins.Api) *barcrawl {
	b := &barcrawl{rt: rt, api: api}
	b.quest = rt.registerQuest(api, QuestDef{
		Key:             "alfred-grimhands-barcrawl",
		Name:            "Alfred Grimhand's Barcrawl",
		VarbitID:        barcrawlProgressVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(barcrawlStageCard),
		CompletionValue: intPtr(barcrawlStageComplete),
		QuestPoints:     0,
	})
	api.PersistAttribute(barcrawlBarsAttr, 0)
	api.PersistAttribute(barcrawlAutoSmashAttr, false)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to":      b.handleNpcInteraction,
		"Toggle-vials": b.handleNpcInteraction,
	})
	api.OnItemActionNamed("Barcrawl card", map[string]plugins.ItemActionHandler{
		"Read": b.readCard,
	}, nil)
	api.OnCustomEvent("door:toggle", b.handleGateToggle)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			b.syncVars(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			b.syncVars(p)
		}
	})
	api.OnCustomEvent("settings:setting-clicked", b.autoSmashSettingClicked)
	return b
}
