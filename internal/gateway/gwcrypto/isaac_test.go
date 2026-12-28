package gwcrypto

import "testing"

// Reference words produced by rsprot's IsaacRandom (crypto artifact
// 1.0.0-ALPHA-20261106) for these seeds, including words past the
// first 256-word generation.
var isaacVectors = []struct {
	seed  [4]int32
	first []int32
	// Words 256, 257 and 300 (1-based), spanning regeneration.
	later map[int]int32
}{
	{
		seed: [4]int32{0, 0, 0, 0},
		first: []int32{
			405143795, 806046349, 807101986, -1333080799,
			695195257, -1722677527, -1275090763, 264870948,
			1594302383, 1378164207, -1991294526, -867394821,
			-1765589132, 880588573, -921727043, -1504119430,
		},
		later: map[int]int32{256: -412232903, 257: 2053665039, 300: 2117163755},
	},
	{
		seed: [4]int32{1, 2, 3, 4},
		first: []int32{
			-621246914, 1957022519, -1345000077, -2021884860,
			-1882702437, 1616913581, -8779862, 1337573575,
			-729985528, -363589572, 180676801, -60666282,
			-1171063756, 804531392, 1687941800, -1114097088,
		},
		later: map[int]int32{256: 681500538, 257: 1010642953, 300: 1519510071},
	},
	{
		seed: [4]int32{-1, 123456789, -987654321, 42},
		first: []int32{
			-973984246, -2141833251, 1323405495, -418810100,
			1360844985, 1360145703, 88625480, -1733028627,
			-1104384526, -1400020203, 617697170, -831958584,
			-605971468, -575681425, 909431237, 1024260281,
		},
		later: map[int]int32{256: -1361179013, 257: 21815384, 300: 1753511894},
	},
}

func TestIsaacVectors(t *testing.T) {
	for _, vector := range isaacVectors {
		isaac, err := NewIsaac(vector.seed[:])
		if err != nil {
			t.Fatalf("seed %v: %v", vector.seed, err)
		}
		for word := 1; word <= 300; word++ {
			got := isaac.NextInt()
			if word <= len(vector.first) && got != vector.first[word-1] {
				t.Errorf("seed %v word %d = %d, want %d", vector.seed, word, got, vector.first[word-1])
			}
			if want, ok := vector.later[word]; ok && got != want {
				t.Errorf("seed %v word %d = %d, want %d", vector.seed, word, got, want)
			}
		}
	}
}

func TestIsaacPairOffsetsEncoderSeed(t *testing.T) {
	// rsprot seeds the encoder with seed+50 per word; the reference
	// stream for [50 51 52 53] starts with these words.
	encoder, decoder := NewIsaacPair([4]int32{0, 1, 2, 3})
	wantEncoder := []int32{-803115556, -228876953, 198545339, -2100090616}
	for i, want := range wantEncoder {
		if got := encoder.NextInt(); got != want {
			t.Errorf("encoder word %d = %d, want %d", i+1, got, want)
		}
	}
	plain, err := NewIsaac([]int32{0, 1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 16 {
		if got, want := decoder.NextInt(), plain.NextInt(); got != want {
			t.Errorf("decoder word %d = %d, want unoffset %d", i+1, got, want)
		}
	}
}

func TestIsaacSeedLength(t *testing.T) {
	if _, err := NewIsaac(make([]int32, 257)); err == nil {
		t.Error("257-word seed accepted")
	}
	if _, err := NewIsaac(make([]int32, 256)); err != nil {
		t.Errorf("256-word seed rejected: %v", err)
	}
	empty, err := NewIsaac(nil)
	if err != nil {
		t.Fatal(err)
	}
	zero, err := NewIsaac([]int32{0, 0, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	if empty.NextInt() != zero.NextInt() {
		t.Error("empty seed differs from zero seed")
	}
}
