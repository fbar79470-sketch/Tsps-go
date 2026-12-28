// Package slayertower is the Go port of SlayerTower
// (plugins/areas/SlayerTower.plugin.js, 150 lines; Phase 103,
// PHASE103_PLAN.md).
//
// The entrance is one double door: opening either leaf swings
// both and turns the gargoyle statues either side to their
// "open" pose; closing either puts all four back. The basement
// ladder goes between the ground floor and the dark basement,
// whose darkness overlay shows while you're down there without
// a light source. The ivy, windows and spikey chains are
// agility shortcuts (ported with Agility).
//
// Upstream sits under areas/ so its door handler runs before
// objects/Doors; Go claims the leaves through
// OnBeforeObjectInteraction (the Stronghold precedent), so the
// generic Doors toggle never takes them. The ladder claims the
// ladders:climb custom event and asks the ladders mechanism for
// the climb with an explicit destination, exactly as upstream.
//
// The light-source check is Darkness.plugin.js's hasLightSource
// transcribed (its id sets + the Firemaking cape perk query).
// The Darkness plugin itself — Lumbridge Swamp Caves insect
// damage and the attack gate — is not ported here; it stays
// with the queued Lanterns batch.
package slayertower

import (
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	doorX = 3428
	doorY = 3535

	// Object ids (ObjectIdentifiers.ts): DOOR_63/64 closed,
	// DOOR_65/66 open, STATUE_14/15, LADDER_352/353.
	closedLeafWest = 2108
	closedLeafEast = 2111
	openLeafWest   = 2112
	openLeafEast   = 2113
	statueClosed   = 5116
	statueOpen     = 5117
	ladderTop      = 30191
	ladderBottom   = 30192

	darknessVarbit       = 278 // darkness_level
	darknessOverlay      = 97  // darkness_light
	overlayAtmosphereUID = (161 << 16) | 1
)

var (
	statueTiles = []game.Location{
		{X: 3426, Y: 3534, Z: 0},
		{X: 3430, Y: 3534, Z: 0},
	}
	openSounds  = []int{46, 2717, 2717}
	closeSounds = []int{60, 2718, 2718}

	basementLanding = game.Location{X: 3412, Y: 9932, Z: 3}
	basementExit    = game.Location{X: 3417, Y: 3536, Z: 0}
	// Basement bounds: minX, maxX, minY, maxY, plane.
	basementBounds = game.NewBoundary(3392, 3455, 9920, 9983, 3)
)

// leaf is one door leaf placement: id, tile, rotation. Closed
// leaves sit in the doorway (rotation 1); open leaves a tile
// north (rotations 0 and 2).
type leaf struct {
	id   int
	tile game.Location
	face int
}

func leaves(open bool) []leaf {
	if open {
		return []leaf{
			{openLeafWest, game.Location{X: doorX, Y: doorY + 1, Z: 0}, 0},
			{openLeafEast, game.Location{X: doorX + 1, Y: doorY + 1, Z: 0}, 2},
		}
	}
	return []leaf{
		{closedLeafWest, game.Location{X: doorX, Y: doorY, Z: 0}, 1},
		{closedLeafEast, game.Location{X: doorX + 1, Y: doorY, Z: 0}, 1},
	}
}

func isEntranceLeaf(objectID int, loc game.Location, open bool) bool {
	if loc.Z != 0 {
		return false
	}
	for _, l := range leaves(open) {
		if l.id == objectID && l.tile.X == loc.X && l.tile.Y == loc.Y {
			return true
		}
	}
	return false
}

// sender is the per-player packet surface this plugin sends
// through (PacketSender sendSound/sendVarbit/sendSubInterface/
// closeSubInterface); *session.Session satisfies it.
type sender interface {
	SendSound(soundID, volume, delay int)
	SendVarbit(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
}

func senderOf(player *game.Player) sender {
	if player == nil || player.Session == nil {
		return nil
	}
	s, _ := player.Session.(sender)
	return s
}

type shared struct {
	api  *plugins.Api
	emit func(name string, payload any)

	entranceOpen bool
	// shownDark is upstream's WeakMap: whether each player in
	// the basement is being shown the dark, so it's sent only
	// on a change. Deleted on leave.
	shownDark map[*game.Player]bool
}

var instance = &shared{shownDark: map[*game.Player]bool{}}

// swing swaps both leaves and turns both statues, as captured,
// and plays the door sounds to the clicking player.
func (s *shared) swing(player *game.Player, open bool) {
	if s.api != nil {
		if objects := s.api.GetObjectManager(); objects != nil {
			for _, l := range leaves(!open) {
				placed := objects.Get(l.id, l.tile)
				if placed == nil {
					placed = game.NewGameObject(l.id, l.tile, 0, l.face, nil)
				}
				objects.Deregister(placed, true)
			}
			for _, l := range leaves(open) {
				objects.Register(game.NewGameObject(l.id, l.tile, 0, l.face, nil), true)
			}
			statue := statueClosed
			if open {
				statue = statueOpen
			}
			for _, tile := range statueTiles {
				objects.Register(game.NewGameObject(statue, tile, 10, 2, nil), true)
			}
		}
	}
	if snd := senderOf(player); snd != nil {
		sounds := closeSounds
		if open {
			sounds = openSounds
		}
		for _, sound := range sounds {
			snd.SendSound(sound, 1, 0)
		}
	}
	s.entranceOpen = open
}

// handleDoor claims the entrance leaves before generic Doors:
// Open on a closed leaf swings both open, Close on an open leaf
// swings both shut; a redundant click (already in that state)
// still claims without re-swinging, as upstream.
func (s *shared) handleDoor(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	objectID := event.ObjectID
	if objectID == 0 && event.Object != nil {
		objectID = event.Object.ID()
	}
	switch event.Option {
	case "open":
		if !isEntranceLeaf(objectID, event.Location, false) {
			return
		}
		if !s.entranceOpen {
			s.swing(event.Player, true)
		}
		event.Handled = true
	case "close":
		if !isEntranceLeaf(objectID, event.Location, true) {
			return
		}
		if s.entranceOpen {
			s.swing(event.Player, false)
		}
		event.Handled = true
	}
}

// claimBasementLadder is the ladders:climb claim: the reach
// animation both ways and the landing a tick later (the ladders
// mechanism owns both; ladders:climbUp plays animation 828,
// which the capture shows going down too).
func (s *shared) claimBasementLadder(payload any) {
	req, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || req == nil {
		return
	}
	var destination game.Location
	switch req.ObjectID {
	case ladderTop:
		destination = basementLanding
	case ladderBottom:
		destination = basementExit
	default:
		return
	}
	req.Handled = true
	if s.emit != nil {
		s.emit("ladders:climbUp", &ladders.ClimbEvent{
			Player:      req.Player,
			Destination: &destination,
		})
	}
}

func showDarkness(player *game.Player, dark bool) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	if dark {
		snd.SendVarbit(darknessVarbit, 1)
		snd.SendSubInterface(overlayAtmosphereUID, darknessOverlay, 1)
	} else {
		snd.SendVarbit(darknessVarbit, 0)
		snd.CloseSubInterface(overlayAtmosphereUID)
	}
}

func (s *shared) updateDarkness(player *game.Player) {
	dark := !s.hasLightSource(player)
	if shown, seen := s.shownDark[player]; seen && shown == dark {
		return
	}
	s.shownDark[player] = dark
	showDarkness(player, dark)
}

// basementArea is the dark basement: dim while you're in it
// without a light source. Lighting or putting out a source
// down here lifts or brings back the dim (process re-check).
func (s *shared) basementArea() *game.Area {
	area := game.NewArea("Slayer Tower basement", []game.Boundary{basementBounds})
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			s.updateDarkness(actor.AsPlayer())
		}
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			s.updateDarkness(actor.AsPlayer())
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor == nil || !actor.IsPlayer() {
			return
		}
		player := actor.AsPlayer()
		delete(s.shownDark, player)
		if !logout {
			showDarkness(player, false)
		}
	}
	return area
}

// Plugin is the registered SlayerTower plugin value.
var Plugin = plugins.Plugin{
	Name:        "SlayerTower",
	Description: "Slayer Tower's double-door entrance with its gargoyle statues, and the basement ladder with its dark overlay (lifted by a light source).",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.OnBeforeObjectInteraction(instance.handleDoor)
		api.OnCustomEvent("ladders:climb", instance.claimBasementLadder)
		api.RegisterArea(instance.basementArea())
	},
}

func init() { plugins.Register(Plugin) }
