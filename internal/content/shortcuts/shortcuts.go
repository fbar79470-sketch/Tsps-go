// Package shortcuts ports the standalone shortcut/travel
// slices of four otherwise-unported parents (Phase 95,
// PHASE95_PLAN.md): MotherlodeMine crawl + western dark
// tunnel, the Kraken Cove crevice, StrongholdOfSecurity
// Travel, and the TearsOfGuthix chasm. The Agility plugin's
// 322 shortcuts (Phase 58) and generic Ladders (Phase 49)
// already cover the rest; handlers here return false
// outside their own ids/tiles so those keep working.
// Dark-tunnel western tiles and Stronghold ladder ids claim
// through OnBeforeObjectInteraction because Agility/Ladders
// register first (upstream areas/ ordering equivalent).
package shortcuts

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type shared struct{ api *plugins.Api }

func loc(x, y, z int) game.Location { return game.Location{X: x, Y: y, Z: z} }

func alive(p *game.Player) bool {
	return p != nil && p.Skills() != nil && p.Skills().CurrentLevel(game.SkillHitpoints) > 0
}

func level(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(skill)
}

// later is the TS TaskManager.submit(new Task(ticks, player))
// one-shot: run fn after ticks, stop.
func (s *shared) later(ticks int, fn func()) bool {
	if s.api == nil {
		return false
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return false
	}
	tm.Schedule(game.NewTask(ticks, func(int64) bool { fn(); return true }))
	return true
}

func moveTo(p *game.Player, to game.Location) { game.MovePlayerTo(p, to) }

// --- MotherlodeMine (MotherlodeMine.plugin.js crawl /
// squeezeThrough; eastern dark tunnel is Agility's).

const (
	crawlAnim        = 2796
	crawlSound       = 2454
	miningGuildLevel = 60
	shortcutAgility  = 54
)

var crawlRoutes = map[int]struct {
	to          game.Location
	miningGuild bool
}{
	26654: {to: loc(3728, 5692, 0)},
	26655: {to: loc(3060, 9766, 0)},
	30374: {to: loc(3718, 5678, 0)},
	30375: {to: loc(3054, 9744, 0), miningGuild: true},
}

// western dark-tunnel pair, keyed by clicked object tile.
var darkTunnelWest = map[game.Location]game.Location{
	loc(3744, 5642, 0): loc(3745, 5646, 0),
	loc(3745, 5645, 0): loc(3744, 5641, 0),
}

func (s *shared) crawl(e *plugins.ObjectInteractionEvent) bool {
	route, ok := crawlRoutes[e.ObjectID]
	if !ok || e.Player == nil {
		return false
	}
	p := e.Player
	if route.miningGuild && level(p, game.SkillMining) < miningGuildLevel {
		p.SendMessage(fmt.Sprintf("You need a Mining level of %d to access the Mining Guild.", miningGuildLevel))
		return true
	}
	p.PerformAnimation(crawlAnim, 0)
	game.SendSoundEffect(p, crawlSound, 2, 4, 10)
	s.later(1, func() {
		moveTo(p, route.to)
		p.PerformAnimation(game.ResetAnimationID, 0)
	})
	return true
}

func (s *shared) squeezeWest(e *plugins.ObjectInteractionEvent) bool {
	exit, ok := darkTunnelWest[e.Location]
	if !ok || e.Player == nil {
		return false
	}
	p := e.Player
	if level(p, game.SkillAgility) < shortcutAgility {
		p.SendMessage(fmt.Sprintf("You need an Agility level of %d to negotiate this tunnel.", shortcutAgility))
		return true
	}
	p.PerformAnimation(crawlAnim, 0)
	game.SendSoundEffect(p, crawlSound, 2, 4, 10)
	s.later(2, func() {
		moveTo(p, exit)
		p.PerformAnimation(game.ResetAnimationID, 0)
	})
	return true
}

// --- Kraken crevice (bosses/kraken/Crevice.Kraken.js enter/use;
// Private instance entry belongs to the unported boss).

func (s *shared) creviceEnter(e *plugins.ObjectInteractionEvent) bool {
	if e.ObjectID != 537 || e.Location != loc(2280, 10017, 0) || !alive(e.Player) {
		return false
	}
	moveTo(e.Player, loc(2280, 10022, 0))
	return true
}

func (s *shared) creviceUse(e *plugins.ObjectInteractionEvent) bool {
	if e.ObjectID != 538 || e.Location != loc(2280, 10021, 0) || !alive(e.Player) {
		return false
	}
	// Instance.leave is a no-op until the Kraken instance ports.
	moveTo(e.Player, loc(2280, 10016, 0))
	return true
}

// --- StrongholdOfSecurity Travel (Travel.StrongholdOfSecurity.js
// + transcribed stronghold-of-security.json travel fields).

const (
	sosEntranceObject = 20790
	sosBoneChain      = 23732
	sosWarning        = 579
	sosWarningYes     = 17
	sosWarningNo      = 18
	sosWarningDontAsk = 20
	sosWarningVarbit  = 3854
	sosWarningMax     = 15
	sosMainModalOpen  = 2524

	attrClaimed  = "sos.claimed"
	attrPending  = "sos.pending-descent"
	attrDontAsk  = "sos.dont-ask-descent"
	attrWarnings = "sos.descent-warnings"
)

var sosSurface = loc(3081, 3421, 0)

type sosFloor struct {
	arrival, treasure, upTo game.Location
	up                      []int
	down, portal            int // down 0 on floor 4
	portalCombat            int // 0 = none
}

var sosFloors = []sosFloor{
	{arrival: loc(1859, 5243, 0), up: []int{20784}, upTo: sosSurface, down: 20785, portal: 20786, treasure: loc(1914, 5222, 0), portalCombat: 26},
	{arrival: loc(2042, 5245, 0), up: []int{19003}, upTo: loc(1902, 5221, 0), down: 19004, portal: 19005, treasure: loc(2021, 5223, 0), portalCombat: 51},
	{arrival: loc(2123, 5252, 0), up: []int{23705}, upTo: loc(2025, 5218, 0), down: 23706, portal: 23707, treasure: loc(2146, 5287, 0), portalCombat: 76},
	{arrival: loc(2358, 5215, 0), up: []int{23732, 23921}, upTo: loc(2148, 5283, 0), portal: 23922, treasure: loc(2343, 5214, 0)},
}

func sosFloorByDown(id int) int {
	for i, f := range sosFloors {
		if f.down != 0 && f.down == id {
			return i
		}
	}
	return -1
}

func sosFloorByUp(id int) int {
	for i, f := range sosFloors {
		for _, up := range f.up {
			if up == id {
				return i
			}
		}
	}
	return -1
}

func sosFloorByPortal(id int) int {
	for i, f := range sosFloors {
		if f.portal == id {
			return i
		}
	}
	return -1
}

func sosClaimed(p *game.Player, floor int) bool {
	switch v := p.GetAttribute(attrClaimed).(type) {
	case []any:
		for _, x := range v {
			if n, ok := x.(float64); ok && int(n) == floor {
				return true
			}
			if n, ok := x.(int); ok && n == floor {
				return true
			}
		}
	case []int:
		for _, x := range v {
			if x == floor {
				return true
			}
		}
	}
	return false
}

func (s *shared) sosEnter(e *plugins.ObjectInteractionEvent) bool {
	if e.ObjectID != sosEntranceObject || e.Player == nil {
		return false
	}
	bump252(e.Player, sosEntriesAttr252)
	moveTo(e.Player, sosFloors[0].arrival)
	e.Player.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewStatementDialogue(0, "You squeeze through the hole and find a ladder a few feet down leading into the Stronghold of Security.")))
	return true
}

func (s *shared) sosDescend(p *game.Player, floor int) {
	p.SetAttribute(attrPending, nil)
	p.PerformAnimation(828, 0)
	scheduled := s.later(1, func() {
		p.SendMessage("You climb down the ladder to the next level.")
		moveTo(p, sosFloors[floor+1].arrival)
		if floor == 0 && s.api != nil {
			s.api.EmitCustomEvent("diary:task", map[string]any{
				"player": p, "diary": "varrock",
				"task": "enter-the-second-level-of-the-stronghold-of-secu",
			})
		}
	})
	if scheduled {
		bump252(p, sosDescentsAttr252)
	}
}

type sosSender interface {
	SendVarbit(id, value int)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceRemoval()
}

func senderOf(p *game.Player) sosSender {
	if p == nil {
		return nil
	}
	s, _ := p.Session.(sosSender)
	return s
}

func (s *shared) sosClimbDown(e *plugins.ObjectInteractionEvent) bool {
	floor := sosFloorByDown(e.ObjectID)
	if floor < 0 || e.Player == nil {
		return false
	}
	p := e.Player
	if p.GetAttribute(attrDontAsk) == true {
		s.sosDescend(p, floor)
		return true
	}
	p.SetAttribute(attrPending, floor)
	shown := 1
	if n, ok := p.GetAttribute(attrWarnings).(int); ok {
		shown = n + 1
	} else if n, ok := p.GetAttribute(attrWarnings).(float64); ok {
		shown = int(n) + 1
	}
	if shown > sosWarningMax {
		shown = sosWarningMax
	}
	p.SetAttribute(attrWarnings, shown)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(sosWarningVarbit, shown)
		snd.SendInterfaceScriptWithArgs(sosMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	}
	p.SendInterface(sosWarning)
	return true
}

func (s *shared) sosWarningClick(e *plugins.InterfaceActionClickEvent) {
	if e == nil || e.Player == nil {
		return
	}
	group := e.GroupID
	if !e.HasGroupID {
		group = e.ButtonID >> 16
	}
	if group != sosWarning {
		return
	}
	child := e.ChildID
	if !e.HasChildID {
		child = e.ButtonID & 0xffff
	}
	p := e.Player
	if child == sosWarningDontAsk {
		p.SetAttribute(attrDontAsk, p.GetAttribute(attrDontAsk) != true)
		e.Handled = true
		return
	}
	if child != sosWarningYes && child != sosWarningNo {
		return
	}
	e.Handled = true
	pending, ok := p.GetAttribute(attrPending).(int)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	if child == sosWarningYes && ok && pending >= 0 && pending < len(sosFloors)-1 {
		s.sosDescend(p, pending)
	} else {
		p.SetAttribute(attrPending, nil)
	}
}

func (s *shared) sosClimbUp(e *plugins.ObjectInteractionEvent) bool {
	floor := sosFloorByUp(e.ObjectID)
	if floor < 0 || e.Player == nil {
		return false
	}
	p := e.Player
	if e.ObjectID == sosBoneChain {
		p.SendMessage("You shin up the rope, squeeze through a passage then climb a ladder.")
		p.SendMessage("You climb up the ladder which seems to twist and wind in all directions.")
		moveTo(p, sosSurface)
		return true
	}
	if s.api != nil {
		s.api.EmitCustomEvent("ladders:climbUp", map[string]any{
			"player": p, "destination": sosFloors[floor].upTo,
		})
	}
	return true
}

func (s *shared) sosPortal(e *plugins.ObjectInteractionEvent) bool {
	floor := sosFloorByPortal(e.ObjectID)
	if floor < 0 || e.Player == nil {
		return false
	}
	p := e.Player
	f := sosFloors[floor]
	highEnough := f.portalCombat > 0 && p.Skills() != nil && p.Skills().CombatLevel() >= f.portalCombat
	if !sosClaimed(p, floor) && !highEnough {
		bump252(p, sosPortalRefusalsAttr252)
		p.SendMessage("You must have completed this level to take this shortcut.")
		return true
	}
	bump252(p, sosPortalUsesAttr252)
	p.SendMessage("You enter the portal to be whisked through to the treasure room.")
	moveTo(p, f.treasure)
	return true
}

// --- TearsOfGuthix chasm (tearsofguthix/Chasm.TearsOfGuthix.js).

const (
	lightCreatureID = 5435
	sapphireLantern = 4702
	tearsRocksID    = 6672
	floatAcrossAnim = 2048
	climbSlopeAnim  = 2050
	creatureRange   = 10
)

func isCrossingCreature(npc *game.NPC) bool {
	if npc == nil || npc.ContentID() != lightCreatureID {
		return false
	}
	at := npc.Location()
	return at.Z == 2 && at.X >= 3224 && at.X <= 3226 && at.Y >= 9516 && at.Y <= 9518
}

func (s *shared) carry(p *game.Player, dest game.Location, anim, ticks int) {
	start := p.Location()
	dx, dy := dest.X-start.X, dest.Y-start.Y
	dir := 2
	if abs(dx) > abs(dy) {
		if dx > 0 {
			dir = 1
		} else {
			dir = 3
		}
	} else if dy > 0 {
		dir = 0
	}
	if s.api == nil {
		return
	}
	if tm := s.api.GetTaskManager(); tm != nil {
		fm := &game.ForceMovement{Start: start, Delta: loc(dx, dy, 0), Speed: 0, ReverseSpeed: ticks * 30, Direction: dir, Animation: anim}
		tm.Schedule(game.NewForceMovementTask(p, ticks, fm).Task())
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (s *shared) attract(p *game.Player, npc *game.NPC) bool {
	if !isCrossingCreature(npc) || p == nil {
		return false
	}
	if p.Inventory() == nil || !p.Inventory().Contains(sapphireLantern) {
		p.SendMessage("You need a lit sapphire lantern to attract the creature.")
		return true
	}
	s.carry(p, loc(3229, 9505, 2), floatAcrossAnim, 6)
	p.SendMessage("The light creature carries you across the chasm.")
	return true
}

func (s *shared) climbRocks(e *plugins.ObjectInteractionEvent) bool {
	if e.ObjectID != tearsRocksID || e.Player == nil {
		return false
	}
	s.carry(e.Player, loc(3241, 9498, 2), climbSlopeAnim, 2)
	return true
}

// beforeObject claims the interactions Agility/Ladders would
// otherwise take first: western dark tunnel, Stronghold
// ladder ids. Everything else falls through untouched.
func (s *shared) beforeObject(e *plugins.ObjectInteractionEvent) {
	if e == nil || e.Handled {
		return
	}
	switch e.Option {
	case "Open":
		if s.sosDoorOpen(e) {
			e.Handled = true
		}
	case "Enter":
		if s.squeezeWest(e) {
			e.Handled = true
		}
	case "Climb-down":
		if s.sosClimbDown(e) {
			e.Handled = true
		}
	case "Climb-up":
		if s.sosClimbUp(e) {
			e.Handled = true
		}
	}
}

// Plugin is the registered Shortcuts plugin (partial parents;
// see PHASE95_PLAN.md — content count unchanged).
var Plugin = plugins.Plugin{
	Name:        "Shortcuts",
	Description: "Standalone shortcuts: Motherlode crawl/western dark tunnel, Kraken crevice, Stronghold of Security (travel, doors, rewards, skull sceptre), Tears of Guthix chasm.",
	Members:     true,
	Register: func(api *plugins.Api) {
		s := &shared{api: api}
		for _, key := range []string{attrClaimed, attrDontAsk, attrWarnings} {
			api.PersistAttribute(key)
		}
		api.OnBeforeObjectInteraction(s.beforeObject)
		api.OnObjectInteractionNamed("Cave", map[string]plugins.ObjectInteractionHandler{"Enter": s.crawl})
		api.OnObjectInteractionNamed("Tunnel", map[string]plugins.ObjectInteractionHandler{"Exit": s.crawl})
		api.OnObjectInteractionNamed("Crevice", map[string]plugins.ObjectInteractionHandler{
			"Enter": s.creviceEnter, "Use": s.creviceUse,
		})
		api.OnObjectInteractionNamed("Entrance", map[string]plugins.ObjectInteractionHandler{"Climb-down": s.sosEnter})
		api.OnObjectInteractionNamed("Bone Chain", map[string]plugins.ObjectInteractionHandler{"Climb-up": s.sosClimbUp})
		api.OnObjectInteractionNamed("Portal", map[string]plugins.ObjectInteractionHandler{"Use": s.sosPortal})
		api.OnInterfaceActionClick(s.sosWarningClick)
		api.OnNpcInteraction("Light creature", map[string]plugins.NpcInteractionHandler{
			"Attract": func(e *plugins.NpcInteractionEvent) bool { return s.attract(e.Player, e.NPC) },
		})
		api.OnNpcRoute(func(e *plugins.NpcRouteEvent) {
			if isCrossingCreature(e.NPC) {
				e.Range = creatureRange
				e.IgnoreProjectileClip = true
			}
		})
		noted := false
		api.OnItemOnNpc(func(e *plugins.PluginItemOnNpcEvent) {
			if e.ItemID == sapphireLantern && isCrossingCreature(e.Target) {
				e.Handled = s.attract(e.Player, e.Target)
			}
		}, &plugins.ItemUseFilter{Noted: &noted})
		api.OnObjectInteractionNamed("Rocks", map[string]plugins.ObjectInteractionHandler{"Climb": s.climbRocks})
		s.registerStrongholdScoreboard252(api)
		s.registerStronghold(api)
	},
}

func init() { plugins.Register(Plugin) }
