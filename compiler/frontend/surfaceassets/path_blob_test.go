package surfaceassets

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestCompileSVGPathBlobCanonicalizesGeometryToFixedPoint(t *testing.T) {
	source := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M1 2h3v4l-3 0z"/></svg>`)
	first, err := CompileSVGPathBlob(source, DefaultSVGPathLimits())
	if err != nil {
		t.Fatalf("CompileSVGPathBlob: %v", err)
	}
	second, err := CompileSVGPathBlob(append([]byte(nil), source...), DefaultSVGPathLimits())
	if err != nil {
		t.Fatalf("CompileSVGPathBlob second pass: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("PathBlob output is not deterministic")
	}

	decoded, err := DecodePathBlob(first)
	if err != nil {
		t.Fatalf("DecodePathBlob: %v", err)
	}
	if decoded.ViewBox != [4]int32{0, 0, 24 * 64, 24 * 64} {
		t.Fatalf("view box = %#v", decoded.ViewBox)
	}
	want := []PathCommand{
		{Op: PathMove, Args: []int32{1 * 64, 2 * 64}},
		{Op: PathLine, Args: []int32{4 * 64, 2 * 64}},
		{Op: PathLine, Args: []int32{4 * 64, 6 * 64}},
		{Op: PathLine, Args: []int32{1 * 64, 6 * 64}},
		{Op: PathClose},
	}
	if len(decoded.Commands) != len(want) {
		t.Fatalf("commands = %#v", decoded.Commands)
	}
	for index := range want {
		if decoded.Commands[index].Op != want[index].Op ||
			!equalInt32s(decoded.Commands[index].Args, want[index].Args) {
			t.Fatalf("command %d = %#v, want %#v", index, decoded.Commands[index], want[index])
		}
	}
}

func TestCompileSVGPathBlobNormalizesNonZeroViewBoxOrigin(t *testing.T) {
	raw, err := CompileSVGPathBlob(
		[]byte(`<svg viewBox="-2 3 4 5"><path d="M-2 3L2 8"/></svg>`),
		DefaultSVGPathLimits(),
	)
	if err != nil {
		t.Fatalf("CompileSVGPathBlob: %v", err)
	}
	decoded, err := DecodePathBlob(raw)
	if err != nil {
		t.Fatalf("DecodePathBlob: %v", err)
	}
	if decoded.ViewBox != [4]int32{0, 0, 4 * 64, 5 * 64} {
		t.Fatalf("normalized viewBox = %#v", decoded.ViewBox)
	}
	want := []PathCommand{
		{Op: PathMove, Args: fixedArgs(0, 0)},
		{Op: PathLine, Args: fixedArgs(4, 5)},
	}
	if len(decoded.Commands) != len(want) {
		t.Fatalf("commands = %#v", decoded.Commands)
	}
	for index := range want {
		if decoded.Commands[index].Op != want[index].Op || !equalInt32s(decoded.Commands[index].Args, want[index].Args) {
			t.Fatalf("command %d = %#v, want %#v", index, decoded.Commands[index], want[index])
		}
	}
}

func TestCompileSVGPathBlobCanonicalizesCurvesAndArcs(t *testing.T) {
	source := []byte(`<svg viewBox="0 0 32 32"><path d="M1 1 C2 2 3 3 4 4 s2 2 3 3 Q8 8 9 9 t2 2 A3 4 45 1 0 20 21z"/></svg>`)
	raw, err := CompileSVGPathBlob(source, DefaultSVGPathLimits())
	if err != nil {
		t.Fatalf("CompileSVGPathBlob: %v", err)
	}
	decoded, err := DecodePathBlob(raw)
	if err != nil {
		t.Fatalf("DecodePathBlob: %v", err)
	}
	wantPrefix := []PathCommand{
		{Op: PathMove, Args: fixedArgs(1, 1)},
		{Op: PathCubic, Args: fixedArgs(2, 2, 3, 3, 4, 4)},
		{Op: PathCubic, Args: fixedArgs(5, 5, 6, 6, 7, 7)},
		{Op: PathQuad, Args: fixedArgs(8, 8, 9, 9)},
		{Op: PathQuad, Args: fixedArgs(10, 10, 11, 11)},
	}
	if len(decoded.Commands) <= len(wantPrefix)+1 {
		t.Fatalf("commands = %#v", decoded.Commands)
	}
	for index := range wantPrefix {
		if decoded.Commands[index].Op != wantPrefix[index].Op || !equalInt32s(decoded.Commands[index].Args, wantPrefix[index].Args) {
			t.Fatalf("command %d = %#v, want %#v", index, decoded.Commands[index], wantPrefix[index])
		}
	}
	for index := len(wantPrefix); index < len(decoded.Commands)-1; index++ {
		if decoded.Commands[index].Op != PathCubic {
			t.Fatalf("arc segment %d = %#v, want canonical cubic", index, decoded.Commands[index])
		}
	}
	lastCurve := decoded.Commands[len(decoded.Commands)-2]
	if !equalInt32s(lastCurve.Args[4:], fixedArgs(20, 21)) || decoded.Commands[len(decoded.Commands)-1].Op != PathClose {
		t.Fatalf("canonical arc tail = %#v", decoded.Commands[len(decoded.Commands)-2:])
	}
}

func fixedArgs(values ...int32) []int32 {
	result := make([]int32, len(values))
	for index, value := range values {
		result[index] = value * 64
	}
	return result
}

func TestCompileSVGPathBlobRejectsRuntimeAndUnboundedFeatures(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{name: "doctype", source: `<!DOCTYPE svg><svg viewBox="0 0 1 1"><path d="M0 0L1 1"/></svg>`},
		{name: "processing instruction", source: `<?xml-stylesheet href="x"?><svg viewBox="0 0 1 1"><path d="M0 0L1 1"/></svg>`},
		{name: "script", source: `<svg viewBox="0 0 1 1"><script>bad()</script><path d="M0 0L1 1"/></svg>`},
		{name: "event handler", source: `<svg viewBox="0 0 1 1"><path onclick="bad()" d="M0 0L1 1"/></svg>`},
		{name: "external reference", source: `<svg viewBox="0 0 1 1"><path href="https://example.invalid/x" d="M0 0L1 1"/></svg>`},
		{name: "style", source: `<svg viewBox="0 0 1 1"><path style="fill:url(https://example.invalid/x)" d="M0 0L1 1"/></svg>`},
		{name: "transform", source: `<svg viewBox="0 0 1 1"><path transform="scale(2)" d="M0 0L1 1"/></svg>`},
		{name: "paint attribute", source: `<svg viewBox="0 0 1 1"><path fill-rule="evenodd" d="M0 0L1 1"/></svg>`},
		{name: "foreign element namespace", source: `<svg xmlns="https://example.invalid/svg" viewBox="0 0 1 1"><path d="M0 0L1 1"/></svg>`},
		{name: "namespaced geometry attribute", source: `<svg xmlns:x="https://example.invalid/x" viewBox="0 0 1 1"><path x:d="M0 0L1 1"/></svg>`},
		{name: "arc flag", source: `<svg viewBox="0 0 10 10"><path d="M0 0A1 1 0 2 0 4 4"/></svg>`},
		{name: "non finite", source: `<svg viewBox="0 0 1e999 1"><path d="M0 0L1 1"/></svg>`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := CompileSVGPathBlob([]byte(test.source), DefaultSVGPathLimits()); err == nil {
				t.Fatalf("CompileSVGPathBlob accepted unsafe %s", test.name)
			}
		})
	}

	limits := DefaultSVGPathLimits()
	limits.MaxCommands = 1
	if _, err := CompileSVGPathBlob([]byte(`<svg viewBox="0 0 2 2"><path d="M0 0L1 1"/></svg>`), limits); err == nil || !strings.Contains(err.Error(), "command limit") {
		t.Fatalf("command limit error = %v", err)
	}
	limits = DefaultSVGPathLimits()
	limits.MaxInputBytes = 8
	if _, err := CompileSVGPathBlob([]byte(`<svg viewBox="0 0 1 1"><path d="M0 0"/></svg>`), limits); err == nil {
		t.Fatal("CompileSVGPathBlob accepted oversized input")
	}
}

func TestDecodePathBlobRejectsNonCanonicalWords(t *testing.T) {
	valid, err := CompileSVGPathBlob(
		[]byte(`<svg viewBox="0 0 4 4"><path d="M0 0L4 4"/></svg>`),
		DefaultSVGPathLimits(),
	)
	if err != nil {
		t.Fatalf("CompileSVGPathBlob: %v", err)
	}
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{name: "non-positive viewbox", mutate: func(raw []byte) { putPathWord(raw, 4, 0) }},
		{name: "unknown op", mutate: func(raw []byte) { putPathWord(raw, pathHeaderWords, 99) }},
		{name: "wrong arity", mutate: func(raw []byte) { putPathWord(raw, pathHeaderWords+1, 1) }},
		{name: "first op is not move", mutate: func(raw []byte) { putPathWord(raw, pathHeaderWords, int32(PathLine)) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mutated := append([]byte(nil), valid...)
			test.mutate(mutated)
			if _, err := DecodePathBlob(mutated); err == nil {
				t.Fatalf("DecodePathBlob accepted non-canonical %s", test.name)
			}
		})
	}

	// Decode remains fail-closed for version-1 PathBlob producers even though
	// the compiler now canonicalizes SVG arcs to cubic segments before encode.
	arc := encodePathBlob(
		[4]int32{0, 0, 4 * 64, 4 * 64},
		[]PathCommand{
			{Op: PathMove, Args: fixedArgs(0, 0)},
			{Op: PathArc, Args: []int32{64, 64, 0, 1, 0, 4 * 64, 4 * 64}},
		},
	)
	putPathWord(arc, pathHeaderWords+2+2+2+3, 2)
	if _, err := DecodePathBlob(arc); err == nil {
		t.Fatal("DecodePathBlob accepted a non-binary arc flag")
	}
}

func putPathWord(raw []byte, index int, value int32) {
	binary.LittleEndian.PutUint32(raw[index*4:index*4+4], uint32(value))
}

func equalInt32s(left, right []int32) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
