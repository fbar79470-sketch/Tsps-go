package prayer

// Phase 253 gap fix: Prayer scoreboard.
//
// Bones buried, ashes scattered and altar recharges were
// visible only in the moment (the dig line, the recharge
// line) and left no record; current points were skills-tab
// only. ::prayer / prayer:scoreboard now report the
// standing anywhere; a bone actually consumed, ashes
// actually scattered, a remote (bonecrusher/altar/league)
// burial, XP actually granted and an altar pray that
// restores (or finds Prayer already full) count lifetime.
// Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime Prayer totals (Phase 253).
const (
	bonesBuriedAttr253  = "prayer:bones-buried"
	groundBuriedAttr253 = "prayer:ground-bones-buried"
	remoteBuriedAttr253 = "prayer:remote-buried"
	ashesAttr253        = "prayer:ashes-scattered"
	xpEarnedAttr253     = "prayer:xp-earned"
	altarPraysAttr253   = "prayer:altar-prays"
	pointsRestored253   = "prayer:points-restored"
	fullAltarPrays253   = "prayer:full-altar-prays"
	lastBoneAttr253     = "prayer:last-bone-id"
)

func attr253(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func add253(p *game.Player, key string, amount int) {
	if p != nil && amount > 0 {
		p.SetAttribute(key, attr253(p, key)+amount)
	}
}

func bump253(p *game.Player, key string) { add253(p, key, 1) }

// recordBone253 counts a buried bone and remembers it.
func recordBone253(p *game.Player, key string, itemID int) {
	bump253(p, key)
	if p != nil && itemID > 0 {
		p.SetAttribute(lastBoneAttr253, itemID)
	}
}

// prayerScoreboard253 is the scoreboard snapshot: lifetime
// burials/scatters/altar prays, live points and the bones
// and ashes carried. Read-only (tables are only read).
func (pr *prayer) prayerScoreboard253(p *game.Player) map[string]any {
	board := map[string]any{
		"bonesBuried": 0, "groundBonesBuried": 0,
		"remoteBuried": 0, "totalBuried": 0,
		"ashesScattered": 0, "xpEarned": 0,
		"altarPrays": 0, "pointsRestored": 0,
		"fullAltarPrays": 0, "lastBoneID": -1,
		"prayerLevel": 0, "currentPoints": 0, "maxPoints": 0,
		"pointsMissing": 0, "full": false,
		"bonesHeld": 0, "ashesHeld": 0, "burying": false,
		"buryWithoutAsking": false,
	}
	if p == nil {
		return board
	}
	board["bonesBuried"] = attr253(p, bonesBuriedAttr253)
	board["groundBonesBuried"] = attr253(p, groundBuriedAttr253)
	board["remoteBuried"] = attr253(p, remoteBuriedAttr253)
	board["totalBuried"] = board["bonesBuried"].(int) +
		board["groundBonesBuried"].(int) +
		board["remoteBuried"].(int)
	board["ashesScattered"] = attr253(p, ashesAttr253)
	board["xpEarned"] = attr253(p, xpEarnedAttr253)
	board["altarPrays"] = attr253(p, altarPraysAttr253)
	board["pointsRestored"] = attr253(p, pointsRestored253)
	board["fullAltarPrays"] = attr253(p, fullAltarPrays253)
	if last := attr253(p, lastBoneAttr253); last > 0 {
		board["lastBoneID"] = last
	}
	board["buryWithoutAsking"] =
		p.GetAttribute(BuryWithoutAskingAttribute) == true
	if pr != nil {
		_, burying := pr.sessions[p]
		board["burying"] = burying
	}
	if skills := p.Skills(); skills != nil {
		current := skills.CurrentLevel(game.SkillPrayer)
		max := skills.MaxLevel(game.SkillPrayer)
		board["prayerLevel"] = max
		board["currentPoints"] = current
		board["maxPoints"] = max
		if max > current {
			board["pointsMissing"] = max - current
		}
		board["full"] = current >= max
	}
	if inv := p.Inventory(); inv != nil && pr != nil {
		bones, ashes := 0, 0
		for _, item := range inv.Items() {
			if !item.IsValid() {
				continue
			}
			amount := item.Amount()
			if amount < 1 {
				amount = 1
			}
			switch {
			case pr.inventoryBoneFor(item.ID()) != nil:
				bones += amount
			case pr.ashFor(item.ID()) != nil:
				ashes += amount
			}
		}
		board["bonesHeld"] = bones
		board["ashesHeld"] = ashes
	}
	return board
}

// prayerScoreboardLine253 renders the scoreboard.
func (pr *prayer) prayerScoreboardLine253(p *game.Player) string {
	board := pr.prayerScoreboard253(p)
	return fmt.Sprintf(
		"Prayer: %d bone(s) buried, %d ashes scattered, "+
			"%d altar pray(s) restoring %d point(s) lifetime; "+
			"%d/%d points now, %d bone(s) and %d ashes held.",
		board["totalBuried"], board["ashesScattered"],
		board["altarPrays"], board["pointsRestored"],
		board["currentPoints"], board["maxPoints"],
		board["bonesHeld"], board["ashesHeld"])
}

func (pr *prayer) registerPrayerScoreboard253(api *plugins.Api) {
	for _, key := range []string{
		bonesBuriedAttr253, groundBuriedAttr253,
		remoteBuriedAttr253, ashesAttr253, xpEarnedAttr253,
		altarPraysAttr253, pointsRestored253,
		fullAltarPrays253, lastBoneAttr253,
	} {
		api.PersistAttribute(key, 0)
	}
	api.RegisterCommand("prayer",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				pr.prayerScoreboardLine253(event.Player))
			return true
		}, game.RightsNone, "Prayer scoreboard")
	// prayer:scoreboard {player, ...}: fills the snapshot
	// fields into the request map.
	api.OnCustomEvent("prayer:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range pr.prayerScoreboard253(p) {
				req[key] = value
			}
		})
}
