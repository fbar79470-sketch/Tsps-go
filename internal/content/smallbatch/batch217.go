package smallbatch

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 217 gap fixes: cores that landed without their
// producer, protection or cold.
//
//   - Emotes answers emotes:unlock (mime and Drill Demon
//     varbits) but nothing emitted it: completing the Mime
//     or Sergeant Damien random event (Phase 216) paid the
//     shared reward and unlocked nothing, so the Glass Box /
//     Climb Rope / Lean / Glass Wall and Drill Demon emotes
//     stayed locked forever.
//   - SerpentineHelm upkeep called StartPoisonImmunity,
//     the NPC immunity timer, which player poison checks
//     never read (they read the poison clock), and did so
//     even for an uncharged helm: a charged helm gave no
//     poison/venom immunity at all. Upkeep now refreshes
//     the clock's brief protection, charged helms only.
//   - Wintertodt had points and crates but no cold, and
//     RingOfLife's ring-of-life:activate (its low-warmth
//     save) had no asker. Warmth now drains inside, a lit
//     brazier restores it, an empty warmth meter bites,
//     and a bite that would leave a tenth of Hitpoints
//     asks the ring first.

// randomEmoteVarbits217 is the emote varbit(s) a completed
// random event unlocks, in unlock order: each Mime
// completion unlocks the next mime emote; the Drill Demon
// emotes share one varbit.
func randomEmoteVarbits217(kind string) []string {
	switch kind {
	case "mime":
		return []string{
			"emote_glassbox", "emote_climbrope",
			"emote_lean", "emote_glasswall",
		}
	case "drill-demon":
		return []string{"emote_drilldemon"}
	case "gravedigger":
		// Phase 218: Zombie Walk, then Zombie Dance.
		return []string{
			"emote_zombie_walk", "emote_zombie_dance",
		}
	}
	return nil
}

// unlockRandomEmote217 emits emotes:unlock for each
// candidate varbit until the Emotes answerer reports a
// fresh unlock (already-unlocked varbits answer nothing),
// so repeat Mime completions walk the four emotes and a
// fifth unlocks nothing. Returns the varbit unlocked.
func unlockRandomEmote217(p *game.Player, kind string) string {
	if p == nil {
		return ""
	}
	for _, varbit := range randomEmoteVarbits217(kind) {
		req := map[string]any{
			"player": p, "varbit": varbit, "unlocked": false,
		}
		instance.emit("RandomEvents", "emotes:unlock", req)
		if unlocked, _ := req["unlocked"].(bool); unlocked {
			return varbit
		}
	}
	return ""
}

// serpentineProtection217 reports whether the worn
// serpentine helm currently protects: worn, charged id
// and scales remaining. The protection answerer and the
// upkeep share it.
func serpentineProtection217(p *game.Player) bool {
	helm, worn := serpentineWorn190(p)
	return worn && helm.Amount() > 0 &&
		serpentineCharges190(helm) > 0
}

// serpentineProtect217 refreshes the player's poison
// clock brief protection (poison and venom) while a
// charged helm is worn. False when unprotected, so an
// uncharged helm grants nothing.
func serpentineProtect217(p *game.Player) bool {
	if p == nil || p.GetCombat() == nil ||
		!serpentineProtection217(p) {
		return false
	}
	p.GetCombat().PoisonClock().ProtectBriefly(2, true)
	return true
}

// Wintertodt warmth: 100 on entry, one point per ten
// process ticks inside, a lit brazier restores 25. At
// zero warmth every tenth tick bites for two Hitpoints.
const (
	wintertodtWarmthAttr217 = "wintertodt:warmth"
	wintertodtTicksAttr217  = "wintertodt:cold-ticks"
	wintertodtMaxWarmth217  = 100
	wintertodtBrazier217    = 25
	wintertodtColdHit217    = 2
)

// wintertodtWarm217 restores warmth, clamped to the cap.
// Returns the new warmth.
func wintertodtWarm217(p *game.Player, by int) int {
	if p == nil {
		return 0
	}
	warmth := attrInt194(p, wintertodtWarmthAttr217) + by
	if warmth > wintertodtMaxWarmth217 {
		warmth = wintertodtMaxWarmth217
	}
	if warmth < 0 {
		warmth = 0
	}
	p.SetAttribute(wintertodtWarmthAttr217, warmth)
	return warmth
}

// wintertodtCold217 is one process tick inside: warmth
// drains slowly; empty warmth bites. A bite that would
// leave a tenth of Hitpoints or less (but not death)
// asks ring-of-life:activate first, and a ring save
// clears the inside flag instead of biting. Returns
// whether the cold bit this tick.
func wintertodtCold217(p *game.Player) bool {
	if p == nil || !attrBool194(p, "wintertodt:inside") {
		return false
	}
	ticks := attrInt194(p, wintertodtTicksAttr217) + 1
	if ticks < 10 {
		p.SetAttribute(wintertodtTicksAttr217, ticks)
		return false
	}
	p.SetAttribute(wintertodtTicksAttr217, 0)
	warmth := attrInt194(p, wintertodtWarmthAttr217)
	if warmth > 0 {
		p.SetAttribute(wintertodtWarmthAttr217, warmth-1)
		return false
	}
	if p.Skills() != nil {
		current := p.Skills().CurrentLevel(game.SkillHitpoints)
		max := p.Skills().MaxLevel(game.SkillHitpoints)
		remaining := current - wintertodtColdHit217
		if remaining > 0 && remaining <= max/10 {
			req := map[string]any{
				"player": p, "activated": false,
			}
			instance.emit("Wintertodt",
				"ring-of-life:activate", req)
			if activated, _ := req["activated"].(bool); activated {
				p.SetAttribute("wintertodt:inside", false)
				return false
			}
		}
	}
	p.SendMessage("The Wintertodt's cold bites into you.")
	if p.GetCombat() != nil {
		p.GetCombat().HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(
				wintertodtColdHit217, game.HitMaskBlue)})
	}
	return true
}

func registerWintertodt217(api *plugins.Api) {
	api.PersistAttribute(wintertodtWarmthAttr217, 0)
	api.PersistAttribute(wintertodtTicksAttr217, 0)
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event != nil && event.Player != nil &&
			!event.Player.IsPlayerBot() {
			wintertodtCold217(event.Player)
		}
	})
	// Leaving through the doors ends the cold; entry and
	// the brazier set warmth in batch199_raids.go.
	api.OnObjectInteractionNamed("Doors of Dinh",
		map[string]plugins.ObjectInteractionHandler{
			"Exit": func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if p != nil &&
					attrBool194(p, "wintertodt:inside") {
					p.SetAttribute("wintertodt:inside", false)
					p.SetAttribute(wintertodtWarmthAttr217, 0)
					p.SendMessage("You leave the Wintertodt's cold behind.")
				}
				return true
			},
		})
}
