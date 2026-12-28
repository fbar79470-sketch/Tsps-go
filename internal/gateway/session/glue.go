package session

import (
	"tsps-go/internal/gateway/bridge"
	"tsps-go/internal/protocol"
)

// SelfSession glues EntityMirror + SelfSync into Session's
// PacketHandler/SyncEncoder seams: first PLAYER_SYNC enters the game
// (REBUILD_LOGIN + region rebuild if login scene was a region),
// later scene changes send rebuilds, each tick sends self
// PLAYER_INFO. Other packets are mirror-only until G4 translators.
type SelfSession struct {
	Mirror     *EntityMirror
	appearance *bridge.Appearance
	sync       *SelfSync
	entered    bool
}

// NewSelfSession seeds identity/appearance from the bridge handshake.
func NewSelfSession(hs bridge.Handshake) *SelfSession {
	m := NewEntityMirror(int(hs.Index), hs.Name, nil)
	_ = m.SeedIdentity(int(hs.Index), hs.Name, hs.Admin, hs.Members, hs.ChatIcons)
	if hs.Appearance != nil {
		m.SeedHandshakeAppearance(hs.Appearance.Gender, hs.Appearance.Colors, hs.Appearance.Kits, hs.Appearance.Equipment)
	}
	return &SelfSession{Mirror: m, appearance: hs.Appearance}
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
		}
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
			return s.Send(msg)
		}
	}
	return nil
}

// EncodeTick implements SyncEncoder: self PLAYER_INFO per tick.
func (g *SelfSession) EncodeTick(s *Session) ([]Message, error) {
	if !g.entered || g.sync == nil {
		return nil, nil
	}
	avatar, ok := g.avatar()
	if !ok {
		return nil, nil
	}
	msg, err := g.sync.EncodePlayerInfo(avatar)
	if err != nil {
		return nil, err
	}
	return []Message{msg}, nil
}
