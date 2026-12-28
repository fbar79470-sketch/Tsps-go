package slayer

// Bracelets (SlaughterBracelet.Slayer.js,
// ExpeditiousBracelet.Slayer.js): the two Slayer bracelets.
//
// Shared player charges, not item metadata (Wiki: Bracelet of
// slaughter; docs/slayer.md). Both start at 30 charges; the
// last charge crumbles the bracelet (or, with a 10% chance,
// regenerates it to full charge when the Elite Combat
// Achievement rewards are claimed — combat-achievements:tier
// has no Go producer, so it always crumbles; see gap 37).
//
// Slaughter (25% on an eligible task kill) prevents the count
// from decreasing; Expeditious (25%) credits a second kill.
// Neither works on TzTok-Jad / TzKal-Zuk (slaughter only;
// the Wiki lists no excluded monsters for expeditious).
// Content may change the chance and whether a charge is used
// (slayer:bracelet, a league relic).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// braceletMaxCharges is the shared charge pool (30).
	braceletMaxCharges = 30
	// braceletActivationChance is the 25% proc chance.
	braceletActivationChance = 0.25
	// braceletRegenerationChance is the 10% recharge chance
	// with Elite Combat Achievement rewards claimed.
	braceletRegenerationChance = 0.1

	slaughterChargesAttribute   = "slayer:slaughter-charges"
	expeditiousChargesAttribute = "slayer:expeditious-charges"

	slaughterActivationMessage   = "Your bracelet of slaughter prevents your slayer count from decreasing."
	expeditiousActivationMessage = "Your expeditious bracelet helps you progress your slayer task faster."

	// spamChatType is the filterable chatbox channel (105),
	// the Firemaking sendSpam precedent.
	spamChatType = 105
)

// CombatAchievementsTierEvent is the payload for
// combat-achievements:tier { player, tier, claimed }: whether
// the player claimed a Combat Achievement tier's rewards.
// No Go producer exists yet; unanswered stays unclaimed.
type CombatAchievementsTierEvent struct {
	Player              *game.Player
	Tier                string
	Claimed             bool
	CurrentThresholdMet bool
}

// combatAchievementClaimed reports whether the player claimed
// a tier's Combat Achievement rewards and still holds its
// points (Tasks.Slayer.js: combatAchievementClaimed).
func (s *shared) combatAchievementClaimed(p *game.Player, tier string) bool {
	req := &CombatAchievementsTierEvent{Player: p, Tier: tier}
	s.ask("combat-achievements:tier", req)
	return req.Claimed && req.CurrentThresholdMet
}

// braceletCharges returns the player's shared charges for a
// bracelet (default 30; an out-of-range saved value reads
// 30). A loaded value is float64 (the save JSON decoded to
// `any`); an in-memory value is int. Both are accepted, so
// the charges survive a relogin instead of resetting to full.
func (s *shared) braceletCharges(p *game.Player, attribute string) int {
	if saved, ok := attrInt(p, attribute); ok && saved > 0 && saved <= braceletMaxCharges {
		return saved
	}
	return braceletMaxCharges
}

// braceletID returns the resolved obj id for a bracelet
// gameval name, or 0.
func (s *shared) braceletID(name string) int {
	if s.tables == nil {
		return 0
	}
	return s.tables.ObjIDs[name]
}

// isSlaughterBracelet reports whether an item is the bracelet
// of slaughter (21184/21185 share the name, but the cache
// makes them the note and bank placeholder: neither is worn
// or used).
func (s *shared) isSlaughterBracelet(item game.Item) bool {
	id := s.braceletID("bracelet_of_slaughter")
	return id != 0 && item.IsValid() && item.ID() == id
}

// isExpeditiousBracelet reports whether an item is the
// expeditious bracelet (21178/21179 likewise).
func (s *shared) isExpeditiousBracelet(item game.Item) bool {
	id := s.braceletID("expeditious_bracelet")
	return id != 0 && item.IsValid() && item.ID() == id
}

// wornBracelet reports whether the player wears a bracelet in
// the hands slot.
func (s *shared) wornBracelet(p *game.Player, isBracelet func(game.Item) bool) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	return isBracelet(p.Equipment().ItemAt(game.HandsSlot))
}

// braceletProc asks slayer:bracelet for the proc chance and
// whether it uses a charge, then rolls it. It returns
// (procced, consumeCharge).
func (s *shared) braceletProc(p *game.Player, npc *game.NPC, bracelet string) (bool, bool) {
	proc := &SlayerBraceletEvent{Player: p, NPC: npc, Bracelet: bracelet, Chance: braceletActivationChance, ConsumeCharge: true}
	s.ask("slayer:bracelet", proc)
	chance := proc.Chance
	if chance < 0 || chance > 1 {
		chance = braceletActivationChance
	}
	if s.float() >= chance {
		return false, proc.ConsumeCharge
	}
	return true, proc.ConsumeCharge
}

// spendBraceletCharge spends one shared charge and returns
// the suffix for the activation message. On the last charge
// it either regenerates (Elite Combat Achievement rewards
// claimed, 10% — no Go producer, so never) or crumbles the
// worn bracelet.
func (s *shared) spendBraceletCharge(p *game.Player, attribute string, isBracelet func(game.Item) bool) string {
	remaining := s.braceletCharges(p, attribute) - 1
	setAttr(p, attribute, remaining)
	if remaining <= 0 {
		// The attribute resets to full for the next bracelet
		// (TS: remaining || MAX_CHARGES).
		setAttr(p, attribute, braceletMaxCharges)
	}
	if remaining > 0 {
		return fmt.Sprintf("It has %d charge%s left.", remaining, pluralSuffix(remaining))
	}
	if s.combatAchievementClaimed(p, "Elite") && s.float() < braceletRegenerationChance {
		return "It then regenerates itself to full charge!"
	}
	if p.Equipment() != nil {
		p.Equipment().Set(game.HandsSlot, game.NewItem(-1, 1))
		p.Equipment().SendWornInventory()
	}
	return "It then crumbles to dust."
}

func pluralSuffix(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// sendSpam sends a filterable chatbox line (the Firemaking
// sendSpam precedent).
func (s *shared) sendSpam(p *game.Player, text string) {
	if p == nil {
		return
	}
	p.SendTypedMessage(spamChatType, text, "")
}

// slaughterPreventsDecrement is called for an eligible task
// kill, after its Slayer XP, at the point the count would
// fall (SlaughterBracelet.Slayer.js: preventsDecrement).
func (s *shared) slaughterPreventsDecrement(p *game.Player, npc *game.NPC) bool {
	if !s.wornBracelet(p, s.isSlaughterBracelet) {
		return false
	}
	if name := s.npcName(npc); name == "TzTok-Jad" || name == "TzKal-Zuk" {
		return false
	}
	procced, consume := s.braceletProc(p, npc, "slaughter")
	if !procced {
		return false
	}
	if !consume {
		s.sendSpam(p, slaughterActivationMessage)
		return true
	}
	suffix := s.spendBraceletCharge(p, slaughterChargesAttribute, s.isSlaughterBracelet)
	s.sendSpam(p, slaughterActivationMessage+" "+suffix)
	return true
}

// expeditiousExtraKills is called for an eligible task kill,
// after its Slayer XP, where the count would fall by one: it
// returns the extra kills the bracelet credits (0 or 1)
// (ExpeditiousBracelet.Slayer.js: extraKills).
func (s *shared) expeditiousExtraKills(p *game.Player, npc *game.NPC) int {
	if !s.wornBracelet(p, s.isExpeditiousBracelet) {
		return 0
	}
	procced, consume := s.braceletProc(p, npc, "expeditious")
	if !procced {
		return 0
	}
	if !consume {
		s.sendSpam(p, expeditiousActivationMessage)
		return 1
	}
	suffix := s.spendBraceletCharge(p, expeditiousChargesAttribute, s.isExpeditiousBracelet)
	s.sendSpam(p, expeditiousActivationMessage+" "+suffix)
	return 1
}

// braceletCheck answers the Check option: the remaining
// shared charges.
func (s *shared) braceletCheck(p *game.Player, item game.Item, attribute, displayName string, isBracelet func(game.Item) bool) bool {
	if !isBracelet(item) {
		return false
	}
	remaining := s.braceletCharges(p, attribute)
	s.message(p, fmt.Sprintf("Your %s has %d charge%s left.", displayName, remaining, pluralSuffix(remaining)))
	return true
}

// braceletBreak answers the Break option (not from the
// inventory interface): the bracelet is destroyed and the
// next bracelet starts with 30 charges.
func (s *shared) braceletBreak(p *game.Player, item game.Item, slot, interfaceID int, attribute, displayName string, isBracelet func(game.Item) bool) bool {
	if !isBracelet(item) || interfaceID == game.EquipmentInventoryInterfaceID {
		return false
	}
	if p.Inventory() == nil || !isBracelet(p.Inventory().Get(slot)) {
		return false
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	setAttr(p, attribute, braceletMaxCharges)
	s.message(p, fmt.Sprintf("You break the %s. Your next bracelet will start with %d charges.", displayName, braceletMaxCharges))
	return true
}

// registerBracelets wires both bracelets.
func (s *shared) registerBracelets() {
	// The shared bracelet charges are owned save state
	// (SlaughterBracelet/ExpeditiousBracelet.Slayer.js:83-84):
	// default MAX_CHARGES, as TS registers. Without
	// registration the charges reset to full on relogin.
	s.api.PersistAttribute(slaughterChargesAttribute, braceletMaxCharges)
	s.api.PersistAttribute(expeditiousChargesAttribute, braceletMaxCharges)
	s.api.OnItemActionNamed("Bracelet of slaughter", map[string]plugins.ItemActionHandler{
		"Check": func(event *plugins.PluginItemActionEvent) bool {
			return s.braceletCheck(event.Player, game.NewItem(event.ItemID, 1), slaughterChargesAttribute, "bracelet of slaughter", s.isSlaughterBracelet)
		},
		"Break": func(event *plugins.PluginItemActionEvent) bool {
			return s.braceletBreak(event.Player, game.NewItem(event.ItemID, 1), event.Slot, event.InterfaceID, slaughterChargesAttribute, "bracelet of slaughter", s.isSlaughterBracelet)
		},
	}, nil)
	s.api.OnItemActionNamed("Expeditious bracelet", map[string]plugins.ItemActionHandler{
		"Check": func(event *plugins.PluginItemActionEvent) bool {
			return s.braceletCheck(event.Player, game.NewItem(event.ItemID, 1), expeditiousChargesAttribute, "expeditious bracelet", s.isExpeditiousBracelet)
		},
		"Break": func(event *plugins.PluginItemActionEvent) bool {
			return s.braceletBreak(event.Player, game.NewItem(event.ItemID, 1), event.Slot, event.InterfaceID, expeditiousChargesAttribute, "expeditious bracelet", s.isExpeditiousBracelet)
		},
	}, nil)
}
