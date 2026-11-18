package jsonexact

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math/bits"
	"math/rand/v2"
	"testing"
)

// checkString compares appendString with json.Marshal for one string. It is
// called millions of times, so it does not mark itself as a helper.
func checkString(t *testing.T, text string) {
	const before = "kept"
	want, err := json.Marshal(text)
	if err != nil {
		t.Fatalf("json.Marshal(%q): %v", text, err)
	}
	got := appendString([]byte(before), text)
	if !bytes.Equal(got, append([]byte(before), want...)) {
		t.Fatalf("appendString(%q) = %s, json.Marshal gives %s", text, got[len(before):], want)
	}
}

// paddings are plain bytes next to each byte that is not plain, and the ends
// of the plain range.
var paddings = []byte{'a', ' ', '!', '#', '%', '\'', ';', '=', '?', '[', ']', '~', 0x7f}

func TestPlainBytesAreTheBytesJSONCopies(t *testing.T) {
	for value := range 256 {
		text := string([]byte{byte(value)})
		written, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		if copied := string(written) == `"`+text+`"`; copied != plainByte[value] {
			t.Errorf("byte %#02x: plain = %v, json.Marshal copies it = %v",
				value, plainByte[value], copied)
		}
	}
}

func firstNotPlain(raw []byte) int {
	for index, value := range raw {
		if !plainByte[value] {
			return index
		}
	}
	return len(raw)
}

func checkWord(t *testing.T, raw [8]byte) {
	changed := firstChangedByte(binary.LittleEndian.Uint64(raw[:]))
	if changed&^topBits != 0 {
		t.Fatalf("firstChangedByte(% x) = %#x: bits set outside the top bits", raw, changed)
	}
	got := 8
	if changed != 0 {
		got = bits.TrailingZeros64(changed) >> 3
	}
	if want := firstNotPlain(raw[:]); got != want {
		t.Fatalf("firstChangedByte(% x) points at byte %d, want %d", raw, got, want)
	}
}

// A borrow in one byte's test must never hide or invent a match in a byte
// before the first real one, whatever the two bytes next to each other are.
func TestFirstChangedByteFindsTheFirstByteThatIsNotPlain(t *testing.T) {
	for _, padding := range paddings {
		for first := range 8 {
			for second := first + 1; second < 8; second++ {
				for pair := range 1 << 16 {
					raw := [8]byte{
						padding, padding, padding, padding, padding, padding, padding, padding,
					}
					raw[first], raw[second] = byte(pair), byte(pair>>8)
					checkWord(t, raw)
				}
			}
		}
	}
	random := rand.New(rand.NewPCG(1, 2))
	for range 2_000_000 {
		var raw [8]byte
		binary.LittleEndian.PutUint64(raw[:], random.Uint64())
		checkWord(t, raw)
		// Mostly plain words reach the later bytes.
		for index := range raw {
			if random.IntN(4) != 0 {
				raw[index] = paddings[random.IntN(len(paddings))]
			}
		}
		checkWord(t, raw)
	}
}

func TestAppendStringWritesEveryByteLikeJSON(t *testing.T) {
	for _, padding := range paddings {
		for length := 1; length <= 17; length++ {
			raw := bytes.Repeat([]byte{padding}, length)
			for offset := range length {
				for value := range 256 {
					raw[offset] = byte(value)
					checkString(t, string(raw))
				}
				raw[offset] = padding
			}
		}
	}
}

// Two bytes cover every escape next to every other one, and every start of a
// longer character followed by a byte that does or does not continue it. The
// plain bytes before them put the pair at each place in a machine word and
// across the end of one.
func TestAppendStringWritesEveryPairOfBytesLikeJSON(t *testing.T) {
	for _, before := range []string{"", "abc", "abcdefg", "abcdefgh", "abcdefghijklmno"} {
		for _, after := range []string{"", "z", "zyxwvutsr"} {
			for pair := range 1 << 16 {
				checkString(t, before+string([]byte{byte(pair), byte(pair >> 8)})+after)
			}
		}
	}
}

func TestAppendStringWritesLongCharactersLikeJSON(t *testing.T) {
	// Every three bytes that start like a character of three or four bytes.
	for lead := 0xe0; lead < 0x100; lead++ {
		for rest := range 1 << 16 {
			checkString(t, "abcdef"+string([]byte{byte(lead), byte(rest), byte(rest >> 8)})+"z")
		}
	}
	// Four bytes: every second byte, and the third and fourth at the ends of
	// the range that continues a character.
	edges := []byte{0x00, 0x7f, 0x80, 0x8f, 0x90, 0xbf, 0xc0, 0xff}
	for lead := 0xf0; lead < 0xf8; lead++ {
		for second := range 256 {
			for _, third := range edges {
				for _, fourth := range edges {
					char := []byte{byte(lead), byte(second), third, fourth}
					checkString(t, string(char))
					checkString(t, "abcde"+string(char)+"z")
				}
			}
		}
	}
}

func TestAppendStringWritesRandomStringsLikeJSON(t *testing.T) {
	const marked = "\"\\<>&\x00\x1f\b\f\n\r\t\x7f\x80\xbf\xc3\xa9" +
		"\xe2\x80\xa8\xa9\xed\xa0\xf0\x9f\x98\xff"
	random := rand.New(rand.NewPCG(3, 4))
	for range 400_000 {
		raw := make([]byte, random.IntN(48))
		often := 1 + random.IntN(16)
		for index := range raw {
			switch {
			case random.IntN(often) == 0:
				raw[index] = marked[random.IntN(len(marked))]
			case random.IntN(64) == 0:
				raw[index] = byte(random.IntN(256))
			default:
				raw[index] = byte(' ' + random.IntN(96))
			}
		}
		checkString(t, string(raw))
	}
}
