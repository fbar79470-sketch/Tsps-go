package skillcapes

// MacIsland.SkillCapes.js (191 lines): the way to Mac (Wiki: Mac;
// rsprox captures 3143-3146), west of the Warriors' Guild basement
// ladder. Each step needs a 99:
//
//   - Evergreen tree (Woodcutting, an axe): "You swing your axe at
//     the tree.", and two ticks later it is a stump for about ten
//     ticks. The stump is jumped with 99 Agility (agility shortcut
//     data, not this unit).
//   - Rockslide (Mining, a pickaxe): "You swing your pick at the
//     rock.", then the mined rockslide, jumped with 99 Defence
//     (agility shortcut data).
//   - Boulder (Strength): "You push the boulder out of the way.";
//     it can be walked around.
//   - Old log (Crafting and Construction): Make-raft, then Board
//     the log raft: "You board the raft with trepidation...", the
//     screen fades, and three ticks later "You fall off the raft,
//     onto the beach of the little island, but the raft floats
//     away."
//   - The row boat back: "Do you want to leave the island?", "You
//     board the boat and wave to Mac.", and two ticks later "You
//     row across the lake." on the far shore.
//
// The refusals for a missing 99 and the raft's making have no
// capture (upstream's note).
//
// Loc/npc/seq/varbit ids are the upstream gamevals resolved against
// the rev-242 cache (caches/osrs-242_2026-11-03), named in the
// comments. The axe and pickaxe come from the woodcutting/mining
// units' own query events, as upstream emits them.

import (
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// macObstacleTicks is OBSTACLE_TICKS (MacIsland:25).
	macObstacleTicks = 2
	// macStumpTicks is STUMP_TICKS (MacIsland:26): how long the
	// stump / mined rockslide stands.
	macStumpTicks = 10
	// macRaftVarbitID is the "max_multi_log" varbit (MacIsland:27),
	// resolved from the cache.
	macRaftVarbitID = 4801
	// macRaftMoveTicks / macBoatMoveTicks are RAFT_MOVE_TICKS /
	// BOAT_MOVE_TICKS (MacIsland:30-31).
	macRaftMoveTicks = 3
	macBoatMoveTicks = 2
	// Spam and refusal lines (MacIsland:32-35).
	macChopSpam   = "You swing your axe at the tree."
	macMineSpam   = "You swing your pick at the rock."
	macNoAxe      = "You need an axe to chop down this tree. You do not have an axe which you have the woodcutting level to use."
	macNoPickaxe  = "You need a pickaxe to mine this rock. You do not have a pickaxe which you have the Mining level to use."
	macPushSound  = 69  // PUSH_SOUND (MacIsland:36)
	macPushAnimID = 810 // seq gameval "human_push", resolved from the cache
)

// Island tiles (MacIsland:28-29).
var (
	macIslandBeach = game.Location{X: 2793, Y: 3538, Z: 0} // ISLAND_BEACH
	macFarShore    = game.Location{X: 2726, Y: 3589, Z: 0} // FAR_SHORE
)

// The fade overlay, as the magic mushtrees play it
// (MacIsland:38-42).
const (
	macOverlayAtmosphereUID = (161 << 16) | 1
	macFadeOverlay          = 174
	macFadeScript           = 948
	macFadeCycles           = 50
)

// Loc and npc ids (resolveIds, MacIsland:168-179), gamevals
// resolved against the rev-242 cache.
const (
	macEvergreenLoc      = 27060 // max_evergreen ("Evergreen tree", Chop down)
	macStumpLoc          = 27061 // max_treestump ("Tree stump", Climb-over)
	macRockslideLoc      = 27062 // max_rockslide ("Rockslide", Mine)
	macMinedRockslideLoc = 27063 // max_rockslide1 ("Rockslide", Jump-over)
	macLogLoc            = 27067 // max_log (the old log; multiloc, options from the resolved definition)
	macBoatLoc           = 27066 // max_boat ("Row boat", Board)
	macBoulderNPC        = 6482  // max_boulder ("Boulder")
)

// macSkillNames are the display names needs99 prints (Skill.getName
// upstream), for the five skills this unit gates on.
var macSkillNames = map[string]string{
	"WOODCUTTING":  "Woodcutting",
	"MINING":       "Mining",
	"STRENGTH":     "Strength",
	"CRAFTING":     "Crafting",
	"CONSTRUCTION": "Construction",
}

// macSender is the session seam the island sends through (varbit,
// fade overlay), the charterships precedent.
type macSender interface {
	SendVarbit(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

func macSenderOf(p *game.Player) macSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(macSender)
	return s
}

// macUnit is the MacIsland unit's state: the shared plugin state
// plus injectable seams (tests). Production wires later to the
// Api's TaskManager, objects to the Api's object manager, prompt to
// the multi-chatbox prompt, levelFn/boxFn to common.go's helpers.
type macUnit struct {
	s       *state
	later   func(owner *game.Player, ticks int, action func())
	objects func() plugins.ObjectManagerAPI
	prompt  func(p *game.Player, title string, pairs ...any) bool
	levelFn func(p *game.Player, skillKey string) int
	boxFn   func(p *game.Player, text string)
}

func newMacUnit(s *state) *macUnit {
	u := &macUnit{
		s:       s,
		levelFn: baseLevel,
		boxFn:   messageBox,
	}
	u.later = func(owner *game.Player, ticks int, action func()) {
		if s == nil {
			return
		}
		// s.later fails closed with no TaskManager installed.
		s.later(owner, ticks, action)
	}
	u.objects = func() plugins.ObjectManagerAPI {
		if s == nil || s.api == nil {
			return nil
		}
		return s.api.GetObjectManager()
	}
	u.prompt = func(p *game.Player, title string, pairs ...any) bool {
		if s == nil {
			return false
		}
		return s.menu(p, title, pairs...)
	}
	return u
}

// emit fires a custom event through the shared state, falling back
// to the Api when common.go left emit unset.
func (u *macUnit) emit(name string, payload any) {
	if u.s == nil {
		return
	}
	if u.s.emit != nil {
		u.s.emit(name, payload)
	} else if u.s.api != nil {
		u.s.api.EmitCustomEvent(name, payload)
	}
}

// macFade plays the fade overlay (fade, MacIsland:48-51).
func macFade(p *game.Player, out bool) {
	sender := macSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendSubInterface(macOverlayAtmosphereUID, macFadeOverlay, 1)
	if out {
		sender.SendClientScript(macFadeScript,
			game.ClientScriptInt(0), game.ClientScriptInt(255),
			game.ClientScriptInt(0), game.ClientScriptInt(0),
			game.ClientScriptInt(macFadeCycles))
	} else {
		sender.SendClientScript(macFadeScript,
			game.ClientScriptInt(0), game.ClientScriptInt(0),
			game.ClientScriptInt(0), game.ClientScriptInt(255),
			game.ClientScriptInt(macFadeCycles))
	}
}

// macNeeds99 gates an obstacle on a 99 (needs99, MacIsland:53-58).
func (u *macUnit) macNeeds99(p *game.Player, skillKey, verb string) bool {
	if u.levelFn(p, skillKey) >= maxLevel {
		return true
	}
	p.SendMessage("You need a " + macSkillNames[skillKey] + " level of 99 to " + verb + ".")
	return false
}

// macSwapFor swaps the loc for another for a while, then puts it
// back (swapFor, MacIsland:60-69): the stump, the mined rockslide.
// Without an installed object manager the swap is skipped (named
// gap; the animation and messages still play).
func (u *macUnit) macSwapFor(object plugins.GameObject, id, ticks int) {
	objects := u.objects()
	if objects == nil || object == nil {
		return
	}
	var privateArea *game.PrivateArea
	if pa, ok := object.(interface{ PrivateArea() *game.PrivateArea }); ok {
		privateArea = pa.PrivateArea()
	}
	temp := game.NewGameObject(id, object.Location(), object.Type(), object.Face(), privateArea)
	objects.Deregister(object, false)
	objects.Register(temp, true)
	u.later(nil, ticks, func() {
		objects.Deregister(temp, false)
		objects.Register(object, true)
	})
}

// macChopEvergreen chops the evergreen (chopEvergreen,
// MacIsland:71-85). Always claims the click.
func (u *macUnit) macChopEvergreen(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	p := ev.Player
	if !u.macNeeds99(p, "WOODCUTTING", "chop down this tree") {
		return true
	}
	req := &woodcutting.AxeRequest{Player: p}
	u.emit("woodcutting:axe", req)
	if req.Axe == nil {
		u.boxFn(p, macNoAxe)
		return true
	}
	p.PerformAnimation(req.Axe.AnimationID, 0)
	p.SendMessage(macChopSpam)
	object := ev.Object
	u.later(p, macObstacleTicks, func() {
		p.PerformAnimation(game.ResetAnimationID, 0)
		u.macSwapFor(object, macStumpLoc, macStumpTicks)
	})
	return true
}

// macMineRockslide mines the rockslide (mineRockslide,
// MacIsland:87-101). Always claims the click; the swap lands a
// tick later than the tree's (OBSTACLE_TICKS + 1 upstream).
func (u *macUnit) macMineRockslide(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	p := ev.Player
	if !u.macNeeds99(p, "MINING", "mine this rock") {
		return true
	}
	req := &mining.BestPickaxeRequest{Player: p}
	u.emit("mining:best-pickaxe", req)
	if req.Pickaxe == nil {
		u.boxFn(p, macNoPickaxe)
		return true
	}
	p.PerformAnimation(req.Pickaxe.Animation, 0)
	p.SendMessage(macMineSpam)
	object := ev.Object
	u.later(p, macObstacleTicks+1, func() {
		p.PerformAnimation(game.ResetAnimationID, 0)
		u.macSwapFor(object, macMinedRockslideLoc, macStumpTicks)
	})
	return true
}

// macPushBoulder pushes the boulder (pushBoulder,
// MacIsland:103-111). Always claims the click; the boulder itself
// does not move (it can be walked around).
func (u *macUnit) macPushBoulder(ev *plugins.NpcInteractionEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	p := ev.Player
	if !u.macNeeds99(p, "STRENGTH", "push this boulder") {
		return true
	}
	if ev.NPC != nil {
		loc := ev.NPC.Location()
		p.SetPositionToFace(&loc)
	}
	p.PerformAnimation(macPushAnimID, 0)
	game.SendSoundEffect(p, macPushSound, 1, 0, 255)
	p.SendMessage("You push the boulder out of the way.")
	return true
}

// macRaftVarbit sets the raft multiloc varbit (raftVarbit,
// MacIsland:113-116).
func macRaftVarbit(p *game.Player, value int) {
	if sender := macSenderOf(p); sender != nil {
		sender.SendVarbit(macRaftVarbitID, value)
	}
}

// macCross is the ride (cross, MacIsland:118-130): a fade out, the
// move, a fade back in, movement held throughout.
func (u *macUnit) macCross(p *game.Player, to game.Location, moveTicks int, onArrival func()) {
	movement := p.MovementQueue()
	if movement != nil {
		movement.SetBlockMovement(true)
		movement.Reset(true)
	}
	macFade(p, true)
	u.later(p, moveTicks, func() {
		p.SetLocation(to)
		onArrival()
		macFade(p, false)
		if movement != nil {
			movement.SetBlockMovement(false)
		}
		u.later(p, 2, func() {
			if sender := macSenderOf(p); sender != nil {
				sender.CloseSubInterface(macOverlayAtmosphereUID)
			}
		})
	})
}

// macOldLog handles the old log (oldLog, MacIsland:132-150):
// Make-raft needs 99 Crafting and Construction; Board rides to the
// island. Other options fall through.
func (u *macUnit) macOldLog(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	p := ev.Player
	option := ""
	if ev.HasOption {
		option = ev.Option
	} else if ev.Definition != nil {
		interactions := ev.Definition.Interactions()
		if idx := ev.ClickType - 1; idx >= 0 && idx < len(interactions) {
			option = interactions[idx]
		}
	}
	switch strings.ToLower(option) {
	case "make-raft":
		if !u.macNeeds99(p, "CRAFTING", "make a raft") || !u.macNeeds99(p, "CONSTRUCTION", "make a raft") {
			return true
		}
		macRaftVarbit(p, 1)
		p.SendMessage("You make a raft out of the old log.")
		return true
	case "board":
		p.SendMessage("You board the raft with trepidation...")
		u.macCross(p, macIslandBeach, macRaftMoveTicks, func() {
			macRaftVarbit(p, 0)
			p.SendMessage("You fall off the raft, onto the beach of the little island, but the raft floats away.")
		})
		return true
	}
	return false
}

// macRowBoat asks about leaving the island (rowBoat,
// MacIsland:152-160). Always claims the click.
func (u *macUnit) macRowBoat(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	p := ev.Player
	u.prompt(p, "Do you want to leave the island?",
		"Yes", plugins.PromptCallback(func(*game.Player, int, string) {
			p.SendMessage("You board the boat and wave to Mac.")
			u.macCross(p, macFarShore, macBoatMoveTicks, func() {
				p.SendMessage("You row across the lake.")
			})
		}),
		"No", plugins.PromptCallback(func(*game.Player, int, string) {}))
	return true
}

// macResetRaft clears the raft varbit at login (resetRaft,
// MacIsland:162-164).
func (u *macUnit) macResetRaft(p *game.Player) {
	if p != nil {
		macRaftVarbit(p, 0)
	}
}

// attachMacIsland wires the MacIsland unit (attachMacIsland,
// MacIsland:181-189). Upstream resolves the ids at attach; the Go
// ids are pre-resolved constants (see the file header).
func attachMacIsland(s *state) {
	if s == nil || s.api == nil {
		return
	}
	u := newMacUnit(s)
	s.api.OnObjectFirstClick([]int{macEvergreenLoc}, u.macChopEvergreen)
	s.api.OnObjectFirstClick([]int{macRockslideLoc}, u.macMineRockslide)
	s.api.OnObjectFirstClick([]int{macLogLoc}, u.macOldLog)
	s.api.OnObjectFirstClick([]int{macBoatLoc}, u.macRowBoat)
	s.api.OnNpcClick([]int{macBoulderNPC}, 1, u.macPushBoulder)
	s.api.OnPlayerLogin(func(ev *plugins.PlayerLoginEvent) {
		if ev != nil {
			u.macResetRaft(ev.Player)
		}
	})
}
