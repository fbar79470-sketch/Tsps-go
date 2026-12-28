package construction

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Jester — the games-room jester (Jester.Construction.js, 161
// lines).
//
// Mimic the jester (rsprox captures, Wiki): Activate ("You
// cannot summon the jester while in building mode.") says "You
// summon a jester.", plays sound 952 and poh_jester_elevate on
// the box, which shows poh_mime_jester2 three ticks later;
// Jacky Jester (poh_mimic) pops out with
// poh_jester_box_opens. He says "Let's play a game!" and
// "Everyone copy me!" and does default emotes; players in the
// 7x7 around him copy them, and the first to copy ten wins,
// after which he goes back in his box. Banish asks "Have you
// had enough fun for now?". How long players have to copy each
// emote, the count messages and the Banish answers are this
// server's (Jester.Construction.js:1-24).
//
// GAP: the box-open object animation and the "free tile beside
// the box" search need the object manager / RegionManager
// seams, which content cannot reach; the jester spawns at the
// box tile + (0, 2) instead, and no object animation plays.

// jesterSummonSound is the summon sound
// (Jester.Construction.js:15, SUMMON_SOUND = 952).
const jesterSummonSound = 952

// jesterEmoteTicks is the ticks between emotes
// (Jester.Construction.js:17, EMOTE_TICKS = 8).
const jesterEmoteTicks = 8

// jesterRadius is the copy radius in tiles
// (Jester.Construction.js:18, RADIUS = 3).
const jesterRadius = 3

// jesterWin is the copies needed to win
// (Jester.Construction.js:19, WIN = 10).
const jesterWin = 10

// jesterShow is one house's show
// (Jester.Construction.js:26: house -> { npc, furniture,
// emote, copied, scores }).
type jesterShow struct {
	npc       *game.NPC
	furniture string
	emote     int
	copied    map[*game.Player]bool
	scores    map[*game.Player]int
	task      *game.Task
}

var (
	jesterMu    sync.Mutex
	jesterShows = map[*House]*jesterShow{}
)

// activateJester is Jester.activate
// (Jester.Construction.js:28-37).
func activateJester(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	if buildableKeyForObjectID(ev.ObjectID) != "JESTER" {
		return false
	}
	if h.BuildingMode {
		p.SendMessage("You cannot summon the jester while in building mode.")
		return true
	}
	ids := c2ids()
	jesterMu.Lock()
	_, active := jesterShows[h]
	jesterMu.Unlock()
	if active {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	// The open-box form (poh_mime_jester2) is a second loc
	// for the same furniture; clicking it while no show runs
	// is also "Nothing interesting happens."
	if ids != nil && ev.ObjectID == ids.jesterOpenBoxLoc {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	offerPrize(p, h, "mime", func() { summonJester(p, h, ev.Location) }, nil, nil)
	return true
}

// summonJester is Jester.summon
// (Jester.Construction.js:39-65): the box elevates, opens
// three ticks later, and the jester pops out two ticks after
// that.
func summonJester(p *game.Player, h *House, at game.Location) {
	jesterMu.Lock()
	if _, active := jesterShows[h]; active {
		jesterMu.Unlock()
		return
	}
	if houseFor(p) != h || h.BuildingMode {
		jesterMu.Unlock()
		return
	}
	show := &jesterShow{furniture: "JESTER", emote: -1, copied: map[*game.Player]bool{}, scores: map[*game.Player]int{}}
	jesterShows[h] = show
	jesterMu.Unlock()
	p.SendMessage("You summon a jester.")
	for _, occupant := range occupantsOf(h) {
		sendC2SoundEffect(occupant, jesterSummonSound)
	}
	// The box opens three ticks later (the object animation
	// has no Go seam — see the header); the jester pops out
	// at five ticks.
	scheduleC2(5, "construction:jester-summon", func(cycle int64) bool {
		jesterMu.Lock()
		if jesterShows[h] != show {
			jesterMu.Unlock()
			return true
		}
		jesterMu.Unlock()
		ids := c2ids()
		npcID := -1
		if ids != nil {
			npcID = ids.jesterNPC
		}
		// The standing tile is the box tile + (0, 2) — the
		// free-tile search needs RegionManager (header).
		spawnAt := game.Location{X: at.X, Y: at.Y + 2, Z: at.Z}
		npc := spawnC2NPC(npcID, spawnAt, p)
		if npc == nil {
			endJester(h, show)
			return true
		}
		jesterMu.Lock()
		show.npc = npc
		jesterMu.Unlock()
		show.task = repeatC2(1, "construction:jester", func(cycle int64) bool {
			return jesterTick(h, show)
		})
		return true
	})
}

// jesterTick is the JesterTask step
// (Jester.Construction.js:68-84): "Let's play a game!" on
// step 1, "Everyone copy me!" on step 3, then a new emote
// every EMOTE_TICKS steps from step 5.
func jesterTick(h *House, show *jesterShow) bool {
	jesterMu.Lock()
	if jesterShows[h] != show || show.npc == nil {
		jesterMu.Unlock()
		return true
	}
	npc := show.npc
	jesterMu.Unlock()
	step := jesterStep(show)
	switch {
	case step == 1:
		npc.ForceChat("Let's play a game!")
	case step == 3:
		npc.ForceChat("Everyone copy me!")
	case step >= 5 && (step-5)%jesterEmoteTicks == 0:
		ids := c2ids()
		if ids != nil && len(ids.jesterEmotes) > 0 {
			emote := ids.jesterEmotes[rand.Intn(len(ids.jesterEmotes))]
			jesterMu.Lock()
			show.emote = emote
			show.copied = map[*game.Player]bool{}
			jesterMu.Unlock()
			npc.PerformAnimation(emote, 0)
		}
	}
	return false
}

var (
	jesterStepMu sync.Mutex
	jesterSteps  = map[*jesterShow]int{}
)

// jesterStep counts a show's task steps.
func jesterStep(show *jesterShow) int {
	jesterStepMu.Lock()
	defer jesterStepMu.Unlock()
	jesterSteps[show]++
	return jesterSteps[show]
}

// jesterCopied is Jester.copied
// (Jester.Construction.js:87-99): a copy of the jester's last
// emote, from close by, scores once. The "player:emote"
// payload is a map[string]any in Go (the TS event is a plain
// object with player + sequence); an unexpected shape is
// ignored.
func jesterCopied(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	sequence, _ := m["sequence"].(int)
	if p == nil {
		return
	}
	h := houseFor(p)
	if h == nil {
		return
	}
	jesterMu.Lock()
	show := jesterShows[h]
	if show == nil || show.npc == nil || show.emote != sequence || show.copied[p] {
		jesterMu.Unlock()
		return
	}
	if distanceChebyshev(p.Location(), show.npc.Location()) > jesterRadius {
		jesterMu.Unlock()
		return
	}
	show.copied[p] = true
	score := show.scores[p] + 1
	show.scores[p] = score
	jesterMu.Unlock()
	if score < jesterWin {
		p.SendMessage("You copy the jester. (" + itoa(score) + "/" + itoa(jesterWin) + ")")
		return
	}
	for _, occupant := range occupantsOf(h) {
		occupant.SendMessage(p.GetDisplayName() + " has copied the jester ten times and wins!")
	}
	awardPrize(h, "mime", p, nil)
	endJester(h, show)
}

// banishJester is Jester.banish
// (Jester.Construction.js:101-116): "Have you had enough fun
// for now?" — Yes sends him back, No keeps playing.
func banishJester(ev *plugins.NpcInteractionEvent) bool {
	h := houseFor(ev.Player)
	if h == nil {
		return false
	}
	jesterMu.Lock()
	show := jesterShows[h]
	jesterMu.Unlock()
	if show == nil || show.npc != ev.NPC {
		return false
	}
	ids := c2ids()
	npcID := -1
	if ids != nil {
		npcID = ids.jesterNPC
	}
	p := ev.Player
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewNpcDialogue(0, npcID, "Have you had enough fun for now?")).Add(
		game.NewOptionDialogue(1, dialogueOptionActionFunc(func(option game.DialogueOption) {
			closeC2Interface(p)
			if option == game.DialogueOptionFirst {
				endJester(h, show)
			}
		}), "Yes, go back in your box.", "No, let's keep playing."),
	))
	return true
}

// endJester is Jester.end (Jester.Construction.js:118-129).
func endJester(h *House, show *jesterShow) {
	jesterMu.Lock()
	if jesterShows[h] != show {
		jesterMu.Unlock()
		return
	}
	delete(jesterShows, h)
	npc := show.npc
	task := show.task
	jesterMu.Unlock()
	jesterStepMu.Lock()
	delete(jesterSteps, show)
	jesterStepMu.Unlock()
	if task != nil {
		task.Stop()
	}
	withdrawPrize(h, "mime", nil)
	removeC2NPC(npc)
}

// resetJester packs the jester away in building mode
// (Jester.Construction.js resetJester:132-135).
func resetJester(h *House) {
	jesterMu.Lock()
	show := jesterShows[h]
	building := h != nil && h.BuildingMode
	jesterMu.Unlock()
	if show != nil && building {
		endJester(h, show)
	}
}

// registerJester wires the jester
// (Jester.Construction.js attachJester:137-141).
func (s *shared) registerJester(api *plugins.Api) {
	api.OnObjectInteractionNamed("Jacky Jester", map[string]plugins.ObjectInteractionHandler{"Activate": activateJester})
	api.OnNpcInteraction("Jacky Jester", map[string]plugins.NpcInteractionHandler{"Banish": banishJester})
	api.OnCustomEvent("player:emote", jesterCopied)
}
