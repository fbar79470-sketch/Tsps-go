package smallbatch

// Phase 193 world entries: Elvarg, GiantMole, Levers,
// Music. See batch193.go header for named gaps.
//
// Gap fixes: Elvarg answers elvarg:enter/-leave (Dragon
// Slayer asked, nobody answered); Music answers
// music:unlock-track (quests/sailing asked, nobody
// answered).
//
// Named gaps: Elvarg's private-area encounter is a
// per-player spawned NPC without the area canAttack gate;
// GiantMole burrowing moves her between the fixed spots
// without the hidden phase and instance tunnels are a
// fee prompt only; Levers pull without the obstacle-runner
// reach/facing steps; Music playlists/jukebox selection
// are not driven (unlocks, cape and air guitar are).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Elvarg ---------------------------------------------------------------

const (
	elvargBaseID193     = 816
	elvargKilledAttr193 = "dragon-slayer:elvarg-killed"
	elvargInsideAttr193 = "elvarg:inside-lair"
)

var elvargIDs193 = []int{816, 817, 8033, 6349, 6118}

type elvargMethod193 struct {
	game.BaseCombatMethod
	dragonfire bool
	delay      int
}

func elvargBreathDelay193(attacker, target *game.Mobile) int {
	distance := gap190(attacker, target)
	delay := (60 + 10*distance) / 30
	if delay < 3 {
		delay = 3
	}
	return delay
}

// elvargDragonfireMax193 is the protection table: shield,
// prayer and antifire each step the max down.
func elvargDragonfireMax193(shield, prayer, antifire, superAntifire bool) (int, string) {
	switch {
	case superAntifire:
		return 0, "You are completely protected from the dragon fire."
	case shield && prayer && antifire:
		return 4, "Your shield absorbs most of the dragon fire."
	case shield && (prayer || antifire):
		return 7, "Your shield absorbs most of the dragon fire."
	case shield:
		return 10, "Your shield absorbs most of the dragon fire."
	case prayer && antifire:
		return 40, "You manage to resist some of the dragon fire."
	case prayer || antifire:
		return 55, "You manage to resist some of the dragon fire."
	default:
		return 70, "You're horribly burnt by the dragon fire!"
	}
}

func elvargDragonfireDamage193(p *game.Player) int {
	shieldID := wornID(p, game.ShieldSlot)
	shield := shieldID == 11283 || shieldID == 11284 ||
		shieldID == 22002 || shieldID == 22003 || shieldID == 1540
	prayer := game.PrayerActive(&p.Mobile, game.PrayerProtectFromMagic)
	antifire := p.GetCombat() != nil &&
		p.GetCombat().FireImmunitySecondsRemaining() > 0
	maxHit, message := elvargDragonfireMax193(shield, prayer, antifire, false)
	p.SendMessage(message)
	instance.emit("Elvarg", "dragonfire:breath",
		map[string]any{"player": p, "absorbed": false})
	if p.Skills() != nil {
		level := p.Skills().CurrentLevel(game.SkillPrayer)
		if level >= 10 {
			p.Skills().SetCurrentLevels(game.SkillPrayer, level-level/10)
			p.Skills().UpdateSkill(game.SkillPrayer)
		}
	}
	if maxHit <= 0 {
		return 0
	}
	return int(randFloat193() * float64(maxHit+1))
}

func (m *elvargMethod193) Type() game.CombatType {
	if m.dragonfire {
		return game.CombatTypeMagic
	}
	return game.CombatTypeMelee
}
func (m *elvargMethod193) AttackDistance(*game.Mobile) int { return 8 }
func (m *elvargMethod193) AttackSpeed(*game.Mobile) int    { return 4 }
func (m *elvargMethod193) Start(attacker, target *game.Mobile) {
	m.dragonfire = gap190(attacker, target) > 1 || randFloat193() < 0.5
	if !m.dragonfire {
		attacker.PerformAnimation(80, 0)
		return
	}
	m.delay = elvargBreathDelay193(attacker, target)
	attacker.PerformAnimation(81, 0)
	if npc := attacker.AsNPC(); npc != nil {
		if victim := target.AsPlayer(); victim != nil {
			game.CreateProjectile(npc, victim, 130, 51,
				60+10*gap190(attacker, target), 17, 17).
				WithAngle(15).WithProgress(200).SendProjectile()
		}
	}
	target.PerformGraphic(131, m.delay*30, 90)
}
func (m *elvargMethod193) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if m.dragonfire {
		hit := game.NewPendingHitConfig(attacker, target, m,
			game.PendingHitConfig{Delay: m.delay})
		if p := target.AsPlayer(); p != nil {
			hit.SetTotalDamage(elvargDragonfireDamage193(p))
		} else {
			hit.SetTotalDamage(int(randFloat193() * 71))
		}
		hit.MarkProtectionBypassed()
		return []*game.PendingHit{hit}
	}
	hit := game.NewPendingHit(attacker, target, m, 1)
	scaleHit190(hit, attacker, 8)
	return []*game.PendingHit{hit}
}

type elvargEncounter193 struct {
	npc      *game.NPC
	active   bool
	killed   bool
	watching bool
}

var elvargEncounters193 = map[*game.Player]*elvargEncounter193{}

var ElvargPlugin = plugins.Plugin{
	Name:        "Elvarg",
	Description: "Elvarg for Dragon Slayer: her lair, melee and dragonfire breath checked against antifire protection, and her kill state.",
	Register: func(api *plugins.Api) {
		instance.remember("Elvarg", api)
		api.PersistAttribute(elvargInsideAttr193, false)
		api.RegisterNpcCombatMethodProvider(elvargIDs193,
			func(*game.NPC) any { return &elvargMethod193{} }, false)
		api.OnCustomEvent("bestiary:encounters", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if ids, ok := req["npcIds"].(map[int]bool); ok {
					ids[elvargBaseID193] = true
				}
			}
		})
		api.OnCustomEvent("elvarg:enter", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			if handled, _ := req["handled"].(bool); handled {
				return
			}
			if killed, _ := p.GetAttribute(elvargKilledAttr193).(bool); killed {
				return
			}
			encounter := elvargEncounters193[p]
			if encounter == nil || encounter.npc == nil ||
				!encounter.npc.IsRegistered() {
				encounter = &elvargEncounter193{}
				encounter.npc = api.SpawnNpc(elvargBaseID193,
					game.Location{X: 2852, Y: 9637, Z: 0}, p)
				elvargEncounters193[p] = encounter
				p.SetAttribute(elvargInsideAttr193, true)
			}
			encounter.active = true
			if aggressive, present := req["aggressive"].(bool); present {
				encounter.active = aggressive
			}
			encounter.watching = false
			req["npc"] = encounter.npc
			req["handled"] = true
			if encounter.active && encounter.npc != nil &&
				encounter.npc.GetCombat() != nil {
				encounter.npc.GetCombat().Attack(&p.Mobile)
			}
		})
		api.OnCustomEvent("elvarg:leave", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			encounter := elvargEncounters193[p]
			if p == nil || encounter == nil {
				return
			}
			if encounter.killed {
				delete(elvargEncounters193, p)
				p.SetAttribute(elvargInsideAttr193, false)
				return
			}
			encounter.active = false
			encounter.watching = true
			if encounter.npc != nil && encounter.npc.GetCombat() != nil {
				encounter.npc.GetCombat().Reset()
			}
			if p.GetCombat() != nil {
				p.GetCombat().Reset()
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.NPC == nil {
				return
			}
			for _, encounter := range elvargEncounters193 {
				if encounter.npc == event.NPC {
					encounter.killed = true
					encounter.active = false
				}
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			if inside, _ := event.Player.GetAttribute(elvargInsideAttr193).(bool); inside {
				event.Player.SetAttribute(elvargInsideAttr193, false)
				event.Player.SetLocation(game.Location{X: 2845, Y: 9636, Z: 0})
			}
		})
		cleanup := func(p *game.Player) {
			if p == nil || elvargEncounters193[p] == nil {
				return
			}
			delete(elvargEncounters193, p)
			p.SetLocation(game.Location{X: 2845, Y: 9636, Z: 0})
		}
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
		api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
	},
}

// --- GiantMole ------------------------------------------------------------

var moleBurrowSpots193 = []game.Location{
	{X: 1739, Y: 5220}, {X: 1775, Y: 5232}, {X: 1737, Y: 5208},
	{X: 1778, Y: 5207}, {X: 1753, Y: 5197}, {X: 1778, Y: 5187},
	{X: 1741, Y: 5177}, {X: 1758, Y: 5179}, {X: 1746, Y: 5170},
	{X: 1775, Y: 5173}, {X: 1778, Y: 5164}, {X: 1760, Y: 5163},
	{X: 1753, Y: 5150},
}

func moleShouldBurrow193(hp, maxHP int, roll float64) bool {
	if maxHP <= 0 || hp <= 10 {
		return false
	}
	fraction := float64(hp) / float64(maxHP)
	return fraction > 0.05 && fraction <= 0.5 && roll < 0.25
}

var moleBurrowed193 = map[*game.NPC]bool{}

var GiantMolePlugin = plugins.Plugin{
	Name:        "GiantMole",
	Description: "The Giant Mole in the Falador Mole Hole: melee only, burrowing to fixed resurface spots between 5% and 50% hitpoints.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GiantMole", api)
		api.PersistAttribute("giant-mole:buried", false)
		// Burrowing on damage taken in the burrow window.
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Target == nil {
				return
			}
			npc := event.Target.AsNPC()
			if npc == nil || moleBurrowed193[npc] {
				return
			}
			if cacheDefs != nil {
				if id, ok, err := cacheDefs.GetNpcId("giant_mole"); err == nil && ok && npc.ID != id {
					return
				}
			} else if npc.ID != 5779 {
				return
			}
			hp := npc.CurrentHitpoints()
			maxHP := 0
			if def := npc.Definition(); def != nil {
				maxHP = def.Hitpoints()
			}
			if !moleShouldBurrow193(hp, maxHP, randFloat193()) {
				return
			}
			moleBurrowed193[npc] = true
			npc.PerformAnimation(3314, 0)
			npc.PerformGraphic(571, 0, 0)
			if npc.GetCombat() != nil {
				npc.GetCombat().Reset()
			}
			spot := moleBurrowSpots193[int(randFloat193()*
				float64(len(moleBurrowSpots193)))%len(moleBurrowSpots193)]
			schedule193("GiantMole", 4, func() {
				delete(moleBurrowed193, npc)
				if !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
					return
				}
				npc.SetLocation(spot)
				npc.PerformAnimation(3315, 0)
				npc.PerformGraphic(573, 0, 0)
			})
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NPC != nil {
				delete(moleBurrowed193, event.NPC)
			}
		})
		// Digging in at the mole hill (Falador park).
		api.OnObjectInteractionNamed("Mole hill",
			map[string]plugins.ObjectInteractionHandler{
				"Dig": func(event *plugins.ObjectInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					moleDigIn193(event.Player)
					return true
				},
			})
		api.OnItemOnObjectNamed("Spade", "Mole hill",
			func(event *plugins.ItemOnObjectEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				moleDigIn193(event.Player)
				return true
			}, nil)
		// The well rope back out.
		api.OnObjectInteractionNamed("Rope",
			map[string]plugins.ObjectInteractionHandler{
				"Climb": func(event *plugins.ObjectInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					at := event.Location
					if at.X < 1720 || at.X > 1795 || at.Y < 5120 || at.Y > 5250 {
						return false
					}
					event.Player.SetLocation(game.Location{X: 2984, Y: 3314, Z: 0})
					return true
				},
			})
	},
}

func moleDigIn193(p *game.Player) {
	hasSpade := false
	for _, item := range p.Inventory().Items() {
		if item.ID() == 952 {
			hasSpade = true
		}
	}
	if !hasSpade {
		p.SendMessage("You need a spade to dig into the mole hill.")
		return
	}
	p.PerformAnimation(830, 0)
	game.SendSound(p, game.NewSound(1470, 1, 0, 1))
	if api := instance.api("GiantMole"); api != nil {
		api.SendMultiChatboxPrompt(p,
			"What kind of tunnels would you like to enter?",
			"Public.", func() {
				schedule193("GiantMole", 2, func() {
					p.SetLocation(game.Location{X: 1752, Y: 5237, Z: 0})
					p.SendMessage("You seem to have dropped down into a network of mole tunnels.")
				})
			},
			"Private.", func() {
				fee := 25000
				req := map[string]any{"player": p, "tier": "hard",
					"complete": false}
				instance.emit("GiantMole", "ca:tier-complete", req)
				if complete, _ := req["complete"].(bool); complete {
					fee = 12500
				}
				if p.Inventory().GetAmount(coinsID193) < fee {
					p.SendMessage(fmt.Sprintf(
						"You need %s coins for a private instance.", comma189(fee)))
					return
				}
				p.Inventory().DeleteNumber(coinsID193, fee)
				p.Inventory().RefreshItems()
				p.SetAttribute("giant-mole:in-instance", true)
				schedule193("GiantMole", 2, func() {
					p.SetLocation(game.Location{X: 1752, Y: 5237, Z: 0})
					p.SendMessage("You seem to have dropped down into a network of mole tunnels.")
				})
			})
	}
}

// --- Levers ---------------------------------------------------------------

type lever193 struct {
	down    string
	warn    bool
	options map[string]leverDest193
}

type leverDest193 struct {
	to     game.Location
	landed string
	tasks  []struct{ diary, task string }
}

var levers193 = map[string]lever193{
	"edgeville_wildy_lever": {
		down: "ikov_leverdown", warn: true,
		options: map[string]leverDest193{
			"Pull": {game.Location{X: 3154, Y: 3924},
				"... and teleport into the Wilderness.",
				[]struct{ diary, task string }{
					{"wilderness", "enter-the-wilderness-from-the-ardougne-or-edgevi"}}},
		},
	},
	"wildinlever": {
		down: "ikov_leverdown", warn: true,
		options: map[string]leverDest193{
			"Pull": {game.Location{X: 3154, Y: 3924},
				"... and teleport into the Wilderness.",
				[]struct{ diary, task string }{
					{"ardougne", "use-the-ardougne-lever-to-teleport-to-the-wilder"},
					{"wilderness", "enter-the-wilderness-from-the-ardougne-or-edgevi"}}},
		},
	},
	"wildoutlever": {
		down: "ikov_leverdown",
		options: map[string]leverDest193{
			"Pull":      {game.Location{X: 2562, Y: 3311}, "... and teleport out of the Wilderness.", nil},
			"Ardougne":  {game.Location{X: 2562, Y: 3311}, "... and teleport out of the Wilderness.", nil},
			"Edgeville": {game.Location{X: 3090, Y: 3475}, "... and teleport out of the Wilderness.", nil},
		},
	},
	"magearena_lever_to_cellar": {
		down: "magearena_lever_down",
		options: map[string]leverDest193{
			"Pull": {game.Location{X: 2539, Y: 4712}, "... and teleport into the mage's cave.", nil},
		},
	},
	"magearena_lever_from_cellar": {
		down: "magearena_lever_down",
		options: map[string]leverDest193{
			"Pull": {game.Location{X: 3090, Y: 3956}, "... and teleport out of the mage's cave.", nil},
		},
	},
}

func leverByObjectID193(objectID int) (lever193, bool) {
	if cacheDefs == nil {
		return lever193{}, false
	}
	for name, lever := range levers193 {
		if id, ok, err := cacheDefs.GetLocId(name); err == nil && ok && id == objectID {
			return lever, true
		}
	}
	return lever193{}, false
}

func leverPull193(p *game.Player, event *plugins.ObjectInteractionEvent,
	lever lever193, dest leverDest193) {
	p.SendMessage("You pull the lever...")
	game.SendSound(p, game.NewSound(2400, 1, 0, 1))
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetSeqId("macro_lever_switch_down"); err == nil && ok {
			p.PerformAnimation(id, 0)
		}
	}
	// Lever down for four ticks.
	if api := instance.api("Levers"); api != nil &&
		api.GetObjectManager() != nil && event.Object != nil &&
		cacheDefs != nil {
		if downID, ok, err := cacheDefs.GetLocId(lever.down); err == nil && ok {
			objects := api.GetObjectManager()
			original := event.Object
			down := game.NewGameObject(downID, original.Location(),
				original.Type(), original.Face(), privateAreaOf(original))
			objects.ReplaceInPlace(original, down)
			schedule193("Levers", 4, func() {
				objects.ReplaceInPlace(down, original)
			})
		}
	}
	schedule193("Levers", 2, func() {
		if cacheDefs != nil {
			if id, ok, err := cacheDefs.GetSeqId("human_castteleport"); err == nil && ok {
				p.PerformAnimation(id, 0)
			}
			if id, ok, err := cacheDefs.GetSpotanimId("teleport_casting"); err == nil && ok {
				p.PerformGraphic(id, 0, 0)
			}
		}
		game.SendSound(p, game.NewSound(200, 1, 0, 1))
	})
	schedule193("Levers", 5, func() {
		p.SetLocation(dest.to)
		if dest.landed != "" {
			p.SendMessage(dest.landed)
		}
		for _, task := range dest.tasks {
			instance.emit("Levers", "diary:task", map[string]any{
				"player": p, "diary": task.diary, "task": task.task})
		}
	})
}

var LeversPlugin = plugins.Plugin{
	Name:        "Levers",
	Description: "The Wilderness teleport levers (Edgeville, East Ardougne, the Deserted Keep and Mage Arena bank), with the Wilderness warning and a shared lever:teleport service.",
	Register: func(api *plugins.Api) {
		instance.remember("Levers", api)
		api.PersistAttribute("levers:skip-wilderness-warning", false)
		handler := func(option string) plugins.ObjectInteractionHandler {
			return func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				lever, known := leverByObjectID193(event.ObjectID)
				if !known {
					return false
				}
				dest, known := lever.options[option]
				if !known {
					return false
				}
				p := event.Player
				if lever.warn {
					if skip, _ := p.GetAttribute(
						"levers:skip-wilderness-warning").(bool); !skip {
						api.SendMultiChatboxPrompt(p,
							"Are you sure you wish to pull it?",
							"Yes, I'm brave.", func() {
								leverPull193(p, event, lever, dest)
							},
							"Eeep! The Wilderness... No thank you.", func() {},
							"Yes, and don't show this warning again.", func() {
								p.SetAttribute("levers:skip-wilderness-warning", true)
								leverPull193(p, event, lever, dest)
							})
						p.SendMessage("<col=7f0000>Warning!</col> The lever will teleport you deep into the <col=7f0000>Wilderness</col>.")
						return true
					}
				}
				leverPull193(p, event, lever, dest)
				return true
			}
		}
		api.OnObjectInteractionNamed("Lever",
			map[string]plugins.ObjectInteractionHandler{
				"Pull":      handler("Pull"),
				"Ardougne":  handler("Ardougne"),
				"Edgeville": handler("Edgeville"),
			})
		api.OnCustomEvent("lever:teleport", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			var destination game.Location
			switch value := req["destination"].(type) {
			case game.Location:
				destination = value
			case []int:
				if len(value) >= 2 {
					destination = game.Location{X: value[0], Y: value[1]}
				}
				if len(value) >= 3 {
					destination.Z = value[2]
				}
			default:
				return
			}
			if message, _ := req["message"].(string); message != "" {
				p.SendMessage(message)
			}
			schedule193("Levers", 5, func() {
				p.SetLocation(destination)
				if landed, _ := req["landed"].(string); landed != "" {
					p.SendMessage(landed)
				}
				if onArrival, ok := req["onArrival"].(func()); ok && onArrival != nil {
					onArrival()
				}
			})
			req["handled"] = true
		})
	},
}

// --- Music ----------------------------------------------------------------

const (
	musicUnlockedAttr193 = "music:unlocked-tracks"
	musicCapePrice193    = 99000
	airGuitarVarbit193   = 4673
)

func musicUnlocked193(p *game.Player) []int {
	return attrInts193(p, musicUnlockedAttr193)
}

func musicUnlock193(p *game.Player, trackID int, silent bool) bool {
	if p == nil || trackID <= 0 {
		return false
	}
	unlocked := musicUnlocked193(p)
	for _, id := range unlocked {
		if id == trackID {
			return false
		}
	}
	p.SetAttribute(musicUnlockedAttr193, append(unlocked, trackID))
	if !silent {
		name := fmt.Sprintf("track %d", trackID)
		if cacheDefs != nil {
			if names, err := cacheDefs.GetDbRowNames(); err == nil {
				if found := names[trackID]; found != "" {
					name = found
				}
			}
		}
		p.SendMessage("You have unlocked a new music track: <col=e00a19>" + name)
	}
	return true
}

func musicAllUnlocked193(p *game.Player) bool {
	if cacheDefs == nil {
		return false
	}
	rows, err := cacheDefs.GetDbTableRows(44)
	if err != nil || len(rows) == 0 {
		return false
	}
	return len(musicUnlocked193(p)) >= len(rows)
}

var MusicPlugin = plugins.Plugin{
	Name:        "Music",
	Description: "The music tab: track unlocking, jukebox selection, now-playing, the music cape from Olaf the Bard and air guitar unlock.",
	Register: func(api *plugins.Api) {
		instance.remember("Music", api)
		api.PersistAttribute(musicUnlockedAttr193, []any{})
		api.PersistAttribute("music:selected-track", 0)
		api.OnCustomEvent("music:unlock-track", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			silent, _ := req["silent"].(bool)
			if musicUnlock193(p, attrNumber(req["trackId"]), silent) {
				req["unlocked"] = true
			}
		})
		api.OnCustomEvent("quest:completed", func(payload any) {
			// Quest track unlocks are asked of the quest
			// system by name; without its table this only
			// records explicit track ids on the payload.
			if req, ok := payload.(map[string]any); ok {
				p, _ := req["player"].(*game.Player)
				if trackID := attrNumber(req["trackId"]); trackID > 0 {
					musicUnlock193(p, trackID, false)
				}
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if api.MembersWorld() && musicAllUnlocked193(p) {
				game.SendVarbit(p, airGuitarVarbit193, 1)
			} else {
				game.SendVarbit(p, airGuitarVarbit193, 0)
			}
		})
		api.OnNpcInteraction("Olaf the Bard",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p, npcID := event.Player, event.NpcID
					dialogueBox188(p, game.NewNpcDialogue(0, npcID,
						"Ah, a fellow musician! Have you unlocked every music track?").
						WithSpeakerName("Olaf the Bard"))
					api.SendMultiChatboxPrompt(p, "Select an Option",
						"Can I buy a music cape?", func() {
							musicBuyCape193(p, npcID)
						},
						"Never mind.", func() {})
					return true
				},
			})
		// Music cape teleport (Operate).
		for _, name := range []string{"Music cape", "Music cape(t)"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Operate": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					event.Player.SetLocation(game.Location{X: 2689, Y: 3550, Z: 0})
					return true
				},
				"Teleport": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					event.Player.SetLocation(game.Location{X: 2689, Y: 3550, Z: 0})
					return true
				},
			}, nil)
		}
		// Church organ tracks.
		api.OnObjectInteractionNamed("Organ",
			map[string]plugins.ObjectInteractionHandler{
				"Play": func(event *plugins.ObjectInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					for _, trackID := range []int{39, 40} {
						musicUnlock193(event.Player, trackID, false)
					}
					instance.emit("Music", "audio:play-song",
						map[string]any{"player": event.Player, "trackId": 39})
					return true
				},
			})
	},
}

func musicBuyCape193(p *game.Player, npcID int) {
	say := func(line string) {
		dialogueBox188(p, game.NewNpcDialogue(0, npcID, line).
			WithSpeakerName("Olaf the Bard"))
	}
	if api := instance.api("Music"); api != nil && !api.MembersWorld() {
		say("The music cape is only available on members worlds.")
		return
	}
	if !musicAllUnlocked193(p) {
		say("You need to unlock every non-holiday music track first.")
		return
	}
	if p.Inventory().GetAmount(coinsID193) < musicCapePrice193 {
		say("You need 99,000 coins to buy the music cape.")
		return
	}
	capeID := 13221
	req := map[string]any{"player": p, "canUse": false}
	instance.emit("Music", "quest-cape:can-use", req)
	if canUse, _ := req["canUse"].(bool); canUse {
		capeID = 13222
	}
	if p.Inventory().GetAddableAmount(game.NewItem(capeID, 1)) < 1 ||
		p.Inventory().GetAddableAmount(game.NewItem(13223, 1)) < 1 {
		say("You need two free inventory spaces for the music cape and hood.")
		return
	}
	p.Inventory().DeleteNumber(coinsID193, musicCapePrice193)
	p.Inventory().Adds(capeID, 1)
	p.Inventory().Adds(13223, 1)
	p.Inventory().RefreshItems()
	p.SendMessage("You buy a music cape and music hood.")
	game.SendVarbit(p, airGuitarVarbit193, 1)
	instance.emit("Music", "music:air-guitar-unlocked",
		map[string]any{"player": p})
}
