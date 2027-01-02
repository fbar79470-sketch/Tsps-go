package achievementdiaries

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Plugin is the AchievementDiaries entry (members: true).
// Phase 75 wires Lumbridge & Draynor plus the Actions subset;
// Phase 94 adds Varrock + Falador; Phase 117 adds Desert,
// Karamja, Wilderness and Morytania; Phase 118 adds Ardougne,
// Fremennik, Kandarin, Kourend & Kebos and Western Provinces
// plus Cape/NotedDrops — all twelve diaries wired. Progress,
// journal, rewards and lamps cover all twelve diaries.
var Plugin = plugins.Plugin{
	Name:        "AchievementDiaries",
	Description: "Achievement diaries: task lists, progress, tier reward claims and lamps, plus the ::diary command to inspect, complete or reset tiers.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		// Progress.
		api.PersistAttribute(tasksAttribute, map[string][]string{})
		api.PersistAttribute(rewardsAttribute, map[string][]string{})
		if t := shared.tablesOrNil(); t != nil {
			for _, diary := range t.Diaries {
				api.PersistAttribute("diary."+diary.Key+".tasks", nil)
				api.PersistAttribute("diary."+diary.Key+".rewards", nil)
			}
		}
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			shared.restoreProgress(event.Player)
		})
		// Journal.
		api.OnInterfaceActionClick(shared.journalClick)
		api.OnCustomEvent("interface:closed", shared.interfaceClosed)
		// Rewards.
		if t := shared.tablesOrNil(); t != nil {
			for _, diary := range t.Diaries {
				api.OnNpcInteraction(diary.NPC, map[string]plugins.NpcInteractionHandler{
					"Talk-to": shared.talkToRewardNPC,
				})
			}
		}
		api.OnCustomEvent("npc-dialogue:action", shared.reclaim)
		// Lamps.
		api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
			"Rub": shared.rubLamp,
		}, nil)
		// Bones to Peaches.
		api.OnSpellCast(shared.castBonesToPeaches)
		// Lumbridge & Draynor + Actions.
		shared.registerLumbridge(api)
		// Varrock + Falador (Phase 94).
		shared.registerVarrock(api)
		shared.registerFalador(api)
		// Desert + Karamja + Wilderness + Morytania (Phase 117).
		shared.registerDesert(api)
		shared.registerKaramja(api)
		shared.registerWilderness(api)
		shared.registerMorytania(api)
		// Ardougne + Fremennik + Kandarin + Kourend & Kebos +
		// Western Provinces + Cape/NotedDrops (Phase 118).
		shared.registerArdougne(api)
		shared.registerFremennik(api)
		shared.registerKandarin(api)
		shared.registerKourend(api)
		shared.registerWestern(api)
		shared.registerNotedDrops(api)
		shared.registerCape(api)
		// Answerers + command.
		api.OnCustomEvent("diary:task", shared.onDiaryTask)
		api.OnCustomEvent("diary:is-complete", shared.onDiaryIsComplete)
		api.OnCustomEvent("diary:is-started", shared.onDiaryIsStarted)
		api.OnCustomEvent("diary:has-task", shared.onDiaryHasTask)
		api.OnCustomEvent("diary:is-reward-claimed", shared.onDiaryIsRewardClaimed)
		api.OnCustomEvent("diary:all-complete", shared.onDiaryAllComplete)
		api.OnCustomEvent("diary:tokkul", shared.onDiaryTokkul)
		shared.registerScoreboard241(api)
		api.RegisterCommand("diary", shared.diaryCommand, game.RightsAdministrator,
			"Show or set achievement diary progress: ::diary <name> [tier|all] [complete|reset]")
	},
}

func init() {
	plugins.Register(Plugin)
	plugins.Register(hansPlugin)
	plugins.Register(emotesPlugin)
}
