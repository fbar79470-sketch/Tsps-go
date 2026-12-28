package agility

import (
	"osrs-go-server/internal/game"
)

// seams.go — the sender helpers for the ObstacleRunner, modeled on
// Thieving's common.go (animate / spam / setVarbit) and the slayer
// varbitSender precedent. The runner is content-package code on
// existing seams (task manager + force movement + senders); nothing
// here invents a wire protocol.
//
// Two gaps are recorded here, not hidden:
//   - Render overrides (setSkillAnimation) have NO Go seam:
//     internal/game/appearance.go documents that no
//     skill-animation state exists in Go. setRender (runner.go)
//     records the override on the run and clears it at finish,
//     but nothing reaches the client until game gains that state.
//   - Object merge / object animation have NO Go producer:
//     internal/protocol/loc.go documents that neither
//     Player.mergeObject nor GameObject.performAnimation exists
//     in Go (the encoders exist, with no producer). The runner
//     records those steps on the run and, when the session
//     implements the optional sender interfaces below, sends
//     them through it — the same optional-extension pattern as
//     the varbit sender.

// spamChatType is the filterable spam chat channel (105), the
// thieving common.go precedent.
const spamChatType = 105

// msgPlain is the plain game-message form of sendMessage
// (ObstacleRunner.Agility.js sendMessage: a string is a game
// message). types.go's msgKind has no plain variant — its zero
// value is msgSpam, matching the TS comment that live sends most
// obstacle lines as spam — so plain lines use this -1 value.
// Builders write {kind: stepMsg, msg: "...", msgKind: msgPlain}
// for a plain line and leave msgKind unset for spam.
const msgPlain msgKind = -1

// varbitReader / varbitSender are the session varbit seams (the
// slayer precedent: the session's GetVarbit/SendVarbit, no-op
// without one).
type varbitReader interface{ GetVarbit(id int) int }
type varbitSender interface{ SendVarbit(id, value int) }

// objectAnimationSender is the optional session extension for
// objAnim steps (ObstacleRunner.Agility.js applyStep: objAnim).
// No Go session implements it yet (see the file header); the
// step is recorded on the run regardless.
type objectAnimationSender interface {
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
}

// objectMergeSender is the optional session extension for merge
// steps (ObstacleRunner.Agility.js applyStep: merge, the legacy
// merge packet). Start/end are client cycles (Player.ts:1111
// mergeObject(object, start, end, bounds)), not tiles. No Go
// session implements it yet (see the file header); the step is
// recorded on the run regardless.
type objectMergeSender interface {
	SendObjectMerge(objID, startCycle, endCycle, minX, minZ, maxX, maxZ int)
}

// getVarbit reads a varbit (0 without a session or reader).
func (s *shared) getVarbit(p *game.Player, id int) int {
	if s == nil || p == nil || p.Session == nil || id < 0 {
		return 0
	}
	if r, ok := p.Session.(varbitReader); ok {
		return r.GetVarbit(id)
	}
	return 0
}

// setVarbit sends a varbit (no-op without a session or sender).
func (s *shared) setVarbit(p *game.Player, id, value int) {
	if s == nil || p == nil || p.Session == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

// schedule schedules a task on the task manager (nil-safe:
// without a manager nothing is scheduled; the thieving
// schedule precedent).
func (s *shared) schedule(task *game.Task) {
	if s == nil || task == nil {
		return
	}
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(task)
	}
}

// spam sends a spam-typed chat line (the obstacle lines that must
// not stack in the chat history).
func spam(player *game.Player, text string) {
	if player == nil || text == "" {
		return
	}
	player.SendTypedMessage(spamChatType, text, "")
}

// message sends a plain chat line.
func message(player *game.Player, text string) {
	if player == nil || text == "" {
		return
	}
	player.SendMessage(text)
}

// mesbox opens a one-line statement dialogue.
func mesbox(player *game.Player, text string) {
	if player == nil || text == "" {
		return
	}
	player.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// itembox opens a statement dialogue showing an item.
func itembox(player *game.Player, itemID int, text string) {
	if player == nil || text == "" {
		return
	}
	player.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text)))
}

// sendMessage sends an obstacle's message in its flavour
// (ObstacleRunner.Agility.js sendMessage): a plain string is a
// game message (msgPlain), {spam} goes to the filterable spam
// channel, {mesbox} is a message box, {itembox: {item, text}}
// is a message box showing an item.
func sendMessage(player *game.Player, text string, kind msgKind, item int) {
	if player == nil || text == "" {
		return
	}
	switch kind {
	case msgPlain:
		message(player, text)
	case msgMesbox:
		mesbox(player, text)
	case msgItembox:
		itembox(player, item, text)
	default:
		spam(player, text)
	}
}

// animate plays an animation on the player with a client-cycle
// delay (ObstacleRunner.Agility.js animate: an id below 0 plays
// the default reset animation, game.ResetAnimationID in Go).
func animate(player *game.Player, id, delay int) {
	if player == nil {
		return
	}
	if id < 0 {
		id = game.ResetAnimationID
	}
	player.PerformAnimation(id, delay)
}

// sound plays a direct sound effect to the player
// (ObstacleRunner.Agility.js applyStep: sound — loops default 1,
// delay in client cycles; volume 1, the woodcutting precedent).
func sound(player *game.Player, id, loops, delay int) {
	if player == nil || id <= 0 {
		return
	}
	if loops <= 0 {
		loops = 1
	}
	game.SendSoundEffect(player, id, loops, delay, 1)
}

// areaSound plays a sound at a tile for every player near it
// (ObstacleRunner.Agility.js applyStep: areaSound — at the
// step's tile, radius default 0; game.PlayAreaSound is the
// positioned form, unlike PlayAreaSoundAt which plays at an
// entity's own tile).
func areaSound(player *game.Player, id int, at game.Location, radius int) {
	if player == nil || id <= 0 {
		return
	}
	game.PlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: id,
		X:       at.X,
		Y:       at.Y,
		Level:   at.Z,
		Radius:  radius,
		Source:  player,
	})
}
