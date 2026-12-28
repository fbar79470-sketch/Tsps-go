package quests

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Learning the Ropes (LearningTheRopes.Quest.js, 181
// lines; free-to-play, Tutorial Island made a trackable
// quest on 22 Oct 2025). Tutorial Island landed Phase 102;
// its step listener (tutorial:step) drives this quest.
//
// The quest has no varp of its own: the cache's
// quest-list script maps its row to get_varp 281, the
// tutorial progress varp, and the row's endstate is
// 671, the step where the Wind Strike task hands over
// to the Magic Instructor. Stage values are therefore
// the tutorial step values: 1 past-experience screen,
// 650 cast Wind Strike, 671 complete, 680 home
// teleport, 1000 left the island.
//
// Tutorial Island (Phase 102) produces the steps: its
// setProgress emits "tutorial:step" and the listener below
// mirrors each step into the quest stage, completing at
// 671. The plugin ships off by default upstream, so with it
// off the quest stays not-started (the login/bootstrap
// mirror still resyncs any persisted progress). The
// starter kit (bronze tools, runes, 25 banked coins) is
// granted by the tutorial's leave flow, not by this file.
//
// Rewards (OSRS Wiki): 1 Quest point, access to the
// mainland, the Lumbridge Home Teleport, the tutorial's
// equipment and runes, and 25 coins in the bank.

const (
	learningVarp          = 281 // "tutorial" (quest-list script, quest dbrow)
	learningStageStarted  = 1   // STEP.PAST_EXPERIENCE
	learningStageComplete = 671 // STEP.LEAVE_TALK, the quest row's endstate

	// Tutorial step thresholds the journal objective
	// reads (tutorial-island.json step values).
	learningStepSurvivalTalk   = 20
	learningStepChefTalk       = 140
	learningStepQuestTalk      = 220
	learningStepMiningTalk     = 260
	learningStepCombatTalk     = 370
	learningStepOpenBank       = 510
	learningStepPrayerTalk     = 550
	learningStepMagicTalk      = 620
	learningStepCastWindStrike = 650

	// learningProgressAttribute is the tutorial's saved
	// progress (Common.TutorialIsland PROGRESS_ATTRIBUTE),
	// persisted by the TutorialIsland plugin (Phase 102).
	learningProgressAttribute = "tutorial-island:progress"
)

// learningRopes is the Learning the Ropes content
// state.
type learningRopes struct {
	rt    *runtime
	quest *Quest
}

// applyTutorialProgress mirrors a tutorial step into
// the quest stage, completing it on crossing 671
// (applyTutorialProgress), driven by Tutorial Island's
// tutorial:step emit (Phase 102). Completing writes the
// endstate to the shared
// varp, so the stage then still follows the step:
// skipping the island jumps straight to 1000.
func (l *learningRopes) applyTutorialProgress(p *game.Player, value int) {
	if p == nil || p.IsBot {
		return
	}
	if value >= learningStageComplete && !l.quest.IsComplete(p) {
		l.quest.Complete(p, CompleteOptions{})
	}
	// A jump straight past the threshold (the island
	// skip, or a save resync) still leaves the durable
	// stage and the shared tutorial varp at the value
	// the tutorial actually reached.
	if l.quest.GetStage(p) != value {
		l.quest.SetStage(p, value)
	}
}

// tutorialProgress reads the saved tutorial progress;
// -1 when absent (Tutorial.progress's no-progress
// reading, minus the legacy migration and league gate,
// which belong to the tutorial content).
func learningTutorialProgress(p *game.Player) int {
	if p == nil || p.GetAttribute(learningProgressAttribute) == nil {
		return -1
	}
	return attrInt(p.GetAttribute(learningProgressAttribute))
}

// onLogin resyncs the quest stage from persisted
// tutorial progress (onLogin): an account that reached
// the completion point before this quest existed is
// completed quietly (no scroll on login), and every
// account's stage follows its tutorial progress. With
// the tutorial off the progress attribute is absent and
// this returns immediately.
func (l *learningRopes) onLogin(p *game.Player) {
	if p == nil {
		return
	}
	value := learningTutorialProgress(p)
	if value < learningStageStarted {
		return
	}
	if value >= learningStageComplete && !l.quest.IsComplete(p) {
		total := attrInt(p.GetAttribute(questPointsAttribute)) + l.quest.def.QuestPoints
		p.SetAttribute(questPointsAttribute, total)
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarp(questPointsVarp, total)
		}
	}
	if l.quest.GetStage(p) != value {
		l.quest.SetStage(p, value)
	}
}

// learningObjective is the current tutorial task, in
// the journal's voice (currentObjective).
func learningObjective(stage int) []string {
	switch {
	case stage >= learningStepCastWindStrike:
		return []string{"I should cast <col=800000>Wind Strike</col> on a chicken for the", "Magic Instructor."}
	case stage >= learningStepMagicTalk:
		return []string{"I should speak to the <col=800000>Magic Instructor</col> about magic."}
	case stage >= learningStepPrayerTalk:
		return []string{"I should speak to <col=800000>Brother Brace</col> in the chapel and", "learn about Prayer."}
	case stage >= learningStepOpenBank:
		return []string{"I should visit the <col=800000>bank</col> and then talk to the", "<col=800000>Account Guide</col>."}
	case stage >= learningStepCombatTalk:
		return []string{"I should learn about <col=800000>combat</col> from the Combat Instructor", "at the rat pen."}
	case stage >= learningStepMiningTalk:
		return []string{"I should learn about <col=800000>Mining and Smithing</col> in the caves", "below the Quest Guide's house."}
	case stage >= learningStepQuestTalk:
		return []string{"I should speak to the <col=800000>Quest Guide</col> and open my", "quest list."}
	case stage >= learningStepChefTalk:
		return []string{"I should speak to the <col=800000>Master Chef</col> and bake some bread."}
	case stage >= learningStepSurvivalTalk:
		return []string{"I should speak to the <col=800000>Survival Expert</col>, catch some", "shrimp and cook them on a fire."}
	default:
		return []string{"I should speak to the <col=800000>Gielinor Guide</col> to begin the", "tutorial."}
	}
}

// learningJournal renders the journal lines by stage
// (buildJournal; the completed journal as captured).
func learningJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= learningStageComplete {
		return []string{
			"<str>I arrived on Tutorial Island and met the Gielinor Guide, who</str>",
			"<str>welcomed me on my journey to becoming an adventurer.</str>",
			"<str>I met Brynna, the Survival Expert. She taught me how to catch</str>",
			"<str>shrimp with a fishing net, and then how to cook those shrimp</str>",
			"<str>on a fire made from logs I had cut myself.</str>",
			"<str>Lev, the Master Chef, explained proper cooking techniques to</str>",
			"<str>me. With his guidance I made a loaf of bread from flour and</str>",
			"<str>water.</str>",
			"<str>The Quest Guide taught me about my quest list and quest</str>",
			"<str>journals. These are a useful tool for tracking my progress</str>",
			"<str>through quests in Gielinor.</str>",
			"<str>I then met Dezzick, the Mining Instructor. He handed me a</str>",
			"<str>pickaxe and tasked me with mining some copper and tin ores</str>",
			"<str>in order to smelt a bronze bar in the furnace, which I managed</str>",
			"<str>to successfully complete!</str>",
			"<str>Dezzick told me to make a bronze dagger with the bronze bar I</str>",
			"<str>had smelted. To that end, he handed me a hammer and pointed</str>",
			"<str>me to the anvils.</str>",
			"<str>Vannaka taught me how to equip and unequip my weapons and</str>",
			"<str>armour from my inventory in order to prepare me for combat.</str>",
			"<str>I managed to kill a rat in Vannaka's cage.</str>",
			"<str>Vannaka taught me the basics of melee and ranged combat,</str>",
			"<str>giving me the weapons I needed to achieve that.</str>",
			"<str>It would appear I can safely store my items with the Bank of</str>",
			"<str>Gielinor, which will make them accessible from any branch and</str>",
			"<str>means I don't have to carry them everywhere with me.</str>",
			"<str>According to the Account Guide, I should be proactive with my</str>",
			"<str>security to protect my account.</str>",
			"<str>Brother Brace taught me about the Prayer skill. It can provide</str>",
			"<str>a number of benefits to my regular activities, but costs</str>",
			"<str>prayer points which can be restored at any altar or holy site. I</str>",
			"<str>can train it by burying bones and scattering ashes.</str>",
			"<str>Having met Terrova, I was instructed to cast Wind Strike on</str>",
			"<str>one of his chickens. Fortunately, my magical prowess allowed</str>",
			"<str>me to successfully achieve this.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
			"<str>I can stay on Tutorial Island to learn more about Ironman</str>",
			"<str>mode, or use my Home Teleport to travel to the mainland.</str>",
		}
	}
	if stage >= learningStageStarted {
		lines := []string{
			"I am on <col=800000>Tutorial Island</col>, learning the basics of",
			"Gielinor from the island's instructors.",
			"",
		}
		return append(lines, learningObjective(stage)...)
	}
	return []string{
		"I can start this quest by talking to the",
		"<col=800000>Quest Guide</col> on <col=800000>Tutorial Island</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// tutorialStepEvent is Tutorial Island's "tutorial:step"
// payload (Phase 102).
type tutorialStepEvent struct {
	Player *game.Player
	Value  int
}

// registerLearningTheRopes registers Learning the Ropes,
// its tutorial:step listener (Tutorial.onStep) and its
// login/bootstrap resync.
func registerLearningTheRopes(rt *runtime, api *plugins.Api) *learningRopes {
	l := &learningRopes{rt: rt}
	l.quest = rt.registerQuest(api, QuestDef{
		Key:             "learning_the_ropes",
		Name:            "Learning the Ropes",
		VarpID:          learningVarp,
		HasVarp:         true,
		StartedValue:    intPtr(learningStageStarted),
		CompletionValue: intPtr(learningStageComplete),
		QuestPoints:     1,
		OtherRewards: []string{
			"Access to the Mainland",
			"The Lumbridge Home Teleport",
			"Tutorial equipment and runes",
			"25 Coins (banked)",
		},
		BuildJournal: learningJournal,
	})
	api.OnCustomEvent("tutorial:step", func(payload any) {
		if ev, ok := payload.(*tutorialStepEvent); ok && ev.Player != nil {
			l.applyTutorialProgress(ev.Player, ev.Value)
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			l.onLogin(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		l.onLogin(bootstrapPlayer(payload))
	})
	return l
}
