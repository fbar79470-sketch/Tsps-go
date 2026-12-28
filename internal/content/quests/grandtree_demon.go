package quests

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Grand Tree black-demon scene
// (grandtree/Demon.GrandTree.js, 123 lines): dropping
// through Glough's trapdoor at stage 130 plays the reveal
// cutscene in the cave chamber, then the owner-only black
// demon fights; killing it advances to stage 140.
// Interrupting the cutscene replays the interrupted
// variant; logging back in inside the chamber resumes the
// fight.

var (
	gtDemonChamber      = struct{ minX, maxX, minY, maxY int }{2481, 2495, 9858, 9872}
	gtDemonEntrance     = game.Location{X: 2492, Y: 9863, Z: 0}
	gtGloughIntroAt     = game.Location{X: 2489, Y: 9862, Z: 0}
	gtGloughSpectatorAt = game.Location{X: 2493, Y: 9862, Z: 0}
	gtDemonFloor        = game.Location{X: 2487, Y: 9863, Z: 0}
)

type gtDemonState struct {
	glough   *game.NPC
	demon    *game.NPC
	fighting bool
}

type gtDemonScene struct {
	g      *grandTree
	states map[*game.Player]*gtDemonState
}

func newGtDemonScene(g *grandTree) *gtDemonScene {
	return &gtDemonScene{g: g, states: make(map[*game.Player]*gtDemonState)}
}

func gtInDemonChamber(loc game.Location) bool {
	return loc.Z == 0 &&
		loc.X >= gtDemonChamber.minX && loc.X <= gtDemonChamber.maxX &&
		loc.Y >= gtDemonChamber.minY && loc.Y <= gtDemonChamber.maxY
}

// start drops the player into the chamber and plays the
// reveal.
func (d *gtDemonScene) start(p *game.Player) {
	d.clear(p)
	state := &gtDemonState{}
	d.states[p] = state
	p81Move(p, gtDemonEntrance)
	state.glough = p81SpawnOwner(d.g.api, 1425, gtGloughIntroAt, p)
	if state.glough != nil {
		d.g.scenes.FaceLocation(state.glough, p.Location())
	}
	d.g.scenes.Controls(p, true, true)
	d.g.rt.startTranscript(p, 1425, gtPage,
		"treachery-revealed-glough-s-pet", state.glough)
}

// interrupt replays the interrupted variant when the
// cutscene is clicked out of before the reveal.
func (d *gtDemonScene) interrupt(p *game.Player) {
	state := d.states[p]
	if state == nil || state.fighting {
		return
	}
	d.g.rt.startTranscript(p, 1425, gtPage,
		"treachery-revealed-glough-s-pet-when-clicking-out-of-the-cutscene",
		state.glough)
}

// reveal spawns the demon and hands control back.
func (d *gtDemonScene) reveal(p *game.Player) {
	state := d.states[p]
	if state == nil || state.fighting {
		return
	}
	state.fighting = true
	if state.glough != nil {
		p81MoveNPC(state.glough, gtGloughSpectatorAt)
	}
	state.demon = p81SpawnOwner(d.g.api, gtDemonNPC, gtDemonFloor, p)
	d.g.scenes.Controls(p, false, false)
	if state.demon != nil {
		if combat := state.demon.GetCombat(); combat != nil {
			combat.Attack(&p.Mobile)
		}
	}
}

// resume re-spawns the fight on login inside the chamber.
func (d *gtDemonScene) resume(p *game.Player) {
	if d.g.stage(p) != gtStageTrapdoor || !gtInDemonChamber(p.Location()) {
		return
	}
	if _, ok := d.states[p]; ok {
		return
	}
	state := &gtDemonState{fighting: true}
	d.states[p] = state
	state.glough = p81SpawnOwner(d.g.api, 1425, gtGloughSpectatorAt, p)
	state.demon = p81SpawnOwner(d.g.api, gtDemonNPC, gtDemonFloor, p)
	if state.demon != nil {
		if combat := state.demon.GetCombat(); combat != nil {
			combat.Attack(&p.Mobile)
		}
	}
}

func (d *gtDemonScene) clear(p *game.Player) {
	state := d.states[p]
	if state == nil {
		return
	}
	delete(d.states, p)
	if state.glough != nil {
		d.g.api.RemoveNpc(state.glough)
	}
	if state.demon != nil {
		d.g.api.RemoveNpc(state.demon)
	}
	d.g.scenes.Controls(p, false, false)
}

func (d *gtDemonScene) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "2XcfN8": // dismissed before the reveal
		d.interrupt(p)
	case "TMpqrL": // the reveal
		d.reveal(p)
	}
}

func (d *gtDemonScene) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	state := d.states[p]
	if state == nil || state.fighting {
		return
	}
	switch event.Text {
	case "Glough?":
		d.g.scenes.Camera(p,
			CameraTile{X: 2489, Y: 9865, Height: 400},
			CameraTile{X: gtGloughIntroAt.X, Y: gtGloughIntroAt.Y, Height: 200},
			DefaultCameraRates)
	case "Fool... meet my little friend!":
		if state.demon == nil {
			state.demon = p81SpawnOwner(d.g.api, gtDemonNPC, gtDemonFloor, p)
		}
		d.g.scenes.Camera(p,
			CameraTile{X: 2487, Y: 9866, Height: 400},
			CameraTile{X: gtDemonFloor.X, Y: gtDemonFloor.Y, Height: 200},
			DefaultCameraRates)
	}
}

func (d *gtDemonScene) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NpcID != gtDemonNPC || event.NPC == nil {
		return
	}
	for p, state := range d.states {
		if state.demon != event.NPC {
			continue
		}
		killer := event.Killer
		if killer == nil && len(event.Damagers) > 0 {
			killer = event.Damagers[0]
		}
		if killer != p {
			return
		}
		if d.g.stage(p) == gtStageTrapdoor {
			d.g.quest.SetStage(p, gtStageDemonDefeated)
		}
		d.clear(p)
		return
	}
}

func (d *gtDemonScene) register(api *plugins.Api) {
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnCustomEvent("npc-dialogue:line", d.handleLine)
	api.OnNpcDeath(d.handleNpcDeath)
}

// p81MoveNPC teleports an NPC actor (scene Place).
func p81MoveNPC(npc *game.NPC, to game.Location) {
	if npc == nil {
		return
	}
	npc.SetLocation(to)
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
}
