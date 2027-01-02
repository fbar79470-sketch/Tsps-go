package smallbatch

import "osrs-go-server/internal/game"

// Phase 214 gap fixes: dead actions whose owner core had
// landed without wiring the seam.
//
//   - Miscellania approval: miscApproval198 asked
//     miscellania:get-approval with {approval: nil} but
//     Throne of Miscellania answers value (0-127), and
//     bumpMiscApproval198 emitted approval-changed with
//     {approval: percent} while the Fremennik diary reads
//     value/max.
//   - Shades of Mort'ton pyres burned remains without
//     emitting shades-of-mortton:pyre-logs/-cremated, so
//     the quest stages, the Morytania diary task and the
//     Treasure Trails challenge never fired, and the pyre
//     logs were never consumed.
//   - Reward shops took points and gave nothing:
//     Barbarian Assault granite body, Mage Training Arena
//     master wand / infinity top (and MTA charged Bones
//     to Peaches points before its Magic check).

// miscApprovalMax214 is Throne of Miscellania's approval
// scale (tmApprovalMax; the diary's 127).
const miscApprovalMax214 = 127

// miscApprovalFrom214 reads a miscellania:get-approval
// answer as a percent: value on the 0-127 scale beside
// the older approval key. ok is false when neither key
// was answered.
func miscApprovalFrom214(req map[string]any) (int, bool) {
	if req == nil {
		return 0, false
	}
	if req["value"] != nil {
		return attrNumber(req["value"]) * 100 /
			miscApprovalMax214, true
	}
	if req["approval"] != nil {
		return attrNumber(req["approval"]) * 100 /
			miscApprovalMax214, true
	}
	return 0, false
}

// miscApprovalChanged214 is the approval-changed payload:
// approval percent for existing readers, value/max on the
// 0-127 scale for the Fremennik diary.
func miscApprovalChanged214(p *game.Player,
	percent int) map[string]any {
	return map[string]any{
		"player":   p,
		"approval": percent,
		"value":    percent * miscApprovalMax214 / 100,
		"max":      miscApprovalMax214,
	}
}

// pyreLogs214 maps pyre log item ids (the Sleeping Giants
// recipe products) to the wood name the Morytania diary
// reads.
var pyreLogs214 = []struct {
	id   int
	wood string
}{
	{3438, "logs"}, {3440, "oak"}, {10808, "arctic pine"},
	{3442, "willow"}, {6211, "teak"}, {3444, "maple"},
	{6213, "mahogany"}, {3446, "yew"}, {31383, "pyre"},
	{3448, "magic"}, {31386, "pyre"}, {19672, "redwood"},
	{31389, "pyre"},
}

// pyreWood214 names the wood of a pyre log item id, ""
// for anything else.
func pyreWood214(itemID int) string {
	for _, log := range pyreLogs214 {
		if log.id == itemID {
			return log.wood
		}
	}
	return ""
}

// takePyreLogs214 consumes one held pyre log and returns
// its wood; "" when none is held (a sacred-oil-only burn
// keeps the old behaviour).
func takePyreLogs214(p *game.Player) string {
	for _, log := range pyreLogs214 {
		if held194(p, log.id) > 0 && take194(p, log.id, 1) {
			return log.wood
		}
	}
	return ""
}

// Reward-shop item ids (item-gameplay.json, unnoted).
const (
	graniteBody214 = 10564
	masterWand214  = 6914
	infinityTop214 = 6916
)

// mtaRewardItem214 is the item a Mage Training Arena
// reward gives, 0 for the Bones to Peaches unlock.
func mtaRewardItem214(name string) int {
	switch name {
	case "Master wand":
		return masterWand214
	case "Infinity top":
		return infinityTop214
	}
	return 0
}
