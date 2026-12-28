package construction

import (
	"math/rand"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Hangman — the games-room hangman game
// (Hangman.Construction.js, 191 lines).
//
// Activate says "You activate the hangman game." and the
// hidden word ("Hangman word: _______") to everyone in the
// house, and the mannequin (poh_hangman_armour1) stands in
// for the game. Guess-letter opens poh_hangman in the chatbox
// with the word: a click on a letter guesses it; "Guess"
// switches to picking up to five of the remaining letters
// ("You can only guess five letters."), all of which must be
// in the word, and a second click sends them. A wrong guess
// dresses the mannequin in one more piece (armour1..armour10)
// and plays synth 970; the tenth ends the game. "You've just
// had your turn." stops one player guessing twice running
// while others play. Filling the word in wins: "Hangman word:
// ICEGIANT! <name> is the winner!". Words are the Wiki's list.
// The no-winner ending and its message are this server's
// (Hangman.Construction.js:1-22).
//
// GAP: hideFurniture/showFurniture has no Go form, so the
// mannequin NPC stands on the hangman furniture instead of
// replacing it.

// hangmanInterface components
// (Hangman.Construction.js:8-12).
const (
	hangmanLetters    = 26 // poh_hangman_letter1..26 are components 0..25
	hangmanGuessBtn   = 27
	hangmanGuessBox   = 28
	hangmanWordBox    = 29
	hangmanInstruct   = 31
	hangmanPieces     = 10
	hangmanWrongSound = 970
	hangmanMaxGuess   = 5
)

// hangmanWords is the Wiki's word list
// (Hangman.Construction.js:23-31).
var hangmanWords = []string{
	"ABYSSAL", "ADAMANTITE", "ALKHARID", "ARDOUGNE", "ASGARNIA", "AVANTOE", "BANSHEE", "BARROWS", "BASILISK", "BLOODVELD",
	"BOBTHECAT", "BRIMHAVEN", "BURTHORPE", "CADANTINE", "CAMELOT", "CANIFIS", "CATHERBY", "CHAOSDRUID", "CHAOSDWARF",
	"CHOMPYBIRD", "COCKATRICE", "CRANDOR", "DAGANNOTH", "DORGESHUUN", "DRAGON", "DRAYNOR", "DUSTDEVIL", "DWARFWEED",
	"EDGEVILLE", "ENTRANA", "FALADOR", "FELDIP", "FIREGIANT", "FREMENNIK", "GARGOYLE", "GOBLIN", "GRANDTREE", "GUAMLEAF",
	"GUTANOTH", "GUTHIX", "HELLHOUND", "HIGHWAYMAN", "HILLGIANT", "HOBGOBLIN", "ICEGIANT", "ICEQUEEN", "ICETROLL",
	"ICEWARRIOR", "ICEWOLF", "IRITLEAF", "ISAFDAR", "JOGRE", "KALPHITE", "KANDARIN", "KARAMJA", "KELDAGRIM", "KHAZARD",
	"KWUARM", "LANTADYME", "LLETYA", "LUMBRIDGE", "MARRENTILL", "MENAPHOS", "MISTHALIN", "MITHRIL", "MORTTON", "MORYTANIA",
	"MOSSGIANT", "NECHRYAEL", "NIGHTSHADE", "PALADIN", "PHASMATYS", "PORTSARIM", "PRIFDDINAS", "PYREFIEND", "RANARRWEED",
	"RELLEKKA", "RIMMINGTON", "RUNESCAPE", "RUNITE", "SARADOMIN", "SKELETON", "SNAPDRAGON", "SNAPEGRASS", "SOPHANEM",
	"SOULLESS", "SPIRITTREE", "TARROMIN", "TAVERLEY", "TERRORBIRD", "TIRANNWN", "TOADFLAX", "TORSTOL", "UGTHANKI",
	"UNICORN", "VARROCK", "YANILLE", "ZAMORAK",
}

// hangmanGame is one house's game
// (Hangman.Construction.js:33: house -> { word, found, wrong,
// npc, furniture, last }).
type hangmanGame struct {
	word      string
	found     map[rune]bool
	wrong     int
	npc       *game.NPC
	furniture string
	last      *game.Player
}

var (
	hangmanMu      sync.Mutex
	hangmanGames   = map[*House]*hangmanGame{}
	hangmanPicking = map[*game.Player][]rune{}
)

// hangmanPattern renders the word with found letters shown
// (Hangman.Construction.js pattern:36-38).
func hangmanPattern(word string, found map[rune]bool) string {
	var b strings.Builder
	for _, letter := range word {
		if found[letter] {
			b.WriteRune(letter)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// hangmanGuess applies a guess and reports the outcome
// (Hangman.Construction.js guess:130-158, minus the
// interface effects): won, lost, and whether the guess was
// right. A guess is right only when every letter is in the
// word and not already found.
func hangmanGuess(g *hangmanGame, letters []rune) (won, lost, right bool) {
	if g == nil {
		return false, false, false
	}
	right = true
	for _, letter := range letters {
		if !strings.ContainsRune(g.word, letter) || g.found[letter] {
			right = false
		}
	}
	if right {
		for _, letter := range letters {
			g.found[letter] = true
		}
	} else {
		g.wrong++
	}
	shown := hangmanPattern(g.word, g.found)
	if !strings.Contains(shown, "_") {
		return true, false, right
	}
	if g.wrong >= hangmanPieces {
		return false, true, right
	}
	return false, false, right
}

// activateHangman is Hangman.activate
// (Hangman.Construction.js:45-53).
func activateHangman(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	if buildableKeyForObjectID(ev.ObjectID) != "HANGMAN" {
		return false
	}
	if h.BuildingMode {
		p.SendMessage("You cannot start a game while in building mode.")
		return true
	}
	hangmanMu.Lock()
	_, active := hangmanGames[h]
	hangmanMu.Unlock()
	if active {
		p.SendMessage("A game of hangman is already being played.")
		return true
	}
	offerPrize(p, h, "hangman", func() { startHangman(p, h, ev.Location) }, nil, nil)
	return true
}

// startHangman is Hangman.start
// (Hangman.Construction.js:55-66).
func startHangman(p *game.Player, h *House, at game.Location) {
	ids := c2ids()
	if ids == nil || ids.hangmanForms[0] < 0 {
		return
	}
	hangmanMu.Lock()
	if _, active := hangmanGames[h]; active {
		hangmanMu.Unlock()
		return
	}
	if houseFor(p) != h || h.BuildingMode {
		hangmanMu.Unlock()
		return
	}
	npc := spawnC2NPC(ids.hangmanForms[0], at, p)
	if npc == nil {
		hangmanMu.Unlock()
		return
	}
	g := &hangmanGame{
		word:  hangmanWords[rand.Intn(len(hangmanWords))],
		found: map[rune]bool{}, npc: npc, furniture: "HANGMAN",
	}
	hangmanGames[h] = g
	hangmanMu.Unlock()
	p.SendMessage("You activate the hangman game.")
	tellHouse(h, "Hangman word: "+hangmanPattern(g.word, g.found))
}

// hangmanGameForNPC resolves a hangman NPC's game
// (Hangman.Construction.js gameFor:68-72).
func hangmanGameForNPC(ev *plugins.NpcInteractionEvent) (*House, *hangmanGame, bool) {
	h := houseFor(ev.Player)
	if h == nil {
		return nil, nil, false
	}
	hangmanMu.Lock()
	defer hangmanMu.Unlock()
	g := hangmanGames[h]
	if g == nil || g.npc != ev.NPC {
		return nil, nil, false
	}
	return h, g, true
}

// guessLetterHangman is Hangman.guessLetter
// (Hangman.Construction.js:74-79).
func guessLetterHangman(ev *plugins.NpcInteractionEvent) bool {
	_, g, ok := hangmanGameForNPC(ev)
	if !ok {
		return false
	}
	hangmanMu.Lock()
	delete(hangmanPicking, ev.Player)
	hangmanMu.Unlock()
	openHangmanBoard(ev.Player, g)
	return true
}

// openHangmanBoard is Hangman.openBoard
// (Hangman.Construction.js:81-87).
func openHangmanBoard(p *game.Player, g *hangmanGame) {
	ids := c2ids()
	if ids == nil || ids.hangmanIface < 0 {
		return
	}
	uid := ids.hangmanIface << 16
	sendC2String(p, hangmanPattern(g.word, g.found), uid|hangmanWordBox)
	sendC2String(p, "", uid|hangmanGuessBox)
	if s, ok := c2Session(p); ok {
		s.SendInterfaceDisplayState(uid|hangmanInstruct, false)
	}
	sendC2Chatbox(p, ids.hangmanIface)
}

// banishHangman is Hangman.banish
// (Hangman.Construction.js:89-94).
func banishHangman(ev *plugins.NpcInteractionEvent) bool {
	h, g, ok := hangmanGameForNPC(ev)
	if !ok {
		return false
	}
	endHangman(h, g)
	return true
}

// hangmanInterfaceClick is Hangman.interfaceClick
// (Hangman.Construction.js:96-120).
func hangmanInterfaceClick(ev *plugins.InterfaceActionClickEvent) {
	ids := c2ids()
	if ids == nil || !ev.HasGroupID || ev.GroupID != ids.hangmanIface {
		return
	}
	ev.Handled = true
	p := ev.Player
	h := houseFor(p)
	hangmanMu.Lock()
	g := hangmanGames[h]
	hangmanMu.Unlock()
	if g == nil {
		closeC2Interface(p)
		return
	}
	if !ev.HasChildID {
		return
	}
	if ev.ChildID == hangmanGuessBtn {
		hangmanMu.Lock()
		picked, picking := hangmanPicking[p]
		if !picking {
			hangmanPicking[p] = []rune{}
			hangmanMu.Unlock()
			if s, ok := c2Session(p); ok {
				s.SendInterfaceDisplayState((ids.hangmanIface<<16)|hangmanInstruct, true)
			}
			return
		}
		delete(hangmanPicking, p)
		hangmanMu.Unlock()
		if len(picked) > 0 {
			guessHangman(p, h, g, picked)
		}
		return
	}
	if ev.ChildID < 0 || ev.ChildID >= hangmanLetters {
		return
	}
	letter := rune('A' + ev.ChildID)
	hangmanMu.Lock()
	picked, picking := hangmanPicking[p]
	hangmanMu.Unlock()
	if !picking {
		guessHangman(p, h, g, []rune{letter})
		return
	}
	for _, have := range picked {
		if have == letter {
			return
		}
	}
	if g.found[letter] {
		return
	}
	if len(picked) >= hangmanMaxGuess {
		p.SendMessage("You can only guess five letters.")
		return
	}
	picked = append(picked, letter)
	hangmanMu.Lock()
	hangmanPicking[p] = picked
	hangmanMu.Unlock()
	sendC2String(p, string(picked), (ids.hangmanIface<<16)|hangmanGuessBox)
}

// guessHangman is Hangman.guess
// (Hangman.Construction.js:122-158): the turn rule, the
// wrong-guess dress-up, and the win/lose endings.
func guessHangman(p *game.Player, h *House, g *hangmanGame, letters []rune) {
	hangmanMu.Lock()
	others := false
	for _, occupant := range occupantsOf(h) {
		if occupant != p {
			others = true
		}
	}
	if g.last == p && others {
		hangmanMu.Unlock()
		closeC2Interface(p)
		p.SendMessage("You've just had your turn.")
		return
	}
	g.last = p
	won, lost, right := hangmanGuess(g, letters)
	hangmanMu.Unlock()
	if !right {
		for _, occupant := range occupantsOf(h) {
			sendC2SoundEffect(occupant, hangmanWrongSound)
		}
		if g.wrong < hangmanPieces {
			ids := c2ids()
			if ids != nil && g.npc != nil {
				g.npc.SetNpcTransformationID(ids.hangmanForms[g.wrong])
			}
		}
	}
	if won {
		closeC2Interface(p)
		tellHouse(h, "Hangman word: "+g.word+"! "+p.GetDisplayName()+" is the winner!")
		awardPrize(h, "hangman", p, nil)
		endHangman(h, g)
		return
	}
	if lost {
		closeC2Interface(p)
		tellHouse(h, "Hangman word: "+g.word+"! The mannequin is fully dressed: nobody wins.")
		endHangman(h, g)
		return
	}
	shown := hangmanPattern(g.word, g.found)
	if g.npc != nil {
		g.npc.ForceChat(shown)
	}
	tellHouse(h, "Hangman word: "+shown)
	openHangmanBoard(p, g)
}

// endHangman is Hangman.end (Hangman.Construction.js:160-167).
func endHangman(h *House, g *hangmanGame) {
	hangmanMu.Lock()
	if hangmanGames[h] != g {
		hangmanMu.Unlock()
		return
	}
	delete(hangmanGames, h)
	npc := g.npc
	hangmanMu.Unlock()
	withdrawPrize(h, "hangman", nil)
	removeC2NPC(npc)
}

// resetHangman packs the game away in building mode
// (Hangman.Construction.js resetHangman:170-173).
func resetHangman(h *House) {
	hangmanMu.Lock()
	g := hangmanGames[h]
	building := h != nil && h.BuildingMode
	hangmanMu.Unlock()
	if g != nil && building {
		endHangman(h, g)
	}
}

// registerHangman wires hangman
// (Hangman.Construction.js attachHangman:175-179).
func (s *shared) registerHangman(api *plugins.Api) {
	api.OnObjectInteractionNamed("Hangman game", map[string]plugins.ObjectInteractionHandler{"Activate": activateHangman})
	api.OnNpcInteraction("Hangman game", map[string]plugins.NpcInteractionHandler{"Guess-letter": guessLetterHangman, "Banish": banishHangman})
	api.OnInterfaceActionClick(hangmanInterfaceClick)
}
