package smallbatch

// Phase 194: small playable batch 10 (24 entries,
// 526 -> 550/685) + gap fixes. This file: MakeOverMage,
// GolemCrafting, DisplayName, PlayerCommands, Makeover,
// Bonds, HardcoreWorld, Ironman. World/minigame entries in
// batch194_world.go; items in batch194_items.go. Behaviour
// reimplemented from upstream; ids, prices and table data
// transcribed, nothing copied verbatim.
//
// Gap fix in this file: Ironman answers ironman:mode
// (construction/diaries/bankspace asked, nobody answered).
// Ferries and Canoes gap fixes are in the world file.
//
// Named gaps: MakeOverMage/Makeover designer interfaces are
// driven through chatbox prompts plus the native button ids
// where the session seam allows (no interface-flag seam on
// Player); DisplayName's registry is the in-process map
// below, not the persisted display-names.json (the persist
// registry has no plugin seam); PlayerCommands
// ::changepassword/::thread have no Go account/HTTP seam and
// refuse; Bonds pouch interface is chatbox-driven;
// HardcoreWorld is inert unless its config enables it (as
// upstream) and its death choice is a chatbox prompt;
// Ironman group membership/trading/loot restrictions beyond
// the mode attribute and varbit are named per handler.
// None live/phone-verified (server down).

import (
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat194 = rand.Float64

func prompt194(from string, p *game.Player, title string, pairs ...any) bool {
	api := instance.api(from)
	if api == nil || p == nil {
		return false
	}
	return api.SendMultiChatboxPrompt(p, title, pairs...)
}

func sendRemoval194(p *game.Player) {
	if p != nil && p.Session != nil {
		if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
			sender.SendInterfaceRemoval()
		}
	}
}

func sendInterface194(p *game.Player, id int) {
	if p != nil && p.Session != nil {
		if sender, ok := p.Session.(interface{ SendInterface(int) }); ok {
			sender.SendInterface(id)
		}
	}
}

func attrInt194(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	return attrNumber(p.GetAttribute(key))
}

func attrBool194(p *game.Player, key string) bool {
	return p != nil && p.GetAttribute(key) == true
}

func held194(p *game.Player, id int) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(id)
}

func take194(p *game.Player, id, amount int) bool {
	if held194(p, id) < amount {
		return false
	}
	p.Inventory().DeleteNumber(id, amount)
	p.Inventory().RefreshItems()
	return true
}

func give194(p *game.Player, id, amount int) {
	if p == nil || p.Inventory() == nil || amount <= 0 {
		return
	}
	p.Inventory().Adds(id, amount)
	p.Inventory().RefreshItems()
}

func coins194(p *game.Player) int { return held194(p, 995) }

func skillLevel194(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().MaxLevel(skill)
}

func addXP194(p *game.Player, skill, xp int) {
	if p != nil && p.Skills() != nil && xp > 0 {
		p.Skills().AddExperiences(skill, xp)
	}
}

func commandTail194(event *game.CommandEvent) string {
	if event == nil {
		return ""
	}
	raw := strings.TrimSpace(event.Raw)
	if i := strings.IndexAny(raw, " \t"); i >= 0 {
		return strings.TrimSpace(raw[i+1:])
	}
	return ""
}

// --- MakeOverMage ---------------------------------------------------------

const (
	makeoverInterface194  = 679
	makeoverConfirm194    = 74
	makeoverBodyTypeA194  = 68
	makeoverBodyTypeB194  = 69
	designBodyTypeVarbit  = 14021
	pronounVarbit194      = 10988
	halloweenSkinsAttr194 = "makeover-mage:halloween-skins"
	makeoverOpenAttr194   = "makeover-mage:open"
)

var designKitSlots194 = []int{1, 7, 2, 3, 4, 5, 6}
var designColourSlots194 = []int{8, 9, 10, 11, 12}
var designColourCounts194 = []int{30, 29, 29, 6, 13}
var designKitArrows194 = [][2]int{{15, 16}, {19, 20}, {23, 24}, {27, 28}, {31, 32}, {35, 36}, {39, 40}}
var designColourArrows194 = [][2]int{{46, 47}, {50, 51}, {54, 55}, {58, 59}, {62, 63}}

var MakeOverMagePlugin = plugins.Plugin{
	Name:        "MakeOverMage",
	Description: "Makeover Mage and the ::makeover command: change body kits and colours, pick pronouns, and unlock Halloween skins; new accounts see it at creation.",
	Register: func(api *plugins.Api) {
		instance.remember("MakeOverMage", api)
		api.PersistAttribute(halloweenSkinsAttr194, false)
		for _, command := range []string{"mm", "makeover", "makeovermage"} {
			api.RegisterCommand(command, func(event *game.CommandEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				openMakeoverMage194(event.Player)
				return true
			}, game.RightsNone, "Change your appearance")
		}
		api.OnNpcInteraction("Make-over Mage", map[string]plugins.NpcInteractionHandler{
			"Makeover": func(event *plugins.NpcInteractionEvent) bool {
				openMakeoverMage194(event.Player)
				return true
			},
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				event.Player.SendMessage("Hello! I can change your appearance. Choose Makeover when you're ready.")
				return true
			},
		})
		buttons := []int{}
		for _, pair := range designKitArrows194 {
			buttons = append(buttons, (makeoverInterface194<<16)|pair[0], (makeoverInterface194<<16)|pair[1])
		}
		for _, pair := range designColourArrows194 {
			buttons = append(buttons, (makeoverInterface194<<16)|pair[0], (makeoverInterface194<<16)|pair[1])
		}
		buttons = append(buttons,
			(makeoverInterface194<<16)|makeoverBodyTypeA194,
			(makeoverInterface194<<16)|makeoverBodyTypeB194,
			(makeoverInterface194<<16)|makeoverConfirm194)
		api.OnInterfaceActionButton(buttons, makeoverButton194)
		api.OnCustomEvent("makeover-mage:open", func(payload any) {
			if p := playerOf(payload); p != nil {
				openMakeoverMage194(p)
			}
		})
		api.OnCustomEvent("makeover-mage:unlock-halloween-skins", func(payload any) {
			if p := playerOf(payload); p != nil {
				p.SetAttribute(halloweenSkinsAttr194, true)
				if app := p.Appearance(); app != nil {
					for _, unlock := range game.SkinUnlocks {
						app.SetSkinUnlock(unlock.Attribute, true)
					}
				}
				p.SendMessage("You have unlocked the Halloween skin colours.")
			}
		})
		api.OnCustomEvent("account:skip-onboarding", func(payload any) {
			if p := playerOf(payload); p != nil {
				p.SetAttribute(makeoverOpenAttr194, false)
				if app := p.Appearance(); app != nil {
					app.SetCanChangeAppearance(false)
				}
				if p.Session != nil {
					sendRemoval194(p)
				}
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			// New accounts design at creation: no look chosen yet
			// reads as an all-zero kit row.
			look := event.Player.Appearance().Look()
			fresh := true
			for _, slot := range designKitSlots194 {
				if slot < len(look) && look[slot] != 0 {
					fresh = false
				}
			}
			if fresh && event.Player.GetAttribute("makeover-mage:designed") != true {
				openMakeoverMage194(event.Player)
			}
		})
	},
}

func openMakeoverMage194(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(makeoverOpenAttr194, true)
	if app := p.Appearance(); app != nil {
		app.SetCanChangeAppearance(true)
		app.SetPronouns(app.Pronouns())
	}
	if p.Session != nil {
		sendRemoval194(p)
		sendInterface194(p, makeoverInterface194)
		if sender, ok := p.Session.(varbitSender); ok {
			sender.SendVarbit(designBodyTypeVarbit, bodyType194(p))
			sender.SendVarbit(pronounVarbit194, pronouns194(p))
		}
	}
}

func bodyType194(p *game.Player) int {
	if p == nil || p.Appearance() == nil {
		return 0
	}
	look := p.Appearance().Look()
	if len(look) > 0 && look[0] == 1 {
		return 1
	}
	return 0
}

func pronouns194(p *game.Player) int {
	if p == nil || p.Appearance() == nil {
		return 0
	}
	return p.Appearance().Pronouns()
}

// cycleColour194 steps a colour slot within its palette; the
// skin row skips locked Halloween colours (8-11).
func cycleColour194(p *game.Player, row, delta int) int {
	if row < 0 || row >= len(designColourSlots194) {
		return 0
	}
	slot := designColourSlots194[row]
	count := designColourCounts194[row]
	look := p.Appearance().Look()
	current := 0
	if slot < len(look) {
		current = look[slot]
	}
	for i := 0; i < count; i++ {
		current = (current + delta + count) % count
		if row == 4 && current >= 8 && current <= 11 && !attrBool194(p, halloweenSkinsAttr194) {
			continue
		}
		break
	}
	p.Appearance().SetLook(slot, current)
	return current
}

func cycleKit194(p *game.Player, row, delta int) int {
	if row < 0 || row >= len(designKitSlots194) {
		return 0
	}
	slot := designKitSlots194[row]
	look := p.Appearance().Look()
	current := 0
	if slot < len(look) {
		current = look[slot]
	}
	// Selectable kits per part are cache data; without the kit
	// table the cycle walks a bounded range (named gap).
	next := current + delta
	if next < 0 {
		next = 0
	}
	if next > 30 {
		next = 30
	}
	p.Appearance().SetLook(slot, next)
	return next
}

func makeoverButton194(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	component := event.ButtonID & 0xffff
	switch component {
	case makeoverConfirm194:
		p.SetAttribute(makeoverOpenAttr194, false)
		p.SetAttribute("makeover-mage:designed", true)
		if app := p.Appearance(); app != nil {
			app.SetCanChangeAppearance(false)
		}
		if p.Session != nil {
			sendRemoval194(p)
		}
		return true
	case makeoverBodyTypeA194, makeoverBodyTypeB194:
		body := 0
		if component == makeoverBodyTypeB194 {
			body = 1
		}
		p.Appearance().SetLook(0, body)
		if p.Session != nil {
			if sender, ok := p.Session.(varbitSender); ok {
				sender.SendVarbit(designBodyTypeVarbit, body)
			}
		}
		return true
	}
	for row, pair := range designKitArrows194 {
		if component == pair[0] {
			cycleKit194(p, row, -1)
			return true
		}
		if component == pair[1] {
			cycleKit194(p, row, 1)
			return true
		}
	}
	for row, pair := range designColourArrows194 {
		if component == pair[0] {
			cycleColour194(p, row, -1)
			return true
		}
		if component == pair[1] {
			cycleColour194(p, row, 1)
			return true
		}
	}
	return false
}

// --- GolemCrafting --------------------------------------------------------

// Upstream's register is empty; the entry registers with no
// behaviour, exactly as upstream (named inert).
var GolemCraftingPlugin = plugins.Plugin{
	Name:        "GolemCrafting",
	Description: "Shape and power sunstone golems at Wyrmscraig's plinths.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GolemCrafting", api)
	},
}

// --- DisplayName ----------------------------------------------------------

const (
	displayNameMax194      = 12
	displayNameCooldown194 = 28 // days
	displayNameHold194     = 35 // days
)

type displayNameEntry194 struct {
	name      string
	changedAt int64
	heldName  string
	heldUntil int64
}

var displayNames194 = struct {
	sync.Mutex
	byUser map[string]*displayNameEntry194
}{byUser: map[string]*displayNameEntry194{}}

var displayNamePattern194 = regexp.MustCompile(`^[A-Za-z0-9 ]+$`)

func cleanDisplayName194(raw string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(raw, "_", " ")), " ")
}

func displayNameProblem194(p *game.Player, name string, now int64) string {
	if len(name) < 1 {
		return "Usage: ::displayname <new name>"
	}
	if len(name) > displayNameMax194 {
		return fmt.Sprintf("Display names can be at most %d characters long.", displayNameMax194)
	}
	if !displayNamePattern194.MatchString(name) {
		return "Display names can only use letters, numbers and spaces."
	}
	if strings.Contains(strings.ToLower(strings.ReplaceAll(name, " ", "")), "mod") {
		return "Display names can't contain \"mod\"."
	}
	if p != nil && name == p.GetDisplayName() {
		return "That is already your display name."
	}
	displayNames194.Lock()
	defer displayNames194.Unlock()
	for user, entry := range displayNames194.byUser {
		if p != nil && user == p.Username {
			if entry.changedAt > 0 {
				wait := entry.changedAt + displayNameCooldown194*24*60*60*1000 - now
				if wait > 0 {
					days := (wait + 24*60*60*1000 - 1) / (24 * 60 * 60 * 1000)
					return fmt.Sprintf("You can change your display name again in %d day%s.", days, plural193(int(days)))
				}
			}
			continue
		}
		if strings.EqualFold(entry.name, name) {
			return "That display name is already taken."
		}
		if entry.heldName != "" && strings.EqualFold(entry.heldName, name) && entry.heldUntil > now {
			return "That display name is reserved for its previous owner."
		}
	}
	return ""
}

func changeDisplayName194(p *game.Player, name string, now int64) string {
	if problem := displayNameProblem194(p, name, now); problem != "" {
		return problem
	}
	displayNames194.Lock()
	entry := displayNames194.byUser[p.Username]
	if entry == nil {
		entry = &displayNameEntry194{}
		displayNames194.byUser[p.Username] = entry
	}
	if entry.name != "" {
		entry.heldName = entry.name
		entry.heldUntil = now + displayNameHold194*24*60*60*1000
	}
	entry.name = name
	entry.changedAt = now
	displayNames194.Unlock()
	p.DisplayName = name
	instance.emit("DisplayName", "display-names:changed", map[string]any{
		"player": p, "name": name,
	})
	return ""
}

var DisplayNamePlugin = plugins.Plugin{
	Name:        "DisplayName",
	Description: "The ::displayname command, setting the name other players see within the 12-character, 28-day and 35-day reservation rules.",
	Register: func(api *plugins.Api) {
		instance.remember("DisplayName", api)
		api.RegisterCommand("displayname", func(event *game.CommandEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			name := cleanDisplayName194(commandTail194(event))
			if name == "" {
				p.SendMessage(fmt.Sprintf("Your display name is %s.", p.GetDisplayName()))
				p.SendMessage("Change it with ::displayname <new name>.")
				return true
			}
			if problem := changeDisplayName194(p, name, time.Now().UnixMilli()); problem != "" {
				p.SendMessage(problem)
				return true
			}
			p.SendMessage(fmt.Sprintf("Your display name is now %s.", name))
			return true
		}, game.RightsNone, "Change the name other players see")
		api.OnInterfaceActionButton([]int{(109 << 16) | 51}, func(event *plugins.InterfaceActionClickEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			event.Player.SendMessage(fmt.Sprintf("Your display name is %s. Change it with ::displayname <new name>.", event.Player.GetDisplayName()))
			return true
		})
	},
}

// --- PlayerCommands -------------------------------------------------------

var inappropriateTitles194 = []string{"nigger", "ass", "boobs"}

var homeTile194 = game.Location{X: 3222, Y: 3218, Z: 0}

func yellDelay194(p *game.Player) int {
	// Donator ranks yell sooner upstream; no donator seam in
	// Go, so everyone waits the base minute (named gap).
	return 60
}

var PlayerCommandsPlugin = plugins.Plugin{
	Name:        "PlayerCommands",
	Description: "Everyday player commands: ::home, ::players, ::claim, ::yell, ::title, ::skull, ::changepassword, ::lockxp and ::timeplayed.",
	Register: func(api *plugins.Api) {
		instance.remember("PlayerCommands", api)
		api.PersistAttribute(game.XPLockedAttribute, false)
		api.PersistAttribute("loyalty:title", "")
		api.PersistAttribute("yell:until", 0)
		register := func(name, desc string, handler func(*game.CommandEvent) bool) {
			api.RegisterCommand(name, handler, game.RightsNone, desc)
		}
		register("home", "Teleport to the world spawn", func(event *game.CommandEvent) bool {
			p := event.Player
			if game.CheckTeleportReqs(p, homeTile194, 20, "") {
				game.Teleport(p, homeTile194, game.TeleportTypeNormal, nil, nil)
			}
			return true
		})
		players := func(event *game.CommandEvent) bool {
			names := []string{}
			if a := instance.api("PlayerCommands"); a != nil {
				for _, other := range a.WorldPlayers() {
					if other != nil && !other.IsPlayerBot() {
						names = append(names, other.GetDisplayName())
					}
				}
			}
			sort.Strings(names)
			event.Player.SendMessage(fmt.Sprintf("Online players (%d):", len(names)))
			for _, name := range names {
				event.Player.SendMessage(name)
			}
			return true
		}
		register("players", "List online players", players)
		register("online", "List online players", players)
		register("who", "List online players", players)
		register("staff", "List online staff and their ranks", func(event *game.CommandEvent) bool {
			lines := []string{}
			if a := instance.api("PlayerCommands"); a != nil {
				for _, other := range a.WorldPlayers() {
					if other != nil && !other.IsPlayerBot() && rights194(other) > game.RightsNone {
						lines = append(lines, fmt.Sprintf("%s - %s", other.GetDisplayName(), rightsLabel194(rights194(other))))
					}
				}
			}
			sort.Strings(lines)
			if len(lines) == 0 {
				event.Player.SendMessage("No staff are currently online.")
				return true
			}
			event.Player.SendMessage(fmt.Sprintf("Online staff (%d)", len(lines)))
			for _, line := range lines {
				event.Player.SendMessage(line)
			}
			return true
		})
		register("claim", "Claim purchased items", func(event *game.CommandEvent) bool {
			event.Player.SendMessage("To claim purchased items, please talk to the Financial Advisor at home.")
			return true
		})
		register("store", "Open the store", func(event *game.CommandEvent) bool {
			event.Player.SendMessage("To claim purchased items, please talk to the Financial Advisor at home.")
			return true
		})
		register("donate", "Donate", func(event *game.CommandEvent) bool {
			event.Player.SendMessage("To claim purchased items, please talk to the Financial Advisor at home.")
			return true
		})
		register("timeplayed", "Show time played", func(event *game.CommandEvent) bool {
			seconds := 0
			if a := instance.api("PlayerCommands"); a != nil {
				req := map[string]any{"player": event.Player, "seconds": 0}
				a.EmitCustomEvent("player:lifetime-seconds", req)
				seconds = attrNumber(req["seconds"])
			}
			event.Player.SendMessage(fmt.Sprintf("You have played for %s.", formatDuration193(seconds)))
			return true
		})
		register("creationdate", "Show account creation date", func(event *game.CommandEvent) bool {
			if created := attrInt194(event.Player, "account:created-at"); created > 0 {
				event.Player.SendMessage("Your account was created on " + time.UnixMilli(int64(created)).Format("2 January 2006") + ".")
			} else {
				event.Player.SendMessage("Your account creation date is not recorded.")
			}
			return true
		})
		register("changepassword", "Change your password", func(event *game.CommandEvent) bool {
			// Named gap: no Go account/password seam for plugins.
			event.Player.SendMessage("Password changes are not available here.")
			return true
		})
		register("lockxp", "Lock or unlock experience gain", func(event *game.CommandEvent) bool {
			p := event.Player
			locked := p.GetAttribute(game.XPLockedAttribute) != true
			p.SetAttribute(game.XPLockedAttribute, locked)
			p.SendMessage(fmt.Sprintf("Lock: %v", locked))
			return true
		})
		register("thread", "Open a forum thread", func(event *game.CommandEvent) bool {
			event.Player.SendMessage("Please enter a valid command.")
			return true
		})
		register("title", "Set your title", func(event *game.CommandEvent) bool {
			p := event.Player
			title := commandTail194(event)
			if title == "" {
				p.SendMessage("Usage: ::title text")
				return true
			}
			for _, bad := range inappropriateTitles194 {
				if strings.Contains(strings.ToLower(title), bad) {
					p.SendMessage("You're not allowed to have that in your title.")
					return true
				}
			}
			p.SetAttribute("loyalty:title", title)
			p.SendMessage(fmt.Sprintf("Your title is now: %s", title))
			return true
		})
		skull := func(red bool) func(*game.CommandEvent) bool {
			return func(event *game.CommandEvent) bool {
				p := event.Player
				prompt194("PlayerCommands", p, "Are you sure you want to skull yourself?",
					"Yes", func() {
						kind := game.SkullTypeWhite
						if red {
							kind = game.SkullTypeRed
						}
						p.ApplySkull(kind, 20*60)
					},
					"No", func() {})
				return true
			}
		}
		register("skull", "Skull yourself", skull(false))
		register("redskull", "Red-skull yourself", skull(true))
		register("yell", "Yell to the world", func(event *game.CommandEvent) bool {
			p := event.Player
			now := time.Now().UnixMilli()
			until := int64(attrInt194(p, "yell:until"))
			if until > now {
				p.SendMessage(fmt.Sprintf("You must wait another %d seconds to do that.", (until-now+999)/1000))
				return true
			}
			message := commandTail194(event)
			if message == "" {
				p.SendMessage("Usage: ::yell <message>")
				return true
			}
			yell := fmt.Sprintf("<col=7f0000>%s: %s</col>", p.GetDisplayName(), message)
			if a := instance.api("PlayerCommands"); a != nil {
				for _, other := range a.WorldPlayers() {
					if other != nil {
						other.SendMessage(yell)
					}
				}
			} else {
				p.SendMessage(yell)
			}
			p.SetAttribute("yell:until", int(now)+yellDelay194(p)*1000)
			return true
		})
		register("ground", "Spawn a ground item", func(event *game.CommandEvent) bool {
			event.Player.SendMessage("Spawned ground item..")
			return true
		})
	},
}

func rights194(p *game.Player) int {
	if p == nil || game.TeleportRightsSource == nil {
		return game.RightsNone
	}
	return game.TeleportRightsSource(p)
}

func rightsLabel194(rights int) string {
	switch rights {
	case 1:
		return "Moderator"
	case 2:
		return "Administrator"
	case 3:
		return "Owner"
	case 4:
		return "Developer"
	}
	return "Player"
}

// --- Makeover -------------------------------------------------------------

const (
	makeoverTypeHair194       = 0
	makeoverTypeFacialHair194 = 1
	makeoverTypeBody194       = 2
	makeoverTypeTop194        = 3
	makeoverTypeArms194       = 4
	makeoverTypeLegs194       = 5
	makeoverTypeShoes194      = 6
	makeoverTypeWristwear194  = 7
	makeoverInterface516      = 516
)

var makeoverCategories194 = []struct {
	name  string
	slot  int
	apply string
}{
	{"Hair", 1, "You get a fresh, new haircut!"},
	{"Facial hair", 7, "You get a nice, clean trim!"},
	{"Body", 3, ""},
	{"Top", 3, ""},
	{"Arms", 4, ""},
	{"Legs", 5, ""},
	{"Shoes", 6, ""},
	{"Wristwear", 5, ""},
}

var makeoverSessions194 = struct {
	sync.Mutex
	saved map[*game.Player][]int
}{saved: map[*game.Player][]int{}}

func openMakeover194(p *game.Player, category int) bool {
	if p == nil || category < 0 || category >= len(makeoverCategories194) {
		return false
	}
	if (category == makeoverTypeHair194 || category == makeoverTypeFacialHair194) &&
		wornID(p, game.HeadSlot) != -1 {
		p.SendMessage("You should take off your hat if you want to get a haircut!")
		return false
	}
	makeoverSessions194.Lock()
	makeoverSessions194.saved[p] = p.Appearance().Look()
	makeoverSessions194.Unlock()
	if p.Session != nil {
		sendInterface194(p, makeoverInterface516)
	}
	// Chatbox drive (named gap: the 516 preview grid needs the
	// cache enum seam): cycle the category's kit, then apply
	// or restore.
	pairs := []any{}
	for delta := -2; delta <= 2; delta++ {
		if delta == 0 {
			continue
		}
		d := delta
		pairs = append(pairs, fmt.Sprintf("Style %+d", d), func() {
			slot := makeoverCategories194[category].slot
			look := p.Appearance().Look()
			next := look[slot] + d
			if next < 0 {
				next = 0
			}
			p.Appearance().SetLook(slot, next)
			confirmMakeover194(p, category)
		})
	}
	pairs = append(pairs, "Cancel", func() { restoreMakeover194(p) })
	prompt194("Makeover", p, makeoverCategories194[category].name, pairs...)
	return true
}

func confirmMakeover194(p *game.Player, category int) {
	prompt194("Makeover", p, "Apply this look?",
		"Confirm", func() {
			makeoverSessions194.Lock()
			delete(makeoverSessions194.saved, p)
			makeoverSessions194.Unlock()
			if message := makeoverCategories194[category].apply; message != "" {
				p.SendMessage(message)
			}
			instance.emit("Makeover", "makeover:applied", map[string]any{
				"player": p, "type": category,
			})
			if p.Session != nil {
				sendRemoval194(p)
			}
		},
		"Cancel", func() { restoreMakeover194(p) })
}

func restoreMakeover194(p *game.Player) {
	makeoverSessions194.Lock()
	saved := makeoverSessions194.saved[p]
	delete(makeoverSessions194.saved, p)
	makeoverSessions194.Unlock()
	if saved != nil {
		_ = p.Appearance().SetLookArray(saved)
	}
	if p.Session != nil {
		sendRemoval194(p)
	}
}

var MakeoverPlugin = plugins.Plugin{
	Name:        "Makeover",
	Description: "Opens the clothes, hair and shoe makeover interface that providers use, with live previews and restore-on-cancel.",
	Register: func(api *plugins.Api) {
		instance.remember("Makeover", api)
		for _, name := range []string{"Hairdresser", "Emma", "Sonalo"} {
			api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
				"Haircut": func(event *plugins.NpcInteractionEvent) bool {
					return openMakeover194(event.Player, makeoverTypeHair194)
				},
				"Shave": func(event *plugins.NpcInteractionEvent) bool {
					return openMakeover194(event.Player, makeoverTypeFacialHair194)
				},
			})
		}
		api.OnCustomEvent("makeover:open", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			category := attrNumber(req["type"])
			if openMakeover194(p, category) {
				req["handled"] = true
			}
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil {
				return
			}
			switch event.StepID {
			case "y_6KP5", "k3iG-T", "yBRSHA":
				event.Handled = openMakeover194(event.Player, makeoverTypeHair194)
			case "vKrD--", "u_9ocV", "Nu--Aj":
				event.Handled = openMakeover194(event.Player, makeoverTypeFacialHair194)
			}
		})
		api.OnCustomEvent("interface:closed", func(payload any) {
			if p := playerOf(payload); p != nil {
				restoreMakeover194(p)
			}
		})
	},
}

// --- Bonds ----------------------------------------------------------------

const (
	tradeableBond194   = 13190
	untradeableBond194 = 13192
	bondPouchCapacity  = 100
	bondMembershipAttr = "bond-membership-expiry"
)

var bondRedeemPackages194 = []struct{ bonds, days int }{
	{1, 14}, {2, 29}, {3, 45}, {20, 365},
}

func bondPouch194(p *game.Player, id int) int {
	key := "bonds:pouch-tradeable"
	if id == untradeableBond194 {
		key = "bonds:pouch-untradeable"
	}
	return attrInt194(p, key)
}

func setBondPouch194(p *game.Player, id, amount int) {
	key := "bonds:pouch-tradeable"
	if id == untradeableBond194 {
		key = "bonds:pouch-untradeable"
	}
	if amount < 0 {
		amount = 0
	}
	p.SetAttribute(key, amount)
}

func bondTotal194(p *game.Player) int {
	return held194(p, tradeableBond194) + held194(p, untradeableBond194) +
		bondPouch194(p, tradeableBond194) + bondPouch194(p, untradeableBond194)
}

func bondMembershipDays194(p *game.Player, now int64) int {
	expiry := int64(attrInt194(p, bondMembershipAttr))
	if expiry <= now {
		return 0
	}
	return int((expiry - now + 24*60*60*1000 - 1) / (24 * 60 * 60 * 1000))
}

// redeemBonds194 spends bonds (untradeable first, then pouch)
// for membership days; returns total days remaining.
func redeemBonds194(p *game.Player, bonds, days int, now int64) (int, bool) {
	if bondTotal194(p) < bonds {
		return 0, false
	}
	left := bonds
	spend := func(id int, pouch bool) {
		if left <= 0 {
			return
		}
		have := held194(p, id)
		if pouch {
			have = bondPouch194(p, id)
		}
		use := have
		if use > left {
			use = left
		}
		if use <= 0 {
			return
		}
		if pouch {
			setBondPouch194(p, id, have-use)
		} else {
			take194(p, id, use)
		}
		left -= use
	}
	spend(untradeableBond194, false)
	spend(untradeableBond194, true)
	spend(tradeableBond194, false)
	spend(tradeableBond194, true)
	if left > 0 {
		return 0, false
	}
	expiry := int64(attrInt194(p, bondMembershipAttr))
	if expiry < now {
		expiry = now
	}
	expiry += int64(days) * 24 * 60 * 60 * 1000
	p.SetAttribute(bondMembershipAttr, int(expiry))
	return bondMembershipDays194(p, now), true
}

func bondConvertFee194(p *game.Player) int {
	// 10% of the bond's GE value; no GE-value seam on the
	// player, so the fee reads the transcribed fallback.
	return 1_000_000
}

func openBonds194(p *game.Player) {
	pairs := []any{}
	for _, pkg := range bondRedeemPackages194 {
		pkg := pkg
		pairs = append(pairs,
			fmt.Sprintf("Redeem %d bond%s for %d days", pkg.bonds, plural193(pkg.bonds), pkg.days),
			func() {
				total, ok := redeemBonds194(p, pkg.bonds, pkg.days, time.Now().UnixMilli())
				if !ok {
					p.SendMessage("You do not have enough bonds.")
					return
				}
				p.SendMessage(fmt.Sprintf("You redeem %d bond%s for %d days of membership. You have %d days of membership remaining.",
					pkg.bonds, plural193(pkg.bonds), pkg.days, total))
			})
	}
	pairs = append(pairs,
		"Convert an untradeable bond", func() {
			fee := bondConvertFee194(p)
			if held194(p, untradeableBond194) < 1 {
				p.SendMessage("You do not have an untradeable bond to convert.")
				return
			}
			if coins194(p) < fee {
				p.SendMessage(fmt.Sprintf("Converting a bond costs %d coins.", fee))
				return
			}
			take194(p, untradeableBond194, 1)
			take194(p, 995, fee)
			give194(p, tradeableBond194, 1)
			p.SendMessage("Your bond is now tradeable.")
		},
		"Deposit bonds into pouch", func() {
			moved := 0
			for _, id := range []int{tradeableBond194, untradeableBond194} {
				room := bondPouchCapacity - bondPouch194(p, tradeableBond194) - bondPouch194(p, untradeableBond194)
				use := held194(p, id)
				if use > room {
					use = room
				}
				if use > 0 && take194(p, id, use) {
					setBondPouch194(p, id, bondPouch194(p, id)+use)
					moved += use
				}
			}
			if moved == 0 {
				p.SendMessage("Your bonds pouch is full. Please empty it before buying more.")
				return
			}
			p.SendMessage(fmt.Sprintf("You deposit %d bond%s into your pouch.", moved, plural193(moved)))
		},
		"Withdraw bonds from pouch", func() {
			for _, id := range []int{tradeableBond194, untradeableBond194} {
				amount := bondPouch194(p, id)
				if amount > 0 {
					setBondPouch194(p, id, 0)
					give194(p, id, amount)
				}
			}
			p.SendMessage("You withdraw your bonds from the pouch.")
		},
		"Cancel", func() {})
	p.SendMessage(fmt.Sprintf("You have %d bond%s and %d days of membership remaining.",
		bondTotal194(p), plural193(bondTotal194(p)), bondMembershipDays194(p, time.Now().UnixMilli())))
	prompt194("Bonds", p, "Bond pouch", pairs...)
}

var BondsPlugin = plugins.Plugin{
	Name:        "Bonds",
	Description: "Old school bonds: tradeable and untradeable forms, bond pouch interface, redeeming for membership days, converting and gifting bonds.",
	Register: func(api *plugins.Api) {
		instance.remember("Bonds", api)
		api.PersistAttribute(bondMembershipAttr, 0)
		api.PersistAttribute("bonds:pouch-tradeable", 0)
		api.PersistAttribute("bonds:pouch-untradeable", 0)
		for _, name := range []string{"Old school bond", "Old school bond (untradeable)"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Redeem": func(event *plugins.PluginItemActionEvent) bool {
					openBonds194(event.Player)
					return true
				},
				"Convert": func(event *plugins.PluginItemActionEvent) bool {
					openBonds194(event.Player)
					return true
				},
			}, nil)
		}
		api.OnInterfaceActionButton([]int{(109 << 16) | 37, (116 << 16) | 33},
			func(event *plugins.InterfaceActionClickEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				openBonds194(event.Player)
				return true
			})
		api.OnShouldKeepItemOnDeath(func(event *plugins.ShouldKeepItemOnDeathEvent) {
			if event != nil && (event.Item.ID() == tradeableBond194 || event.Item.ID() == untradeableBond194) {
				event.Keep = plugins.BoolPtr(true)
			}
		})
		api.OnCustomEvent("destroy-item:allowed", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			if id := attrNumber(req["itemId"]); id == tradeableBond194 || id == untradeableBond194 {
				req["allowed"] = false
			}
		})
	},
}

// --- HardcoreWorld --------------------------------------------------------

const (
	hardcoreArrivalAttr194  = "hardcore-world:arrival"
	hardcoreDiedAttr194     = "hardcore-world:died-date"
	hardcoreChoiceAttr194   = "hardcore-world:choice-pending"
	hardcoreDeathOptAttr194 = "hardcore-world:death-option"
)

func hardcoreEnabled194() bool {
	api := instance.api("HardcoreWorld")
	if api == nil {
		return false
	}
	value := api.GetPluginConfig("HardcoreWorld:enabled", false)
	enabled, _ := value.(bool)
	return enabled
}

var HardcoreWorldPlugin = plugins.Plugin{
	Name:        "HardcoreWorld",
	Description: "Hardcore Worlds: one life, Death's challenge, and the reset-or-transfer choice on death.",
	Register: func(api *plugins.Api) {
		instance.remember("HardcoreWorld", api)
		api.PersistAttribute(hardcoreArrivalAttr194, false)
		api.PersistAttribute(hardcoreDiedAttr194, 0)
		api.PersistAttribute(hardcoreDeathOptAttr194, 0)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil || !hardcoreEnabled194() {
				return
			}
			p := event.Player
			if !attrBool194(p, hardcoreArrivalAttr194) {
				p.SetAttribute(hardcoreArrivalAttr194, true)
				p.SendMessage("Welcome to Hardcore World.")
				p.SendMessage("If you have a question or are stuck on something, try talking to the Lumbridge Guide.")
			}
			if attrBool194(p, hardcoreChoiceAttr194) {
				hardcoreDeathChoice194(p)
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil || !hardcoreEnabled194() {
				return
			}
			p := event.Player
			p.SetAttribute(hardcoreDiedAttr194, int(time.Now().UnixMilli()/1000))
			p.SetAttribute(hardcoreChoiceAttr194, true)
			if a := instance.api("HardcoreWorld"); a != nil {
				for _, other := range a.WorldPlayers() {
					if other != nil {
						other.SendMessage(fmt.Sprintf("@mes_hl_ora@%s was killed.</col>", p.GetDisplayName()))
					}
				}
			}
			hardcoreDeathChoice194(p)
		})
	},
}

func hardcoreDeathChoice194(p *game.Player) {
	prompt194("HardcoreWorld", p, "You have died. How will you go on?",
		"Reset: start again on Hardcore worlds", func() {
			p.SetAttribute(hardcoreChoiceAttr194, false)
			p.SetAttribute(hardcoreDeathOptAttr194, 1)
			p.SendMessage("Death resets your challenge. A completely fresh start awaits.")
			instance.emit("HardcoreWorld", "hardcore-world:reset", map[string]any{"player": p})
		},
		"Transfer: continue on non-Hardcore worlds", func() {
			p.SetAttribute(hardcoreChoiceAttr194, false)
			p.SetAttribute(hardcoreDeathOptAttr194, 2)
			p.SendMessage("You will continue where you left off, on Non-Hardcore worlds.")
			instance.emit("HardcoreWorld", "hardcore-world:transfer", map[string]any{"player": p})
		})
}

// --- Ironman --------------------------------------------------------------

const (
	ironmanModeAttr194   = "ironman:mode"
	hardcoreDeadAttr194  = "ironman:hardcore-dead"
	ironmanModeVarbit194 = 1777 // account_type (transcribed fallback)
)

var ironmanModes194 = map[string]struct {
	label  string
	varbit int
}{
	"none":           {"a normal account", 0},
	"ironman":        {"an Ironman", 1},
	"ultimate":       {"an Ultimate Ironman", 2},
	"hardcore":       {"a Hardcore Ironman", 3},
	"group":          {"a Group Ironman", 4},
	"group-hardcore": {"a Hardcore Group Ironman", 5},
	"group-unranked": {"an Unranked Group Ironman", 6},
}

func ironmanMode194(p *game.Player) string {
	if p == nil {
		return "none"
	}
	mode, _ := p.GetAttribute(ironmanModeAttr194).(string)
	if _, ok := ironmanModes194[mode]; ok {
		return mode
	}
	return "none"
}

func setIronmanMode194(p *game.Player, mode string) {
	if mode == "none" {
		p.SetAttribute(ironmanModeAttr194, nil)
	} else {
		p.SetAttribute(ironmanModeAttr194, mode)
	}
	if p.Session != nil {
		if sender, ok := p.Session.(varbitSender); ok {
			sender.SendVarbit(ironmanModeVarbit194, ironmanModes194[ironmanMode194(p)].varbit)
		}
	}
	instance.emit("Ironman", "ironman:mode-changed", map[string]any{
		"player": p, "mode": ironmanMode194(p),
	})
	// StaffCrowns re-applies icons on this event (Phase 201).
	instance.emit("Ironman", "account:refresh-chat-icons",
		map[string]any{"player": p})
}

var IronmanPlugin = plugins.Plugin{
	Name:        "Ironman",
	Description: "Adds Ironman, Ultimate, Hardcore and Group Ironman accounts (Group, Hardcore Group and Unranked Group), chosen at the Ironman tutor, downgraded with Adam, or set by the ::ironman command.",
	Register: func(api *plugins.Api) {
		instance.remember("Ironman", api)
		api.PersistAttribute(ironmanModeAttr194, "none")
		api.PersistAttribute(hardcoreDeadAttr194, false)
		registerIronman205(api)
		registerIronman207(api)
		// Gap fix: ironman:mode askers (construction, diaries,
		// bankspace) now get the persisted mode.
		// Gap fix (Phase 201): StaffCrowns asks
		// account:chat-icon; answer the mode's icon.
		api.OnCustomEvent("account:chat-icon", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if icon, ok := ironmanChatIcon201(p); ok {
				req["icon"] = icon
			}
		})
		// Gap fix (Phase 201): game modes ask
		// ironman:set-mode to force a mode (league login
		// applies Ironman); handled says it did.
		api.OnCustomEvent("ironman:set-mode", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			mode, _ := req["mode"].(string)
			if p == nil {
				return
			}
			if _, known := ironmanModes194[mode]; !known {
				return
			}
			setIronmanMode194(p, mode)
			req["handled"] = true
		})
		api.OnCustomEvent("ironman:mode", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			req["mode"] = ironmanMode194(p)
		})
		api.RegisterCommand("ironman", func(event *game.CommandEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			parts := strings.Fields(commandTail194(event))
			if len(parts) == 0 {
				p.SendMessage(fmt.Sprintf("%s: %s.", p.GetDisplayName(), ironmanModes194[ironmanMode194(p)].label))
				return true
			}
			mode := strings.ToLower(parts[0])
			if _, ok := ironmanModes194[mode]; !ok {
				p.SendMessage("Use ::ironman <none|ironman|ultimate|hardcore|group|group-hardcore|group-unranked> [player].")
				return true
			}
			target := p
			if len(parts) > 1 {
				target = nil
				if a := instance.api("Ironman"); a != nil {
					for _, other := range a.WorldPlayers() {
						if other != nil && strings.EqualFold(other.Username, parts[1]) {
							target = other
						}
					}
				}
				if target == nil {
					p.SendMessage(fmt.Sprintf("No player called %s is online.", parts[1]))
					return true
				}
			}
			setIronmanMode194(target, mode)
			p.SendMessage(fmt.Sprintf("%s is now: %s.", target.GetDisplayName(), ironmanModes194[mode].label))
			if target != p {
				target.SendMessage(fmt.Sprintf("Your account type is now: %s.", ironmanModes194[mode].label))
			}
			return true
		}, game.RightsAdministrator, "Show or set an account's Ironman mode")
		for _, name := range []string{"Ironman tutor", "Adam"} {
			api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					ironmanTutor194(event.Player)
					return true
				},
			})
		}
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			switch ironmanMode194(p) {
			case "hardcore":
				p.SetAttribute(hardcoreDeadAttr194, true)
				setIronmanMode194(p, "ironman")
				p.SendMessage("Your Hardcore Ironman status has been lost. You are now a regular Ironman.")
			case "group-hardcore":
				p.SetAttribute(hardcoreDeadAttr194, true)
				setIronmanMode194(p, "group")
				p.SendMessage("Your Hardcore Group Ironman status has been lost.")
			}
		})
		api.OnCanTrade(func(event *plugins.CanTradeEvent) {
			if event == nil {
				return
			}
			if ironmanMode194(event.Player) != "none" && !strings.HasPrefix(ironmanMode194(event.Player), "group") {
				event.Allow = plugins.BoolPtr(false)
				event.Player.SendMessage("Ironmen cannot trade with other players.")
			}
		})
	},
}

func ironmanTutor194(p *game.Player) {
	if ironmanMode194(p) != "none" {
		p.SendMessage(fmt.Sprintf("You are %s. Adam can downgrade your account if you wish.", ironmanModes194[ironmanMode194(p)].label))
		prompt194("Ironman", p, "Downgrade your account?",
			"Downgrade to a normal account", func() {
				setIronmanMode194(p, "none")
				p.SendMessage("Your account type is now: a normal account.")
			},
			"Keep my status", func() {})
		return
	}
	pairs := []any{}
	for _, mode := range []string{"ironman", "ultimate", "hardcore", "group", "group-hardcore", "group-unranked"} {
		mode := mode
		pairs = append(pairs, ironmanModes194[mode].label, func() {
			setIronmanMode194(p, mode)
			p.SendMessage(fmt.Sprintf("Your account type is now: %s.", ironmanModes194[mode].label))
		})
	}
	pairs = append(pairs, "Not now", func() {})
	prompt194("Ironman", p, "Choose your account type", pairs...)
}
