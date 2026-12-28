package castlewars

// Castle wars bracelet (Bracelet.CastleWars.js plus the
// charge spend in Game.CastleWars.js chargeBracelet): a worn
// bracelet, or a stored charge Lanthus holds, spends a
// charge as the game starts; for that game the wearer hits
// 20% harder against whoever carries their team's standard
// and bandages heal them 50% more (supplies.go). Bracelets
// are deposited with Lanthus by using them on him.

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const braceletActiveMessage = "Your Castle wars bracelet is active for this game: you deal 20% more damage to whoever carries your team's standard."

func (s *state) registerBracelet(api *plugins.Api) {
	api.PersistAttribute(braceletStoredChargesKey, 0)
	api.PersistAttribute(braceletAutoChargeKey, true)
	api.OnItemOnNpc(s.depositBracelets, nil)
	// The effect set clears with the match: castlewars:reset
	// fires at both start (before charges spend) and end.
	api.OnCustomEvent("castlewars:reset", func(any) { s.clearBraceletEffects() })
	registerBraceletHitModifiers()
}

// hasBraceletEffect reports whether p's bracelet is active
// this game.
func (s *state) hasBraceletEffect(p *game.Player) bool {
	if p == nil {
		return false
	}
	sup := s.sup()
	sup.mu.Lock()
	defer sup.mu.Unlock()
	return sup.braceletEffect[p]
}

func (s *state) setBraceletEffect(p *game.Player) {
	sup := s.sup()
	sup.mu.Lock()
	sup.braceletEffect[p] = true
	sup.mu.Unlock()
}

func (s *state) clearBraceletEffects() {
	sup := s.sup()
	sup.mu.Lock()
	sup.braceletEffect = map[*game.Player]bool{}
	sup.mu.Unlock()
}

// spendStoredBraceletCharge spends one stored charge,
// returning the charges left and whether one was spent
// (Bracelet spendStoredCharge). Automatic charges can be
// turned off in the charges prompt.
func (s *state) spendStoredBraceletCharge(p *game.Player) (int, bool) {
	charges, _ := attrInt(p.GetAttribute(braceletStoredChargesKey))
	if charges <= 0 || p.GetAttribute(braceletAutoChargeKey) == false {
		return 0, false
	}
	p.SetAttribute(braceletStoredChargesKey, charges-1)
	return charges - 1, true
}

func braceletChargesLeft(count int) string {
	noun := "charges"
	if count == 1 {
		noun = "charge"
	}
	return fmt.Sprintf("%d %s left.", count, noun)
}

// chargeBracelet spends a charge as the game starts (Game
// chargeBracelet): a stored charge first, else the worn
// bracelet degrades one step (3 -> 2 -> 1 -> gone).
func (s *state) chargeBracelet(p *game.Player) {
	if remaining, spent := s.spendStoredBraceletCharge(p); spent {
		s.setBraceletEffect(p)
		p.SendMessage(braceletActiveMessage)
		p.SendMessage("Lanthus used one of your stored bracelet charges. " +
			braceletChargesLeft(remaining))
		return
	}
	worn := p.Equipment().ItemAt(game.HandsSlot).ID()
	next, ok := braceletNext[worn]
	if !ok {
		return
	}
	amount := 1
	if next == -1 {
		amount = 0
	}
	p.Equipment().Set(game.HandsSlot, game.NewItem(next, amount))
	p.Equipment().RefreshItems()
	s.setBraceletEffect(p)
	p.SendMessage(braceletActiveMessage)
	if next == -1 {
		p.SendMessage("Your Castle wars bracelet crumbles to dust.")
	} else {
		p.SendMessage("Your Castle wars bracelet has " +
			braceletChargesLeft(braceletChargesOf(next)))
	}
}

// boostAgainstFlagCarrier is the bracelet's damage bonus
// (Bracelet boostAgainstFlagCarrier), registered as a
// melee/ranged/magic max-hit modifier. The attacker must
// still be playing: upstream cleared the effect on leaving
// the game area, where Go clears it at match reset.
func (s *state) boostAgainstFlagCarrier(attacker *game.Mobile, maxHit int) int {
	if attacker == nil {
		return maxHit
	}
	player := attacker.AsPlayer()
	if player == nil || !s.hasBraceletEffect(player) || !s.isPlaying(player) {
		return maxHit
	}
	target := player.GetCombat().Target()
	if target == nil {
		return maxHit
	}
	carrier := target.AsPlayer()
	if carrier == nil {
		// An unbound Mobile (combat never initialised on the
		// carrier) does not resolve through AsPlayer; the
		// participant table does.
		s.mu.Lock()
		for p := range s.inGame {
			if &p.Mobile == target {
				carrier = p
				break
			}
		}
		s.mu.Unlock()
	}
	if carrier == nil || !s.isPlaying(carrier) ||
		s.cwCarriedFlagTeam(carrier) != s.teamOf(player) {
		return maxHit
	}
	return maxHit * 12 / 10 // floor(maxHit * 1.2)
}

// Hit modifiers are process-global in the game package, so
// they bind the shared state once.
var braceletHitModifiersOnce sync.Once

func registerBraceletHitModifiers() {
	braceletHitModifiersOnce.Do(func() {
		modifier := func(attacker *game.Mobile, maxHit int) int {
			return shared.boostAgainstFlagCarrier(attacker, maxHit)
		}
		game.RegisterMeleeHitModifier(modifier)
		game.RegisterRangedHitModifier(modifier)
		game.RegisterMagicHitModifier(modifier)
	})
}

// showBraceletCharges is the stored-charges prompt with its
// automatic-charges toggle (Bracelet showCharges).
func (s *state) showBraceletCharges(p *game.Player) {
	if s.api == nil || p == nil {
		return
	}
	charges, _ := attrInt(p.GetAttribute(braceletStoredChargesKey))
	enabled := p.GetAttribute(braceletAutoChargeKey) != false
	state := "off"
	if enabled {
		state = "on"
	}
	s.api.SendMultiChatboxPrompt(p,
		fmt.Sprintf("Castle wars bracelet: %d stored charges", charges),
		"Automatic charges: "+state, plugins.PromptCallback(func(*game.Player, int, string) {
			p.SetAttribute(braceletAutoChargeKey, !enabled)
			s.showBraceletCharges(p)
		}),
		"Done", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// depositBracelets handles using a bracelet on Lanthus:
// every bracelet of that kind in the inventory converts to
// stored charges (Bracelet depositBracelets). Noted
// bracelets count at their unnoted charges.
func (s *state) depositBracelets(e *plugins.PluginItemOnNpcEvent) {
	if e == nil || e.Player == nil || e.DefinitionName != "Lanthus" {
		return
	}
	itemID := e.ItemID
	if defs := s.sup().defs; defs != nil {
		if item := defs.GetItem(itemID); item != nil && item.NoteTemplate >= 0 && item.Note >= 0 {
			itemID = item.Note
		}
	}
	charges := braceletChargesOf(itemID)
	if charges == 0 {
		return
	}
	e.Handled = true
	p := e.Player
	count := p.Inventory().GetAmount(e.ItemID)
	if s.api == nil {
		return
	}
	noun := "bracelets"
	if count == 1 {
		noun = "bracelet"
	}
	s.api.SendMultiChatboxPrompt(p,
		fmt.Sprintf("Deposit %d %s (%d charges)?", count, noun, count*charges),
		"Deposit", plugins.PromptCallback(func(*game.Player, int, string) {
			if count <= 0 || p.Inventory().GetAmount(e.ItemID) < count {
				return
			}
			p.Inventory().DeleteNumber(e.ItemID, count)
			stored, _ := attrInt(p.GetAttribute(braceletStoredChargesKey))
			p.SetAttribute(braceletStoredChargesKey, stored+count*charges)
			s.showBraceletCharges(p)
		}),
		"Cancel", plugins.PromptCallback(func(*game.Player, int, string) {}))
}
