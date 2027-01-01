package smallbatch

import (
	"sync"
	"time"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Phase 186 world entries; see batch186.go header. Named
// gaps: AttackDummies' defend animation reaches the hitter
// only (no world-players broadcast seam in plugins;
// upstream sends to viewers within 15 tiles); SandPits'
// Chart exclusion reads the base cache definition, not the
// forPlayer transform, and is skipped with no cache.

// --- LeafyPalmTree ------------------------------------------------

const (
	palmLeafID       = 2339 // PALM_LEAF
	palmCooldown     = 35 * time.Second
	palmShakeMessage = "You give the bamboo tree a good shake."
	palmFallMessage  = "A palm leaf appears on the ground near the tree."
)

// palmUsed is each tree's next-shake time, by tile key.
var palmUsed = struct {
	sync.Mutex
	byTile map[string]time.Time
}{byTile: map[string]time.Time{}}

var LeafyPalmTreePlugin = plugins.Plugin{
	Name:        "LeafyPalmTree",
	Description: "Lets players shake Kharazi Jungle's Leafy Palm Trees for a palm leaf on the ground, with a 35-second cooldown per tree.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LeafyPalmTree", api)
		api.OnObjectInteractionNamed("Leafy Palm Tree", map[string]plugins.ObjectInteractionHandler{
			"Shake": shakePalmTree,
		})
	},
}

// shakePalmTree is upstream shake: one palm leaf on the
// ground by the tree, 35-second cooldown per tree (a shake
// inside the cooldown is claimed silently).
func shakePalmTree(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	key := treeKey(event.Object.Location())
	now := time.Now()
	palmUsed.Lock()
	if palmUsed.byTile[key].After(now) {
		palmUsed.Unlock()
		return true
	}
	palmUsed.byTile[key] = now.Add(palmCooldown)
	palmUsed.Unlock()
	p := event.Player
	p.SendMessage(palmShakeMessage)
	if api := instance.apis["LeafyPalmTree"]; api != nil {
		if manager := api.GetItemOnGroundManager(); manager != nil {
			manager.Register(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, p.Username, event.Object.Location(),
				palmLeafID, 1, nil, true, -1, false, nil))
		}
	}
	p.SendMessage(palmFallMessage)
	return true
}

// --- SandPits -----------------------------------------------------

const (
	bucketID       = 1925 // BUCKET
	bucketOfSandID = 1783 // BUCKET_OF_SAND
	sandFillAnim   = 895  // human_fillbucket_sandpit
	sandFillSound  = 2584
	sandFillTicks  = 2
)

var SandPitsPlugin = plugins.Plugin{
	Name:        "SandPits",
	Description: "Using an empty bucket on a sandpit fills all empty buckets, one every two ticks.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SandPits", api)
		noted := false
		filter := &plugins.ItemUseFilter{Noted: &noted}
		api.OnItemOnObjectNamed("Bucket", "Sand pit", fillFromSandPit, filter)
		api.OnItemOnObjectNamed("Bucket", "Sandpit", fillFromSandPit, filter)
	},
}

// sandPitIsChartLandmark reports the Sailing charting
// landmark that shares the sandpit name (its definition
// carries a Chart interaction). Base cache definition only;
// no cache means no exclusion.
func sandPitIsChartLandmark(objectID int) bool {
	if cacheDefs == nil {
		return false
	}
	def := cacheDefs.GetObject(objectID)
	if def == nil {
		return false
	}
	for _, action := range def.Actions {
		if action == "Chart" {
			return true
		}
	}
	return false
}

// fillSandBucket is upstream fillBucket: one bucket becomes
// a bucket of sand in place (meta kept), with the fill
// animation, sound, message and sand-pit:filled event.
func fillSandBucket(p *game.Player, slot, objectID int, loc game.Location) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	bucket := p.Inventory().ItemAt(slot)
	if bucket.ID() != bucketID {
		return false
	}
	p.Inventory().SetItem(slot, game.NewItemWithMeta(bucketOfSandID, 1, bucket.Meta()))
	p.Inventory().RefreshItems()
	p.PerformAnimation(sandFillAnim, 0)
	game.SendSound(p, game.NewSound(sandFillSound, 1, 0, 0))
	p.SendMessage("You fill the bucket with sand.")
	instance.emit("SandPits", "sand-pit:filled", map[string]any{
		"player": p, "objectId": objectID, "location": loc,
	})
	return true
}

// fillFromSandPit is upstream fillFromSandPit: an
// index-keyed task (cancelled by walking, new interactions
// and logout) fills one bucket a tick, then one every two
// ticks, while the player stands still.
func fillFromSandPit(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if sandPitIsChartLandmark(event.ObjectID) {
		return false
	}
	p := event.Player
	if p.Inventory() == nil || p.Inventory().ItemAt(event.ItemSlot).ID() != bucketID {
		return false
	}
	api := instance.apis["SandPits"]
	if api == nil {
		return false
	}
	tm := api.GetTaskManager()
	if tm == nil {
		return false
	}
	at := p.Location()
	slot := event.ItemSlot
	objectID, loc := event.ObjectID, event.Location
	task := game.NewTask(1, func(int64) bool {
		if !p.IsRegistered() || p.Location() != at ||
			!fillSandBucket(p, slot, objectID, loc) {
			return true
		}
		slot = p.Inventory().GetSlotForItemID(bucketID)
		return slot < 0
	})
	task.Key = p.Index
	task.SetDelay(sandFillTicks)
	// NewTask seeded the countdown from delay 1 (first fill
	// next tick); SetDelay only changes the repeat interval.
	tm.Schedule(task)
	return true
}

// --- Spade --------------------------------------------------------

const (
	digSound          = 1470
	humanDigAnim      = 830
	spadeNothingFound = "Nothing interesting happens."
	largeSpadeRefusal = "Due to its sheer size, you just cannot angle it right to dig with it."
)

var SpadePlugin = plugins.Plugin{
	Name:        "Spade",
	Description: "Plays the digging animation and sound for the Dig option on spades (the Large spade only says it cannot dig), lets content refuse a dig before it starts, leaves the click open for treasure trails and quest digs, and says nothing was found when none of them claims it.",
	Register: func(api *plugins.Api) {
		instance.remember("Spade", api)
		for _, name := range []string{"Spade", "Eastfloor spade"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Dig": spadeDig,
			}, nil)
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Dig": spadeDigFoundNothing,
			}, &plugins.ItemActionOptions{Fallback: true})
		}
		api.OnItemActionNamed("Large spade", map[string]plugins.ItemActionHandler{
			"Dig": largeSpadeDig,
		}, &plugins.ItemActionOptions{Fallback: true})
	},
}

// spadeDig is upstream dig: content may refuse through
// spade:before-dig (its own reply, no sequence or sound);
// otherwise the dig sequence and sound play and the click
// stays open (false) for content digs on the same click.
func spadeDig(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	request := map[string]any{
		"player": p, "itemId": event.ItemID,
		"location": p.Location(), "refused": false,
	}
	instance.emit("Spade", "spade:before-dig", request)
	if refused, _ := request["refused"].(bool); refused {
		return true
	}
	anim := humanDigAnim
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetSeqId("human_dig"); err == nil && ok {
			anim = id
		}
	}
	p.PerformAnimation(anim, 0)
	game.SendSound(p, game.NewSound(digSound, 1, 0, 0))
	return false
}

func spadeDigFoundNothing(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Player.SendMessage(spadeNothingFound)
	return true
}

func largeSpadeDig(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Player.SendMessage(largeSpadeRefusal)
	return true
}

// --- AttackDummies ------------------------------------------------

// dummyExperience is attack-dummies.json transcribed: dummy
// object id -> Attack XP per hit (0 = none at all).
var dummyExperience = map[int]int{
	1764:  5, // Varrock
	823:   5, // Burthorpe
	52645: 5, // Kualti Headquarters, Civitas illa Fortis
	36566: 0, // Prifddinas
	41652: 0, // Clan Hall
}

const (
	dummyMaxLevel  = 7
	dummyHitTicks  = 2
	dummySound     = 2500
	dummyHitMsg    = "You hit the dummy."
	dummyLearned   = "There is nothing more you can learn from hitting a dummy."
	dummyRangedMsg = "You can't use ranged attacks on the dummy."
)

// dummyLastHit is the tick each player last hit a dummy.
var dummyLastHit = struct {
	sync.Mutex
	byPlayer map[*game.Player]int64
}{byPlayer: map[*game.Player]int64{}}

var AttackDummiesPlugin = plugins.Plugin{
	Name:        "AttackDummies",
	Description: "Lets players Attack training dummies: plays the hit and defend animations and gives Attack XP up to level 7, with a message on ranged attacks.",
	Register: func(api *plugins.Api) {
		instance.remember("AttackDummies", api)
		api.OnObjectInteractionNamed("Dummy", map[string]plugins.ObjectInteractionHandler{
			"Attack": hitDummy,
		})
	},
}

// hitDummy is upstream hit: ranged is refused; one hit per
// two ticks however fast the clicks; weapon animation,
// sound, message, dummies:hit, the dummy's defend
// animation, then Attack XP up to level 7.
func hitDummy(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	xp, known := dummyExperience[event.ObjectID]
	if !known {
		return false
	}
	p := event.Player
	if method := game.GetMethod(&p.Mobile); method != nil &&
		method.Type() == game.CombatTypeRanged {
		p.SendMessage(dummyRangedMsg)
		return true
	}
	var tick int64
	if api := instance.apis["AttackDummies"]; api != nil && api.Core() != nil {
		tick = api.Core().Cycle()
	}
	dummyLastHit.Lock()
	last, seen := dummyLastHit.byPlayer[p]
	if seen && tick-last < dummyHitTicks {
		dummyLastHit.Unlock()
		return true
	}
	dummyLastHit.byPlayer[p] = tick
	dummyLastHit.Unlock()
	if anim := p.Mobile.GetAttackAnim(nil); anim != -1 {
		p.PerformAnimation(anim, 0)
	}
	game.SendSound(p, game.NewSound(dummySound, 1, 0, 0))
	p.SendMessage(dummyHitMsg)
	instance.emit("AttackDummies", "dummies:hit", map[string]any{
		"player": p, "objectId": event.ObjectID,
	})
	if cacheDefs != nil {
		if seq, ok, err := cacheDefs.GetSeqId("varrock_heavybag_defend"); err == nil && ok {
			loc := event.Object.Location()
			packet := protocol.EncodeLocAnim(
				event.Object.ID(), loc.X, loc.Y, loc.Z,
				event.Object.Type(), event.Object.Face(), seq)
			// Phase 188 gap fix: upstream sends the defend
			// animation to viewers within 15 tiles, not
			// only the hitter (Api.WorldPlayers seam).
			viewers := []*game.Player{p}
			if api := instance.apis["AttackDummies"]; api != nil {
				if players := api.WorldPlayers(); players != nil {
					viewers = players
				}
			}
			for _, viewer := range viewers {
				if viewer == nil || viewer.Session == nil {
					continue
				}
				at := viewer.Location()
				if at.Z != loc.Z || abs188(at.X-loc.X) > 15 || abs188(at.Y-loc.Y) > 15 {
					continue
				}
				if sender, ok := viewer.Session.(packetSender); ok {
					sender.SendPacket(packet)
				}
			}
		}
	}
	if xp <= 0 {
		return true
	}
	if p.Skills().MaxLevel(game.SkillAttack) > dummyMaxLevel {
		p.SendMessage(dummyLearned)
		return true
	}
	p.Skills().AddExperiences(game.SkillAttack, xp)
	return true
}

type packetSender interface{ SendPacket([]byte) }

// --- ZombiePirates ------------------------------------------------

// Chaos Temple zombie pirate ids (upstream set, transcribed).
var zombiePirateIDs = map[int]bool{
	13489: true, 13490: true, 13491: true, 13492: true, 13493: true,
}

var ZombiePiratesPlugin = plugins.Plugin{
	Name:        "ZombiePirates",
	Description: "Picks the Medium Wilderness Diary drop table for Chaos Temple zombie pirates once the player has completed that diary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ZombiePirates", api)
		api.OnCustomEvent("npc-drops:table", chooseZombiePirateTable)
	},
}

// chooseZombiePirateTable is upstream chooseTable: with the
// Medium Wilderness Diary complete, the diary table
// (zombie_pirate, 50% loot) replaces the regular one
// (zombie_pirate_2, 15%) for the five Chaos Temple ids.
func chooseZombiePirateTable(payload any) {
	event, ok := payload.(*npcdrops.TableEvent)
	if !ok || event == nil || !zombiePirateIDs[event.NpcID] || event.Killer == nil {
		return
	}
	query := map[string]any{
		"player": event.Killer, "diary": "wilderness",
		"tier": "medium", "complete": false,
	}
	instance.emit("ZombiePirates", "diary:is-complete", query)
	if complete, _ := query["complete"].(bool); !complete {
		return
	}
	for _, table := range event.Tables {
		if table != nil && table.ID == "zombie_pirate" {
			event.Table = table
			return
		}
	}
}
