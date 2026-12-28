// What the Ralos' Rise units share (Common.RalosRise.js):
// the message box every refusal shows, the item box Fill
// opens, the spam line, the Prayer level/points reads, and
// the Zealot's robes count the bowl's shard saving reads.
package ralosrise

import (
	"osrs-go-server/internal/game"
)

// spamChatType is the chat channel for spam lines
// (protocol.ChatTypeSpam, 105 — the game package cannot
// import protocol, so the literal is used; the prayer
// precedent).
const spamChatType = 105

// messageBox shows a message box over the chatbox
// (Common.RalosRise.js messageBox): a statement dialogue
// whose line also lands in the chat log with <br> stripped
// (game.SendStatementDialogue's sendBoxChatLine, verified
// against Dialogue.sendBoxChatLine — the TS test asserts
// the stripped line).
func messageBox(player *game.Player, message string) {
	if player == nil {
		return
	}
	game.SendStatementDialogue(player, message, true)
}

// itemBox shows an item box (objectbox) under owner
// (Common.RalosRise.js itemBox): the Fill box the next
// sacrifice closes. It goes through the dialogue manager
// so the owner token rides the chain, exactly as TS passes
// owner to startDialogues; the line lands in the chat log
// as a message box's does.
func itemBox(player *game.Player, itemID int, message string, owner any) {
	if player == nil {
		return
	}
	manager := player.GetDialogueManager()
	if manager == nil {
		game.SendItemStatementDialogue(player, itemID, message)
		return
	}
	manager.StartDialogues(
		game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, message)),
		owner,
	)
}

// chatboxCloser is the session's owner-scoped chatbox close
// (PacketSender.closeChatboxFor; the sailing precedent).
type chatboxCloser interface {
	CloseChatboxFor(owner any) bool
}

// closeChatboxFor closes owner's chatbox on player, when
// the session supports it.
func closeChatboxFor(player *game.Player, owner any) {
	if player == nil {
		return
	}
	if closer, ok := player.Session.(chatboxCloser); ok {
		closer.CloseChatboxFor(owner)
	}
}

// spam sends a filterable chatbox line (Common.RalosRise.js
// spam: sendTypedMessage(ChatType.SPAM, message)).
func spam(player *game.Player, message string) {
	if player == nil {
		return
	}
	player.SendTypedMessage(spamChatType, message, "")
}

// prayerLevel reads the player's max Prayer level
// (Common.RalosRise.js prayerLevel).
func prayerLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().MaxLevel(game.SkillPrayer)
}

// prayerPoints reads the player's current Prayer points
// (LibationBowl.RalosRise.js prayerPoints).
func prayerPoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillPrayer)
}

// hitpoints reads the player's current Hitpoints level, or
// 0 without a skill manager (the loops' death guard).
func hitpoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

// zealotPieces counts the Zealot's robes pieces worn
// (Common.RalosRise.js zealotPieces): each piece id worn
// in any equipment slot counts once.
func (r *ralos) zealotPieces(player *game.Player) int {
	if r == nil || r.tables == nil || player == nil || player.Equipment() == nil {
		return 0
	}
	worn := make(map[int]bool)
	for _, item := range player.Equipment().Items() {
		if item.IsValid() {
			worn[item.ID()] = true
		}
	}
	pieces := 0
	for _, id := range r.tables.ZealotIDs {
		if worn[id] {
			pieces++
		}
	}
	return pieces
}

// stillStanding reports whether a loop may continue: still
// registered, alive, standing where the loop started, with
// an empty movement queue and no force movement (the
// prayer stillBurying shape — the walk-stop movement
// guard beside the SetSkill Cancel). The movement check
// also reads IsMoving: a one-step route can drain between
// task ticks, so the queue alone misses the walk.
func stillStanding(player *game.Player, location game.Location) bool {
	if player == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
		return false
	}
	if !player.Location().Equals(location) {
		return false
	}
	if mq := player.MovementQueue(); mq != nil && (mq.Size() > 0 || mq.IsMoving()) {
		return false
	}
	return player.ForceMovement() == nil
}

// attributeInt reads a persisted integer attribute (TS
// Number(player.getAttribute(key)) || 0): the save restore
// may hand back int or float64, both read here.
func attributeInt(player *game.Player, key string) int {
	if player == nil {
		return 0
	}
	switch value := player.GetAttribute(key).(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case float32:
		return int(value)
	case uint64:
		return int(value)
	}
	return 0
}
