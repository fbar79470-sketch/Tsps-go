package agentmcp

import (
	"bytes"
	"strings"
	"testing"
)

// buildStream encodes a full region stream: every tile is
// terminator 0 unless custom[plane:x:y] supplies raw tile
// bytes. Trailing bytes ride along verbatim.
func buildStream(wide bool, custom map[tileKey][]byte, trailing []byte) []byte {
	var out []byte
	term := []byte{0}
	if wide {
		term = []byte{0, 0}
	}
	for plane := 0; plane < planeCount; plane++ {
		for x := 0; x < mapSize; x++ {
			for y := 0; y < mapSize; y++ {
				if raw, ok := custom[tileKey{plane, x, y}]; ok {
					out = append(out, raw...)
				} else {
					out = append(out, term...)
				}
			}
		}
	}
	return append(out, trailing...)
}

// tileBytes encodes one tile from parts and a terminator:
// overlay (shape, rotation, id) when overlayID >= 0, underlay
// and flag when > 0, height when >= 0 (else terminator 0).
func tileBytes(wide bool, shape, rotation, overlayID, underlay, flag, height int) []byte {
	var out []byte
	w := func(v int) { out = writeTerrainValue(out, v, wide) }
	if overlayID >= 0 {
		w(2 + shape*4 + (rotation & 3))
		w(overlayID)
	}
	if underlay > 0 {
		w(81 + underlay)
	}
	if flag > 0 {
		w(49 + flag)
	}
	if height >= 0 {
		w(1)
		out = append(out, byte(height))
	} else {
		w(0)
	}
	return out
}

func TestDecodeTileDefaults(t *testing.T) {
	data := buildStream(false, nil, nil)
	got, err := decodeTile(data, 10, 20, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Overlay != nil || got.Underlay != nil || got.Height != nil || got.Flag != nil {
		t.Fatalf("default tile = %+v, want all nil", got)
	}
}

func TestPatchOverlayRoundTrip(t *testing.T) {
	data := buildStream(false, nil, []byte{9, 9})
	edits := []terrainEdit{{Kind: "terrain", TileX: 5, TileY: 6, Plane: 0, LocID: 42, Shape: 1, Rotation: 2}}
	patched, err := patchTerrain(data, edits, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeTile(patched, 5, 6, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Overlay == nil || got.Overlay.ID != 42 || got.Overlay.Shape != 1 || got.Overlay.Rotation != 2 {
		t.Fatalf("overlay = %+v, want id 42 shape 1 rotation 2", got.Overlay)
	}
	other, err := decodeTile(patched, 5, 7, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if other.Overlay != nil {
		t.Fatalf("neighbour overlay = %+v, want nil", other.Overlay)
	}
	if !bytes.HasSuffix(patched, []byte{9, 9}) {
		t.Fatal("trailing bytes lost")
	}
}

func TestPatchHeightAndTerminatorPreserved(t *testing.T) {
	custom := map[tileKey][]byte{{0, 3, 3}: tileBytes(false, 0, 0, -1, 0, 0, 7)}
	data := buildStream(false, custom, nil)
	// Paint an overlay: the height terminator survives.
	patched, err := patchTerrain(data, []terrainEdit{
		{Kind: "terrain", TileX: 3, TileY: 3, Plane: 0, LocID: 9},
	}, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeTile(patched, 3, 3, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Height == nil || *got.Height != 7 {
		t.Fatalf("height = %v, want 7", got.Height)
	}
	// Set a height: replaces the terminator.
	patched, err = patchTerrain(patched, []terrainEdit{
		{Kind: "height", TileX: 3, TileY: 3, Plane: 0, LocID: 200},
	}, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err = decodeTile(patched, 3, 3, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Height == nil || *got.Height != 200 || got.Overlay == nil || got.Overlay.ID != 9 {
		t.Fatalf("tile = %+v, want height 200 overlay 9", got)
	}
}

func TestPatchClearAllPlanes(t *testing.T) {
	custom := map[tileKey][]byte{
		{0, 1, 1}: tileBytes(false, 0, 0, 5, 3, 0, -1),
		{2, 1, 1}: tileBytes(false, 0, 0, 6, 0, 0, -1),
	}
	data := buildStream(false, custom, nil)
	patched, err := patchTerrain(data, []terrainEdit{
		{Kind: "clear", TileX: 1, TileY: 1, Plane: 0},
	}, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, plane := range []int{0, 2} {
		got, err := decodeTile(patched, 1, 1, plane, false)
		if err != nil {
			t.Fatal(err)
		}
		if got.Overlay != nil {
			t.Fatalf("plane %d overlay = %+v, want cleared", plane, got.Overlay)
		}
	}
	got, err := decodeTile(patched, 1, 1, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Underlay == nil || *got.Underlay != 3 {
		t.Fatalf("underlay = %v, want 3 kept", got.Underlay)
	}
}

func TestPatchUnderlayFlagAndRemoval(t *testing.T) {
	data := buildStream(false, nil, nil)
	patched, err := patchTerrain(data, []terrainEdit{
		{Kind: "underlay", TileX: 2, TileY: 2, Plane: 1, LocID: 12},
		{Kind: "flag", TileX: 2, TileY: 2, Plane: 1, LocID: 4},
	}, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeTile(patched, 2, 2, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Underlay == nil || *got.Underlay != 12 || got.Flag == nil || *got.Flag != 4 {
		t.Fatalf("tile = %+v, want underlay 12 flag 4", got)
	}
	// A zero underlay edit drops the old part and emits nothing.
	patched, err = patchTerrain(patched, []terrainEdit{
		{Kind: "underlay", TileX: 2, TileY: 2, Plane: 1, LocID: 0},
	}, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err = decodeTile(patched, 2, 2, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Underlay != nil {
		t.Fatalf("underlay = %v, want removed", got.Underlay)
	}
	if got.Flag == nil || *got.Flag != 4 {
		t.Fatalf("flag = %v, want 4 kept", got.Flag)
	}
}

func TestPatchWideWrapsValues(t *testing.T) {
	data := buildStream(true, nil, nil)
	patched, err := patchTerrain(data, []terrainEdit{
		{Kind: "terrain", TileX: 0, TileY: 0, Plane: 0, LocID: 70000, Shape: 3, Rotation: 1},
		{Kind: "height", TileX: 0, TileY: 0, Plane: 0, LocID: 300},
	}, 0, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeTile(patched, 0, 0, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Overlay == nil || got.Overlay.ID != 70000&0xffff || got.Overlay.Shape != 3 || got.Overlay.Rotation != 1 {
		t.Fatalf("overlay = %+v, want wrapped id %d shape 3 rotation 1", got.Overlay, 70000&0xffff)
	}
	if got.Height == nil || *got.Height != 300&0xff {
		t.Fatalf("height = %v, want %d", got.Height, 300&0xff)
	}
}

func TestPatchOtherRegionIgnored(t *testing.T) {
	data := buildStream(false, nil, nil)
	patched, err := patchTerrain(data, []terrainEdit{
		{Kind: "terrain", TileX: 100, TileY: 6, Plane: 0, LocID: 42},
	}, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(patched, data) {
		t.Fatal("edit for another region changed the stream")
	}
}

func TestTruncatedStream(t *testing.T) {
	data := buildStream(false, nil, nil)[:100]
	if _, err := patchTerrain(data, []terrainEdit{
		{Kind: "height", TileX: 0, TileY: 0, Plane: 0, LocID: 1},
	}, 0, 0, false); err == nil || !strings.Contains(err.Error(), "Truncated region terrain data") {
		t.Fatalf("patch error = %v, want truncation", err)
	}
	if _, err := decodeTile(data, 0, 0, 0, false); err == nil || !strings.Contains(err.Error(), "Truncated region terrain data") {
		t.Fatalf("decode error = %v, want truncation", err)
	}
}

func TestRestoreTiles(t *testing.T) {
	original := buildStream(false, map[tileKey][]byte{
		{0, 4, 4}: tileBytes(false, 0, 0, 11, 0, 0, 50),
	}, nil)
	current, err := patchTerrain(original, []terrainEdit{
		{Kind: "terrain", TileX: 4, TileY: 4, Plane: 0, LocID: 99},
		{Kind: "terrain", TileX: 5, TileY: 5, Plane: 0, LocID: 77},
	}, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := restoreTiles(current, original, map[tileKey]bool{{0, 4, 4}: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeTile(restored, 4, 4, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Overlay == nil || got.Overlay.ID != 11 || got.Height == nil || *got.Height != 50 {
		t.Fatalf("restored tile = %+v, want overlay 11 height 50", got)
	}
	got, err = decodeTile(restored, 5, 5, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Overlay == nil || got.Overlay.ID != 77 {
		t.Fatalf("kept tile = %+v, want overlay 77", got)
	}
}

func TestNormalizeRectTerrain(t *testing.T) {
	rect, err := normalizeRectTerrain(10, 20, 5, 8, 1)
	if err != nil {
		t.Fatal(err)
	}
	if rect.minX != 5 || rect.maxX != 10 || rect.minY != 8 || rect.maxY != 20 || rect.tiles != 78 {
		t.Fatalf("rect = %+v", rect)
	}
	if _, err := normalizeRectTerrain(-1, 0, 5, 5, 0); err == nil ||
		!strings.Contains(err.Error(), "Tile x1=-1 is outside the world (0-16383)") {
		t.Fatalf("bounds error = %v", err)
	}
	if _, err := normalizeRectTerrain(0, 0, 100, 100, 0); err == nil ||
		!strings.Contains(err.Error(), "Rectangle covers 10201 tiles; split it under 4096") {
		t.Fatalf("size error = %v", err)
	}
}
