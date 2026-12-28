// Package agilitydispenser holds the Wilderness Agility
// Course dispenser's tables: the whole of
// server/plugins/skills/data/agility-dispenser.json at
// upstream commit bfd81e3, transcribed with per-row
// citations and resolved against the cache at load time
// (AgilityDispenser.plugin.js resolves the ticket obj, the
// lap-start loc and the five varbits through
// CacheDefinitions, and each reward row's noted form
// through ItemDefinition.getNoteId).
//
// Values are transcribed, not imported verbatim: the JSON
// file is not copied into the repo. The numeric item ids
// the data carries directly (coins, the looting bags, the
// clue scroll, the tier and extra rows) stay numeric, as
// in TS; every gameval resolves through an IDResolver —
// LoadFromCache adapts *cache.CacheDefinitions, so a name
// the cache does not know fails Load with the exact name
// listed (the ralosrise tables precedent).
package agilitydispenser

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/cache"
)

// Constants (agility-dispenser.json scalar fields).
const (
	// Fee is the 150,000-coin reward deposit
	// (agility-dispenser.json:6 fee).
	Fee = 150000
	// CoinsID is the coins item id the fee is paid in
	// (agility-dispenser.json:7 coins).
	CoinsID = 995
	// ClueID is the medium clue scroll id
	// (agility-dispenser.json:10 clue).
	ClueID = 2801
	// ClueChance is the medium-clue denominator: 1 in 40
	// paid Tags (agility-dispenser.json:11 clueChance).
	ClueChance = 40
	// LogoutStreakLoss is the streak laps logging out
	// takes off (agility-dispenser.json:15
	// logoutStreakLoss).
	LogoutStreakLoss = 10
	// RedeemSound is the Redeem sound
	// (agility-dispenser.json:72 redeemSound).
	RedeemSound = 2655
	// CourseMinX / CourseMaxX / CourseMinY / CourseMaxY
	// bound the course pit the payment survives in
	// (agility-dispenser.json:13 course).
	CourseMinX = 2988
	CourseMaxX = 3009
	CourseMinY = 3931
	CourseMaxY = 3966
)

// LootingBagIDs are the looting bag item ids, closed then
// open (agility-dispenser.json:9 lootingBags). Pay gives
// the first (the closed bag, 11941) to a player who owns
// neither.
var LootingBagIDs = []int{11941, 22586}

// Gamevals resolved at Load (agility-dispenser.json).
const (
	ticketGameval   = "wildy_agility_token" // agility-dispenser.json:8 ticket
	lapStartGameval = "obstical_pipe2"      // agility-dispenser.json:5 lapStart

	depositVarbitGameval        = "wildy_agility_deposit"          // agility-dispenser.json:17 varbits.deposit
	rewardVarbitGameval         = "wildy_agility_reward_available" // agility-dispenser.json:18 varbits.reward
	ticketVarbitGameval         = "wildy_agility_token_available"  // agility-dispenser.json:19 varbits.ticket
	paymentWarningVarbitGameval = "wildy_agility_payment_warning"  // agility-dispenser.json:20 varbits.paymentWarning
	streakVarbitGameval         = "wildy_agility_reward_lap_new"   // agility-dispenser.json:21 varbits.streak
)

// RedeemRow is one redeem tier (agility-dispenser.json:24
// redeem): redeeming at least From tickets at once pays
// XPPerTicket Agility XP each. The rows stay in data
// order (descending From); redeemXp takes the first row
// the count reaches, exactly as TS's find does.
type RedeemRow struct {
	From        int
	XPPerTicket int
}

// redeemRows is the transcribed redeem array
// (agility-dispenser.json:24).
var redeemRows = []RedeemRow{
	{From: 101, XPPerTicket: 230},
	{From: 51, XPPerTicket: 220},
	{From: 11, XPPerTicket: 210},
	{From: 1, XPPerTicket: 200},
}

// ResourceRow is one tier resource (a tiers[].resources
// row [id, low, high, weight]): the unnoted item id, the
// amount range, and the roll weight. The noted form is
// resolved at Load into Tables.
type ResourceRow struct {
	ID     int
	Low    int
	High   int
	Weight int
}

// ArmourRow is one tier armour entry (a tiers[].armour
// row [id, weight]): the unnoted item id and its roll
// weight. One is awarded, noted.
type ArmourRow struct {
	ID     int
	Weight int
}

// TierRow is one reward tier (agility-dispenser.json:26-47
// tiers): from this streak length, these resources and
// armour roll.
type TierRow struct {
	From      int
	Resources []ResourceRow
	Armour    []ArmourRow
}

// tierRows is the transcribed tiers array.
var tierRows = []TierRow{
	{
		// agility-dispenser.json:27-31 — from 1.
		From: 1,
		Resources: []ResourceRow{
			{ID: 24592, Low: 3, High: 6, Weight: 8},
			{ID: 24589, Low: 3, High: 6, Weight: 8},
			{ID: 24595, Low: 3, High: 6, Weight: 8},
			{ID: 24598, Low: 1, High: 2, Weight: 7},
		},
		Armour: []ArmourRow{
			{ID: 1161, Weight: 1}, {ID: 1123, Weight: 2}, {ID: 1073, Weight: 1}, {ID: 1109, Weight: 1},
			{ID: 1071, Weight: 1}, {ID: 1085, Weight: 1}, {ID: 1147, Weight: 2}, {ID: 1119, Weight: 1},
		},
	},
	{
		// agility-dispenser.json:32-36 — from 16.
		From: 16,
		Resources: []ResourceRow{
			{ID: 24592, Low: 6, High: 11, Weight: 8},
			{ID: 24589, Low: 6, High: 11, Weight: 8},
			{ID: 24595, Low: 6, High: 11, Weight: 8},
			{ID: 24598, Low: 2, High: 4, Weight: 7},
		},
		Armour: []ArmourRow{
			{ID: 1161, Weight: 1}, {ID: 1123, Weight: 1}, {ID: 1073, Weight: 1}, {ID: 1109, Weight: 1},
			{ID: 1071, Weight: 1}, {ID: 1085, Weight: 1}, {ID: 1113, Weight: 1}, {ID: 1201, Weight: 1},
			{ID: 1147, Weight: 1},
		},
	},
	{
		// agility-dispenser.json:37-41 — from 31.
		From: 31,
		Resources: []ResourceRow{
			{ID: 24592, Low: 10, High: 16, Weight: 8},
			{ID: 24589, Low: 10, High: 16, Weight: 8},
			{ID: 24595, Low: 10, High: 16, Weight: 8},
			{ID: 24598, Low: 3, High: 6, Weight: 7},
		},
		Armour: []ArmourRow{
			{ID: 1161, Weight: 1}, {ID: 1123, Weight: 1}, {ID: 1073, Weight: 1}, {ID: 1071, Weight: 1},
			{ID: 1085, Weight: 1}, {ID: 1113, Weight: 2}, {ID: 1201, Weight: 2}, {ID: 1147, Weight: 1},
		},
	},
	{
		// agility-dispenser.json:42-46 — from 61.
		From: 61,
		Resources: []ResourceRow{
			{ID: 24592, Low: 14, High: 20, Weight: 8},
			{ID: 24589, Low: 14, High: 20, Weight: 8},
			{ID: 24595, Low: 14, High: 20, Weight: 8},
			{ID: 24598, Low: 4, High: 8, Weight: 7},
		},
		Armour: []ArmourRow{
			{ID: 1161, Weight: 1}, {ID: 1123, Weight: 2}, {ID: 1073, Weight: 1}, {ID: 1071, Weight: 1},
			{ID: 1085, Weight: 1}, {ID: 1113, Weight: 6}, {ID: 1201, Weight: 6}, {ID: 1147, Weight: 2},
		},
	},
}

// ExtraRow is one unnoted extra (an extra row [id,
// weight], agility-dispenser.json:49): one rolls when a
// paid Tag leaves a free inventory slot.
type ExtraRow struct {
	ID     int
	Weight int
}

// extraRows is the transcribed extra array
// (agility-dispenser.json:49).
var extraRows = []ExtraRow{
	{ID: 24592, Weight: 5},
	{ID: 24589, Weight: 5},
	{ID: 24595, Weight: 5},
	{ID: 24598, Weight: 1},
}

// messages is the transcribed messages block
// (agility-dispenser.json:51-71), verbatim, <br> included:
// the box and the prompt show it as-is. {placeholders}
// fill through message.
var messages = map[string]string{
	"streak":       "Your Wilderness Agility reward streak is: <col=ff0000>{streak}</col>",                                                                                           // agility-dispenser.json:52
	"needLap":      "You need to complete one full lap to receive a ticket and pay 150,000 coins to receive a reward after each lap.",                                                // agility-dispenser.json:53
	"ticket":       "You received <col=ef1020>a Wilderness agility ticket</col> from the Agility dispenser.",                                                                         // agility-dispenser.json:54
	"noBag":        "You must have an open looting bag in your inventory before trying to claim loot.",                                                                               // agility-dispenser.json:55
	"bagFull":      "You must have free space in your looting bag before trying to claim loot.",                                                                                      // agility-dispenser.json:56
	"awarded":      "You have been awarded <col=ef1020>{a} x {first}</col> and <col=ef1020>{b} x {second}</col> from the Agility dispenser.",                                         // agility-dispenser.json:57
	"awardedExtra": "You have been awarded <col=ef1020>{a} x {first}</col> and <col=ef1020>{b} x {second}</col>, and an extra <col=ef1020>{extra}</col> from the Agility dispenser.", // agility-dispenser.json:58
	"payPrompt":    "Do you want to pay 150,000 coins to receive a reward after each lap?<br>You'll lose your payment if you leave the course.",                                      // agility-dispenser.json:59
	"yes":          "Yes.",                                                                                                                                                           // agility-dispenser.json:60
	"yesNoAsk":     "Yes, and don't ask again.",                                                                                                                                      // agility-dispenser.json:61
	"no":           "No.",                                                                                                                                                            // agility-dispenser.json:62
	"paid":         "You have paid 150,000 coins to receive a reward after each lap.",                                                                                                // agility-dispenser.json:63
	"alreadyPaid":  "You have already paid 150,000 coins to receive a reward after each lap.",                                                                                        // agility-dispenser.json:64
	"poor":         "You need 150,000 coins to pay to receive additional rewards.",                                                                                                   // agility-dispenser.json:65
	"noSlot":       "You need at least 1 free inventory slot before depositing coins.",                                                                                               // agility-dispenser.json:66
	"bagGiven":     "You received <col=ef1020>a Looting bag</col> from the Agility dispenser.",                                                                                       // agility-dispenser.json:67
	"noTickets":    "You do not have any Wilderness agility tickets to redeem.",                                                                                                      // agility-dispenser.json:68
	"redeemOne":    "You redeem 1 Wilderness agility ticket and have been awarded {xp} Agility XP!",                                                                                  // agility-dispenser.json:69
	"redeemMany":   "You redeem {count} Wilderness agility tickets and have been awarded {xp} Agility XP!",                                                                           // agility-dispenser.json:70
}

var placeholderPattern = regexp.MustCompile(`\{(\w+)\}`)

// message renders a data message with its {placeholders}
// filled (AgilityDispenser.plugin.js:27 message). An
// unknown key renders empty; every caller supplies its
// placeholders.
func message(key string, values map[string]any) string {
	return placeholderPattern.ReplaceAllStringFunc(messages[key], func(match string) string {
		name := match[1 : len(match)-1]
		if value, ok := values[name]; ok {
			return fmt.Sprint(value)
		}
		return match
	})
}

// IDResolver resolves the gamevals and noted forms the
// tables need, the Go form of the lookups
// AgilityDispenser.plugin.js makes (getObjId, getLocId,
// getVarbitId, ItemDefinition.forId(id).getNoteId()).
type IDResolver interface {
	ObjID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
	VarbitID(name string) (int, bool, error)
	// NoteID answers the noted (certificate) id of an
	// unnoted item id, or -1 when it has none
	// (ItemDefinition.getNoteId).
	NoteID(id int) (int, bool)
}

// cacheResolver adapts *cache.CacheDefinitions to
// IDResolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error)    { return r.defs.GetObjId(name) }
func (r cacheResolver) LocID(name string) (int, bool, error)    { return r.defs.GetLocId(name) }
func (r cacheResolver) VarbitID(name string) (int, bool, error) { return r.defs.GetVarbitId(name) }

func (r cacheResolver) NoteID(id int) (int, bool) {
	item := r.defs.GetItem(id)
	if item == nil {
		return -1, false
	}
	// The cache pairs an unnoted item's Note with its
	// certificate (ItemDefinition.ts:150 noteId =
	// cached.note; the definition Store reads the same
	// field).
	return item.Note, true
}

// Resource is one resolved tier resource: the noted item
// id the bag receives, its amount range, and its weight.
type Resource struct {
	NotedID int
	Low     int
	High    int
	Weight  int
}

// Armour is one resolved tier armour entry: the noted
// item id and its weight.
type Armour struct {
	NotedID int
	Weight  int
}

// Tier is one resolved reward tier.
type Tier struct {
	From      int
	Resources []Resource
	Armour    []Armour
}

// Tables is the loaded dispenser data: the resolved
// ticket and lap-start ids, the five varbit ids, the
// redeem rows, the reward tiers with noted forms
// resolved, and the extra rows. Read-only after Load.
type Tables struct {
	TicketID   int
	LapStartID int

	DepositVarbit        int
	RewardVarbit         int
	TicketVarbit         int
	PaymentWarningVarbit int
	StreakVarbit         int

	Redeem []RedeemRow
	Tiers  []Tier
	Extra  []ExtraRow
}

// TierFor returns the reward tier for a streak
// (AgilityDispenser.plugin.js:57-59 tierFor): the last
// tier whose From the streak reaches, else the first.
func (t *Tables) TierFor(streak int) *Tier {
	if t == nil || len(t.Tiers) == 0 {
		return nil
	}
	for i := len(t.Tiers) - 1; i >= 0; i-- {
		if streak >= t.Tiers[i].From {
			return &t.Tiers[i]
		}
	}
	return &t.Tiers[0]
}

// RedeemXP is the Agility XP redeeming count tickets at
// once pays (AgilityDispenser.plugin.js:208-210
// redeemXp): count times the first row's rate the count
// reaches. A count below every row (0) pays 0 — TS's find
// would throw there, but redeem() never calls it with 0.
func (t *Tables) RedeemXP(count int) int {
	if t == nil || count <= 0 {
		return 0
	}
	for _, row := range t.Redeem {
		if count >= row.From {
			return count * row.XPPerTicket
		}
	}
	return 0
}

// LoadFromCache loads the tables over the loaded cache
// definitions (the ralosrise LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("agilitydispenser: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// Load resolves every transcribed gameval and noted form
// through r and returns the tables, failing closed with
// every missing name listed (TS's lookups throw on the
// first; the Go resolver shape lists them all).
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("agilitydispenser: nil id resolver")
	}
	var missing []string
	obj := func(name string) int {
		id, ok, err := r.ObjID(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("obj %q: %v", name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("obj %q: unknown gameval", name))
			return -1
		}
		return id
	}
	loc := func(name string) int {
		id, ok, err := r.LocID(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("loc %q: %v", name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("loc %q: unknown gameval", name))
			return -1
		}
		return id
	}
	varbit := func(name string) int {
		id, ok, err := r.VarbitID(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("varbit %q: %v", name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("varbit %q: unknown gameval", name))
			return -1
		}
		return id
	}
	noted := func(id int) int {
		noteID, ok := r.NoteID(id)
		if !ok || noteID <= 0 {
			missing = append(missing, fmt.Sprintf("obj id %d: no noted form", id))
			return -1
		}
		return noteID
	}

	t := &Tables{
		Redeem: append([]RedeemRow(nil), redeemRows...),
		Extra:  append([]ExtraRow(nil), extraRows...),
	}
	t.TicketID = obj(ticketGameval)
	t.LapStartID = loc(lapStartGameval)
	t.DepositVarbit = varbit(depositVarbitGameval)
	t.RewardVarbit = varbit(rewardVarbitGameval)
	t.TicketVarbit = varbit(ticketVarbitGameval)
	t.PaymentWarningVarbit = varbit(paymentWarningVarbitGameval)
	t.StreakVarbit = varbit(streakVarbitGameval)
	for _, row := range tierRows {
		tier := Tier{From: row.From}
		for _, resource := range row.Resources {
			tier.Resources = append(tier.Resources, Resource{
				NotedID: noted(resource.ID), Low: resource.Low, High: resource.High, Weight: resource.Weight,
			})
		}
		for _, armour := range row.Armour {
			tier.Armour = append(tier.Armour, Armour{NotedID: noted(armour.ID), Weight: armour.Weight})
		}
		t.Tiers = append(t.Tiers, tier)
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("agilitydispenser: unresolved gamevals: %s", strings.Join(missing, "; "))
	}
	return t, nil
}
