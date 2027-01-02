package smallbatch

// Phase 235 gap fixes: alchemist/artisan Demonic Pacts,
// the Brimhaven Agility Arena scoreboard and the Blast
// Furnace scoreboard (with a real permit expiry).
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance/vitality/reaper/delver/forager/angler/
//     trapper/pilferer/runesmith pacts existed (Phases
//     223-234); ::league pact refused the rest, and
//     Herblore/Crafting had no boost pact. Alchemist
//     (Herblore) and artisan (Crafting) join them on the
//     same landed-hit seam.
//   - Brimhaven Agility Arena tracked laps and tickets
//     with no scoreboard, and spending tickets erased the
//     only record of earning them. ::brimhaven /
//     brimhaven-agility-arena:scoreboard now report the
//     standing and tagging the pillar counts a lifetime
//     tickets-earned total; the flashing-pillar scene
//     remains a named gap.
//   - Blast Furnace tracked dispenser bars, the coffer
//     and a permit flag with no scoreboard and no lifetime
//     smelted count, and the "ten minute" permit was a
//     boolean that never expired. ::blastfurnace /
//     blast-furnace:scoreboard now report the standing,
//     smelting counts lifetime bars, and the permit is a
//     real ten-minute expiry (a legacy flag value reads as
//     expired); the machinery jobs remain a named gap.

import (
	"fmt"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Alchemist / artisan pacts ----------------------------------------------

// pactAlchemist235 is the alchemist pact: Herblore +1 per
// landed hit, capped like aegis/precision (Phase 228), so
// it tops current Herblore up to at most max+5 and never
// lowers a higher boost.
func pactAlchemist235(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "alchemist", game.SkillHerblore)
}

// pactArtisan235 is the artisan pact: Crafting +1 per
// landed hit.
func pactArtisan235(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "artisan", game.SkillCrafting)
}

func registerLeaguePacts235(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactAlchemist235(event)
			pactArtisan235(event)
		})
}

// --- Brimhaven Agility Arena scoreboard -------------------------------------

const brimhavenTicketsEarnedAttr235 = "brimhaven-agility-arena:tickets-earned"

// brimhavenTicketEarned235 records tagging the pillar: one
// more lifetime ticket earned, a total spending cannot
// erase. No such counter existed before.
func brimhavenTicketEarned235(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(brimhavenTicketsEarnedAttr235,
		attrInt194(p, brimhavenTicketsEarnedAttr235)+1)
}

// brimhavenScoreboard235 is the scoreboard snapshot: the
// asking player's laps, tickets held, lifetime tickets
// earned, the Agility XP the held tickets exchange for,
// whether the pirate's hook is affordable and how many
// more tickets it needs.
func brimhavenScoreboard235(p *game.Player) map[string]any {
	board := map[string]any{
		"laps": 0, "tickets": 0, "ticketsEarned": 0,
		"xpValue": 0, "hookAffordable": false,
		"hookTicketsNeeded": 800,
	}
	if p == nil {
		return board
	}
	tickets := attrInt194(p, "brimhaven-agility-arena:tickets")
	if tickets < 0 {
		tickets = 0
	}
	board["laps"] = attrInt194(p, "brimhaven-agility-arena:laps")
	board["tickets"] = tickets
	board["ticketsEarned"] = attrInt194(p,
		brimhavenTicketsEarnedAttr235)
	board["xpValue"] = tickets * 240
	board["hookAffordable"] = tickets >= 800
	if tickets < 800 {
		board["hookTicketsNeeded"] = 800 - tickets
	} else {
		board["hookTicketsNeeded"] = 0
	}
	return board
}

// brimhavenScoreboardLine235 renders the scoreboard.
func brimhavenScoreboardLine235(p *game.Player) string {
	board := brimhavenScoreboard235(p)
	line := fmt.Sprintf(
		"Brimhaven Agility Arena: %d lap(s), %d ticket(s) "+
			"held (%d earned lifetime), worth %d Agility XP.",
		board["laps"], board["tickets"],
		board["ticketsEarned"], board["xpValue"])
	if affordable, _ := board["hookAffordable"].(bool); affordable {
		line += " Pirate's hook affordable."
	} else {
		line += fmt.Sprintf(" Pirate's hook needs %d more ticket(s).",
			board["hookTicketsNeeded"])
	}
	return line
}

func registerBrimhaven235(api *plugins.Api) {
	api.PersistAttribute(brimhavenTicketsEarnedAttr235, 0)
	api.RegisterCommand("brimhaven",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				brimhavenScoreboardLine235(event.Player))
			return true
		}, game.RightsNone, "Brimhaven Agility Arena scoreboard")
	// brimhaven-agility-arena:scoreboard {player, ...}:
	// fills the snapshot fields into the request map.
	api.OnCustomEvent("brimhaven-agility-arena:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range brimhavenScoreboard235(p) {
				req[key] = value
			}
		})
}

// --- Blast Furnace scoreboard + permit expiry -------------------------------

const blastBarsSmeltedAttr235 = "blast-furnace:bars-smelted"

// blastPermitSeconds235 is the foreman permit's ten
// minutes, now actually enforced.
const blastPermitSeconds235 = 600

// blastPermitActive235 reports whether the paid permit is
// still running at now (unix seconds). The stored value
// is the expiry; a legacy boolean flag (1) reads expired.
func blastPermitActive235(p *game.Player, now int64) bool {
	if p == nil {
		return false
	}
	return int64(attrInt194(p, "blast-furnace:permit-until")) > now
}

// blastPermitGrant235 starts a fresh ten-minute permit and
// returns its expiry.
func blastPermitGrant235(p *game.Player, now int64) int64 {
	until := now + blastPermitSeconds235
	if p != nil {
		p.SetAttribute("blast-furnace:permit-until", int(until))
	}
	return until
}

// blastBarsSmelted235 records a conveyor smelt in the
// lifetime bars counter, which never existed before.
func blastBarsSmelted235(p *game.Player, bars int) {
	if p == nil || bars <= 0 {
		return
	}
	p.SetAttribute(blastBarsSmeltedAttr235,
		attrInt194(p, blastBarsSmeltedAttr235)+bars)
}

// blastScoreboard235 is the scoreboard snapshot at now:
// bars waiting in the dispenser (total and kinds), the
// coffer balance, permit state and whole minutes left,
// lifetime bars smelted, Smithing level and whether use
// is free (level 60+).
func blastScoreboard235(p *game.Player, now int64) map[string]any {
	board := map[string]any{
		"barsInDispenser": 0, "barKinds": 0, "coffer": 0,
		"permitActive": false, "permitMinutesLeft": 0,
		"barsSmelted": 0, "smithingLevel": 1, "freeUse": false,
	}
	if p == nil {
		return board
	}
	stored := contents198(p, blastStateAttr198)
	total := 0
	for _, item := range stored {
		if item.amount > 0 {
			total += item.amount
		}
	}
	board["barsInDispenser"] = total
	board["barKinds"] = len(stored)
	board["coffer"] = attrInt194(p, "blast-furnace:coffer")
	if blastPermitActive235(p, now) {
		board["permitActive"] = true
		left := int64(attrInt194(p,
			"blast-furnace:permit-until")) - now
		board["permitMinutesLeft"] = int((left + 59) / 60)
	}
	board["barsSmelted"] = attrInt194(p, blastBarsSmeltedAttr235)
	level := skillLevel194(p, game.SkillSmithing)
	board["smithingLevel"] = level
	board["freeUse"] = level >= 60
	return board
}

// blastScoreboardLine235 renders the scoreboard.
func blastScoreboardLine235(p *game.Player, now int64) string {
	board := blastScoreboard235(p, now)
	line := fmt.Sprintf(
		"Blast Furnace: %d bar(s) in the dispenser, "+
			"%d smelted lifetime, coffer %d coins.",
		board["barsInDispenser"], board["barsSmelted"],
		board["coffer"])
	if free, _ := board["freeUse"].(bool); free {
		line += " Free use (60+ Smithing)."
	} else if active, _ := board["permitActive"].(bool); active {
		line += fmt.Sprintf(" Permit: %d minute(s) left.",
			board["permitMinutesLeft"])
	} else {
		line += " No permit; pay the foreman or reach 60 Smithing."
	}
	return line
}

func registerBlast235(api *plugins.Api) {
	api.PersistAttribute(blastBarsSmeltedAttr235, 0)
	api.RegisterCommand("blastfurnace",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(blastScoreboardLine235(
				event.Player, time.Now().Unix()))
			return true
		}, game.RightsNone, "Blast Furnace scoreboard")
	// blast-furnace:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("blast-furnace:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range blastScoreboard235(
				p, time.Now().Unix()) {
				req[key] = value
			}
		})
}
