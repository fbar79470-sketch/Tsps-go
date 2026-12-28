package dwarfcannon

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Nulodion (Nulodion.DwarfCannon.js): sells a cannon
// for 750,000 coins and replaces a lost one, both from
// his dialogue (the words are the transcript's; the
// conditions and the exchange are here). No shop binding
// upstream.

const cannonPrice = 750000

var (
	condLessThanSpace = regexp.MustCompile(
		`(?i)less than (four|six) (free )?inventory space`)
	condCoinsAndSpace = regexp.MustCompile(
		`(?i)at least 750,?000 coins.*enough (inventory )?space`)
	condNoCoins  = regexp.MustCompile(`(?i)does not have at least 750,?000 coins`)
	condStanding = regexp.MustCompile(`(?i)cannon.*still set up`)
	condLost     = regexp.MustCompile(`(?i)lost.*cannon.*(world|despawn)`)
	condHas      = regexp.MustCompile(`(?i)still has (their|the) cannon`)
)

// lostCannon is the lost-cannon attribute, validated.
func lostCannon(p *game.Player) (k *kind, stage, steel, granite int, ok bool) {
	lost := attrMap(p.GetAttribute(lostAttr))
	if lost == nil {
		return nil, 0, 0, 0, false
	}
	kindName, _ := lost["kind"].(string)
	k, ok = kinds[kindName]
	stage = attrInt(lost["stage"])
	if !ok || stage < 1 || stage > 4 {
		return nil, 0, 0, 0, false
	}
	return k, stage, attrInt(lost["steel"]), attrInt(lost["granite"]), true
}

func boolPtr(v bool) *bool { return &v }

func (s *shared) nulodionCondition(
	event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != nulodionNPC {
		return nil
	}
	p, text := event.Player, event.Text
	_, lostStage, _, _, hasLost := lostCannon(p)
	switch {
	case condLessThanSpace.MatchString(text):
		if strings.Contains(strings.ToLower(text), "six") {
			return boolPtr(p.Inventory().GetFreeSlots() < 6)
		}
		// "four" is the reclaim wording; the parts owed
		// are the threshold.
		return boolPtr(hasLost && p.Inventory().GetFreeSlots() < lostStage)
	case condCoinsAndSpace.MatchString(text):
		return boolPtr(p.Inventory().GetAmount(coinsItem) >= cannonPrice &&
			p.Inventory().GetFreeSlots() >= 6)
	case condNoCoins.MatchString(text):
		return boolPtr(p.Inventory().GetAmount(coinsItem) < cannonPrice)
	case condStanding.MatchString(text):
		return boolPtr(s.cannonOf(p) != nil)
	case condLost.MatchString(text):
		return boolPtr(hasLost)
	case condHas.MatchString(text):
		return boolPtr(!hasLost)
	}
	return nil
}

func (s *shared) nulodionAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != nulodionNPC || event.Kind != "message" {
		return
	}
	switch event.Text {
	case "You give the cannon engineer 750,000 coins. He gives you the four parts that make the cannon, plus an ammo mould and an instruction manual.":
		s.sell(event.Player)
	case "The dwarf gives you a new cannon.":
		s.reclaim(event.Player)
	}
}

func (s *shared) sell(p *game.Player) {
	inv := p.Inventory()
	if inv.GetAmount(coinsItem) < cannonPrice || inv.GetFreeSlots() < 6 {
		return
	}
	inv.Delete(coinsItem, cannonPrice)
	for _, part := range kinds["plain"].parts {
		inv.Adds(part, 1)
	}
	inv.Adds(ammoMouldItem, 1)
	inv.Adds(manualItem, 1)
}

func (s *shared) reclaim(p *game.Player) {
	k, stage, steel, granite, ok := lostCannon(p)
	if !ok || s.cannonOf(p) != nil ||
		p.Inventory().GetFreeSlots() < stage {
		return
	}
	for i := 0; i < stage; i++ {
		p.Inventory().Adds(k.parts[i], 1)
	}
	p.SetAttribute(lostAttr, nil)
	if steel+granite > 0 {
		// The balls come back in the next cannon set up.
		p.SetAttribute(recoveredAttr, map[string]any{
			"steel": steel, "granite": granite,
		})
	}
}
