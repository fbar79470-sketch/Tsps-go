package sailing

// ::crew, for testing (crew/Dev.Crew.js): recruits
// crewmates without their conversations or requirements,
// the way a recruitment ends (unlocked, a free crew slot,
// waiting at the boat or the Pandemonium).

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
)

// Dev.Crew.js:5.
const crewDevUsage = "Usage: ::crew all | <name or id> | reset | list"

// crewFindCrew finds a crewmate by id, data key or any
// part of their name (Dev.Crew.js:7-11).
func (s *shared) crewFindCrew(query string) *CrewRow {
	wanted := strings.ToLower(query)
	for _, crew := range s.crewRows() {
		if strconv.Itoa(crew.ID) == wanted || crew.Key == wanted {
			return s.crewByID(crew.ID)
		}
	}
	for _, crew := range s.crewRows() {
		if strings.Contains(strings.ToLower(crew.Name), wanted) {
			return s.crewByID(crew.ID)
		}
	}
	return nil
}

func (s *shared) crewDevChanged(p *game.Player) {
	s.crewSendVarbits(p)
	s.crewEmitChanged(p)
}

func (s *shared) crewDevRecruit(p *game.Player, crew *CrewRow) {
	slot := s.crewRecruit(p, crew, true)
	if slot >= 0 {
		p.SendMessage("Recruited " + crew.Name + " into crew slot " + strconv.Itoa(slot+1) + ".")
	} else {
		p.SendMessage("Recruited " + crew.Name + ", waiting at the Pandemonium (no crew slot free).")
	}
}

// crewDevCommand is ::crew (Dev.Crew.js:24-55).
func (s *shared) crewDevCommand(event *game.CommandEvent) bool {
	p := event.Player
	query := ""
	if len(event.Parts) > 1 {
		query = strings.TrimSpace(strings.Join(event.Parts[1:], " "))
	}
	if query == "" {
		p.SendMessage(crewDevUsage)
		return true
	}
	if query == "list" {
		saved := s.crewStateOf(p)
		for _, crew := range s.crewRows() {
			slot := -1
			for i, id := range saved.slots {
				if id == crew.ID {
					slot = i
				}
			}
			where := "not recruited"
			if crewContains(saved.recruited, crew.ID) {
				if slot >= 0 {
					where = "slot " + strconv.Itoa(slot+1)
				} else {
					where = "Pandemonium"
				}
			}
			p.SendMessage(strconv.Itoa(crew.ID) + ". " + crew.Name + " (level " + strconv.Itoa(crew.Level) + "): " + where)
		}
		return true
	}
	if query == "reset" {
		s.crewUpdate(p, true, func(saved *crewSaved) {
			saved.met = nil
			saved.recruited = nil
			for i := range saved.slots {
				saved.slots[i] = 0
				saved.positions[i] = crewPositionIdle
			}
			saved.onDock = false
		})
		s.crewDevChanged(p)
		p.SendMessage("Your crew has been reset.")
		return true
	}
	var crews []*CrewRow
	if query == "all" {
		for _, crew := range s.crewRows() {
			crews = append(crews, s.crewByID(crew.ID))
		}
	} else if crew := s.crewFindCrew(query); crew != nil {
		crews = append(crews, crew)
	}
	if len(crews) == 0 {
		p.SendMessage("No crewmate matches \"" + query + "\". " + crewDevUsage)
		return true
	}
	for _, crew := range crews {
		s.crewDevRecruit(p, crew)
	}
	s.crewDevChanged(p)
	return true
}

// registerCrewDev wires Dev.Crew.js.
func (s *shared) registerCrewDev() {
	s.api.RegisterCommand("crew", s.crewDevCommand, game.RightsDeveloper, "Sailing crewmates: ::crew all | <name or id> | reset | list")
}
