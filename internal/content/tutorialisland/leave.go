package tutorialisland

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Leave unit: starting, the skip offer, the Home Teleport off
// the island and the starter kit.

func (s *state) clearItems(p *game.Player) {
	inv := p.Inventory()
	for slot := 0; slot < inv.Capacity(); slot++ {
		if item := inv.ItemAt(slot); item.IsValid() && item.ID() > 0 {
			inv.DeleteAtSlot(slot, item.Amount(), true)
		}
	}
	equipment := p.Equipment()
	equipment.ResetItems()
	game.AssignWeaponInterface(p)
	equipment.RefreshItems()
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

func giveStarterKit(p *game.Player) {
	inv := p.Inventory()
	for _, item := range []int{
		itemBronzeAxe, itemBronzePickaxe, itemTinderbox, itemSmallFishingNet, itemShrimps,
		itemBronzeDagger, itemBronzeShort, itemWoodenShield, itemShortbow,
	} {
		inv.Adds(item, 1)
	}
	inv.Adds(itemBronzeArrow, 25)
	inv.Adds(itemAirRune, 25)
	inv.Adds(itemMindRune, 15)
	inv.Adds(itemBucket, 1)
	inv.Adds(itemPot, 1)
	inv.Adds(itemBread, 1)
	inv.Adds(itemWaterRune, 6)
	inv.Adds(itemEarthRune, 4)
	inv.Adds(itemBodyRune, 2)
}

// complete ends the tutorial where the player stands (or at the
// world's spawn when that isn't Lumbridge).
func (s *state) complete(p *game.Player) {
	p.SetAttribute(skipPendingAttr, nil)
	s.clearItems(p)
	giveStarterKit(p)
	s.giveBankCoins(p)
	spawn := game.Location{X: 3089, Y: 3524, Z: 0}
	if s.hasSpawn {
		spawn = s.spawn
	}
	nearLumbridge := abs(spawn.X-lumbridgeX) <= 32 && abs(spawn.Y-lumbridgeY) <= 32
	if !nearLumbridge || atTutorial(p) {
		game.MovePlayerTo(p, spawn)
	}
	s.setProgress(p, stepCompleted)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitFreeStuff, 1)
	}
	p.SendMessage("Welcome to Old School RuneScape.")
	s.showBoxes(p, []box{{item: 22567, npc: -1,
		text: "Welcome to Lumbridge! If you need some help, simply talk to the Lumbridge Guide. Look for the question mark icon on your minimap to find him."}}, nil)
}

func (s *state) onLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p == nil || p.IsBot || !appliesTo(p) {
		return
	}
	switch {
	case event.IsNewAccount:
		p.SetAttribute(progressAttribute, stepPastExperience)
		game.MovePlayerTo(p, game.Location{X: tutorialSpawnX, Y: tutorialSpawnY, Z: 0})
		s.emit("tutorial:started", &stepEvent{Player: p, Value: stepPastExperience})
	case !s.isActive(p):
		if snd := senderOf(p); snd != nil {
			snd.SendVarp(varpProgress, stepCompleted)
		}
	case p.GetAttribute(skipPendingAttr) == true:
		s.later(1, func() {
			if s.isActive(p) {
				s.complete(p)
			}
		})
	}
}

var experienceAnswers = map[int]string{1: "new", 2: "returning", 3: "experienced"}

func (s *state) onExperience(event *plugins.InterfaceActionClickEvent) bool {
	answer, ok := experienceAnswers[event.Action]
	p := event.Player
	if p == nil || !ok || s.progress(p) != stepPastExperience {
		return true
	}
	p.SetAttribute(experienceAttribute, answer)
	s.setProgress(p, stepGielinorTalk)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	return true
}

func (s *state) onInterfaceClosedLeave(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil {
		return
	}
	p := event.Player
	if (event.InterfaceID != ifaceExperience && event.InterfaceID != ifaceAppearance) || s.progress(p) != stepPastExperience {
		return
	}
	s.later(1, func() {
		if s.progress(p) != stepPastExperience || p.GetInterfaceId() == ifaceAppearance {
			return
		}
		s.render(p, stepPastExperience)
	})
}

func (s *state) ironmanAvailable(p *game.Player) bool {
	q := &ironmanQuery{Player: p}
	s.emit("ironman:mode", q)
	return q.Mode != ""
}

func (s *state) skipTutorial(p *game.Player) {
	if !s.ironmanAvailable(p) {
		s.complete(p)
		return
	}
	s.api.SendMultiChatboxPrompt(p, "Would you like to become an Ironman?",
		"Yes, show me the Ironman modes.", func() { s.finishSkip(p, true) },
		"No, thanks.", func() { s.finishSkip(p, false) })
}

func (s *state) finishSkip(p *game.Player, ironman bool) {
	if !ironman {
		s.complete(p)
		return
	}
	p.SetAttribute(skipPendingAttr, true)
	s.later(1, func() {
		request := &ironmanSetupRequest{Player: p, Upgrades: true,
			OnClosed: func() { s.completeAfterChatbox(p) }}
		s.emit("ironman:open-setup", request)
		if !request.Handled {
			s.complete(p)
		}
	})
}

func (s *state) completeAfterChatbox(p *game.Player) {
	s.later(1, func() {
		if !p.IsRegistered() || !s.isActive(p) {
			return
		}
		if dm := p.GetDialogueManager(); dm != nil && dm.IsActive() {
			s.completeAfterChatbox(p)
			return
		}
		s.complete(p)
	})
}

func (s *state) talkToGielinorGuide(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	s.mu.Lock()
	passed := s.passedSkip[p]
	if passed {
		delete(s.passedSkip, p)
	}
	s.mu.Unlock()
	if passed {
		return false
	}
	if !s.isActive(p) || s.progress(p) != stepGielinorTalk {
		return false
	}
	if allow, ok := s.api.GetPluginConfig("TutorialIsland:allowSkip", true).(bool); ok && !allow {
		return false
	}
	s.api.SendMultiChatboxPrompt(p, "Skip tutorial island?",
		"Yes, skip", func() { s.skipTutorial(p) },
		"No, continue", func() {
			s.mu.Lock()
			s.passedSkip[p] = true
			s.mu.Unlock()
			replay := *event
			replay.Handled = false
			s.api.EmitNpcInteraction(&replay)
		})
	return true
}

func (s *state) stepBy(p *game.Player, delta int) bool {
	if !s.isActive(p) {
		p.SendMessage("You're not doing Tutorial Island.")
		return true
	}
	var playable []stepData
	for i := range steps {
		if steps[i].value >= stepPastExperience && steps[i].value <= stepHomeTeleport {
			playable = append(playable, steps[i])
		}
	}
	at := 0
	for i := range playable {
		if playable[i].value >= s.progress(p) {
			at = i
			break
		}
	}
	next := at + delta
	if next < 0 {
		next = 0
	}
	if next > len(playable)-1 {
		next = len(playable) - 1
	}
	s.setProgress(p, playable[next].value)
	p.SendMessage(fmt.Sprintf("Tutorial step: %s (%d)", playable[next].name, playable[next].value))
	return true
}

func (s *state) registerLeave(api *plugins.Api) {
	api.PersistAttribute(progressAttribute)
	api.PersistAttribute(bankCoinsAttribute)
	api.PersistAttribute(legacyStageAttr)
	api.PersistAttribute(experienceAttribute)
	api.PersistAttribute(skipPendingAttr)
	api.OnInterfaceActionButton([]int{(ifaceExperience << 16) | ifaceExperienceOpt}, s.onExperience)
	api.OnCustomEvent("interface:closed", s.onInterfaceClosedLeave)
	api.RegisterCommand("tutnext", func(event *game.CommandEvent) bool {
		return s.stepBy(event.Player, 1)
	}, game.RightsAdministrator, "Advance to the next tutorial step")
	api.RegisterCommand("tutlast", func(event *game.CommandEvent) bool {
		return s.stepBy(event.Player, -1)
	}, game.RightsAdministrator, "Return to the previous tutorial step")
	api.OnNpcInteraction("Gielinor Guide", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.talkToGielinorGuide,
	})
	api.OnPlayerLogin(s.onLogin)
	api.OnCanTeleport(func(event *plugins.CanTeleportEvent) {
		p := event.Player
		if p == nil || !s.isActive(p) {
			return
		}
		if s.progress(p) == stepHomeTeleport {
			return
		}
		allow := false
		event.Allow = &allow
		p.SendMessage("You can't leave Tutorial Island yet.")
	})
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		p := event.Player
		if p == nil || s.progress(p) != stepHomeTeleport || atTutorial(p) {
			return
		}
		s.complete(p)
	})
}
