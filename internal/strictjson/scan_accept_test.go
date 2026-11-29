package strictjson

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// referenceValidateV1 is Validate as it was before the scan: the token walk
// decides every input.
func referenceValidateV1(raw []byte, limits Limits) error {
	limits = effectiveLimits(limits)
	if limits.MaxInputBytes > 0 && len(raw) > limits.MaxInputBytes {
		return fmt.Errorf("strict JSON input limit exceeded")
	}
	if err := ValidateEncoding(raw); err != nil {
		return err
	}
	return validateTokens(raw, limits)
}

func errorText(err error) string {
	if err == nil {
		return "<accepted>"
	}
	return err.Error()
}

// checkScanAgainstTokenWalk fails when the scan accepts an input the token
// walk rejects, or when Validate answers differently from the reference.
func checkScanAgainstTokenWalk(t *testing.T, raw []byte, limits Limits) {
	t.Helper()
	want := referenceValidateV1(raw, limits)
	if got := Validate(raw, limits); errorText(got) != errorText(want) {
		t.Fatalf("Validate(%q) = %s, reference = %s", raw, errorText(got), errorText(want))
	}
	if ValidateEncoding(raw) != nil {
		return
	}
	effective := effectiveLimits(limits)
	if !scanAccepts(raw, effective) {
		return
	}
	if err := validateTokens(raw, effective); err != nil {
		t.Fatalf("scan accepted %q, token walk rejects it: %v", raw, err)
	}
}

type documentWriter struct {
	random *rand.Rand
	out    strings.Builder
	// ordinary documents keep every key unescaped and unique in its object.
	ordinary bool
	nextKey  int
}

func (w *documentWriter) space() {
	for w.random.Intn(5) == 0 {
		w.out.WriteByte(" \t\r\n"[w.random.Intn(4)])
	}
}

func (w *documentWriter) text() {
	w.out.WriteByte('"')
	for length := w.random.Intn(7); length > 0; length-- {
		switch w.random.Intn(12) {
		case 0:
			w.out.WriteString([]string{`\"`, `\\`, `\/`, `\b`, `\f`, `\n`, `\r`, `\t`}[w.random.Intn(8)])
		case 1:
			w.out.WriteString([]string{`\u0041`, `\u00e9`, `\uD83D\uDE00`, `\u2028`, `\u0000`}[w.random.Intn(5)])
		case 2:
			w.out.WriteString([]string{"é", "—", "😀", "\u2028", "\x7f"}[w.random.Intn(5)])
		default:
			w.out.WriteByte("abcXYZ019 {}[]:,-.+eE"[w.random.Intn(21)])
		}
	}
	w.out.WriteByte('"')
}

func (w *documentWriter) key() {
	if w.ordinary {
		fmt.Fprintf(&w.out, `"k%d"`, w.nextKey)
		w.nextKey++
		return
	}
	switch w.random.Intn(8) {
	case 0:
		// The same key written two ways.
		w.out.WriteString([]string{`"a"`, `"\u0061"`, `"A"`, `"\u0041"`}[w.random.Intn(4)])
	case 1:
		w.text()
	default:
		fmt.Fprintf(&w.out, `"k%d"`, w.random.Intn(6))
	}
}

func (w *documentWriter) number() {
	w.out.WriteString([]string{
		"0", "-0", "7", "-12", "1.5", "-0.25", "1e9", "1E+9", "2e-3", "0.0e0",
		"18446744073709551615", "1e1000", "123456789012345678901234567890.5",
	}[w.random.Intn(13)])
}

func (w *documentWriter) value(depth int) {
	w.space()
	choice := w.random.Intn(9)
	if depth > 5 && choice >= 6 {
		choice = w.random.Intn(6)
	}
	switch choice {
	case 0:
		w.out.WriteString("null")
	case 1:
		w.out.WriteString("true")
	case 2:
		w.out.WriteString("false")
	case 3, 4:
		w.number()
	case 5:
		w.text()
	case 6, 7:
		w.out.WriteByte('[')
		for count, index := w.random.Intn(5), 0; index < count; index++ {
			if index != 0 {
				w.out.WriteByte(',')
			}
			w.value(depth + 1)
		}
		w.space()
		w.out.WriteByte(']')
	default:
		w.out.WriteByte('{')
		count := w.random.Intn(5)
		if w.random.Intn(40) == 0 {
			count = scanLinearKeys + w.random.Intn(8)
		}
		for index := 0; index < count; index++ {
			if index != 0 {
				w.out.WriteByte(',')
			}
			w.space()
			w.key()
			w.space()
			w.out.WriteByte(':')
			w.value(depth + 1)
		}
		w.space()
		w.out.WriteByte('}')
	}
	w.space()
}

func randomDocument(random *rand.Rand, ordinary bool) []byte {
	writer := documentWriter{random: random, ordinary: ordinary}
	writer.value(0)
	return []byte(writer.out.String())
}

// damage changes a few bytes so that many results are almost JSON.
func damage(random *rand.Rand, raw []byte) []byte {
	const bytes = "{}[]\":,\\ \n01-+.eEtfnu\x00\x1fa"
	out := append([]byte(nil), raw...)
	for edits := 1 + random.Intn(3); edits > 0; edits-- {
		if len(out) == 0 {
			out = append(out, bytes[random.Intn(len(bytes))])
			continue
		}
		at := random.Intn(len(out))
		switch random.Intn(4) {
		case 0:
			out = append(out[:at], out[at+1:]...)
		case 1:
			out[at] = bytes[random.Intn(len(bytes))]
		case 2:
			out = append(out[:at], append([]byte{bytes[random.Intn(len(bytes))]}, out[at:]...)...)
		default:
			out = out[:at]
		}
	}
	return out
}

func scanTestLimits() []Limits {
	tight := Limits{
		MaxInputBytes: 400, MaxDepth: 3, MaxArrayItems: 3,
		MaxObjectKeys: 3, MaxValues: 12, MaxStringBytes: 4,
	}
	onlyValues := Limits{MaxValues: 6}
	onlyDepth := Limits{MaxDepth: 1}
	return []Limits{DefaultLimits(), UnlimitedLimits(), {}, tight, onlyValues, onlyDepth}
}

func TestScanAcceptsOnlyWhatTheTokenWalkAcceptsV1(t *testing.T) {
	random := rand.New(rand.NewSource(20261111))
	accepted := 0
	for round := 0; round < 30000; round++ {
		raw := randomDocument(random, false)
		if round%3 != 0 {
			raw = damage(random, raw)
		}
		for _, limits := range scanTestLimits() {
			checkScanAgainstTokenWalk(t, raw, limits)
			if ValidateEncoding(raw) == nil && scanAccepts(raw, effectiveLimits(limits)) {
				accepted++
			}
		}
	}
	if accepted < 10000 {
		t.Fatalf("the scan accepted only %d inputs; the sample does not exercise it", accepted)
	}
}

func TestScanAcceptsEveryOrdinaryDocumentV1(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	for round := 0; round < 5000; round++ {
		raw := randomDocument(random, true)
		for _, limits := range []Limits{DefaultLimits(), UnlimitedLimits()} {
			if err := referenceValidateV1(raw, limits); err != nil {
				t.Fatalf("token walk rejects ordinary document %q: %v", raw, err)
			}
			if !scanAccepts(raw, effectiveLimits(limits)) {
				t.Fatalf("scan left ordinary document %q to the token walk", raw)
			}
		}
	}
}

func wideObject(keys int, last string) string {
	var out strings.Builder
	out.WriteByte('{')
	for index := 0; index < keys; index++ {
		fmt.Fprintf(&out, `"key%d":%d,`, index, index)
	}
	fmt.Fprintf(&out, `%s:null}`, last)
	return out.String()
}

func TestScanAcceptsNamedCasesV1(t *testing.T) {
	limited := func(change func(*Limits)) Limits {
		limits := DefaultLimits()
		change(&limits)
		return limits
	}
	tests := []struct {
		name   string
		raw    string
		limits Limits
		scan   bool
	}{
		{"null", `null`, DefaultLimits(), true},
		{"spaced scalar", " \t\r\n-0.5e+7 \n", DefaultLimits(), true},
		{"huge number", `1e1000`, DefaultLimits(), true},
		{"string escapes", `"a\"\\\/\b\f\n\r\t\u00e9\uD83D\uDE00"`, DefaultLimits(), true},
		{"nested", `{"a":[1,{"b":[]},{}],"c":{"a":null}}`, DefaultLimits(), true},
		{"same key in sibling objects", `[{"a":1},{"a":2}]`, DefaultLimits(), true},
		{"same key in nested object", `{"a":{"a":{"a":1}}}`, DefaultLimits(), true},
		{"wide object", wideObject(3*scanLinearKeys, `"last"`), DefaultLimits(), true},
		{"wide object, nested reuse", wideObject(2*scanLinearKeys, `"in":{"key0":1,"key1":2},"last"`), DefaultLimits(), true},
		{"depth at limit", `[[1]]`, limited(func(l *Limits) { l.MaxDepth = 2 }), true},
		{"string at limit", `"abc"`, limited(func(l *Limits) { l.MaxStringBytes = 3 }), true},
		{"key at limit", `{"abc":1}`, limited(func(l *Limits) { l.MaxStringBytes = 3 }), true},
		{"items at limit", `[1,2]`, limited(func(l *Limits) { l.MaxArrayItems = 2 }), true},
		{"keys at limit", `{"a":1,"b":2}`, limited(func(l *Limits) { l.MaxObjectKeys = 2 }), true},
		{"values at limit", `[1,[2]]`, limited(func(l *Limits) { l.MaxValues = 4 }), true},

		{"empty", ``, DefaultLimits(), false},
		{"only space", ` `, DefaultLimits(), false},
		{"two values", `[] {}`, DefaultLimits(), false},
		{"two scalars", `1 2`, DefaultLimits(), false},
		{"duplicate key", `{"a":1,"a":2}`, DefaultLimits(), false},
		{"duplicate key far apart", wideObject(scanLinearKeys-2, `"key0"`), DefaultLimits(), false},
		{"duplicate key in wide object", wideObject(3*scanLinearKeys, `"key5"`), DefaultLimits(), false},
		{"duplicate key past the linear range", wideObject(3*scanLinearKeys, `"key70"`), DefaultLimits(), false},
		{"escaped key", `{"\u0061":1}`, DefaultLimits(), false},
		{"escaped duplicate key", `{"a":1,"\u0061":2}`, DefaultLimits(), false},
		{"trailing comma in array", `[1,]`, DefaultLimits(), false},
		{"trailing comma in object", `{"a":1,}`, DefaultLimits(), false},
		{"leading comma", `[,1]`, DefaultLimits(), false},
		{"missing comma", `[1 2]`, DefaultLimits(), false},
		{"missing colon", `{"a" 1}`, DefaultLimits(), false},
		{"missing value", `{"a":}`, DefaultLimits(), false},
		{"unquoted key", `{a:1}`, DefaultLimits(), false},
		{"number key", `{1:1}`, DefaultLimits(), false},
		{"wrong closer", `[1}`, DefaultLimits(), false},
		{"wrong closer in object", `{"a":1]`, DefaultLimits(), false},
		{"extra closer", `[]]`, DefaultLimits(), false},
		{"open array", `[1,`, DefaultLimits(), false},
		{"open object", `{"a":1`, DefaultLimits(), false},
		{"open string", `"abc`, DefaultLimits(), false},
		{"leading zero", `01`, DefaultLimits(), false},
		{"plus sign", `+1`, DefaultLimits(), false},
		{"bare minus", `-`, DefaultLimits(), false},
		{"bare fraction", `1.`, DefaultLimits(), false},
		{"bare exponent", `1e`, DefaultLimits(), false},
		{"bare exponent sign", `1e+`, DefaultLimits(), false},
		{"leading point", `.5`, DefaultLimits(), false},
		{"hex number", `0x10`, DefaultLimits(), false},
		{"capital literal", `True`, DefaultLimits(), false},
		{"short literal", `nul`, DefaultLimits(), false},
		{"long literal", `nulll`, DefaultLimits(), false},
		{"control byte in string", "\"a\x1fb\"", DefaultLimits(), false},
		{"raw newline in string", "\"a\nb\"", DefaultLimits(), false},
		{"unknown escape", `"\x41"`, DefaultLimits(), false},
		{"short unicode escape", `"\u12"`, DefaultLimits(), false},
		{"bad unicode escape", `"\u12G4"`, DefaultLimits(), false},
		{"escape at end", `"\`, DefaultLimits(), false},
		{"single quotes", `'a'`, DefaultLimits(), false},
		{"comment", `[1/*x*/]`, DefaultLimits(), false},
		{"byte order mark", "\xef\xbb\xbf[]", DefaultLimits(), false},
		{"form feed as space", "\f[]", DefaultLimits(), false},
		{"depth over limit", `[[[1]]]`, limited(func(l *Limits) { l.MaxDepth = 2 }), false},
		{"string over limit", `"abcd"`, limited(func(l *Limits) { l.MaxStringBytes = 3 }), false},
		{"key over limit", `{"abcd":1}`, limited(func(l *Limits) { l.MaxStringBytes = 3 }), false},
		{"items over limit", `[1,2,3]`, limited(func(l *Limits) { l.MaxArrayItems = 2 }), false},
		{"keys over limit", `{"a":1,"b":2,"c":3}`, limited(func(l *Limits) { l.MaxObjectKeys = 2 }), false},
		{"values over limit", `[1,[2],3]`, limited(func(l *Limits) { l.MaxValues = 4 }), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw := []byte(test.raw)
			checkScanAgainstTokenWalk(t, raw, test.limits)
			if got := scanAccepts(raw, effectiveLimits(test.limits)); got != test.scan {
				t.Fatalf("scanAccepts(%q) = %t, want %t", raw, got, test.scan)
			}
		})
	}
}

// A written string can be longer than its decoded form. The scan then leaves
// the decision to the token walk, which measures the decoded string.
func TestScanLeavesEscapedLengthsToTheTokenWalkV1(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxStringBytes = 3
	raw := []byte(`"\u0061\u0062\u0063"`)
	if scanAccepts(raw, limits) {
		t.Fatal("scan accepted a string whose written form exceeds the limit")
	}
	if err := Validate(raw, limits); err != nil {
		t.Fatalf("Validate rejected a three-byte string: %v", err)
	}
	if err := Validate([]byte(`{"\u0061":1,"b":2}`), DefaultLimits()); err != nil {
		t.Fatalf("Validate rejected distinct keys, one escaped: %v", err)
	}
}

func TestScanAcceptsOrdinaryDocumentsWithoutAllocatingV1(t *testing.T) {
	raw := []byte(`{"name":"main","instrs":[{"op":7,"imm":-1,"text":"a\u003cb","refs":[1,2,3]},` +
		`{"op":9,"flags":{"pure":true,"cold":false,"owner":null}}],"locals":[0.5,1e9]}`)
	limits := DefaultLimits()
	allocations := testing.AllocsPerRun(100, func() {
		if !scanAccepts(raw, limits) {
			t.Fatal("scan declined the document")
		}
	})
	if allocations != 0 {
		t.Fatalf("scan allocates %.0f times per document", allocations)
	}
}

func FuzzScanAcceptsImpliesTokenWalk(f *testing.F) {
	for _, seed := range []string{
		`null`,
		`{"name":"tetra","values":[1,true,null]}`,
		`{"a":1,"a":2}`,
		`{"a":1,"\u0061":2}`,
		`"\ud83d\ude00"`,
		`[] {}`,
		`[1,]`,
		`1e1000`,
		wideObject(scanLinearKeys+2, `"key3"`),
	} {
		f.Add(seed)
	}
	limits := scanTestLimits()
	f.Fuzz(func(t *testing.T, input string) {
		for _, current := range limits {
			checkScanAgainstTokenWalk(t, []byte(input), current)
		}
	})
}

func BenchmarkValidateOrdinaryDocument(b *testing.B) {
	raw := randomDocument(rand.New(rand.NewSource(3)), true)
	for len(raw) < 1<<16 {
		raw = []byte(`[` + string(raw) + `,` + string(raw) + `]`)
	}
	limits := DefaultLimits()
	b.Run("scan", func(b *testing.B) {
		b.SetBytes(int64(len(raw)))
		for round := 0; round < b.N; round++ {
			if err := Validate(raw, limits); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("token walk", func(b *testing.B) {
		b.SetBytes(int64(len(raw)))
		for round := 0; round < b.N; round++ {
			if err := referenceValidateV1(raw, limits); err != nil {
				b.Fatal(err)
			}
		}
	})
}
