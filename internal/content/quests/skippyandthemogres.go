package quests

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Skippy and the Mogres (SkippyAndTheMogres.Quest.js,
// 487 lines, members miniquest). Talk-to uses the
// generated "Skippy" transcript for the drunk and
// post-quest conversations; the damp and hungover
// conversations live only on the miniquest transcript
// page, so they are spelled out here with the wiki's
// wording, played through the shared p85 step player.
// The right-click Sober-Up option, the bucket of
// water, nettle tea and hangover cure hand-ins are
// the transcript's own sections.
//
// Stages (varbit 1344 "skippy_state", bits 0-2 of
// varp 597; cache quest row 135 completes at 3): 0
// drunk, 1 bucket of water thrown (quest starts), 2
// nettle tea drunk / hangover, 3 hangover cure drunk,
// complete. The spawned multi_skippy transforms on
// the varbit, so the stage is also what the client
// draws. 0 quest points; the reward is the ability
// to slay mogres at 32 Slayer (the Slayer task gate
// reads this quest's completion).
//
// Nettle tea and the hangover cure are made by Ghosts
// Ahoy and Plague City, which own those recipes.
//
// Gaps (upstream's own): the transcript only documents
// Sober-Up before the quest (without a bucket) and
// after it; the damp and hungover forms' Sober-Up has
// no wiki line, so the option is swallowed there
// rather than guessed. The "learned the hangover cure
// recipe during Plague City" branch is keyed on
// Plague City's hangover-cure stage; a player who
// learned it another way is told the recipe again.
// Login replay is the runtime's varbit send; the
// quest registers no login hook upstream.

const (
	skpVarp          = 597
	skpVarbit        = 1344 // skippy_state
	skpStageStarted  = 1
	skpStageHangover = 2
	skpStageComplete = 3

	skpNPCID = 2587 // NpcIdentifiers.SKIPPY (chathead)
	skpName  = "Skippy"

	skpBucketID          = 1925  // ItemIdentifiers.BUCKET
	skpBucketOfWaterID   = 1929  // ItemIdentifiers.BUCKET_OF_WATER
	skpNettleTeaID       = 4239  // ItemIdentifiers.NETTLE_TEA
	skpHangoverCureID    = 1504  // ItemIdentifiers.HANGOVER_CURE
	skpBottomlessBucket  = 33089 // ItemIdentifiers.BOTTOMLESS_MILK_BUCKET
	skpPage              = "Skippy"
	skpVariantBefore     = "before-skippy-and-the-mogres"
	skpVariantNoBucket   = "before-skippy-and-the-mogres-trying-to-sober-up-skippy-without-a-bucket-of-water"
	skpVariantAfter      = "after-skippy-and-the-mogres"
	skpVariantAfterSober = "after-skippy-and-the-mogres-when-using-the-right-click-sober-up-option-after-skippy-and-the-mogres"

	skpPlagueCityKey         = "plague_city"
	skpPlagueCureStage       = 26 // Plague City STAGE_NEED_HANGOVER_CURE
	skpStartMessage          = "You've started a new miniquest: <col=081190>Skippy and the Mogres</col>"
	skpMovingMessage         = "He seems to be moving too fast, try again when he has strumbled to a halt."
	skpWaterMessage          = "The player tosses a bucket of water over Skippy"
	skpTeaMessage            = "Skippy drinks the tea and clutches his forehead in pain."
	skpCureMessage           = "Skippy chugs the hangover cure... very impressive."
	skpAbilityReward         = "The ability to slay mogres at 32 Slayer"
	skpSoberUpPrompt         = "Well, I could dump this bucket of water over him. That would sober him up a little..."
	skpSoberUpThrowOption    = "Throw the water!"
	skpSoberUpLeaveOption    = "I think I'll leave it for now."
	skpRecipeOption          = "How do I make that hangover cure again?"
	skpWhySkippyOption       = "Why do they call you 'Skippy'?"
	skpTeaRecipeKnownLine    = "Wait... is this cure a bucket of chocolate milk and snape grass?"
	skpTeaRecipeKnownReply   = "Yes! That's the stuff!"
	skpTeaRecipeKnownConfirm = "Ahhh. Yes, I've made some of that stuff before. I should be able to get you some, no problem."
)

// NpcIdentifiers.SKIPPY{,_2,_3,_4}: drunk, damp,
// hungover and sober forms.
var skpNPCIDs = map[int]bool{2587: true, 2588: true, 2589: true, 2590: true}

type skippyAndTheMogres struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

// One filled with hangover cure gives Skippy a single
// use (the bottomless milk bucket's own event).
func (s *skippyAndTheMogres) bottomlessCure(p *game.Player) bool {
	request := map[string]any{"player": p, "type": skpHangoverCureID, "holds": false}
	s.api.EmitCustomEvent("bottomless-milk:holds", request)
	holds, _ := request["holds"].(bool)
	return holds
}

func (s *skippyAndTheMogres) playVariant(p *game.Player, variant string, npc *game.NPC) bool {
	return s.rt.startTranscript(p, skpNPCID, skpPage, variant, npc)
}

// Plague City teaches the cure when Bravek asks for
// one.
func (s *skippyAndTheMogres) knowsHangoverCureRecipe(p *game.Player) bool {
	request := &game.QuestStageRequest{Player: p, Key: skpPlagueCityKey}
	s.api.EmitCustomEvent("quest:get-stage", request)
	return request.Answered && request.Stage >= skpPlagueCureStage
}

func skpEndDialogue(p *game.Player) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

// ---- transcript sections ----

func skpNPC(text string) p85Step { return p85NPC(skpNPCID, text) }

// "Using a bucket of water on Skippy to sober him
// up".
func (s *skippyAndTheMogres) waterTalk() []p85Step {
	return []p85Step{
		p85Player("Hey, Skippy!"),
		skpNPC("What?"),
		p85Msg(skpWaterMessage),
		skpNPC("Ahhhhhhhhhhgh! That's cold! Are you trying to kill me?"),
		p85Player("Nope, just sober you up. Memory coming back yet?"),
		skpNPC("No. But I could do with a bowl of tea to warm myself up a bit. Go grab me one and we'll talk."),
		p85Player("Any particular type of tea?"),
		skpNPC("Nettle for preference. Just make sure it's hot."),
		skpNPC("And don't throw it at me!"),
		p85Player("What's your problem? You're all clean now."),
	}
}

// The toss itself: consumes the water and starts the
// miniquest.
func (s *skippyAndTheMogres) throwWater() []p85Step {
	return append([]p85Step{p85Act(func(p *game.Player) {
		if s.quest.GetStage(p) != 0 || !p81Has(p, skpBucketOfWaterID, 1) {
			skpEndDialogue(p)
			return
		}
		p81Delete(p, skpBucketOfWaterID, 1)
		p81Give(p, skpBucketID, 1)
		s.quest.SetStage(p, skpStageStarted)
		p.SendMessage(skpStartMessage)
	})}, s.waterTalk()...)
}

// "Talking to him before obtaining nettle tea".
func skpAfterWaterTalk() []p85Step {
	return []p85Step{
		p85Player("Hey, Skippy!"),
		skpNPC("Gaah! Don't drench me again!"),
		p85Player("Hey! I only did that once! Try not to be such a big baby!"),
		skpNPC("So what are you here for then?"),
		p85Player("No real reason. I just thought I would check up on you is all."),
		skpNPC("Well, I'm still wet, still cold and still waiting on that nettle tea."),
	}
}

// "Giving Skippy nettle tea" and its hangover-cure
// recipe branch.
func (s *skippyAndTheMogres) teaTalk(p *game.Player) []p85Step {
	steps := []p85Step{
		p85Player("Hey, Skippy!"),
		skpNPC("Gaah! Don't drench me again!"),
		p85Player("Hey! I only did that once! Try not to be such a big baby!"),
		skpNPC("So what are you here for then?"),
		p85Player("I've come to give you your tea."),
		skpNPC("Excellent! I was thinking I was going to freeze out here!"),
		p85Act(func(p *game.Player) {
			if s.quest.GetStage(p) != skpStageStarted || !p81Has(p, skpNettleTeaID, 1) {
				skpEndDialogue(p)
				return
			}
			p81Delete(p, skpNettleTeaID, 1)
			s.quest.SetStage(p, skpStageHangover)
		}),
		p85ItemMsg(skpNettleTeaID, skpTeaMessage),
		skpNPC("Ohhhhh..."),
		p85Player("What? What's wrong?"),
		skpNPC("Not so loud...I think I have a hangover..."),
		p85Player("Great...Well, I doubt you can remember anything through a hangover. What a waste of nettle tea..."),
		skpNPC("Hey! A little sympathy here?"),
		skpNPC("Owwowwoww... must remember not to shout..."),
		skpNPC("Look, I do know a hangover cure. If you can get me a bucket of the stuff I think I'll be ok."),
	}
	return append(steps, s.teaRecipeSteps(p)...)
}

// The recipe asks for Plague City's version once the
// player has learned it.
func (s *skippyAndTheMogres) teaRecipeSteps(p *game.Player) []p85Step {
	if s.knowsHangoverCureRecipe(p) {
		return []p85Step{
			p85Player(skpTeaRecipeKnownLine),
			skpNPC(skpTeaRecipeKnownReply),
			p85Player(skpTeaRecipeKnownConfirm),
		}
	}
	return []p85Step{
		p85Player("So what is it you need?"),
		skpNPC("A bucket of milk with chocolate ground into it, with a handful of snape grass thrown in on top."),
		p85Player("What? Run that past me again?"),
		skpNPC("Take a bucket of milk, a bar of chocolate and some snape grass."),
		skpNPC("Grind the chocolate with a mortar and pestle."),
		skpNPC("Add the chocolate powder to the milk, then add the snape grass."),
		skpNPC("Then bring it here and I will drink it."),
		skpNPC("The end, and we all live happily ever after. Got it?"),
	}
}

// "Talking to him before obtaining hangover cure".
func skpBeforeCureTalk() []p85Step {
	return []p85Step{
		p85Player("Hey, Skippy!"),
		skpNPC("Egad! Don't you know not to shout around a guy with a hangover?"),
		skpNPC("Ahhhhhg...No more shouting for me..."),
		skpNPC("What is it anyway?"),
		p85Player("I just came back to ask you something."),
		skpNPC("What?"),
		p85Choice(
			p85Opt(skpRecipeOption,
				p85Player(skpRecipeOption),
				skpNPC("Give me strength...Here's what you do. Pay attention!"),
				skpNPC("You take a bucket of milk, a bar of chocolate and some snape grass."),
				skpNPC("Grind the chocolate with a pestle and mortar."),
				skpNPC("Add the chocolate powder to the milk, then add the snape grass."),
				skpNPC("Then bring it here and I will drink it."),
				skpNPC("Are you likely to remember that or should I go get some crayons and draw you a picture?"),
				p85Player("Hey! I remember it now, ok! See you in a bit."),
			),
			p85Opt(skpWhySkippyOption,
				p85Player(skpWhySkippyOption),
				skpNPC("I think it may have something to do with my near- constant raving about mudskippers."),
				skpNPC("That or it's something to do with that time with the dress and the field full of daisies..."),
			),
		),
	}
}

// "Bringing him the hangover cure".
func (s *skippyAndTheMogres) cureTalk() []p85Step {
	return []p85Step{
		p85Player("Hey, Skippy!"),
		skpNPC("Egad! Don't you know not to shout around a guy with a hangover?"),
		skpNPC("Ahhhhhg...No more shouting for me..."),
		skpNPC("What is it anyway?"),
		p85Player("Well Skippy, you will no doubt be glad to hear that I got you your hangover cure!"),
		skpNPC("Gimme!"),
		p85Act(func(p *game.Player) {
			if s.quest.GetStage(p) != skpStageHangover ||
				(!p81Has(p, skpHangoverCureID, 1) && !s.bottomlessCure(p)) {
				skpEndDialogue(p)
				return
			}
			if p81Has(p, skpHangoverCureID, 1) {
				p81Delete(p, skpHangoverCureID, 1)
			} else {
				s.api.EmitCustomEvent("bottomless-milk:spend",
					map[string]any{"player": p, "type": skpHangoverCureID, "spent": false})
			}
			s.quest.Complete(p, CompleteOptions{})
		}),
		p85Msg(skpCureMessage),
		skpNPC("Ahhhhhhhhhhhhhhh..."),
		skpNPC("Much better..."),
		p85Player("Feeling better?"),
		skpNPC("Considerably."),
		p85Player("Then tell me where the mudskippers are!"),
		skpNPC("I wish you wouldn't go looking for them. Those vicious killers will tear you apart."),
		skpNPC("It's all becoming clear to me now..."),
		skpNPC("I was fishing using a Fishing Explosive..."),
		p85Player("A Fishing Explosive?"),
		skpNPC("Well, Slayer Masters sell these highly volatile potions for killing underwater creatures."),
		skpNPC("If you don't feel like lobbing a net about all day you can use them to fish with..."),
		skpNPC("But this time I was startled by what I thought was a giant mudskipper."),
		skpNPC("What it was, infact, was a..."),
		skpNPC("Dramatic Pause..."),
		skpNPC("A Mogre!"),
		p85Player("What exactly is a Mogre?"),
		skpNPC("A Mogre is a type of Ogre that spends most of its time underwater."),
		skpNPC("They hunt giant mudskippers by wearing their skins and swimming close until they can attack them."),
		skpNPC("When I used the Fishing Explosive I scared off all the fish, and so the Mogre got out of the water to express its extreme displeasure."),
		skpNPC("With an iron mace."),
		p85Player("I take it the head injury is responsible for the staggering and yelling?"),
		skpNPC("No, no."),
		skpNPC("My addiction to almost-lethal alcohol did that."),
		skpNPC("But if you are set on finding these Mogres just head south from here until you find Mudskipper Point."),
		p85Player("The mudskipper-eating monsters are to be found at Mudskipper point?"),
		p85Player("Shock!"),
		p85Player("Thanks. I'll be careful."),
	}
}

// ---- interactions ----

func (s *skippyAndTheMogres) talkToSkippy(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	switch stage := s.quest.GetStage(p); {
	case stage >= skpStageComplete:
		s.playVariant(p, skpVariantAfter, event.NPC)
	case stage == skpStageHangover:
		p85Play(p, skpBeforeCureTalk())
	case stage == skpStageStarted:
		p85Play(p, skpAfterWaterTalk())
	default:
		s.playVariant(p, skpVariantBefore, event.NPC)
	}
	return true
}

func (s *skippyAndTheMogres) handleSoberUp(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	stage := s.quest.GetStage(p)
	if stage >= skpStageComplete {
		s.playVariant(p, skpVariantAfterSober, npc)
		return true
	}
	// The wiki has no Sober-Up wording for the damp or
	// hungover forms.
	if stage != 0 {
		return true
	}
	if !p81Has(p, skpBucketOfWaterID, 1) {
		s.playVariant(p, skpVariantNoBucket, npc)
		return true
	}
	throw := append([]p85Step{p85Act(func(p *game.Player) {
		if npc != nil && npc.MovementQueue() != nil && npc.MovementQueue().IsMoving() {
			p.SendMessage(skpMovingMessage)
			skpEndDialogue(p)
		}
	})}, s.throwWater()...)
	p85Play(p, []p85Step{
		p85Player(skpSoberUpPrompt),
		p85Choice(
			p85Opt(skpSoberUpThrowOption, throw...),
			p85Opt(skpSoberUpLeaveOption, p85Player(skpSoberUpLeaveOption)),
		),
	})
	return true
}

func (s *skippyAndTheMogres) handleItemOnSkippy(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !skpNPCIDs[event.NpcID] && event.DefinitionName != skpName {
		return
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	switch {
	case event.ItemID == skpBucketOfWaterID && stage == 0:
		event.Handled = true
		p85Play(p, s.throwWater())
	case event.ItemID == skpNettleTeaID && stage == skpStageStarted:
		event.Handled = true
		p85Play(p, s.teaTalk(p))
	case (event.ItemID == skpHangoverCureID ||
		(event.ItemID == skpBottomlessBucket && s.bottomlessCure(p))) &&
		stage == skpStageHangover:
		event.Handled = true
		p85Play(p, s.cureTalk())
	}
}

func (s *skippyAndTheMogres) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= skpStageComplete {
		return []string{
			"<str>I sobered Skippy up with a bucket of water, a bowl of</str>",
			"<str>nettle tea and a hangover cure.</str>",
			"<str>He told me how to chase mogres out of the water with</str>",
			"<str>fishing explosives.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	}
	if stage >= skpStageHangover {
		return []string{
			"<str>I gave Skippy the nettle tea, but now he has a hangover.</str>",
			"I should bring him a <col=800000>hangover cure</col>: a bucket of",
			"milk with <col=800000>chocolate dust</col> and <col=800000>snape grass</col>.",
		}
	}
	if stage >= skpStageStarted {
		return []string{
			"<str>I threw a bucket of water over Skippy to sober him up.</str>",
			"He wants a bowl of <col=800000>nettle tea</col>. Nettles grow south",
			"of the <col=800000>Draynor Village</col> jail and near the",
			"<col=800000>Edgeville</col> yew trees; boil nettle-water on a range",
			"or fire.",
		}
	}
	return []string{
		"I can start this miniquest by talking to",
		"<col=800000>Skippy</col> south-east of <col=800000>Rimmington</col>, near the",
		"shores.",
		"",
		"There aren't any requirements to start this miniquest.",
	}
}

func registerSkippyAndTheMogres(rt *runtime, api *plugins.Api) *skippyAndTheMogres {
	s := &skippyAndTheMogres{rt: rt, api: api}
	s.quest = rt.registerQuest(api, QuestDef{
		Key:             "skippy_and_the_mogres",
		Name:            "Skippy and the Mogres",
		VarpID:          skpVarp,
		VarbitID:        skpVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(skpStageStarted),
		CompletionValue: intPtr(skpStageComplete),
		QuestPoints:     0,
		OtherRewards:    []string{skpAbilityReward},
		BuildJournal:    s.journal,
	})
	// The cache gives Skippy's variants the option
	// "Talk-To" (capital T), unlike most NPCs.
	api.OnNpcInteraction(skpName, map[string]plugins.NpcInteractionHandler{
		"Talk-to":  s.talkToSkippy,
		"Talk-To":  s.talkToSkippy,
		"Sober-Up": s.handleSoberUp,
	})
	api.OnItemOnNpc(s.handleItemOnSkippy, nil)
	return s
}
