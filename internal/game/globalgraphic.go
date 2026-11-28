package game

// GlobalGraphicSender is the optional SessionPort extension
// through which tile graphics reach a player's client: the Go
// form of PacketSender.sendGraphic (PacketSender.ts:1217-1224).
// *session.Session implements it (internal/session/
// graphic_sender.go); a session-less player, or a SessionPort
// without the extension, drops the graphic silently, as Player
// .SendVarp drops a varp with no session.
type GlobalGraphicSender interface {
	// SendGraphic plays a graphic on a world tile for this
	// player only.
	SendGraphic(graphicID, height, delay, x, y, level int)
}

// SendGlobalGraphic plays a graphic on a world tile for everyone
// in the source's area who can see it, porting
// PacketSender.sendGlobalGraphic (PacketSender.ts:1226-1234): for
// each network player, skip when the player's area differs from
// the source area or the tile is not viewable from the player's
// location, else sendGraphic. It mirrors PlayAreaSound exactly
// (sounds.go:724-841): the networkPlayers() iteration, the
// area/view checks, and the small sender interface asserted on
// the session — with the source area passed directly (nil =
// main world), because a graphic has no SoundSource entity to
// read it from. A graphic id of 0 or less sends nothing, as a
// sound id of 0 sends nothing in PlayAreaSound.
//
// The bot guard is the same degeneration as PlayAreaSound and
// session.SendGlobalGraphic: all bots skipped (no
// watched/unwatched distinction in Go). Disconnected sessions
// are skipped (SessionPort.IsOpen), as in
// session.SendGlobalGraphic; PlayAreaSound applies no such
// check because TS iterates World.getPlayers(), but a closed
// channel drops the queued packet there, so the gate is
// unobservable either way. Firemaking's tend graphic (2582,
// Logs.Firemaking.js:601) is the first caller.
func SendGlobalGraphic(graphicID, height, delay int, loc Location, sourceArea *Area) {
	if graphicID <= 0 {
		return
	}
	for _, player := range networkPlayers() {
		if player == nil || player.IsBot {
			continue
		}
		if player.Session == nil || !player.Session.IsOpen() {
			continue
		}
		if player.Area() != sourceArea {
			continue
		}
		if !loc.IsViewableFrom(player.Location()) {
			continue
		}
		sendGlobalGraphicTo(player, graphicID, height, delay, loc)
	}
}

// sendGlobalGraphicTo delivers one global-graphic copy through
// the player's session, dropping silently without a
// GlobalGraphicSender session.
func sendGlobalGraphicTo(player *Player, graphicID, height, delay int, loc Location) {
	if player.Session == nil {
		return
	}
	if sender, ok := player.Session.(GlobalGraphicSender); ok {
		sender.SendGraphic(graphicID, height, delay, loc.X, loc.Y, loc.Z)
	}
}
