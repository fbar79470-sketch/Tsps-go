package quests

import (
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Mourning's End Part I (members), ported from
// MourningsEndPartI.Quest.js (1,605 lines). The words
// come from the "Mourning's End Part I" transcript page
// (plus the "Arianwyn" page's pre-quest line); this
// supplies the variant selectors for Eluned, Oronwen,
// Tegid and the Seer, claims Arianwyn, Essyllt, the
// torture gnome and Elena, answers the prose
// conditions, and runs the disguise, device, sheep-dye,
// poison and food-store gameplay.
//
// Durable stages map onto varp 517 "mourning_quest"
// phases via nativeProgress (disguise 3, assignment 4,
// sheep 5, poison 6, secret 7, report 8, complete 9):
// 1 started, 2 disguise loose, 3 top cleaned, 4
// trousers repaired, 5 reported, 6 recruit, 7 fixed
// device, 8 sheep dyed, 9 orders, 10 Elena, 11 toxin,
// 12 stores, 13 plan, 14 complete. Mechanics varbits:
// 797 can-see-Eluned, 800-803 sheep colours, 804 gun
// ammo, 9154 mourner visible. Rewards: 2 QP, 40,000
// Thieving XP, 25,000 Hitpoints XP, Mourner HQ basement
// access, elf teleport crystal.
//
// Gaps (upstream's, kept): the mourner outfit drops
// through the drops table; the torture gnome is spawned
// per player (owner-only) once Essyllt's key is held;
// "Aim and Fire" is not scripted — the loaded fixed
// device is used directly on a flock and the loaded
// toad's colour must match; Oronwen takes silk/fur item
// by item; HQ mourners are Attack-only in this cache so
// the inside/outside HQ variants are unreachable;
// entering the HQ needs the full mourner set equipped.
// Arianwyn/Essyllt are claimed through NPC click hooks
// (which run ahead of name hooks) so Mourning's End
// Part II's name claims only win once this quest is
// complete, whatever the registration order.

const (
	me1Page         = "Mourning's End Part I"
	me1ArianwynPage = "Arianwyn"
	me1StartHook    = "quest:mourning-s-end-part-i:start"

	me1Varp             = 517
	me1VarbitSeeEluned  = 797
	me1VarbitGunAmmo    = 804
	me1VarbitMournerVis = 9154

	me1StageStarted  = 1
	me1StageDisguise = 2
	me1StageCleaned  = 3
	me1StageTrousers = 4
	me1StageReported = 5
	me1StageRecruit  = 6
	me1StageFixed    = 7
	me1StageSheep    = 8
	me1StageOrders   = 9
	me1StageElena    = 10
	me1StageToxin    = 11
	me1StageStores   = 12
	me1StagePlan     = 13
	me1StageComplete = 14

	me1ElunedChathead   = 8766
	me1ArianwynChathead = 3432
	me1EssylltChathead  = 3415
	me1ElenaChathead    = 1102
	me1GnomeChathead    = 5309
	me1OronwenNPC       = 1478
	me1TegidNPC         = 4766
	me1SeerNPC          = 5231
	me1ArandarMourner   = 9013
	me1SwampToadNPC     = 1473

	me1TeleportCrystal5 = 13102
	me1TeleportCrystal4 = 6099
	me1TeleportCrystal1 = 6102
	me1CrystalSeedItem  = 6103
	me1GasMaskItem      = 1506
	me1BloodyTopItem    = 6064
	me1MournerTopItem   = 6065
	me1RippedTrousers   = 6066
	me1MournerTrousers  = 6067
	me1MournerGloves    = 6068
	me1MournerBoots     = 6069
	me1MournerCloak     = 6070
	me1MournerLetter    = 6071
	me1TegidsSoapItem   = 6072
	me1BrokenDevice     = 6081
	me1FixedDevice      = 6082
	me1TarnishedKey     = 6083
	me1RedBellows       = 6085
	me1BlueBellows      = 6086
	me1YellowBellows    = 6087
	me1GreenBellows     = 6088
	me1BlueToadItem     = 6089
	me1RedToadItem      = 6090
	me1YellowToadItem   = 6091
	me1GreenToadItem    = 6092
	me1RottenApplesItem = 6093
	me1AppleBarrelItem  = 6094
	me1NaphthaMixItem   = 6095
	me1ToxicNaphthaItem = 6096
	me1SieveItem        = 6097
	me1ToxicPowderItem  = 6098
	me1BucketWaterItem  = 1929
	me1SilkItem         = 950
	me1BearFurItem      = 948
	me1FeatherItem      = 314
	me1MagicLogsItem    = 1513
	me1LeatherItem      = 1741
	me1OgreBellowsItem  = 2871
	me1RottenAppleItem  = 1984
	me1BarrelItem       = 1841
	me1Barrel2Item      = 3216
	me1BarrelNaphtha    = 3221
	me1RedDyeItem       = 1763
	me1YellowDyeItem    = 1765
	me1BlueDyeItem      = 1767
	me1GreenDyeItem     = 1771

	me1LaundryBasketObj = 4039
	me1TrapdoorObj      = 8783
	me1LadderObj        = 8785
	me1DeviceChestObj   = 8797
	me1ApplePressObj    = 8807
	me1ApplePileObj     = 8809

	me1GnomeAttr       = "quest.mournings_end_part_i.gnome"
	me1GnomeParcels    = "quest.mournings_end_part_i.gnome-parcels"
	me1SheepAttr       = "quest.mournings_end_part_i.sheep"
	me1StoresAttr      = "quest.mournings_end_part_i.stores"
	me1BriefedAttr     = "mournings-end-part-i:briefed"
	me1TegidAttr       = "quest.mournings_end_part_i.tegid"
	me1OronwenSilkAttr = "quest.mournings_end_part_i.oronwen-silk"
	me1OronwenFurAttr  = "quest.mournings_end_part_i.oronwen-fur"
	me1LoadedAttr      = "quest.mournings_end_part_i.loaded"
	me1BriefingEndLine = "Alright, I'll see what I can do."
	me1SilkWanted      = 2
)

var (
	me1ElunedNPCs = map[int]bool{
		8766: true, 5304: true, 8767: true,
		8829: true, 8830: true, 9145: true,
	}
	me1ArianwynNPCs = map[int]bool{
		3432: true, 8866: true, 8867: true, 8868: true, 9014: true,
	}
	me1EssylltNPCs = map[int]bool{3415: true, 9016: true}
	me1GnomeNPCs   = map[int]bool{5309: true, 8848: true}
	me1ElenaNPCs   = map[int]bool{
		1102: true, 4257: true, 8791: true, 8792: true,
		8793: true, 8794: true, 8795: true, 8797: true,
		8798: true, 8838: true, 9148: true,
	}
	me1TeleportCrystals = map[int]bool{
		13102: true, 6099: true, 6100: true,
		6101: true, 6102: true, 6103: true,
	}
	me1ToadCrunchies = map[int]bool{2217: true, 2243: true, 9538: true}
	me1TortureDoors  = map[int]bool{8788: true, 8789: true}
	me1GnomeRackObjs = map[int]bool{8794: true, 8795: true}
	me1FoodStores    = map[int]bool{37330: true, 37331: true, 37332: true}
	me1RangeObjs     = map[int]bool{26181: true, 8750: true}

	me1SheepColourByNPC = map[int]string{
		3986: "red", 5305: "red",
		3987: "green", 5306: "green",
		3988: "blue", 5307: "blue",
		3989: "yellow", 5308: "yellow",
	}
	me1SheepBitByColour = map[string]int{
		"red": 1 << 0, "green": 1 << 1,
		"blue": 1 << 2, "yellow": 1 << 3,
	}
	me1SheepVarbitByColour = map[string]int{
		"red": 801, "green": 803, "blue": 800, "yellow": 802,
	}
	me1BellowsByDye = map[int]int{
		me1RedDyeItem: me1RedBellows, me1YellowDyeItem: me1YellowBellows,
		me1BlueDyeItem: me1BlueBellows, me1GreenDyeItem: me1GreenBellows,
	}
	me1ToadByBellows = map[int]int{
		me1RedBellows: me1RedToadItem, me1YellowBellows: me1YellowToadItem,
		me1BlueBellows: me1BlueToadItem, me1GreenBellows: me1GreenToadItem,
	}
	me1ColourByToad = map[int]string{
		me1RedToadItem: "red", me1YellowToadItem: "yellow",
		me1BlueToadItem: "blue", me1GreenToadItem: "green",
	}
	me1ConditionStepIDs = map[string]bool{
		"IUmRNv": true, "v_lhjc": true, "Wamzez": true, "FwAIoK": true,
		"c_p6AK": true, "TCt6hQ": true, "bkuvDV": true, "Q_wXNE": true,
		"jkLHwe": true, "ntFDQi": true, "8Ooc-z": true, "v-W9YJ": true,
		"x5myQ4": true, "EMtyHI": true, "qtJbss": true, "GWQRtW": true,
		"cCmPae": true, "Cwe2SE": true, "gybbui": true, "SNaRxB": true,
		"v1GQbT": true, "uZx-_Z": true, "H02re8": true, "5maQBO": true,
		"wm9swJ": true, "zZCOTk": true,
	}
	me1ActionStepIDs = map[string]bool{
		"QRsYJW": true, "qEuEsp": true, "RI034J": true, "OVpPAl": true,
		"PF2IWD": true, "HUqB2R": true, "HpLBIl": true, "Rdmsd6": true,
		"_c6TLF": true, "OOPznE": true, "t1l8Is": true, "im129e": true,
		"OiyR9-": true, "dSnuKD": true, "GT5Pn9": true,
	}

	me1HQBasement   = game.Location{X: 2044, Y: 4649, Z: 0}
	me1TrapdoorTile = game.Location{X: 2542, Y: 3328, Z: 0}
	me1LletyaSquare = game.Location{X: 2352, Y: 3170, Z: 0}
	me1GnomeSpawn   = game.Location{X: 2036, Y: 4630, Z: 0}
)

type mourningsEndPartI struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	gnome map[*game.Player]*game.NPC
}

func (m *mourningsEndPartI) stage(p *game.Player) int {
	return m.quest.GetStage(p)
}

func (m *mourningsEndPartI) advance(p *game.Player, stage int) {
	if m.stage(p) < stage {
		m.quest.SetStage(p, stage)
	}
}

func (m *mourningsEndPartI) questComplete(p *game.Player, key string) bool {
	return k132aQuestComplete(m.rt, p, key)
}

// nativeProgress maps durable stages onto the real
// varp 517 phases.
func (m *mourningsEndPartI) nativeProgress(stage int, p *game.Player) int {
	if stage == me1StageStarted && p != nil && p81Flag(p, me1BriefedAttr) {
		return 3
	}
	phases := []int{0, 2, 3, 3, 3, 4, 5, 5, 5, 6, 6, 6, 7, 8, 9}
	if stage < 0 {
		stage = 0
	}
	if stage > me1StageComplete {
		stage = me1StageComplete
	}
	return phases[stage]
}

func me1Worn(p *game.Player, slot, itemID int) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(slot).ID() == itemID
}

func me1WearingFullGear(p *game.Player) bool {
	return me1Worn(p, game.HeadSlot, me1GasMaskItem) &&
		me1Worn(p, game.CapeSlot, me1MournerCloak) &&
		me1Worn(p, game.BodySlot, me1MournerTopItem) &&
		me1Worn(p, game.LegSlot, me1MournerTrousers) &&
		me1Worn(p, game.HandsSlot, me1MournerGloves) &&
		me1Worn(p, game.FeetSlot, me1MournerBoots)
}

func me1HasCleanTop(p *game.Player) bool {
	return p81Has(p, me1MournerTopItem, 1) ||
		me1Worn(p, game.BodySlot, me1MournerTopItem)
}

func me1HasFixedTrousers(p *game.Player) bool {
	return p81Has(p, me1MournerTrousers, 1) ||
		me1Worn(p, game.LegSlot, me1MournerTrousers)
}

func me1OronwenWantsSilk(p *game.Player) int {
	return me1SilkWanted - p81Attr(p, me1OronwenSilkAttr)
}

func me1OronwenWantsFur(p *game.Player) bool {
	return p81Attr(p, me1OronwenFurAttr) == 0
}

func me1HasTrouserMaterials(p *game.Player) bool {
	return p81Has(p, me1SilkItem, me1OronwenWantsSilk(p)) &&
		(!me1OronwenWantsFur(p) || p81Has(p, me1BearFurItem, 1))
}

func me1HasGnomeMaterials(p *game.Player) bool {
	return p81Has(p, me1MagicLogsItem, 1) &&
		p81Has(p, me1LeatherItem, 1)
}

func me1LoadedColour(p *game.Player) string {
	colour, _ := p.GetAttribute(me1LoadedAttr).(string)
	if me1SheepBitByColour[colour] != 0 {
		return colour
	}
	return ""
}

func me1SheepBitSet(p *game.Player, colour string) bool {
	return p81Attr(p, me1SheepAttr)&me1SheepBitByColour[colour] != 0
}

func me1AllSheepDyed(p *game.Player) bool {
	for colour := range me1SheepBitByColour {
		if !me1SheepBitSet(p, colour) {
			return false
		}
	}
	return true
}

func me1StoresPoisoned(p *game.Player) []string {
	raw, _ := p.GetAttribute(me1StoresAttr).(string)
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func me1HasToadCrunchies(p *game.Player) bool {
	return ratcHeldAny(p, me1ToadCrunchies)
}

func me1TakeToadCrunchies(p *game.Player) bool {
	for id := range me1ToadCrunchies {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			return true
		}
	}
	return false
}

func (m *mourningsEndPartI) play(p *game.Player, npcID int, variant string) bool {
	return m.rt.startTranscript(p, npcID, me1Page, variant, nil)
}

func me1SelectAfter(stepID string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for i, step := range steps {
			if step.ID == stepID {
				return steps[i+1:]
			}
		}
		return steps
	}
}

// deferPlay opens a follow-up conversation next tick,
// after the current chatbox closes.
func (m *mourningsEndPartI) deferPlay(p *game.Player, npcID int, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) {
	scheduleLater(m.rt, 1, func() {
		m.rt.startTranscriptSelect(p, npcID, me1Page, variant, nil, selectFn)
	})
}

// --- variant selectors ---

func (m *mourningsEndPartI) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, stage := ctx.Player, m.stage(ctx.Player)
	variant := ""
	switch {
	case me1ElunedNPCs[ctx.NpcID]:
		if stage == 0 && m.questComplete(p, "roving_elves") {
			variant = "in-need-of-your-skills"
		}
	case ctx.NpcID == me1OronwenNPC:
		if stage >= me1StageDisguise && stage < me1StageReported &&
			p81Has(p, me1RippedTrousers, 1) && !me1HasFixedTrousers(p) {
			if me1HasTrouserMaterials(p) {
				variant = "the-mourner-s-disguise-trousers"
			} else {
				variant = "the-mourner-s-disguise-trousers-talking-to-oronwen-before-giving-the-items-without-all-necessary-items"
			}
		}
	case ctx.NpcID == me1TegidNPC:
		variant = m.tegidVariant(p)
	case ctx.NpcID == me1SeerNPC:
		if stage == me1StageDisguise && p81Has(p, me1BloodyTopItem, 1) {
			variant = "the-mourner-s-disguise-talking-to-a-seer-about-the-bloody-top"
		}
	}
	if variant == "" {
		return nil
	}
	return plugins.DialogueVariantOnPage(me1Page, variant)
}

func (m *mourningsEndPartI) tegidVariant(p *game.Player) string {
	stage := m.stage(p)
	if stage < me1StageDisguise || stage >= me1StageReported {
		return ""
	}
	p.SetAttribute(me1TegidAttr, 1)
	return "the-mourner-s-disguise-talking-to-tegid"
}

// --- conditions ---

func (m *mourningsEndPartI) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil ||
		!me1ConditionStepIDs[event.StepID] {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "IUmRNv":
		return p81Answer(m.questComplete(p, "eadgars_ruse"))
	case "v_lhjc":
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	case "Wamzez":
		return p81Answer(me1HasTrouserMaterials(p))
	case "FwAIoK":
		return p81Answer(me1OronwenWantsFur(p) && me1OronwenWantsSilk(p) >= 1)
	case "c_p6AK":
		return p81Answer(me1OronwenWantsFur(p) && me1OronwenWantsSilk(p) == 0)
	case "TCt6hQ":
		return p81Answer(!me1OronwenWantsFur(p) && me1OronwenWantsSilk(p) == 2)
	case "bkuvDV":
		return p81Answer(!me1OronwenWantsFur(p) && me1OronwenWantsSilk(p) == 1)
	case "Q_wXNE":
		return p81Answer(!p81Has(p, me1BrokenDevice, 1) &&
			!p81Has(p, me1TarnishedKey, 1))
	case "jkLHwe":
		return p81Answer(!p81Has(p, me1BrokenDevice, 1))
	case "ntFDQi":
		return p81Answer(!p81Has(p, me1TarnishedKey, 1))
	case "8Ooc-z":
		return p81Answer(!me1HasGnomeMaterials(p))
	case "v-W9YJ":
		return p81Answer(me1HasGnomeMaterials(p))
	case "x5myQ4":
		return p81Answer(!p81Has(p, me1LeatherItem, 1))
	case "EMtyHI":
		return p81Answer(!p81Has(p, me1MagicLogsItem, 1))
	case "qtJbss", "Cwe2SE":
		return p81Answer(m.questComplete(p, "big_chompy_bird_hunting"))
	case "GWQRtW", "gybbui":
		return p81Answer(p81Has(p, me1OgreBellowsItem, 1))
	case "cCmPae", "SNaRxB":
		return p81Answer(false) // no bank check upstream
	case "v1GQbT", "wm9swJ", "zZCOTk":
		return p81Answer(me1WearingFullGear(p))
	case "uZx-_Z":
		return p81Answer(!me1WearingFullGear(p))
	case "H02re8":
		return p81Answer(!p81Has(p, me1RottenAppleItem, 1))
	case "5maQBO":
		return p81Answer(p81Has(p, me1RottenAppleItem, 1))
	}
	return nil
}

// --- actions, line, choice, hook ---

func (m *mourningsEndPartI) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil ||
		!me1ActionStepIDs[event.StepID] {
		return
	}
	p := event.Player
	switch event.StepID {
	case "QRsYJW": // Eluned takes you to Lletya
		p81Move(p, me1LletyaSquare)
	case "qEuEsp": // Eluned hands you a tiny crystal seed
		if !ratcHeldAny(p, me1TeleportCrystals) {
			p81Give(p, me1TeleportCrystal4, 1)
		}
		ratcSendVarbit(p, me1VarbitSeeEluned, 1)
		m.advance(p, me1StageStarted)
	case "RI034J":
		p81Grant(p, me1TegidsSoapItem)
	case "OVpPAl", "PF2IWD":
		m.repairTrousers(p)
	case "HUqB2R":
		p81Delete(p, me1MournerLetter, 1)
	case "HpLBIl":
		p81Grant(p, me1TarnishedKey)
		if !p81Has(p, me1BrokenDevice, 1) && !p81Has(p, me1FixedDevice, 1) {
			p81Give(p, me1BrokenDevice, 1)
		}
		m.advance(p, me1StageRecruit)
	case "Rdmsd6":
		if !p81Has(p, me1BrokenDevice, 1) && !p81Has(p, me1FixedDevice, 1) {
			p81Give(p, me1BrokenDevice, 1)
		}
		p81Grant(p, me1TarnishedKey)
	case "_c6TLF":
		if !p81Has(p, me1BrokenDevice, 1) && !p81Has(p, me1FixedDevice, 1) {
			p81Give(p, me1BrokenDevice, 1)
		}
	case "OOPznE":
		p81Grant(p, me1TarnishedKey)
	case "t1l8Is": // release the gnome, hand over the goods
		p81Delete(p, me1MagicLogsItem, 1)
		p81Delete(p, me1LeatherItem, 1)
		me1TakeToadCrunchies(p)
		p81Delete(p, me1BrokenDevice, 1)
		p81Grant(p, me1FixedDevice)
		m.advance(p, me1StageFixed)
	case "im129e": // Elena hands you a large sieve
		p81Grant(p, me1SieveItem)
		m.advance(p, me1StageElena)
	case "OiyR9-":
		p81Delete(p, me1RottenAppleItem, 1)
	case "dSnuKD":
		event.Handled = true
		event.End = true
		p81Delete(p, me1RottenAppleItem, 1)
		p81Grant(p, me1SieveItem)
		m.advance(p, me1StageElena)
		m.deferPlay(p, me1ElenaChathead,
			"earning-their-trust-for-the-greater-good-returning-with-the-sample",
			me1SelectAfter("OiyR9-"))
	case "GT5Pn9":
		event.Handled = true
		if m.stage(p) >= me1StagePlan && !m.quest.IsComplete(p) {
			m.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (m *mourningsEndPartI) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if (!me1ArianwynNPCs[event.NPCID] && !me1ElunedNPCs[event.NPCID]) ||
		event.Step.PlayerText != me1BriefingEndLine ||
		event.Text != me1BriefingEndLine ||
		m.stage(p) != me1StageStarted {
		return
	}
	after := event.After
	event.After = func() {
		if after != nil {
			after()
		}
		if m.stage(p) != me1StageStarted {
			return
		}
		p.SetAttribute(me1BriefedAttr, true)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarp(me1Varp, m.nativeProgress(me1StageStarted, p))
		}
	}
}

func (m *mourningsEndPartI) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil ||
		!me1GnomeNPCs[event.NPCID] {
		return
	}
	if strings.Contains(strings.ToLower(event.Option),
		"toad crunchies and being tickled") {
		event.Player.SetAttribute(me1GnomeAttr, 1)
	}
}

func (m *mourningsEndPartI) meetsStartRequirements(p *game.Player) bool {
	return m.questComplete(p, "roving_elves") &&
		m.questComplete(p, "big_chompy_bird_hunting") &&
		m.questComplete(p, "sheep_herder") &&
		p.Skills().MaxLevel(game.SkillRanged) >= 60 &&
		p.Skills().MaxLevel(game.SkillThieving) >= 50
}

// Roving Elves' post-quest Islwyn answers "Yes." with
// this hook; the continuation is Eluned's page.
func (m *mourningsEndPartI) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != me1StartHook {
		return
	}
	p := event.Player
	if m.stage(p) != 0 {
		return
	}
	if !m.meetsStartRequirements(p) {
		p.SendMessage("You do not meet all of the requirements to start Mourning's End Part I.")
		return
	}
	m.advance(p, me1StageStarted)
	m.deferPlay(p, me1ElunedChathead, "in-need-of-your-skills", nil)
}

func (m *mourningsEndPartI) answerStartRequirements(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	request["started"] = m.stage(p) > 0
	request["meetsRequirements"] = m.meetsStartRequirements(p)
}

// --- Oronwen ---

func (m *mourningsEndPartI) handItemToOronwen(p *game.Player, itemID int) bool {
	stage := m.stage(p)
	if stage < me1StageDisguise || stage >= me1StageReported {
		return false
	}
	if !p81Has(p, me1RippedTrousers, 1) || me1HasFixedTrousers(p) {
		return false
	}
	silk := itemID == me1SilkItem
	if silk && me1OronwenWantsSilk(p) <= 0 {
		p.SendMessage("Oronwen has all the silk she needs.")
		return true
	}
	if !silk && !me1OronwenWantsFur(p) {
		p.SendMessage("Oronwen already has the bear fur.")
		return true
	}
	p81Delete(p, itemID, 1)
	if silk {
		p.SetAttribute(me1OronwenSilkAttr,
			me1SilkWanted-me1OronwenWantsSilk(p)+1)
	} else {
		p.SetAttribute(me1OronwenFurAttr, 1)
	}
	if me1OronwenWantsSilk(p) == 0 && !me1OronwenWantsFur(p) {
		p81Delete(p, me1RippedTrousers, 1)
		p81Give(p, me1MournerTrousers, 1)
		p.SetAttribute(me1OronwenSilkAttr, 0)
		p.SetAttribute(me1OronwenFurAttr, 0)
		m.advance(p, me1StageTrousers)
		if silk {
			p.SendMessage("You give the silk to Oronwen.")
		} else {
			p.SendMessage("You give the bear fur to Oronwen.")
		}
		p.SendMessage("Oronwen hands you the mourner trousers, they look as good as new.")
		return true
	}
	const variant = "the-mourner-s-disguise-trousers-talking-to-oronwen-before-giving-the-items-using-necessary-items-on-oronwen"
	if silk {
		m.play(p, me1OronwenNPC, variant)
	} else {
		p.SendMessage("You give the bear fur to Oronwen.")
		m.rt.startTranscriptSelect(p, me1OronwenNPC, me1Page, variant, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) == 0 {
					return steps
				}
				return steps[1:]
			})
	}
	return true
}

func (m *mourningsEndPartI) repairTrousers(p *game.Player) {
	wantedSilk := me1OronwenWantsSilk(p)
	wantedFur := me1OronwenWantsFur(p)
	p.SetAttribute(me1OronwenSilkAttr, 0)
	p.SetAttribute(me1OronwenFurAttr, 0)
	if !p81Has(p, me1RippedTrousers, 1) {
		return
	}
	p81Delete(p, me1RippedTrousers, 1)
	if wantedSilk > 0 && p81Has(p, me1SilkItem, wantedSilk) {
		p81Delete(p, me1SilkItem, wantedSilk)
	}
	if wantedFur {
		p81Delete(p, me1BearFurItem, 1)
	}
	p81Grant(p, me1MournerTrousers)
	m.advance(p, me1StageTrousers)
}

// --- NPC Talk-to ---

func (m *mourningsEndPartI) arianwynVariant(p *game.Player) (string, string) {
	stage := m.stage(p)
	switch {
	case stage >= me1StageComplete:
		return "", ""
	case stage == 0:
		return me1ArianwynPage,
			"talking-to-arianwyn-before-starting-mourning-s-end-part-i"
	case stage == me1StageStarted:
		return me1Page, "in-need-of-your-skills"
	case stage >= me1StagePlan:
		return me1Page, "the-mourners-plan-reporting-back-to-arianwyn"
	case stage >= me1StageOrders:
		return me1Page,
			"earning-their-trust-for-the-greater-good-reporting-to-arianwyn"
	case stage >= me1StageReported:
		return me1Page, "earning-their-trust-reporting-to-arianwyn"
	case me1HasCleanTop(p) && me1HasFixedTrousers(p):
		return me1Page, "the-mourner-s-disguise-reporting-to-arianwyn"
	default:
		return me1Page,
			"the-mourner-s-disguise-asking-arianwyn-for-help-with-the-bloody-top-and-ripped-trousers"
	}
}

func (m *mourningsEndPartI) talkToArianwyn(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		!me1ArianwynNPCs[event.NpcID] || event.Action != "Talk-to" {
		return false
	}
	p := event.Player
	page, variant := m.arianwynVariant(p)
	if variant == "" {
		return false
	}
	if variant == "the-mourner-s-disguise-reporting-to-arianwyn" {
		m.advance(p, me1StageReported)
	}
	m.rt.startTranscript(p, event.NpcID, page, variant, event.NPC)
	return true
}

func (m *mourningsEndPartI) essylltVariant(p *game.Player) string {
	stage := m.stage(p)
	switch {
	case stage < me1StageReported || stage >= me1StageComplete:
		return ""
	case stage < me1StageRecruit:
		return "earning-their-trust-new-recruit"
	case stage < me1StageSheep:
		return "earning-their-trust-new-recruit-lost-items"
	case stage < me1StageOrders:
		return "earning-their-trust-for-the-greater-good-new-orders"
	case stage < me1StageStores:
		return "earning-their-trust-for-the-greater-good-talking-to-essyllt-again"
	case stage < me1StagePlan:
		return "the-mourners-plan"
	default:
		return "the-mourners-plan-talking-to-essyllt-again"
	}
}

func (m *mourningsEndPartI) talkToEssyllt(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		!me1EssylltNPCs[event.NpcID] || event.Action != "Talk-to" {
		return false
	}
	p := event.Player
	variant := m.essylltVariant(p)
	if variant == "" {
		return false
	}
	switch variant {
	case "earning-their-trust-for-the-greater-good-new-orders":
		m.advance(p, me1StageOrders)
	case "the-mourners-plan":
		m.advance(p, me1StagePlan)
	}
	m.play(p, me1EssylltChathead, variant)
	return true
}

func (m *mourningsEndPartI) gnomeVariant(p *game.Player) string {
	stage := m.stage(p)
	if stage < me1StageRecruit || stage >= me1StageComplete {
		return ""
	}
	if stage >= me1StageFixed {
		if stage >= me1StageStores {
			return "earning-their-trust-contaminating-the-stores-talking-to-the-gnome-again"
		}
		if p81Attr(p, me1GnomeParcels) == 1 {
			return "earning-their-trust-it-s-a-deal-talking-to-the-gnome-again-2"
		}
		p.SetAttribute(me1GnomeParcels, 1)
		return "earning-their-trust-it-s-a-deal-talking-to-the-gnome-again"
	}
	if p81Attr(p, me1GnomeAttr) >= 1 {
		return "earning-their-trust-torture-chamber-talking-to-the-gnome-again"
	}
	return "earning-their-trust-torture-chamber-bargains-and-bluffs"
}

func (m *mourningsEndPartI) talkToGnome(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		!me1GnomeNPCs[event.NpcID] {
		return false
	}
	variant := m.gnomeVariant(event.Player)
	if variant == "" {
		return false
	}
	m.play(event.Player, event.NpcID, variant)
	return true
}

func (m *mourningsEndPartI) elenaVariant(p *game.Player) string {
	stage := m.stage(p)
	switch {
	case stage < me1StageOrders || stage >= me1StageComplete:
		return ""
	case stage < me1StageElena:
		return "earning-their-trust-for-the-greater-good-an-old-friend"
	case stage < me1StageToxin:
		if p81Has(p, me1RottenAppleItem, 1) {
			return "earning-their-trust-for-the-greater-good-returning-with-the-sample"
		}
		return "earning-their-trust-for-the-greater-good-returning-without-the-sample"
	case stage < me1StageStores:
		return "earning-their-trust-contaminating-the-stores-talking-to-elena-after-making-the-toxic-powder"
	default:
		return "earning-their-trust-contaminating-the-stores-talking-to-elena-after-contaminating-the-food-supply"
	}
}

func (m *mourningsEndPartI) talkToElena(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		!me1ElenaNPCs[event.NpcID] {
		return false
	}
	p := event.Player
	variant := m.elenaVariant(p)
	if variant == "" {
		return false
	}
	if variant == "earning-their-trust-for-the-greater-good-an-old-friend" {
		m.advance(p, me1StageElena)
	}
	m.play(p, event.NpcID, variant)
	return true
}

func (m *mourningsEndPartI) talkToTegid(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.NpcID != me1TegidNPC {
		return false
	}
	variant := m.tegidVariant(event.Player)
	if variant == "" {
		return false
	}
	m.play(event.Player, me1TegidNPC, variant)
	return true
}

// --- mourner kill, disguise, sheep ---

func (m *mourningsEndPartI) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil ||
		event.NpcID != me1ArandarMourner {
		return
	}
	if m.stage(event.Killer) != me1StageStarted {
		return
	}
	m.advance(event.Killer, me1StageDisguise)
	ratcSendVarbit(event.Killer, me1VarbitMournerVis, 1)
}

func (m *mourningsEndPartI) washTop(p *game.Player) bool {
	if !p81Has(p, me1BloodyTopItem, 1) {
		return false
	}
	if !p81Has(p, me1BucketWaterItem, 1) {
		m.play(p, me1TegidNPC,
			"the-mourner-s-disguise-use-tegid-s-soap-with-the-bloody-mourner-top-without-a-bucket-of-water")
		return true
	}
	m.play(p, me1TegidNPC,
		"the-mourner-s-disguise-use-tegid-s-soap-with-the-bloody-mourner-top-with-a-bucket-of-water")
	p81Delete(p, me1BloodyTopItem, 1)
	p81Grant(p, me1MournerTopItem)
	m.advance(p, me1StageCleaned)
	return true
}

func (m *mourningsEndPartI) dyeBellows(p *game.Player, dyeID int) bool {
	stage := m.stage(p)
	if stage < me1StageFixed || stage >= me1StageSheep {
		return false
	}
	if !p81Has(p, dyeID, 1) || !p81Has(p, me1OgreBellowsItem, 1) {
		return false
	}
	p81Delete(p, dyeID, 1)
	p81Delete(p, me1OgreBellowsItem, 1)
	p81Give(p, me1BellowsByDye[dyeID], 1)
	return true
}

func (m *mourningsEndPartI) fillBellows(p *game.Player, bellowsID int) bool {
	stage := m.stage(p)
	if stage < me1StageFixed || stage >= me1StageSheep {
		return false
	}
	toadID, ok := me1ToadByBellows[bellowsID]
	if !ok || !p81Has(p, bellowsID, 1) {
		return false
	}
	p81Delete(p, bellowsID, 1)
	p81Grant(p, me1OgreBellowsItem)
	p81Give(p, toadID, 1)
	return true
}

func (m *mourningsEndPartI) loadDevice(p *game.Player, toadID int) bool {
	stage := m.stage(p)
	if stage < me1StageFixed || stage >= me1StageSheep {
		return false
	}
	if !p81Has(p, toadID, 1) || !p81Has(p, me1FixedDevice, 1) {
		return false
	}
	if me1SheepBitSet(p, me1ColourByToad[toadID]) {
		p.SendMessage("That colour of sheep is already dyed, so the device won't take that toad.")
		return true
	}
	if me1LoadedColour(p) != "" {
		p.SendMessage("The device already holds a toad.")
		return true
	}
	p.SendMessage("You put the dye-filled toad in to the firing chamber. To use the device, select the Aim and Fire mode from your Combat Options.")
	p.SendMessage("Aim and Fire isn't available here: use the loaded device directly on a sheep of that colour.")
	p81Delete(p, toadID, 1)
	p.SetAttribute(me1LoadedAttr, me1ColourByToad[toadID])
	ratcSendVarbit(p, me1VarbitGunAmmo, 1)
	return true
}

func (m *mourningsEndPartI) dyeSheep(p *game.Player, npcID int) bool {
	stage := m.stage(p)
	if stage < me1StageFixed || stage >= me1StageSheep {
		return false
	}
	if !p81Has(p, me1FixedDevice, 1) {
		return false
	}
	colour := me1SheepColourByNPC[npcID]
	if colour == "" || me1LoadedColour(p) != colour ||
		me1SheepBitSet(p, colour) {
		return false
	}
	p.SetAttribute(me1LoadedAttr, "")
	ratcSendVarbit(p, me1VarbitGunAmmo, 0)
	p.SetAttribute(me1SheepAttr,
		p81Attr(p, me1SheepAttr)|me1SheepBitByColour[colour])
	ratcSendVarbit(p, me1SheepVarbitByColour[colour], 1)
	p.SendMessage("You re-dye the " + colour + " sheep.")
	if me1AllSheepDyed(p) {
		m.advance(p, me1StageSheep)
	}
	return true
}

// --- item interactions ---

func (m *mourningsEndPartI) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := []int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return pair[0] == id || pair[1] == id }
	switch {
	case has(me1TegidsSoapItem) && has(me1BloodyTopItem):
		event.Handled = m.washTop(p)
	case has(me1BarrelNaphtha) && has(me1AppleBarrelItem):
		if p81Has(p, me1BarrelNaphtha, 1) && p81Has(p, me1AppleBarrelItem, 1) {
			event.Handled = true
			p.SendMessage("You mix the naphtha with the apple mush.")
			p81Delete(p, me1BarrelNaphtha, 1)
			p81Delete(p, me1AppleBarrelItem, 1)
			p81Give(p, me1NaphthaMixItem, 1)
		}
	case has(me1SieveItem) && has(me1NaphthaMixItem):
		if p81Has(p, me1NaphthaMixItem, 1) && p81Has(p, me1SieveItem, 1) {
			event.Handled = true
			p.SendMessage("You sieve the solids out of the mixture.")
			p81Delete(p, me1NaphthaMixItem, 1)
			p81Give(p, me1ToxicNaphthaItem, 1)
		}
	default:
		for dyeID := range me1BellowsByDye {
			if has(dyeID) && has(me1OgreBellowsItem) {
				event.Handled = m.dyeBellows(p, dyeID)
				return
			}
		}
		for toadID := range me1ColourByToad {
			if has(toadID) && has(me1FixedDevice) {
				event.Handled = m.loadDevice(p, toadID)
				return
			}
		}
	}
}

func (m *mourningsEndPartI) releaseGnome(p *game.Player) bool {
	if m.stage(p) >= me1StageFixed ||
		p81Attr(p, me1GnomeAttr) < 1 ||
		!p81Has(p, me1BrokenDevice, 1) ||
		!me1HasGnomeMaterials(p) || !me1HasToadCrunchies(p) {
		return false
	}
	m.play(p, me1GnomeChathead, "earning-their-trust-it-s-a-deal-releasing-the-gnome")
	return true
}

func (m *mourningsEndPartI) gnomeItem(p *game.Player, itemID int) bool {
	stage := m.stage(p)
	if stage < me1StageRecruit || stage >= me1StageComplete {
		return false
	}
	released := stage >= me1StageFixed
	switch {
	case itemID == me1BrokenDevice && !released:
		return m.releaseGnome(p)
	case itemID == me1FeatherItem && !released:
		if p81Attr(p, me1GnomeAttr) < 1 {
			return false
		}
		if p81Attr(p, me1GnomeAttr) >= 2 {
			m.play(p, me1GnomeChathead,
				"earning-their-trust-torture-chamber-tickle-the-gnome-on-rack-again")
			return true
		}
		if me1HasToadCrunchies(p) {
			p.SetAttribute(me1GnomeAttr, 2)
			m.play(p, me1GnomeChathead,
				"earning-their-trust-torture-chamber-tickling-the-gnome-s-feet-with-a-feather")
			return true
		}
		m.play(p, me1GnomeChathead,
			"earning-their-trust-torture-chamber-using-a-feather-on-the-gnome-again-without-toad-crunchies")
		return true
	case me1ToadCrunchies[itemID]:
		if released {
			p81Delete(p, itemID, 1)
			m.play(p, me1GnomeChathead,
				"earning-their-trust-contaminating-the-stores-use-toad-crunchies-on-the-gnome")
			return true
		}
		if p81Attr(p, me1GnomeAttr) >= 1 {
			p81Delete(p, itemID, 1)
			m.play(p, me1GnomeChathead,
				"earning-their-trust-torture-chamber-with-toad-crunchies-but-no-feather")
			return true
		}
	}
	if released {
		m.play(p, me1GnomeChathead,
			"earning-their-trust-contaminating-the-stores-use-anything-else-on-the-gnome")
		return true
	}
	return false
}

func (m *mourningsEndPartI) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case me1GnomeNPCs[event.NpcID]:
		event.Handled = m.gnomeItem(p, event.ItemID)
	case event.NpcID == me1SwampToadNPC:
		if me1ToadByBellows[event.ItemID] != 0 {
			event.Handled = m.fillBellows(p, event.ItemID)
		}
	case me1SheepColourByNPC[event.NpcID] != "":
		event.Handled = m.dyeSheep(p, event.NpcID)
	case event.NpcID == me1OronwenNPC &&
		(event.ItemID == me1SilkItem || event.ItemID == me1BearFurItem):
		event.Handled = m.handItemToOronwen(p, event.ItemID)
	}
}

func (m *mourningsEndPartI) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, m.stage(event.Player)
	switch {
	case event.ItemID == me1BarrelItem || event.ItemID == me1Barrel2Item:
		if event.ObjectID != me1ApplePileObj ||
			stage < me1StageElena || stage >= me1StageStores {
			return
		}
		if p81Has(p, me1BarrelItem, 1) {
			p81Delete(p, me1BarrelItem, 1)
		} else if p81Has(p, me1Barrel2Item, 1) {
			p81Delete(p, me1Barrel2Item, 1)
		} else {
			return
		}
		event.Handled = true
		p.SendMessage("You scoop up a barrel full of the rotten apples.")
		p81Give(p, me1RottenApplesItem, 1)
	case event.ItemID == me1RottenApplesItem:
		if event.ObjectID != me1ApplePressObj ||
			stage < me1StageElena || stage >= me1StageStores ||
			!p81Has(p, me1RottenApplesItem, 1) {
			return
		}
		event.Handled = true
		p81Delete(p, me1RottenApplesItem, 1)
		p.SendMessage("You use the apple press to crush your rotten apples.")
		p.SendMessage("You get a barrel full of crushed rotten apples.")
		p81Give(p, me1AppleBarrelItem, 1)
	case event.ItemID == me1ToxicNaphthaItem:
		if !me1RangeObjs[event.ObjectID] ||
			stage < me1StageElena || stage >= me1StageStores ||
			!p81Has(p, me1ToxicNaphthaItem, 1) {
			return
		}
		event.Handled = true
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need two free inventory slots.")
			return
		}
		p81Delete(p, me1ToxicNaphthaItem, 1)
		p.SendMessage("You evaporate the naphtha and you're left with a powdery residue on the insides of the barrel.")
		p81Give(p, me1ToxicPowderItem, 2)
		m.advance(p, me1StageToxin)
	case event.ItemID == me1ToxicPowderItem:
		if !me1FoodStores[event.ObjectID] || stage != me1StageToxin ||
			!p81Has(p, me1ToxicPowderItem, 1) {
			return
		}
		event.Handled = true
		store := itoa(event.ObjectID)
		poisoned := me1StoresPoisoned(p)
		for _, done := range poisoned {
			if done == store {
				p.SendMessage("You've already poisoned this store.")
				return
			}
		}
		p81Delete(p, me1ToxicPowderItem, 1)
		p.SendMessage("You add the toxin to the grain, after a few seconds of mixing you can't tell the difference.")
		poisoned = append(poisoned, store)
		p.SetAttribute(me1StoresAttr, strings.Join(poisoned, ","))
		if len(poisoned) >= 2 {
			m.advance(p, me1StageStores)
		}
	}
}

// --- objects, HQ, gnome spawn ---

func (m *mourningsEndPartI) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, m.stage(event.Player)
	switch {
	case event.ObjectID == me1TrapdoorObj:
		if stage < me1StageReported {
			return
		}
		event.Handled = true
		if !me1WearingFullGear(p) {
			p.SendMessage("You need to be wearing the full mourner disguise to enter the headquarters.")
			return
		}
		p81Move(p, me1HQBasement)
	case me1TortureDoors[event.ObjectID]:
		m.passTortureDoor(event)
	case me1GnomeRackObjs[event.ObjectID]:
		if stage < me1StageRecruit || stage >= me1StageComplete {
			return
		}
		if p81OptionOf(event) == "release" && m.releaseGnome(p) {
			event.Handled = true
			return
		}
		if variant := m.gnomeVariant(p); variant != "" {
			event.Handled = true
			m.play(p, me1GnomeChathead, variant)
		}
	case event.ObjectID == me1LaundryBasketObj:
		if stage < me1StageDisguise || stage >= me1StageComplete {
			return
		}
		event.Handled = true
		variant := "the-mourner-s-disguise-stealing-from-the-laundry-basket-before-talking-to-tegid"
		if p81Attr(p, me1TegidAttr) == 1 {
			variant = "the-mourner-s-disguise-stealing-from-the-laundry-basket-after-talking-to-tegid"
		}
		m.play(p, me1TegidNPC, variant)
	case event.ObjectID == me1ApplePileObj:
		if stage < me1StageElena || stage >= me1StageStores {
			return
		}
		event.Handled = true
		p81Give(p, me1RottenApplesItem, 1)
	case event.ObjectID == me1DeviceChestObj:
		if stage < me1StageRecruit || stage >= me1StageComplete {
			return
		}
		event.Handled = true
		if p81Has(p, me1BrokenDevice, 1) || p81Has(p, me1FixedDevice, 1) {
			return
		}
		p81Give(p, me1BrokenDevice, 1)
		p.SendMessage("You take one of the broken devices from the chest.")
	}
}

// The torture-chamber doors have no open variant in the
// cache, so the quest walks the player through.
func (m *mourningsEndPartI) passTortureDoor(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if m.stage(p) < me1StageRecruit {
		return
	}
	event.Handled = true
	from, loc := p.Location(), event.Location
	dx, dy := from.X-loc.X, from.Y-loc.Y
	blocked := func(tile game.Location) bool {
		return m.rt.clipping != nil &&
			m.rt.clipping(tile.X, tile.Y, tile.Z) != 0
	}
	if absInt(dx) >= absInt(dy) {
		step := 1
		if dx >= 0 {
			step = -1
		}
		for n := 1; n <= 3; n++ {
			tile := game.Location{X: loc.X + step*n, Y: from.Y, Z: from.Z}
			if !blocked(tile) {
				p81Move(p, tile)
				return
			}
		}
		return
	}
	step := 1
	if dy >= 0 {
		step = -1
	}
	for n := 1; n <= 3; n++ {
		tile := game.Location{X: from.X, Y: loc.Y + step*n, Z: from.Z}
		if !blocked(tile) {
			p81Move(p, tile)
			return
		}
	}
}

func (m *mourningsEndPartI) claimHqLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil ||
		request.Handled || request.ObjectID != me1LadderObj {
		return
	}
	request.Handled = true
	p81Move(request.Player, me1TrapdoorTile)
}

func (m *mourningsEndPartI) ensureGnome(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	stage := m.stage(p)
	if stage < me1StageRecruit || stage >= me1StageComplete {
		m.removeGnome(p)
		return
	}
	if m.gnome[p] != nil {
		return
	}
	if npc := p81SpawnOwner(m.api, me1GnomeChathead, me1GnomeSpawn, p); npc != nil {
		m.gnome[p] = npc
	}
}

func (m *mourningsEndPartI) removeGnome(p *game.Player) {
	if npc := m.gnome[p]; npc != nil {
		m.api.RemoveNpc(npc)
		delete(m.gnome, p)
	}
}

func (m *mourningsEndPartI) syncVarbits(p *game.Player) {
	stage := m.stage(p)
	ratcSendVarbit(p, me1VarbitSeeEluned, boolInt(stage >= me1StageStarted))
	ratcSendVarbit(p, me1VarbitMournerVis, boolInt(stage >= me1StageDisguise))
	ratcSendVarbit(p, me1VarbitGunAmmo, boolInt(me1LoadedColour(p) != ""))
	for colour, varbit := range me1SheepVarbitByColour {
		ratcSendVarbit(p, varbit, boolInt(me1SheepBitSet(p, colour)))
	}
}

// --- teleport crystal ---

func (m *mourningsEndPartI) describeTeleports(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	request["list"] = append(list, map[string]any{
		"path": []string{"Items", "Teleport crystal"},
		"key":  "lletya",
		"name": "Lletya",
		"tile": []int{me1LletyaSquare.X, me1LletyaSquare.Y, me1LletyaSquare.Z},
	})
}

func (m *mourningsEndPartI) activateTeleportCrystal(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		!me1TeleportCrystals[event.ItemID] ||
		event.ItemID == me1CrystalSeedItem {
		return false
	}
	p, itemID := event.Player, event.ItemID
	if !game.CheckTeleportReqs(p, me1LletyaSquare, 20, "") {
		return true
	}
	game.ConfirmTeleport(p, me1LletyaSquare, func(item *game.Item) {
		p81Delete(p, itemID, 1)
		switch {
		case itemID == me1TeleportCrystal5:
			p81Give(p, me1TeleportCrystal4, 1)
		case itemID < me1TeleportCrystal1:
			p81Give(p, itemID+1, 1)
		default:
			p81Give(p, me1CrystalSeedItem, 1)
		}
		game.Teleport(p, me1LletyaSquare, game.TeleportTypeNormal,
			func() {
				p.SendMessage("You activate the teleport crystal and arrive in Lletya.")
			}, nil)
	}, 20, game.TeleportConfirmOptions{Item: itemID})
	return true
}

// The device can only be wielded when filled, checked
// only while loading is possible.
func (m *mourningsEndPartI) canEquipDevice(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil ||
		event.Item.ID() != me1FixedDevice {
		return
	}
	stage := m.stage(event.Player)
	if stage < me1StageFixed || stage >= me1StageSheep {
		return
	}
	if me1LoadedColour(event.Player) != "" {
		return
	}
	allow := false
	event.Allow = &allow
	event.Player.SendMessage("The device can only be wielded when it holds a toad.")
}

// --- journal + registration ---

func (m *mourningsEndPartI) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	head := []string{
		"<str>I infiltrated the mourners and earnt their trust.</str>",
		"",
	}
	switch {
	case stage >= me1StageComplete:
		return []string{
			"<str>I infiltrated the mourners in West Ardougne for Arianwyn and</str>",
			"<str>earnt their trust by poisoning the food supply.</str>",
			"<str>Essyllt revealed they are searching for the Temple of Light,</str>",
			"<str>and I told Arianwyn what I learnt.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= me1StagePlan:
		return append(head,
			"Essyllt told me the mourners are digging for the <col=800000>Temple of</col>",
			"<col=800000>Light</col> beneath West Ardougne.",
			"",
			"I should report this to <col=800000>Arianwyn</col>.")
	case stage >= me1StageStores:
		return append(head,
			"I contaminated two of the food stores in West Ardougne.",
			"I should tell <col=800000>Essyllt</col> it is done.")
	case stage >= me1StageToxin:
		return append(head,
			"I made heaps of <col=800000>toxic powder</col> from the rotten apples.",
			"I must use it on two of the three food supply points.")
	case stage >= me1StageElena:
		return append(head,
			"<col=800000>Elena</col> is helping me make a non-fatal toxin: mash rotten",
			"apples, mix in naphtha, sieve it and heat it on a range.")
	case stage >= me1StageOrders:
		return append(head,
			"Essyllt wants a plague-like poison placed in the food supply.",
			"I should ask <col=800000>Elena</col> for help.")
	case stage >= me1StageSheep:
		return append(head,
			"I re-dyed Farmer Brumty's sheep.",
			"I should report back to <col=800000>Essyllt</col>.")
	case stage >= me1StageFixed:
		return append(head,
			"I freed the gnome and he fixed the device.",
			"I must dye the four flocks red, green, blue and yellow.")
	case stage >= me1StageRecruit:
		return append(head,
			"Essyllt gave me a <col=800000>broken device</col> and a",
			"<col=800000>tarnished key</col>; the gnome in the torture chamber",
			"can fix the device for magic logs and leather.")
	case stage >= me1StageReported:
		return []string{
			"<str>I have a full mourner disguise and Arianwyn told me to</str>",
			"<str>infiltrate the Mourner Headquarters in West Ardougne.</str>",
		}
	case stage >= me1StageDisguise:
		top := "The top is <col=800000>bloodstained</col>."
		if me1HasCleanTop(p) {
			top = "The top is clean."
		}
		trousers := "The trousers are <col=800000>ripped</col>."
		if me1HasFixedTrousers(p) {
			trousers = "The trousers are repaired."
		}
		return []string{
			"<str>I killed a mourner on the Arandar pass and took the disguise.</str>",
			"",
			top,
			trousers,
			"",
			"I should take the disguise back to <col=800000>Arianwyn</col>.",
		}
	case stage >= me1StageStarted:
		return []string{
			"<str>Arianwyn asked me to infiltrate the mourners to find out</str>",
			"<str>what they are doing in West Ardougne.</str>",
			"",
			"He said they cross the <col=800000>Arandar</col> mountain pass, where",
			"I can ambush one and take their disguise.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Eluned</col>",
		"in the elven woods of <col=800000>Isafdar</col>.",
		"",
		"This quest has the following requirements:",
		"Roving Elves",
	}
}

func registerMourningsEndPartI(rt *runtime, api *plugins.Api) *mourningsEndPartI {
	m := &mourningsEndPartI{
		rt: rt, api: api,
		gnome: map[*game.Player]*game.NPC{},
	}
	api.PersistAttribute(me1GnomeAttr)
	api.PersistAttribute(me1GnomeParcels)
	api.PersistAttribute(me1SheepAttr)
	api.PersistAttribute(me1LoadedAttr, "")
	api.PersistAttribute(me1StoresAttr)
	api.PersistAttribute(me1TegidAttr)
	api.PersistAttribute(me1OronwenSilkAttr, 0)
	api.PersistAttribute(me1OronwenFurAttr, 0)
	api.PersistAttribute(me1BriefedAttr, false)
	m.quest = rt.registerQuest(api, QuestDef{
		Key: "mournings_end_part_i", Name: me1Page,
		VarpID: me1Varp, HasVarp: true,
		VarpValue:       m.nativeProgress,
		StartedValue:    intPtr(me1StageStarted),
		CompletionValue: intPtr(me1StageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 40000, Label: "Thieving"},
			{SkillID: game.SkillHitpoints, Amount: 25000, Label: "Hitpoints"},
		},
		OtherRewards: []string{
			"Access to the Mourner HQ basement",
			"Elf teleport crystal",
		},
		BuildJournal: m.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillThieving, 40000)
			p.Skills().AddExperiences(game.SkillHitpoints, 25000)
		},
	})
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	// Click hooks run ahead of name hooks, so these win
	// over Mourning's End Part II's Arianwyn/Essyllt name
	// claims until this quest completes.
	arianwynIDs := []int{3432, 8866, 8867, 8868, 9014}
	essylltIDs := []int{3415, 9016}
	for clickType := 1; clickType <= 5; clickType++ {
		api.OnNpcClick(arianwynIDs, clickType, m.talkToArianwyn)
		api.OnNpcClick(essylltIDs, clickType, m.talkToEssyllt)
	}
	api.OnNpcInteraction("Gnome", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkToGnome,
	})
	api.OnNpcInteraction("Elena", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkToElena,
	})
	api.OnNpcInteraction("Tegid", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkToTegid,
	})
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", m.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", m.handleLine)
	api.OnCustomEvent("npc-dialogue:hook", m.handleHook)
	api.OnCustomEvent("mournings-end-part-i:start-requirements",
		m.answerStartRequirements)
	noted := false
	api.OnItemOnItem(m.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(m.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(m.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	for _, name := range []string{
		"Teleport crystal (5)", "Teleport crystal (4)",
		"Teleport crystal (3)", "Teleport crystal (2)",
		"Teleport crystal (1)",
	} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Lletya": m.activateTeleportCrystal,
		}, nil)
	}
	api.OnObjectInteraction(m.handleObjectInteraction)
	api.OnNpcDeath(m.handleNpcDeath)
	api.OnCustomEvent("ladders:climb", m.claimHqLadder)
	api.OnCustomEvent("adminpanel:teleport-destinations", m.describeTeleports)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			m.rt.refreshQuestList(event.Player, false)
			m.syncVarbits(event.Player)
			m.ensureGnome(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			m.removeGnome(event.Player)
		}
	})
	api.OnCanEquip(m.canEquipDevice)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			m.syncVarbits(p)
		}
	})
	api.OnCustomEvent("quest:stage-changed", func(payload any) {
		event, ok := payload.(*game.QuestStageChangedEvent)
		if !ok || event == nil || event.Player == nil ||
			event.Key != "mournings_end_part_i" {
			return
		}
		p := event.Player
		if event.Stage == 0 {
			p.SetAttribute(me1BriefedAttr, false)
			p.SetAttribute(me1GnomeAttr, 0)
			p.SetAttribute(me1GnomeParcels, 0)
			p.SetAttribute(me1SheepAttr, 0)
			p.SetAttribute(me1StoresAttr, "")
			p.SetAttribute(me1TegidAttr, 0)
			p.SetAttribute(me1LoadedAttr, "")
		}
		m.syncVarbits(p)
		m.ensureGnome(p)
	})
	return m
}
