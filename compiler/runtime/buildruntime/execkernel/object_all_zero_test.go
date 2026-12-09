package execkernel

import "testing"

func TestAllZeroV1FindsOneSetByteAtEveryPosition(t *testing.T) {
	block := len(zeroBlockV1)
	lengths := []int{
		0, 1, 2, 7, 8, 9, block - 1, block, block + 1,
		2*block - 1, 2 * block, 2*block + 1, 3*block + 17,
	}
	for _, length := range lengths {
		value := make([]byte, length)
		if !allZeroV1(value) {
			t.Fatalf("length %d: a zero image was reported as not zero", length)
		}
		for at := range value {
			value[at] = 0x80
			if allZeroV1(value) {
				t.Fatalf("length %d: the set byte at %d was missed", length, at)
			}
			value[at] = 0
		}
	}
	if !allZeroV1(nil) {
		t.Fatal("a nil image was reported as not zero")
	}
}

func TestAllZeroV1ReadsOnlyTheGivenBytes(t *testing.T) {
	block := len(zeroBlockV1)
	backing := make([]byte, 3*block)
	for _, window := range [][2]int{{1, 1}, {1, 9}, {5, block + 5}, {block - 3, 2*block + 4}} {
		start, end := window[0], window[1]
		backing[start-1], backing[end] = 1, 1
		if !allZeroV1(backing[start:end]) {
			t.Fatalf("window [%d:%d]: a byte outside the window was read", start, end)
		}
		backing[start-1], backing[end] = 0, 0
	}
}
