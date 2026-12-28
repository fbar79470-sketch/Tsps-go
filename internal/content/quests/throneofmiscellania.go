package quests

import (
	"math"
	"regexp"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/fishing"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Throne of Miscellania (members), ported from
// ThroneOfMiscellania.Quest.js (1,493 lines).
//
// The words come from the "Throne of Miscellania"
// transcript page; this supplies the variant selector for
// King Vargas, Queen Sigrid, Prince Brand, Princess Astrid,
// Advisor Ghrim, the throne-room guard and Derrik, the
// start hook (with the requirements gate), the courtship
// gift hand-ins, the peace treaty chain (anthem ->
// correction -> treaty -> giant pen), the public support
// phase and the final ceremony.
//
// Stages (varp 359): 10 started (court the chosen heir),
// 20 heir trust gained, 30 Sigrid asks for recognition, 40
// Vargas wants the anthem changed, 50 Sigrid wants a new
// anthem, 60 good anthem in hand, 70 Sigrid's signed
// treaty, 80 Vargas needs a giant pen, 90 gain 75% public
// support, 100 complete. Side varbits: 72 approval (native
// 0..127), 73 affection, 14606 accepted to rule, 14607
// partner (1 Brand, 0 Astrid), 85-97 courtship progress.
//
// Requirements: The Fremennik Trials and Heroes' Quest
// complete, gated on the start hook. Rewards: 1 Quest
// point, 1,000 Woodcutting/Mining/Fishing/Farming XP,
// access to Managing Miscellania and 10,000 coins in the
// coffers (scroll lines).
//
// Gaps (upstream's own, kept): the dance/clap and blow-kiss
// steps are real emote gates; Ghrim's spawned form is the
// transform parent 3670 while his variants key on
// 5447/5448; the Managing Miscellania system does not exist
// here, so the post-quest open action emits
// "miscellania:open" for whoever owns it and the coins stay
// a scroll line; support starts at native 32 when the pen
// is signed and each mining/woodcutting/fishing success or
// raw lobster to Frodi adds one point (96 = 75%); raking is
// not hooked; legacy percent approval migrates to native
// on first read; "[number]%" and "[Fremennik name]" are
// filled from state and "{{...}}" stripped; declining at
// the start drops the acceptance lines but the heir menu
// still shows; gifts are consumed as their dialogue starts
// and full-inventory grants are not dropped. Go seam named:
// the throne-room door has no obstacle runner in this
// package, so crossing is the doors.CrossingFor destination
// stepped to directly (sound 46 still plays); the guard's
// audience check and dialogue are unchanged.

const (
	tmPage        = "Throne of Miscellania"
	tmGuardPage   = "Guard (Miscellania Castle)"
	tmDerrikPage  = "Derrik"
	tmSigridNPC   = 765
	tmVargasNPC   = 3668
	tmGuardNPC    = 3669
	tmDerrikNPC   = 3671
	tmGhrimNPC    = 5447
	tmGhrimPost   = 5448
	tmFrodiNPC    = 3655
	tmVarp        = 359
	tmStarted     = 10
	tmTrust       = 20
	tmRecognise   = 30
	tmAnthem      = 40
	tmAnthemWant  = 50
	tmGoodAnthem  = 60
	tmTreaty      = 70
	tmPen         = 80
	tmSupport     = 90
	tmComplete    = 100
	tmPartnerAstr = 0
	tmPartnerBran = 1

	tmBitsAttr      = "throne-of-miscellania:bits"
	tmPartnerAttr   = "throne-of-miscellania:partner"
	tmTrustAttr     = "throne-of-miscellania:trust"
	tmMarriedAttr   = "throne-of-miscellania:married"
	tmAffectionAttr = "throne-of-miscellania:affection"
	tmApprovalAttr  = "throne-of-miscellania:approval"
	tmApprovalNat   = "throne-of-miscellania:approval-native"

	tmBitS1D1       = 1 << 0
	tmBitS1D2       = 1 << 1
	tmBitS1D3       = 1 << 2
	tmBitS1Give     = 1 << 3
	tmBitFormal     = 1 << 4
	tmBitS2D1       = 1 << 5
	tmBitS2D2       = 1 << 6
	tmBitS2D3       = 1 << 7
	tmBitS2Give     = 1 << 8
	tmBitGiftTalk   = 1 << 9
	tmBitS3D1       = 1 << 10
	tmBitS3D2       = 1 << 11
	tmBitS3D3       = 1 << 12
	tmBitKiss       = 1 << 13
	tmBitMetPartner = 1 << 14
	tmBitGuardGreet = 1 << 15
	tmBitS1Emote    = 1 << 16
	tmS1All         = tmBitS1D1 | tmBitS1D2 | tmBitS1D3
	tmS2All         = tmBitS2D1 | tmBitS2D2 | tmBitS2D3
	tmS3All         = tmBitS3D1 | tmBitS3D2 | tmBitS3D3

	tmIronBarItem    = 2351
	tmLogsItem       = 1511
	tmAwfulAnthem    = 3894
	tmGoodAnthemItem = 3895
	tmTreatyItem     = 3896
	tmGiantNibItem   = 3897
	tmGiantPenItem   = 3898
	tmRawLobsterItem = 377

	tmApprovalMax       = 127
	tmApprovalThreshold = 96
	tmApprovalStart     = 32
	tmDoorSound         = 46
	tmGuardRange        = 10
)

var (
	tmBrandNPCs  = map[int]bool{3666: true, 3918: true}
	tmAstridNPCs = map[int]bool{3667: true, 3919: true}
	tmOwnNPCs    = map[int]bool{
		765: true, 3668: true, 3669: true, 3671: true, 5447: true, 5448: true,
		3666: true, 3918: true, 3667: true, 3919: true,
	}
	tmFlowers = []int{2460, 2462, 2464, 2466, 2468, 2470, 2472, 2474, 2476}
	tmRings   = []int{1635, 1637, 1639, 1641, 1643}
	tmCakes   = map[int]bool{1891: true, 1893: true, 1895: true, 1897: true, 1899: true, 1901: true}
	tmBows    = map[int]bool{
		839: true, 841: true, 843: true, 845: true, 847: true,
		849: true, 851: true, 853: true, 855: true, 857: true,
	}
	tmFlowerSet = map[int]bool{
		2460: true, 2462: true, 2464: true, 2466: true, 2468: true,
		2470: true, 2472: true, 2474: true, 2476: true,
	}
	tmRingSet = map[int]bool{1635: true, 1637: true, 1639: true, 1641: true, 1643: true}

	tmRandomConditionBits = map[string]int{
		"EAutTF": tmBitS1D1, "5-d-cw": tmBitS1D2, "d7pkcR": tmBitS1D3,
		"kwNFA8": tmBitS2D1, "SaxflL": tmBitS2D2, "f6M7_A": tmBitS2D3,
		"-Lj_o1": tmBitS3D1, "Lzd-Km": tmBitS3D2, "s4GzI6": tmBitS3D3,
		"JplkCV": tmBitS1D1, "7LLLdI": tmBitS1D2, "3nrn2W": tmBitS1D3,
		"3jKsFz": tmBitS2D1, "1y40qo": tmBitS2D2, "An2HbH": tmBitS2D3,
		"lekJ97": tmBitS3D1, "VvFKJk": tmBitS3D2, "7eWLDe": tmBitS3D3,
	}
	tmBrandAnswers = map[string]int{
		"Be still, my heart.":                        tmBitS1D1,
		"They don't understand your poetry as I do.": tmBitS1D2,
		"You will be the greatest bard!":             tmBitS1D3,
		"How poetic.":                                tmBitS2D1,
		"How inspiring!":                             tmBitS2D2,
		"A much nobler pursuit, to be sure.":         tmBitS2D3,
		"That was lovely. I'm touched!":              tmBitS3D1,
		"I wouldn't presume to have the skill...":    tmBitS3D2,
		"I'm glad to hear it.":                       tmBitS3D3,
	}
	tmAstridAnswers = map[string]int{
		"Archery is a noble art!":                       tmBitS1D1,
		"Hahahaha!":                                     tmBitS1D2,
		"He's been very helpful.":                       tmBitS1D3,
		"That sounds like a good idea.":                 tmBitS2D1,
		"What happened next?":                           tmBitS2D2,
		"I'm quite fond of it myself.":                  tmBitS2D3,
		"It's a lovely little country.":                 tmBitS3D1,
		"And what a great bard he makes!":               tmBitS3D2,
		"I suppose you don't have much opportunity to.": tmBitS3D3,
	}
	tmRandomCourtVariants = map[string]bool{
		"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-beginning-the-approval-process":         true,
		"gaining-the-approval-of-prince-brand-talking-to-prince-brand-again-after-formal-introduction":              true,
		"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-asking-about-running-the-kingdom":       true,
		"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-beginning-the-approval-process":   true,
		"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-again-after-formal-introduction":        true,
		"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-asking-about-running-the-kingdom": true,
	}
	tmRefusalPrefixes = []string{
		"If I may be so bold",
		"Hahaha! You are bold",
		"You will first have to demonstrate your worth",
		"We have been at war with neighbouring Etceteria",
		"Now may be an opportune time to make amends",
		"Then do not stray far",
		"Wait! There is one more matter",
		"By Miscellanious tradition",
		"This includes that of the future king or queen",
		"Until then, gaining the trust of one of them",
		"So tell me! Which of my children",
		"I would like to choose",
		"And you say this is a mere formality",
		"I am sure you can form a good working relationship",
	}
	tmAnnotationPattern = regexp.MustCompile(`\{\{[^}]*\}\}`)
)

type throneOfMiscellania struct {
	rt            *runtime
	api           *plugins.Api
	quest         *Quest
	refusingStart map[*game.Player]bool
	proposalStage map[*game.Player]int
}

// ---- state ----

func (t *throneOfMiscellania) bits(p *game.Player) int { return p81Attr(p, tmBitsAttr) }

func (t *throneOfMiscellania) hasBit(p *game.Player, bit int) bool {
	return t.bits(p)&bit != 0
}

func (t *throneOfMiscellania) setBits(p *game.Player, value int) {
	p.SetAttribute(tmBitsAttr, value)
}

func (t *throneOfMiscellania) partner(p *game.Player) int {
	if p81Attr(p, tmPartnerAttr) == tmPartnerBran {
		return tmPartnerBran
	}
	return tmPartnerAstr
}

func (t *throneOfMiscellania) setPartner(p *game.Player, value int) {
	p.SetAttribute(tmPartnerAttr, value)
	t.sendSideVarbits(p)
}

func (t *throneOfMiscellania) trusted(p *game.Player) bool {
	return p81Attr(p, tmTrustAttr) == 1
}

func (t *throneOfMiscellania) setTrusted(p *game.Player, value bool) {
	if value {
		p.SetAttribute(tmTrustAttr, 1)
	} else {
		p.SetAttribute(tmTrustAttr, 0)
	}
	t.sendSideVarbits(p)
}

func (t *throneOfMiscellania) married(p *game.Player) bool {
	return p81Attr(p, tmMarriedAttr) == 1
}

func (t *throneOfMiscellania) setMarried(p *game.Player, value bool) {
	if value {
		p.SetAttribute(tmMarriedAttr, 1)
	} else {
		p.SetAttribute(tmMarriedAttr, 0)
	}
}

func (t *throneOfMiscellania) affection(p *game.Player) int {
	if value := p81Attr(p, tmAffectionAttr); value > 0 {
		return value
	}
	return 0
}

func (t *throneOfMiscellania) addAffection(p *game.Player, amount int) {
	value := t.affection(p) + amount
	if value > 127 {
		value = 127
	}
	p.SetAttribute(tmAffectionAttr, value)
	t.sendSideVarbits(p)
}

func tmClampApproval(value int) int {
	if value < 0 {
		return 0
	}
	if value > tmApprovalMax {
		return tmApprovalMax
	}
	return value
}

func (t *throneOfMiscellania) approval(p *game.Player) int {
	// Unset (or the persisted -1 default) means no native
	// value yet: fall through to the legacy percentage.
	if raw := p.GetAttribute(tmApprovalNat); raw != nil {
		if native := attrInt(raw); native >= 0 {
			return tmClampApproval(native)
		}
	}
	legacy := p81Attr(p, tmApprovalAttr)
	if legacy <= 0 {
		return 0
	}
	migrated := tmClampApproval(int(math.Ceil(float64(legacy*tmApprovalMax) / 100)))
	p.SetAttribute(tmApprovalNat, migrated)
	return migrated
}

func (t *throneOfMiscellania) approvalPercent(p *game.Player) int {
	return t.approval(p) * 100 / tmApprovalMax
}

func (t *throneOfMiscellania) setApproval(p *game.Player, value int) {
	p.SetAttribute(tmApprovalNat, tmClampApproval(value))
	t.sendSideVarbits(p)
	t.rt.refreshQuestList(p, false)
}

func (t *throneOfMiscellania) notifyApprovalWork(p *game.Player) {
	t.api.EmitCustomEvent("miscellania:approval-changed", map[string]any{
		"player": p, "value": t.approval(p), "max": tmApprovalMax,
	})
}

func (t *throneOfMiscellania) handleGetApproval(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, ok := request["player"].(*game.Player); ok && p != nil {
		request["value"] = t.approval(p)
	}
}

func (t *throneOfMiscellania) handleSetApproval(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	value, ok := request["value"].(int)
	if p == nil || !ok {
		return
	}
	t.setApproval(p, value)
	t.notifyApprovalWork(p)
}

func (t *throneOfMiscellania) sendSideVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	value := t.bits(p)
	flag := func(bit int) int {
		if value&bit != 0 {
			return 1
		}
		return 0
	}
	sender.SendVarbit(72, t.approval(p))
	sender.SendVarbit(73, t.affection(p))
	if t.trusted(p) {
		sender.SendVarbit(14606, 1)
	} else {
		sender.SendVarbit(14606, 0)
	}
	sender.SendVarbit(14607, t.partner(p))
	sender.SendVarbit(85, flag(tmBitS1D1))
	sender.SendVarbit(86, flag(tmBitS1D2))
	sender.SendVarbit(87, flag(tmBitS1D3))
	sender.SendVarbit(88, flag(tmBitS2D1))
	sender.SendVarbit(89, flag(tmBitS2D2))
	sender.SendVarbit(90, flag(tmBitS2D3))
	sender.SendVarbit(91, flag(tmBitS3D1))
	sender.SendVarbit(92, flag(tmBitS3D2))
	sender.SendVarbit(93, flag(tmBitS3D3))
	sender.SendVarbit(94, flag(tmBitS1Give))
	sender.SendVarbit(95, flag(tmBitS2Give))
	sender.SendVarbit(96, flag(tmBitS1Emote))
	sender.SendVarbit(97, flag(tmBitKiss))
}

func (t *throneOfMiscellania) advanceStage(p *game.Player, stage int) {
	if t.quest.GetStage(p) >= stage {
		return
	}
	t.quest.SetStage(p, stage)
	if stage == tmSupport && t.approval(p) == 0 {
		t.setApproval(p, tmApprovalStart)
	}
	t.sendSideVarbits(p)
}

func (t *throneOfMiscellania) courted(p *game.Player, brand bool) bool {
	want := tmPartnerAstr
	if brand {
		want = tmPartnerBran
	}
	return t.quest.GetStage(p) == tmStarted && t.partner(p) == want
}

func tmOnMiscellania(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 2491 && loc.X <= 2627 && loc.Y >= 3835 && loc.Y <= 3904
}

func tmConsumeOneOf(p *game.Player, itemIDs []int) bool {
	for _, itemID := range itemIDs {
		if p81Has(p, itemID, 1) {
			p81Delete(p, itemID, 1)
			return true
		}
	}
	return false
}

func (t *throneOfMiscellania) playVariant(p *game.Player, npcID int, variant string) {
	t.rt.startTranscript(p, npcID, tmPage, variant, nil)
}

func (t *throneOfMiscellania) replayNextTick(p *game.Player, action func()) {
	if t.rt.taskManager() == nil {
		action()
		return
	}
	t.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			action()
		}
	})
}

// ---- courtship and selectors ----

func (t *throneOfMiscellania) courtTalkVariant(p *game.Player, brand bool) string {
	value := t.bits(p)
	pick := func(brandVariant, astridVariant string) string {
		if brand {
			return brandVariant
		}
		return astridVariant
	}
	switch {
	case value&tmBitMetPartner == 0:
		t.setBits(p, value|tmBitMetPartner)
		if t.affection(p) == 0 {
			t.addAffection(p, 10)
		}
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid")
	case value&tmS1All != tmS1All:
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-beginning-the-approval-process",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-beginning-the-approval-process")
	case value&tmBitS1Give == 0 || value&tmBitS1Emote == 0:
		// Astrid has no first-set greeting; her generic branch
		// is reused until the formal introduction.
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-finishing-the-first-set-of-dialogues",
			"pre-quest-talking-to-princess-astrid-before-the-quest")
	case value&tmBitFormal == 0:
		t.setBits(p, value|tmBitFormal)
		t.addAffection(p, 5)
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-gaining-sufficient-approval",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-gaining-sufficient-approval")
	case value&tmS2All != tmS2All:
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-again-after-formal-introduction",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-again-after-formal-introduction")
	case value&tmBitS2Give == 0:
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-finishing-the-second-set-of-dialogues",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-finishing-the-second-set-of-dialogues")
	case value&tmBitGiftTalk == 0:
		t.setBits(p, value|tmBitGiftTalk)
		t.addAffection(p, 6)
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-giving-him-cake",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-giving-her-the-bow")
	case value&tmS3All != tmS3All:
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-asking-about-running-the-kingdom",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-asking-about-running-the-kingdom")
	case value&tmBitKiss == 0:
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-finishing-the-third-set-of-dialogues",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-finishing-the-third-set-of-dialogues")
	case t.trusted(p):
		if t.married(p) {
			return pick(
				"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-agreeing-to-marry",
				"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-agreeing-to-marry")
		}
		return pick(
			"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-he-takes-the-ring",
			"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-she-takes-the-ring")
	}
	return pick(
		"gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-finishing-the-third-set-of-dialogues",
		"gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-finishing-the-third-set-of-dialogues")
}

func (t *throneOfMiscellania) selectVargas(p *game.Player) (string, string) {
	stage := t.quest.GetStage(p)
	switch {
	case stage >= tmComplete:
		return tmPage, "post-quest-talking-to-king-vargas-after-the-quest"
	case stage >= tmSupport:
		if t.approval(p) >= tmApprovalThreshold {
			return tmPage, "gaining-public-support-talking-to-king-vargas-after-gaining-enough-support"
		}
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-king-vargas-after-he-signs-the-treaty"
	case stage >= tmPen:
		if p81Has(p, tmGiantPenItem, 1) {
			p81Delete(p, tmGiantPenItem, 1)
			t.advanceStage(p, tmSupport)
			return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-king-vargas-after-getting-the-giant-pen"
		}
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-king-vargas-after-he-asks-for-a-pen"
	case stage >= tmTreaty:
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-king-vargas-after-getting-the-treaty"
	case stage >= tmAnthem:
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-king-vargas-again-after-he-asks-sigrid-to-change-the-anthem"
	case stage >= tmRecognise:
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-king-vargas-after-queen-sigrid-asks-for-him-to-recognize-etceteria"
	case stage >= tmTrust:
		return tmPage, "after-gaining-trust-or-agreeing-to-marry-talking-to-king-vargas-after-gaining-trust-of-the-heir"
	case stage >= tmStarted:
		if t.hasBit(p, tmBitMetPartner) {
			return tmPage, "getting-started-talking-to-king-vargas-after-starting-to-gain-approval"
		}
		return tmPage, "getting-started-talking-to-king-vargas-again-after-starting-the-quest"
	}
	delete(t.refusingStart, p)
	return tmPage, "getting-started-talking-to-king-vargas"
}

func (t *throneOfMiscellania) selectSigrid(p *game.Player) (string, string) {
	stage := t.quest.GetStage(p)
	switch {
	case stage >= tmComplete:
		return tmPage, "post-quest-talking-to-queen-sigrid-after-the-quest"
	case stage >= tmTreaty:
		if stage == tmTreaty && !p81Has(p, tmTreatyItem, 1) {
			p81Give(p, tmTreatyItem, 1)
			p.SendMessage("Queen Sigrid signs another copy of the treaty and hands it to you.")
		}
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid-after-getting-the-treaty"
	case stage >= tmGoodAnthem:
		if p81Has(p, tmGoodAnthemItem, 1) {
			return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid-with-the-good-anthem"
		}
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid-again-after-she-asks-for-a-new-anthem"
	case stage >= tmAnthemWant:
		if p81Has(p, tmAwfulAnthem, 1) {
			return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid-after-getting-the-awful-anthem"
		}
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid-again-after-she-asks-for-a-new-anthem"
	case stage >= tmAnthem:
		t.advanceStage(p, tmAnthemWant)
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid-after-king-vargas-asks-to-change-the-anthem"
	case stage >= tmRecognise:
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid-again-after-being-asked-to-talk-to-king-vargas"
	case stage >= tmTrust:
		t.advanceStage(p, tmRecognise)
		return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-queen-sigrid"
	}
	return tmPage, "pre-quest-talking-to-queen-sigrid-before-the-quest"
}

func (t *throneOfMiscellania) selectBrand(p *game.Player) (string, string) {
	stage := t.quest.GetStage(p)
	switch {
	case stage >= tmComplete:
		if t.partner(p) == tmPartnerBran {
			if t.married(p) {
				return tmPage, "post-quest-talking-to-prince-brand-when-married-to-him"
			}
			return tmPage, "post-quest-talking-to-prince-brand-when-he-is-the-heir-and-not-married"
		}
		return tmPage, "post-quest-talking-to-prince-brand-when-princess-astrid-is-the-heir"
	case stage >= tmTrust:
		if stage == tmAnthemWant && !p81Has(p, tmAwfulAnthem, 1) && !p81Has(p, tmGoodAnthemItem, 1) {
			return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-prince-brand-to-ask-for-a-new-anthem"
		}
		if stage == tmGoodAnthem && !p81Has(p, tmGoodAnthemItem, 1) {
			return tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-prince-brand-after-losing-the-anthem"
		}
		if t.partner(p) == tmPartnerBran {
			if t.married(p) {
				return tmPage, "gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-agreeing-to-marry"
			}
			return tmPage, "gaining-the-approval-of-prince-brand-talking-to-prince-brand-after-he-takes-the-ring"
		}
		return tmPage, "post-quest-talking-to-prince-brand-when-princess-astrid-is-the-heir"
	case stage >= tmStarted:
		if t.partner(p) != tmPartnerBran {
			return tmPage, "gaining-the-approval-of-princess-astrid-talking-to-prince-brand-while-gaining-the-approval-of-princess-astrid"
		}
		return tmPage, t.courtTalkVariant(p, true)
	}
	return tmPage, "pre-quest-talking-to-prince-brand-before-the-quest"
}

func (t *throneOfMiscellania) selectAstrid(p *game.Player) (string, string) {
	stage := t.quest.GetStage(p)
	switch {
	case stage >= tmComplete:
		if t.partner(p) == tmPartnerAstr {
			if t.married(p) {
				return tmPage, "post-quest-talking-to-princess-astrid-when-married-to-her"
			}
			return tmPage, "post-quest-talking-to-princess-astrid-when-she-is-the-heir-and-not-married"
		}
		return tmPage, "post-quest-talking-to-princess-astrid-when-prince-brand-is-the-heir"
	case stage >= tmTrust:
		if t.partner(p) == tmPartnerAstr {
			if t.married(p) {
				return tmPage, "gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-agreeing-to-marry"
			}
			return tmPage, "gaining-the-approval-of-princess-astrid-talking-to-princess-astrid-after-she-takes-the-ring"
		}
		return tmPage, "post-quest-talking-to-princess-astrid-when-prince-brand-is-the-heir"
	case stage >= tmStarted:
		if t.partner(p) != tmPartnerAstr {
			return tmPage, "gaining-the-approval-of-prince-brand-talking-to-princess-astrid-while-gaining-the-approval-of-prince-brand"
		}
		return tmPage, t.courtTalkVariant(p, false)
	}
	return tmPage, "pre-quest-talking-to-princess-astrid-before-the-quest"
}

func (t *throneOfMiscellania) selectGuard(p *game.Player) (string, string) {
	if t.quest.GetStage(p) >= tmComplete {
		return tmGuardPage, "after-throne-of-miscellania"
	}
	hero := k132aQuestComplete(t.rt, p, "heroes_quest")
	if hero && t.hasBit(p, tmBitGuardGreet) {
		return tmPage, "pre-quest-talking-to-guard-at-the-throne-room-after-entering-once"
	}
	if hero {
		t.setBits(p, t.bits(p)|tmBitGuardGreet)
	}
	return tmPage, "pre-quest-talking-to-guard-at-door-to-throne-room"
}

func (t *throneOfMiscellania) grantedAudience(p *game.Player) bool {
	return t.quest.GetStage(p) >= tmStarted ||
		(t.hasBit(p, tmBitGuardGreet) && k132aQuestComplete(t.rt, p, "heroes_quest"))
}

func (t *throneOfMiscellania) nearestGuard(door game.Location) *game.NPC {
	if t.rt.npcsFunc == nil {
		return nil
	}
	var nearest *game.NPC
	nearestDistance := tmGuardRange + 1
	for _, npc := range t.rt.npcsFunc() {
		if npc == nil || npc.ID != tmGuardNPC {
			continue
		}
		tile := npc.Location()
		if tile.Z != door.Z {
			continue
		}
		dx, dy := tile.X-door.X, tile.Y-door.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		distance := dx
		if dy > distance {
			distance = dy
		}
		if distance < nearestDistance {
			nearest, nearestDistance = npc, distance
		}
	}
	return nearest
}

func (t *throneOfMiscellania) openThroneRoomDoor(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if p == nil || event.Object == nil {
		return true
	}
	approach, destination, ok := doors.CrossingFor(
		event.Object.Type(), event.Object.Face(), event.Object.Location(), p.Location())
	if !ok {
		return false
	}
	door := event.Object.Location()
	entering := destination.X == door.X && destination.Y == door.Y
	if entering && !t.grantedAudience(p) {
		guard := t.nearestGuard(door)
		page, variant := t.selectGuard(p)
		t.rt.startTranscript(p, tmGuardNPC, page, variant, guard)
		return true
	}
	from := p.Location()
	if from != approach {
		dx, dy := from.X-approach.X, from.Y-approach.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx > 1 || dy > 1 {
			return true
		}
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(tmDoorSound, 1, 0)
	}
	p81Move(p, destination)
	return true
}

func (t *throneOfMiscellania) ghrimVariant(p *game.Player) string {
	stage := t.quest.GetStage(p)
	switch {
	case stage >= tmComplete:
		return "post-quest-talking-to-advisor-ghrim-after-the-quest"
	case stage >= tmSupport:
		return "gaining-public-support-talking-to-advisor-ghrim-about-becoming-regent"
	case stage >= tmPen:
		return "negotiating-the-peace-deal-with-queen-sigrid-talking-to-advisor-ghrim-after-king-vargas-asks-for-a-pen"
	case stage >= tmTreaty:
		return "negotiating-the-peace-deal-with-queen-sigrid-talking-to-advisor-ghrim-after-getting-the-treaty"
	case stage >= tmGoodAnthem:
		if p81Has(p, tmGoodAnthemItem, 1) {
			return "negotiating-the-peace-deal-with-queen-sigrid-talking-to-advisor-ghrim-with-the-good-anthem"
		}
		return "negotiating-the-peace-deal-with-queen-sigrid-talking-to-advisor-ghrim-after-losing-the-good-anthem"
	case stage >= tmAnthemWant:
		if p81Has(p, tmAwfulAnthem, 1) {
			return "negotiating-the-peace-deal-with-queen-sigrid-talking-to-advisor-ghrim-with-the-awful-anthem"
		}
		if p81Has(p, tmGoodAnthemItem, 1) {
			return "negotiating-the-peace-deal-with-queen-sigrid-talking-to-advisor-ghrim-with-the-good-anthem"
		}
		return "negotiating-the-peace-deal-with-queen-sigrid-talking-to-advisor-ghrim-after-sigrid-asks-for-a-new-anthem"
	case stage >= tmStarted:
		return "getting-started-talking-to-advisor-ghrim-after-starting-the-quest"
	}
	return "pre-quest-talking-to-advisor-ghrim-before-the-quest"
}

func (t *throneOfMiscellania) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	if p == nil {
		return nil
	}
	page, variant := "", ""
	switch {
	case ctx.NpcID == tmVargasNPC:
		page, variant = t.selectVargas(p)
	case ctx.NpcID == tmSigridNPC:
		page, variant = t.selectSigrid(p)
	case tmBrandNPCs[ctx.NpcID]:
		page, variant = t.selectBrand(p)
	case tmAstridNPCs[ctx.NpcID]:
		page, variant = t.selectAstrid(p)
	case ctx.NpcID == tmGuardNPC:
		page, variant = t.selectGuard(p)
	case ctx.NpcID == tmDerrikNPC:
		stage := t.quest.GetStage(p)
		switch {
		case stage == tmPen:
			page, variant = tmPage, "negotiating-the-peace-deal-with-queen-sigrid-talking-to-derrik-after-king-vargas-asks-for-a-pen"
		case stage >= tmComplete:
			page, variant = tmDerrikPage, "standard-dialogue-after-throne-of-miscellania"
		default:
			return nil
		}
	case ctx.NpcID == tmGhrimNPC || ctx.NpcID == tmGhrimPost:
		page, variant = tmPage, t.ghrimVariant(p)
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(page, variant)
}

// ---- emotes ----

func tmNearPartnerRoom(p *game.Player, brand bool) bool {
	loc := p.Location()
	tileY := 3867
	if brand {
		tileY = 3852
	}
	dx, dy := loc.X-2502, loc.Y-tileY
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return loc.Z == 1 && dx <= 3 && dy <= 3
}

func (t *throneOfMiscellania) handleEmote(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := event["player"].(*game.Player)
	slot, _ := event["slot"].(int)
	if p == nil || t.quest.GetStage(p) != tmStarted || !tmOnMiscellania(p) {
		return
	}
	brand := t.partner(p) == tmPartnerBran
	if !tmNearPartnerRoom(p, brand) {
		return
	}
	value := t.bits(p)
	firstEmote := 12 // dance (Astrid)
	if brand {
		firstEmote = 20 // clap (Brand)
	}
	if value&tmBitS1Give != 0 && value&tmBitS1Emote == 0 && slot == firstEmote {
		t.setBits(p, value|tmBitS1Emote)
		t.addAffection(p, 1)
		t.sendSideVarbits(p)
		return
	}
	if value&tmS3All == tmS3All && value&tmBitKiss == 0 && slot == 17 {
		t.setBits(p, value|tmBitKiss)
		t.addAffection(p, 1)
		t.sendSideVarbits(p)
	}
}

// ---- conditions ----

func (t *throneOfMiscellania) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	if p == nil || event.StepID == "" {
		return nil
	}
	switch event.StepID {
	case "QSsVp6":
		return p81Answer(!k132aQuestComplete(t.rt, p, "heroes_quest"))
	case "pVyhMK":
		return p81Answer(!(t.trusted(p) && t.partner(p) == tmPartnerAstr))
	case "R-ioM0", "q6bxJv":
		return p81Answer(t.trusted(p) && t.partner(p) == tmPartnerAstr)
	case "c6OJH6":
		return p81Answer(p81Has(p, tmAwfulAnthem, 1))
	case "j3eepi":
		return p81Answer(!p81Has(p, tmAwfulAnthem, 1))
	case "vPKedS":
		return p81Answer(p81Has(p, tmTreatyItem, 1))
	case "u2mSC3":
		return p81Answer(!p81Has(p, tmTreatyItem, 1))
	case "o3Os0d":
		return p81Answer(!p81Has(p, tmIronBarItem, 1))
	case "Qjl9TH":
		return p81Answer(false)
	case "Wrg10w":
		return p81Answer(t.approval(p) >= tmApprovalThreshold)
	case "Eyvdls":
		return p81Answer(t.approval(p) < tmApprovalThreshold)
	case "FNTmnS":
		return p81Answer(t.trusted(p) && t.partner(p) == tmPartnerBran)
	case "xABgz8", "C0E3P_", "F067Uu":
		return p81Answer(t.partner(p) == tmPartnerAstr)
	case "PnIoBF", "BWb8Gq", "73JMQK":
		return p81Answer(t.partner(p) == tmPartnerBran)
	case "hXFXGl":
		return p81Answer(t.married(p))
	case "QI1Q2y":
		return p81Answer(!t.married(p))
	}
	if bit, ok := tmRandomConditionBits[event.StepID]; ok {
		return p81Answer(!t.hasBit(p, bit))
	}
	return nil
}

// ---- choices, hooks, lines, actions ----

func (t *throneOfMiscellania) resetCourtship(p *game.Player) {
	t.setBits(p, t.bits(p)&tmBitGuardGreet)
	p.SetAttribute(tmAffectionAttr, 0)
	t.sendSideVarbits(p)
}

func (t *throneOfMiscellania) switchHeir(p *game.Player, value int) {
	stage := t.quest.GetStage(p)
	if stage != tmStarted && stage != tmTrust {
		return
	}
	if t.partner(p) == value {
		return
	}
	t.setPartner(p, value)
	t.resetCourtship(p)
	t.setTrusted(p, false)
	t.setMarried(p, false)
	if stage == tmTrust {
		t.quest.SetStage(p, tmStarted)
	}
}

func (t *throneOfMiscellania) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.Option == "" {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	if npcID == tmVargasNPC {
		switch {
		case strings.HasPrefix(option, "I want to earn Prince Brand"),
			option == "I think Prince Brand would make the best heir.":
			t.switchHeir(p, tmPartnerBran)
			return
		case strings.HasPrefix(option, "I want to earn Princess Astrid"),
			option == "I think Princess Astrid would make the best heir.":
			t.switchHeir(p, tmPartnerAstr)
			return
		}
	}
	if proposal := t.proposalStage[p]; proposal != 0 && (tmBrandNPCs[npcID] || tmAstridNPCs[npcID]) {
		if proposal == 1 {
			delete(t.proposalStage, p)
			if option == "Yes" {
				t.proposalStage[p] = 2
			}
			return
		}
		delete(t.proposalStage, p)
		if option == "Yes" && !t.trusted(p) && tmConsumeOneOf(p, tmRings) {
			t.setTrusted(p, true)
			t.setMarried(p, true)
			t.addAffection(p, 6)
			t.advanceStage(p, tmTrust)
		}
		return
	}
	if (tmBrandNPCs[npcID] || tmAstridNPCs[npcID]) &&
		(option == "Prince Brand, will you marry me?" || option == "Princess Astrid, will you marry me?") {
		if t.quest.GetStage(p) == tmStarted {
			if !t.trusted(p) && !tmConsumeOneOf(p, tmRings) {
				return
			}
			if !t.trusted(p) {
				t.setTrusted(p, true)
				t.addAffection(p, 6)
				t.advanceStage(p, tmTrust)
			}
			t.setMarried(p, true)
		}
		return
	}
	if option == "[Random option]" {
		brand := tmBrandNPCs[npcID]
		if !brand && !tmAstridNPCs[npcID] || !t.courted(p, brand) {
			return
		}
		variant := t.courtTalkVariant(p, brand)
		if tmRandomCourtVariants[variant] {
			t.replayNextTick(p, func() { t.playVariant(p, npcID, variant) })
		}
		return
	}
	brand := tmBrandNPCs[npcID]
	if !brand && !tmAstridNPCs[npcID] || !t.courted(p, brand) {
		return
	}
	answers := tmAstridAnswers
	if brand {
		answers = tmBrandAnswers
	}
	bit, ok := answers[option]
	if !ok || t.hasBit(p, bit) {
		return
	}
	t.setBits(p, t.bits(p)|bit)
	t.addAffection(p, 1)
}

func (t *throneOfMiscellania) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != tmVargasNPC || event.Hook != "quest:throne-of-miscellania:start" {
		return
	}
	p := event.Player
	if t.quest.GetStage(p) != 0 {
		return
	}
	if !k132aQuestComplete(t.rt, p, "fremennik_trials") ||
		!k132aQuestComplete(t.rt, p, "heroes_quest") {
		t.refusingStart[p] = true
		p.SendMessage("You must complete The Fremennik Trials and Heroes' Quest before you can help King Vargas.")
		return
	}
	t.quest.SetStage(p, tmStarted)
	t.sendSideVarbits(p)
}

func (t *throneOfMiscellania) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !tmOwnNPCs[event.NPCID] {
		return
	}
	p, text := event.Player, event.Text
	if t.refusingStart[p] {
		for _, prefix := range tmRefusalPrefixes {
			if strings.HasPrefix(text, prefix) {
				event.Skip = true
				if strings.HasPrefix(text, "I am sure you can form a good working relationship") {
					delete(t.refusingStart, p)
				}
				return
			}
		}
	}
	if strings.Contains(text, "[Fremennik name]") {
		name := p.DisplayName
		if name == "" {
			name = p.Username
		}
		event.Text = strings.ReplaceAll(event.Text, "[Fremennik name]", name)
	}
	if strings.Contains(event.Text, "[number]%") {
		event.Text = strings.Replace(event.Text, "[number]%",
			itoa(t.approvalPercent(p))+"%", 1)
	}
	if strings.Contains(event.Text, "{{") {
		event.Text = strings.TrimRight(tmAnnotationPattern.ReplaceAllString(event.Text, ""), " \t")
	}
	line := event.Text
	if event.NPCID == tmDerrikNPC && t.quest.GetStage(p) == tmPen {
		hasBar := p81Has(p, tmIronBarItem, 1)
		hasNib := p81Has(p, tmGiantNibItem, 1) || p81Has(p, tmGiantPenItem, 1)
		if (!hasBar || hasNib) &&
			(strings.HasPrefix(line, "I have one here") ||
				strings.HasPrefix(line, "Good. Just a minute") ||
				strings.Contains(line, "One giant pen nib")) {
			event.Skip = true
			if !hasBar && !hasNib && strings.HasPrefix(line, "I have one here") {
				p.SendMessage("You need an iron bar for Derrik to make a giant nib.")
			}
			return
		}
		if strings.Contains(line, "One giant pen nib") && hasBar && !hasNib {
			p81Delete(p, tmIronBarItem, 1)
			p81Give(p, tmGiantNibItem, 1)
		}
		return
	}
	if tmBrandNPCs[event.NPCID] && strings.Contains(line, "Here's a copy, you can keep it") {
		if !p81Has(p, tmAwfulAnthem, 1) && !p81Has(p, tmGoodAnthemItem, 1) {
			p81Give(p, tmAwfulAnthem, 1)
		}
		return
	}
	if event.NPCID == tmGhrimNPC || event.NPCID == tmGhrimPost {
		if strings.Contains(line, "There you go") && p81Has(p, tmAwfulAnthem, 1) {
			p81Delete(p, tmAwfulAnthem, 1)
			p81Give(p, tmGoodAnthemItem, 1)
			t.advanceStage(p, tmGoodAnthem)
		}
		return
	}
	if event.NPCID == tmSigridNPC && strings.Contains(line, "Here is a treaty declaring") {
		if p81Has(p, tmGoodAnthemItem, 1) {
			p81Delete(p, tmGoodAnthemItem, 1)
		}
		if !p81Has(p, tmTreatyItem, 1) {
			p81Give(p, tmTreatyItem, 1)
		}
		t.advanceStage(p, tmTreaty)
	}
}

func (t *throneOfMiscellania) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Kind == "message" && (event.StepID == "nDuj-o" || event.StepID == "H2ri6u") {
		delete(t.proposalStage, p)
		if t.quest.GetStage(p) == tmStarted && !t.trusted(p) && tmConsumeOneOf(p, tmRings) {
			t.setTrusted(p, true)
			t.addAffection(p, 6)
			t.advanceStage(p, tmTrust)
		}
		return
	}
	switch event.StepID {
	case "7ukkOd":
		event.Handled, event.End = true, true
		if !t.quest.IsComplete(p) && t.quest.GetStage(p) >= tmSupport &&
			t.approval(p) >= tmApprovalThreshold {
			t.quest.Complete(p, CompleteOptions{})
		}
	case "5osMOh":
		event.Handled, event.End = true, true
		t.api.EmitCustomEvent("miscellania:open", map[string]any{"player": p})
	case "q1HFEt":
		event.Handled, event.End = true, true
		p.SendMessage("Speak to Advisor Ghrim if you wish to investigate the kingdom's troubles.")
	case "m2WGDj":
		event.Handled, event.End = true, true
		t.advanceStage(p, tmSupport)
		npcID := event.NPCID
		t.replayNextTick(p, func() {
			t.playVariant(p, npcID,
				"negotiating-the-peace-deal-with-queen-sigrid-talking-to-king-vargas-after-he-signs-the-treaty")
		})
	case "jIyvWM", "hYN_8p", "2jWTa5", "ZJ2xU5", "yjd_hl", "3agED3", "DCQDGk":
		event.Handled, event.End = true, true
		switch event.StepID {
		case "hYN_8p":
			t.advanceStage(p, tmAnthem)
		case "ZJ2xU5":
			if p81Has(p, tmTreatyItem, 1) {
				p81Delete(p, tmTreatyItem, 1)
			}
			t.advanceStage(p, tmPen)
		case "3agED3":
			t.advanceStage(p, tmSupport)
		}
		npcID := event.NPCID
		t.replayNextTick(p, func() {
			t.playVariant(p, npcID,
				"after-gaining-trust-or-agreeing-to-marry-changing-heirs-dialogue")
		})
	}
}

// ---- items ----

func (t *throneOfMiscellania) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil {
		return
	}
	pair := (event.UsedItemID == tmGiantNibItem && event.UsedWithItemID == tmLogsItem) ||
		(event.UsedItemID == tmLogsItem && event.UsedWithItemID == tmGiantNibItem)
	if !pair {
		return
	}
	event.Handled = true
	if !p81Has(p, tmGiantNibItem, 1) || !p81Has(p, tmLogsItem, 1) {
		return
	}
	p81Delete(p, tmGiantNibItem, 1)
	p81Delete(p, tmLogsItem, 1)
	p81Give(p, tmGiantPenItem, 1)
	p.SendMessage("You place the nib on the end of the log to make a crude pen.")
}

func (t *throneOfMiscellania) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if event.NpcID == tmFrodiNPC {
		if event.ItemID != tmRawLobsterItem || t.quest.GetStage(p) != tmSupport {
			return
		}
		event.Handled = true
		if !p81Has(p, tmRawLobsterItem, 1) || t.approval(p) >= tmApprovalMax {
			return
		}
		p81Delete(p, tmRawLobsterItem, 1)
		t.setApproval(p, t.approval(p)+1)
		t.notifyApprovalWork(p)
		p.SendMessage("You give Fisherman Frodi the lobster.")
		return
	}
	targetBrand := tmBrandNPCs[event.NpcID]
	targetAstrid := tmAstridNPCs[event.NpcID]
	if !targetBrand && !targetAstrid {
		return
	}
	if t.quest.GetStage(p) != tmStarted {
		return
	}
	event.Handled = true
	want := tmPartnerAstr
	if targetBrand {
		want = tmPartnerBran
	}
	if t.partner(p) != want {
		if targetBrand {
			t.playVariant(p, event.NpcID,
				"gaining-the-approval-of-princess-astrid-giving-items-to-prince-brand-while-gaining-the-approval-of-princess-astrid")
		} else {
			t.playVariant(p, event.NpcID,
				"gaining-the-approval-of-prince-brand-giving-items-to-princess-astrid-while-gaining-the-approval-of-prince-brand")
		}
		return
	}
	itemID := event.ItemID
	switch {
	case tmFlowerSet[itemID]:
		if t.hasBit(p, tmBitS1Give) {
			if targetBrand {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-giving-a-second-bouquet-of-flowers-to-prince-brand")
			} else {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-giving-a-second-boquet-of-flowers-to-princess-astrid")
			}
			return
		}
		p81Delete(p, itemID, 1)
		t.setBits(p, t.bits(p)|tmBitS1Give)
		t.addAffection(p, 1)
		if targetBrand {
			t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-giving-flowers-to-prince-brand")
		} else {
			t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-giving-flowers-to-princess-astrid")
		}
	case tmRingSet[itemID]:
		if !t.hasBit(p, tmBitKiss) {
			if targetBrand {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-giving-a-ring-to-prince-brand-too-early")
			} else {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-giving-a-ring-to-princess-astrid-too-early")
			}
			return
		}
		if t.trusted(p) {
			if targetBrand {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-giving-a-second-ring-to-prince-brand")
			} else {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-giving-a-second-ring-to-princess-astrid")
			}
			return
		}
		// Keep the ring until the proposal is accepted.
		t.proposalStage[p] = 1
		if targetBrand {
			t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-giving-a-ring-to-prince-brand-after-blowing-a-kiss")
		} else {
			t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-giving-a-ring-to-princess-astrid-after-finishing-the-third-set-of-dialogues")
		}
	case targetAstrid && tmBows[itemID]:
		if t.bits(p)&tmS2All != tmS2All || t.hasBit(p, tmBitS2Give) {
			if t.bits(p)&tmS2All == tmS2All {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-giving-a-second-bow-to-princess-astrid")
			} else {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-using-irrelevant-items-on-princess-astrid")
			}
			return
		}
		p81Delete(p, itemID, 1)
		t.setBits(p, t.bits(p)|tmBitS2Give)
		t.addAffection(p, 1)
		t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-giving-a-bow-to-princess-astrid")
	case targetBrand && tmCakes[itemID]:
		if t.bits(p)&tmS2All != tmS2All || t.hasBit(p, tmBitS2Give) {
			if t.bits(p)&tmS2All == tmS2All {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-giving-a-second-piece-of-cake-to-prince-brand")
			} else {
				t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-using-irrelevant-items-on-prince-brand")
			}
			return
		}
		p81Delete(p, itemID, 1)
		t.setBits(p, t.bits(p)|tmBitS2Give)
		t.addAffection(p, 1)
		t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-giving-cake-chocolate-cake-or-1-3-or-2-3-cake-to-prince-brand")
	default:
		if targetBrand {
			t.playVariant(p, event.NpcID, "gaining-the-approval-of-prince-brand-using-irrelevant-items-on-prince-brand")
		} else {
			t.playVariant(p, event.NpcID, "gaining-the-approval-of-princess-astrid-using-irrelevant-items-on-princess-astrid")
		}
	}
}

// ---- public support ----

func (t *throneOfMiscellania) skillingSuccess(p *game.Player, itemID int) {
	if p == nil || t.quest.GetStage(p) != tmSupport || !tmOnMiscellania(p) {
		return
	}
	before := t.approval(p)
	if before >= tmApprovalMax {
		return
	}
	loc := p.Location()
	nearFrodi := loc.X >= 2576-8 && loc.X <= 2576+8 && loc.Y >= 3852-8 && loc.Y <= 3852+8
	if itemID == tmRawLobsterItem && p81Has(p, tmRawLobsterItem, 1) && nearFrodi {
		p81Delete(p, tmRawLobsterItem, 1)
		p.SendMessage("You catch a lobster and give it to Fisherman Frodi.")
	}
	t.setApproval(p, before+1)
	t.notifyApprovalWork(p)
	if before < tmApprovalThreshold && t.approval(p) >= tmApprovalThreshold {
		p.SendMessage("You have gained enough support to become regent. Speak to King Vargas.")
	}
}

func (t *throneOfMiscellania) handleMiningSuccess(payload any) {
	if event, ok := payload.(*mining.SuccessEvent); ok && event != nil {
		t.skillingSuccess(event.Player, 0)
	}
}

func (t *throneOfMiscellania) handleWoodcuttingSuccess(payload any) {
	if event, ok := payload.(*woodcutting.WoodcuttingSuccessEvent); ok && event != nil {
		t.skillingSuccess(event.Player, event.LogID)
	}
}

func (t *throneOfMiscellania) handleFishingSuccess(payload any) {
	if event, ok := payload.(*fishing.FishingSuccessEvent); ok && event != nil {
		t.skillingSuccess(event.Player, event.ItemID)
	}
}

// ---- journal, reward, lifecycle ----

func (t *throneOfMiscellania) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= tmComplete:
		return []string{
			"<str>I gained the trust of the heir and negotiated peace with</str>",
			"<str>Etceteria, then won the support of the Miscellanians.</str>",
			"<str>King Vargas named me regent of Miscellania.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= tmSupport:
		return []string{
			"The treaty is signed; I must win the support of the people.",
			"Current support: <col=800000>" + itoa(t.approvalPercent(p)) + "%</col> (75% needed).",
			"Mine coal, chop maples, fish or rake the patches on the islands.",
		}
	case stage >= tmPen:
		return []string{
			"King Vargas needs a giant pen to sign the treaty.",
			"Derrik can make a nib; I need an iron bar and logs.",
		}
	case stage >= tmTreaty:
		return []string{
			"Queen Sigrid signed the treaty.",
			"I should show it to <col=800000>King Vargas</col>.",
		}
	case stage >= tmGoodAnthem:
		return []string{
			"Advisor Ghrim improved the anthem.",
			"I should show the good anthem to <col=800000>Queen Sigrid</col>.",
		}
	case stage >= tmAnthemWant:
		return []string{
			"Queen Sigrid wants a new Etceterian anthem.",
			"Prince Brand can write one; Advisor Ghrim can improve it.",
		}
	case stage >= tmAnthem:
		return []string{
			"King Vargas wants the Etceterian anthem changed.",
			"I should tell <col=800000>Queen Sigrid</col>.",
		}
	case stage >= tmRecognise:
		return []string{
			"Queen Sigrid wants Etceteria recognised as a sovereign nation.",
			"I should tell <col=800000>King Vargas</col>.",
		}
	case stage >= tmTrust:
		return []string{
			"I have gained the trust of the heir.",
			"I should negotiate peace with <col=800000>Queen Sigrid</col> in Etceteria.",
		}
	case stage >= tmStarted:
		name := "Princess Astrid"
		if t.partner(p) == tmPartnerBran {
			name = "Prince Brand"
		}
		value := t.bits(p)
		progress := "I should get down on one knee with a ring."
		switch {
		case value&tmS1All != tmS1All:
			progress = "I should talk to them until I have impressed them."
		case value&tmBitS1Give == 0:
			progress = "I should give them some flowers."
		case value&tmS2All != tmS2All:
			progress = "I should keep talking to them."
		case value&tmBitS2Give == 0:
			if t.partner(p) == tmPartnerBran {
				progress = "I should give them a cake."
			} else {
				progress = "I should give them a bow."
			}
		case value&tmS3All != tmS3All:
			progress = "I should keep talking to them."
		}
		return []string{
			"I must gain the trust of <col=800000>" + name + "</col>.",
			progress,
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>King Vargas</col> in Miscellania Castle.",
		"It requires The Fremennik Trials and Heroes' Quest.",
	}
}

func (t *throneOfMiscellania) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillWoodcutting, 1000)
	p.Skills().AddExperiences(game.SkillMining, 1000)
	p.Skills().AddExperiences(game.SkillFishing, 1000)
	p.Skills().AddExperiences(game.SkillFarming, 1000)
}

func (t *throneOfMiscellania) handleLogin(event *plugins.PlayerLoginEvent) {
	t.rt.refreshQuestList(event.Player, false)
	t.sendSideVarbits(event.Player)
}

func (t *throneOfMiscellania) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		t.sendSideVarbits(p)
	}
}

func registerThroneOfMiscellania(rt *runtime, api *plugins.Api) *throneOfMiscellania {
	t := &throneOfMiscellania{
		rt: rt, api: api,
		refusingStart: map[*game.Player]bool{},
		proposalStage: map[*game.Player]int{},
	}
	api.PersistAttribute(tmBitsAttr)
	api.PersistAttribute(tmPartnerAttr)
	api.PersistAttribute(tmTrustAttr)
	api.PersistAttribute(tmMarriedAttr)
	api.PersistAttribute(tmAffectionAttr)
	api.PersistAttribute(tmApprovalAttr)
	api.PersistAttribute(tmApprovalNat, -1)

	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "throne_of_miscellania",
		Name:            tmPage,
		VarpID:          tmVarp,
		HasVarp:         true,
		StartedValue:    intPtr(tmStarted),
		CompletionValue: intPtr(tmComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillWoodcutting, Amount: 1000, Label: "Woodcutting"},
			{SkillID: game.SkillMining, Amount: 1000, Label: "Mining"},
			{SkillID: game.SkillFishing, Amount: 1000, Label: "Fishing"},
			{SkillID: game.SkillFarming, Amount: 1000, Label: "Farming"},
		},
		OtherRewards: []string{
			"Access to Managing Miscellania",
			"10,000 coins in the Miscellania coffers",
		},
		BuildJournal: t.buildJournal,
		OnReward:     t.grantReward,
	})

	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", t.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnCustomEvent("player:emote", t.handleEmote)
	noted := false
	api.OnItemOnNpc(t.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(t.handleItemOnItem, nil)
	api.OnCustomEvent("mining:success", t.handleMiningSuccess)
	api.OnCustomEvent("woodcutting:success", t.handleWoodcuttingSuccess)
	api.OnCustomEvent("fishing:success", t.handleFishingSuccess)
	api.OnCustomEvent("miscellania:get-approval", t.handleGetApproval)
	api.OnCustomEvent("miscellania:set-approval", t.handleSetApproval)
	api.OnPlayerLogin(t.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", t.handleBootstrap)
	api.OnObjectInteractionNamed("Throne Room Door", map[string]plugins.ObjectInteractionHandler{
		"Open": t.openThroneRoomDoor,
	})
	return t
}
