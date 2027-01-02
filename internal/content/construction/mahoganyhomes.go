package construction

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	randv2 "math/rand/v2"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Mahogany Homes is the Go port of the upstream unit
// (MahoganyHomes.Construction.js, 540 lines): Amy in
// Falador, then Marlo (Varrock), Ellie (East Ardougne) and
// Angelo (Hosidius) give contracts at four tiers
// (Beginner, Novice, Adept, Expert: levels 1/20/50/70,
// planks, oak, teak, mahogany) for a random client's home
// in any of the four cities. A home's hotspot shows 1
// broken (Repair: a plank of the tier, or a steel bar for
// a sink, range or bath; repaired it shows 2), 3 old
// furniture (Remove), 4 an empty space (Build: the Wiki's
// planks per piece) and 5-8 the new piece in plain, oak,
// teak or mahogany wood; 0 is the home as it stands. The
// eight display varbits are shared by every home, so they
// carry the contract's states only while the player is in
// its home's area. Speaking to the client when the work
// is done gives the tier's experience and Carpenter
// points and a cup of tea (run energy to 100%). Amy's
// Rewards opens the reward shop (673).
//
// The homes come from the cache: each
// con_contract_<home>_hotspot<n> multiloc, the display
// varbit it reads (con_contract_hotspot_<n>_display), and
// its piece of furniture, named by its empty-space form
// (or its broken form for the pieces that are only ever
// repaired). ./data has the clients and the Wiki's planks
// per piece.
//
// Gaps (fail closed, no engine code invented):
//   - Experience is fractional in TS (22.5 per plank,
//     127.5 per repair, 500+ per contract) but Go's
//     AddExperience takes an int, so every grant is
//     truncated per grant (documented in grantMahoganyXP).
//   - The Carpenter's outfit bonus is NOT applied by
//     Slice D: CarpenterOutfit is Slice C1's unit
//     (carpenteroutfit.go); no cross-slice call is made.
//   - The shop's varp "if1" resolution failure is
//     tolerated (the shop still opens, the points varp is
//     skipped). The shop-open flag is cleared on logout;
//     there is no interface-closed hook in Go to clear it
//     sooner, so a click on child 6 of interface 673
//     while the flag stands is treated as a shop click.
//   - The completion message's green highlight
//     (@mes_hl_gre@, resolved by TS against the chatbox
//     transparency) has no Go equivalent; the message is
//     sent plain.
//   - The hammer sound on building (House.hammer) is
//     skipped: only the human_poh_build animation plays.
//     The remove sound (synth 2097/2098, 20 ticks late)
//     is sent through game.SendSound.

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

// Mahogany Homes attribute keys
// (MahoganyHomes.Construction.js CONTRACT_ATTRIBUTE etc.).
const (
	mahoganyContractAttribute  = "construction:contract"
	mahoganyLastTierAttribute  = "construction:contract-last-tier"
	mahoganyPointsAttribute    = "construction:carpenter-points"
	mahoganyCompletedAttribute = "construction:contracts-completed"
	mahoganyDiscussedAttribute = "construction:contract-discussed"
)

// mahoganyCompletedCap is the contracts-completed cap
// (MahoganyHomes.Construction.js COMPLETED_CAP = 30000).
const mahoganyCompletedCap = 30000

// Hotspot states (MahoganyHomes.Construction.js
// BROKEN = 1, REPAIRED = 2, OLD = 3, EMPTY = 4,
// BUILT = 5).
const (
	mahoganyBroken   = 1
	mahoganyRepaired = 2
	mahoganyOld      = 3
	mahoganyEmpty    = 4
	mahoganyBuilt    = 5
)

// mahoganySteelRepairXP is the steel-bar repair XP
// (MahoganyHomes.Construction.js STEEL_REPAIR_XP = 120).
const mahoganySteelRepairXP = 120.0

// mahoganyShopConfirm is the shop's Confirm button child
// (MahoganyHomes.Construction.js SHOP_CONFIRM = 6).
const mahoganyShopConfirm = 6

// mahoganyShopPricesInv is the inventory the shop's
// prices are sent as (MahoganyHomes.Construction.js
// PRICES_INV = 247).
const mahoganyShopPricesInv = 247

// mahoganyRemoveSounds are the remove synths
// (MahoganyHomes.Construction.js REMOVE_SOUNDS).
var mahoganyRemoveSounds = []int{2097, 2098}

// mahoganyTeaSound is the tea-drink synth
// (MahoganyHomes.Construction.js TEA_SOUND = 2401).
const mahoganyTeaSound = 2401

// ---------------------------------------------------------------------------
// Tiers
// ---------------------------------------------------------------------------

// mahoganyTier is one contract tier
// (MahoganyHomes.Construction.js TIERS). BuildXP,
// RepairXP and ContractXP are fractional in TS and are
// truncated per grant in Go (see grantMahoganyXP).
type mahoganyTier struct {
	Name         string
	Level        int
	PlankGame    string
	PlankDisplay string
	PlankID      int
	PlanksName   string
	BuildXP      float64
	RepairXP     float64
	ContractXP   float64
	Points       int
}

// mahoganyTiers are the four tiers in contract order.
// Plain "plank" has no gameval in the rev-242 cache, so
// the Beginner tier resolves by its "Plank" display name.
var mahoganyTiers = []mahoganyTier{
	{Name: "Beginner", Level: 1, PlankGame: "plank", PlankDisplay: "Plank", PlanksName: "planks", BuildXP: 22.5, RepairXP: 127.5, ContractXP: 500, Points: 2},
	{Name: "Novice", Level: 20, PlankGame: "plank_oak", PlankDisplay: "Oak plank", PlanksName: "oak planks", BuildXP: 48, RepairXP: 160, ContractXP: 1250, Points: 3},
	{Name: "Adept", Level: 50, PlankGame: "plank_teak", PlankDisplay: "Teak plank", PlanksName: "teak planks", BuildXP: 72, RepairXP: 190, ContractXP: 2250, Points: 4},
	{Name: "Expert", Level: 70, PlankGame: "plank_mahogany", PlankDisplay: "Mahogany plank", PlanksName: "mahogany planks", BuildXP: 112, RepairXP: 240, ContractXP: 2750, Points: 5},
}

// mahoganySteelBarID is the steel bar's item id, resolved
// at register.
var mahoganySteelBarID int

// ---------------------------------------------------------------------------
// Homes (built from the cache at register)
// ---------------------------------------------------------------------------

// mahoganyHome is one client's home
// (MahoganyHomes.Construction.js HOMES entries).
type mahoganyHome struct {
	key      string
	city     string
	client   int
	area     [4]int
	hasArea  bool
	hotspots []*mahoganyHotspot
}

// mahoganyHotspot is one home hotspot
// (MahoganyHomes.Construction.js HOMES hotspots).
type mahoganyHotspot struct {
	index     int
	loc       int
	kind      string
	buildable bool
	planks    int
	repair    string
}

// mahoganyHomes are the homes in cache order.
var mahoganyHomes []*mahoganyHome

// mahoganyHomeByKey maps a home key to its home.
var mahoganyHomeByKey = map[string]*mahoganyHome{}

// mahoganyHotspotByLoc maps a hotspot loc id to its
// home + hotspot (MahoganyHomes.Construction.js
// HOTSPOT_BY_LOC).
var mahoganyHotspotByLoc = map[int]struct {
	home    *mahoganyHome
	hotspot *mahoganyHotspot
}{}

// mahoganyZoneHome maps a registered zone to its home.
var mahoganyZoneHome = map[*plugins.Zone]*mahoganyHome{}

// mahoganyHotspotLocPattern matches the cache hotspot
// loc names (MahoganyHomes.Construction.js HOMES).
var mahoganyHotspotLocPattern = regexp.MustCompile(`^con_contract_(.+)_hotspot(\d)$`)

// mahoganyKindPrefix strips a home/city prefix from a
// furniture kind name (MahoganyHomes.Construction.js
// HOMES).
var mahoganyKindPrefix = regexp.MustCompile(`^(varrock|falador|ardy|hosidius)_[a-z]+_`)

// mahoganyRandIntn picks a random index below n; tests
// replace it for deterministic assignments.
var mahoganyRandIntn = func(n int) int { return randv2.IntN(n) }

// buildMahoganyHomes builds the homes from the cache loc
// names (MahoganyHomes.Construction.js HOMES).
func (s *shared) buildMahoganyHomes() {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return
	}
	defs := plugin.tables.defs
	names, err := defs.GetLocNames()
	if err != nil {
		return
	}
	locIDs := make([]int, 0, len(names))
	for loc := range names {
		locIDs = append(locIDs, loc)
	}
	sort.Ints(locIDs)
	byKey := map[string]*mahoganyHome{}
	for _, loc := range locIDs {
		match := mahoganyHotspotLocPattern.FindStringSubmatch(names[loc])
		if match == nil {
			continue
		}
		obj := defs.GetObject(loc)
		var transforms []int
		if obj != nil {
			transforms = obj.Transforms
		}
		buildable := len(transforms) > 3 && transforms[3] > 0
		kindLoc := 0
		if buildable {
			if len(transforms) > 4 {
				kindLoc = transforms[4]
			}
		} else if len(transforms) > 1 {
			kindLoc = transforms[1]
		}
		kind := strings.TrimPrefix(names[kindLoc], "con_contract_")
		kind = strings.TrimSuffix(kind, "_empty")
		kind = strings.TrimSuffix(kind, "_broken")
		kind = mahoganyKindPrefix.ReplaceAllString(kind, "")
		homeKey := match[1]
		home, ok := byKey[homeKey]
		if !ok {
			client := 0
			if gameval, ok := mahoganyDoc.Clients[homeKey]; ok {
				if id, ok, err := defs.GetNpcId(gameval); err == nil && ok {
					client = id
				}
			}
			home = &mahoganyHome{
				key:    homeKey,
				city:   strings.Split(homeKey, "_")[0],
				client: client,
			}
			byKey[homeKey] = home
		}
		index, _ := strconv.Atoi(match[2])
		hotspot := &mahoganyHotspot{index: index, loc: loc, kind: kind, buildable: buildable}
		if buildable {
			if planks, ok := mahoganyDoc.Planks[kind]; ok {
				hotspot.planks = planks
			} else {
				hotspot.planks = 2
			}
		} else {
			hotspot.repair = "plank"
			for _, steel := range mahoganyDoc.SteelRepairs {
				if steel == kind {
					hotspot.repair = "steel bar"
					break
				}
			}
		}
		home.hotspots = append(home.hotspots, hotspot)
	}
	mahoganyHomes = nil
	mahoganyHomeByKey = map[string]*mahoganyHome{}
	mahoganyHotspotByLoc = map[int]struct {
		home    *mahoganyHome
		hotspot *mahoganyHotspot
	}{}
	for _, home := range byKey {
		if home.client <= 0 {
			continue
		}
		sort.Slice(home.hotspots, func(i, j int) bool {
			return home.hotspots[i].index < home.hotspots[j].index
		})
		if area, ok := mahoganyDoc.Areas[home.key]; ok {
			home.area = area
			home.hasArea = true
		}
		mahoganyHomes = append(mahoganyHomes, home)
		mahoganyHomeByKey[home.key] = home
		for _, hotspot := range home.hotspots {
			mahoganyHotspotByLoc[hotspot.loc] = struct {
				home    *mahoganyHome
				hotspot *mahoganyHotspot
			}{home, hotspot}
		}
	}
	sort.Slice(mahoganyHomes, func(i, j int) bool {
		return mahoganyHomes[i].key < mahoganyHomes[j].key
	})
}

// mahoganyClientName returns a home's client display name
// (MahoganyHomes.Construction.js clientName).
func mahoganyClientName(home *mahoganyHome) string {
	if home == nil {
		return "the client"
	}
	if plugin != nil && plugin.tables != nil && plugin.tables.defs != nil {
		if npc := plugin.tables.defs.GetNpc(home.client); npc != nil && npc.Name != "" {
			return npc.Name
		}
	}
	return "the client"
}

// mahoganyClientWord returns a home's client pronoun
// (MahoganyHomes.Construction.js clientWord).
func mahoganyClientWord(home *mahoganyHome) string {
	if mahoganyDoc.Pronouns[mahoganyClientName(home)] == "him" {
		return "his"
	}
	return "her"
}

// ---------------------------------------------------------------------------
// Contracts (persisted in the "construction:contract"
// attribute)
// ---------------------------------------------------------------------------

// mahoganyContract is one active contract: the home key,
// the tier index, and the hotspot states by index
// (MahoganyHomes.Construction.js contractOf: { home,
// tier, states }).
type mahoganyContract struct {
	home   string
	tier   int
	states map[int]int
}

// contractOf returns the player's active contract, or nil
// (MahoganyHomes.Construction.js contractOf).
func contractOf(p *game.Player) *mahoganyContract {
	if p == nil {
		return nil
	}
	raw, _ := p.GetAttribute(mahoganyContractAttribute).(map[string]any)
	if raw == nil {
		return nil
	}
	home, _ := raw["home"].(string)
	if home == "" {
		return nil
	}
	contract := &mahoganyContract{
		home:   home,
		tier:   numInt(raw["tier"]),
		states: map[int]int{},
	}
	if states, ok := raw["states"].(map[string]any); ok {
		for key, value := range states {
			if index, err := strconv.Atoi(key); err == nil {
				if state := numInt(value); state != 0 {
					contract.states[index] = state
				}
			}
		}
	}
	return contract
}

// setContract stores the player's contract (nil clears
// it) and resends the hotspot varbits
// (MahoganyHomes.Construction.js setContract).
func (s *shared) setContract(p *game.Player, contract *mahoganyContract) {
	if p == nil {
		return
	}
	if contract == nil {
		p.SetAttribute(mahoganyContractAttribute, nil)
	} else {
		states := map[string]any{}
		for index, state := range contract.states {
			states[strconv.Itoa(index)] = state
		}
		p.SetAttribute(mahoganyContractAttribute, map[string]any{
			"home":   contract.home,
			"tier":   contract.tier,
			"states": states,
		})
	}
	s.sendHotspots(p)
}

// mahoganyRemaining counts a contract's unfinished work
// (MahoganyHomes.Construction.js remaining: BROKEN, OLD
// or EMPTY states).
func mahoganyRemaining(contract *mahoganyContract) int {
	if contract == nil {
		return 0
	}
	left := 0
	for _, state := range contract.states {
		if state == mahoganyBroken || state == mahoganyOld || state == mahoganyEmpty {
			left++
		}
	}
	return left
}

// grantMahoganyXP grants fractional TS experience as a
// truncated int (MahoganyHomes.Construction.js finishJob
// / reward: Go's AddExperience takes an int, so 22.5 per
// plank lands as 22, 127.5 per repair as 127, and a 500
// contract as 500; the Carpenter's outfit bonus is NOT
// applied here — CarpenterOutfit is Slice C1's unit).
func grantMahoganyXP(p *game.Player, xp float64) {
	if p == nil || xp <= 0 {
		return
	}
	whole := int(xp)
	if whole <= 0 {
		return
	}
	if skills := p.Skills(); skills != nil {
		skills.AddExperience(game.SkillConstruction, whole)
	}
}

// ---------------------------------------------------------------------------
// Hotspot display varbits
// ---------------------------------------------------------------------------

// mahoganyHotspotVarbits are the eight shared display
// varbits (MahoganyHomes.Construction.js HOTSPOT_VARBITS:
// con_contract_hotspot_<n>_display), resolved at
// register; 0 means unresolved.
var mahoganyHotspotVarbits [8]int

// mahoganyDiscussedVarbit is the discussed varbit
// (MahoganyHomes.Construction.js DISCUSSED_VARBIT:
// con_contract_discussed), resolved at register.
var mahoganyDiscussedVarbit int

// mahoganyChatboxTransparencyVarbit is the chatbox
// transparency varbit (MahoganyHomes.Construction.js
// CHATBOX_TRANSPARENCY), resolved at register.
var mahoganyChatboxTransparencyVarbit int

// mahoganyInside is the homes each player is standing in
// (MahoganyHomes.Construction.js insideHomes).
var mahoganyInside = map[*game.Player]map[string]bool{}

// mahoganyFinished is the contract just rewarded, per
// player (MahoganyHomes.Construction.js finished: live
// keeps showing its finished home until they leave it).
var mahoganyFinished = map[*game.Player]*mahoganyContract{}

// mahoganyShownStates returns the states the shared
// display varbits carry: the contract's (or the one just
// finished), in its home only
// (MahoganyHomes.Construction.js shownStates).
func mahoganyShownStates(p *game.Player) map[int]int {
	contract := contractOf(p)
	if contract == nil {
		contract = mahoganyFinished[p]
	}
	if contract == nil {
		return nil
	}
	if !mahoganyInside[p][contract.home] {
		return nil
	}
	return contract.states
}

// sendHotspots syncs the eight display varbits and the
// discussed varbit (MahoganyHomes.Construction.js
// sendHotspots).
func (s *shared) sendHotspots(p *game.Player) {
	if p == nil {
		return
	}
	states := mahoganyShownStates(p)
	for index, varbit := range mahoganyHotspotVarbits {
		if varbit <= 0 {
			continue
		}
		state := 0
		if states != nil {
			state = states[index+1]
		}
		sendVarbit(p, varbit, state)
	}
	if mahoganyDiscussedVarbit > 0 {
		value := 0
		if discussed, _ := p.GetAttribute(mahoganyDiscussedAttribute).(bool); discussed {
			value = 1
		}
		sendVarbit(p, mahoganyDiscussedVarbit, value)
	}
}

// mahoganyEnterHome records a player entering a home's
// area (MahoganyHomes.Construction.js enterHome).
func (s *shared) mahoganyEnterHome(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	home := mahoganyZoneHome[event.Zone]
	if home == nil {
		return
	}
	inside := mahoganyInside[event.Player]
	if inside == nil {
		inside = map[string]bool{}
		mahoganyInside[event.Player] = inside
	}
	inside[home.key] = true
	s.sendHotspots(event.Player)
}

// mahoganyLeaveHome records a player leaving a home's
// area (MahoganyHomes.Construction.js leaveHome).
func (s *shared) mahoganyLeaveHome(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	home := mahoganyZoneHome[event.Zone]
	if home == nil {
		return
	}
	delete(mahoganyInside[event.Player], home.key)
	if finished := mahoganyFinished[event.Player]; finished != nil && finished.home == home.key {
		delete(mahoganyFinished, event.Player)
	}
	s.sendHotspots(event.Player)
}

// ---------------------------------------------------------------------------
// Dialogue
// ---------------------------------------------------------------------------

// mahoganyChatStep is one step of a Mahogany Homes
// conversation (MahoganyHomes.Construction.js chat:
// { npc } / { player } lines, { run } steps that act
// when the line before is continued, and { open } steps
// that act last and leave the chatbox to whatever they
// open).
type mahoganyChatStep struct {
	npc    string
	player string
	run    func()
	open   func()
}

// mahoganyChat plays a conversation with an NPC
// (MahoganyHomes.Construction.js chat). Run steps advance
// the chain after acting, as in TS; open steps act last.
func (s *shared) mahoganyChat(p *game.Player, npcID int, steps []mahoganyChatStep) {
	if p == nil {
		return
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	for index, step := range steps {
		switch {
		case step.run != nil:
			run := step.run
			builder.Add(game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				run()
				dm.Advance()
			})))
		case step.open != nil:
			builder.Add(game.NewActionDialogue(index, game.DialogueActionFunc(step.open)))
		case step.player != "":
			builder.Add(game.NewPlayerDialogue(index, step.player))
		default:
			builder.Add(game.NewNpcDialogue(index, npcID, step.npc))
		}
	}
	dm.StartDialogues(builder)
}

// mahoganySay plays a single NPC line (the
// MahoganyHomes.Construction.js say helper with no
// following step).
func (s *shared) mahoganySay(p *game.Player, npcID int, line string) {
	s.mahoganyChat(p, npcID, []mahoganyChatStep{{npc: line}})
}

// ---------------------------------------------------------------------------
// Contractors (Amy, Marlo, Ellie, Angelo)
// ---------------------------------------------------------------------------

// mahoganyAmyIDs are Amy's NPC ids
// (MahoganyHomes.Construction.js AMY: con_contractor,
// con_contractor_1op, con_contractor_3op), resolved at
// register.
var mahoganyAmyIDs = map[int]bool{}

// mahoganyContractorNames are the contractor display
// names (MahoganyHomes.Construction.js
// onNpcsInteraction ["Amy", "Marlo", "Ellie", "Angelo"]).
var mahoganyContractorNames = []string{"Amy", "Marlo", "Ellie", "Angelo"}

// mahoganyDiscussed reports whether the player has had
// Amy's introduction (MahoganyHomes.Construction.js
// DISCUSSED_ATTRIBUTE).
func mahoganyDiscussed(p *game.Player) bool {
	if p == nil {
		return false
	}
	discussed, _ := p.GetAttribute(mahoganyDiscussedAttribute).(bool)
	return discussed
}

// mahoganyIsAmy reports whether an NPC id is one of
// Amy's forms.
func mahoganyIsAmy(npcID int) bool {
	return mahoganyAmyIDs[npcID]
}

// mahoganyOwnsHouse reports whether the player owns a
// house (MahoganyHomes.Construction.js chooseTier /
// assign: House.houseStateFor(player).owned). The Go
// save's "owned" flag is the same state.
func mahoganyOwnsHouse(p *game.Player) bool {
	save := houseSaveFor(p)
	if save == nil {
		return false
	}
	owned, _ := save["owned"].(bool)
	return owned
}

// talkToContractor handles a contractor's Talk-to
// (MahoganyHomes.Construction.js talkToContractor: a
// first Talk-to is Amy's introduction — or, for the
// other contractors, a pointer to Amy; later Talk-tos
// offer contracts).
func (s *shared) talkToContractor(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	npcID := event.NpcID
	if !mahoganyDiscussed(p) {
		otherID := 0
		if event.NPC != nil {
			otherID = event.NPC.ContentID()
		}
		if !mahoganyIsAmy(npcID) && !mahoganyIsAmy(otherID) {
			s.mahoganySay(p, npcID, "You'll want to speak to Amy in Falador first. She runs Mahogany Homes.")
			return true
		}
		s.mahoganyIntroduction(p, npcID)
		return true
	}
	s.chooseTier(p, npcID)
	return true
}

// mahoganyIntroduction plays Amy's introduction
// (MahoganyHomes.Construction.js introduction: rsprox
// captures of Amy's Talk-to on a new account).
func (s *shared) mahoganyIntroduction(p *game.Player, npcID int) {
	s.mahoganyChat(p, npcID, []mahoganyChatStep{
		{npc: "Hey I'm Amy, how may I help you?"},
		{player: "What do you do here?"},
		{npc: "I'm the founder of Mahogany Homes, Gielinor's first Construction company!"},
		{npc: "We've currently got branches in Falador, Varrock, Hosidius and Ardougne."},
		{player: "So people contact you for help with their homes?"},
		{npc: "Yep! They'll get in contact if they want assistance, whether it's fixing parts of their house or requesting nicer furniture, and then we will go and help them out."},
		{player: "That sounds quite enjoyable and satisfying to do, are you hiring at all?"},
		{npc: "If you have the supplies, I can tell you where one of our clients is that needs some work doing."},
		{npc: "I'll keep track of the work you do as well and give you some points for our company reward shop."},
		{npc: "Also there are assistants in Varrock, Ardougne, and Hosidius that can give you work, if Falador is inconvienent for you."},
		{npc: "The clients that I would offer you to go help could be in any of those cities, it might be a bit of a journey to get there!"},
		{open: func() {
			p.SetAttribute(mahoganyDiscussedAttribute, true)
			s.sendHotspots(p)
			s.servantMenu(p, "Select an option",
				"I'd like a construction contract.", func() { s.askForContract(p, npcID) },
				"Thanks for the information.", func() {})
		}},
	})
}

// askForContract opens the tier choice
// (MahoganyHomes.Construction.js askForContract).
func (s *shared) askForContract(p *game.Player, npcID int) {
	s.mahoganyChat(p, npcID, []mahoganyChatStep{
		{player: "I'd like a construction contract."},
		{npc: "What kind of contract would you like?"},
		{open: func() { s.chooseTier(p, npcID) }},
	})
}

// contractOption handles a contractor's Contract option
// (MahoganyHomes.Construction.js contractOption).
func (s *shared) contractOption(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !mahoganyDiscussed(event.Player) {
		return s.talkToContractor(event)
	}
	s.chooseTier(event.Player, event.NpcID)
	return true
}

// lastTier handles a contractor's Last-tier contract
// option (MahoganyHomes.Construction.js lastTier: the
// last tier's contract again, or a reminder when work
// is unfinished).
func (s *shared) lastTier(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !mahoganyDiscussed(p) {
		return s.talkToContractor(event)
	}
	if contractOf(p) != nil {
		s.remind(p, event.NpcID)
		return true
	}
	tier := numInt(p.GetAttribute(mahoganyLastTierAttribute))
	if p.GetAttribute(mahoganyLastTierAttribute) == nil {
		s.chooseTier(p, event.NpcID)
		return true
	}
	s.assign(p, event.NpcID, tier)
	return true
}

// remind repeats the current contract
// (MahoganyHomes.Construction.js remind: rsprox captures
// of the Last-tier contract with work unfinished).
func (s *shared) remind(p *game.Player, npcID int) {
	contract := contractOf(p)
	if contract == nil {
		return
	}
	home := mahoganyHomeByKey[contract.home]
	tier := mahoganyTiers[contract.tier]
	s.mahoganyChat(p, npcID, []mahoganyChatStep{
		{player: "What's my current construction contract?"},
		{npc: "You're currently on " + mahoganyArticle(tier.Name) + " <col=ff0000>" + tier.Name + " Contract</col>. Go see " + mahoganyDoc.Descriptions[mahoganyClientName(home)] + ". You can get another job once you have furnished " + mahoganyClientWord(home) + " home."},
	})
}

// mahoganyArticle returns "a" or "an" for a word
// (MahoganyHomes.Construction.js article).
func mahoganyArticle(word string) string {
	if word == "" {
		return "a"
	}
	switch strings.ToLower(word[:1]) {
	case "a", "e", "i", "o", "u":
		return "an"
	default:
		return "a"
	}
}

// chooseTier offers the tier menu
// (MahoganyHomes.Construction.js chooseTier: every tier
// is offered, struck through above the player's level,
// "I'll pass actually." last).
func (s *shared) chooseTier(p *game.Player, npcID int) {
	if p == nil {
		return
	}
	if contractOf(p) != nil {
		s.remind(p, npcID)
		return
	}
	if !mahoganyOwnsHouse(p) {
		s.mahoganySay(p, npcID, "You'll need a house of your own before we can give you work.")
		return
	}
	level := 0
	if skills := p.Skills(); skills != nil {
		level = skills.CurrentLevel(game.SkillConstruction)
	}
	pairs := make([]any, 0, 2*len(mahoganyTiers)+2)
	for index, tier := range mahoganyTiers {
		label := tier.Name + " Contract"
		if tier.Level > 1 {
			label += " (Requires " + strconv.Itoa(tier.Level) + " Construction)"
		}
		if level < tier.Level {
			label = "<str>" + label
		}
		i := index
		pairs = append(pairs, label, func() { s.pickTier(p, npcID, i) })
	}
	pairs = append(pairs, "I'll pass actually.", func() {})
	s.servantMenu(p, "Select an option", pairs...)
}

// pickTier asks for a tier's contract
// (MahoganyHomes.Construction.js pickTier).
func (s *shared) pickTier(p *game.Player, npcID int, tierIndex int) {
	if tierIndex < 0 || tierIndex >= len(mahoganyTiers) {
		return
	}
	tier := mahoganyTiers[tierIndex]
	s.mahoganyChat(p, npcID, []mahoganyChatStep{
		{player: "Could I have " + mahoganyArticle(tier.Name) + " " + strings.ToLower(tier.Name) + " contract please?"},
		{open: func() { s.assign(p, npcID, tierIndex) }},
	})
}

// assign gives the player a contract: a random home and
// one of its tier-specific work orders; it never replaces
// a saved contract (MahoganyHomes.Construction.js
// assign).
func (s *shared) assign(p *game.Player, npcID int, tierIndex int) {
	if p == nil || tierIndex < 0 || tierIndex >= len(mahoganyTiers) {
		return
	}
	if contractOf(p) != nil || !mahoganyOwnsHouse(p) {
		s.chooseTier(p, npcID)
		return
	}
	tier := mahoganyTiers[tierIndex]
	level := 0
	if skills := p.Skills(); skills != nil {
		level = skills.CurrentLevel(game.SkillConstruction)
	}
	if level < tier.Level {
		s.mahoganySay(p, npcID, "You'll need a Construction level of "+strconv.Itoa(tier.Level)+" for "+strings.ToLower(tier.Name)+" contracts.")
		return
	}
	if len(mahoganyHomes) == 0 {
		return
	}
	home := mahoganyHomes[mahoganyRandIntn(len(mahoganyHomes))]
	layouts := layoutsData[mahoganyClientName(home)][tierIndex]
	if len(layouts) == 0 {
		return
	}
	layout := layouts[mahoganyRandIntn(len(layouts))]
	states := map[int]int{}
	for _, hotspot := range home.hotspots {
		if hotspot.index-1 < 0 || hotspot.index-1 >= len(layout) {
			continue
		}
		state, err := strconv.Atoi(string(layout[hotspot.index-1]))
		if err != nil || state == 0 {
			continue
		}
		states[hotspot.index] = state
	}
	p.SetAttribute(mahoganyLastTierAttribute, tierIndex)
	delete(mahoganyFinished, p)
	s.setContract(p, &mahoganyContract{home: home.key, tier: tierIndex, states: states})
	// rsprox captures: the job as a game message, then the
	// contractor's line, in the same tick.
	where := mahoganyDoc.Descriptions[mahoganyClientName(home)]
	p.SendMessage("<col=ff0000>" + tier.Name + " Contract</col>: Go see " + where + ".")
	s.mahoganyChat(p, npcID, []mahoganyChatStep{
		{npc: "Please could you go see " + where + " for us? You can get another job once you have furnished " + mahoganyClientWord(home) + " home."},
	})
}

// ---------------------------------------------------------------------------
// Hotspots (Repair / Remove / Build)
// ---------------------------------------------------------------------------

// mahoganyBuildSeq is the build animation
// (House.Construction.js BUILD_ANIMATION:
// human_poh_build), resolved at register.
var mahoganyBuildSeq int

// mahoganyRemoveSeq is the remove animation
// (MahoganyHomes.Construction.js REMOVE:
// human_throw_away), resolved at register.
var mahoganyRemoveSeq int

// mahoganyDrinkSeq is the tea-drink animation
// (MahoganyHomes.Construction.js DRINK: human_eat),
// resolved at register.
var mahoganyDrinkSeq int

// hasMahoganyTools reports whether the player carries or
// wields a hammer and a saw
// (MahoganyHomes.Construction.js hasTools: House.hasHammer
// and House.hasSaw take the tools carried or wielded).
func (s *shared) hasMahoganyTools(p *game.Player) bool {
	if p == nil || plugin == nil || plugin.tables == nil {
		return false
	}
	return mahoganyHasTool(p, plugin.tables.Hammers) && mahoganyHasTool(p, plugin.tables.Saws)
}

// mahoganyHasTool reports whether any of the ids is in
// the inventory or worn.
func mahoganyHasTool(p *game.Player, ids []int) bool {
	inv := p.Inventory()
	equipment := p.Equipment()
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if inv != nil && inv.Contains(id) {
			return true
		}
		if equipment != nil && equipment.Contains(id) {
			return true
		}
	}
	return false
}

// storedMahoganyAmount answers how much of a material
// the player's carried storage holds, through the
// "storage:amount" event (House.Construction.js
// storedAmount: the plank sack answers; unanswered it
// reads 0).
func (s *shared) storedMahoganyAmount(p *game.Player, itemID int) int {
	if s == nil || s.api == nil || p == nil {
		return 0
	}
	req := &StorageAmountRequest{Player: p, ItemID: itemID}
	s.api.EmitCustomEvent("storage:amount", req)
	if req.Amount < 0 {
		return 0
	}
	return req.Amount
}

// takeMahoganyMaterials takes materials for a job: the
// inventory first, then the plank sack, and lets
// listeners lower the taken amounts
// (MahoganyHomes.Construction.js take, via
// House.useMaterials: inventory, then storage, then the
// "construction:materials" event). It reports whether
// the full amount was available.
func (s *shared) takeMahoganyMaterials(p *game.Player, itemID, amount int) bool {
	if p == nil || amount <= 0 {
		return false
	}
	inv := p.Inventory()
	have := 0
	if inv != nil {
		have = inv.GetAmount(itemID)
	}
	if have+s.storedMahoganyAmount(p, itemID) < amount {
		return false
	}
	fromInv := amount
	if fromInv > have {
		fromInv = have
	}
	if fromInv > 0 && inv != nil {
		inv.Delete(itemID, fromInv)
		inv.RefreshItems()
	}
	rest := amount - fromInv
	if rest > 0 && s != nil && s.api != nil {
		req := &StorageTakeRequest{Player: p, ItemID: itemID, Amount: rest}
		s.api.EmitCustomEvent("storage:take", req)
	}
	if s != nil && s.api != nil {
		s.api.EmitCustomEvent("construction:materials", &MaterialsRequest{
			Player:    p,
			Buildable: nil,
			Materials: [][2]int{{itemID, amount}},
		})
	}
	return true
}

// mahoganyHammer plays the build animation
// (MahoganyHomes.Construction.js hotspotOption's
// House.hammer: the human_poh_build animation; the
// hammer sound has no Go seam here — see the file
// header).
func mahoganyHammer(p *game.Player) {
	if p == nil || mahoganyBuildSeq <= 0 {
		return
	}
	p.PerformAnimation(mahoganyBuildSeq, 0)
}

// hotspotOption handles a contract-home hotspot click
// (MahoganyHomes.Construction.js hotspotOption: the
// house contract hotspots — Repair (op3), Remove (op2),
// Build (op4)). It returns false when the clicked
// object is not a contract hotspot.
func (s *shared) hotspotOption(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	found, ok := mahoganyHotspotByLoc[event.ObjectID]
	if !ok {
		return false
	}
	p := event.Player
	home, hotspot := found.home, found.hotspot
	contract := contractOf(p)
	state := 0
	if contract != nil && contract.home == home.key {
		state = contract.states[hotspot.index]
	}
	if contract == nil || contract.home != home.key ||
		(state != mahoganyBroken && state != mahoganyOld && state != mahoganyEmpty) {
		p.SendMessage("I'd better leave this alone right now.")
		return true
	}
	tier := mahoganyTiers[contract.tier]
	if !s.hasMahoganyTools(p) {
		p.SendMessage("You need a hammer and a saw to do that.")
		return true
	}
	switch state {
	case mahoganyOld:
		// rsprox captures (recording 1863):
		// human_throw_away with synth 2097 or 2098,
		// 20 client ticks late.
		if mahoganyRemoveSeq > 0 {
			p.PerformAnimation(mahoganyRemoveSeq, 0)
		}
		if len(mahoganyRemoveSounds) > 0 {
			sound := mahoganyRemoveSounds[mahoganyRandIntn(len(mahoganyRemoveSounds))]
			game.SendSound(p, game.NewSound(sound, 0, 20, 0))
		}
		s.finishJob(p, contract, hotspot, mahoganyEmpty, 0)
		return true
	case mahoganyBroken:
		material := tier.PlankID
		if hotspot.repair == "steel bar" {
			material = mahoganySteelBarID
		}
		if !s.takeMahoganyMaterials(p, material, 1) {
			if material == mahoganySteelBarID {
				p.SendMessage("You need a steel bar to repair that.")
			} else {
				p.SendMessage("You need a " + strings.TrimSuffix(tier.PlanksName, "s") + " to repair that.")
			}
			return true
		}
		mahoganyHammer(p)
		xp := tier.RepairXP
		if material == mahoganySteelBarID {
			xp = mahoganySteelRepairXP
		}
		s.finishJob(p, contract, hotspot, mahoganyRepaired, xp)
		return true
	default: // mahoganyEmpty: build.
		level := 0
		if skills := p.Skills(); skills != nil {
			level = skills.CurrentLevel(game.SkillConstruction)
		}
		if level < tier.Level {
			p.SendMessage("You need a Construction level of " + strconv.Itoa(tier.Level) + " to build that.")
			return true
		}
		if !s.takeMahoganyMaterials(p, tier.PlankID, hotspot.planks) {
			p.SendMessage("You need " + strconv.Itoa(hotspot.planks) + " " + tier.PlanksName + " to build that.")
			return true
		}
		mahoganyHammer(p)
		s.finishJob(p, contract, hotspot, mahoganyBuilt+contract.tier, float64(hotspot.planks)*tier.BuildXP)
		return true
	}
}

// finishJob records one hotspot's new state, grants its
// experience, and — when the work is done — tells the
// player to see the client for the reward
// (MahoganyHomes.Construction.js finishJob).
func (s *shared) finishJob(p *game.Player, contract *mahoganyContract, hotspot *mahoganyHotspot, state int, xp float64) {
	if p == nil || contract == nil || hotspot == nil {
		return
	}
	contract.states[hotspot.index] = state
	s.setContract(p, contract)
	if xp > 0 {
		grantMahoganyXP(p, xp)
	}
	if mahoganyRemaining(contract) > 0 {
		return
	}
	home := mahoganyHomeByKey[contract.home]
	client := mahoganyClientName(home)
	pronoun := mahoganyDoc.Pronouns[client]
	if pronoun == "" {
		pronoun = "them"
	}
	p.SendMessage(client + " seems happy with your work. Talk to " + pronoun + " for your reward.")
}

// ---------------------------------------------------------------------------
// Clients (talk, worklist, reward, tea)
// ---------------------------------------------------------------------------

// talkToClient handles a client's Talk-to
// (MahoganyHomes.Construction.js talkToClient: the
// client lists only unfinished work, in hotspot order,
// also after removing furniture; with the work done the
// reward lands as the player's line is continued, the
// tea as theirs is).
func (s *shared) talkToClient(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	npcID := event.NpcID
	var home *mahoganyHome
	for _, candidate := range mahoganyHomes {
		if candidate.client == npcID {
			home = candidate
			break
		}
	}
	if home == nil && event.NPC != nil {
		for _, candidate := range mahoganyHomes {
			if candidate.client == event.NPC.ContentID() {
				home = candidate
				break
			}
		}
	}
	if home == nil {
		return false
	}
	contract := contractOf(p)
	if contract == nil || contract.home != home.key {
		s.mahoganySay(p, npcID, "Hello there. Mahogany Homes looks after my house, you know.")
		return true
	}
	if mahoganyRemaining(contract) > 0 {
		s.describeWork(p, npcID, home, contract)
		return true
	}
	s.mahoganyChat(p, npcID, []mahoganyChatStep{
		{player: "I've finished with the work you wanted."},
		{run: func() { s.reward(p, contract) }},
		{npc: "Thank you so much! Would you like a cup of tea before you go?"},
		{player: "Yes, I'd love a cuppa."},
		{run: func() { s.drinkTea(p) }},
	})
	return true
}

// describeWork lists the unfinished work, grouped by
// repair/build and kind, in hotspot order
// (MahoganyHomes.Construction.js describeWork).
func (s *shared) describeWork(p *game.Player, npcID int, home *mahoganyHome, contract *mahoganyContract) {
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewPlayerDialogue(0, "Hey, I'm your contractor from Mahogany Homes, what did you want done?"))
	type workEntry struct {
		hotspot *mahoganyHotspot
		state   int
		count   int
	}
	var order []string
	work := map[string]*workEntry{}
	for _, hotspot := range home.hotspots {
		state := contract.states[hotspot.index]
		if state != mahoganyBroken && state != mahoganyOld && state != mahoganyEmpty {
			continue
		}
		kind := "build"
		if state == mahoganyBroken {
			kind = "repair"
		}
		key := kind + ":" + hotspot.kind
		entry, ok := work[key]
		if !ok {
			entry = &workEntry{hotspot: hotspot, state: state}
			work[key] = entry
			order = append(order, key)
		}
		entry.count++
	}
	index := 1
	for _, key := range order {
		entry := work[key]
		var line string
		if entry.state == mahoganyBroken {
			name := worklistData.Repairs[entry.hotspot.kind]
			if name == "" {
				name = s.mahoganyBrokenName(entry.hotspot)
			}
			line = "I'd like my " + name + " fixed."
		} else {
			names := worklistData.Furniture[entry.hotspot.kind]
			wood := ""
			if contract.tier >= 0 && contract.tier < len(worklistData.Woods) {
				wood = worklistData.Woods[contract.tier]
			}
			quantity := strconv.Itoa(entry.count)
			if entry.count == 1 {
				quantity = "a"
			} else if entry.count == 2 {
				quantity = "two"
			}
			name := names[1]
			if entry.count == 1 {
				name = names[0]
				line = "I'd like " + mahoganyArticle(wood) + " " + wood + " " + name + " built."
			} else {
				line = "I'd like " + quantity + " " + wood + " " + name + " built."
			}
		}
		builder.Add(game.NewNpcDialogue(index, npcID, line))
		index++
	}
	dm := p.GetDialogueManager()
	if dm != nil {
		dm.StartDialogues(builder)
	}
}

// mahoganyBrokenName names a broken repairable piece from
// the cache (MahoganyHomes.Construction.js describeWork:
// the broken form's name without its "broken " prefix,
// lowercased).
func (s *shared) mahoganyBrokenName(hotspot *mahoganyHotspot) string {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return hotspot.kind
	}
	obj := plugin.tables.defs.GetObject(hotspot.loc)
	if obj == nil || len(obj.Transforms) <= mahoganyBroken {
		return hotspot.kind
	}
	broken := plugin.tables.defs.GetObject(obj.Transforms[mahoganyBroken])
	if broken == nil || broken.Name == "" {
		return hotspot.kind
	}
	return strings.ToLower(strings.TrimPrefix(broken.Name, "broken "))
}

// reward pays a finished contract: the tier's Carpenter
// points (through the "minigame:points" event — the
// award's points may be adjusted by the listener), the
// completion totals, and the tier's experience
// (MahoganyHomes.Construction.js reward).
func (s *shared) reward(p *game.Player, contract *mahoganyContract) {
	if p == nil || contract == nil {
		return
	}
	current := contractOf(p)
	if current == nil || current.home != contract.home || current.tier != contract.tier {
		return
	}
	tier := mahoganyTiers[contract.tier]
	award := map[string]any{"player": p, "minigame": "mahogany-homes", "points": tier.Points}
	if s != nil && s.api != nil {
		s.api.EmitCustomEvent("minigame:points", award)
	}
	points := numInt(p.GetAttribute(mahoganyPointsAttribute)) + numInt(award["points"])
	completed := numInt(p.GetAttribute(mahoganyCompletedAttribute)) + 1
	if completed > mahoganyCompletedCap {
		completed = mahoganyCompletedCap
	}
	p.SetAttribute(mahoganyPointsAttribute, points)
	// Phase 245: lifetime points earned counts the
	// credited award only; shop spending counts nothing.
	if credited := numInt(award["points"]); credited > 0 {
		p.SetAttribute(mahoganyPointsEarnedAttribute,
			numInt(p.GetAttribute(mahoganyPointsEarnedAttribute))+credited)
	}
	p.SetAttribute(mahoganyCompletedAttribute, completed)
	mahoganyFinished[p] = contract
	s.setContract(p, nil)
	contracts := "contracts"
	if completed == 1 {
		contracts = "contract"
	}
	p.SendMessage("You have completed <col=ef1020>" + formatCommas(completed) + "</col> " + contracts + " with a total of <col=ef1020>" + formatCommas(points) + "</col> points.")
	grantMahoganyXP(p, tier.ContractXP)
}

// formatCommas renders an int with thousands separators
// (MahoganyHomes.Construction.js reward: the totals use
// toLocaleString("en-US")).
func formatCommas(n int) string {
	if n < 0 {
		return "-" + formatCommas(-n)
	}
	digits := strconv.Itoa(n)
	if len(digits) <= 3 {
		return digits
	}
	var out []byte
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(c))
	}
	return string(out)
}

// drinkTea drinks the client's cup of tea
// (MahoganyHomes.Construction.js drinkTea: rsprox
// captures — the tea is drunk with human_eat and synth
// liquid (2401), and an overhead line; run energy to
// 100%).
func (s *shared) drinkTea(p *game.Player) {
	if p == nil {
		return
	}
	p.SendTypedMessage(protocol.ChatTypeSpam, "You drink the tea, you feel energized!", "")
	if mahoganyDrinkSeq > 0 {
		p.PerformAnimation(mahoganyDrinkSeq, 0)
	}
	p.ForceChat("Aaah, nothing like a nice cuppa tea!")
	game.SendSound(p, game.NewSound(mahoganyTeaSound, 0, 0, 0))
	p.SetRunEnergy(100)
}

// ---------------------------------------------------------------------------
// Reward shop (construction_contract_shop, 673)
// ---------------------------------------------------------------------------

// mahoganyReward is one reward-shop entry
// (MahoganyHomes.Construction.js REWARDS: enum 2645's
// order and the Wiki's prices).
type mahoganyReward struct {
	gameval string
	itemID  int
	cost    int
}

// mahoganyRewards are the shop entries in enum order.
var mahoganyRewards = []mahoganyReward{
	{gameval: "construction_hat", cost: 400},
	{gameval: "construction_shirt", cost: 800},
	{gameval: "construction_trousers", cost: 600},
	{gameval: "construction_boots", cost: 200},
	{gameval: "plank_sack", cost: 350},
	{gameval: "construction_supply_crate", cost: 25},
	{gameval: "wearable_saw", cost: 500},
	{gameval: "hosidius_blueprints", cost: 2000},
}

// mahoganyShopInterfaceID is the reward shop's interface
// (MahoganyHomes.Construction.js SHOP:
// construction_contract_shop = 673), resolved at register.
var mahoganyShopInterfaceID int

// mahoganyShopPriceObjID is the captured placeholder
// object the prices are sent as
// (MahoganyHomes.Construction.js PRICE_OBJ: burntfish1),
// resolved at register.
var mahoganyShopPriceObjID int

// mahoganyShopPointsVarp is the points varp
// (MahoganyHomes.Construction.js POINTS_VARP: if1),
// resolved at register; 0 means unresolved.
var mahoganyShopPointsVarp int

// mahoganyShopOpen tracks the players with the reward
// shop open (MahoganyHomes.Construction.js shopClick:
// only while Amy's shop is open).
var mahoganyShopOpen = map[*game.Player]bool{}

// mahoganyShopSender is the session's shop-send port.
type mahoganyShopSender interface {
	SendConfig(varp, value int)
	SendInventory(id, capacity int, slots []protocol.ItemSlot)
	SendInterface(id int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
}

// rewards opens the reward shop
// (MahoganyHomes.Construction.js rewards).
func (s *shared) rewards(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if mahoganyShopInterfaceID <= 0 || p.Session == nil {
		return false
	}
	sender, ok := p.Session.(mahoganyShopSender)
	if !ok {
		return false
	}
	points := numInt(p.GetAttribute(mahoganyPointsAttribute))
	if mahoganyShopPointsVarp > 0 {
		sender.SendConfig(mahoganyShopPointsVarp, points)
	}
	if mahoganyShopPriceObjID > 0 {
		slots := make([]protocol.ItemSlot, 0, len(mahoganyRewards))
		for i, reward := range mahoganyRewards {
			slots = append(slots, protocol.ItemSlot{Slot: i, ItemID: mahoganyShopPriceObjID, Quantity: reward.cost})
		}
		sender.SendInventory(mahoganyShopPricesInv, len(mahoganyRewards), slots)
	}
	sender.SendInterface(mahoganyShopInterfaceID)
	sender.SendInterfaceFlagsRange((mahoganyShopInterfaceID<<16)|mahoganyShopConfirm, 0, len(mahoganyRewards)-1, 1<<1)
	mahoganyShopOpen[p] = true
	return true
}

// shopClick handles a reward-shop click
// (MahoganyHomes.Construction.js shopClick).
func (s *shared) shopClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.GroupID != mahoganyShopInterfaceID {
		return
	}
	event.Handled = true
	p := event.Player
	if !mahoganyShopOpen[p] {
		return
	}
	if event.ChildID != mahoganyShopConfirm {
		return
	}
	if event.Slot < 0 || event.Slot >= len(mahoganyRewards) {
		return
	}
	reward := mahoganyRewards[event.Slot]
	if reward.itemID <= 0 {
		return
	}
	points := numInt(p.GetAttribute(mahoganyPointsAttribute))
	if points < reward.cost {
		p.SendMessage("You need " + strconv.Itoa(reward.cost) + " Carpenter points to claim that reward.")
		return
	}
	inv := p.Inventory()
	if inv == nil || inv.GetFreeSlots() == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p.SetAttribute(mahoganyPointsAttribute, points-reward.cost)
	before := inv.GetAmount(reward.itemID)
	inv.Adds(reward.itemID, 1)
	credited := inv.GetAmount(reward.itemID) - before
	if credited < 0 {
		credited = 0
	}
	if credited > 0 && s != nil && s.api != nil {
		s.api.EmitCustomEvent("collection-log:obtain", map[string]any{
			"player": p, "itemId": reward.itemID, "amount": credited,
		})
	}
	if mahoganyShopPointsVarp > 0 && p.Session != nil {
		if sender, ok := p.Session.(mahoganyShopSender); ok {
			sender.SendConfig(mahoganyShopPointsVarp, points-reward.cost)
		}
	}
}

// ---------------------------------------------------------------------------
// Supply crate
// ---------------------------------------------------------------------------

// mahoganyCrateEntry is one supply-crate roll
// (MahoganyHomes.Construction.js CRATE: the Wiki's table,
// Drop Rate Project).
type mahoganyCrateEntry struct {
	gameval string
	itemID  int
	amount  int
	weight  int
}

// mahoganyCrate are the crate rolls in table order.
var mahoganyCrate = []mahoganyCrateEntry{
	{gameval: "cloth", amount: 9, weight: 5},
	{gameval: "cloth", amount: 10, weight: 1},
	{gameval: "limestonebrick", amount: 9, weight: 5},
	{gameval: "limestonebrick", amount: 10, weight: 1},
	{gameval: "plank_mahogany", amount: 6, weight: 15},
	{gameval: "plank_mahogany", amount: 7, weight: 3},
	{gameval: "plank_oak", amount: 28, weight: 10},
	{gameval: "plank_oak", amount: 29, weight: 15},
	{gameval: "plank_oak", amount: 30, weight: 5},
	{gameval: "softclay", amount: 45, weight: 5},
	{gameval: "softclay", amount: 46, weight: 10},
	{gameval: "softclay", amount: 47, weight: 10},
	{gameval: "softclay", amount: 48, weight: 5},
	{gameval: "steel_bar", amount: 23, weight: 5},
	{gameval: "steel_bar", amount: 24, weight: 20},
	{gameval: "steel_bar", amount: 25, weight: 5},
	{gameval: "plank_teak", amount: 15, weight: 20},
	{gameval: "plank_teak", amount: 16, weight: 4},
}

// mahoganyCrateSupplyCrateID is the supply crate's item
// id, resolved at register.
var mahoganyCrateSupplyCrateID int

// mahoganyNoteIDSource is the optional note-id
// capability of an item-definition source
// (ItemDefinition.ts:245-247 getNoteId).
type mahoganyNoteIDSource interface {
	NoteID(id int) int
}

// mahoganyCrateRoll rolls one crate entry
// (MahoganyHomes.Construction.js openCrate's weighted
// roll).
func mahoganyCrateRoll() mahoganyCrateEntry {
	total := 0
	for _, entry := range mahoganyCrate {
		total += entry.weight
	}
	if total <= 0 || len(mahoganyCrate) == 0 {
		return mahoganyCrateEntry{}
	}
	roll := mahoganyRandIntn(total)
	for _, entry := range mahoganyCrate {
		roll -= entry.weight
		if roll < 0 {
			return entry
		}
	}
	return mahoganyCrate[0]
}

// openCrate opens a supply crate
// (MahoganyHomes.Construction.js openCrate: one roll of
// the table, noted).
func (s *shared) openCrate(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	entry := mahoganyCrateRoll()
	if entry.itemID <= 0 {
		return false
	}
	noted := -1
	if defs := p.ItemDefinitions(); defs != nil {
		if source, ok := defs.(mahoganyNoteIDSource); ok {
			noted = source.NoteID(entry.itemID)
		}
	}
	inv.Delete(event.ItemID, 1)
	if noted > 0 {
		inv.Adds(noted, entry.amount)
	} else {
		inv.Adds(entry.itemID, entry.amount)
	}
	inv.RefreshItems()
	return true
}

// ---------------------------------------------------------------------------
// Registration
// ---------------------------------------------------------------------------

// registerMahoganyHomes registers the Mahogany Homes
// unit: the contractors and clients, the hotspot clicks,
// the reward shop, the supply crate, the hotspot varbits
// on login, and the home-area zones.
//
// The registration contract is: this method does nothing
// but register on the given api. The coordinator wires it
// into register() at merge.
func (s *shared) registerMahoganyHomes(api *plugins.Api) {
	if api == nil {
		return
	}
	if plugin != nil && plugin.tables != nil {
		s.buildMahoganyHomes()
		s.resolveMahoganyIDs()
	}
	api.PersistAttribute(mahoganyContractAttribute, nil)
	api.PersistAttribute(mahoganyLastTierAttribute, nil)
	api.PersistAttribute(mahoganyPointsAttribute, 0)
	api.PersistAttribute(mahoganyCompletedAttribute, 0)
	api.PersistAttribute(mahoganyDiscussedAttribute, false)
	registerMahoganyScoreboard245(api)
	contractorActions := map[string]plugins.NpcInteractionHandler{
		"Talk-to":            s.talkToContractor,
		"Contract":           s.contractOption,
		"Last-tier contract": s.lastTier,
		"Rewards":            s.rewards,
	}
	for _, name := range mahoganyContractorNames {
		api.OnNpcInteraction(name, contractorActions)
	}
	clientNames := map[string]bool{}
	for _, home := range mahoganyHomes {
		name := mahoganyClientName(home)
		if name == "the client" || clientNames[name] {
			continue
		}
		clientNames[name] = true
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": s.talkToClient,
		})
	}
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		event.Handled = s.hotspotOption(event)
	})
	api.OnInterfaceActionClick(s.shopClick)
	api.OnItemActionNamed("Supply crate", map[string]plugins.ItemActionHandler{
		"Open": func(event *plugins.PluginItemActionEvent) bool { return s.openCrate(event) },
	}, nil)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			s.sendHotspots(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		delete(mahoganyInside, event.Player)
		delete(mahoganyFinished, event.Player)
		delete(mahoganyShopOpen, event.Player)
	})
	for zone := range mahoganyZoneHome {
		api.OnZoneEnter(zone, s.mahoganyEnterHome)
		api.OnZoneExit(zone, s.mahoganyLeaveHome)
	}
}

// resolveMahoganyIDs resolves the tier planks, the steel
// bar, the shop, the crate, the animations and the
// varbits (MahoganyHomes.Construction.js Ids.*).
func (s *shared) resolveMahoganyIDs() {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return
	}
	defs := plugin.tables.defs
	for i := range mahoganyTiers {
		mahoganyTiers[i].PlankID = resolveItemID(s.tables, mahoganyTiers[i].PlankGame, mahoganyTiers[i].PlankDisplay)
	}
	mahoganySteelBarID = resolveItemID(s.tables, "steel_bar", "Steel bar")
	for i := range mahoganyRewards {
		mahoganyRewards[i].itemID = resolveItemID(s.tables, mahoganyRewards[i].gameval, "")
	}
	for i := range mahoganyCrate {
		mahoganyCrate[i].itemID = resolveItemID(s.tables, mahoganyCrate[i].gameval, "")
	}
	mahoganyCrateSupplyCrateID = resolveItemID(s.tables, "construction_supply_crate", "Supply crate")
	if id, ok, err := defs.GetInterfaceId("construction_contract_shop"); err == nil && ok {
		mahoganyShopInterfaceID = id
	}
	mahoganyShopPriceObjID = resolveItemID(s.tables, "burntfish1", "")
	if id, ok, err := defs.GetVarpId("if1"); err == nil && ok {
		mahoganyShopPointsVarp = id
	}
	seqID := func(gameval string) int {
		id, ok, err := defs.GetSeqId(gameval)
		if err != nil || !ok {
			return 0
		}
		return id
	}
	mahoganyBuildSeq = seqID("human_poh_build")
	mahoganyRemoveSeq = seqID("human_throw_away")
	mahoganyDrinkSeq = seqID("human_eat")
	varbitID := func(gameval string) int {
		id, ok, err := defs.GetVarbitId(gameval)
		if err != nil || !ok {
			return 0
		}
		return id
	}
	for i := 0; i < 8; i++ {
		mahoganyHotspotVarbits[i] = varbitID("con_contract_hotspot_" + strconv.Itoa(i+1) + "_display")
	}
	mahoganyDiscussedVarbit = varbitID("con_contract_discussed")
	mahoganyChatboxTransparencyVarbit = varbitID("chatbox_transparency")
	mahoganyAmyIDs = map[int]bool{}
	for _, gameval := range []string{"con_contractor", "con_contractor_1op", "con_contractor_3op"} {
		if id, ok, err := defs.GetNpcId(gameval); err == nil && ok && id > 0 {
			mahoganyAmyIDs[id] = true
		}
	}
	// Zones are built from the homes' areas here, after
	// buildMahoganyHomes ran (the map is keyed by the
	// registered *Zone pointer the zone events carry).
	mahoganyZoneHome = map[*plugins.Zone]*mahoganyHome{}
	for _, home := range mahoganyHomes {
		if !home.hasArea {
			continue
		}
		zone := &plugins.Zone{
			MinX: home.area[0], MinY: home.area[1],
			MaxX: home.area[2], MaxY: home.area[3],
		}
		mahoganyZoneHome[zone] = home
	}
}
