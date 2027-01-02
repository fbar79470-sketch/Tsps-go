package duelarena

import (
	"osrs-go-server/internal/content/prayerunlocks"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// register wires every unit (DuelArena.plugin.js register
// + each unit's attach).
func (s *state) register(api *plugins.Api) {
	s.api = api
	api.RegisterCustomInterface(buildDuelInterface())

	// Persisted attributes.
	api.PersistAttribute(loadoutsAttr, nil)
	api.PersistAttribute(buildAttr, 0)
	api.PersistAttribute(participationAttr, 0)
	api.PersistAttribute(winsAttr, 0)
	api.PersistAttribute(rankedParticipationAttr, 0)
	api.PersistAttribute(rankedWinsAttr, 0)
	api.PersistAttribute(rankAttr, rankedData.startRank)
	api.PersistAttribute(rewardPointsAttr, 0)
	api.PersistAttribute(winStreakAttr, 0)
	api.PersistAttribute(legacyWinsAttr, 0)
	api.PersistAttribute(legacyLossesAttr, 0)
	s.registerScoreboard241(api)

	// Legacy duel.
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		s.processPlayer(event.Player)
		s.rankLogin(event.Player)
	})
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		s.processPlayer(event.Player)
	})
	api.OnPlayerOption(func(event *plugins.PlayerOptionEvent) {
		s.handleOption(event)
		if event.Option == loadoutsOption && s.offersChallenge(event.Player) {
			event.Handled = true
			s.offerShare(event.Player, event.Target)
		}
	})
	api.OnInterfaceActionClick(s.handleInterface)
	api.OnButtonClick(func(event *plugins.ButtonClickEvent) {
		click := &plugins.InterfaceActionClickEvent{
			Player: event.Player, ButtonID: event.ButtonID,
		}
		s.handleInterface(click)
		event.Handled = click.Handled
	})
	disconnect := func(player *game.Player) {
		s.legacyDisconnect(player)
		s.shareForget(player)
		s.unrankedGone(player)
		s.matchGone(player)
	}
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		disconnect(event.Player)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		disconnect(event.Player)
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		s.legacyDeath(event)
		if event.Handled {
			return
		}
		f := s.dying[event.Player]
		if f == nil {
			f = s.fightOf[event.Player]
		}
		delete(s.dying, event.Player)
		if f == nil {
			return
		}
		event.Handled = true
		f.died(event.Player)
	})
	api.OnPlayerBeforeDeath(func(event *plugins.PlayerBeforeDeathEvent) {
		if f := s.fightOf[event.Player]; f != nil {
			f.dyingStarts(event.Player)
		}
	})
	api.OnCustomEvent("pvp:count-stats", func(payload any) {
		event, ok := payload.(*CountStatsEvent)
		if !ok {
			return
		}
		for _, player := range []*game.Player{event.Killer, event.Victim} {
			if player == nil {
				continue
			}
			if s.sessions[player] != nil || s.pendingSafe[player] ||
				s.fightOf[player] != nil ||
				(player.PrivateArea() == nil &&
					arenaBoundary.Inside(player.Location())) {
				event.Allow = false
			}
		}
	})
	api.OnShouldDropItemsOnDeath(func(event *plugins.ShouldDropItemsOnDeathEvent) {
		if event.Player.Dueling().InDuel() || s.pendingSafe[event.Player] ||
			s.fightOf[event.Player] != nil || s.dying[event.Player] != nil {
			event.ShouldDrop = plugins.BoolPtr(false)
		}
	})
	api.OnCanAttack(func(event *plugins.CanAttackEvent) {
		attacker := event.Attacker.AsPlayer()
		target := event.Target.AsPlayer()
		if (attacker != nil && s.sessions[attacker] != nil) ||
			(target != nil && s.sessions[target] != nil) {
			allow := attacker != nil && target != nil &&
				attacker.Dueling().State() == game.DuelStateInDuel &&
				target.Dueling().State() == game.DuelStateInDuel &&
				attacker.Dueling().Interact() == target &&
				target.Dueling().Interact() == attacker
			event.Allow = plugins.BoolPtr(allow)
		}
	})
	prevent := func(player *game.Player) bool {
		return s.sessions[player] != nil
	}
	api.OnCanTeleport(func(event *plugins.CanTeleportEvent) {
		if prevent(event.Player) {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanTrade(func(event *plugins.CanTradeEvent) {
		if prevent(event.Player) {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanBank(func(event *plugins.CanBankEvent) {
		if prevent(event.Player) {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanShop(func(event *plugins.CanShopEvent) {
		if prevent(event.Player) {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanEat(func(event *plugins.CanEatEvent) {
		if event.Player.Dueling().InDuel() &&
			hasRule(event.Player, game.DuelRuleNoFood) {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCustomEvent("phoenix-necklace:eligible", func(payload any) {
		event, ok := payload.(*PhoenixEligibleEvent)
		if ok && event.Player.Dueling().InDuel() &&
			hasRule(event.Player, game.DuelRuleNoFood) {
			event.Blocked = true
		}
	})
	api.OnCanDrink(func(event *plugins.CanDrinkEvent) {
		if event.Player.Dueling().InDuel() &&
			hasRule(event.Player, game.DuelRuleNoPotions) {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanEquip(func(event *plugins.CanEquipEvent) {
		player := event.Player
		if !player.Dueling().InDuel() {
			return
		}
		blocked := false
		for _, rule := range equipmentRules {
			if rule.EquipmentSlot() == event.Slot && hasRule(player, rule) {
				blocked = true
			}
		}
		if event.Slot == game.WeaponSlot {
			defs := player.ItemDefinitions()
			if hasRule(player, game.DuelRuleLockWeapon) ||
				(hasRule(player, game.DuelRuleFunWeapons) &&
					!isFunWeapon(player, event.Item)) ||
				(hasRule(player, game.DuelRuleNoShield) && defs != nil &&
					defs.IsDoubleHanded(event.Item.ID())) {
				blocked = true
			}
		}
		if blocked {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanUnequip(func(event *plugins.CanUnequipEvent) {
		if event.Player.Dueling().InDuel() &&
			event.Slot == game.WeaponSlot &&
			(hasRule(event.Player, game.DuelRuleLockWeapon) ||
				hasRule(event.Player, game.DuelRuleFunWeapons)) {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) {
		sessions := map[*LegacySession]bool{}
		for _, sess := range s.sessions {
			sessions[sess] = true
		}
		for sess := range sessions {
			s.end(sess, nil)
		}
		s.battleShutdown()
		s.matchShutdown()
	})
	api.OnCustomEvent("player:option-route", s.routeChallenge)

	// Scoreboard + hospital.
	api.OnCustomEvent("duelarena:duel-won", s.duelWon)
	api.OnObjectInteractionNamed("Scoreboard",
		map[string]plugins.ObjectInteractionHandler{"View": s.scoreboardView})
	nurses := []string{}
	for name := range nurseNames {
		nurses = append(nurses, name)
	}
	api.OnNpcsInteraction(nurses,
		map[string]plugins.NpcInteractionHandler{"Heal": s.healOption})
	api.OnCustomEvent("npc-dialogue:action", s.healAction)
	api.OnNpcDialogueCondition(s.answerCondition)

	// Rank + currency.
	api.RegisterShopCurrency("PVP ARENA POINTS", plugins.ShopCurrencyHandler{
		Name:   "PvP Arena Points",
		Amount: func(player *game.Player) int { return s.pointsOf(player) },
		Add: func(player *game.Player, amount int) {
			s.addPoints(player, max(0, amount))
		},
		Remove: func(player *game.Player, amount int) {
			s.addPoints(player, -min(s.pointsOf(player), max(0, amount)))
		},
	})
	api.OnCustomEvent("shop:delivery", s.rewardShopDelivery)
	if ids := s.locIDs("pvpa_recruitment_board", "pvpa_recruitment_board02"); len(ids) > 0 {
		api.OnObjectThirdClick(ids, func(event *plugins.ObjectInteractionEvent) bool {
			return s.showRank(event.Player)
		})
	}

	// Stash snapshot.
	api.OnCustomEvent("persistence:snapshot", s.stashSnapshot)

	// Loadouts: chest, editors, sharing.
	if ids := s.locIDs("pvpa_lobby_supplies_chest"); len(ids) > 0 {
		api.OnObjectFirstClick(ids, func(event *plugins.ObjectInteractionEvent) bool {
			return s.openChest(event.Player, 0)
		})
	}
	if id := s.component(suppliesInterface + ":buildtypes"); id >= 0 {
		api.OnInterfaceActionButton([]int{id}, s.chooseChestBuild)
	}
	if ids := s.editorComponents(); len(ids) > 0 {
		api.OnInterfaceActionButton(ids, func(event *plugins.InterfaceActionClickEvent) bool {
			for _, iface := range []string{suppliesInterface, unrankedInterface} {
				if s.editorClick(iface, event) {
					return true
				}
			}
			return false
		})
	}
	api.OnCustomEvent("player:widget-action", func(payload any) {
		event, ok := payload.(*plugins.WidgetActionEvent)
		if !ok {
			return
		}
		for _, iface := range []string{suppliesInterface, unrankedInterface} {
			if s.editorDrag(iface, event) {
				return
			}
		}
	})
	shareTabs := []int{}
	for b := 0; b < 3; b++ {
		if id := s.component(shareInterface + ":tab_equipment" + itoa(b)); id >= 0 {
			shareTabs = append(shareTabs, id)
		}
	}
	if len(shareTabs) > 0 {
		api.OnInterfaceActionButton(shareTabs, s.shareTab)
	}
	if id := s.component(shareInterface + ":copy"); id >= 0 {
		api.OnInterfaceActionButton([]int{id}, s.shareCopy)
	}

	// Battle.
	api.RegisterSpellRuneSource(runePouch{s: s})
	if ids := s.locIDs("pvpa_battlearea_trapdoor"); len(ids) > 0 {
		api.OnObjectFirstClick(ids, func(event *plugins.ObjectInteractionEvent) bool {
			f := s.fightOf[event.Player]
			if f == nil {
				return false
			}
			f.trapdoor(event.Player)
			return true
		})
	}
	if ids := s.locIDs("pvpa_battlearea_spectatorportal"); len(ids) > 0 {
		portal := func(event *plugins.ObjectInteractionEvent) bool {
			f := s.fightOf[event.Player]
			if f == nil {
				return false
			}
			f.portal(event.Player)
			return true
		}
		api.OnObjectFirstClick(ids, portal)
		api.OnObjectSecondClick(ids, portal)
	}
	api.OnCustomEvent("player:death-bones", func(payload any) {
		event, ok := payload.(*game.DeathBonesEvent)
		if ok && (s.fightOf[event.Player] != nil || s.dying[event.Player] != nil) {
			event.Allow = false
		}
	})
	api.OnCanGainExperience(func(event *plugins.CanGainExperienceEvent) {
		if s.fightOf[event.Player] != nil {
			event.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCustomEvent("prayer:unlocks-bypass", func(payload any) {
		event, ok := payload.(*prayerunlocks.UnlocksBypassRequest)
		if ok && s.fightOf[event.Player] != nil {
			event.Bypass = true
		}
	})

	// Unranked screen.
	for name, handler := range map[string]plugins.InterfaceActionButtonHandler{
		"buildtypes":       s.chooseBuild,
		"build_confirm":    s.acceptBuild,
		"opponent_copy":    s.copyOpponent,
		"opponent_confirm": s.acceptLoadout,
	} {
		if id := s.screenUID(name); id >= 0 {
			api.OnInterfaceActionButton([]int{id}, handler)
		}
	}
	api.OnCustomEvent("interface:closed", func(payload any) {
		event, ok := payload.(game.InterfaceClosedEvent)
		if !ok {
			if pointer, isPointer := payload.(*game.InterfaceClosedEvent); isPointer && pointer != nil {
				event = *pointer
				ok = true
			}
		}
		if !ok {
			return
		}
		s.duelScreenClosed(event.Player, event.InterfaceID)
		s.shareClosed(event.Player, event.InterfaceID)
	})

	// Matchmaking: panel, steps, chest, ready.
	api.OnInterfaceActionClick(s.openPvpArena)
	api.OnInterfaceActionClick(s.sidePanelButton)
	for _, name := range []string{
		"pvpa_stagingarea_entry", "pvpa_stagingarea_entry02",
	} {
		if ids := s.locIDs(name); len(ids) > 0 {
			api.OnObjectFirstClick(ids, s.stepsUp(name))
		}
	}
	if ids := s.locIDs("pvpa_stagingarea_exit", "pvpa_stagingarea_exit02"); len(ids) > 0 {
		api.OnObjectFirstClick(ids, s.stepsDown)
		api.OnObjectSecondClick(ids, s.stepsDown)
	}
	if ids := s.locIDs("pvpa_stagingarea_supplies_chest"); len(ids) > 0 {
		api.OnObjectFirstClick(ids, s.stagingChest)
	}
	if id := s.component(suppliesInterface + ":top"); id >= 0 {
		api.OnInterfaceActionButton([]int{id}, s.readyButton)
	}

}

func (s *state) locIDs(names ...string) []int {
	ids := []int{}
	for _, name := range names {
		if id := s.tables.locID(name); id >= 0 {
			ids = append(ids, id)
		}
	}
	return ids
}
