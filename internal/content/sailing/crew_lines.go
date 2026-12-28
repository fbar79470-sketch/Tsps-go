package sailing

// What crewmates say over their heads at sea
// (crew/Lines.Crew.js), from their Wiki transcripts' at-sea
// variants: idle chatter, at the helm, trimming the sails,
// at a salvaging hook and on hooking salvage.
//
// Upstream reads data/definitions/npc-dialogues.json
// directly (Lines.Crew.js:55-93 load). Go's transcripts are
// loaded by the dialogue playback (internal/game), which
// content cannot read, so the variant steps come through
// the crewTranscriptSteps seam: nil until the coordinator
// wires the playback's transcript store, when crewmates say
// nothing at sea (their captured fallback lines in the job
// units still apply). The line selection itself —
// situations, conditional branches, fallbacks — is ported
// in full against the seam.

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// crewTranscriptSteps returns a transcript variant's steps
// (Lines.Crew.js:95-99 variantSteps), or nil. Wired by the
// coordinator from the dialogue playback's transcript
// store; nil degrades every at-sea line to silence.
var crewTranscriptSteps func(page, variant string) []definition.DialogueStep

// SetCrewTranscriptSteps wires the transcript variant
// lookup from the dialogue playback's catalogue (the
// coordinator's wiring in cmd/server). Without it the
// at-sea lines degrade to the captured fallbacks.
func SetCrewTranscriptSteps(fn func(page, variant string) []definition.DialogueStep) {
	crewTranscriptSteps = fn
}

// Variant names per situation, first found wins
// (Lines.Crew.js:11-17).
var crewLineSituations = map[string][]string{
	"idle":     {"at-sea-while-idle", "while-at-sea-while-idle", "while-at-sea"},
	"helm":     {"at-sea-randomly-while-at-the-helm", "while-at-sea-randomly-while-at-the-helm"},
	"trim":     {"at-sea-trimming-the-sails"},
	"hook":     {"at-sea-while-at-the-salvaging-hook", "at-sea-randomly-while-at-the-salvaging-hook"},
	"salvaged": {"at-sea-recovering-salvaging"},
}

// Lines under one condition of a variant, by what happened
// (Lines.Crew.js:19-26).
var crewLineConditional = map[string]struct {
	variant string
	filter  *regexp.Regexp
}{
	"salvaged":       {"at-sea-recovering-salvaging", regexp.MustCompile(`(?i)with space in the cargo hold`)},
	"holdFull":       {"at-sea-recovering-salvaging", regexp.MustCompile(`(?i)cargo hold is full`)},
	"tooComplicated": {"at-sea-recovering-salvaging", regexp.MustCompile(`(?i)sailing level for the ship`)},
	"noRepairKits":   {"at-sea-making-repairs", regexp.MustCompile(`(?i)no repair kits`)},
	"repaired":       {"at-sea-making-repairs", regexp.MustCompile(`(?i)there are repair kits`)},
	"noAmmo":         {"at-sea-idle-at-cannon", regexp.MustCompile(`(?i)no cannon balls`)},
}

// Said only when their transcript has it; a crewmate
// without one says the captured line instead
// (Lines.Crew.js:28).
var crewLineNoFallback = map[string]bool{
	"helm": true, "hook": true, "repaired": true, "noAmmo": true,
}

var crewLineFallback = []string{"while-at-sea", "at-sea-while-idle"}

// crewNpcLines collects a variant's NPC lines, optionally
// only those under a matching condition
// (Lines.Crew.js:34-48 npcLines).
func crewNpcLines(steps []definition.DialogueStep, filter *regexp.Regexp) []string {
	var found []string
	var walk func(list []definition.DialogueStep, inside bool)
	walk = func(list []definition.DialogueStep, inside bool) {
		for _, step := range list {
			if step.Type == "condition" {
				next := inside
				if filter != nil {
					next = filter.MatchString(step.Text)
				}
				walk(step.Steps, next)
				continue
			}
			if step.HasNPC && (inside || filter == nil) && !strings.Contains(step.NPCText, "{{") && !strings.Contains(step.NPCText, "[") {
				found = append(found, step.NPCText)
			}
			walk(step.Steps, inside)
			for _, option := range step.Options {
				walk(option.Steps, inside)
			}
		}
	}
	walk(steps, false)
	return found
}

// crewLinesFor loads a crewmate's lines per situation
// (Lines.Crew.js:55-93 load, per crewmate).
func (s *shared) crewLinesFor(crew *CrewRow) map[string][]string {
	byCrew := map[string][]string{}
	if crewTranscriptSteps == nil {
		return byCrew
	}
	pick := func(names []string, filter *regexp.Regexp) []string {
		for _, name := range names {
			if found := crewNpcLines(crewTranscriptSteps(crew.Page, name), filter); len(found) > 0 {
				return found
			}
		}
		return nil
	}
	fallback := pick(crewLineFallback, nil)
	for situation, names := range crewLineSituations {
		if situation == "salvaged" {
			continue
		}
		byCrew[situation] = pick(names, nil)
	}
	for situation, conditional := range crewLineConditional {
		byCrew[situation] = pick([]string{conditional.variant}, conditional.filter)
	}
	// Jenkins says his "Woooo"s for everything; the generic
	// crew have no at-sea lines to fall back on.
	for situation := range byCrew {
		if len(byCrew[situation]) == 0 && !crewLineNoFallback[situation] {
			byCrew[situation] = fallback
		}
	}
	return byCrew
}

// crewLineFor is one of a crewmate's lines for a situation,
// or "" when their transcript has none
// (Lines.Crew.js:120-124).
func (s *shared) crewLineFor(crew *CrewRow, situation string) string {
	options := s.crewLinesFor(crew)[situation]
	if len(options) == 0 {
		return ""
	}
	return options[int(mathRandFloat64()*float64(len(options)))%len(options)]
}

// crewSay has the crewmate say a line for a situation over
// their head, if they have one (Lines.Crew.js:126-131).
// Returns the line said, or "".
func (s *shared) crewSay(npc *game.NPC, crew *CrewRow, situation string) string {
	line := s.crewLineFor(crew, situation)
	if line != "" && npc != nil {
		npc.ForceChat(line)
	}
	return line
}

// crewVariantSteps returns a crewmate transcript variant's
// steps through the seam (Lines.Crew.js:95-99).
func (s *shared) crewVariantSteps(page, variant string) []definition.DialogueStep {
	if crewTranscriptSteps == nil {
		return nil
	}
	return crewTranscriptSteps(page, variant)
}

// crewStepsAfter returns the steps that follow a step (by
// its id) in the branch that holds it
// (Lines.Crew.js:101-116 stepsAfter).
func crewStepsAfter(steps []definition.DialogueStep, stepID string) []definition.DialogueStep {
	var search func(list []definition.DialogueStep) []definition.DialogueStep
	search = func(list []definition.DialogueStep) []definition.DialogueStep {
		for i, step := range list {
			if step.ID == stepID && stepID != "" {
				return list[i+1:]
			}
		}
		for _, step := range list {
			if found := search(step.Steps); found != nil {
				return found
			}
			for _, option := range step.Options {
				if found := search(option.Steps); found != nil {
					return found
				}
			}
		}
		return nil
	}
	return search(steps)
}

// crewFindStep returns the first step in a variant that
// matches, depth first (Lines.Crew.js:118-125 findStep).
func crewFindStep(steps []definition.DialogueStep, match func(definition.DialogueStep) bool) *definition.DialogueStep {
	for i := range steps {
		step := &steps[i]
		if match(*step) {
			return step
		}
		if found := crewFindStep(step.Steps, match); found != nil {
			return found
		}
		for _, option := range step.Options {
			if found := crewFindStep(option.Steps, match); found != nil {
				return found
			}
		}
	}
	return nil
}
