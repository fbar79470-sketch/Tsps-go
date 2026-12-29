package ircclient

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const HelpText = "commands: !look !move <x> <y> !say <text> !inv !stats !npc <index> [option] !obj <id> <x> <y> [action] !logout !help — plain text = public chat"

// HandleCommand runs one !command (or plain text = public chat) and
// returns reply lines for the interface that issued it.
func (c *Client) HandleCommand(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	if !strings.HasPrefix(line, "!") {
		if err := c.Say(line); err != nil {
			return []string{"say failed: " + err.Error()}
		}
		return nil
	}
	fields := strings.Fields(line)
	args := fields[1:]
	ints := func(n int) ([]int, bool) {
		if len(args) < n {
			return nil, false
		}
		out := make([]int, n)
		for i := 0; i < n; i++ {
			v, err := strconv.Atoi(args[i])
			if err != nil {
				return nil, false
			}
			out[i] = v
		}
		return out, true
	}
	switch fields[0] {
	case "!help":
		return []string{HelpText}
	case "!look", "!pos", "!where":
		s := c.Snapshot()
		if !s.HasPos {
			return []string{"position unknown yet (logged in: " + strconv.FormatBool(s.LoggedIn) + ")"}
		}
		return []string{fmt.Sprintf("%s at %d,%d plane %d, run %d%%, combat %d, total %d",
			s.Display, s.X, s.Y, s.Level, s.RunEnergy, s.Combat, s.TotalLevel)}
	case "!move", "!walk":
		v, ok := ints(2)
		if !ok {
			return []string{"usage: !move <x> <y>"}
		}
		if err := c.WalkTo(v[0], v[1]); err != nil {
			return []string{"move failed: " + err.Error()}
		}
		return []string{fmt.Sprintf("walking to %d,%d", v[0], v[1])}
	case "!say":
		text := strings.TrimSpace(strings.TrimPrefix(line, "!say"))
		if text == "" {
			return []string{"usage: !say <text>"}
		}
		if err := c.Say(text); err != nil {
			return []string{"say failed: " + err.Error()}
		}
		return nil
	case "!inv", "!inventory":
		s := c.Snapshot()
		if len(s.Inventory) == 0 {
			if s.InvKnown {
				return []string{"inventory empty"}
			}
			return []string{"inventory not received yet"}
		}
		slots := make([]int, 0, len(s.Inventory))
		for slot := range s.Inventory {
			slots = append(slots, slot)
		}
		sort.Ints(slots)
		parts := make([]string, 0, len(slots))
		for _, slot := range slots {
			it := s.Inventory[slot]
			parts = append(parts, fmt.Sprintf("[%d] item %d x%d", slot, it[0], it[1]))
		}
		return []string{"inventory: " + strings.Join(parts, ", ")}
	case "!stats":
		s := c.Snapshot()
		if len(s.Skills) == 0 {
			return []string{"stats not received yet"}
		}
		ids := make([]int, 0, len(s.Skills))
		for id := range s.Skills {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		parts := make([]string, 0, len(ids))
		for _, id := range ids {
			sk := s.Skills[id]
			parts = append(parts, fmt.Sprintf("%d:%d/%d", id, sk.Current, sk.Base))
		}
		return []string{fmt.Sprintf("total %d combat %d — skill current/base by id: %s",
			s.TotalLevel, s.Combat, strings.Join(parts, " "))}
	case "!npc":
		v, ok := ints(1)
		if !ok {
			return []string{"usage: !npc <index> [option 1-5]"}
		}
		option := 1
		if len(args) > 1 {
			if o, err := strconv.Atoi(args[1]); err == nil {
				option = o
			}
		}
		if err := c.NpcOption(v[0], option); err != nil {
			return []string{"npc failed: " + err.Error()}
		}
		return []string{fmt.Sprintf("npc %d option %d", v[0], option)}
	case "!obj", "!object":
		v, ok := ints(3)
		if !ok {
			return []string{"usage: !obj <id> <x> <y> [action]"}
		}
		action := ""
		if len(args) > 3 {
			action = strings.Join(args[3:], " ")
		}
		if err := c.LocInteract(v[0], v[1], v[2], action); err != nil {
			return []string{"obj failed: " + err.Error()}
		}
		return []string{fmt.Sprintf("obj %d at %d,%d %s", v[0], v[1], v[2], action)}
	case "!logout":
		c.Close()
		return []string{"logging out"}
	default:
		return []string{"unknown command — " + HelpText}
	}
}
