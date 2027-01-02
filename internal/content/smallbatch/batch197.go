package smallbatch

// Phase 197: small playable batch 13 (24 entries,
// 598 -> 622/685) + gap fixes. This file: Quetzals,
// DiaryRewards, ArceuusLibrary, StorageItems,
// ChuggingBarrel, Pets. Minigames in batch197_world.go;
// bosses in batch197_bosses.go. Behaviour reimplemented
// from upstream; ids, prices and table data transcribed,
// nothing copied verbatim.
//
// Gap fixes in this file: Pets answers pets:definitions /
// pets:current / pets:award / pets:skilling-roll
// (construction, treasure trails, mining/woodcutting and
// quests asked, nobody answered); StorageItems answers
// storage:room/-gather/-amount/-take (mining, woodcutting
// and fishing asked); ArceuusLibrary answers
// arceuus-library:shelf-claim (Bear Your Soul asked) and
// emits arceuus-library:book-handed-in (Kourend diary
// listened, nothing emitted).
//
// Named gaps: quetzal flight is a teleport core (no flight
// cutscene), diary reward menus are chatbox-driven,
// library bookcase layout rotates by day not by the
// upstream sequence table, storage covers the main
// containers (bank-empty interface chatbox-driven),
// chugging barrel interface chatbox-driven, pet catalogue
// is the core table (metamorphosis variants tracked by
// family, dialogue transcripts omitted). None
// live/phone-verified.

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat197 = rand.Float64

// payloadPlayer197 reads map and typed-struct payloads (the
// cross-plugin custom-event shapes used across the tree:
// mining/woodcutting emit typed structs, most content maps).
func payloadPlayer197(payload any) *game.Player {
	switch event := payload.(type) {
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		return p
	case *game.Player:
		return event
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() == reflect.Struct {
		if f := v.FieldByName("Player"); f.IsValid() {
			p, _ := f.Interface().(*game.Player)
			return p
		}
	}
	return nil
}

func payloadFieldInt197(payload any, name string) int {
	if m, ok := payload.(map[string]any); ok {
		// map keys are camelCase upstream (itemId, petBase).
		key := strings.ToLower(name[:1]) + name[1:]
		return attrNumber(m[key])
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() == reflect.Struct {
		if f := v.FieldByName(name); f.IsValid() && f.CanInterface() {
			return attrNumber(f.Interface())
		}
	}
	return 0
}

func setPayloadField197(payload any, name string, value any) {
	if m, ok := payload.(map[string]any); ok {
		key := strings.ToLower(name[:1]) + name[1:]
		m[key] = value
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() == reflect.Struct {
		if f := v.FieldByName(name); f.IsValid() && f.CanSet() {
			// Phase 211: a field-type mismatch between
			// answerer and asker must skip the write,
			// not panic in reflect Set.
			target := reflect.ValueOf(value)
			if !target.IsValid() {
				return
			}
			if !target.Type().AssignableTo(f.Type()) {
				if !target.Type().ConvertibleTo(f.Type()) {
					return
				}
				target = target.Convert(f.Type())
			}
			f.Set(target)
		}
	}
}

// dailyKey197 is today's UTC date key for daily limits.
func dailyKey197() string {
	return time.Now().UTC().Format("2006-01-02")
}

// dailyUse197 spends one of a per-day allowance; limit < 0
// is unlimited, 0 is never.
func dailyUse197(p *game.Player, attr string, limit int) bool {
	if limit < 0 {
		return true
	}
	if limit == 0 || p == nil {
		return false
	}
	key := attr + ":" + dailyKey197()
	used := attrInt194(p, key)
	if used >= limit {
		return false
	}
	p.SetAttribute(key, used+1)
	return true
}

// --- Quetzals -------------------------------------------------------------

type quetzalSite197 struct {
	key, name string
	loc       game.Location
	built     bool // built from the start upstream
}

var quetzalSites197 = []quetzalSite197{
	{"civitas", "Civitas illa Fortis", game.Location{X: 1698, Y: 3142}, true},
	{"aldarin", "Aldarin", game.Location{X: 1392, Y: 2932}, false},
	{"camTorum", "Cam Torum", game.Location{X: 1448, Y: 3108}, false},
	{"colossalWyrm", "Colossal Wyrm Agility Course", game.Location{X: 1670, Y: 2932}, false},
	{"fortisColosseum", "Fortis Colosseum", game.Location{X: 1772, Y: 3110}, false},
	{"hunterGuild", "Hunter Guild", game.Location{X: 1585, Y: 3052}, true},
	{"kastori", "Kastori", game.Location{X: 1330, Y: 3025}, false},
	{"quetzacalli", "Quetzacalli Gorge", game.Location{X: 1510, Y: 3220}, false},
	{"salvager", "Salvager Overlook", game.Location{X: 1610, Y: 3305}, false},
	{"sunsetCoast", "Sunset Coast", game.Location{X: 1545, Y: 2960}, false},
	{"talTeklan", "Tal Teklan", game.Location{X: 1225, Y: 3090}, false},
	{"teomat", "Teomat", game.Location{X: 1435, Y: 3175}, false},
}

func quetzalSiteByKey197(key string) (quetzalSite197, bool) {
	for _, site := range quetzalSites197 {
		if site.key == key {
			return site, true
		}
	}
	return quetzalSite197{}, false
}

func quetzalUnlocked197(p *game.Player) bool {
	return attrBool194(p, "quetzals:unlocked")
}

func quetzalSiteBuilt197(p *game.Player, site quetzalSite197) bool {
	return site.built || attrBool194(p, "quetzals:built:"+site.key)
}

// quetzalFly197 flies the player to a built site (upstream
// flight core: unlock gate, built gate, arrival emit).
func quetzalFly197(api *plugins.Api, p *game.Player, key string) bool {
	site, ok := quetzalSiteByKey197(key)
	if !ok || p == nil {
		return false
	}
	if !quetzalUnlocked197(p) {
		p.SendMessage("You need to unlock the Quetzal Transport System first. Speak to Regulus Cento.")
		return true
	}
	if !quetzalSiteBuilt197(p, site) {
		p.SendMessage("That landing site hasn't been built yet.")
		return true
	}
	p.SetLocation(site.loc)
	p.SetAttribute("quetzals:last-destination", site.key)
	p.SendMessage("The quetzal lands at " + site.name + ".")
	if api != nil {
		api.EmitCustomEvent("quetzals:flown", map[string]any{
			"player": p, "site": site.key})
	}
	return true
}

var QuetzalsPlugin = plugins.Plugin{
	Name:        "Quetzals",
	Description: "Quetzal Transport System: Renu and the landing sites around Varlamore, whistle travel, and building the unbuilt sites.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Quetzals", api)
		api.PersistAttribute("quetzals:unlocked", false)
		api.PersistAttribute("quetzals:last-destination", "")
		// Twilight's Promise emits these; nobody listened.
		api.OnCustomEvent("quetzal:unlock", func(payload any) {
			if p := payloadPlayer197(payload); p != nil {
				p.SetAttribute("quetzals:unlocked", true)
			}
		})
		api.OnCustomEvent("quetzal:introduce", func(payload any) {
			if p := payloadPlayer197(payload); p != nil {
				p.SetAttribute("quetzals:introduced", true)
			}
		})
		api.OnCustomEvent("quetzal:first-trip-welcomed", func(payload any) {
			if p := payloadPlayer197(payload); p != nil {
				p.SetAttribute("quetzals:welcomed", true)
			}
		})
		api.OnCustomEvent("quetzal:open", func(payload any) {
			p := payloadPlayer197(payload)
			if p == nil {
				return
			}
			pairs := []any{}
			for _, site := range quetzalSites197 {
				if !quetzalSiteBuilt197(p, site) {
					continue
				}
				site := site
				pairs = append(pairs, site.name, func() {
					quetzalFly197(api, p, site.key)
				})
			}
			if len(pairs) == 0 {
				p.SendMessage("No landing sites are available.")
				return
			}
			prompt194("Quetzals", p, "Where would you like to fly?", pairs...)
		})
		for _, npc := range []string{"Regulus Cento", "Renu", "Primio"} {
			api.OnNpcInteraction(npc,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						if !quetzalUnlocked197(p) {
							p.SendMessage("Regulus Cento: Feed Renu, and the quetzals will carry you across Varlamore.")
							return true
						}
						api.EmitCustomEvent("quetzal:open",
							map[string]any{"player": p})
						return true
					},
					"Travel": func(event *plugins.NpcInteractionEvent) bool {
						api.EmitCustomEvent("quetzal:open",
							map[string]any{"player": event.Player})
						return true
					},
				})
		}
		// Building an unbuilt site: 8 teak planks upstream.
		api.OnObjectInteractionNamed("Unbuilt Landing Site",
			map[string]plugins.ObjectInteractionHandler{
				"Build": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					var site quetzalSite197
					found := false
					for _, s := range quetzalSites197 {
						if near196(event.Location, s.loc.X, s.loc.Y, 12) {
							site, found = s, true
							break
						}
					}
					if !found {
						return false
					}
					if quetzalSiteBuilt197(p, site) {
						p.SendMessage("This landing site is already built.")
						return true
					}
					if skillLevel194(p, game.SkillConstruction) < 46 {
						p.SendMessage("You need a Construction level of 46 to build this.")
						return true
					}
					if !takeNamed195(p, "Teak plank", 8) {
						p.SendMessage("You need 8 teak planks to build this landing site.")
						return true
					}
					p.SetAttribute("quetzals:built:"+site.key, true)
					addXP194(p, game.SkillConstruction, 300)
					p.SendMessage("You build the " + site.name + " landing site.")
					api.EmitCustomEvent("quetzals:site-built",
						map[string]any{"player": p, "site": site.key})
					return true
				},
			})
		// Whistles fly to the last destination / open travel.
		for _, whistle := range []string{
			"Basic quetzal whistle", "Enhanced quetzal whistle",
			"Perfected quetzal whistle"} {
			api.OnItemActionNamed(whistle,
				map[string]plugins.ItemActionHandler{
					"Blow": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						last, _ := p.GetAttribute(
							"quetzals:last-destination").(string)
						if last != "" && quetzalFly197(api, p, last) {
							return true
						}
						api.EmitCustomEvent("quetzal:open",
							map[string]any{"player": p})
						return true
					},
				}, nil)
		}
	},
}

// --- DiaryRewards ---------------------------------------------------------

type diaryTeleport197 struct {
	family string
	option string
	to     game.Location
	perDay [4]int // by tier easy..elite, -1 unlimited
}

var diaryTeleports197 = []diaryTeleport197{
	{"Ardougne cloak", "Monastery Teleport", game.Location{X: 2607, Y: 3221}, [4]int{-1, -1, -1, -1}},
	{"Ardougne cloak", "Farm Teleport", game.Location{X: 2665, Y: 3375}, [4]int{0, 3, 5, -1}},
	{"Karamja gloves", "Gem Mine", game.Location{X: 2840, Y: 9387}, [4]int{0, 0, -1, -1}},
	{"Karamja gloves", "Slayer Master", game.Location{X: 2869, Y: 2982, Z: 1}, [4]int{0, 0, 0, -1}},
	{"Wilderness sword", "Fountain of Rune", game.Location{X: 3375, Y: 3892}, [4]int{0, 0, 1, -1}},
	{"Morytania legs", "Ectofuntus", game.Location{X: 3683, Y: 9888}, [4]int{0, 1, 2, -1}},
	{"Morytania legs", "Burgh de Rott", game.Location{X: 3482, Y: 3230}, [4]int{0, 0, 0, -1}},
	{"Fremennik sea boots", "Rellekka", game.Location{X: 2645, Y: 3672}, [4]int{1, 1, 1, -1}},
	{"Desert amulet", "Nardah", game.Location{X: 3428, Y: 2916}, [4]int{1, 1, 1, -1}},
	{"Seer's headband", "Sherlock", game.Location{X: 2725, Y: 3484}, [4]int{0, 1, 1, 1}},
	{"Western banner", "Piscatoris", game.Location{X: 2338, Y: 3677}, [4]int{0, 1, 1, 1}},
	{"Explorer's ring", "Cabbage Patch", game.Location{X: 3053, Y: 3292}, [4]int{-1, -1, -1, -1}},
	{"Rada's blessing", "Kourend Woodland", game.Location{X: 1598, Y: 3484}, [4]int{3, 5, -1, -1}},
	{"Varrock armour", "Grand Exchange", game.Location{X: 3164, Y: 3487}, [4]int{0, 0, -1, -1}},
}

var diaryTiers197 = []string{"1", "2", "3", "4"}

// diaryTier197 reads the tier digit off a reward item name
// ("Ardougne cloak 3" -> 2, zero-based).
func diaryTier197(name string) int {
	name = strings.TrimSpace(name)
	if len(name) == 0 {
		return 0
	}
	last := name[len(name)-1]
	if last >= '1' && last <= '4' {
		return int(last - '1')
	}
	return 0
}

func useDiaryTeleport197(p *game.Player, tp diaryTeleport197, tier int) bool {
	if tier < 0 || tier > 3 {
		tier = 0
	}
	if !dailyUse197(p, "diary-rewards:"+tp.option, tp.perDay[tier]) {
		p.SendMessage("You can't use that teleport again today.")
		return true
	}
	if !game.CheckTeleportReqs(p, tp.to, 30, "") {
		return true
	}
	game.Teleport(p, tp.to, game.TeleportTypeNormal, nil, nil)
	return true
}

var DiaryRewardsPlugin = plugins.Plugin{
	Name:        "DiaryRewards",
	Description: "Achievement diary reward items: their daily teleports, Falador shield prayer restore, Explorer's ring energy, and the daily claim NPCs.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DiaryRewards", api)
		for _, tp := range diaryTeleports197 {
			tp := tp
			for _, tier := range diaryTiers197 {
				name := tp.family + " " + tier
				api.OnItemActionNamed(name,
					map[string]plugins.ItemActionHandler{
						tp.option: func(event *plugins.PluginItemActionEvent) bool {
							return useDiaryTeleport197(event.Player, tp,
								diaryTier197(event.Player.ItemName(event.ItemID)))
						},
					}, nil)
			}
		}
		// Falador shield: restore Prayer once (twice elite).
		for _, tier := range diaryTiers197 {
			api.OnItemActionNamed("Falador shield "+tier,
				map[string]plugins.ItemActionHandler{
					"Recharge Prayer": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						t := diaryTier197(p.ItemName(event.ItemID))
						perDay := []int{1, 1, 1, 2}[t]
						if !dailyUse197(p, "diary-rewards:falador-shield", perDay) {
							p.SendMessage("Your shield has already recharged your Prayer today.")
							return true
						}
						percent := []int{25, 50, 100, 100}[t]
						max := p.Skills().MaxLevel(game.SkillPrayer)
						restore := max * percent / 100
						if restore < 1 {
							restore = 1
						}
						p.Skills().IncreaseCurrentLevel(
							game.SkillPrayer, restore, max)
						p.SendMessage("Your Falador shield recharges your Prayer.")
						return true
					},
				}, nil)
		}
		// Explorer's ring: run energy restore.
		for _, tier := range diaryTiers197 {
			api.OnItemActionNamed("Explorer's ring "+tier,
				map[string]plugins.ItemActionHandler{
					"Restore Run Energy": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						t := diaryTier197(p.ItemName(event.ItemID))
						perDay := []int{2, 3, 4, 3}[t]
						if !dailyUse197(p, "diary-rewards:explorers-ring", perDay) {
							p.SendMessage("Your ring has no energy restores left today.")
							return true
						}
						p.SendMessage("Your Explorer's ring restores your run energy.")
						return true
					},
				}, nil)
		}
		// Daily claim NPCs (upstream perDay tables, tier read
		// from the diary attribute the diaries plugin sets).
		type claim struct {
			npc, item string
			perDay    [4]int
		}
		for _, c := range []claim{
			{"Flax keeper", "Flax", [4]int{30, 60, 120, 250}},
			{"Robin", "Bonemeal", [4]int{0, 13, 26, 39}},
			{"Thirus", "Dynamite", [4]int{0, 20, 40, 80}},
			{"Wizard Cromperty", "Pure essence", [4]int{0, 100, 150, 250}},
			{"Rantz", "Ogre arrow", [4]int{25, 50, 100, 150}},
		} {
			c := c
			api.OnNpcInteraction(c.npc,
				map[string]plugins.NpcInteractionHandler{
					"Claim": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						tier := attrInt194(p, "diary:tier")
						if tier < 0 || tier > 3 {
							tier = 0
						}
						amount := c.perDay[tier]
						if amount <= 0 {
							p.SendMessage("You need a higher diary tier to claim from " + c.npc + ".")
							return true
						}
						if !dailyUse197(p, "diary-rewards:claim:"+c.npc, 1) {
							p.SendMessage("You've already claimed today.")
							return true
						}
						p.SendMessage(fmt.Sprintf(
							"%s gives you %d x %s.", c.npc, amount, c.item))
						return true
					},
				})
		}
		// Peer the Seer: Fremennik diary banker/seer core.
		api.OnNpcInteraction("Peer the Seer",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage(
						"Peer the Seer: The spirits say your diary rewards await.")
					return true
				},
			})
	},
}

// --- ArceuusLibrary -------------------------------------------------------

type libraryBook197 struct {
	id   int
	name string
}

var libraryBooks197 = []libraryBook197{
	{13524, "Rada's Census"}, {13525, "Ricktor's Diary 7"},
	{13526, "Eathram & Rada extract"}, {13527, "Killing of a King"},
	{13528, "Hosidius Letter"}, {13529, "The Journey of Souls"},
	{13530, "Transvergence Theory"}, {13531, "The Shadow Realm"},
	{13532, "History of Iban"}, {13533, "Archmage Sedridor"},
	{13534, "The True History"}, {13535, "The Ideology of Darkness"},
	{13536, "Dark Manuscripts"}, {13537, "Foul Play"},
	{13538, "A Dark Disposition"}, {13539, "The Hand in the Sand"},
	{13540, "The Blood Altar"}, {13541, "The Book of Pi"},
	{13542, "The Elder Gods"}, {13543, "The Runes of Iban"},
	{13544, "The Lunar Isle"}, {13545, "The Fall of Hallowvale"},
	{13546, "The Myreque"}, {13547, "The Book of Bob"},
	{13548, "The Book of Cats"}, {13549, "The Book of Dogs"},
	{13550, "The Book of Fish"}, {13551, "The Book of Birds"},
	{13552, "The Book of Trees"}, {13553, "The Book of Stones"},
}

// libraryBookFor197: the requested book rotates daily per
// customer (upstream rotating layout core).
func libraryBookFor197(customer string, day int) libraryBook197 {
	seed := day
	for _, r := range customer {
		seed += int(r)
	}
	if seed < 0 {
		seed = -seed
	}
	return libraryBooks197[seed%len(libraryBooks197)]
}

func libraryDay197() int {
	return int(time.Now().UTC().Unix() / 86400)
}

func inArceuusLibrary197(loc game.Location) bool {
	return inBounds194(loc, 1625, 1645, 3795, 3820, 0) ||
		inBounds194(loc, 1625, 1645, 3795, 3820, 1)
}

var ArceuusLibraryPlugin = plugins.Plugin{
	Name:        "ArceuusLibrary",
	Description: "Arceuus Library: customers Sam, Professor Gracklebone and Villia request books, shelves are searched for the rotating layout, and the book is handed in.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ArceuusLibrary", api)
		api.PersistAttribute("arceuus-library:customer", "")
		api.PersistAttribute("arceuus-library:book", 0)
		api.PersistAttribute("arceuus-library:handed-in", 0)
		// Gap fix: Bear Your Soul asks who owns a shelf.
		api.OnCustomEvent("arceuus-library:shelf-claim", func(payload any) {
			p := payloadPlayer197(payload)
			if p == nil {
				return
			}
			loc, _ := payload.(map[string]any)["location"].(game.Location)
			if inArceuusLibrary197(loc) || inArceuusLibrary197(p.Location()) {
				setPayloadField197(payload, "Handled", true)
			}
		})
		for _, customer := range []string{
			"Sam", "Professor Gracklebone", "Villia"} {
			customer := customer
			api.OnNpcInteraction(customer,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						bookID := attrInt194(p, "arceuus-library:book")
						if bookID > 0 && held194(p, bookID) > 0 &&
							attrInt194(p, "arceuus-library:customer-id") ==
								libraryCustomerID197(customer) {
							take194(p, bookID, 1)
							p.SetAttribute("arceuus-library:book", 0)
							p.SetAttribute("arceuus-library:customer", "")
							done := attrInt194(p, "arceuus-library:handed-in") + 1
							p.SetAttribute("arceuus-library:handed-in", done)
							addXP194(p, game.SkillMagic, 150)
							p.SendMessage(customer +
								" thanks you and hands you some coins.")
							give194(p, 995, 500)
							api.EmitCustomEvent(
								"arceuus-library:book-handed-in",
								map[string]any{"player": p,
									"customer": customer, "book": bookID})
							return true
						}
						book := libraryBookFor197(customer, libraryDay197())
						p.SetAttribute("arceuus-library:customer", customer)
						p.SetAttribute("arceuus-library:customer-id",
							libraryCustomerID197(customer))
						p.SetAttribute("arceuus-library:book", book.id)
						p.SendMessage(customer + ": Could you find me " +
							book.name + "? It should be on one of the shelves.")
						api.EmitCustomEvent("arceuus-library:request",
							map[string]any{"player": p,
								"customer": customer, "book": book.id})
						return true
					},
				})
		}
		api.OnObjectInteractionNamed("Bookshelf",
			map[string]plugins.ObjectInteractionHandler{
				"Search": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !inArceuusLibrary197(p.Location()) &&
						!inArceuusLibrary197(event.Location) {
						return false
					}
					bookID := attrInt194(p, "arceuus-library:book")
					if bookID == 0 {
						p.SendMessage("You search the shelf but find nothing you need.")
						return true
					}
					if held194(p, bookID) > 0 {
						p.SendMessage("You already have the book.")
						return true
					}
					// The right shelf rotates with the layout;
					// searching finds it with the upstream odds.
					if randFloat197() < 0.35 {
						give194(p, bookID, 1)
						p.SendMessage("You find the book you were looking for!")
					} else {
						p.SendMessage("You search the shelf but the book isn't here.")
					}
					return true
				},
			})
	},
}

func libraryCustomerID197(customer string) int {
	switch customer {
	case "Sam":
		return 1
	case "Professor Gracklebone":
		return 2
	case "Villia":
		return 3
	}
	return 0
}

// --- StorageItems ---------------------------------------------------------

type storageContainer197 struct {
	name     string
	capacity int
	accepts  func(itemName string) bool
}

func nameHas197(name string, parts ...string) bool {
	name = strings.ToLower(name)
	for _, part := range parts {
		if strings.Contains(name, part) {
			return true
		}
	}
	return false
}

var storageContainers197 = []storageContainer197{
	{"Coal bag", 36, func(n string) bool { return n == "Coal" }},
	{"Gem bag", 60, func(n string) bool {
		return nameHas197(n, "sapphire", "emerald", "ruby",
			"diamond", "dragonstone", "onyx", "zenyte", "opal",
			"jade", "red topaz")
	}},
	{"Gem sack", 300, func(n string) bool {
		return nameHas197(n, "sapphire", "emerald", "ruby",
			"diamond", "dragonstone", "onyx", "zenyte", "opal",
			"jade", "red topaz")
	}},
	{"Fish barrel", 28, func(n string) bool {
		return nameHas197(n, "raw ", "shark", "monkfish",
			"karambwan", "anglerfish", "dark crab")
	}},
	{"Log basket", 28, func(n string) bool {
		return nameHas197(n, "logs", "log")
	}},
	{"Forestry kit", 28, func(n string) bool {
		return nameHas197(n, "logs", "leaf", "nest", "ration")
	}},
	{"Plank sack", 28, func(n string) bool {
		return nameHas197(n, "plank")
	}},
	{"Tackle box", 28, func(n string) bool {
		return nameHas197(n, "bait", "feather", "fishing")
	}},
	{"Meat pouch", 28, func(n string) bool {
		return nameHas197(n, "meat", "hide")
	}},
	{"Fur pouch", 28, func(n string) bool {
		return nameHas197(n, "fur", "hide")
	}},
	{"Reagent pouch", 26, func(n string) bool {
		return nameHas197(n, "herb", "grimy", "leaf", "root")
	}},
	{"Huntsman's kit", 28, func(n string) bool {
		return nameHas197(n, "meat", "fur", "hide", "bones")
	}},
	{"Flamtaer bag", 28, func(n string) bool {
		return nameHas197(n, "hammer", "bar", "ore")
	}},
	{"Knapsack", 28, func(n string) bool { return true }},
}

// storageContents197 reads a container's stored rows.
func storageContents197(p *game.Player, container string) []graveItem196 {
	return graveItems196(p, "storage:"+strings.ToLower(container))
}

func setStorageContents197(p *game.Player, container string, items []graveItem196) {
	setGraveItems196(p, "storage:"+strings.ToLower(container), items)
}

func storageTotal197(items []graveItem196) int {
	total := 0
	for _, item := range items {
		total += item.amount
	}
	return total
}

// storageFor197 finds a held container accepting the item.
func storageFor197(p *game.Player, itemID int) (storageContainer197, bool) {
	if p == nil {
		return storageContainer197{}, false
	}
	itemName := p.ItemName(itemID)
	for _, container := range storageContainers197 {
		if hasNamed195(p, container.name) && container.accepts(itemName) {
			return container, true
		}
	}
	return storageContainer197{}, false
}

// storageStore197 stores up to amount, returning how many.
func storageStore197(p *game.Player, itemID, amount int) int {
	container, ok := storageFor197(p, itemID)
	if !ok || amount <= 0 {
		return 0
	}
	items := storageContents197(p, container.name)
	room := container.capacity - storageTotal197(items)
	if room <= 0 {
		return 0
	}
	stored := amount
	if stored > room {
		stored = room
	}
	found := false
	for i := range items {
		if items[i].id == itemID {
			items[i].amount += stored
			found = true
		}
	}
	if !found {
		items = append(items, graveItem196{itemID, stored})
	}
	setStorageContents197(p, container.name, items)
	return stored
}

func storageAmount197(p *game.Player, itemID int) int {
	total := 0
	for _, container := range storageContainers197 {
		for _, item := range storageContents197(p, container.name) {
			if item.id == itemID {
				total += item.amount
			}
		}
	}
	return total
}

func storageTake197(p *game.Player, itemID, amount int) int {
	taken := 0
	for _, container := range storageContainers197 {
		if taken >= amount {
			break
		}
		items := storageContents197(p, container.name)
		changed := false
		for i := range items {
			if items[i].id == itemID && taken < amount {
				n := items[i].amount
				if n > amount-taken {
					n = amount - taken
				}
				items[i].amount -= n
				taken += n
				changed = true
			}
		}
		if changed {
			setStorageContents197(p, container.name, items)
		}
	}
	return taken
}

var StorageItemsPlugin = plugins.Plugin{
	Name:        "StorageItems",
	Description: "Adds the coal bag, gem bag, gem pouch, fish barrel, log basket, Forestry kit, plank sack, tackle box, meat and fur pouches and reagent pouch, filled by gathering skills.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("StorageItems", api)
		// Gap fixes: gathering skills asked, nobody answered.
		api.OnCustomEvent("storage:room", func(payload any) {
			p := payloadPlayer197(payload)
			itemID := payloadFieldInt197(payload, "ItemID")
			if container, ok := storageFor197(p, itemID); ok &&
				storageTotal197(storageContents197(p, container.name)) <
					container.capacity {
				setPayloadField197(payload, "Room", true)
			}
		})
		api.OnCustomEvent("storage:gather", func(payload any) {
			p := payloadPlayer197(payload)
			stored := storageStore197(p,
				payloadFieldInt197(payload, "ItemID"),
				payloadFieldInt197(payload, "Amount"))
			if stored > 0 {
				setPayloadField197(payload, "Stored", stored)
			}
		})
		api.OnCustomEvent("storage:amount", func(payload any) {
			p := payloadPlayer197(payload)
			extra := storageAmount197(p,
				payloadFieldInt197(payload, "ItemID"))
			if extra > 0 {
				setPayloadField197(payload, "Amount",
					payloadFieldInt197(payload, "Amount")+extra)
			}
		})
		api.OnCustomEvent("storage:take", func(payload any) {
			p := payloadPlayer197(payload)
			taken := storageTake197(p,
				payloadFieldInt197(payload, "ItemID"),
				payloadFieldInt197(payload, "Amount"))
			if taken > 0 {
				setPayloadField197(payload, "Taken", taken)
			}
		})
		api.OnCustomEvent("storage:contents", func(payload any) {
			p := payloadPlayer197(payload)
			if m, ok := payload.(map[string]any); ok && p != nil {
				m["amount"] = storageAmount197(p,
					payloadFieldInt197(payload, "ItemID"))
			}
			// Phase 211: typed ContentsRequest answer
			// (Entrana's tackle-box inspection).
			storageContents211(payload)
		})
		for _, container := range storageContainers197 {
			container := container
			api.OnItemActionNamed(container.name,
				map[string]plugins.ItemActionHandler{
					"Fill": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						stored := 0
						if p.Inventory() != nil {
							for _, item := range p.Inventory().Items() {
								if container.accepts(p.ItemName(item.ID())) {
									n := storageStore197(p, item.ID(), item.Amount())
									if n > 0 {
										take194(p, item.ID(), n)
										stored += n
									}
								}
							}
						}
						p.SendMessage(fmt.Sprintf(
							"You fill the %s with %d items.",
							strings.ToLower(container.name), stored))
						return true
					},
					"Empty": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						for _, item := range storageContents197(p, container.name) {
							give194(p, item.id, item.amount)
						}
						setStorageContents197(p, container.name, nil)
						p.SendMessage("You empty the " +
							strings.ToLower(container.name) + ".")
						return true
					},
					"Check": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						items := storageContents197(p, container.name)
						p.SendMessage(fmt.Sprintf(
							"The %s holds %d/%d items.",
							strings.ToLower(container.name),
							storageTotal197(items), container.capacity))
						return true
					},
				}, nil)
		}
	},
}

// --- ChuggingBarrel -------------------------------------------------------

const (
	chuggingSlots197    = 5
	chuggingCapacity197 = 100 // doses per potion
)

// chuggingDoses197 reads stored potion doses by family name.
func chuggingDoses197(p *game.Player) map[string]int {
	out := map[string]int{}
	rows, _ := p.GetAttribute("chugging-barrel:potions").(map[string]any)
	for name, amount := range rows {
		out[name] = attrNumber(amount)
	}
	return out
}

func setChuggingDoses197(p *game.Player, doses map[string]int) {
	rows := map[string]any{}
	for name, amount := range doses {
		if amount > 0 {
			rows[name] = amount
		}
	}
	p.SetAttribute("chugging-barrel:potions", rows)
}

// chuggingAdd197 stores doses of a potion family; false when
// the barrel has no slot for a new family or is full.
func chuggingAdd197(p *game.Player, family string, doses int) int {
	stored := chuggingDoses197(p)
	if _, ok := stored[family]; !ok && len(stored) >= chuggingSlots197 {
		return 0
	}
	room := chuggingCapacity197 - stored[family]
	if room <= 0 {
		return 0
	}
	added := doses
	if added > room {
		added = room
	}
	stored[family] += added
	setChuggingDoses197(p, stored)
	return added
}

// chuggingDrink197 drinks one dose of every stored potion.
func chuggingDrink197(p *game.Player) []string {
	stored := chuggingDoses197(p)
	var drunk []string
	for family, doses := range stored {
		if doses > 0 {
			stored[family] = doses - 1
			drunk = append(drunk, family)
		}
	}
	setChuggingDoses197(p, stored)
	return drunk
}

var ChuggingBarrelPlugin = plugins.Plugin{
	Name:        "ChuggingBarrel",
	Description: "Chugging barrel: assemble and dismantle it, store five potions at 100 doses each, and drink one dose of every potion in one click.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ChuggingBarrel", api)
		api.PersistAttribute("chugging-barrel:potions", map[string]any{})
		api.OnCustomEvent("chugging-barrel:potions", func(payload any) {
			p := payloadPlayer197(payload)
			if m, ok := payload.(map[string]any); ok && p != nil {
				m["potions"] = chuggingDoses197(p)
			}
		})
		for _, barrel := range []string{"Chugging barrel", "Chugging barrel (l)"} {
			api.OnItemActionNamed(barrel,
				map[string]plugins.ItemActionHandler{
					"Chug": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						drunk := chuggingDrink197(p)
						if len(drunk) == 0 {
							p.SendMessage("Your chugging barrel is empty.")
							return true
						}
						for _, family := range drunk {
							api.EmitCustomEvent("potions:drunk",
								map[string]any{"player": p,
									"family": family, "doses": 1})
						}
						p.SendMessage("You chug a dose of every potion in the barrel.")
						return true
					},
					"Check": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						stored := chuggingDoses197(p)
						if len(stored) == 0 {
							p.SendMessage("Your chugging barrel is empty.")
							return true
						}
						for family, doses := range stored {
							p.SendMessage(fmt.Sprintf(
								"%s: %d doses.", family, doses))
						}
						return true
					},
					"Empty": func(event *plugins.PluginItemActionEvent) bool {
						setChuggingDoses197(event.Player, map[string]int{})
						event.Player.SendMessage("You empty the chugging barrel.")
						return true
					},
				}, nil)
		}
		// Filling: use a potion on the barrel.
		api.OnItemOnItem(
			func(event *plugins.PluginItemOnItemEvent) {
				p := event.Player
				if !strings.Contains(strings.ToLower(
					p.ItemName(event.UsedWithItemID)), "chugging barrel") {
					return
				}
				name := p.ItemName(event.UsedItemID)
				if name == "" || strings.Contains(
					strings.ToLower(name), "barrel") {
					return
				}
				doses := 4
				if strings.Contains(name, "(3)") {
					doses = 3
				} else if strings.Contains(name, "(2)") {
					doses = 2
				} else if strings.Contains(name, "(1)") {
					doses = 1
				}
				family := strings.TrimSpace(
					strings.Split(name, "(")[0])
				if chuggingAdd197(p, family, doses) == 0 {
					p.SendMessage("The barrel can't hold any more of that.")
					event.Handled = true
					return
				}
				take194(p, event.UsedItemID, 1)
				p.SendMessage("You pour the " + family +
					" into the chugging barrel.")
				event.Handled = true
			}, nil)
	},
}

// --- Pets -----------------------------------------------------------------

type petDef197 struct {
	enumName string
	itemID   int
	petID    int
	skill    int // -1 when not a skilling pet
	chance   int // 1-in-N base for skilling pets
}

var petDefs197 = []petDef197{
	{"HERON", 13320, 6722, game.SkillFishing, 5000},
	{"BEAVER", 13322, 6717, game.SkillWoodcutting, 72321},
	{"ROCK_GOLEM", 13321, 6718, game.SkillMining, 74161},
	{"GIANT_SQUIRREL", 20659, 7334, game.SkillAgility, 35000},
	{"TANGLEROOT", 20661, 7335, game.SkillFarming, 75777},
	{"ROCKY", 20663, 7336, game.SkillThieving, 25722},
	{"BABY_CHINCHOMPA", 13259, 6719, game.SkillHunter, 98304},
	{"RIFT_GUARDIAN", 20665, 7352, game.SkillRunecrafting, 1798000},
	{"BLOODHOUND", 19730, 7237, -1, 0},
	{"ABYSSAL_ORPHAN", 13262, 5884, -1, 0},
	{"DARK_CORE", 12816, 318, -1, 0},
	{"VORKI", 21992, 8029, -1, 0},
	{"JAL_NIB_REK", 21291, 7675, -1, 0},
	{"HERBI", 21509, 8496, -1, 0},
	{"BABY_MOLE", 12646, 6635, -1, 0},
	{"PRINCE_BLACK_DRAGON", 12653, 6636, -1, 0},
	{"KALPHITE_PRINCESS", 12647, 6637, -1, 0},
	{"KRAKEN", 12655, 6640, -1, 0},
	{"PENANCE_PRINCESS", 12703, 6642, -1, 0},
	{"CHAOS_ELEMENTAL_JR", 11995, 2055, -1, 0},
	{"VETION_JR", 13179, 5536, -1, 0},
	{"SCORPIAS_OFFSPRING", 13181, 5561, -1, 0},
	{"CALLISTO_CUB", 13178, 5558, -1, 0},
	{"VENENATIS_SPIDERLING", 13177, 5557, -1, 0},
	{"SUPREME_HATCHLING", 12643, 6628, -1, 0},
	{"PRIME_HATCHLING", 12644, 6629, -1, 0},
	{"REX_HATCHLING", 12645, 6630, -1, 0},
	{"CHICK_ARRA", 12649, 6631, -1, 0},
	{"GENERAL_AWWDOR", 12650, 6632, -1, 0},
	{"KRIL_TINYROTH", 12652, 6634, -1, 0},
	{"SKOTOS", 21273, 7676, -1, 0},
	{"IKKLE_HYDRA", 22746, 8493, -1, 0},
	{"SRARACHA", 23495, 2144, -1, 0},
	{"SMOLCANO", 23760, 8739, -1, 0},
	{"LITTLE_NIGHTMARE", 24491, 9409, -1, 0},
	{"YOUNGLLEF", 23757, 8738, -1, 0},
	{"NEXLING", 26348, 11284, -1, 0},
	{"LIL_CREATOR", 25348, 10895, -1, 0},
	{"SCURRY", 28801, 12463, -1, 0},
	{"NID", 29836, 13683, -1, 0},
	{"WISP", 28246, 12191, -1, 0},
	{"BUTCH", 28248, 12193, -1, 0},
	{"BARON", 28250, 12195, -1, 0},
	{"LILVIATHAN", 28252, 12197, -1, 0},
	{"MUPHIN", 27590, 12014, -1, 0},
	{"SMOL_HEREDIT", 28960, 12503, -1, 0},
	{"TUMEKENS_GUARDIAN", 27352, 11812, -1, 0},
}

func petByItem197(itemID int) (petDef197, bool) {
	for _, def := range petDefs197 {
		if def.itemID == itemID {
			return def, true
		}
	}
	return petDef197{}, false
}

func petBySkill197(skill int) (petDef197, bool) {
	for _, def := range petDefs197 {
		if def.skill == skill && def.chance > 0 {
			return def, true
		}
	}
	return petDef197{}, false
}

// petOwned197: held, following, or insured with Probita.
func petOwned197(p *game.Player, itemID int) bool {
	if p == nil {
		return false
	}
	if held194(p, itemID) > 0 {
		return true
	}
	if attrInt194(p, "pets:current-item") == itemID {
		return true
	}
	rows, _ := p.GetAttribute("pets:insured").([]any)
	for _, row := range rows {
		if attrNumber(row) == itemID {
			return true
		}
	}
	return false
}

func petInsure197(p *game.Player, itemID int) {
	if petOwned197(p, itemID) && held194(p, itemID) == 0 {
		return
	}
	rows, _ := p.GetAttribute("pets:insured").([]any)
	p.SetAttribute("pets:insured", append(rows, itemID))
}

// petAward197 gives a pet: inventory when there's room and
// it isn't owned, otherwise Probita insurance.
func petAward197(p *game.Player, itemID int) bool {
	def, ok := petByItem197(itemID)
	if p == nil || !ok {
		// Unknown pet item: still hand it over upstream-style.
		if p != nil && itemID > 0 && !petOwned197(p, itemID) {
			give194(p, itemID, 1)
			petInsure197(p, itemID)
			return true
		}
		return false
	}
	if petOwned197(p, itemID) {
		p.SendMessage("You have a funny feeling like you would have been followed...")
		return false
	}
	give194(p, itemID, 1)
	petInsure197(p, itemID)
	p.SendMessage("You have a funny feeling like you're being followed.")
	_ = def
	return true
}

// petSkillingRoll197 rolls a skilling pet: chance scales
// with level and the resource's pet base (upstream core).
func petSkillingRoll197(p *game.Player, skill, petBase int, roll float64) bool {
	def, ok := petBySkill197(skill)
	if !ok || p == nil {
		return false
	}
	base := petBase
	if base <= 0 {
		base = def.chance
	}
	level := skillLevel194(p, skill)
	denominator := float64(base) / (1 + float64(level)/100)
	if denominator < 1 {
		denominator = 1
	}
	if roll >= 1/denominator {
		return false
	}
	return petAward197(p, def.itemID)
}

var PetsPlugin = plugins.Plugin{
	Name:        "Pets",
	Description: "Pet followers: summoning, dismissing, item-backed ownership, storage, Probita reclaim, Metamorphosis variants and pet-specific behaviour.",
	Register: func(api *plugins.Api) {
		instance.remember("Pets", api)
		api.PersistAttribute("pets:current-item", 0)
		api.PersistAttribute("pets:insured", []any{})
		registerPets205(api)
		// Gap fixes: askers across the tree, no answerer.
		api.OnCustomEvent("pets:definitions", func(payload any) {
			if m, ok := payload.(map[string]any); ok {
				rows := []any{}
				for _, def := range petDefs197 {
					rows = append(rows, map[string]any{
						"enumName": def.enumName, "itemId": def.itemID,
						"petId": def.petID, "houseNpcId": def.petID,
						"familyItemId": def.itemID})
				}
				m["pets"] = rows
				return
			}
			// Typed request (upstreamdelta): fill Pets by
			// reflection so the row type stays theirs.
			v := reflect.ValueOf(payload)
			if v.Kind() == reflect.Pointer && !v.IsNil() {
				v = v.Elem()
			}
			if v.Kind() != reflect.Struct {
				return
			}
			field := v.FieldByName("Pets")
			if !field.IsValid() || !field.CanSet() ||
				field.Kind() != reflect.Slice {
				return
			}
			rows := reflect.MakeSlice(field.Type(), 0, len(petDefs197))
			for _, def := range petDefs197 {
				row := reflect.New(field.Type().Elem()).Elem()
				if f := row.FieldByName("EnumName"); f.IsValid() && f.CanSet() {
					f.SetString(def.enumName)
				}
				if f := row.FieldByName("ItemID"); f.IsValid() && f.CanSet() {
					f.SetInt(int64(def.itemID))
				}
				rows = reflect.Append(rows, row)
			}
			field.Set(rows)
		})
		api.OnCustomEvent("pets:current", func(payload any) {
			p := payloadPlayer197(payload)
			if p == nil {
				return
			}
			if npc, ok := p.GetAttribute("pets:current").(*game.NPC); ok &&
				npc != nil && npc.IsRegistered() {
				setPayloadField197(payload, "Pet", npc)
				if m, ok := payload.(map[string]any); ok {
					m["pet"] = npc
				}
			}
		})
		api.OnCustomEvent("pets:award", func(payload any) {
			p := payloadPlayer197(payload)
			itemID := payloadFieldInt197(payload, "ItemId")
			if itemID == 0 {
				itemID = payloadFieldInt197(payload, "ItemID")
			}
			if m, ok := payload.(map[string]any); ok {
				if name, _ := m["pet"].(string); name != "" && itemID == 0 {
					// Named award (jal-nib precedent).
					for _, def := range petDefs197 {
						if strings.EqualFold(
							strings.ReplaceAll(def.enumName, "_", "-"),
							name) {
							itemID = def.itemID
						}
					}
				}
			}
			if petAward197(p, itemID) {
				setPayloadField197(payload, "Awarded", true)
			}
		})
		api.OnCustomEvent("pets:skilling-roll", func(payload any) {
			p := payloadPlayer197(payload)
			skill := payloadFieldInt197(payload, "Skill")
			base := payloadFieldInt197(payload, "PetBase")
			if petSkillingRoll197(p, skill, base, randFloat197()) {
				setPayloadField197(payload, "Handled", true)
			}
		})
		api.OnCustomEvent("pets:owns", func(payload any) {
			p := payloadPlayer197(payload)
			if petOwned197(p, payloadFieldInt197(payload, "ItemId")) {
				setPayloadField197(payload, "Owns", true)
				if m, ok := payload.(map[string]any); ok {
					m["owns"] = true
				}
			}
		})
		api.OnCustomEvent("pets:summon", func(payload any) {
			p := payloadPlayer197(payload)
			itemID := payloadFieldInt197(payload, "ItemId")
			if p != nil && itemID > 0 {
				petSummon197(api, p, itemID)
			}
		})
		api.OnCustomEvent("pets:release", func(payload any) {
			p := payloadPlayer197(payload)
			if p != nil {
				petDismiss197(api, p, true)
			}
		})
		// Summon/dismiss from the pet item itself.
		api.OnItemAction(func(event *plugins.PluginItemActionEvent) {
			if event == nil || event.Handled {
				return
			}
			if _, ok := petByItem197(event.ItemID); !ok {
				return
			}
			if event.Option == "Summon" || event.Option == "Drop" {
				petSummon197(api, event.Player, event.ItemID)
				event.Handled = true
			}
		})
		// Probita reclaim.
		api.OnNpcInteraction("Probita",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					rows, _ := p.GetAttribute("pets:insured").([]any)
					if len(rows) == 0 {
						p.SendMessage("Probita: I don't have any pets insured for you.")
						return true
					}
					pairs := []any{}
					for _, row := range rows {
						itemID := attrNumber(row)
						if itemID <= 0 || held194(p, itemID) > 0 {
							continue
						}
						id := itemID
						pairs = append(pairs,
							p.ItemName(itemID)+" (1,000,000 coins)",
							func() {
								if !take194(p, 995, 1000000) {
									p.SendMessage("You need 1,000,000 coins to reclaim that pet.")
									return
								}
								give194(p, id, 1)
								p.SendMessage("Probita returns your pet.")
							})
					}
					if len(pairs) == 0 {
						p.SendMessage("Probita: All your insured pets are with you.")
						return true
					}
					prompt194("Pets", p, "Reclaim which pet?", pairs...)
					return true
				},
			})
	},
}

func petSummon197(api *plugins.Api, p *game.Player, itemID int) {
	def, ok := petByItem197(itemID)
	if !ok || p == nil {
		return
	}
	if attrInt194(p, "pets:current-item") != 0 {
		p.SendMessage("You already have a follower.")
		return
	}
	if held194(p, itemID) > 0 {
		take194(p, itemID, 1)
	}
	p.SetAttribute("pets:current-item", itemID)
	petInsure197(p, itemID)
	if api != nil && def.petID > 0 {
		if npc := api.SpawnNpc(def.petID, p.Location(), p); npc != nil {
			p.SetAttribute("pets:current", npc)
		}
	}
	p.SendMessage("Your pet appears beside you.")
}

func petDismiss197(api *plugins.Api, p *game.Player, returnItem bool) {
	itemID := attrInt194(p, "pets:current-item")
	if itemID == 0 {
		return
	}
	if npc, ok := p.GetAttribute("pets:current").(*game.NPC); ok &&
		npc != nil && api != nil {
		api.RemoveNpc(npc)
	}
	p.SetAttribute("pets:current", nil)
	p.SetAttribute("pets:current-item", 0)
	if returnItem {
		give194(p, itemID, 1)
	}
}
