package sailing

// Generic charting spots, spyglass views and the hint
// markers (Generic.Charting.js, Spyglass.Charting.js,
// Markers.Charting.js).

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// ---------------------------------------------------------------------------
// Generic spots (Generic.Charting.js)
// ---------------------------------------------------------------------------

const (
	seqChartWriting = 13302 // human_sailing_charting_writing01

	alreadyChartedText = "You have already charted this and can get no further information from it."
	chartNoRoomText    = "You don't have enough inventory space."
)

// genericLocNames are locs whose gameval name differs
// from their task's row name (Generic LOC_NAMES).
var genericLocNames = map[string]string{
	"generic_rowboat_port_khazard": "sailing_charting_generic_rowboat_strait_of_khazard",
}

// The two tasks charted by using a Port Sarim loc (the
// Wiki: the board at 3030,3198, the station at 3029,3207)
// (Generic USED_AT_PORT_SARIM).
var usedAtPortSarim = []struct {
	key, name, option string
}{
	{"generic_board_port_sarim", "Notice board", "Inspect"},
	{"generic_salvage_station_port_sarim", "Salvaging station", "Sort-salvage"},
}

const portSarimReach = 3

// The crab statue on Wintumber Island also hands over a
// Medallion fragment (Generic CRAB_STATUE).
const (
	crabStatueKey  = "generic_crab_statue"
	crabStatueItem = 32395 // motd_frag_8
	crabStatueText = "As you inspect the monument, a crab suddenly scuttles up to you and presses a mysterious piece of a medallion into your hands! Before it departs, it moves its pincers in an unusual way, almost as if it's dancing!"
)

func (s *shared) registerChartGeneric() {
	s.api.OnObjectInteraction(s.genericLoc)
	s.api.OnBeforeObjectInteraction(s.portSarimLoc)
}

// genericLoc is a generic spot's Chart click: a loc at
// sea with one option, used from the deck within its
// usual reach (further off the listener refuses and the
// helm is kept).
func (s *shared) genericLoc(event *plugins.ObjectInteractionEvent) {
	if !s.chartData() {
		return
	}
	spot := s.chartState.byLoc[event.ObjectID]
	if spot == nil || event.ClickType != 1 {
		return
	}
	event.Handled = true
	s.chartGeneric(event.Player, spot)
}

// chartGeneric charts a generic spot: the click lets go
// of the helm; then, a tick later when the player was at
// it, the writing animation, the spot's own line and the
// charting.
func (s *shared) chartGeneric(p *game.Player, spot *chartSpot) {
	if s.isCharted(p, spot) {
		p.SendMessage(alreadyChartedText)
		return
	}
	if !s.roomForCrabFragment(p, spot) {
		return
	}
	s.afterHelm(p, func() {
		if s.isCharted(p, spot) || !s.roomForCrabFragment(p, spot) {
			return
		}
		p.PerformAnimation(seqChartWriting, 0)
		if s.completeChart(p, spot, nil) && spot.key == crabStatueKey {
			s.crabFragment(p)
		}
	})
}

// roomForCrabFragment: the crab statue's fragment needs a
// free slot; with none the statue stays uncharted, so
// charting it again later still hands the fragment over.
func (s *shared) roomForCrabFragment(p *game.Player, spot *chartSpot) bool {
	if spot.key != crabStatueKey || p.Inventory().GetFreeSlots() > 0 {
		return true
	}
	p.SendMessage(chartNoRoomText)
	return false
}

func (s *shared) crabFragment(p *game.Player) {
	inventory := p.Inventory()
	before := inventory.GetAmount(crabStatueItem)
	inventory.AddItem(game.NewItem(crabStatueItem, 1))
	if inventory.GetAmount(crabStatueItem) <= before {
		return
	}
	s.emitEvent("collection-log:obtain", map[string]any{"player": p, "itemId": crabStatueItem})
	chain := game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, crabStatueItem, crabStatueText))
	p.GetDialogueManager().StartDialogues(chain)
}

// portSarimLoc: the board's Inspect and the station's
// Sort-salvage chart their task first, then go on as
// usual (the before-hook does not claim the click).
func (s *shared) portSarimLoc(event *plugins.ObjectInteractionEvent) {
	if event.Definition == nil || !s.chartData() {
		return
	}
	name := event.Definition.Name()
	for _, used := range usedAtPortSarim {
		if used.name != name || !equalFoldOption(used.option, event.Option) {
			continue
		}
		spot := s.spotByKey(used.key)
		x, y, ok := spotLocation(spot)
		if !ok {
			return
		}
		if chebyshev(event.Location.X, event.Location.Y, x, y) > portSarimReach {
			return
		}
		if !s.isCharted(event.Player, spot) {
			s.completeChart(event.Player, spot, nil)
		}
		return
	}
}

func equalFoldOption(want, got string) bool {
	return len(want) == len(got) && foldASCII(want) == foldASCII(got)
}

func foldASCII(text string) string {
	out := []byte(text)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + ('a' - 'A')
		}
	}
	return string(out)
}

// ---------------------------------------------------------------------------
// Markers (Markers.Charting.js)
// ---------------------------------------------------------------------------

// The hint markers over the spyglass views and current
// ducks' starts: plain locs live adds with the zone,
// charted or not (loc_add_change of 59281/59282, shape
// 10, rotation 0).
var chartMarkerLocs = map[string]int{
	"spyglass":     59281,
	"current_duck": 59282,
}

const chartShapeCentrepiece = 10

func (s *shared) placeChartMarkers() {
	if s.addObject == nil {
		return
	}
	for typ, id := range chartMarkerLocs {
		for _, spot := range s.spotsOfType(typ) {
			if spot.row == nil || !spot.row.Marker {
				continue
			}
			x, y, ok := spotLocation(spot)
			if !ok {
				continue
			}
			s.addObject(game.NewGameObject(id, game.Location{X: x, Y: y, Z: 0}, chartShapeCentrepiece, 0, nil), true)
		}
	}
}

// ---------------------------------------------------------------------------
// Spyglass views (Spyglass.Charting.js)
// ---------------------------------------------------------------------------

const (
	itemSpyglass    = 31803
	spyglassInspect = "This spyglass can be used to observe specific points of interest throughout the seas. These observations will then be added to your sea charts."

	seqTelescope      = 13301 // human_sailing_charting_telescope01
	nothingNearby     = "There isn't anything nearby worth looking at."
	spyglassViewRange = 7

	spyglassOverlayGroup = 936 // sailing_spyglass
	spyglassFadeUID      = (spyglassOverlayGroup << 16) | 4
	scriptFadeComponent  = 7059
	xpDropsUID           = (161 << 16) | 9
	xpDropsGroup         = 122
	spyglassFadeCycles   = 50

	spyglassFirstShotTicks = 3
	spyglassOverlayTicks   = 2
	spyglassRestoreTicks   = 3
	spyglassChartTicks     = 2
)

// The variables live sets for the view and puts back
// after it (Spyglass CUTSCENE_VARBITS).
var spyglassCutsceneVarbits = []struct {
	name  string
	value int
}{
	{"fov_clamp", 3},
	{"cutscene_status", 1},
	{"gravestone_tli_hide", 1},
	{"draw_distance_max_override", 1},
	{"option_hide_rooftops_override", 1},
}

// spyglassView is a view in progress (Spyglass viewing).
type spyglassView struct {
	spot *chartSpot
}

type cameraSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func (s *shared) registerChartSpyglass() {
	s.api.OnItemActionNamed("Spyglass", map[string]plugins.ItemActionHandler{
		"Look-through": func(event *plugins.PluginItemActionEvent) bool {
			s.spyglassLookThrough(event.Player)
			return true
		},
		"Inspect": func(event *plugins.PluginItemActionEvent) bool {
			chartInspect(event.Player, itemSpyglass, spyglassInspect)
			return true
		},
	}, nil)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		delete(s.ensureChart().viewing, event.Player)
	})
}

// spyglassViewNear is the nearest uncharted view whose
// marker is within reach of the player (Spyglass
// viewNear).
func (s *shared) spyglassViewNear(p *game.Player) *chartSpot {
	here := s.boatRootLocation(p)
	var best *chartSpot
	bestDistance := 1 << 30
	for _, spot := range s.spotsOfType("spyglass") {
		x, y, ok := spotLocation(spot)
		if !ok || spot.row.View == nil || s.isCharted(p, spot) {
			continue
		}
		distance := chebyshev(x, y, here.X, here.Y)
		if distance <= spyglassViewRange && distance < bestDistance {
			best = spot
			bestDistance = distance
		}
	}
	return best
}

// spyglassLater runs action after ticks while the view is
// still on; a click doesn't cancel it (Spyglass later).
func (s *shared) spyglassLater(p *game.Player, view *spyglassView, ticks int, action func()) {
	s.chartLater(ticks, func() {
		if s.ensureChart().viewing[p] == view && p.IsRegistered() {
			action()
		}
	})
}

func (s *shared) spyglassFadeScreen(p *game.Player, out bool) {
	s.fade(p, out, fadeCycles, true)
	s.emitEvent("boss-hud:reset", map[string]any{"player": p})
}

// spyglassLockHud closes the XP drops and hides NPC and
// ground item options for the view. The side tabs live
// closes too (the random-events Teleports hideTabs);
// that content is not ported, so the tabs stay up — the
// one degraded leg of every spyglass view (§1.6).
func (s *shared) spyglassLockHud(p *game.Player) {
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(protocol.EncodeHideNpcOps(true))
		w.SendPacket(protocol.EncodeHideObjOps(true))
	}
	closeSubInterface(p, xpDropsUID)
}

// spyglassUnlockHud puts back what lockHud took away,
// with the sailing sidepanel back on the combat tab if
// it was shown.
func (s *shared) spyglassUnlockHud(p *game.Player) {
	if enabled, _ := p.GetAttribute("xp-drops:enabled").(bool); enabled {
		sendSubInterface(p, xpDropsUID, xpDropsGroup, 1)
	}
	// No random-event session can hold the player (that
	// content is unported), so the tabs were never taken.
	if getVarbit(p, varbitSidepanelVisible) == 1 {
		s.showSidepanel(p)
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(protocol.EncodeHideNpcOps(false))
		w.SendPacket(protocol.EncodeHideObjOps(false))
	}
}

// spyglassShoot plays one camera shot: [tick, kind, x, y,
// height, rate, rate2].
func spyglassShoot(p *game.Player, shot []any) {
	if len(shot) < 7 {
		return
	}
	kind, _ := shot[1].(string)
	x, y, height := shotInt(shot[2]), shotInt(shot[3]), shotInt(shot[4])
	motion := protocol.CameraMotionRates(shotInt(shot[5]), shotInt(shot[6]), false)
	sender, ok := p.Session.(cameraSender)
	if !ok {
		return
	}
	if kind == "moveto" {
		sender.SendCameraMoveTo(x, y, height, motion)
	} else {
		sender.SendCameraLookAt(x, y, height, motion)
	}
}

func shotInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func (s *shared) spyglassSetCutscene(p *game.Player, on bool) {
	for _, entry := range spyglassCutsceneVarbits {
		id := s.chartVarbitID(entry.name)
		if id < 0 {
			continue
		}
		value := 0
		if on {
			value = entry.value
		}
		sendVarbit(p, id, value)
	}
}

func spyglassFadeOverlay(p *game.Player, from, to int) {
	sendClientScript(p, scriptFadeComponent,
		game.ClientScriptInt(from), game.ClientScriptInt(to),
		game.ClientScriptInt(spyglassFadeCycles), game.ClientScriptInt(spyglassFadeUID))
}

// spyglassLook plays a view: the telescope animation, the
// fade out, the cutscene variables and first shot at +3,
// the overlay at +5, the shots on their ticks, then the
// overlay fades out, three ticks later the camera, the
// HUD and the screen come back, and two ticks after that
// the view is charted (Spyglass look).
func (s *shared) spyglassLook(p *game.Player, spot *chartSpot) {
	st := s.ensureChart()
	view := &spyglassView{spot: spot}
	st.viewing[p] = view
	p.PerformAnimation(seqTelescope, 0)
	viewRow := spot.row.View
	s.spyglassLater(p, view, 1, func() { s.spyglassFadeScreen(p, true) })
	s.spyglassLater(p, view, spyglassFirstShotTicks, func() {
		s.spyglassSetCutscene(p, true)
		s.spyglassLockHud(p)
	})
	byTick := map[int][][]any{}
	for _, shot := range viewRow.Shots {
		if len(shot) < 1 {
			continue
		}
		dt := shotInt(shot[0])
		byTick[dt] = append(byTick[dt], shot)
	}
	for dt, list := range byTick {
		list := list
		s.spyglassLater(p, view, spyglassFirstShotTicks+dt, func() {
			for _, shot := range list {
				spyglassShoot(p, shot)
			}
		})
	}
	s.spyglassLater(p, view, spyglassFirstShotTicks+spyglassOverlayTicks, func() {
		sendSubInterface(p, overlayAtmosphereUID, spyglassOverlayGroup, 1)
		spyglassFadeOverlay(p, 0, 255)
	})
	end := spyglassFirstShotTicks + viewRow.FadeOut
	s.spyglassLater(p, view, end, func() { spyglassFadeOverlay(p, 255, 0) })
	s.spyglassLater(p, view, end+spyglassRestoreTicks, func() { s.spyglassRestore(p) })
	s.spyglassLater(p, view, end+spyglassRestoreTicks+spyglassChartTicks, func() {
		delete(st.viewing, p)
		closeSubInterface(p, overlayAtmosphereUID)
		if !s.isCharted(p, spot) {
			s.completeChart(p, spot, nil)
		}
	})
}

// spyglassRestore puts the camera, the cutscene
// variables, the HUD and the screen back as they were.
func (s *shared) spyglassRestore(p *game.Player) {
	s.spyglassSetCutscene(p, false)
	if sender, ok := p.Session.(cameraSender); ok {
		sender.SendCameraReset()
	}
	s.spyglassUnlockHud(p)
	s.spyglassFadeScreen(p, false)
}

func (s *shared) spyglassLookThrough(p *game.Player) {
	if s.ensureChart().viewing[p] != nil {
		return
	}
	spot := s.spyglassViewNear(p)
	if spot == nil {
		p.SendMessage(nothingNearby)
		return
	}
	s.afterHelm(p, func() { s.spyglassLook(p, spot) })
}
