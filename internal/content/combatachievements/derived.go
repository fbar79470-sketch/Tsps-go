package combatachievements

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/plugins"
)

// Description-derived fight rules: DerivedRules.
// CombatAchievements.js. A description has to be exactly one of
// the recurring phrasings, so a task with any further condition
// is left to its content's plugin. Monsters counted by their
// plugins (countedByEvent, ownRules) get none: their fights
// are not one NPC's from first hit to death. The fight is
// timed from the first hit either way to the death (fights.go).

const derivedTarget = `(?:the )?[A-Z][^,.]*?`
const derivedTime = `((?:\d+:\d{2})(?: minutes?)?|(?:\d+ minutes?)?(?:,? (?:and )?)?(?:\d+ seconds?)?)`

type derivedPattern struct {
	re   *regexp.Regexp
	rule func(s *state, match []string) fightTest
}

var derivedPatterns = []derivedPattern{
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` in less than ` + derivedTime + `(,? without a slayer task)?\.$`),
		rule: func(s *state, match []string) fightTest {
			seconds := parseDerivedTime(match[1])
			if seconds == 0 {
				return nil
			}
			noTask := match[2] != ""
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.within(seconds) && (!noTask || !s.onSlayerTask(fight))
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` without taking any damage\.$`),
		rule: func(_ *state, _ []string) fightTest {
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				for _, hit := range fight.hitsTaken {
					if hit.damage > 0 {
						return false
					}
				}
				return true
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` without taking any damage from (?:her|him|it|its attacks)\.$`),
		rule: func(_ *state, _ []string) fightTest {
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.damageTaken() == 0
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` (?:with only magical attacks|using only magical damage)\.$`),
		rule: func(_ *state, _ []string) fightTest {
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.only("MAGIC")
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` with the Protect from (Melee|Magic|Missiles) prayer activ(?:e|ated)\.$`),
		rule: func(_ *state, match []string) fightTest {
			prayer := "PROTECT_FROM_" + strings.ToUpper(match[1])
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.prayedAtKill(prayer)
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` solo\.$`),
		rule: func(_ *state, _ []string) fightTest {
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.solo
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` using only special attacks\.$`),
		rule: func(_ *state, _ []string) fightTest {
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.onlySpecials()
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` without equipping any weapon\.$`),
		rule: func(_ *state, _ []string) fightTest {
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.onlyWeapons(-1)
			}
		},
	},
	{
		re: regexp.MustCompile(`^Kill ` + derivedTarget + ` with a stab weapon\.$`),
		rule: func(_ *state, _ []string) fightTest {
			return func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.onlyMelee("stab")
			}
		},
	},
}

var (
	derivedClock   = regexp.MustCompile(`^(\d+):(\d{2})`)
	derivedMinutes = regexp.MustCompile(`(\d+) minutes?`)
	derivedSeconds = regexp.MustCompile(`(\d+) seconds?`)
)

// parseDerivedTime reads "1 minute 45 seconds", "1 minute and
// 30 seconds", "54 seconds", "2 minutes", "1:25", "1:00
// minutes".
func parseDerivedTime(text string) int {
	if clock := derivedClock.FindStringSubmatch(text); clock != nil {
		minutes, _ := strconv.Atoi(clock[1])
		seconds, _ := strconv.Atoi(clock[2])
		return minutes*60 + seconds
	}
	minutes, seconds := 0, 0
	if match := derivedMinutes.FindStringSubmatch(text); match != nil {
		minutes, _ = strconv.Atoi(match[1])
	}
	if match := derivedSeconds.FindStringSubmatch(text); match != nil {
		seconds, _ = strconv.Atoi(match[1])
	}
	return minutes*60 + seconds
}

func (s *state) onSlayerTask(fight *fightSummary) bool {
	request := &slayer.SlayerTaskEvent{Player: fight.player, NPC: fight.npc}
	s.emit("slayer:on-task", request)
	return request.OnTask
}

// ruleFor is the rule a task's description makes, or nil.
func (s *state) ruleFor(t *task) fightTest {
	description := strings.TrimSpace(t.description)
	for _, pattern := range derivedPatterns {
		if match := pattern.re.FindStringSubmatch(description); match != nil {
			return pattern.rule(s, match)
		}
	}
	return nil
}

type derivedRule struct {
	npcName string
	task    *task
	test    fightTest
}

// derive is every derived rule, one per NPC name of each
// eligible task's monster.
func (s *state) derive() []derivedRule {
	own := map[string]bool{}
	for _, name := range ownRules {
		own[name] = true
	}
	var rules []derivedRule
	tasks := make([]*task, 0, len(s.load().tasks))
	for _, t := range s.load().tasks {
		tasks = append(tasks, t)
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].id < tasks[j].id })
	for _, t := range tasks {
		monster := t.monster
		if monster == nil || monster.byEvent || own[monster.name] || t.killCount >= 0 {
			continue
		}
		test := s.ruleFor(t)
		if test == nil {
			continue
		}
		for _, npcName := range monster.npcNames {
			rules = append(rules, derivedRule{npcName: npcName, task: t, test: test})
		}
	}
	return rules
}
