package quests

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Vale Totems (ValeTotems.Quest.js, 585 lines,
// miniquest) plus its three cutscenes
// (valetotems_scenes.go). As live plays it: the whole
// miniquest, its cutscenes and every line with its
// speaker and chathead animation come from the RSProx
// capture upstream transcribes; the stages and
// fletching gates are the Quest Helper route. Progress
// lives in varbit 17227 ("ent_totems_intro"), which
// the cache's multi-NPCs and the minigame read, in
// tens:
//
//	0   not started; site 1 shows the old, intact
//	    totem (oak; buffalo, jaguar, eagle)
//	10  accepted Ranulph's offer
//	20  the ent has worshipped the totem (scene 1)
//	30  Ranulph broke it (scene 2); rebuild, carve
//	    and decorate site 1
//	40  decorated, and the next conversation starts
//	50  the ents left 100 offerings (scene 3); claim
//	    them
//	60  offering claimed; speak to Ranulph or Isadora
//	    to finish
//	70  complete (the client's ent_totems_intro reads
//	    100)
//
// The client shows Isadora from 30 and gives Ranulph
// Trade at 100. The three chat varbits are set on the
// continues the capture shows: 17228
// ent_totems_broken_chat, 17229 ent_totems_carve_chat
// and 17230 ent_totems_decorate_chat, persisted as
// attributes and re-sent on login/bootstrap. The
// minigame reads 17229/17230 to withhold carving and
// decorating until each lesson, and asks this plugin
// ("vale-totems:access") which sites are open: site 1
// during the miniquest, every site after it.
//
// Site 1's totem state is the minigame's
// ent_totems_site_1_* varbits, read and written here
// through the gameval seam exactly as upstream's
// State module does; the minigame (unported in Go
// yet) owns building/carving/decorating, the
// offerings claim, icon refreshes (asked for here
// through "vale-totems:refresh-icons") and persisting
// the site varps across relogs. Children of the Sun
// is likewise unported, so its completion query stays
// unanswered and the intro refusal plays until it
// lands.
//
// Live sends no "started" or "completed" chat line,
// jingle or scroll; completing gives the Sacraments
// of Ent Folk in an objectbox ("Ranulph gives you a
// notebook.").
//
// Ours (not captured, upstream's own): the
// requirement refusals, the conversations at a stage
// a logout interrupted (10, 20, 30 before the
// broken-totem talk ends, 40) replay that part of the
// intro; the "still working on it" reminders, the
// knife hand-out and the wrong-animal warning use the
// wiki transcript's words.

const (
	vtStageVarp          = 4758 // parent varp of ent_totems_intro and its chat bits
	vtStageVarbit        = 17227
	vtBrokenChatVarbit   = 17228
	vtCarveChatVarbit    = 17229
	vtDecorateChatVarbit = 17230

	vtStageStarted   = 10
	vtStageSeenEnt   = 20
	vtStageRepair    = 30
	vtStageDecorated = 40
	vtStageOffering  = 50
	vtStageClaimed   = 60
	vtStageComplete  = 70
	vtCompleteVarbit = 100

	vtSite              = 1
	vtScriptedOfferings = 100
	vtFletchingLevel    = 20
	vtChildrenOfTheSun  = "children_of_the_sun"

	// The chatheads live uses: the multi-NPC parents,
	// whatever form the player talked to.
	vtRanulphHead = 14576
	vtIsadoraHead = 14579
	vtRanulphName = "Ranulph"
	vtIsadoraName = "Isadora"

	vtSacramentsID = 31016 // ItemIdentifiers.SACRAMENTS_OF_ENT_FOLK
	vtKnifeID      = 946   // ItemIdentifiers.KNIFE

	vtBrokenChatAttr   = "quest.vale_totems.broken-chat"
	vtCarveChatAttr    = "quest.vale_totems.carve-chat"
	vtDecorateChatAttr = "quest.vale_totems.decorate-chat"
)

// The capture's chathead animations (seq ids).
const (
	vtHap1   = 567
	vtHap2   = 568
	vtHap3   = 569
	vtHap4   = 570
	vtShock2 = 572
	vtCon1   = 575
	vtCon2   = 576
	vtQuiz1  = 554
	vtQuiz2  = 555
	vtQuiz3  = 556
	vtNeu1   = 588
	vtNeu2   = 589
	vtNeu3   = 590
	vtNeu4   = 591
)

type vtField struct {
	name  string
	value int
}

// The old totem live shows at site 1 until the intro
// breaks it.
var vtIntactTotem = []vtField{
	{"base", 1}, {"base_carved", 1}, {"base_multiloc", 9},
	{"low", 10}, {"mid", 11}, {"top", 12},
	{"decorations", 0}, {"decay", 2}, {"points", 0},
	{"animal_1", 1}, {"animal_2", 2}, {"animal_3", 3},
	{"multianimal_a_1", 1}, {"multianimal_b_1", 1},
	{"multianimal_c_1", 1}, {"multianimal_d_1", 0},
	{"multianimal_e_1", 0},
}

var vtBrokenTotem = []vtField{
	{"base", 0}, {"base_carved", 0}, {"base_multiloc", 0},
	{"low", 0}, {"mid", 0}, {"top", 0},
	{"decorations", 0}, {"decay", 0}, {"points", 0},
}

// The totem at site 1: its wood (1-6, 0 for none),
// carvings, decorations, durability and offerings.
type vtTotem struct {
	wood        int
	carvings    [3]int
	carved      bool
	decorations int
	decay       int
	points      int
}

type valeTotems struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *vtScenes
}

func (v *valeTotems) otherQuestComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	v.api.EmitCustomEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

func (v *valeTotems) siteField(p *game.Player, field string) int {
	sender := questSenderOf(p)
	if sender == nil {
		return 0
	}
	id, ok := v.rt.gamevalID("varbit", fmt.Sprintf("ent_totems_site_%d_%s", vtSite, field))
	if !ok {
		return 0
	}
	return sender.GetVarbit(id)
}

func (v *valeTotems) siteTotem(p *game.Player) vtTotem {
	totem := vtTotem{wood: v.siteField(p, "base")}
	for i, piece := range []string{"low", "mid", "top"} {
		if value := v.siteField(p, piece); value > 9 {
			totem.carvings[i] = value - 9
		}
	}
	totem.carved = v.siteField(p, "base_carved") == 1
	totem.decorations = v.siteField(p, "decorations")
	totem.decay = v.siteField(p, "decay")
	totem.points = v.siteField(p, "points")
	return totem
}

func (v *valeTotems) setSite(p *game.Player, fields []vtField) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	for _, field := range fields {
		if id, ok := v.rt.gamevalID("varbit",
			fmt.Sprintf("ent_totems_site_%d_%s", vtSite, field.name)); ok {
			sender.SendVarbit(id, field.value)
		}
	}
}

func (v *valeTotems) refreshIcons(p *game.Player) {
	v.api.EmitCustomEvent("vale-totems:refresh-icons", map[string]any{"player": p})
}

func vtHasKnife(p *game.Player) bool {
	return p81Has(p, vtKnifeID, 1) || rb2CarriedOrWorn(p, vtKnifeID)
}

func (v *valeTotems) giveKnife(p *game.Player) bool {
	if vtHasKnife(p) {
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.Inventory().Full()
		return false
	}
	p81Give(p, vtKnifeID, 1)
	p.Inventory().RefreshItems()
	p.SendMessage("Isadora gives you a knife.")
	return true
}

func vtChatFlag(p *game.Player, attribute string) bool {
	return p81Attr(p, attribute) == 1
}

func (v *valeTotems) setChatFlag(p *game.Player, attribute string, varbit int) {
	p.SetAttribute(attribute, 1)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(varbit, 1)
	}
}

func (v *valeTotems) sendChatFlags(p *game.Player) {
	if p == nil {
		return
	}
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	broken := 0
	if vtChatFlag(p, vtBrokenChatAttr) || v.quest.GetStage(p) >= vtStageDecorated {
		broken = 1
	}
	sender.SendVarbit(vtBrokenChatVarbit, broken)
	carve := 0
	if vtChatFlag(p, vtCarveChatAttr) {
		carve = 1
	}
	sender.SendVarbit(vtCarveChatVarbit, carve)
	decorate := 0
	if vtChatFlag(p, vtDecorateChatAttr) {
		decorate = 1
	}
	sender.SendVarbit(vtDecorateChatVarbit, decorate)
}

// Before the miniquest, site 1 shows the old totem
// the intro breaks. Only on an empty site: a stage-0
// save can hold its own site 1 totem or an unclaimed
// pile, which stay as they are (the intro's break
// still clears them).
func (v *valeTotems) showIntactTotem(p *game.Player) {
	if p == nil || p.IsBot || v.quest.GetStage(p) != 0 {
		return
	}
	totem := v.siteTotem(p)
	if totem.wood != 0 || totem.points != 0 {
		return
	}
	v.setSite(p, vtIntactTotem)
}

func (v *valeTotems) onLogin(p *game.Player) {
	if p == nil {
		return
	}
	v.sendChatFlags(p)
	v.showIntactTotem(p)
}

func (v *valeTotems) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil {
		v.onLogin(event.Player)
	}
}

func (v *valeTotems) handleBootstrap(payload any) {
	v.onLogin(bootstrapPlayer(payload))
}

func (v *valeTotems) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		v.scenes.end(event.Player, true)
	}
}

// ---- dialogue scripts ----

type vtStepKind int

const (
	vtStepRanulph vtStepKind = iota
	vtStepIsadora
	vtStepPlayer
	vtStepStatement
	vtStepItem
	vtStepAction
)

type vtStep struct {
	kind       vtStepKind
	text       string
	expression int
	itemID     int
	action     func()
}

func vtR(text string, expression ...int) vtStep {
	step := vtStep{kind: vtStepRanulph, text: text}
	if len(expression) > 0 {
		step.expression = expression[0]
	}
	return step
}

func vtI(text string, expression ...int) vtStep {
	step := vtStep{kind: vtStepIsadora, text: text}
	if len(expression) > 0 {
		step.expression = expression[0]
	}
	return step
}

func vtP(text string, expression ...int) vtStep {
	step := vtStep{kind: vtStepPlayer, text: text}
	if len(expression) > 0 {
		step.expression = expression[0]
	}
	return step
}

func vtItem(itemID int, text string) vtStep {
	return vtStep{kind: vtStepItem, itemID: itemID, text: text}
}

func vtAct(action func()) vtStep {
	return vtStep{kind: vtStepAction, action: action}
}

// Plays a script of steps. An action runs as the next
// line opens, on the continue live sets its var on,
// so it costs no extra click; after and trailing
// actions run at the end.
func (v *valeTotems) play(p *game.Player, script []vtStep, after func()) bool {
	manager := p.GetDialogueManager()
	if manager == nil {
		return false
	}
	builder := game.NewDialogueChainBuilder()
	index := 0
	var pending []func()
	for _, step := range script {
		if step.kind == vtStepAction {
			pending = append(pending, step.action)
			continue
		}
		if len(pending) > 0 {
			actions := pending
			pending = nil
			var entry game.Dialogue
			entry = game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				for _, action := range actions {
					action()
				}
				if manager.GetCurrent() == entry {
					manager.Advance()
				}
			})).WithSelfAdvancing(true)
			builder.Add(entry)
			index++
		}
		expression := game.DialogueExpression(step.expression)
		switch step.kind {
		case vtStepPlayer:
			line := game.NewPlayerDialogue(index, step.text)
			if step.expression != 0 {
				line.WithExpression(expression)
			}
			builder.Add(line)
		case vtStepStatement:
			builder.Add(game.NewStatementDialogue(index, step.text))
		case vtStepItem:
			builder.Add(game.NewItemStatementDialogue(index, step.itemID, step.text))
		case vtStepIsadora:
			line := game.NewNpcDialogue(index, vtIsadoraHead, step.text).
				WithSpeakerName(vtIsadoraName)
			if step.expression != 0 {
				line.WithExpression(expression)
			}
			builder.Add(line)
		default:
			line := game.NewNpcDialogue(index, vtRanulphHead, step.text).
				WithSpeakerName(vtRanulphName)
			if step.expression != 0 {
				line.WithExpression(expression)
			}
			builder.Add(line)
		}
		index++
	}
	tail := pending
	if after != nil {
		tail = append(tail, after)
	}
	if len(tail) > 0 {
		builder.Add(game.NewActionDialogue(index, game.DialogueActionFunc(func() {
			for _, action := range tail {
				action()
			}
		})))
	}
	manager.StartDialogues(builder)
	return true
}

// Isadora is only shown from stage 30 (her
// multi-NPC), so she never starts the miniquest.
func (v *valeTotems) talkToIsadora(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || v.quest.GetStage(event.Player) == 0 {
		return false
	}
	return v.talk(event)
}

func (v *valeTotems) talk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if v.scenes.active(p) {
		return true
	}
	switch stage := v.quest.GetStage(p); {
	case stage >= vtStageComplete:
		// The generated Ranulph/Isadora transcripts own
		// the post-quest and clue variants.
		return false
	case stage == 0:
		return v.intro(p)
	case stage == vtStageStarted:
		return v.worship(p)
	case stage == vtStageSeenEnt:
		return v.afterWorship(p)
	case stage == vtStageRepair && !vtChatFlag(p, vtBrokenChatAttr):
		return v.afterBreak(p)
	case stage == vtStageRepair:
		return v.repair(p)
	case stage == vtStageDecorated:
		return v.offering(p)
	case stage == vtStageOffering:
		return v.claimReminder(p)
	case stage == vtStageClaimed:
		return v.finish(p)
	}
	return false
}

func (v *valeTotems) intro(p *game.Player) bool {
	if !v.otherQuestComplete(p, vtChildrenOfTheSun) {
		return v.play(p, []vtStep{
			vtR("I'm sorry, but I'm waiting for someone who knows about the valley. Perhaps come back once you've helped Alina in Civitas illa Fortis."),
		}, nil)
	}
	if p.Skills().MaxLevel(game.SkillFletching) < vtFletchingLevel {
		return v.play(p, []vtStep{
			vtR(fmt.Sprintf("I could use a hand, but you'll need a Fletching level of %d first.", vtFletchingLevel)),
		}, nil)
	}
	return v.play(p, []vtStep{
		vtP("Hello.", vtHap1),
		vtR("Oh, sorry! I was lost in thought. You gave me quite the start!", vtShock2),
	}, func() {
		v.api.SendMultiChatboxPrompt(p, "Start the Vale Totems miniquest?",
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
				v.acceptIntro(p)
			}),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) {
				v.play(p, []vtStep{
					vtP("Ah, sorry to have disturbed you then.", vtNeu1),
					vtR("Not a problem.", vtNeu1),
				}, nil)
			}))
	})
}

func (v *valeTotems) acceptIntro(p *game.Player) {
	if v.quest.GetStage(p) != 0 {
		return
	}
	v.quest.SetStage(p, vtStageStarted)
	v.worship(p)
}

// Stage 10: the ent comes to the totem (scene 1).
func (v *valeTotems) worship(p *game.Player) bool {
	return v.play(p, []vtStep{
		vtP("Does something have you preoccupied?", vtHap1),
		vtR("Yes! It's these ents you see! I'd never seen anything like them until I came here. Look, here comes one now...", vtHap3),
	}, func() {
		v.scenes.play(p, "worship",
			map[string]func(*game.Player){"ent-worshipped": v.seenEnt},
			func(p *game.Player) { v.afterWorship(p) })
	})
}

func (v *valeTotems) seenEnt(p *game.Player) {
	if v.quest.GetStage(p) == vtStageStarted {
		v.quest.SetStage(p, vtStageSeenEnt)
	}
}

// Stage 20: a closer look at the totem, which
// Ranulph breaks (scene 2).
func (v *valeTotems) afterWorship(p *game.Player) bool {
	return v.play(p, []vtStep{
		vtP("Interesting... It's like some sort of ritual.", vtCon1),
		vtR("Exactly! These totems are dotted all around here. They seem to be very important to the ents, but I don't know why.", vtHap3),
		vtP("Have you asked around?", vtQuiz1),
		vtR("Yes, but the locals didn't really give me much to go on. All they told me is that the ents, totems and spirits are all part of the natural cycle here in the valley.", vtHap3),
		vtP("Hmm... Well, why don't we take a closer look at this totem?", vtQuiz2),
		vtR("Good idea. If nothing else, it will be useful to document the carvings on it. Come, let's have a look...", vtHap2),
	}, func() {
		v.scenes.play(p, "break",
			map[string]func(*game.Player){"totem-broken": v.breakTotem},
			func(p *game.Player) { v.afterBreak(p) })
	})
}

func (v *valeTotems) breakTotem(p *game.Player) {
	v.setSite(p, vtBrokenTotem)
	v.refreshIcons(p)
	if v.quest.GetStage(p) < vtStageRepair {
		v.quest.SetStage(p, vtStageRepair)
	}
}

// Isadora appears; the broken-totem conversation sets
// ent_totems_broken_chat.
func (v *valeTotems) afterBreak(p *game.Player) bool {
	return v.play(p, []vtStep{
		vtI("Uh oh! The funny man broke the totem!", vtHap1),
		vtR("Oh... There's a child.", vtCon1),
		vtI("Excuse me? I have a name! I'm Isadora, and you're the funny man who gets confused by ents! I've been watching you.", vtHap3),
		vtR("Well, actually my name is Ranulph, not funny man...", vtCon1),
		vtI("Funny man Ranulph broke the totem! Ents won't be happy with you!", vtHap2),
		vtR("Hmm... I think the child's assessment is correct. The ents probably won't be happy about what we've done.", vtCon2),
		vtP("I'm not sure 'we' is the right word...", vtCon1),
		vtI("It's okay, funny man. The totems always end up breaking. The ents get sad for a while, but if you fix them, they end up all happy again!", vtHap3),
		vtP("So we need to fix the totem. How?", vtQuiz1),
		vtR("Let's see... First, we'll need some lumber to rebuild the pole. I reckon one set of logs will do it.", vtNeu2),
		vtP("Any specific type?", vtQuiz1),
		vtR("It looked like it was made from oak, so presumably oak logs should be enough. However, I do wonder if using better wood would help it survive the elements better...", vtNeu3),
		vtP("Or survive interference from... you know... us.", vtQuiz1),
		vtR("Hmm... The pole is only going to be the beginning though. We're going to need to carve it... I really should have made more notes on the carvings...", vtNeu3),
		vtI("Notes? Notes are boring! I know how to carve them! Daddy showed me!", vtHap2),
		vtAct(func() { v.setChatFlag(p, vtBrokenChatAttr, vtBrokenChatVarbit) }),
		// Live gives this line to the player.
		vtP("Well, I guess you can consult with Isadora on how to carve the totem. While you do that, I'll get to work on rebuilding the pole.", vtQuiz3),
	}, nil)
}

func (v *valeTotems) repair(p *game.Player) bool {
	totem := v.siteTotem(p)
	if totem.wood == 0 {
		return v.play(p, []vtStep{
			vtR("Any luck getting that totem rebuilt?"),
			vtP("I'm still working on it."),
			vtI("Hurry up! You don't want the ents to stay sad, do you?"),
			vtR("I reckon you'll just need one set of logs. Oak logs should be enough, but I do wonder if using better wood would help it survive the elements better..."),
		}, nil)
	}
	if !totem.carved {
		if vtChatFlag(p, vtCarveChatAttr) {
			return v.play(p, []vtStep{
				vtR("Have you carved the animals yet?"),
				vtP("I'm still working on it."),
				vtR("Don't forget, you'll need to make carvings of the animal spirits that are currently in this area."),
			}, nil)
		}
		script := []vtStep{
			vtR("That's a good start.", vtHap1),
			vtP("What's next?", vtNeu1),
			vtI("Now you need to carve the animals!", vtHap1),
			vtR("Yes, according to Isadora, the carvings that were on the totem represented the animal spirits around it. However, the animals were disturbed when the totem fell. Some left, but new ones arrived.", vtNeu4),
			vtP("Meaning?", vtQuiz1),
			vtI("Meaning you need to carve the right ones, silly.", vtHap1),
			vtR("The right ones being the animals that are currently in this area.", vtNeu2),
			vtAct(func() { v.setChatFlag(p, vtCarveChatAttr, vtCarveChatVarbit) }),
			vtP("I suppose that makes sense. I'll give it a go.", vtNeu1),
		}
		if !vtHasKnife(p) {
			line := "But you won't be able to do it without a knife! Here!"
			if p81FreeSlots(p) < 1 {
				line = "But you won't be able to do it without a knife! Make some space and I'll give you one!"
			}
			script = append(script, vtI(line))
		}
		return v.play(p, script, func() { v.giveKnife(p) })
	}
	if totem.decorations < 4 {
		if vtChatFlag(p, vtDecorateChatAttr) {
			return v.play(p, []vtStep{
				vtR("How's the decorating of that totem going?"),
				vtP("I'm still working on it."),
				vtI("You need to use the wooden things. Bows! Shields!"),
				vtR("What Isadora said basically. I reckon four should do. Oh, and be sure to use the same wood that you used for the totem itself."),
			}, nil)
		}
		return v.play(p, []vtStep{
			vtR("You've quite the hand at carving, my friend.", vtHap1),
			vtP("Thank you.", vtHap1),
			vtR("Now, the finishing touches. Apparently, the ents appreciate it when wooden items are returned to the forest.", vtNeu3),
			vtI("Yes! You need to help them finish the cycle!", vtHap1),
			vtP("Cycle?", vtCon1),
			vtR("The cycle of life, death and decay, I suppose.", vtNeu1),
			vtI("Funny man Ranulph is learning!", vtHap1),
			vtP("Okay then. So, wooden items? You mean things like bows and shields?", vtQuiz2),
			vtR("Exactly! Try decorating the totem with those kinds of items. I reckon four should do. Oh, and be sure to use the same wood that you used for the totem itself.", vtHap3),
			vtAct(func() { v.setChatFlag(p, vtDecorateChatAttr, vtDecorateChatVarbit) }),
			vtP("Okay, I'll be back once I've done that.", vtNeu1),
		}, nil)
	}
	// Live sets stage 40 as this conversation opens.
	v.quest.SetStage(p, vtStageDecorated)
	return v.offering(p)
}

// Stage 40: the ent accepts the totem and leaves 100
// offerings (scene 3).
func (v *valeTotems) offering(p *game.Player) bool {
	return v.play(p, []vtStep{
		vtR("Look at that! I think it looks even better than it did before!", vtHap2),
		vtI("You did a good job! Now we have to see if you've made the ents happy again!", vtHap2),
	}, func() {
		v.scenes.play(p, "offering",
			map[string]func(*game.Player){"offerings-left": v.leaveOfferings},
			func(p *game.Player) { v.afterOffering(p) })
	})
}

// The scene's visit: the pile is set to 100
// offerings, whatever an ent visit left since the
// fourth decoration, and the totem loses a point of
// durability like any visit.
func (v *valeTotems) leaveOfferings(p *game.Player) {
	decay := v.siteTotem(p).decay
	if decay-1 > 1 {
		decay--
	} else {
		decay = 1
	}
	v.setSite(p, []vtField{{"points", vtScriptedOfferings}, {"decay", decay}})
	v.refreshIcons(p)
	if v.quest.GetStage(p) < vtStageOffering {
		v.quest.SetStage(p, vtStageOffering)
	}
}

func (v *valeTotems) afterOffering(p *game.Player) bool {
	return v.play(p, []vtStep{
		vtR("I couldn't have imagined a better outcome! Not only have the ents accepted our new totem, but they've also left something behind!", vtHap3),
		vtI("It's a gift! The ents are happy again! They're saying thank you for helping! Go on, take it!", vtHap2),
	}, nil)
}

func (v *valeTotems) claimReminder(p *game.Player) bool {
	if v.siteTotem(p).points <= 0 {
		v.quest.SetStage(p, vtStageClaimed)
		return v.finish(p)
	}
	return v.play(p, []vtStep{
		vtI("It's a gift! The ents are happy again! They're saying thank you for helping! Go on, take it!", vtHap2),
		vtR("The offering is next to the totem. Claim it when you're ready."),
	}, nil)
}

func (v *valeTotems) finish(p *game.Player) bool {
	if p81FreeSlots(p) < 1 {
		p.Inventory().Full()
		return true
	}
	return v.play(p, []vtStep{
		vtR("Well, this is definitely the most 'dialogue' I've had with the ents. Isadora here has been a great help as well!", vtHap2),
		vtI("Thanks, funny man Ranulph. You're not so bad yourself!", vtHap2),
		vtP("So what now?", vtQuiz1),
		vtR("It seems the ents are very appreciative of those who maintain their totems. Given you seem to have a knack for it, you might want to keep helping them. They have plenty of other totem sites in the valley.", vtHap4),
		vtI("Yes! The ents like it when you help! They'll give you more gifts!", vtHap2),
		vtR("As for me, I'm going to keep studying them. I've learnt so much today, both from Isadora and from the ents themselves. I've already documented it all, but I'm sure there's more to discover!", vtHap4),
		// The quest completes as this line opens; its
		// continue gives the notebook.
		vtAct(func() { v.complete(p) }),
		vtR("Speaking of which, here, take a notebook for yourself. I've left a copy of my notes in it, but you can also use it to document your own findings.", vtHap3),
		vtItem(vtSacramentsID, "Ranulph gives you a notebook."),
		vtR("Be sure to check in once in a while to compare findings. I'll happily trade items I find around the valley in exchange for your research assistance!", vtHap3),
		vtP("Sounds great, thanks!", vtHap1),
		vtI("Goodbye, other funny person. You did great!", vtHap1),
		vtP("Thanks, Isadora.", vtHap1),
		vtR("Until next time, friend.", vtHap1),
	}, nil)
}

func (v *valeTotems) complete(p *game.Player) {
	if v.quest.GetStage(p) < vtStageClaimed || v.quest.IsComplete(p) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.Inventory().Full()
		return
	}
	p81Give(p, vtSacramentsID, 1)
	p.Inventory().RefreshItems()
	no := false
	v.quest.Complete(p, CompleteOptions{Scroll: &no, Announce: &no})
}

// The minigame asks which sites the player may use
// (site 1 during the quest, all after it). Payload:
// map {player, site, allowed}.
func (v *valeTotems) handleAccess(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	site := attrInt(request["site"])
	stage := v.quest.GetStage(p)
	if stage >= vtStageComplete {
		return
	}
	if site == vtSite && stage >= vtStageStarted {
		return
	}
	request["allowed"] = false
}

// Payload: map {player, site, animal}.
func (v *valeTotems) handleWrongCarve(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || attrInt(request["site"]) != vtSite ||
		v.quest.GetStage(p) != vtStageRepair {
		return
	}
	v.play(p, []vtStep{
		vtI("That's not right!"),
		vtR("Remember, you need to make carvings of the animal spirits that are currently in this area."),
	}, nil)
}

// Payload: map {player, site, points}.
func (v *valeTotems) handleOfferingsClaimed(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || attrInt(request["site"]) != vtSite {
		return
	}
	if v.quest.GetStage(p) == vtStageOffering {
		v.quest.SetStage(p, vtStageClaimed)
	}
}

func (v *valeTotems) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= vtStageComplete {
		return []string{
			"<str>I helped Ranulph and Isadora rebuild the broken totem.</str>",
			"<str>The ents accepted it and left an offering.</str>",
			"<str>Ranulph gave me the Sacraments of Ent Folk.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	}
	if stage >= vtStageClaimed {
		return []string{"I should speak to <col=800000>Ranulph</col> or <col=800000>Isadora</col> to finish the miniquest."}
	}
	if stage >= vtStageOffering {
		return []string{"I should claim the <col=800000>offerings</col> the ents left next to my totem."}
	}
	if stage >= vtStageDecorated {
		return []string{"I should speak to <col=800000>Ranulph</col> or <col=800000>Isadora</col>."}
	}
	if stage >= vtStageRepair {
		totem := v.siteTotem(p)
		if totem.wood == 0 {
			return []string{"I need to build a new totem at the <col=800000>totem site</col> north of Ranulph."}
		}
		if !totem.carved {
			return []string{"I need to carve the <col=800000>animal spirits</col> into the totem."}
		}
		if totem.decorations < 4 {
			return []string{"I need to decorate the totem with four fletched items of the same wood."}
		}
	}
	if stage >= vtStageStarted {
		return []string{"I should speak to <col=800000>Ranulph</col> about the totem."}
	}
	return []string{
		"I can start this miniquest by talking to <col=800000>Ranulph</col> near the",
		"<col=800000>Totem</col> in north western <col=800000>Auburnvale</col>.",
		"",
		"I must have completed <col=800000>Children of the Sun</col> and have",
		"level 20 <col=800000>Fletching</col>.",
	}
}

func registerValeTotems(rt *runtime, api *plugins.Api) *valeTotems {
	v := &valeTotems{rt: rt, api: api}
	v.scenes = newVtScenes(v, api)
	for _, attribute := range []string{vtBrokenChatAttr, vtCarveChatAttr, vtDecorateChatAttr} {
		api.PersistAttribute(attribute, 0)
	}
	v.quest = rt.registerQuest(api, QuestDef{
		Key:             "vale_totems",
		Name:            "Vale Totems",
		VarpID:          vtStageVarp,
		VarbitID:        vtStageVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(vtStageStarted),
		CompletionValue: intPtr(vtStageComplete),
		// Keep persisted gameplay stages; publish the
		// cache quest state, including its final reward
		// phase.
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= vtStageComplete {
				return vtCompleteVarbit
			}
			return stage
		},
		QuestPoints:  0,
		ScrollItemID: intPtr(vtSacramentsID),
		OtherRewards: []string{"Access to the Vale Totems minigame"},
		BuildJournal: v.journal,
	})
	api.OnNpcInteraction(vtRanulphName, map[string]plugins.NpcInteractionHandler{
		"Talk-to": v.talk,
	})
	api.OnNpcInteraction(vtIsadoraName, map[string]plugins.NpcInteractionHandler{
		"Talk-to": v.talkToIsadora,
	})
	api.OnPlayerLogin(v.handleLogin)
	api.OnPlayerLogout(v.handleLogout)
	api.OnCustomEvent("player:bootstrap-complete", v.handleBootstrap)
	api.OnCustomEvent("vale-totems:access", v.handleAccess)
	api.OnCustomEvent("vale-totems:wrong-carve", v.handleWrongCarve)
	api.OnCustomEvent("vale-totems:offerings-claimed", v.handleOfferingsClaimed)
	return v
}
