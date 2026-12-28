package playerbots

// Phase 178: AI bot goals + progressive leveling/planning.
// Goal bots keep persistent per-skill XP in the roster file,
// train at their real level through the existing scripted
// routines (gathering activities + combat training), and a
// planner periodically picks the next routine: the LLM when a
// provider is configured (validated against the routine
// library, existing call caps apply), a scripted balanced-
// leveling fallback otherwise. Off by default
// (PlayerBots:ai "goals":{"enabled":true}).

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"osrs-go-server/internal/game"
)

// skillNames indexes game.Skill* constants.
var skillNames = [game.SkillCount]string{
	"Attack", "Defence", "Strength", "Hitpoints", "Ranged",
	"Prayer", "Magic", "Cooking", "Woodcutting", "Fletching",
	"Fishing", "Firemaking", "Crafting", "Smithing", "Mining",
	"Herblore", "Agility", "Thieving", "Slayer", "Farming",
	"Runecrafting", "Construction", "Hunter", "Sailing",
}

// modeSkill maps a routine mode to its trained skill.
var modeSkill = map[string]int{
	"woodcutting":     game.SkillWoodcutting,
	"mining":          game.SkillMining,
	"fishing":         game.SkillFishing,
	"combat_training": game.SkillAttack,
}

// botProgress is the persistent progression record stored in
// the roster entry (data/saves/ai-bots.json).
type botProgress struct {
	XP          map[string]int `json:"xp,omitempty"` // skill name -> XP
	Goal        string         `json:"goal,omitempty"`
	Routine     string         `json:"routine,omitempty"` // mode
	TargetSkill string         `json:"targetSkill,omitempty"`
	TargetLevel int            `json:"targetLevel,omitempty"`
	Plans       int            `json:"plans,omitempty"`
	UpdatedAt   string         `json:"updatedAt,omitempty"`
}

// Routine is one planner-selectable training routine.
type Routine struct {
	Mode     string // woodcutting | mining | fishing | combat_training
	Skill    int
	Activity string // best activity id at current level, "" for combat
	Level    int    // bot's current level in Skill
	Target   int    // milestone level this routine aims at
}

// Routines returns the routine library for a snapshot: one
// gathering routine per activity mode plus combat training.
// No PvP/wilderness routines, ever.
func Routines(snap BotSnapshot, maxLevel int) []Routine {
	var out []Routine
	for _, mode := range []string{"woodcutting", "mining", "fishing", "combat_training"} {
		skill := modeSkill[mode]
		level := snap.Levels[skill]
		if level >= maxLevel {
			continue
		}
		r := Routine{Mode: mode, Skill: skill, Level: level,
			Target: nextMilestone(level, maxLevel)}
		if mode != "combat_training" {
			if a := PickActivity(mode, level); a != nil {
				r.Activity = a.ID
			} else {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// nextMilestone is the next goal level above level, capped.
func nextMilestone(level, maxLevel int) int {
	for _, m := range []int{10, 20, 30, 40, 50, 60, 70, 80, 90, 99} {
		if level < m {
			if m > maxLevel {
				return maxLevel
			}
			return m
		}
	}
	return maxLevel
}

// BotSnapshot is the planner's view of one bot.
type BotSnapshot struct {
	Name       string
	Levels     [game.SkillCount]int
	XP         [game.SkillCount]int
	TotalLevel int
	Combat     int
	QuestsDone []string
	QuestsOpen []string // started, not complete
}

// plannerQuests is the curated quest probe list (read-only;
// bots do not do quests).
var plannerQuests = []string{
	"cooks_assistant", "dorics_quest", "rune_mysteries",
	"sheep_shearer", "the_restless_ghost", "romeo_and_juliet",
	"imp_catcher", "witchs_potion", "goblin_diplomacy",
	"pirates_treasure", "ernest_the_chicken", "vampyre_slayer",
	"demon_slayer", "the_knights_sword", "dragon_slayer_i",
}

// snapshot reads live skill/quest state for the planner.
func (s *state) snapshot(b *bot) BotSnapshot {
	sm := b.player.Skills()
	snap := BotSnapshot{Name: b.player.Username, Combat: sm.CombatLevel()}
	for i := 0; i < game.SkillCount; i++ {
		snap.Levels[i] = sm.MaxLevel(i)
		snap.XP[i] = sm.Experience(i)
		snap.TotalLevel += snap.Levels[i]
	}
	if s.api != nil {
		for _, key := range plannerQuests {
			done := &game.QuestStateRequest{Player: b.player, Key: key}
			s.api.EmitCustomEvent("quest:is-complete", done)
			if done.Answered && done.Complete {
				snap.QuestsDone = append(snap.QuestsDone, key)
				continue
			}
			open := &game.QuestStateRequest{Player: b.player, Key: key}
			s.api.EmitCustomEvent("quest:is-started", open)
			if open.Answered && open.Started {
				snap.QuestsOpen = append(snap.QuestsOpen, key)
			}
		}
	}
	return snap
}

// restoreProgress applies saved XP to a freshly spawned bot.
// XP is authoritative; level derives from ExpArray.
func restoreProgress(b *bot, p *botProgress) {
	if p == nil {
		return
	}
	sm := b.player.Skills()
	for i, name := range skillNames {
		xp, ok := p.XP[name]
		if !ok || xp <= 0 {
			continue
		}
		if xp > game.MaxExperience {
			xp = game.MaxExperience
		}
		sm.SetExperience(i, xp)
		sm.SetMaxLevel(i, levelForXP(xp))
		sm.SetCurrentLevels(i, levelForXP(xp))
	}
}

// levelForXP is the level an XP total qualifies for.
func levelForXP(xp int) int {
	level := 1
	for i, threshold := range game.ExpArray {
		if xp >= threshold {
			level = i + 1
		}
	}
	return level
}

// snapshotProgress writes live XP into the roster entry.
func (s *state) snapshotProgress(b *bot) {
	if b.entry == nil {
		return
	}
	snap := s.snapshot(b)
	p := b.entry.Progress
	if p == nil {
		p = &botProgress{}
		b.entry.Progress = p
	}
	p.XP = map[string]int{}
	for i, name := range skillNames {
		if snap.XP[i] > 0 {
			p.XP[name] = snap.XP[i]
		}
	}
	p.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	loc := b.player.Location()
	b.entry.Location = &rosterLocation{X: loc.X, Y: loc.Y, Z: loc.Z}
	s.rosterDirty = true
}

// goalFor is the long-term goal text for a snapshot.
func goalFor(snap BotSnapshot, maxLevel int) string {
	lowest, lowestLevel := "", 100
	for _, mode := range []string{"woodcutting", "mining", "fishing", "combat_training"} {
		skill := modeSkill[mode]
		if snap.Levels[skill] < lowestLevel {
			lowest, lowestLevel = skillNames[skill], snap.Levels[skill]
		}
	}
	return fmt.Sprintf("balanced leveling: total %d, weakest trainable %s %d, aim %d in each trainable skill",
		snap.TotalLevel, lowest, lowestLevel, maxLevel)
}

// pickRoutineScripted is the fallback planner: lowest-level
// trainable skill first (balanced leveling), stable order.
func pickRoutineScripted(routines []Routine) *Routine {
	if len(routines) == 0 {
		return nil
	}
	sorted := append([]Routine(nil), routines...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Level < sorted[j].Level
	})
	return &sorted[0]
}

// parseRoutineChoice extracts a routine mode from model text;
// only exact library modes count.
func parseRoutineChoice(text string, routines []Routine) *Routine {
	lower := strings.ToLower(text)
	for i := range routines {
		if strings.Contains(lower, routines[i].Mode) {
			return &routines[i]
		}
	}
	return nil
}

// planBot picks and assigns the bot's next routine. LLM first
// when a provider exists and caps allow; any failure falls
// back to scripted. Called with s.mu held; the model call
// runs in a goroutine like askModel.
func (s *state) planBot(b *bot, cfg Config) {
	if b.entry == nil || b.planning {
		return
	}
	snap := s.snapshot(b)
	routines := Routines(snap, cfg.GoalMaxLevel)
	b.nextPlan = s.tick + int64(cfg.GoalPlanMinutes*120) // 120 ticks/min
	if len(routines) == 0 {
		s.snapshotProgress(b)
		return
	}
	if b.provider != nil && s.limiter.Allow(b.player.Username, cfg.CallsPerBotPerMin, cfg.CallsPerMinute) {
		b.planning = true
		system := "You are the planner for one Old School RuneScape character. " +
			"Reply with exactly one routine name from the list and nothing else."
		var lines []string
		lines = append(lines, fmt.Sprintf("%s: total level %d, combat %d. Goal: %s",
			snap.Name, snap.TotalLevel, snap.Combat, goalFor(snap, cfg.GoalMaxLevel)))
		for _, r := range routines {
			lines = append(lines, fmt.Sprintf("- %s (%s %d, target %d)", r.Mode, skillNames[r.Skill], r.Level, r.Target))
		}
		if len(snap.QuestsOpen) > 0 {
			lines = append(lines, "Quests in progress: "+strings.Join(snap.QuestsOpen, ", "))
		}
		lines = append(lines, "Pick the next routine.")
		prompt := strings.Join(lines, "\n")
		provider := b.provider
		go func() {
			_, text, err := provider.Generate(context.Background(), system, prompt)
			s.mu.Lock()
			defer s.mu.Unlock()
			b.planning = false
			// Re-snapshot: state may have moved during the call.
			fresh := Routines(s.snapshot(b), cfg.GoalMaxLevel)
			var chosen *Routine
			if err == nil {
				chosen = parseRoutineChoice(text, fresh)
			}
			if chosen == nil {
				chosen = pickRoutineScripted(fresh)
			}
			if chosen != nil {
				s.assignRoutine(b, cfg, *chosen)
			}
		}()
		return
	}
	if chosen := pickRoutineScripted(routines); chosen != nil {
		s.assignRoutine(b, cfg, *chosen)
	}
}

// assignRoutine starts a routine at the bot's real level and
// records goal/target in the persistent progress.
func (s *state) assignRoutine(b *bot, cfg Config, r Routine) {
	site := &Site{ID: b.place.ID, Enabled: true, X: b.place.X, Y: b.place.Y,
		Bots: map[string]int{"woodcutting": 1, "mining": 1, "fishing": 1, "combat_training": 1}}
	b.follow = ""
	if r.Mode == "combat_training" {
		s.assignTrainReal(b, site)
	} else {
		b.train = nil
		s.assignWorkReal(b, site, r.Mode)
	}
	snap := s.snapshot(b)
	if b.entry.Progress == nil {
		b.entry.Progress = &botProgress{}
	}
	p := b.entry.Progress
	p.Goal = goalFor(snap, cfg.GoalMaxLevel)
	p.Routine = r.Mode
	p.TargetSkill = skillNames[r.Skill]
	p.TargetLevel = r.Target
	p.Plans++
	s.snapshotProgress(b)
	b.addEvent(fmt.Sprintf("New goal routine: %s to %s %d.", r.Mode, p.TargetSkill, r.Target), s.now())
	s.log("playerbots: %s goal plan #%d: %s (%s %d -> %d, total %d)",
		b.player.Username, p.Plans, r.Mode, p.TargetSkill, r.Level, r.Target, snap.TotalLevel)
}

// goalTick runs due plans and periodic progress snapshots.
// Called from tickBrain with s.mu held.
func (s *state) goalTick(cfg Config) {
	if !cfg.GoalsEnabled {
		return
	}
	for _, b := range s.bots {
		if !b.goal || b.manual {
			continue
		}
		// Target reached early: replan now.
		if b.entry != nil && b.entry.Progress != nil && b.entry.Progress.TargetLevel > 0 {
			if skill, ok := skillByName(b.entry.Progress.TargetSkill); ok &&
				b.player.Skills().MaxLevel(skill) >= b.entry.Progress.TargetLevel &&
				s.tick < b.nextPlan {
				b.nextPlan = s.tick
			}
		}
		if s.tick >= b.nextPlan {
			s.planBot(b, cfg)
		}
	}
	if s.tick%120 == 0 { // ~1 min: persist progression
		for _, b := range s.bots {
			if b.goal {
				s.snapshotProgress(b)
			}
		}
	}
}

func skillByName(name string) (int, bool) {
	for i, n := range skillNames {
		if strings.EqualFold(n, name) {
			return i, true
		}
	}
	return 0, false
}

// goalBotCount counts currently goal-driven bots.
func (s *state) goalBotCount() int {
	n := 0
	for _, b := range s.bots {
		if b.goal {
			n++
		}
	}
	return n
}
