package session

import (
	"encoding/binary"

	"osrs-go-server/internal/gateway/bridge"
	"osrs-go-server/internal/protocol"
)

// nameSetVarbit is the display-name-set varbit the Kotlin gateway
// sets at login (NAME_SET_VARBIT).
const nameSetVarbit = 8119

// encodeSetPlayerOp frames SET_PLAYER_OP as rsprot's
// SetPlayerOpEncoder does: p1Alt3(priority), p1Alt2(id), pjstr(op).
func encodeSetPlayerOp(id int, priority bool, op string) Message {
	pri := 0
	if priority {
		pri = 1
	}
	payload := []byte{byte(128 - pri), byte(-id)}
	payload = append(payload, op...)
	payload = append(payload, 0)
	return Message{Name: "SET_PLAYER_OP", Payload: payload}
}

// SelfSession glues EntityMirror + SelfSync into Session's
// PacketHandler/SyncEncoder seams: first PLAYER_SYNC enters the game
// (REBUILD_LOGIN + region rebuild if login scene was a region),
// later scene changes send rebuilds, each tick sends self
// PLAYER_INFO. G4 part 1 translators (vars/interfaces, items/bank,
// ground items, full player/NPC sync) route every other packet;
// G4 part 2 adds chat/social/clans, world, trade.
type SelfSession struct {
	Mirror     *EntityMirror
	appearance *bridge.Appearance
	sync       *SelfSync
	entered    bool

	interfaces *DownInterfaces
	items      *DownItems
	ground     *DownGroundItems
	downSync   *DownSync
	chat       *DownChat
	social     *DownSocial
	clans      *DownClans
	world      *DownWorld
	trade      *DownTrade
	up         *UpDispatcher
	upSend     func(packet []byte)
	upHuffman  func(data []byte) (string, int, error)

	// Player-option attack slot (Kotlin GatewaySession): the
	// server's own attack-slot text, wilderness state, and what
	// the client was last told.
	inWilderness       bool
	serverAttackOp     string
	serverAttackSet    bool
	serverAttackPrio   bool
	sentAttackOp       string
	sentAttackSet      bool
	sentAttackPriority bool
	attackOpSent       bool
}

// NewSelfSession seeds identity/appearance from the bridge handshake.
func NewSelfSession(hs bridge.Handshake) *SelfSession {
	return NewSelfSessionWithHuffman(hs, nil)
}

// NewSelfSessionWithHuffman is NewSelfSession with the cache Huffman
// encoder wired into public/private/clan chat (nil = chat bodies
// dropped fail-closed).
func NewSelfSessionWithHuffman(hs bridge.Handshake, huffman func(string) ([]byte, error)) *SelfSession {
	return NewSelfSessionWithVars(hs, huffman, nil)
}

// NewSelfSessionWithVars is NewSelfSessionWithHuffman with the cache
// var configuration wired into the varp mirror (see LoadVarTypes).
// Nil vars degrade as down_vars.go describes: varbit updates are
// dropped and TSPS-internal varp ids past the client's varp array
// leak to the client, which drops the connection on them — the
// live login disconnect, since the login burst carries varps
// 7990-7999 against a 6246-varp cache. Production wiring must
// supply real var types.
func NewSelfSessionWithVars(hs bridge.Handshake, huffman func(string) ([]byte, error), vars VarTypes) *SelfSession {
	return NewSelfSessionWithCache(hs, huffman, vars, nil, nil)
}

// NewSelfSessionWithCache is NewSelfSessionWithVars with the cache
// interface-component list and enum definitions wired in (see
// LoadInterfaceComponents / LoadEnumTypes). Nil exists lets
// component updates aimed at components the client does not have
// through unchecked — TSPS's flat widget ids (5857 at login) make
// the real client throw and drop the connection once the scene
// loads. Nil enums leave gameframe mounts addressed on root 161
// unredirected on other roots. Production wiring must supply both.
func NewSelfSessionWithCache(hs bridge.Handshake, huffman func(string) ([]byte, error), vars VarTypes, exists func(uid int) bool, enums func(enumID, key int) (int, bool)) *SelfSession {
	m := NewEntityMirror(int(hs.Index), hs.Name, nil)
	_ = m.SeedIdentity(int(hs.Index), hs.Name, hs.Admin, hs.Members, hs.ChatIcons)
	if hs.Appearance != nil {
		m.SeedHandshakeAppearance(hs.Appearance.Gender, hs.Appearance.Colors, hs.Appearance.Kits, hs.Appearance.Equipment)
	}
	items := NewDownItems(nil)
	stock := NewDownStockMarket()
	g := &SelfSession{
		Mirror:     m,
		appearance: hs.Appearance,
		items:      items,
		ground:     NewDownGroundItems(),
		downSync:   NewDownSync(DownSyncOptions{Huffman: huffman}),
		interfaces: NewDownInterfaces(DownHooks{
			Vars:        vars,
			Enums:       enums,
			Exists:      exists,
			Inventories: items.ScriptInventories,
			StockMarket: func(varp int, value int32) ([]Message, bool) {
				msg, ok := stock.SetVarp(varp, int(value))
				if !ok {
					return nil, false
				}
				return []Message{msg}, true
			},
		}),
	}
	g.social = NewDownSocial(DownSocialOptions{Huffman: huffman})
	g.chat = NewDownChat(DownChatOptions{QueueChat: g.downSync.QueueChat, Social: g.social})
	g.clans = NewDownClans()
	g.world = NewDownWorld(DownWorldOptions{})
	g.trade = NewDownTrade(DownTradeOptions{})
	if hs.Appearance != nil {
		g.downSync.SeedHandshake(int(hs.Index), hs.Name, hs.Appearance.Gender,
			hs.Appearance.Colors, hs.Appearance.Kits, hs.Appearance.Equipment)
	}
	return g
}

// SetUpSender wires the G5 up translators: sendTsps queues framed
// TSPS client packets to the bridge, huffmanDecode decodes chat
// (nil drops chat fail-closed).
func (g *SelfSession) SetUpSender(sendTsps func(packet []byte), huffmanDecode func(data []byte) (string, int, error)) {
	g.upSend = sendTsps
	g.upHuffman = huffmanDecode
	g.up = NewUpDispatcher(UpOptions{
		SendTsps: sendTsps, HuffmanDecode: huffmanDecode,
		Trade: g.trade, WelcomeShown: g.interfaces.WelcomeShown,
		Varp:  func(id int) int32 { return g.interfaces.Varps().Get(id) },
		Clans: g.clans,
	})
	// Trade actions also flow up through DownTrade's own seam.
	g.trade.opts.SendTsps = sendTsps
}

// HandleUp translates one OSRS client packet (G5). Returned
// messages go to the client.
func (g *SelfSession) HandleUp(name string, payload []byte) ([]Message, error) {
	if g.up == nil {
		return nil, nil
	}
	return g.up.Handle(name, payload)
}

// sendAll queues translator output; pre-login packets buffer in the
// session exactly as Kotlin buffers them.
func (g *SelfSession) sendAll(s *Session, msgs []Message) error {
	for _, msg := range msgs {
		if err := s.Send(msg); err != nil {
			return err
		}
	}
	return nil
}

func (g *SelfSession) avatar() (SelfAvatar, bool) {
	snap := g.Mirror.Snapshot()
	if !snap.HasTile {
		return SelfAvatar{}, false
	}
	tile := snap.Tile
	tile.Level = snap.Level
	return SelfAvatar{Index: snap.Index, Tile: tile, Name: snap.Name, Appearance: g.appearance}, true
}

// HandlePacket implements PacketHandler.
func (g *SelfSession) HandlePacket(s *Session, packet protocol.Packet) error {
	ev, err := g.Mirror.Apply(packet)
	if err != nil {
		return nil // malformed self packet: drop, mirror unchanged
	}
	if packet.Opcode == protocol.ServerTick && len(packet.Payload) >= 4 {
		g.ground.Tick(int(int32(binary.BigEndian.Uint32(packet.Payload))))
	}
	if _, err := g.downSync.ApplyPacket(packet); err != nil {
		return err
	}
	// Kotlin GatewaySession's own packets, which no translator
	// owns: PLAYER_OPTION, RUN_ENERGY and DESTINATION were
	// dropped here, so the client never got the null/Report
	// player ops or the run-energy orb update at login.
	if handled, err := g.handleSessionPacket(s, packet); err != nil {
		return err
	} else if handled {
		return nil
	}
	for _, handle := range []func(protocol.Packet) ([]Message, bool, error){
		g.interfaces.Handle, g.items.Handle, g.ground.Handle,
		g.chat.Handle, g.social.Handle, g.clans.Handle, g.world.Handle, g.trade.Handle,
	} {
		msgs, handled, err := handle(packet)
		if err != nil {
			return err
		}
		if handled {
			if err := g.sendAll(s, msgs); err != nil {
				return err
			}
			break
		}
	}
	if err := g.attackOption(s); err != nil {
		return err
	}
	if ev.FirstFrame && !g.entered {
		avatar, ok := g.avatar()
		if !ok {
			return nil
		}
		snap := g.Mirror.Snapshot()
		scene := snap.LoginScene
		if scene == nil {
			scene = snap.Scene
		}
		var initial []Message
		if scene != nil {
			login, err := EncodeRebuildLogin(scene.ZoneX, scene.ZoneZ, MainWorldArea, avatar)
			if err != nil {
				return err
			}
			initial = append(initial, login)
			if scene.Kind == SceneRegion {
				region, err := EncodeRebuildRegionV2(*scene)
				if err != nil {
					return err
				}
				initial = append(initial, region)
			}
			// Kotlin enterGame order: ground items and world
			// (loc) rebuilds for the login scene, then the
			// player ops and name-set varbit, then the buffered
			// pre-login traffic (appended by EnterGame).
			initial = append(initial, g.ground.Rebuild(scene.ZoneX, scene.ZoneZ)...)
			initial = append(initial, g.world.Rebuild(scene.ZoneX, scene.ZoneZ, scene.Kind == SceneRegion)...)
		}
		// The browser client adds these itself; TSPS handles op 2
		// as trade and 3 as follow. Client trade slot is 4
		// (PlayerOps.toClient swaps TSPS 2 <-> client 4).
		initial = append(initial,
			encodeSetPlayerOp(4, false, "Trade with"),
			encodeSetPlayerOp(3, false, "Follow"),
		)
		// Every TSPS player has their name from login, but the
		// chatbox shows it only once this varbit says a display
		// name is set.
		initial = append(initial, g.interfaces.SetVarbit(nameSetVarbit, 1)...)
		g.sync, err = NewSelfSync(avatar)
		if err != nil {
			return err
		}
		if err := s.EnterGame(initial...); err != nil {
			return err
		}
		g.entered = true
		g.Mirror.AckFirstFrame()
		return nil
	}
	if g.entered && ev.SceneChanged {
		snap := g.Mirror.Snapshot()
		if snap.Scene != nil {
			var msg Message
			var err error
			if snap.Scene.Kind == SceneRegion {
				msg, err = EncodeRebuildRegionV2(*snap.Scene)
			} else {
				msg, err = EncodeRebuildNormalV2(snap.Scene.ZoneX, snap.Scene.ZoneZ, MainWorldArea)
			}
			if err != nil {
				return err
			}
			if err := s.Send(msg); err != nil {
				return err
			}
			if err := g.sendAll(s, g.world.Rebuild(snap.Scene.ZoneX, snap.Scene.ZoneZ, snap.Scene.Kind == SceneRegion)); err != nil {
				return err
			}
			return g.sendAll(s, g.ground.Rebuild(snap.Scene.ZoneX, snap.Scene.ZoneZ))
		}
	}
	return nil
}

// EncodeTick implements SyncEncoder: full PLAYER_INFO + NPC_INFO
// per tick once entered, falling back to self-only sync if the
// full encoder has no frame yet. Wire order is the Kotlin
// endTick's: active-world/worldentity trio (from DownSync), zone
// updates, then PLAYER_INFO / NPC origin / NPC_INFO.
func (g *SelfSession) EncodeTick(s *Session) ([]Message, error) {
	if !g.entered || g.sync == nil {
		return nil, nil
	}
	if msgs, err := g.downSync.EncodeTick(); err == nil && len(msgs) > 0 {
		zones := g.world.FlushZones()
		if len(zones) == 0 {
			return msgs, nil
		}
		out := make([]Message, 0, len(msgs)+len(zones))
		out = append(out, msgs[:3]...)
		out = append(out, zones...)
		out = append(out, msgs[3:]...)
		return out, nil
	}
	avatar, ok := g.avatar()
	if !ok {
		return nil, nil
	}
	msg, err := g.sync.EncodePlayerInfo(avatar)
	if err != nil {
		return nil, err
	}
	activeWorld := Message{
		Name:    "SET_ACTIVE_WORLD_V2",
		Payload: []byte{0, 0, byte(avatar.Tile.Level)},
	}
	return []Message{
		activeWorld,
		{Name: "WORLDENTITY_INFO_V7", Payload: []byte{0}},
		activeWorld,
		msg,
	}, nil
}

// handleSessionPacket translates the TSPS packets Kotlin's
// GatewaySession handles itself rather than in a translator:
// PLAYER_OPTION (88), RUN_ENERGY (81) and DESTINATION (87).
func (g *SelfSession) handleSessionPacket(s *Session, packet protocol.Packet) (bool, error) {
	switch packet.Opcode {
	case protocol.ServerPlayerOption:
		if len(packet.Payload) < 3 {
			return true, nil
		}
		op := int(packet.Payload[0])
		// PlayerOps.toClient swaps TSPS trade slot 2 with client 4.
		switch op {
		case 2:
			op = 4
		case 4:
			op = 2
		}
		priority := packet.Payload[1] != 0
		text := packet.Payload[2:]
		if i := indexByte(text, 0); i >= 0 {
			text = text[:i]
		}
		if op == 1 { // attack slot: minigames own it, wilderness fills it
			g.serverAttackOp, g.serverAttackSet, g.serverAttackPrio = string(text), len(text) > 0, priority
			return true, g.sendAttackOp(s)
		}
		opText := string(text)
		if opText == "" {
			opText = "null" // rsprot encodes a null op text literally
		}
		return true, s.Send(encodeSetPlayerOp(op, priority, opText))
	case protocol.ServerRunEnergy:
		if len(packet.Payload) < 4 {
			return true, nil
		}
		running := packet.Payload[1]
		units := binary.BigEndian.Uint16(packet.Payload[2:4])
		if err := s.Send(Message{Name: "UPDATE_RUNENERGY", Payload: []byte{byte(units >> 8), byte(units)}}); err != nil {
			return true, err
		}
		// The run orb reads varp 173; the browser sets it itself.
		if msg, ok := g.interfaces.Varps().SetVarp(173, int32(running)); ok {
			return true, s.Send(msg)
		}
		return true, nil
	case protocol.ServerDestination:
		if len(packet.Payload) < 4 {
			return true, nil
		}
		x := int(binary.BigEndian.Uint16(packet.Payload[0:2]))
		z := int(binary.BigEndian.Uint16(packet.Payload[2:4]))
		coord := -1
		if x != 0 || z != 0 {
			coord = x<<14 | z
		}
		payload := make([]byte, 4)
		binary.BigEndian.PutUint32(payload, uint32(coord))
		return true, s.Send(Message{Name: "SET_MAP_FLAG_V2", Payload: payload})
	}
	return false, nil
}

func indexByte(b []byte, c byte) int {
	for i, v := range b {
		if v == c {
			return i
		}
	}
	return -1
}

// attackOption follows the wilderness varbit (5963), as Kotlin
// does after translator packets.
func (g *SelfSession) attackOption(s *Session) error {
	now := g.interfaces.Varps().GetVarbit(5963) == 1
	if now == g.inWilderness {
		return nil
	}
	g.inWilderness = now
	return g.sendAttackOp(s)
}

func (g *SelfSession) sendAttackOp(s *Session) error {
	text, set, priority := g.serverAttackOp, g.serverAttackSet, g.serverAttackPrio
	if !set && g.inWilderness {
		text, set, priority = "Attack", true, true
	}
	if g.attackOpSent && text == g.sentAttackOp && set == g.sentAttackSet && priority == g.sentAttackPriority {
		return nil
	}
	g.sentAttackOp, g.sentAttackSet, g.sentAttackPriority, g.attackOpSent = text, set, priority, true
	if !set {
		text = "null"
	}
	return s.Send(encodeSetPlayerOp(1, priority, text))
}
