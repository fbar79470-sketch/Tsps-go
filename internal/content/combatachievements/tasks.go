package combatachievements

import (
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The tasks/ units: one file per content's fight-decided
// tasks upstream, registered here in the main plugin's order.
// Units for bosses not yet ported (KQ, Mole, DKs, Vorkath,
// Sarachnis, Scorpia) register as upstream does; their rules
// simply never fire until the NPC is fought, and Sarachnis/
// Scorpia read the attributes their boss plugins will set.

func (s *state) registerTaskUnits() {
	s.fightMu.Lock()
	if s.taskUnitsRegistered {
		s.fightMu.Unlock()
		return
	}
	s.taskUnitsRegistered = true
	s.fightMu.Unlock()
	// Barrows: the brothers' fights. The chest's tasks are
	// the Barrows plugin's.
	brothers := []string{
		"Ahrim the Blighted", "Dharok the Wretched",
		"Guthan the Infested", "Karil the Tainted",
		"Torag the Corrupted", "Verac the Defiled",
	}
	for _, brother := range brothers {
		s.onKillRules(brother, taskRule{
			taskName: "Defence? What Defence?",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.only("MAGIC")
			},
		})
	}
	s.onKillRules("Karil the Tainted", taskRule{
		taskName: "Just Like That",
		test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
			return fight.onlySpecials()
		},
	})

	// GiantLairs: Obor's and Bryophyta's fights; their chests
	// and free-world kills are the lairs'.
	s.onKillRules("Bryophyta", taskRule{
		taskName: "Protection from Moss",
		test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
			return fight.prayedAtKill("PROTECT_FROM_MAGIC")
		},
	})
	s.onKillRules("Obor", taskRule{
		taskName: "Squashing the Giant",
		test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
			return fight.damageTakenOffPrayer() == 0
		},
	})

	// Kalphite Queen: both forms are one fight (she
	// transforms, she does not die).
	s.onKillRules("Kalphite Queen",
		taskRule{
			taskName: "Prayer Smasher",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.onlyWeaponsNamed("Verac's flail")
			},
		},
		taskRule{
			// Any drain counts, a special attack's, a spell's
			// or a black mask's, and one from her first form
			// still counts.
			taskName: "Chitin Penetrator",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.loweredDefenceLast()
			},
		},
		taskRule{
			// Vengeance Other cast on the player counts too.
			taskName: "Insect Deflection",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.killedByVengeance()
			},
		},
	)

	// Giant Mole.
	const hardHitterHits = 4
	s.onKillRules("Giant Mole",
		taskRule{
			taskName: "Hard Hitter",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				damaging := 0
				for _, hit := range fight.dealt {
					if hit.damage > 0 {
						damaging++
					}
				}
				return damaging <= hardHitterHits
			},
		},
		taskRule{
			taskName: "Avoiding Those Little Arms",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.damageTaken() == 0
			},
		},
	)

	// Dagannoth Kings: all three dead within 9 seconds of
	// the first (Rapid Succession), and Rex dying on the
	// same tick as another king (Toppling the Diarchy). The
	// kills a player took part in are kept for the 9 seconds.
	kings := []string{"Dagannoth Rex", "Dagannoth Prime", "Dagannoth Supreme"}
	const rapidSuccessionTicks = 15 // 9 seconds
	record := func(fight *fightSummary) map[string]int64 {
		now := s.tick()
		s.fightMu.Lock()
		defer s.fightMu.Unlock()
		if s.dkDeaths == nil {
			s.dkDeaths = map[*game.Player]map[string]int64{}
		}
		mine := s.dkDeaths[fight.player]
		if mine == nil {
			mine = map[string]int64{}
		}
		for name, at := range mine {
			if now-at > rapidSuccessionTicks {
				delete(mine, name)
			}
		}
		mine[fight.npcName] = now
		s.dkDeaths[fight.player] = mine
		out := make(map[string]int64, len(mine))
		for name, at := range mine {
			out[name] = at
		}
		return out
	}
	for _, king := range kings {
		s.onKillRules(king,
			taskRule{
				taskName: "Rapid Succession",
				test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
					mine := record(fight)
					for _, name := range kings {
						if _, ok := mine[name]; !ok {
							return false
						}
					}
					return true
				},
			},
			taskRule{
				taskName: "Toppling the Diarchy",
				test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
					// Recorded by either rule: the other may
					// be done already and not asked.
					mine := record(fight)
					now := s.tick()
					sameTick := 0
					rex := false
					for _, name := range kings {
						if mine[name] == now {
							sameTick++
							if name == "Dagannoth Rex" {
								rex = true
							}
						}
					}
					return rex && sameTick >= 2
				},
			},
		)
	}

	// Vorkath: her timing, specials and streaks are the
	// Vorkath plugin's.
	s.onKillRules("Vorkath",
		taskRule{
			taskName: "Stick 'em With the Pointy End",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.onlyMelee()
			},
		},
		taskRule{
			taskName: "The Fremennik Way",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.onlyMelee() && fight.onlyWeapons(-1)
			},
		},
	)
	// Crumble undead is a spell: a kill without magic did
	// not use it.
	s.onKillRules("Zombified Spawn", taskRule{
		taskName: "Zombie Destroyer",
		test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
			if len(fight.dealt) == 0 {
				return false
			}
			for _, hit := range fight.dealt {
				if hit.typ == "MAGIC" {
					return false
				}
			}
			return true
		},
	})

	// Sarachnis: the kill-count tasks finish from kill
	// counts; these read the fight and what the boss did,
	// tracked on the NPC by her plugin.
	s.onKillRules("Sarachnis",
		taskRule{
			taskName: "Newspaper Enthusiast",
			test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
				return fight.onlyMelee("crush")
			},
		},
		taskRule{
			taskName: "Ready to Pounce",
			test: func(_ *fightSummary, event *plugins.NpcDeathEvent) bool {
				return event.NPC.GetAttribute("sarachnis:ranged-twice") != true
			},
		},
		taskRule{
			taskName: "Inspect Repellent",
			test: func(_ *fightSummary, event *plugins.NpcDeathEvent) bool {
				return event.NPC.GetAttribute("sarachnis:dealt-damage") != true
			},
		},
	)

	// Scorpia: her fight marks her when one of the guardians
	// she calls is killed; a guardian that despawns idle
	// does not count.
	s.onKillRules("Scorpia", taskRule{
		taskName: "Guardians No More",
		test: func(_ *fightSummary, event *plugins.NpcDeathEvent) bool {
			return event.NPC.GetAttribute("scorpia:guardian-killed") != true
		},
	})

	// King Black Dragon: Antifire Protection checked when he
	// dies. Any antifire potion counts, and so does every
	// shield that protects like the anti-dragon shield. Only
	// the potion counts: other dragonfire immunity is not
	// "an antifire potion active".
	s.onKillRules("King Black Dragon", taskRule{
		taskName: "Antifire Protection",
		test: func(fight *fightSummary, _ *plugins.NpcDeathEvent) bool {
			return dragonfire.PotionTier(fight.player) >= dragonfire.TierAntifire &&
				dragonfire.HasDragonProtectionGear(fight.player)
		},
	})
}
