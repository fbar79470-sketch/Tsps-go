// Common.SkillCapes.js (258 lines) + Perks.SkillCapes.js (11):
// what the units share — the capes, hoods, max cape variants
// and masters from data/skillcapes.json, and small helpers for
// options, dialogue, teleports and the daily allowances.
//
// Upstream resolves the data file's cache gamevals to ids once
// in Capes.init (objId throws on an unknown name). Go content
// has no CacheDefinitions accessor on plugins.Core, so the ids
// below are the verified transcription: every gameval in
// skillcapes.json resolved against the repo rev-242 cache
// (2026-12-17, cache.CacheDefinitions.GetObjId, names checked).
// The coordinator may still install the facade through
// SetDefinitions for the units' further gameval, varbit, name
// and params lookups.
package skillcapes

import (
	"strings"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// maxLevel is MAX_LEVEL (Common:10).
	maxLevel = 99
	// dailyAttr is DAILY_ATTRIBUTE (Common:12): the daily
	// allowances, resetting at 00:00 UTC as OSRS does.
	dailyAttr = "skillcapes:daily"
	// junkOffAttr is JUNK_OFF_ATTRIBUTE (Common:14): the
	// player has asked the Ranging cape not to gather metal.
	junkOffAttr = "skillcapes:accumulator-junk-off"
	// vorkathAttr is VORKATH_UPGRADE_ATTRIBUTE (Common:16):
	// Vorkath's head has been used on a Ranging or max cape.
	vorkathAttr = "skillcapes:vorkath-head-upgrade"

	// Worn option params (Common:17-23): worn options at
	// cache param 451 + op, submenu entries at 661 + op then
	// 2066 + op + 8*n, at most 20 entries.
	wornOptionParam       = 451
	firstWornOptionClick  = 2
	wornSubopFirst        = 661
	wornSubopBase         = 2066
	wornSubopStep         = 8
	maxWornSubops         = 20
	teleportWildernessCap = 20 // TeleportHandler.checkReqs default
)

// price is DATA.price: a skillcape costs 99,000 coins, hood
// free (skillcapes.json).
var price = 99000

// The max cape (DATA.max): skillcape_max / _worn / _hood,
// 2,376,000 coins, bought back at 80%.
var (
	maxCapeID   = 13280
	maxWornID   = 13342
	maxHoodID   = 13281
	maxPrice    = 2376000
	maxSellBack = maxPrice * 80 / 100
	// combinedNotBlessed is DATA.combinedNotBlessed
	// (dizanas_quiver_charged): the unblessed quiver that
	// cannot combine.
	combinedNotBlessed = 28951
)

// master is one skill master row of skillcapes.json: the
// transcript variants they play and how they sell. Empty
// fields are absent in the data.
type master struct {
	With99    string // variant for a player with 99
	Without99 string // variant without 99, when named
	Bought    string // variant after buying (Sailing)
	Shop      string // base shop name: sells from a shop copy
	SaleLine  string // narrated sale line (Master Crafter)
	HoodLine  string // narrated hood line (Master Crafter)
}

// cape is one skillcape row: its skill key, item ids
// (Worn/TrimmedWorn -1 when the row has none — only Agility
// swaps while worn) and its masters by NPC name.
type cape struct {
	SkillKey    string
	Cape        int
	Trimmed     int
	Hood        int
	Worn        int
	TrimmedWorn int
	Masters     map[string]master
}

// combinedCape is one DATA.combined row: an item combined
// with the max cape. Locked rows are the "(l)" Trouver
// parchment items, which combine without the loss warning.
type combinedCape struct {
	Item   int
	Cape   int
	Hood   int
	Label  string
	Locked bool
}

// capes is DATA.capes in file order (24 rows).
var capes = []cape{
	{SkillKey: "ATTACK", Cape: 9747, Trimmed: 9748, Hood: 9749, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Ajjat": {With99: "with-99-attack"}}},                                                                                                                                                                // skillcape_attack
	{SkillKey: "DEFENCE", Cape: 9753, Trimmed: 9754, Hood: 9755, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Captain Harlan": {With99: "with-99-defence"}}},                                                                                                                                                     // skillcape_defence
	{SkillKey: "STRENGTH", Cape: 9750, Trimmed: 9751, Hood: 9752, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Sloane": {With99: "dialogue-with-99-strength", Without99: "dialogue-without-99-strength"}, "Yadech Strongarm": {With99: "dialogue-with-99-strength", Without99: "dialogue-without-99-strength"}}}, // skillcape_strength
	{SkillKey: "HITPOINTS", Cape: 9768, Trimmed: 9769, Hood: 9770, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Surgeon General Tafani": {}}},                                                                                                                                                                    // skillcape_hitpoints
	{SkillKey: "RANGED", Cape: 9756, Trimmed: 9757, Hood: 9758, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Armour salesman": {Shop: "Aaron's Archery Appendages."}}},                                                                                                                                           // skillcape_ranging
	{SkillKey: "PRAYER", Cape: 9759, Trimmed: 9760, Hood: 9761, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Brother Jered": {}}},                                                                                                                                                                                // skillcape_prayer
	{SkillKey: "MAGIC", Cape: 9762, Trimmed: 9763, Hood: 9764, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Wizard Sinina": {Shop: "Magic Guild Store (Mystic Robes)"}}},                                                                                                                                         // skillcape_magic
	{SkillKey: "COOKING", Cape: 9801, Trimmed: 9802, Hood: 9803, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Head chef": {With99: "standard-dialogue-with-99-cooking"}}},                                                                                                                                        // skillcape_cooking
	{SkillKey: "WOODCUTTING", Cape: 9807, Trimmed: 9808, Hood: 9809, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Wilfred": {With99: "99-woodcutting"}}},                                                                                                                                                         // skillcape_woodcutting
	{SkillKey: "FLETCHING", Cape: 9783, Trimmed: 9784, Hood: 9785, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Hickton": {Shop: "Hickton's Archery Emporium."}}},                                                                                                                                                // skillcape_fletching
	{SkillKey: "FISHING", Cape: 9798, Trimmed: 9799, Hood: 9800, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Master fisher": {With99: "standard-dialogue-with-99-fishing"}}},                                                                                                                                    // skillcape_fishing
	{SkillKey: "FIREMAKING", Cape: 9804, Trimmed: 9805, Hood: 9806, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Ignatius Vulcan": {With99: "standard-dialogue-dialogue-with-99-firemaking"}}},                                                                                                                   // skillcape_firemaking
	{SkillKey: "CRAFTING", Cape: 9780, Trimmed: 9781, Hood: 9782, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Master Crafter": {With99: "if-the-player-has-99-crafting", SaleLine: "Excellent! Wear that cape with pride my friend.", HoodLine: "Most certainly, and free of charge!"}}},                        // skillcape_crafting
	{SkillKey: "SMITHING", Cape: 9795, Trimmed: 9796, Hood: 9797, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Thurgo": {}}},                                                                                                                                                                                     // skillcape_smithing
	{SkillKey: "MINING", Cape: 9792, Trimmed: 9793, Hood: 9794, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Gadrin": {}}},                                                                                                                                                                                       // skillcape_mining
	{SkillKey: "HERBLORE", Cape: 9774, Trimmed: 9775, Hood: 9776, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Kaqemeex": {}}},                                                                                                                                                                                   // skillcape_herblore
	{SkillKey: "AGILITY", Cape: 9771, Trimmed: 9772, Hood: 9773, Worn: 13340, TrimmedWorn: 13341, Masters: map[string]master{"Cap'n Izzy No-Beard": {}}},                                                                                                                                                                   // skillcape_agility
	{SkillKey: "THIEVING", Cape: 9777, Trimmed: 9778, Hood: 9779, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Martin Thwait": {Shop: "Martin Thwait's Lost and Found."}}},                                                                                                                                       // skillcape_thieving
	{SkillKey: "SLAYER", Cape: 9786, Trimmed: 9787, Hood: 9788, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Duradel": {}, "Kuradal": {}}},                                                                                                                                                                       // skillcape_slayer
	{SkillKey: "FARMING", Cape: 9810, Trimmed: 9811, Hood: 9812, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Martin the Master Gardener": {}}},                                                                                                                                                                  // skillcape_farming
	{SkillKey: "RUNECRAFTING", Cape: 9765, Trimmed: 9766, Hood: 9767, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Aubury": {Shop: "Aubury's Rune Shop."}}},                                                                                                                                                      // skillcape_runecrafting
	{SkillKey: "CONSTRUCTION", Cape: 9789, Trimmed: 9790, Hood: 9791, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{}},                                                                                                                                                                                             // skillcape_construction
	{SkillKey: "HUNTER", Cape: 9948, Trimmed: 9949, Hood: 9950, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Hunting expert": {With99: "standard-dialogue-with-99-hunter"}}},                                                                                                                                     // skillcape_hunting
	{SkillKey: "SAILING", Cape: 31288, Trimmed: 31290, Hood: 31292, Worn: -1, TrimmedWorn: -1, Masters: map[string]master{"Brass Hand Harry": {With99: "initial-99-dialogue", Bought: "standard-dialogue-after-buying-a-sailing-skillcape"}}},                                                                              // skillcape_sailing
}

// combined is DATA.combined in file order (22 rows).
var combined = []combinedCape{
	{Item: 6570, Cape: 13329, Hood: 13330, Label: "Fire cape", Locked: false},                // tzhaar_cape_fire -> skillcape_max_firecape
	{Item: 21295, Cape: 21285, Hood: 21282, Label: "Infernal cape", Locked: false},           // infernal_cape -> skillcape_max_infernalcape
	{Item: 2412, Cape: 13331, Hood: 13332, Label: "Saradomin cape", Locked: false},           // saradomin_cape -> skillcape_max_saradomin
	{Item: 2414, Cape: 13333, Hood: 13334, Label: "Zamorak cape", Locked: false},             // zamorak_cape -> skillcape_max_zamorak
	{Item: 2413, Cape: 13335, Hood: 13336, Label: "Guthix cape", Locked: false},              // guthix_cape -> skillcape_max_guthix
	{Item: 21791, Cape: 21776, Hood: 21778, Label: "Imbued god cape", Locked: false},         // ma2_saradomin_cape -> skillcape_max_saradomin2
	{Item: 21795, Cape: 21780, Hood: 21782, Label: "Imbued god cape", Locked: false},         // ma2_zamorak_cape -> skillcape_max_zamorak2
	{Item: 21793, Cape: 21784, Hood: 21786, Label: "Imbued god cape", Locked: false},         // ma2_guthix_cape -> skillcape_max_guthix2
	{Item: 10499, Cape: 13337, Hood: 13338, Label: "Ava's Accumulator", Locked: false},       // anma_50_reward -> skillcape_max_anma
	{Item: 22109, Cape: 21898, Hood: 21900, Label: "Ava's Assembler", Locked: false},         // avas_assembler -> skillcape_max_assembler
	{Item: 27374, Cape: 27363, Hood: 27366, Label: "Masori assembler", Locked: false},        // avas_assembler_masori -> skillcape_max_assembler_masori
	{Item: 13124, Cape: 20760, Hood: 20764, Label: "Ardougne cloak", Locked: false},          // ardy_cape_elite -> skillcape_max_ardy
	{Item: 22114, Cape: 24855, Hood: 24857, Label: "Mythical cape", Locked: false},           // mythical_cape -> skillcape_max_mythical
	{Item: 28955, Cape: 28902, Hood: 28904, Label: "Blessed dizana's quiver", Locked: false}, // dizanas_quiver_infinite -> skillcape_max_dizanas
	{Item: 24224, Cape: 24133, Hood: 21282, Label: "Infernal cape", Locked: true},            // infernal_cape_trouver -> skillcape_max_infernalcape_trouver
	{Item: 24223, Cape: 24134, Hood: 13330, Label: "Fire cape", Locked: true},                // tzhaar_cape_fire_trouver -> skillcape_max_firecape_trouver
	{Item: 24222, Cape: 24135, Hood: 21900, Label: "Ava's Assembler", Locked: true},          // avas_assembler_trouver -> skillcape_max_assembler_trouver
	{Item: 27376, Cape: 27365, Hood: 27366, Label: "Masori assembler", Locked: true},         // avas_assembler_masori_trouver -> skillcape_max_assembler_masori_trouver
	{Item: 24248, Cape: 24232, Hood: 21778, Label: "Imbued god cape", Locked: true},          // ma2_saradomin_cape_trouver -> skillcape_max_saradomin2_trouver
	{Item: 24250, Cape: 24233, Hood: 21782, Label: "Imbued god cape", Locked: true},          // ma2_zamorak_cape_trouver -> skillcape_max_zamorak2_trouver
	{Item: 24249, Cape: 24234, Hood: 21786, Label: "Imbued god cape", Locked: true},          // ma2_guthix_cape_trouver -> skillcape_max_guthix2_trouver
	{Item: 28957, Cape: 28906, Hood: 28904, Label: "Blessed dizana's quiver", Locked: true},  // dizanas_quiver_infinite_trouver -> skillcape_max_dizanas_trouver
}

// capeBySkill / capeByItem / hoodIDs index capes as
// CAPE_BY_SKILL / CAPE_BY_ITEM / HOOD_IDS do (Common:56-73):
// every cape id (untrimmed, trimmed, worn) to its cape.
var (
	capeBySkill = map[string]*cape{}
	capeByItem  = map[int]*cape{}
	hoodIDs     = map[int]bool{}
	// combinedByCape / combinedByItem index combined as
	// COMBINED_BY_CAPE / COMBINED_BY_ITEM do: by item the
	// first row wins.
	combinedByCape = map[int]*combinedCape{}
	combinedByItem = map[int]*combinedCape{}
	// combinedPerks is DATA.combinedPerks: the perks combined
	// max capes keep (Wiki: Max cape variants).
	combinedPerks = map[string]bool{
		"COOKING": true, "CRAFTING": true,
		"RUNECRAFTING": true, "FIREMAKING": true,
	}
)

func init() {
	for i := range capes {
		c := &capes[i]
		capeBySkill[c.SkillKey] = c
		for _, id := range []int{c.Cape, c.Trimmed, c.Worn, c.TrimmedWorn} {
			if id > 0 {
				capeByItem[id] = c
			}
		}
		hoodIDs[c.Hood] = true
	}
	for i := range combined {
		row := &combined[i]
		combinedByCape[row.Cape] = row
		if _, seen := combinedByItem[row.Item]; !seen {
			combinedByItem[row.Item] = row
		}
	}
}

// skillIndexes maps a skill key to the game skill index
// (Skill.ts declaration order). Cape rows carry the key, as
// upstream rows carry core.Skill[row.skill].
var skillIndexes = map[string]int{
	"ATTACK": game.SkillAttack, "DEFENCE": game.SkillDefence,
	"STRENGTH": game.SkillStrength, "HITPOINTS": game.SkillHitpoints,
	"RANGED": game.SkillRanged, "PRAYER": game.SkillPrayer,
	"MAGIC": game.SkillMagic, "COOKING": game.SkillCooking,
	"WOODCUTTING": game.SkillWoodcutting, "FLETCHING": game.SkillFletching,
	"FISHING": game.SkillFishing, "FIREMAKING": game.SkillFiremaking,
	"CRAFTING": game.SkillCrafting, "SMITHING": game.SkillSmithing,
	"MINING": game.SkillMining, "HERBLORE": game.SkillHerblore,
	"AGILITY": game.SkillAgility, "THIEVING": game.SkillThieving,
	"SLAYER": game.SkillSlayer, "FARMING": game.SkillFarming,
	"RUNECRAFTING": game.SkillRunecrafting, "CONSTRUCTION": game.SkillConstruction,
	"HUNTER": game.SkillHunter, "SAILING": game.SkillSailing,
}

// skillIndex resolves a skill key (any case) to its index.
func skillIndex(skillKey string) (int, bool) {
	index, ok := skillIndexes[strings.ToUpper(skillKey)]
	return index, ok
}

// isMaxCape is Common.isMaxCape: the max cape or its worn id.
func isMaxCape(id int) bool { return id == maxCapeID || id == maxWornID }

// capeSlotID is Common.capeSlotId: the worn cape id, -1 bare.
func capeSlotID(p *game.Player) int {
	if p == nil || p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(game.CapeSlot).ID()
}

// baseLevel is Common.baseLevel: the skill's base (max) level
// by key; 0 for an unknown key.
func baseLevel(p *game.Player, skillKey string) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	index, ok := skillIndex(skillKey)
	if !ok {
		return 0
	}
	return p.Skills().MaxLevel(index)
}

// count99s is Common.count99s: skills at 99 or above.
func count99s(p *game.Player) int {
	count := 0
	for key := range skillIndexes {
		if baseLevel(p, key) >= maxLevel {
			count++
		}
	}
	return count
}

// maxed is Common.maxed: every skill at 99 or above.
func maxed(p *game.Player) bool {
	for key := range skillIndexes {
		if baseLevel(p, key) < maxLevel {
			return false
		}
	}
	return true
}

// capeHasPerk is Common.capeHasPerk: whether this cape id
// carries the skill's perk — its own cape, the max cape, or
// (for a few perks) any combined max cape.
func capeHasPerk(itemID int, skillKey string) bool {
	if itemID <= 0 {
		return false
	}
	if c := capeByItem[itemID]; c != nil && c.SkillKey == skillKey {
		return true
	}
	if isMaxCape(itemID) {
		return true
	}
	_, combinedCape := combinedByCape[itemID]
	return combinedCape && combinedPerks[skillKey]
}

// hasPerk is Common.hasPerk: the worn cape (and, with
// inventory, a carried one) gives the skill's perk.
func hasPerk(p *game.Player, skillKey string, inventory bool) bool {
	if p == nil {
		return false
	}
	if capeHasPerk(capeSlotID(p), skillKey) {
		return true
	}
	if !inventory || p.Inventory() == nil {
		return false
	}
	for _, item := range p.Inventory().Items() {
		if capeHasPerk(item.ID(), skillKey) {
			return true
		}
	}
	return false
}

// answerPerk answers "skillcape:has-perk" for other plugins
// (Perks.SkillCapes.js; Common.answerPerk): the payload is a
// *game.SkillcapePerkRequest whose Skill is the key string
// ("COOKING"); an already-true Result stays. The skill's own
// cape (trimmed or not), the max cape and, for the perks they
// keep, combined max capes answer.
func answerPerk(payload any) {
	// Gap fix (Phase 202): the map-payload askers
	// ({player, skill, inventory, result}, e.g. the
	// carried-light FIREMAKING check) were never answered;
	// only the typed request was.
	if req, ok := payload.(map[string]any); ok {
		if req["result"] == true {
			return
		}
		player, _ := req["player"].(*game.Player)
		skill, _ := req["skill"].(string)
		inventory, _ := req["inventory"].(bool)
		if player != nil && skill != "" &&
			hasPerk(player, strings.ToUpper(skill), inventory) {
			req["result"] = true
		}
		return
	}
	request, ok := payload.(*game.SkillcapePerkRequest)
	if !ok || request == nil || request.Player == nil || request.Result {
		return
	}
	skillKey := strings.ToUpper(request.Skill)
	if skillKey != "" && hasPerk(request.Player, skillKey, request.Inventory) {
		request.Result = true
	}
}

// itemOption is Common.itemOption reduced to what the Go emit
// sites supply: the clicked option text and the submenu
// entry's label. TS derives a missing option from the
// definition (worn params 451+, inventory actions) and a
// missing sub label from subops/params; the Go listeners
// supply Option and leave SubOption "" (see
// internal/listeners/itemaction.go), so an option-less click
// fails closed here instead of guessing. A worn click below
// the first worn option click names no option, as upstream.
func itemOption(event *plugins.PluginItemActionEvent) (option, sub string) {
	if event == nil {
		return "", ""
	}
	if event.InterfaceID == game.EquipmentInventoryInterfaceID &&
		event.ClickType-firstWornOptionClick < 0 {
		return "", ""
	}
	return event.Option, event.SubOption
}

// wornSubOption is Common.wornSubOption over the installed
// cache definitions: one worn submenu entry's label, "" when
// the item has none there or no definitions are installed.
func (s *state) wornSubOption(itemID, op, sub int) string {
	if s == nil || s.defs == nil {
		return ""
	}
	definition := s.defs.GetItem(itemID)
	if definition == nil {
		return ""
	}
	params := definition.Params
	if sub == 0 {
		if text, ok := cache.ParamString(params, wornSubopFirst+op); ok {
			return text
		}
		text, _ := cache.ParamString(params, wornSubopBase+op)
		return text
	}
	text, _ := cache.ParamString(params, wornSubopBase+op+wornSubopStep*sub)
	return text
}

// wornSubOptions is Common.wornSubOptions: every worn submenu
// entry of an op, in order (the equipment tab lists them so).
func (s *state) wornSubOptions(itemID, op int) []string {
	var out []string
	for sub := 0; sub < maxWornSubops; sub++ {
		text := s.wornSubOption(itemID, op, sub)
		if text != "" {
			out = append(out, text)
		} else if sub > 0 {
			break
		}
	}
	return out
}

// talkStep is one Common.talk step: an NPC line (npc id +
// text), a player line, a statement, or an action that runs
// when reached before the rest carries on.
type talkStep struct {
	npc       int
	text      string
	player    string
	statement string
	action    func()
}

// talk is Common.talk: a short conversation outside the
// transcripts.
func talk(p *game.Player, steps []talkStep) { shared.talk(p, steps) }

func (s *state) talk(p *game.Player, steps []talkStep) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	index := 0
	for i, step := range steps {
		if step.action != nil {
			rest := steps[i+1:]
			action := step.action
			chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				action()
				if len(rest) > 0 {
					s.talk(p, rest)
					return
				}
				// A prompt the step just opened stays open:
				// this removal would close it.
				if p.GetDialogueManager().GetCurrent() != nil {
					return
				}
				if s.api != nil {
					if prompts := s.api.MultiChatboxPrompt(); prompts != nil {
						if _, _, pending := prompts.GetPending(p); pending {
							return
						}
					}
				}
				if sender := senderOf(p); sender != nil {
					sender.SendInterfaceRemoval()
				}
			})))
			p.GetDialogueManager().StartDialogues(chain)
			return
		}
		switch {
		case step.npc != 0:
			chain.Add(game.NewNpcDialogue(index, step.npc, step.text))
		case step.player != "":
			chain.Add(game.NewPlayerDialogue(index, step.player))
		default:
			chain.Add(game.NewStatementDialogue(index, step.statement))
		}
		index++
	}
	chain.Add(game.NewEndDialogue(index))
	p.GetDialogueManager().StartDialogues(chain)
}

// messageBox is Common.messageBox: a message box ("mesbox"),
// as OSRS shows most cape feedback.
func messageBox(p *game.Player, text string) {
	talk(p, []talkStep{{statement: text}})
}

func (s *state) messageBox(p *game.Player, text string) {
	s.talk(p, []talkStep{{statement: text}})
}

// playTranscript is Common.playTranscript: play a variant of
// the NPC's Wiki transcript; false when the transcript lacks
// it. The name is the NPC's definition name (masters are found
// by name); npc may be nil when the caller only has the id.
func playTranscript(p *game.Player, npc *game.NPC, variant string) bool {
	return shared.playTranscript(p, npc, variant)
}

func (s *state) playTranscript(p *game.Player, npc *game.NPC, variant string) bool {
	if p == nil || npc == nil {
		return false
	}
	request := &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: npc.ContentID(), HasNPCID: true,
		DefinitionID: npc.ContentID(),
		Variant:      variant, HasVariant: true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, request)
	return request.Handled
}

// teleport is Common.teleport: the standard cast (the move
// three ticks later, onArrival once landed), after the usual
// teleport checks. False when refused.
func teleport(p *game.Player, destination game.Location, onArrival func()) bool {
	if p == nil {
		return false
	}
	if !game.CheckTeleportReqs(p, destination, teleportWildernessCap, "") {
		return false
	}
	game.ConfirmTeleport(p, destination, func(*game.Item) {
		game.Teleport(p, destination, game.TeleportTypeNormal, onArrival, nil)
	}, teleportWildernessCap, game.TeleportConfirmOptions{})
	return true
}

// teleport is Common.teleport on the state, onArrival
// optional.
func (s *state) teleport(p *game.Player, destination game.Location, onArrival ...func()) bool {
	var arrival func()
	if len(onArrival) > 0 {
		arrival = onArrival[0]
	}
	return teleport(p, destination, arrival)
}

// todayFn is the UTC day source (tests override it).
var todayFn = func() string {
	return time.Now().UTC().Format("2006-01-02")
}

// dailyState reads the daily attribute in either stored form:
// the live map[string]any this package writes, or the
// JSON-reloaded form (counts as float64). It returns the day
// and a fresh counts copy.
func dailyState(p *game.Player) (string, map[string]int) {
	counts := map[string]int{}
	if p == nil {
		return "", counts
	}
	state, ok := p.GetAttribute(dailyAttr).(map[string]any)
	if !ok {
		return "", counts
	}
	day, _ := state["day"].(string)
	if raw, ok := state["counts"].(map[string]any); ok {
		for key, value := range raw {
			counts[key] = attrNumber(value)
		}
	}
	return day, counts
}

// attrNumber reads a JSON-shaped number attribute value.
func attrNumber(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	}
	return 0
}

// dailyUses is Common.dailyUses: today's uses of a daily
// allowance ("spellbook", "chinchompa", "grapple", "stamina").
func dailyUses(p *game.Player, key string) int {
	day, counts := dailyState(p)
	if day != todayFn() {
		return 0
	}
	return counts[key]
}

// useDaily is Common.useDaily: spend one of today's allowance
// and return the new count. The attribute is stored as plain
// JSON-shaped maps so it survives the persist clone.
func useDaily(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	day, counts := dailyState(p)
	if day != todayFn() {
		counts = map[string]int{}
	}
	counts[key]++
	stored := make(map[string]any, len(counts))
	for name, count := range counts {
		stored[name] = count
	}
	p.SetAttribute(dailyAttr, map[string]any{
		"day": todayFn(), "counts": stored,
	})
	return counts[key]
}

// later is Common.later on the shared state.
func later(owner *game.Player, ticks int, action func()) {
	shared.later(owner, ticks, action)
}

// itemName is Common.itemName: the item's cache name, "item"
// when unknown. The installed definitions answer first; the
// cape tables' verified names cover the no-definitions case.
func itemName(p *game.Player, id int) string {
	if p != nil {
		if name := p.ItemName(id); name != "" {
			return name
		}
	}
	if shared.defs != nil {
		if definition := shared.defs.GetItem(id); definition != nil && definition.Name != "" {
			return definition.Name
		}
	}
	if name, ok := capeItemNames[id]; ok {
		return name
	}
	return "item"
}

// objID is Common.objId over the installed definitions: an
// item id by gameval name, -1 when unknown or no definitions
// are installed (upstream throws; Go fails closed).
func objID(name string) int {
	if shared.defs == nil {
		return -1
	}
	id, ok, err := shared.defs.GetObjId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

// seqID is Common.seqId over the installed definitions.
func seqID(name string) int {
	if shared.defs == nil {
		return -1
	}
	id, ok, err := shared.defs.GetSeqId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

// capeItemNames are the rev-242 cache names of every item in
// the cape tables (verified with the ids above).
var capeItemNames = map[int]string{
	2412:  "Saradomin cape",
	2413:  "Guthix cape",
	2414:  "Zamorak cape",
	6570:  "Fire cape",
	9747:  "Attack cape",
	9748:  "Attack cape(t)",
	9749:  "Attack hood",
	9750:  "Strength cape",
	9751:  "Strength cape(t)",
	9752:  "Strength hood",
	9753:  "Defence cape",
	9754:  "Defence cape(t)",
	9755:  "Defence hood",
	9756:  "Ranging cape",
	9757:  "Ranging cape(t)",
	9758:  "Ranging hood",
	9759:  "Prayer cape",
	9760:  "Prayer cape(t)",
	9761:  "Prayer hood",
	9762:  "Magic cape",
	9763:  "Magic cape(t)",
	9764:  "Magic hood",
	9765:  "Runecraft cape",
	9766:  "Runecraft cape(t)",
	9767:  "Runecraft hood",
	9768:  "Hitpoints cape",
	9769:  "Hitpoints cape(t)",
	9770:  "Hitpoints hood",
	9771:  "Agility cape",
	9772:  "Agility cape(t)",
	9773:  "Agility hood",
	9774:  "Herblore cape",
	9775:  "Herblore cape(t)",
	9776:  "Herblore hood",
	9777:  "Thieving cape",
	9778:  "Thieving cape(t)",
	9779:  "Thieving hood",
	9780:  "Crafting cape",
	9781:  "Crafting cape(t)",
	9782:  "Crafting hood",
	9783:  "Fletching cape",
	9784:  "Fletching cape(t)",
	9785:  "Fletching hood",
	9786:  "Slayer cape",
	9787:  "Slayer cape(t)",
	9788:  "Slayer hood",
	9789:  "Construct. cape",
	9790:  "Construct. cape(t)",
	9791:  "Construct. hood",
	9792:  "Mining cape",
	9793:  "Mining cape(t)",
	9794:  "Mining hood",
	9795:  "Smithing cape",
	9796:  "Smithing cape(t)",
	9797:  "Smithing hood",
	9798:  "Fishing cape",
	9799:  "Fishing cape(t)",
	9800:  "Fishing hood",
	9801:  "Cooking cape",
	9802:  "Cooking cape(t)",
	9803:  "Cooking hood",
	9804:  "Firemaking cape",
	9805:  "Firemaking cape(t)",
	9806:  "Firemaking hood",
	9807:  "Woodcutting cape",
	9808:  "Woodcut. cape(t)",
	9809:  "Woodcutting hood",
	9810:  "Farming cape",
	9811:  "Farming cape(t)",
	9812:  "Farming hood",
	9948:  "Hunter cape",
	9949:  "Hunter cape(t)",
	9950:  "Hunter hood",
	10499: "Ava's accumulator",
	13124: "Ardougne cloak 4",
	13280: "Max cape",
	13281: "Max hood",
	13329: "Fire max cape",
	13330: "Fire max hood",
	13331: "Saradomin max cape",
	13332: "Saradomin max hood",
	13333: "Zamorak max cape",
	13334: "Zamorak max hood",
	13335: "Guthix max cape",
	13336: "Guthix max hood",
	13337: "Accumulator max cape",
	13338: "Accumulator max hood",
	13340: "Agility cape",
	13341: "Agility cape(t)",
	13342: "Max cape",
	20760: "Ardougne max cape",
	20764: "Ardougne max hood",
	21282: "Infernal max hood",
	21285: "Infernal max cape",
	21295: "Infernal cape",
	21776: "Imbued Saradomin max cape",
	21778: "Imbued Saradomin max hood",
	21780: "Imbued Zamorak max cape",
	21782: "Imbued Zamorak max hood",
	21784: "Imbued Guthix max cape",
	21786: "Imbued Guthix max hood",
	21791: "Imbued Saradomin cape",
	21793: "Imbued Guthix cape",
	21795: "Imbued Zamorak cape",
	21898: "Assembler max cape",
	21900: "Assembler max hood",
	22109: "Ava's assembler",
	22114: "Mythical cape",
	24133: "Infernal max cape (l)",
	24134: "Fire max cape (l)",
	24135: "Assembler max cape (l)",
	24222: "Ava's assembler (l)",
	24223: "Fire cape (l)",
	24224: "Infernal cape (l)",
	24232: "Imbued Saradomin max cape (l)",
	24233: "Imbued Zamorak max cape (l)",
	24234: "Imbued Guthix max cape (l)",
	24248: "Imbued Saradomin cape (l)",
	24249: "Imbued Guthix cape (l)",
	24250: "Imbued Zamorak cape (l)",
	24855: "Mythical max cape",
	24857: "Mythical max hood",
	27363: "Masori assembler max cape",
	27365: "Masori assembler max cape (l)",
	27366: "Masori assembler max hood",
	27374: "Masori assembler",
	27376: "Masori assembler (l)",
	28902: "Dizana's max cape",
	28904: "Dizana's max hood",
	28906: "Dizana's max cape (l)",
	28951: "Dizana's quiver",
	28955: "Blessed Dizana's quiver",
	28957: "Blessed Dizana's quiver (l)",
	31288: "Sailing cape",
	31290: "Sailing cape(t)",
	31292: "Sailing hood",
}
