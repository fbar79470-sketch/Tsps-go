package skillcapes

import (
	"testing"

	"osrs-go-server/internal/content/consumables"
)

// Phase 206: Consumables' prayer-cape perk query aliases
// the shared game payload, so answerPerk answers it (a
// local struct type read false forever). Herblore's query
// aliases the same type.
func TestConsumablesPerkRequestAnswered206(t *testing.T) {
	p := newCapeTestPlayer()
	giveItem(p, capeBySkill["PRAYER"].Cape, 1)
	request := &consumables.SkillcapePerkRequest{
		Player: p, Skill: "PRAYER", Inventory: true,
	}
	answerPerk(request)
	if !request.Result {
		t.Error("consumables prayer-cape query not answered")
	}
}
