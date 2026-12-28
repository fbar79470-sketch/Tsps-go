package session

import (
	"testing"

	"osrs-go-server/internal/protocol"
)

// payloadOf strips the framing an internal/protocol encoder added, so
// tests feed the mirror exactly the payloads the bridge delivers.
func payloadOf(t *testing.T, framed []byte) protocol.Packet {
	t.Helper()
	if len(framed) == 0 {
		t.Fatal("empty framed packet")
	}
	declared, ok := protocol.ServerPacketLength(framed[0])
	if !ok {
		t.Fatalf("unknown server opcode %d", framed[0])
	}
	header := 1
	switch declared {
	case -1:
		header = 2
	case -2:
		header = 3
	}
	if len(framed) < header {
		t.Fatalf("framed packet %x shorter than its header", framed)
	}
	return protocol.Packet{Opcode: framed[0], Payload: framed[header:]}
}

func apply(t *testing.T, m *EntityMirror, framed []byte) Event {
	t.Helper()
	ev, err := m.Apply(payloadOf(t, framed))
	if err != nil {
		t.Fatalf("Apply(opcode %d): %v", framed[0], err)
	}
	if !ev.Handled {
		t.Fatalf("Apply(opcode %d): not handled", framed[0])
	}
	return ev
}

func TestHandshakeAndFirstFrameWithLoginScene(t *testing.T) {
	m := NewEntityMirror(0, "", nil)
	appearance := &protocol.PlayerAppearance{
		Gender: 1, Colors: []int{1, 2, 3, 4, 5},
		Kits: []int{10, 11, 12, 13, 14, 15, 16}, Equip: []int{100, -1, 200},
	}
	ev := apply(t, m, protocol.EncodeHandshake(7, "Tyler", true, appearance, []int{3, 4}, true))
	if !ev.AppearanceChanged {
		t.Fatal("handshake appearance not reported")
	}
	snap := m.Snapshot()
	if snap.Index != 7 || snap.Name != "Tyler" || !snap.Admin || !snap.Members {
		t.Fatalf("identity = %+v", snap)
	}
	if len(snap.ChatIcons) != 2 || snap.ChatIcons[0] != 3 {
		t.Fatalf("chat icons = %v", snap.ChatIcons)
	}
	if snap.Appearance == nil || snap.Appearance.Source != AppearanceHandshake ||
		snap.Appearance.IdentKits != [7]int{10, 11, 12, 13, 14, 15, 16} ||
		snap.Appearance.Equipment[2] != 200 || !snap.AppearanceDirty {
		t.Fatalf("handshake appearance = %+v dirty=%v", snap.Appearance, snap.AppearanceDirty)
	}
	if snap.Entered || snap.HasTile || snap.Scene != nil {
		t.Fatalf("entered before first sync: %+v", snap)
	}

	// A rebuild before the first frame is the login scene.
	rebuild, err := protocol.EncodeRebuildNormal(402, 398, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	ev = apply(t, m, rebuild)
	if !ev.LoginSceneSet || ev.SceneChanged {
		t.Fatalf("login rebuild event = %+v", ev)
	}
	if snap = m.Snapshot(); snap.Scene != nil || snap.LoginScene == nil ||
		snap.LoginScene.ZoneX != 402 || snap.LoginScene.ZoneZ != 398 || snap.LoginScene.Reload {
		t.Fatalf("login scene = %+v / %+v", snap.Scene, snap.LoginScene)
	}

	ev = apply(t, m, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 1, 100))
	if !ev.FirstFrame || !ev.Moved || !ev.Teleported {
		t.Fatalf("first frame event = %+v", ev)
	}
	snap = m.Snapshot()
	if !snap.Entered || !snap.PendingFirstFrame || snap.Frames != 1 || snap.LoopCycle != 100 {
		t.Fatalf("first frame snapshot = %+v", snap)
	}
	if snap.Tile != (Tile{X: 3200, Z: 3200, Level: 1}) || snap.Level != 1 || snap.MainLevel != 1 {
		t.Fatalf("tile = %+v level %d main %d", snap.Tile, snap.Level, snap.MainLevel)
	}
	if snap.Scene == nil || snap.Scene.ZoneX != 402 || snap.Scene.ZoneZ != 398 {
		t.Fatalf("scene = %+v, want login scene", snap.Scene)
	}
	if snap.SceneBaseX != 3152 || snap.SceneBaseZ != 3152 {
		t.Fatalf("scene base = %d,%d", snap.SceneBaseX, snap.SceneBaseZ)
	}
	m.AckFirstFrame()
	if m.Snapshot().PendingFirstFrame {
		t.Fatal("PendingFirstFrame still set after AckFirstFrame")
	}
	m.AckAppearance(snap.AppearanceGeneration)
	if m.Snapshot().AppearanceDirty {
		t.Fatal("AppearanceDirty still set after AckAppearance")
	}
}

func TestFirstFrameDefaultSceneAndDeckLevel(t *testing.T) {
	m := NewEntityMirror(3, "Deck", &Options{OnDeck: func(x, z int) bool { return x == 3200 && z == 3200 }})
	apply(t, m, protocol.EncodeInitialPlayerSync(3, 3200, 3200, 0, 1))
	snap := m.Snapshot()
	if snap.Scene == nil || snap.Scene.Kind != SceneNormal || snap.Scene.ZoneX != 400 || snap.Scene.ZoneZ != 400 {
		t.Fatalf("default scene = %+v", snap.Scene)
	}
	if !snap.OnDeck || snap.Level != DeckLevel || snap.MainLevel != 0 || snap.Tile.Level != 0 {
		t.Fatalf("deck levels: onDeck=%v level=%d main=%d tile=%+v", snap.OnDeck, snap.Level, snap.MainLevel, snap.Tile)
	}
}

func TestPlayerSyncWalkRunAppearanceExactMoveTeleport(t *testing.T) {
	m := NewEntityMirror(7, "Tyler", nil)
	apply(t, m, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 100))
	state := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200, Level: 0})
	cycle := 101
	frame := func(views []protocol.PlayerView) Event {
		cycle++
		return apply(t, m, protocol.EncodePlayerSync(7, 3152, 3152, cycle, views, state))
	}
	local := func(x, z int) protocol.PlayerView {
		return protocol.PlayerView{Tile: protocol.Tile{X: x, Y: z, Level: 0}, Index: 7}
	}
	remoteAppearance := protocol.EncodePlayerAppearance(
		protocol.PlayerAppearance{Gender: 0, Kits: []int{0, 1, 2, 3, 4, 5, 6}}, "Other", 3, 100, nil)
	remote := protocol.PlayerView{
		Tile: protocol.Tile{X: 3205, Y: 3200, Level: 0}, Index: 9, Appearance: remoteAppearance,
	}

	// First regular frame: remote player added externally, self gets
	// the first-frame face-entity block.
	ev := frame([]protocol.PlayerView{local(3200, 3200), remote})
	if ev.PlayersAdded != 1 || ev.Moved {
		t.Fatalf("add frame event = %+v", ev)
	}
	if snap := m.Snapshot(); snap.Update == nil || snap.Update.FaceEntity == nil || *snap.Update.FaceEntity != -1 {
		t.Fatalf("first regular update = %+v", snap.Update)
	}
	if got := m.TakeUpdate(); got == nil || m.Snapshot().Update != nil {
		t.Fatalf("TakeUpdate = %+v, snapshot update still set", got)
	}

	// Walk east with a full self update block.
	equip := make([]int, 14)
	for i := range equip {
		equip[i] = -1
	}
	equip[0], equip[12], equip[13] = 100, 3000, 2000
	equipQty := make([]int, 14)
	equipQty[3], equipQty[13] = 7, 5
	selfAppearance := protocol.EncodePlayerAppearance(protocol.PlayerAppearance{
		Gender: 1, Hidden: true, Colors: []int{5, 4, 3, 2, 1},
		Kits: []int{0, 1, 2, 3, 4, 5, 6}, Equip: equip, EquipQty: equipQty,
		HeadIcons: &protocol.HeadIcons{Skull: 1, Prayer: 2},
	}, "Tyler", 126, 2000, []int{808, 819, 820, 821, 822, 824, 824})
	walk := local(3201, 3200)
	forced := "hello"
	face := 512
	walk.ForcedChat = &forced
	walk.FaceDirection = &face
	walk.Animation = &protocol.AnimationView{ID: 1234, Delay: 2}
	walk.Hits = []protocol.HitsplatView{{Type: 1, Damage: 10, Delay: 3}}
	walk.Health = &protocol.HealthView{Current: 50, Max: 99}
	walk.Graphics = []protocol.GraphicView{{ID: 99, Height: 100, Delay: 1, Slot: 2}}
	walk.Tint = &protocol.TintView{StartCycle: 1, EndCycle: 9, Hue: -1, Saturation: 3, Lightness: 4, Weight: 5}
	walk.Appearance = selfAppearance
	walk.AppearanceDirty = true
	ev = frame([]protocol.PlayerView{walk, remote})
	if !ev.Moved || ev.Teleported || !ev.AppearanceChanged {
		t.Fatalf("walk event = %+v", ev)
	}
	snap := m.Snapshot()
	if snap.Tile.X != 3201 || snap.Movement != MovementWalk || snap.StepDX != 1 || snap.MovementType != 1 {
		t.Fatalf("walk snapshot tile=%+v movement=%v step=%d type=%d", snap.Tile, snap.Movement, snap.StepDX, snap.MovementType)
	}
	u := snap.Update
	if u == nil || u.ForcedChat == nil || *u.ForcedChat != "hello" ||
		u.FaceDirection == nil || *u.FaceDirection != 512 ||
		u.Animation == nil || u.Animation.ID != 1234 || u.Animation.Delay != 2 ||
		len(u.Hits) != 1 || u.Hits[0] != (Hit{Type: 1, Damage: 10, Delay: 3}) ||
		len(u.Headbars) != 1 || u.Headbars[0].ID != 0 || u.Headbars[0].Fill != 15 ||
		len(u.SpotAnims) != 1 || u.SpotAnims[0] != (SpotAnim{Slot: 2, ID: 99, Height: 100, Delay: 1}) ||
		u.Tint == nil || u.Tint.Hue != 255 || u.Tint.Saturation != 3 {
		t.Fatalf("walk update = %+v", u)
	}
	a := snap.Appearance
	if a == nil || a.Source != AppearanceBlock || a.Gender != 1 || a.Skull != 1 || a.Prayer != 2 ||
		a.Objs[0] != 100 || a.IdentKits != [7]int{0, 1, 2, 3, 4, 5, 6} ||
		a.CombatLevel != 126 || a.SkillLevel != 2000 || !a.Hidden ||
		a.AmmoQuantity != 5 || a.Ammo != 2000 || a.Ring != 3000 || a.WeaponQuantity != 7 {
		t.Fatalf("appearance = %+v", a)
	}
	if snap.FaceDirection == nil || *snap.FaceDirection != 512 {
		t.Fatalf("persistent face direction = %v", snap.FaceDirection)
	}

	// Run two tiles east: movement type block fires.
	run := local(3203, 3200)
	run.MovementType = 2
	ev = frame([]protocol.PlayerView{run, remote})
	snap = m.Snapshot()
	if snap.Movement != MovementRun || snap.StepDX != 2 || snap.MovementType != 2 ||
		snap.Update == nil || snap.Update.MovementType == nil || *snap.Update.MovementType != 2 {
		t.Fatalf("run snapshot movement=%v step=%d type=%d update=%+v", snap.Movement, snap.StepDX, snap.MovementType, snap.Update)
	}

	// Exact move: placed on the end tile, next frame counts from it.
	glide := local(3203, 3200)
	glide.ForcedMovement = &protocol.ForcedMovementView{
		StartDeltaX: 0, StartDeltaY: 0, EndDeltaX: 2, EndDeltaY: 1,
		StartCycleOffset: 0, EndCycleOffset: 60, Direction: 1024,
	}
	end := protocol.Tile{X: 3205, Y: 3201, Level: 0}
	glide.ForcedMovementEnd = &end
	ev = frame([]protocol.PlayerView{glide, remote})
	snap = m.Snapshot()
	if !ev.ExactMove || snap.Tile != (Tile{X: 3205, Z: 3201, Level: 0}) ||
		snap.Update == nil || snap.Update.ExactMove == nil ||
		snap.Update.ExactMove.EndDX != 2 || snap.Update.ExactMove.EndDZ != 1 ||
		snap.Update.ExactMove.Direction != 1024 {
		t.Fatalf("exact move event=%+v tile=%+v update=%+v", ev, snap.Tile, snap.Update)
	}
	ev = frame([]protocol.PlayerView{local(3205, 3201), remote})
	if ev.Moved || m.Snapshot().Tile.X != 3205 {
		t.Fatalf("post-exact-move frame event=%+v tile=%+v", ev, m.Snapshot().Tile)
	}

	// Remote player leaves; self teleports far and up a level, and
	// the scene follows.
	teleport := local(3305, 3151)
	teleport.Level = 2
	ev = frame([]protocol.PlayerView{teleport})
	snap = m.Snapshot()
	if !ev.Teleported || ev.PlayersRemoved != 1 || snap.Tile != (Tile{X: 3305, Z: 3151, Level: 2}) ||
		snap.Movement != MovementTeleport {
		t.Fatalf("teleport event=%+v tile=%+v", ev, snap.Tile)
	}
	if !ev.SceneFollowed || snap.Scene == nil || snap.Scene.ZoneX != 413 || snap.Scene.ZoneZ != 393 {
		t.Fatalf("follow scene event=%+v scene=%+v", ev, snap.Scene)
	}

	// Reset path placement and a fine-position trailer.
	reset := local(3305, 3151)
	reset.Level = 2
	reset.ResetPath = true
	reset.FinePosition = &protocol.FinePositionView{
		Index: 7, Seq: 42, X: 3305.5, Y: 3151.25, Rotation: 512, Level: 2,
		Active: true, Moving: true,
	}
	ev = frame([]protocol.PlayerView{reset})
	snap = m.Snapshot()
	if !ev.ResetPath || !ev.Teleported || snap.Update == nil || !snap.Update.ResetPath {
		t.Fatalf("reset event=%+v update=%+v", ev, snap.Update)
	}
	if snap.Fine == nil || snap.Fine.Seq != 42 || snap.Fine.X != 3305.5 || snap.Fine.Z != 3151.25 ||
		!snap.Fine.Active || !snap.Fine.Moving {
		t.Fatalf("fine = %+v", snap.Fine)
	}
}

func TestRebuildRegionAndCanKeep(t *testing.T) {
	m := NewEntityMirror(7, "Tyler", nil)
	apply(t, m, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 1))

	chunks := [4][13][13]int32{}
	for level := range chunks {
		for x := range chunks[level] {
			for z := range chunks[level][x] {
				chunks[level][x][z] = -1
			}
		}
	}
	chunks[0][6][6] = 123456
	keys := [][4]int32{{1, 2, 3, 4}}
	region, err := protocol.EncodeRebuildRegion(400, 400, false, chunks, keys)
	if err != nil {
		t.Fatal(err)
	}
	ev := apply(t, m, region)
	snap := m.Snapshot()
	if !ev.SceneChanged || snap.Scene == nil || snap.Scene.Kind != SceneRegion ||
		snap.Scene.Zones[0][6][6] != 123456 || snap.Scene.Zones[0][0][0] != -1 ||
		len(snap.Scene.XTEAKeys) != 1 || snap.Scene.XTEAKeys[0] != keys[0] {
		t.Fatalf("region event=%+v scene=%+v", ev, snap.Scene)
	}

	// Same map two zones away: kept. Reload: not kept. Different
	// map: not kept.
	near, err := protocol.EncodeRebuildRegion(402, 400, false, chunks, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The palette is centre-relative, so the same chunks at a new
	// centre are a different absolute map; shift the chunk to match.
	shifted := chunks
	shifted[0][6][6] = -1
	shifted[0][4][6] = 123456
	near, err = protocol.EncodeRebuildRegion(402, 400, false, shifted, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ev = apply(t, m, near); !ev.SceneKept || ev.SceneChanged {
		t.Fatalf("near region event = %+v", ev)
	}
	reload, err := protocol.EncodeRebuildRegion(402, 400, true, shifted, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ev = apply(t, m, reload); !ev.SceneChanged || m.Snapshot().Scene.ZoneX != 402 {
		t.Fatalf("reload region event = %+v scene=%+v", ev, m.Snapshot().Scene)
	}

	// Normal scenes: within three zones kept, further replaced.
	normal, err := protocol.EncodeRebuildNormal(400, 400, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	apply(t, m, normal) // kind change from region: replaced
	nearNormal, err := protocol.EncodeRebuildNormal(403, 400, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ev = apply(t, m, nearNormal); !ev.SceneKept {
		t.Fatalf("near normal event = %+v", ev)
	}
	farNormal, err := protocol.EncodeRebuildNormal(404, 400, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ev = apply(t, m, farNormal); !ev.SceneChanged || !m.Snapshot().Scene.Reload {
		t.Fatalf("far normal event = %+v scene=%+v", ev, m.Snapshot().Scene)
	}
}

func TestSelfChatDestinationRunEnergyFine(t *testing.T) {
	m := NewEntityMirror(7, "Tyler", nil)
	apply(t, m, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 1))

	chat := protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindPublic, Text: "red:wave:hi", From: "<img=2>Tyler",
		PlayerID: 7, Style: &protocol.ChatStyle{Colour: 13, Effect: 1, Pattern: []byte{4, 5}},
	})
	ev := apply(t, m, chat)
	snap := m.Snapshot()
	if !ev.ChatQueued || snap.PendingChat == nil || snap.PendingChat.ModIcon != 3 ||
		!snap.PendingChat.HasStyle || snap.PendingChat.Colour != 13 ||
		len(snap.PendingChat.Pattern) != 1 || snap.PendingChat.Pattern[0] != 4 {
		t.Fatalf("chat event=%+v pending=%+v", ev, snap.PendingChat)
	}
	if got := m.TakePendingChat(); got == nil || m.Snapshot().PendingChat != nil {
		t.Fatal("TakePendingChat did not clear")
	}

	// Another speaker's chat and a game message are not handled.
	other := protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindPublic, Text: "hi", From: "Other", PlayerID: 9,
	})
	if ev, err := m.Apply(payloadOf(t, other)); err != nil || ev.Handled {
		t.Fatalf("other chat event=%+v err=%v", ev, err)
	}
	if ev, err := m.Apply(protocol.Packet{Opcode: protocol.ServerNpcInfo}); err != nil || ev.Handled {
		t.Fatalf("npc info event=%+v err=%v", ev, err)
	}

	apply(t, m, protocol.EncodeDestination(3210, 3220))
	if d := m.Snapshot().Destination; d == nil || d.X != 3210 || d.Z != 3220 {
		t.Fatalf("destination = %+v", d)
	}
	apply(t, m, protocol.EncodeDestination(0, 0))
	if m.Snapshot().Destination != nil {
		t.Fatal("destination not cleared")
	}

	apply(t, m, protocol.EncodeRunEnergy(7500, true, -3, 12))
	if r := m.Snapshot().RunEnergy; r == nil || r.Percent != 75 || !r.Running ||
		r.Units != 7500 || r.WeightKg != -3 || r.StaminaTicks != 12 || !r.StaminaActive {
		t.Fatalf("run energy = %+v", r)
	}

	apply(t, m, protocol.EncodeFinePosition(&protocol.FinePositionView{
		Index: 7, Seq: 9, X: 1.5, Y: 2.25, Level: 1, Snap: true,
	}))
	if f := m.Snapshot().Fine; f == nil || f.Seq != 9 || f.X != 1.5 || !f.Snap {
		t.Fatalf("fine = %+v", f)
	}
	otherFine := protocol.EncodeFinePosition(&protocol.FinePositionView{Index: 9, Seq: 10})
	if ev, err := m.Apply(payloadOf(t, otherFine)); err != nil || ev.Handled {
		t.Fatalf("other fine event=%+v err=%v", ev, err)
	}
	if m.Snapshot().Fine.Seq != 9 {
		t.Fatal("other player's fine position overwrote self")
	}
}

func TestAppearanceNpcTransformAndSeeds(t *testing.T) {
	npcID := 1234
	raw := protocol.EncodePlayerAppearance(protocol.PlayerAppearance{
		Gender: 0, Colors: []int{9, 9, 9, 9, 9}, NpcTransformationID: &npcID,
	}, "X", 1, 2, []int{1, 2, 3, 4, 5, 6, 7})
	a, err := decodeAppearance(raw)
	if err != nil {
		t.Fatal(err)
	}
	if a.NpcID != 1234 || a.Animations != [7]int{1, 2, 3, 4, 5, 6, 7} || a.Name != "X" {
		t.Fatalf("npc appearance = %+v", a)
	}

	m := NewEntityMirror(0, "", nil)
	if err := m.SeedIdentity(7, "Tyler", false, true, []int{1}); err != nil {
		t.Fatal(err)
	}
	if err := m.SeedIdentity(8, "Nope", false, false, nil); err == nil {
		t.Fatal("SeedIdentity accepted a different index")
	}
	m.SeedHandshakeAppearance(0, []int{1, 2, 3, 4, 5}, []int{0, 1, 2}, []int{100})
	snap := m.Snapshot()
	if snap.Appearance == nil || snap.Appearance.IdentKits[2] != 2 || snap.Appearance.IdentKits[3] != -1 {
		t.Fatalf("seeded appearance = %+v", snap.Appearance)
	}
	// Snapshot is a deep copy.
	snap.Appearance.Colours[0] = 99
	snap.ChatIcons[0] = 99
	if m.Snapshot().Appearance.Colours[0] != 1 || m.Snapshot().ChatIcons[0] != 1 {
		t.Fatal("snapshot mutation leaked into the mirror")
	}
	m.Reset()
	if snap = m.Snapshot(); snap.Index != 7 || snap.Name != "Tyler" || snap.Appearance != nil || snap.Entered {
		t.Fatalf("after reset = %+v", snap)
	}
}

func TestMalformedPacketsLeaveMirrorUnchanged(t *testing.T) {
	m := NewEntityMirror(7, "Tyler", nil)
	apply(t, m, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 1))
	before := m.Snapshot()

	bad := []protocol.Packet{
		{Opcode: protocol.ServerPlayerSync, Payload: []byte{0, 1, 2}},
		{Opcode: protocol.ServerHandshake, Payload: []byte{0, 0, 0, 8, 'X', 0, 0, 0, 0, 0}},
		{Opcode: protocol.ServerRebuildNormal, Payload: []byte{0, 1}},
		{Opcode: protocol.ServerRebuildRegion, Payload: []byte{0, 1, 0, 0, 2, 0, 0}},
		{Opcode: protocol.ServerDestination, Payload: []byte{0, 1}},
		{Opcode: protocol.ServerRunEnergy, Payload: []byte{0, 1}},
		{Opcode: protocol.ServerMovementPosition, Payload: []byte{0, 7}},
		{Opcode: protocol.ServerChatMessage, Payload: []byte{'x'}},
	}
	for _, packet := range bad {
		if _, err := m.Apply(packet); err == nil {
			t.Errorf("Apply(opcode %d, %x) succeeded, want error", packet.Opcode, packet.Payload)
		}
	}
	after := m.Snapshot()
	if after.Frames != before.Frames || after.Tile != before.Tile || after.Name != before.Name {
		t.Fatalf("mirror changed by malformed packets: before %+v after %+v", before, after)
	}

	// An unknown update-block mask bit cannot be skipped.
	if _, err := decodePlayerBlock(&byteReader{data: []byte{0x10}}); err == nil {
		t.Fatal("decodePlayerBlock accepted unknown mask bit 0x10")
	}
}

func TestSmallTeleportAndTemporaryMoveSpeed(t *testing.T) {
	m := NewEntityMirror(7, "Tyler", nil)
	apply(t, m, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 1))
	state := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200, Level: 0})
	// Settle the encoder/decoder flag alignment, then displace five
	// tiles east and one level up: the small teleport form.
	apply(t, m, protocol.EncodePlayerSync(7, 3152, 3152, 2,
		[]protocol.PlayerView{{Tile: protocol.Tile{X: 3200, Y: 3200}, Index: 7}}, state))
	ev := apply(t, m, protocol.EncodePlayerSync(7, 3152, 3152, 3,
		[]protocol.PlayerView{{Tile: protocol.Tile{X: 3205, Y: 3200, Level: 1}, Index: 7}}, state))
	if !ev.Teleported || m.Snapshot().Tile != (Tile{X: 3205, Z: 3200, Level: 1}) {
		t.Fatalf("small teleport event=%+v tile=%+v", ev, m.Snapshot().Tile)
	}

	// The movement-flag byte at speed 1/2 is a temporary speed; the
	// Go encoder only writes the 127 reset form, so craft the block:
	// mask 0x2000 framed as 0x80,0x20, then byteS(2) = 126.
	block, err := decodePlayerBlock(&byteReader{data: []byte{0x80, 0x20, 126}})
	if err != nil {
		t.Fatal(err)
	}
	if block.ResetPath || block.TemporaryMoveSpeed == nil || *block.TemporaryMoveSpeed != 2 {
		t.Fatalf("temporary speed block = %+v", block)
	}
}
