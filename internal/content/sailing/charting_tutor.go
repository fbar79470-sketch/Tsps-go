package sailing

// Chartin' Charles McAtless (Tutor.Charting.js) and the
// developer chart commands (Dev.Charting.js): Charles
// pays the bonuses for fully charted oceans (and for
// everything) as "training", with the captain's log in
// hand.

import (
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	npcCharles         = 15151
	npcTrainingForm    = 1554
	varbitTutorMet     = 19571 // sailing_charting_tutor_met
	tutorFullLevel     = 78
	tutorFadeBackTicks = 2
	tutorName          = "Chartin' Charles McAtless"
	itemCaptainsLog    = 31985 // sailing_log_initial
	itemCaptainsLogNew = 31986 // sailing_log
)

// His transcript's training branch: the condition steps
// (Tutor CONDITION).
const (
	tutorStepNothing = "dx41Cr"
	tutorStepTooLow  = "CDpkRB"
	tutorStepOwed    = "jBl-4T"
)

// tutorLectures are his seven lectures, by transcript
// step id (Tutor LECTURES).
var tutorLectures = []struct{ step, line string }{
	{"oHHhft", "Charles gives a long-winded lecture on luffing."},
	{"oF8Z-N", "Charles deep dives into the known history of mermaids."},
	{"zSb_fe", "Charles gives a refresher on the safe consumption of alcohol (through mouthfuls of grog)."},
	{"U8GWIu", "Charles stops you in your tracks with his heavy analysis of anchor usage."},
	{"r_zOqs", "Charles tells you a tall tale about mast management."},
	{"9vmpWg", "Charles spots you through some spyglass handling training."},
	{"q5tLEU", "Charles builds your confidence with a well constructed lesson on ship repairs."},
}

func (s *shared) registerChartTutor() {
	s.api.OnNpcDialogueCondition(s.tutorAnswerCondition)
	s.api.OnCustomEvent("npc-dialogue:action", s.tutorLecture)
	s.api.OnCustomEvent("charting:complete", s.tutorCharted)
	s.api.OnNpcInteraction(tutorName, map[string]plugins.NpcInteractionHandler{
		"Get-training": s.tutorGetTraining,
	})
	s.api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if len(chartProgressOf(event.Player).charted) > 0 {
			sendVarbit(event.Player, varbitTutorMet, 1)
		}
	})
}

// tutorClaimable is the bonuses the player may take now:
// owed oceans within their level, and everything
// charted. Without the captain's log nothing is paid,
// and he gives his nothing-owed answer (Tutor claimable).
func (s *shared) tutorClaimable(p *game.Player) (owed bool, ready []*chartSea, full bool, xp float64) {
	if !(p.Inventory().Contains(itemCaptainsLog) || p.Inventory().Contains(itemCaptainsLogNew)) || !s.chartData() {
		return false, nil, false, 0
	}
	level := sailingLevel(p)
	saved := chartProgressOf(p)
	st := s.ensureChart()
	var oceans []*chartSea
	for _, row := range saved.owed {
		if ocean := st.seasByRow[row]; ocean != nil && !intIn(saved.paid, ocean.row) {
			oceans = append(oceans, ocean)
		}
	}
	for _, ocean := range oceans {
		if level >= ocean.level {
			ready = append(ready, ocean)
		}
	}
	fullRaw := saved.fullOwed && !saved.fullPaid
	owed = len(oceans) > 0 || fullRaw
	full = fullRaw && level >= tutorFullLevel
	for _, ocean := range ready {
		xp += s.tables.Charting.OceanBonusXP[ocean.key]
	}
	if full {
		xp += s.tables.Charting.FullBonusXP
	}
	return owed, ready, full, xp
}

func (s *shared) tutorAnswerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event.NpcID != npcCharles && event.NpcID != npcTrainingForm && event.NpcID != 288 {
		return nil
	}
	owed, _, _, xp := s.tutorClaimable(event.Player)
	switch event.StepID {
	case tutorStepNothing:
		return boolPtr(!owed)
	case tutorStepTooLow:
		return boolPtr(owed && xp == 0)
	case tutorStepOwed:
		return boolPtr(xp > 0)
	}
	return nil
}

// tutorLecture: a lecture's line in his transcript: the
// screen fades, the bonuses are paid, the screen comes
// back (Tutor onLecture).
func (s *shared) tutorLecture(payload any) {
	var player *game.Player
	stepID := ""
	switch event := payload.(type) {
	case *game.NpcDialogueActionEvent:
		if event != nil {
			player, stepID = event.Player, event.StepID
		}
	case game.NpcDialogueActionEvent:
		player, stepID = event.Player, event.StepID
	}
	if player == nil {
		return
	}
	for _, lecture := range tutorLectures {
		if lecture.step == stepID {
			s.tutorPay(player)
			return
		}
	}
}

func (s *shared) tutorPay(p *game.Player) {
	_, ready, full, xp := s.tutorClaimable(p)
	if xp <= 0 {
		return
	}
	s.fade(p, true, fadeCycles, true)
	updateChartProgress(p, func(saved *chartProgress) {
		for _, ocean := range ready {
			if !intIn(saved.paid, ocean.row) {
				saved.paid = append(saved.paid, ocean.row)
			}
		}
		kept := saved.owed[:0]
		for _, row := range saved.owed {
			if !intIn(saved.paid, row) {
				kept = append(kept, row)
			}
		}
		saved.owed = kept
		if full {
			saved.fullPaid = true
		}
	})
	owedBits := getVarp(p, varpChartXPOwed)
	for _, ocean := range ready {
		owedBits &^= 1 << uint(ocean.oceanID)
	}
	sendVarp(p, varpChartXPOwed, owedBits)
	if full {
		sendVarbit(p, varbitChartFullXPOwed, 0)
	}
	p.SendMessage("You are awarded <col=0090bc>" + formatChartNumber(xp) + "</col> Sailing XP for sharing charting information from the entire ocean!")
	grantSailingXP(p, xp)
	s.chartLater(tutorFadeBackTicks, func() { s.fade(p, false, fadeCycles, true) })
}

// tutorGetTraining is the transcript's training branch,
// without the menu (Tutor getTraining). The multinpc
// parent (15151) has no name or head: the lines speak
// as his visible form.
func (s *shared) tutorGetTraining(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	owed, _, _, xp := s.tutorClaimable(p)
	builder := game.NewDialogueChainBuilder()
	i := 0
	builder.Add(game.NewPlayerDialogue(i, "Can you offer me some training?"))
	i++
	builder.Add(game.NewStatementDialogue(i, "Charles takes your charts and shows them to his parrot."))
	i++
	switch {
	case !owed:
		builder.Add(game.NewNpcDialogue(i, npcTrainingForm, "Sorry, but it doesn't look like you have anything in here that I don't already know.").WithSpeakerName(tutorName))
		i++
		builder.Add(game.NewStatementDialogue(i, "The parrot glares at you."))
	case xp == 0:
		builder.Add(game.NewNpcDialogue(i, npcTrainingForm, "Yes, it looks like I can...").WithSpeakerName(tutorName))
		i++
		builder.Add(game.NewNpcDialogue(i, npcTrainingForm, "Oh, on second thoughts, it doesn't look like you have anything in here that I don't already know.").WithSpeakerName(tutorName))
	default:
		lecture := tutorLectures[int(mathRandFloat64()*float64(len(tutorLectures)))].line
		builder.Add(game.NewNpcDialogue(i, npcTrainingForm, "Yes, it looks like I can...").WithSpeakerName(tutorName))
		i++
		builder.Add(game.NewActionDialogue(i, game.DialogueActionFunc(func() {
			s.tutorPay(p)
			game.SendStatementDialogue(p, lecture, true)
		})))
	}
	p.GetDialogueManager().StartDialogues(builder)
	return true
}

func (s *shared) tutorCharted(payload any) {
	var player *game.Player
	switch event := payload.(type) {
	case *chartingCompleteEvent:
		if event != nil {
			player = event.Player
		}
	case map[string]any:
		player, _ = event["player"].(*game.Player)
	}
	if player != nil {
		sendVarbit(player, varbitTutorMet, 1)
	}
}

// ---------------------------------------------------------------------------
// Developer commands (Dev.Charting.js)
// ---------------------------------------------------------------------------

const chartDevUsage = "::chart go <spot> | done <spot> | reset [spot] | find <text>"

func (s *shared) registerChartDev() {
	s.api.RegisterCommand("chart", s.chartDevCommand, game.RightsDeveloper, "Sea charting: "+chartDevUsage)
}

func (s *shared) chartSpotNamed(name string) *chartSpot {
	if name == "" || !s.chartData() {
		return nil
	}
	if uid, err := strconv.Atoi(name); err == nil {
		return s.ensureChart().spotsByUID[uid]
	}
	lower := strings.ToLower(name)
	if spot := s.spotByKey(lower); spot != nil {
		return spot
	}
	return s.spotByKey("generic_" + lower)
}

func (s *shared) chartDevCommand(event *game.CommandEvent) bool {
	p := event.Player
	action, name := "", ""
	if len(event.Parts) > 1 {
		action = event.Parts[1]
	}
	if len(event.Parts) > 2 {
		name = event.Parts[2]
	}
	spot := s.chartSpotNamed(name)
	switch {
	case action == "find" && name != "":
		var found []string
		spots := allChartSpots(s)
		sort.Slice(spots, func(i, j int) bool { return spots[i].uid < spots[j].uid })
		lower := strings.ToLower(name)
		for _, each := range spots {
			if strings.Contains(each.key, lower) {
				found = append(found, strconv.Itoa(each.uid)+":"+each.key)
				if len(found) == 12 {
					break
				}
			}
		}
		if len(found) == 0 {
			p.SendMessage("No spot matches.")
		} else {
			p.SendMessage(strings.Join(found, ", "))
		}
	case action == "done" && spot != nil:
		s.completeChart(p, spot, nil)
	case action == "reset":
		updateChartProgress(p, func(saved *chartProgress) {
			if spot != nil {
				kept := saved.charted[:0]
				for _, uid := range saved.charted {
					if uid != spot.uid {
						kept = append(kept, uid)
					}
				}
				saved.charted = kept
			} else {
				saved.charted = nil
				saved.owed = nil
				saved.paid = nil
				saved.fullOwed = false
				saved.fullPaid = false
			}
		})
		for i := 0; i < chartSpotWords; i++ {
			sendVarp(p, varpChartSpots+i, 0)
		}
		s.sendChartProgress(p)
		if spot != nil {
			p.SendMessage("Forgot " + spot.key + ".")
		} else {
			p.SendMessage("Forgot every chart.")
		}
	case action == "go" && spot != nil:
		s.chartDevGo(p, spot)
	default:
		p.SendMessage(chartDevUsage)
	}
	return true
}

func (s *shared) chartDevGo(p *game.Player, spot *chartSpot) {
	x, y, ok := spotLocation(spot)
	if !ok {
		p.SendMessage(chartDevUsage)
		return
	}
	core := s.sailingCore()
	manager := s.boatManager()
	var boat *game.Boat
	if core != nil {
		boat = core.InstanceAboard(p)
	}
	if boat == nil || manager == nil {
		p.SendMessage("You need to be aboard your boat.")
		return
	}
	// The nearest sailable tile a few tiles off the spot.
	for r := 3; r <= 12; r++ {
		for _, offset := range [][2]int{{0, -r}, {0, r}, {-r, 0}, {r, 0}, {-r, -r}, {r, r}, {-r, r}, {r, -r}} {
			if !manager.IsSailable(x+offset[0], y+offset[1], 0) {
				continue
			}
			manager.Teleport(boat, game.BoatTeleportTarget{
				FineX: (x+offset[0])*128 + 64,
				FineY: (y+offset[1])*128 + 64,
			})
			return
		}
	}
	p.SendMessage("No sailable tile near " + spot.key + ".")
}
