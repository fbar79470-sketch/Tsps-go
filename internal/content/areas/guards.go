package areas

import (
	"regexp"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 121 guarded areas: KalphiteCave, WyvernCave,
// SulphurMine, Trollheim.

// --- KalphiteCave (86).

const (
	kalphiteBuggieID   = 491 // ENTOMOLOGIST
	kalphiteMessage    = "Buggie wants you to stick to your Slayer assignments."
	kalphiteUnderstood = "attempting-to-attack-a-kalphite-in-the-kalphite-cave-while-not-on-task-while-wearing-a-ghostspeak-amulet"
	kalphiteGhostly    = "attempting-to-attack-a-kalphite-in-the-kalphite-cave-while-not-on-task-without-wearing-a-ghostspeak-amulet"
)

func (s *state) kalphiteRefuse(p *game.Player) {
	p.SendMessage(kalphiteMessage)
	variant := kalphiteGhostly
	if wearsGhostspeak(p) {
		variant = kalphiteUnderstood
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, &game.StartNamedRequest{
		Player: p, NPCID: kalphiteBuggieID, HasNPCID: true,
		DefinitionName: "Entomologist", DefinitionID: kalphiteBuggieID,
		Variant: variant, HasVariant: true, Exact: true,
	})
}

var KalphiteCavePlugin = plugins.Plugin{
	Name:        "KalphiteCave",
	Description: "Makes the Kalphite Cave multi-combat and lets only players on a kalphite Slayer task attack its kalphites, with Buggie warning the rest off.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		area := game.NewArea("Kalphite Cave", []game.Boundary{
			game.NewBoundary(3267, 3340, 9474, 9542, 0),
		})
		area.IsMultiHook = func() bool { return true }
		area.CanAttackHook = func(attacker, target game.AreaActor, _ any) *bool {
			p, npc := attacker.AsPlayer(), target.AsNPC()
			if p == nil || npc == nil {
				return nil
			}
			if shared.onSlayerTask(p, npc) {
				return nil
			}
			if ownPendingAttack(p, npc) {
				shared.kalphiteRefuse(p)
			}
			return boolPtr(false)
		}
		api.RegisterArea(area)
	},
}

// --- WyvernCave (73).

const (
	wyvernWeveID  = 7777 // WEVE
	wyvernMessage = "Weve wants you to stick to your Slayer assignments."
	wyvernLine    = "Hey! Leave them alone! My dad Steve will beat you up unless a Slayer Master has given you special permission."
)

var wyvernNames = map[string]bool{
	"Spitting Wyvern": true, "Taloned Wyvern": true,
	"Long-tailed Wyvern": true, "Ancient Wyvern": true,
}

func (s *state) wyvernRefuse(p *game.Player) {
	p.SendMessage(wyvernMessage)
	if dm := p.GetDialogueManager(); dm != nil {
		d := game.NewNpcDialogue(0, wyvernWeveID, wyvernLine)
		d.WithSpeakerName("Weve")
		if seq := s.seqID("chatang3"); seq >= 0 {
			d.WithExpression(game.DialogueExpression(seq))
		}
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(d))
	}
}

var WyvernCavePlugin = plugins.Plugin{
	Name:        "WyvernCave",
	Description: "Stops anyone without a Fossil Island wyvern Slayer task from attacking the wyverns in the northern Wyvern Cave, with Weve warning them off.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		area := game.NewArea("NorthWyvernCave", []game.Boundary{
			game.NewBoundary(3580, 3656, 10246, 10312, 0),
		})
		area.CanAttackHook = func(attacker, target game.AreaActor, _ any) *bool {
			p, npc := attacker.AsPlayer(), target.AsNPC()
			if p == nil || npc == nil || !wyvernNames[shared.npcName(npc)] {
				return nil
			}
			if shared.onSlayerTask(p, npc) {
				return nil
			}
			if ownPendingAttack(p, npc) {
				shared.wyvernRefuse(p)
			}
			return boolPtr(false)
		}
		api.RegisterArea(area)
	},
}

// --- SulphurMine (81).

const sulphurCloudID = 7070

var sulphurFilterPattern = regexp.MustCompile(`(?i)gas mask|facemask|slayer helmet`)

func sulphurInSafeBox(at game.Location) bool {
	return at.Z == 0 && at.X >= 1449 && at.X <= 1460 && at.Y >= 3845 && at.Y <= 3864
}

func (s *state) sulphurFiltered(p *game.Player) bool {
	if p == nil || p.Equipment() == nil || s.defs == nil {
		return false
	}
	head := p.Equipment().ItemAt(game.HeadSlot)
	if head.ID() <= 0 {
		return false
	}
	item := s.defs.GetItem(head.ID())
	if item == nil {
		return false
	}
	return sulphurFilterPattern.MatchString(item.Name)
}

func sulphurDamage(filtered bool, rand func() float64) int {
	if filtered {
		return 1
	}
	return 1 + int(rand()*3)
}

func (s *state) sulphurProcess(area *game.Area, actor game.AreaActor) {
	p := actor.AsPlayer()
	if p == nil || !p.IsRegistered() ||
		p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	at := p.Location()
	if sulphurInSafeBox(at) {
		return
	}
	clouds := 0
	for _, npc := range area.GetNPCs() {
		if npc.ContentID() != sulphurCloudID {
			continue
		}
		cloudAt := npc.Location()
		if abs(at.X-cloudAt.X) <= 1 && abs(at.Y-cloudAt.Y) <= 1 {
			clouds++
		}
	}
	if clouds == 0 {
		return
	}
	filtered := s.sulphurFiltered(p)
	combat := p.GetCombat()
	if combat == nil {
		return
	}
	for i := 0; i < clouds; i++ {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(sulphurDamage(filtered, s.rand), game.HitMaskRed),
		})
	}
}

var SulphurMinePlugin = plugins.Plugin{
	Name:        "SulphurMine",
	Description: "Lovakengj sulphur mine's poison gas clouds, which hurt nearby players, less so with a breathing filter.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		area := game.NewArea("Sulphur mine", []game.Boundary{
			game.NewBoundary(1420, 1460, 3845, 3885, 0),
		})
		area.ProcessHook = func(actor game.AreaActor) { shared.sulphurProcess(area, actor) }
		api.RegisterArea(area)
	},
}

// --- Trollheim (51).

func (s *state) trollheimProcess(actor game.AreaActor) {
	npc := actor.AsNPC()
	if npc == nil || s.npcName(npc) != "Thrower troll" {
		return
	}
	combat := npc.GetCombat()
	queue := npc.MovementQueue()
	if combat == nil || queue == nil {
		return
	}
	throwing := combat.Target() != nil
	if queue.IsMovementBlocked() == throwing {
		return
	}
	queue.SetBlockMovement(throwing)
	if throwing {
		queue.Reset(true)
	}
}

var TrollheimPlugin = plugins.Plugin{
	Name:        "Trollheim",
	Description: "Holds Trollheim's thrower trolls in place while they throw rocks at players passing below their ledge.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		area := game.NewArea("Trollheim", []game.Boundary{
			game.NewBoundary(2880, 2911, 3688, 3719, 0),
		})
		area.ProcessHook = shared.trollheimProcess
		api.RegisterArea(area)
	},
}
