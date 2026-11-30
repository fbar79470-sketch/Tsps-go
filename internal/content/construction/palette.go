package construction

// House-viewer palette helpers: the Go port of
// Palette.Construction.js (42 lines).

// HouseSceneChunks is the house scene edge in chunks
// (Palette.Construction.js HOUSE_SCENE_CHUNKS = 13).
const HouseSceneChunks = 13

// HousePlanes is the palette plane count
// (Palette.Construction.js HOUSE_PLANES = 4).
const HousePlanes = 4

// packTemplateChunk packs the canonical 26-bit REBUILD_REGION
// template chunk (Palette.Construction.js packTemplateChunk).
func packTemplateChunk(sourceChunkX, sourceChunkY, sourcePlane, rotation int) int32 {
	return int32((((sourcePlane & 3) << 24) |
		((sourceChunkX & 0x3ff) << 14) |
		((sourceChunkY & 0x7ff) << 3) |
		((rotation & 3) << 1)) >> 0)
}

// rotateChunkX turns a chunk-local X with a rotation
// (Palette.Construction.js rotateChunkX).
func rotateChunkX(localX, localY, rotation int) int {
	switch rotation & 3 {
	case 0:
		return localX
	case 1:
		return localY
	case 2:
		return 7 - localX
	default:
		return 7 - localY
	}
}

// rotateChunkY turns a chunk-local Y with a rotation
// (Palette.Construction.js rotateChunkY).
func rotateChunkY(localX, localY, rotation int) int {
	switch rotation & 3 {
	case 0:
		return localY
	case 1:
		return 7 - localX
	case 2:
		return 7 - localY
	default:
		return localX
	}
}

// rotateHotspot turns a chunk-local tile with a rotation
// (Palette.Construction.js rotateHotspot).
func rotateHotspot(localX, localY, rotation int) (x, y int) {
	return rotateChunkX(localX, localY, rotation), rotateChunkY(localX, localY, rotation)
}

// emptyHousePalette returns the blank 4x13x13 palette (-1
// everywhere: no chunk copied)
// (Palette.Construction.js emptyHousePalette).
func emptyHousePalette() [HousePlanes][HouseSceneChunks][HouseSceneChunks]int32 {
	var palette [HousePlanes][HouseSceneChunks][HouseSceneChunks]int32
	for plane := range palette {
		for x := range palette[plane] {
			for y := range palette[plane][x] {
				palette[plane][x][y] = -1
			}
		}
	}
	return palette
}
