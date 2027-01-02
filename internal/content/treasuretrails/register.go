package treasuretrails

import (
	"osrs-go-server/internal/plugins"
)

// Plugin values, registered in init (upstream plugin entries).

func (s *state) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

var BeginnerTreasureTrailsPlugin = plugins.Plugin{
	Name:        "BeginnerTreasureTrails",
	Description: "Beginner clue scroll trails: the clue runtime, rewards, collection log count and the minor and major scroll case capacity.",
	Register: func(api *plugins.Api) {
		shared.attach(api)
		for _, t := range tiers {
			api.PersistAttribute(completedAttr(t), 0)
		}
		registerScoreboard239(api)
		api.OnItemActionNamed("Clue scroll (beginner)", map[string]plugins.ItemActionHandler{
			"Read": shared.beginnerRead, "Check steps": shared.beginnerCheckSteps,
		}, nil)
		api.OnItemActionNamed("Strange device", map[string]plugins.ItemActionHandler{
			"Feel": shared.beginnerFeel,
		}, nil)
		api.OnItemActionNamed("Reward casket (beginner)", map[string]plugins.ItemActionHandler{
			"Open": func(e *plugins.PluginItemActionEvent) bool {
				return shared.openCasket(e, tierByName("beginner"))
			},
		}, nil)
		api.OnBeforeNpcInteraction(shared.beginnerTalk)
		api.OnCanUseItem(shared.beginnerDig)
		api.OnCustomEvent("player:emote", shared.beginnerEmote)
		api.OnCustomEvent("player:can-emote", shared.beginnerCanEmote)
		api.OnCustomEvent("collection-log:category-count", shared.categoryCount)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.restoreCounts(e.Player)
			shared.syncCases(e.Player)
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) { shared.leave(e.Player) })
		api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) { shared.leave(e.Player) })
		api.OnInterfaceActionButton([]int{(203 << 16) | 1}, func(e *plugins.InterfaceActionClickEvent) bool {
			if snd := senderOf(e.Player); snd != nil {
				snd.SendInterfaceRemoval()
			}
			return true
		})
		// Beginner capacity (beginner/Capacity): milestone cases
		// ride the shared milestone-rewards answerer in
		// ClueCapacity; the beginner case Open actions are
		// registered there too (same outcome, one handler).
	},
}

var CasketRewardScreenPlugin = plugins.Plugin{
	Name:        "CasketRewardScreen",
	Description: "Shows the reward screen when opening elite and master clue caskets, then delivers the items to the inventory or ground when it closes, even across logout.",
	Register: func(api *plugins.Api) {
		shared.attach(api)
		api.PersistAttribute(pendingAttr, []pendingReward{})
		api.OnCustomEvent("interface:closed", shared.rewardScreenClosed)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { shared.settlePending(e.Player) })
	},
}

var ClueCapacityPlugin = plugins.Plugin{
	Name:        "ClueCapacity",
	Description: "Limits how many clue scrolls, caskets and vessels a player may hold across all six tiers, including case and Mimic bonuses, and opens nests, bottles and geodes.",
	Register: func(api *plugins.Api) {
		shared.attach(api)
		for _, entry := range caseEntries() {
			api.PersistAttribute(entry.attribute, false)
		}
		api.PersistAttribute(vesselDisabledAttr, false)
		for _, t := range tiers {
			api.OnItemActionNamed("Scroll box ("+t.name+")", map[string]plugins.ItemActionHandler{
				"Open": shared.openBox,
			}, nil)
			if t.name != "master" {
				api.OnItemActionNamed("Clue bottle ("+t.name+")", map[string]plugins.ItemActionHandler{
					"Open": shared.openBottle,
				}, nil)
			}
		}
		for id := range caseEntries() {
			name := shared.itemName(id)
			if name == "" {
				name = caseName(id)
			}
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Open": shared.openCase,
			}, nil)
		}
		api.OnCustomEvent("treasure-trails:capacity", shared.queryCapacity)
		api.OnCustomEvent("treasure-trails:can-receive", shared.canReceive)
		api.OnCustomEvent("treasure-trails:clue-item", shared.clueItem)
		api.OnCustomEvent("treasure-trails:open-vessel", shared.openVesselEvent)
		api.OnCustomEvent("treasure-trails:case-eligible", shared.caseEligibleEvent)
		api.OnCustomEvent("treasure-trails:milestone-rewards", shared.milestoneRewards)
		api.OnCustomEvent("ground-items:take", shared.prepareTake)
		api.OnCustomEvent("ground-items:taken", shared.taken)
		api.OnCustomEvent("npc-drops:roll", shared.filterDrops)
		api.OnCustomEvent("treasure-trails:missed-clue", shared.missedClue)
		api.OnCustomEvent("treasure-trails:vessel-chance", shared.vesselChance)
		api.OnNpcDialogueCondition(shared.vesselCondition)
		api.OnCustomEvent("npc-dialogue:condition", shared.vesselConditionChosen)
		api.OnCustomEvent("npc-dialogue:choice", shared.vesselConfirmChoice)
		api.OnCustomEvent("npc-dialogue:start", shared.vesselClearOnStart)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { shared.syncCases(e.Player) })
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			shared.mu.Lock()
			delete(shared.vesselPend, e.Player)
			shared.mu.Unlock()
		})
	},
}

func caseName(id int) string {
	for _, t := range tiers {
		if id == t.caseMinorID {
			return "Minor " + t.name + " scroll case"
		}
		if id == t.caseMajorID {
			return "Major " + t.name + " scroll case"
		}
	}
	return "Mimic scroll case"
}

var RewardCasketsPlugin = plugins.Plugin{
	Name:        "RewardCaskets",
	Description: "Rolls the reward items for a treasure trail casket by tier when the trails plugin asks, applying the player's unique-roll multiplier.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.attach(api)
		api.OnCustomEvent("treasure-trails:roll-casket", shared.rollCasketEvent)
	},
}

var TreasureTrailsPlugin = plugins.Plugin{
	Name:        "TreasureTrails",
	Description: "Clue scroll treasure trails: clue steps, caskets, STASH units, puzzle boxes, skill and light clues, Falo, hot-cold devices and Watson.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.attach(api)
		shared.loadCatalogues()
		api.PersistAttribute(lastReadAttr, nil)
		api.PersistAttribute(stashBuiltAttr, []int{})
		api.PersistAttribute(stashStoredAttr, map[string][]int{})
		for _, tierName := range watsonTiers {
			api.PersistAttribute(watsonAttr(tierName), false)
		}
		for _, t := range memberTiers {
			api.PersistAttribute(completedAttr(t), 0)
			api.OnItemActionNamed("Clue scroll ("+t.name+")", map[string]plugins.ItemActionHandler{
				"Read": shared.readClue, "Check steps": shared.checkSteps,
			}, nil)
			api.OnItemActionNamed("Challenge scroll ("+t.name+")", map[string]plugins.ItemActionHandler{
				"Read": shared.readClue,
			}, nil)
			tierCopy := t
			api.OnItemActionNamed("Reward casket ("+t.name+")", map[string]plugins.ItemActionHandler{
				"Open": func(e *plugins.PluginItemActionEvent) bool {
					return shared.openCasket(e, tierCopy)
				},
			}, nil)
			if len(t.puzzleImages) > 0 {
				api.OnItemActionNamed("Puzzle box ("+t.name+")", map[string]plugins.ItemActionHandler{
					"Open": shared.openPuzzle,
				}, nil)
			}
		}
		api.OnItemActionNamed("Light box", map[string]plugins.ItemActionHandler{
			"Open": shared.openLight,
		}, nil)
		api.OnItemActionNamed("Strange device", map[string]plugins.ItemActionHandler{
			"Feel": shared.hotColdFeel,
		}, nil)
		for part := 1; part <= 3; part++ {
			api.OnItemActionNamed("Torn clue scroll (part "+itoa(part)+")", map[string]plugins.ItemActionHandler{
				"Combine": shared.partCombine, "Inspect": shared.partInspect,
			}, nil)
		}
		api.OnCustomEvent("treasure-trails:current-step", shared.currentStep)
		api.OnCustomEvent("npc-drops:add", shared.keyDrop)
		api.OnBeforeNpcInteraction(shared.talk)
		api.OnBeforeNpcInteraction(shared.sherlockTalk)
		api.OnBeforeNpcInteraction(shared.faloTalk)
		api.OnBeforeNpcInteraction(shared.hotColdTalk)
		api.OnBeforeNpcInteraction(shared.partTalk)
		api.OnBeforeNpcInteraction(shared.watsonCheck)
		api.OnBeforeObjectInteraction(shared.search)
		api.OnBeforeObjectInteraction(shared.partSearch)
		api.OnBeforeObjectInteraction(shared.stashInteract)
		api.OnCanUseItem(shared.dig)
		api.OnCanUseItem(shared.hotColdDig)
		api.OnCanUseItem(shared.partDig)
		api.OnCustomEvent("player:emote", shared.emote)
		api.OnCustomEvent("audio:play-song", shared.songPlayed)
		api.OnCustomEvent("collection-log:category-count", shared.categoryCount)
		api.OnCustomEvent("treasure-trails:stashes", shared.stashesEvent)
		api.OnCustomEvent("sliding-puzzle:opened", shared.slidingPuzzleOpened)
		api.OnItemOnNpc(shared.faloShowItem, nil)
		api.OnItemOnNpc(shared.watsonUseClue, nil)
		if shared.defs != nil {
			if component, ok, err := shared.defs.GetComponentId("trail_slidepuzzle:pieces"); err == nil && ok {
				api.OnInterfaceActionButton([]int{component}, shared.puzzleClick)
			}
			api.OnInterfaceActionButton(shared.lightButtonIDs(), shared.lightClick)
		}
		// Sherlock skill-challenge events.
		events := map[string]bool{}
		for _, challenge := range skillChallenges {
			events[challenge.event] = true
		}
		for event := range events {
			eventName := event
			if eventName == "npc-death" {
				api.OnNpcDeath(func(e *plugins.NpcDeathEvent) {
					shared.skillPerformed(eventName, e.Killer, e)
				})
			} else {
				api.OnCustomEvent(eventName, func(payload any) {
					shared.skillPerformed(eventName, payloadPlayer(payload), payload)
				})
			}
		}
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.restoreCounts(e.Player)
			shared.stashRestore(e.Player)
			shared.watsonSync(e.Player)
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) { shared.leave(e.Player) })
		api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) { shared.leave(e.Player) })
		api.OnPlayerDeath(func(e *plugins.PlayerDeathEvent) { shared.leave(e.Player) })
		api.OnNpcDeath(shared.encounterDied)
		api.OnNpcDeath(shared.killDrop)
	},
}

func init() {
	plugins.Register(BeginnerTreasureTrailsPlugin)
	plugins.Register(CasketRewardScreenPlugin)
	plugins.Register(ClueCapacityPlugin)
	plugins.Register(RewardCasketsPlugin)
	plugins.Register(TreasureTrailsPlugin)
}
