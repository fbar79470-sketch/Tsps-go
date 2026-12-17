package godwars

// rules.go is Rules.GodWars.js: pure access rules, kept free
// of game objects.

const (
	requiredKillCount       = 40
	trollStrongholdDadStage = 20
)

type ruleResult struct {
	ok            bool
	reason        string
	tiesRope      bool
	spendsEssence int
	consumesKey   bool
	required      int
}

// canMoveBoulder is Rules.canMoveBoulder.
func canMoveBoulder(questStage, strength, agility int) ruleResult {
	if questStage < trollStrongholdDadStage {
		return ruleResult{reason: "You need to have helped the Troll Stronghold before venturing further."}
	}
	if strength < 60 && agility < 60 {
		return ruleResult{reason: "You need a Strength or Agility level of 60 to move this boulder."}
	}
	return ruleResult{ok: true}
}

// canClimbEntrance is Rules.canClimbEntrance.
func canClimbEntrance(questStage int, hasRope, roped bool) ruleResult {
	if questStage < trollStrongholdDadStage {
		return ruleResult{reason: "You need to have helped the Troll Stronghold before venturing down there."}
	}
	if roped {
		return ruleResult{ok: true}
	}
	if !hasRope {
		return ruleResult{reason: "You need a rope to climb down this hole."}
	}
	return ruleResult{ok: true, tiesRope: true}
}

// canOpenBossDoor is Rules.canOpenBossDoor: enough essence is
// spent first, else an ecumenical key melts into it.
func canOpenBossDoor(killCount int, hasKey bool, required int) ruleResult {
	if required == 0 {
		required = requiredKillCount
	}
	if killCount >= required {
		return ruleResult{ok: true, spendsEssence: required}
	}
	if hasKey {
		return ruleResult{ok: true, consumesKey: true}
	}
	return ruleResult{required: required}
}
