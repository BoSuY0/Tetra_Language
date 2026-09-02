package surfacetext

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
	"unsafe"
)

func testTextEditContextV1(document *DocumentV1, monotonicNS uint64) TextEditContextV1 {
	return TextEditContextV1{
		EditorEpoch: 1, PrivacyDescriptorDigest: document.identity.PrivacyDescriptorDigest,
		Script: TextScriptLatinV1, Direction: TextDirectionLTRV1, MonotonicNS: monotonicNS,
	}
}

func TestTextStatusMatchesFrozenABI(t *testing.T) {
	want := []TextStatusV1{
		TextStatusOKV1,
		TextStatusInvalidV1,
		TextStatusInvalidStateV1,
		TextStatusStaleGenerationV1,
		TextStatusProcessLimitV1,
		TextStatusEventOverflowV1,
		TextStatusCanceledV1,
		TextStatusDeadlineV1,
		TextStatusPrivacyDeniedV1,
		TextStatusHostDeadV1,
		TextStatusOSErrorV1,
		TextStatusABIMismatchV1,
		TextStatusCorruptV1,
		TextStatusUnsupportedV1,
		TextStatusBusyV1,
	}
	for value, status := range want {
		if uint32(status) != uint32(value) {
			t.Fatalf("status %s = %d, want %d", status, status, value)
		}
	}
}

func TestTransactionScratchExactWorstCase(t *testing.T) {
	if TextTransactionScratchWorstCaseV1 != 6_744_334 {
		t.Fatalf("scratch worst case = %d", TextTransactionScratchWorstCaseV1)
	}
	if got := textScratchChargeV1(
		TextDocumentUTF8LimitV1, TextDocumentGraphemeLimitV1,
	); got != TextTransactionScratchWorstCaseV1 {
		t.Fatalf("scratch charge = %d, want %d", got, TextTransactionScratchWorstCaseV1)
	}
	if TextTransactionScratchWorstCaseV1 > TextChargeClassCapBytesV1(TextChargeTransactionScratchV1) {
		t.Fatal("scratch worst case exceeds the class cap")
	}
}

func TestTransactionScratchUsesExactBoundedRecordWidths(t *testing.T) {
	var atom textAtomV1
	if got := unsafe.Sizeof(atom); got != 2 {
		t.Fatalf("grapheme scratch record width = %d, want 2", got)
	}
	var scalar textScalarV1
	if got := unsafe.Sizeof(scalar); got != 8 {
		t.Fatalf("paragraph scalar scratch record width = %d, want 8", got)
	}
}

func TestTransactionScratchChargesWorstParagraphScalarDensity(t *testing.T) {
	const graphemes = TextParagraphUTF8LimitV1 / TextGraphemeUTF8LimitV1
	want := graphemes*2 + (graphemes+1)*2 +
		TextParagraphUTF8LimitV1*8 + TextParagraphUTF8LimitV1 +
		TextParagraphUTF8LimitV1 + 16_388 + 16_388 + 8_194 +
		8_194 + 8_192 + 65_536
	if got := textScratchChargeV1(TextParagraphUTF8LimitV1, graphemes); got != want {
		t.Fatalf("dense paragraph scratch charge = %d, want %d", got, want)
	}
}

func TestTextIngressRejectsForbiddenScalarsAndSegmentsExtendedClusters(t *testing.T) {
	for name, data := range map[string][]byte{
		"nul":          {0},
		"control":      {1},
		"noncharacter": []byte("\ufdd0"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := segmentTextV1(data); err == nil {
				t.Fatal("forbidden scalar was accepted")
			}
		})
	}
	for name, data := range map[string][]byte{
		"emoji ZWJ":       []byte("\U0001f469\u200d\U0001f4bb"),
		"regional pair":   []byte("\U0001f1fa\U0001f1e6"),
		"combining mark":  []byte("a\u0301"),
		"Hangul syllable": []byte("\u1100\u1161\u11a8"),
	} {
		t.Run(name, func(t *testing.T) {
			atoms, metrics, err := segmentTextV1(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(atoms) != 1 || metrics.Graphemes != 1 {
				t.Fatalf("atoms=%d graphemes=%d", len(atoms), metrics.Graphemes)
			}
		})
	}
}

func TestDocumentUsesUnicode17IndicConjunctBoundary(t *testing.T) {
	atoms, metrics, err := segmentTextV1([]byte("\u0915\u094d\u0924"))
	if err != nil {
		t.Fatal(err)
	}
	if len(atoms) != 1 || metrics.Graphemes != 1 {
		t.Fatalf("Unicode 17 Indic conjunct atoms=%d metrics=%+v, want one grapheme", len(atoms), metrics)
	}
}

func TestDocumentUnicode17GraphemeBreakConformance(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "tools", "unicodegen", "testdata", "17.0.0",
		"GraphemeBreakTest.txt",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cases := 0
	for lineNumber, rawLine := range strings.Split(string(raw), "\n") {
		line := strings.TrimSpace(strings.SplitN(rawLine, "#", 2)[0])
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 || len(fields)%2 == 0 || fields[0] != "÷" || fields[len(fields)-1] != "÷" {
			t.Fatalf("line %d malformed: %q", lineNumber+1, line)
		}
		data := make([]byte, 0, len(fields)*2)
		breaks := []int{0}
		allowed := true
		for index := 1; index < len(fields); index += 2 {
			codepoint, parseErr := strconv.ParseInt(fields[index], 16, 32)
			if parseErr != nil {
				t.Fatalf("line %d codepoint %q: %v", lineNumber+1, fields[index], parseErr)
			}
			value := rune(codepoint)
			if !textScalarAllowedV1(value) {
				allowed = false
			}
			data = utf8.AppendRune(data, value)
			marker := fields[index+1]
			if marker == "÷" {
				breaks = append(breaks, len(data))
			} else if marker != "×" {
				t.Fatalf("line %d marker %q", lineNumber+1, marker)
			}
		}
		if !allowed {
			continue
		}
		atoms, _, segmentErr := segmentTextV1(data)
		if segmentErr != nil {
			t.Fatalf("line %d: %v", lineNumber+1, segmentErr)
		}
		if len(atoms) != len(breaks)-1 {
			t.Fatalf("line %d atoms=%d want=%d: %q", lineNumber+1, len(atoms), len(breaks)-1, line)
		}
		atomStart := 0
		for index, atomBytes := range atoms {
			atomEnd := atomStart + int(atomBytes)
			if atomStart != breaks[index] || atomEnd != breaks[index+1] {
				t.Fatalf(
					"line %d atom[%d]=[%d,%d) want=[%d,%d): %q",
					lineNumber+1, index, atomStart, atomEnd,
					breaks[index], breaks[index+1], line,
				)
			}
			atomStart = atomEnd
		}
		cases++
	}
	if cases < 500 {
		t.Fatalf("allowed Unicode 17 conformance cases = %d, want at least 500", cases)
	}
}

func TestRopeMillionAtomsUsesBoundedCanonicalState(t *testing.T) {
	atoms := make([]uint16, TextDocumentGraphemeLimitV1)
	for index := range atoms {
		atoms[index] = 1
	}
	ranges, err := PackGraphemeAtomsV1(atoms, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(ranges) != 245 || ranges[0].Bytes != 4096 || ranges[len(ranges)-1].Bytes != 576 {
		t.Fatalf(
			"million-atom partition count=%d first=%d last=%d",
			len(ranges), ranges[0].Bytes, ranges[len(ranges)-1].Bytes,
		)
	}
	if ranges[len(ranges)-1].EndAtom != int(TextDocumentGraphemeLimitV1) ||
		math.MaxUint16 < TextLeafPayloadBytesV1 {
		t.Fatal("million-atom reconstruction drift")
	}
}

type testTextMemoryV1 struct {
	mu              sync.Mutex
	nextToken       uint64
	allocations     map[uint64]testTextAllocationV1
	live            uint64
	callCount       int
	failCall        int
	allocationCount int
	failAllocation  int
	failDropCount   int
	wrongOwnerCall  int
	identities      []TextDomainIdentityV1
	observeToken    uint64
	observedControl []uint64
	corruptBytes    uint64
	corruptOffset   int
	corruptCount    int
	corruptSkip     int
}

type testTextAllocationV1 struct {
	storage   []byte
	offset    int
	requested uint64
}

func newTestTextMemoryV1() *testTextMemoryV1 {
	return &testTextMemoryV1{nextToken: 1, allocations: make(map[uint64]testTextAllocationV1)}
}

func (memory *testTextMemoryV1) AllocateSurfaceTextV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
	requested uint64,
	alignment uint64,
) (uint64, uint64, uint64, error) {
	memory.mu.Lock()
	defer memory.mu.Unlock()
	memory.callCount++
	memory.allocationCount++
	identity := TextDomainIdentityV1{
		Ordinal: ordinal, OwnerHandle: ownerHandle, OwnerGeneration: ownerGeneration,
		RootGeneration: rootGeneration, PrivacyDescriptorDigest: privacyDigest,
	}
	memory.identities = append(memory.identities, identity)
	if memory.failCall == memory.callCount ||
		memory.failAllocation == memory.allocationCount {
		return 0, 0, 0, ErrTextMemoryLimitV1
	}
	if memory.wrongOwnerCall == memory.callCount {
		return 0, 0, 0, ErrTextMemoryPairV1
	}
	if requested == 0 || alignment == 0 || alignment&(alignment-1) != 0 {
		return 0, 0, 0, ErrTextMemoryPairV1
	}
	storage := make([]byte, requested+alignment)
	base := uintptr(unsafe.Pointer(&storage[0]))
	pointer := uint64((base + uintptr(alignment) - 1) & ^(uintptr(alignment) - 1))
	offset := int(pointer - uint64(base))
	token := memory.nextToken
	memory.nextToken++
	memory.allocations[token] = testTextAllocationV1{
		storage: storage, offset: offset, requested: requested,
	}
	memory.live += requested
	return pointer, token, requested, nil
}

func (memory *testTextMemoryV1) DropSurfaceTextV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
	pointer uint64,
	token uint64,
	requested uint64,
) error {
	memory.mu.Lock()
	defer memory.mu.Unlock()
	memory.callCount++
	identity := TextDomainIdentityV1{
		Ordinal: ordinal, OwnerHandle: ownerHandle, OwnerGeneration: ownerGeneration,
		RootGeneration: rootGeneration, PrivacyDescriptorDigest: privacyDigest,
	}
	memory.identities = append(memory.identities, identity)
	allocation, ok := memory.allocations[token]
	if !ok || pointer == 0 || requested > memory.live {
		return ErrTextMemoryPairV1
	}
	for _, value := range allocation.storage {
		if value != 0 {
			return ErrTextMemoryScrubV1
		}
	}
	if memory.failDropCount > 0 {
		memory.failDropCount--
		return ErrTextMemoryScrubV1
	}
	delete(memory.allocations, token)
	memory.live -= requested
	return nil
}

func (memory *testTextMemoryV1) WithSurfaceTextBytesV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
	pointer uint64,
	token uint64,
	requested uint64,
	use func([]byte) error,
) error {
	memory.mu.Lock()
	defer memory.mu.Unlock()
	memory.callCount++
	memory.identities = append(memory.identities, TextDomainIdentityV1{
		Ordinal: ordinal, OwnerHandle: ownerHandle, OwnerGeneration: ownerGeneration,
		RootGeneration: rootGeneration, PrivacyDescriptorDigest: privacyDigest,
	})
	allocation, ok := memory.allocations[token]
	if !ok || pointer == 0 || requested != allocation.requested || use == nil {
		return ErrTextMemoryPairV1
	}
	end := allocation.offset + int(requested)
	if allocation.offset < 0 || end > len(allocation.storage) {
		return ErrTextMemoryPairV1
	}
	block := allocation.storage[allocation.offset:end]
	err := use(block)
	if err == nil && requested == memory.corruptBytes && memory.corruptCount > 0 &&
		memory.corruptOffset >= 0 && memory.corruptOffset < len(block) {
		if memory.corruptSkip > 0 {
			memory.corruptSkip--
		} else {
			block[memory.corruptOffset] ^= 0xff
			memory.corruptCount--
		}
	}
	if err == nil && token == memory.observeToken && len(block) >= 16 {
		memory.observedControl = append(
			memory.observedControl, binary.LittleEndian.Uint64(block[8:16]),
		)
	}
	return err
}

func (memory *testTextMemoryV1) SurfaceTextLiveLogicalBytesV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
) (uint64, error) {
	memory.mu.Lock()
	defer memory.mu.Unlock()
	memory.callCount++
	memory.identities = append(memory.identities, TextDomainIdentityV1{
		Ordinal: ordinal, OwnerHandle: ownerHandle, OwnerGeneration: ownerGeneration,
		RootGeneration: rootGeneration, PrivacyDescriptorDigest: privacyDigest,
	})
	return memory.live, nil
}

func testTextIdentityV1() TextDomainIdentityV1 {
	return TextDomainIdentityV1{
		Ordinal: 2, OwnerHandle: 3, OwnerGeneration: 1, RootGeneration: 1,
		PrivacyDescriptorDigest: sha256.Sum256([]byte("private test identity")),
	}
}

func testTextDocumentConfigV1() TextDocumentConfigV1 {
	return TextDocumentConfigV1{
		WindowHandle: 1, SemanticID: 1, InitialMonotonicNS: 1,
	}
}

func TestRopeCanonicalPartitionMatchesQuadraticRecurrence(t *testing.T) {
	random := rand.New(rand.NewSource(0x760b))
	for count := 1; count <= 256; count++ {
		for iteration := 0; iteration < 32; iteration++ {
			atoms := make([]uint16, count)
			for index := range atoms {
				atoms[index] = uint16(1 + random.Intn(TextLeafPayloadBytesV1))
			}
			got, err := PackGraphemeAtomsV1(atoms, true, true)
			want, wantErr := packGraphemeAtomsQuadraticV1(atoms, true, true)
			if (err != nil) != (wantErr != nil) {
				t.Fatalf("count=%d iteration=%d error=%v want=%v", count, iteration, err, wantErr)
			}
			if err == nil && !equalLeafRangesV1(got, want) {
				t.Fatalf("count=%d iteration=%d partition=%v want=%v", count, iteration, got, want)
			}
		}
	}
}

func TestRopeExactLeafBoundariesAndLargeSingleton(t *testing.T) {
	for _, test := range []struct {
		name  string
		atoms []uint16
		want  []TextLeafRangeV1
	}{
		{name: "zero document", want: []TextLeafRangeV1{{StartAtom: 0, EndAtom: 0, Bytes: 0}}},
		{
			name: "2047 global edge", atoms: []uint16{2047},
			want: []TextLeafRangeV1{{StartAtom: 0, EndAtom: 1, Bytes: 2047}},
		},
		{
			name: "2048 exact", atoms: []uint16{2048},
			want: []TextLeafRangeV1{{StartAtom: 0, EndAtom: 1, Bytes: 2048}},
		},
		{
			name: "4095 exact", atoms: []uint16{4095},
			want: []TextLeafRangeV1{{StartAtom: 0, EndAtom: 1, Bytes: 4095}},
		},
		{
			name: "4096 singleton", atoms: []uint16{4096},
			want: []TextLeafRangeV1{{StartAtom: 0, EndAtom: 1, Bytes: 4096}},
		},
		{
			name: "greatest predecessor tie", atoms: []uint16{1024, 1024, 1024, 1024, 1024},
			want: []TextLeafRangeV1{
				{StartAtom: 0, EndAtom: 4, Bytes: 4096},
				{StartAtom: 4, EndAtom: 5, Bytes: 1024},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := PackGraphemeAtomsV1(test.atoms, true, true)
			if err != nil {
				t.Fatal(err)
			}
			if !equalLeafRangesV1(got, test.want) {
				t.Fatalf("partition = %v, want %v", got, test.want)
			}
		})
	}
	if _, err := PackGraphemeAtomsV1([]uint16{4097}, true, true); err != ErrTextGraphemeLimitV1 {
		t.Fatalf("4097-byte atom error = %v", err)
	}
}

func TestAffectedParagraphSpanUsesLFRightBias(t *testing.T) {
	content := []byte("aa\nbb\ncc")
	for _, test := range []struct {
		name       string
		start, end uint64
		wantStart  uint64
		wantEnd    uint64
	}{
		{name: "insert after LF", start: 3, end: 3, wantStart: 3, wantEnd: 6},
		{name: "remove LF", start: 2, end: 3, wantStart: 0, wantEnd: 6},
		{name: "selection ends after LF", start: 0, end: 3, wantStart: 0, wantEnd: 6},
		{name: "document end", start: 6, end: 8, wantStart: 6, wantEnd: 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			start, end, err := textAffectedParagraphSpanV1(content, test.start, test.end)
			if err != nil || start != test.wantStart || end != test.wantEnd {
				t.Fatalf("span = [%d,%d) error=%v, want [%d,%d)", start, end, err, test.wantStart, test.wantEnd)
			}
		})
	}
}

func TestRopeEditGoldenByteBoundariesAndCRLFNormalization(t *testing.T) {
	for _, offset := range []int{0, 2_047, 2_048, 4_095, 4_096} {
		t.Run(strconv.Itoa(offset), func(t *testing.T) {
			governor := NewTextGovernorV1()
			memory := newTestTextMemoryV1()
			content := bytes.Repeat([]byte("a"), 5_000)
			document, status := NewDocumentV1(
				testTextIdentityV1(), governor, memory, content,
				testTextDocumentConfigV1(),
			)
			if status != TextStatusOKV1 {
				t.Fatalf("new document = %s", status)
			}
			after, status := document.ReplaceV1(
				uint64(offset), uint64(offset), []byte("b"),
				TextHistoryReplaceV1, testTextEditContextV1(document, 2),
			)
			if status != TextStatusOKV1 {
				t.Fatalf("boundary insertion = %s", status)
			}
			want := append([]byte(nil), content[:offset]...)
			want = append(want, 'b')
			want = append(want, content[offset:]...)
			if got := document.BytesV1(); !bytes.Equal(got, want) ||
				after.Selection.Anchor.ByteOffset != uint64(offset+1) {
				t.Fatalf("boundary insertion bytes or caret mismatch at %d", offset)
			}
			if status = document.CloseV1(); status != TextStatusOKV1 {
				t.Fatalf("close = %s", status)
			}
		})
	}
	document, status := NewDocumentV1(
		testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
		[]byte("a\nb"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new CRLF document = %s", status)
	}
	if _, status = document.ReplaceV1(
		1, 2, []byte("\r\n"), TextHistoryReplaceV1,
		testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 || string(document.BytesV1()) != "a\nb" {
		t.Fatalf("CRLF normalization status=%s bytes=%q", status, document.BytesV1())
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close CRLF document = %s", status)
	}
}

func TestDocumentLimitsExactBoundaryAndPlusOne(t *testing.T) {
	metrics := TextMetricsV1{
		UTF8Bytes:             TextDocumentUTF8LimitV1,
		Scalars:               TextDocumentScalarLimitV1,
		Graphemes:             TextDocumentGraphemeLimitV1,
		HardLines:             TextDocumentHardLineLimitV1,
		Paragraphs:            TextDocumentHardLineLimitV1 + 1,
		MaxParagraphUTF8Bytes: TextParagraphUTF8LimitV1,
		MaxGraphemeUTF8Bytes:  TextGraphemeUTF8LimitV1,
	}
	if err := ValidateTextMetricsV1(metrics); err != nil {
		t.Fatalf("exact metrics rejected: %v", err)
	}
	for name, mutate := range map[string]func(*TextMetricsV1){
		"bytes":          func(value *TextMetricsV1) { value.UTF8Bytes++ },
		"scalars":        func(value *TextMetricsV1) { value.Scalars++ },
		"graphemes":      func(value *TextMetricsV1) { value.Graphemes++ },
		"hard lines":     func(value *TextMetricsV1) { value.HardLines++ },
		"paragraph":      func(value *TextMetricsV1) { value.MaxParagraphUTF8Bytes++ },
		"grapheme bytes": func(value *TextMetricsV1) { value.MaxGraphemeUTF8Bytes++ },
	} {
		t.Run(name, func(t *testing.T) {
			value := metrics
			mutate(&value)
			if err := ValidateTextMetricsV1(value); err == nil {
				t.Fatal("plus-one metrics accepted")
			}
		})
	}
}

func TestDocumentIngressExactStorageBoundariesAndPlusOne(t *testing.T) {
	newDocument := func(content []byte) (*DocumentV1, TextStatusV1) {
		return NewDocumentV1(
			testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
			content, testTextDocumentConfigV1(),
		)
	}
	closeDocument := func(document *DocumentV1) {
		t.Helper()
		if status := document.CloseV1(); status != TextStatusOKV1 {
			t.Fatalf("close document = %s", status)
		}
	}

	exactDocument := make([]byte, 0, TextDocumentUTF8LimitV1)
	for index := 0; index < 3; index++ {
		exactDocument = append(exactDocument, bytes.Repeat([]byte("a"), 249_999)...)
		exactDocument = append(exactDocument, '\n')
	}
	exactDocument = append(exactDocument, bytes.Repeat([]byte("a"), 250_000)...)
	document, status := newDocument(exactDocument)
	if status != TextStatusOKV1 {
		t.Fatalf("exact document limit = %s", status)
	}
	if got := document.SnapshotV1().Metrics; got.UTF8Bytes != TextDocumentUTF8LimitV1 ||
		got.Scalars != TextDocumentScalarLimitV1 ||
		got.Graphemes != TextDocumentGraphemeLimitV1 {
		t.Fatalf("exact document metrics = %+v", got)
	}
	closeDocument(document)
	if _, status = newDocument(append(exactDocument, 'a')); status != TextStatusProcessLimitV1 {
		t.Fatalf("document limit plus one = %s", status)
	}

	document, status = newDocument(bytes.Repeat([]byte("a"), int(TextParagraphUTF8LimitV1)))
	if status != TextStatusOKV1 {
		t.Fatalf("exact paragraph limit = %s", status)
	}
	closeDocument(document)
	if _, status = newDocument(
		bytes.Repeat([]byte("a"), int(TextParagraphUTF8LimitV1+1)),
	); status != TextStatusProcessLimitV1 {
		t.Fatalf("paragraph limit plus one = %s", status)
	}

	document, status = newDocument(bytes.Repeat([]byte("\n"), int(TextDocumentHardLineLimitV1)))
	if status != TextStatusOKV1 {
		t.Fatalf("exact hard-line limit = %s", status)
	}
	closeDocument(document)
	if _, status = newDocument(
		bytes.Repeat([]byte("\n"), int(TextDocumentHardLineLimitV1+1)),
	); status != TextStatusProcessLimitV1 {
		t.Fatalf("hard-line limit plus one = %s", status)
	}

	combining := strings.Repeat("\u20d0", 1_365)
	document, status = newDocument([]byte("a" + combining))
	if status != TextStatusOKV1 {
		t.Fatalf("exact grapheme-byte limit = %s", status)
	}
	if got := document.SnapshotV1().Metrics; got.Graphemes != 1 ||
		got.MaxGraphemeUTF8Bytes != TextGraphemeUTF8LimitV1 {
		t.Fatalf("exact grapheme metrics = %+v", got)
	}
	closeDocument(document)
	if _, status = newDocument([]byte("\u00e9" + combining)); status != TextStatusProcessLimitV1 {
		t.Fatalf("grapheme-byte limit plus one = %s", status)
	}
}

func TestRopeRecordAndHistoryStorageBoundariesAndPlusOne(t *testing.T) {
	nodes, edges, err := textRopeRecordCountsV1(TextLeafCountLimitV1)
	if err != nil {
		t.Fatalf("exact leaf limit = %v", err)
	}
	if nodes > TextRopeNodeCountLimitV1 || edges > TextRopeEdgeCountLimitV1 {
		t.Fatalf("exact leaf limit counts nodes=%d edges=%d", nodes, edges)
	}
	if _, _, err = textRopeRecordCountsV1(
		TextLeafCountLimitV1 + 1,
	); !errors.Is(err, ErrTextRopeLimitV1) {
		t.Fatalf("leaf limit plus one error = %v", err)
	}

	history := newTextHistoryV1(TextHistoryEntryLimitV1, TextHistoryEditorPayloadLimitV1)
	if err = history.pushUndoV1(textHistoryEntryV1{
		GroupID: 1, InsertedBytes: TextHistoryEditorPayloadLimitV1,
	}); err != nil {
		t.Fatalf("exact history payload limit = %v", err)
	}
	before := history
	before.undo = append([]textHistoryEntryV1(nil), history.undo...)
	before.redo = append([]textHistoryEntryV1(nil), history.redo...)
	if err = history.pushUndoV1(textHistoryEntryV1{
		GroupID: 2, InsertedBytes: TextHistoryEditorPayloadLimitV1 + 1,
	}); !errors.Is(err, ErrTextHistoryLimitV1) {
		t.Fatalf("history payload limit plus one error = %v", err)
	}
	if !reflect.DeepEqual(history, before) {
		t.Fatalf("rejected history payload mutated state: before=%+v after=%+v", before, history)
	}
}

func TestDocumentDigestUsesFrozenPreimageAndExcludesTreeShape(t *testing.T) {
	privacy := sha256.Sum256([]byte("privacy"))
	profile := TextProfileDigestV1()
	content := []byte("a\nПривіт")
	got := TextDocumentContentDigestV1(3, profile, privacy, content)
	var preimage bytes.Buffer
	preimage.WriteString("tetra.text.document-content.v1\x00")
	if err := binary.Write(&preimage, binary.LittleEndian, uint32(3)); err != nil {
		t.Fatal(err)
	}
	preimage.Write(profile[:])
	preimage.Write(privacy[:])
	if err := binary.Write(&preimage, binary.LittleEndian, uint64(len(content))); err != nil {
		t.Fatal(err)
	}
	preimage.Write(content)
	want := sha256.Sum256(preimage.Bytes())
	if got != want {
		t.Fatalf("content digest = %x, want %x", got, want)
	}
}

func TestLegacyFlatBufferImportIsOneTimeCopiedAndBoundaryExact(t *testing.T) {
	legacy := TextLegacyFlatBufferV1{
		Bytes: []byte("a\r\nb"), CaretByte: 3,
	}
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := ImportLegacyFlatBufferV1(
		testTextIdentityV1(), governor, memory, &legacy, testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 || document == nil || !legacy.ImportedV1() {
		t.Fatalf("legacy import status=%s imported=%t", status, legacy.ImportedV1())
	}
	if got := string(document.BytesV1()); got != "a\nb" {
		t.Fatalf("normalized imported bytes = %q", got)
	}
	selection := document.SnapshotV1().Selection
	if selection.Anchor.ByteOffset != 2 || selection.Anchor.GraphemeOrdinal != 2 ||
		selection.Anchor != selection.Focus {
		t.Fatalf("mapped legacy caret = %+v", selection)
	}
	legacy.Bytes[0] = 'z'
	if got := string(document.BytesV1()); got != "a\nb" {
		t.Fatalf("document shared caller legacy storage: %q", got)
	}
	if duplicate, duplicateStatus := ImportLegacyFlatBufferV1(
		testTextIdentityV1(), governor, memory, &legacy, testTextDocumentConfigV1(),
	); duplicateStatus != TextStatusStaleGenerationV1 || duplicate != nil {
		t.Fatalf("duplicate import document=%v status=%s", duplicate, duplicateStatus)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}

	for name, invalid := range map[string]TextLegacyFlatBufferV1{
		"composition":       {Bytes: []byte("abc"), CaretByte: 1, CompositionActive: true},
		"interior grapheme": {Bytes: []byte("a\u0301"), CaretByte: 1},
		"inside CRLF":       {Bytes: []byte("a\r\nb"), CaretByte: 2},
	} {
		t.Run(name, func(t *testing.T) {
			candidate := invalid
			if got, gotStatus := ImportLegacyFlatBufferV1(
				testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
				&candidate, testTextDocumentConfigV1(),
			); gotStatus != TextStatusInvalidV1 || got != nil || candidate.ImportedV1() {
				t.Fatalf(
					"invalid import document=%v status=%s imported=%t",
					got, gotStatus, candidate.ImportedV1(),
				)
			}
		})
	}
}

func TestDocumentTransactionPublishesOnceAndRollbackIsIdentical(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("alpha\nbeta"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() {
		if status := document.CloseV1(); status != TextStatusOKV1 {
			t.Fatalf("close = %s", status)
		}
	}()
	before := document.SnapshotV1()
	beforeBytes := document.BytesV1()
	document.InjectFaultV1(TextFaultBeforePublicationV1)
	if _, status := document.ReplaceV1(
		1, 4, []byte("XYZ"), TextHistoryReplaceV1, testTextEditContextV1(document, 10),
	); status == TextStatusOKV1 {
		t.Fatal("injected prepublication failure committed")
	}
	afterFailure := document.SnapshotV1()
	if afterFailure != before || !bytes.Equal(document.BytesV1(), beforeBytes) {
		t.Fatalf("rollback changed state: before=%+v after=%+v", before, afterFailure)
	}
	document.InjectFaultV1(TextFaultNoneV1)
	after, status := document.ReplaceV1(
		1, 4, []byte("XYZ"), TextHistoryReplaceV1, testTextEditContextV1(document, 11),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	if after.DocumentGeneration != before.DocumentGeneration+1 ||
		after.SnapshotGeneration != before.SnapshotGeneration+1 ||
		after.PublicationHandle == before.PublicationHandle {
		t.Fatalf("publication did not advance exactly once: before=%+v after=%+v", before, after)
	}
	if got := string(document.BytesV1()); got != "aXYZa\nbeta" {
		t.Fatalf("document bytes = %q", got)
	}
}

func TestDocumentPublicationTransitionsThroughPhysicalPublishingState(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("ab"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	oldEpoch := textDocumentControlEpochV1(document.control.Load())
	memory.mu.Lock()
	memory.observeToken = document.header.token
	memory.observedControl = nil
	memory.mu.Unlock()
	if _, status = document.ReplaceV1(
		1, 1, []byte("x"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	memory.mu.Lock()
	observed := append([]uint64(nil), memory.observedControl...)
	memory.mu.Unlock()
	states := make([]uint64, 0, len(observed))
	for _, control := range observed {
		state := control & 0xff
		if len(states) == 0 || states[len(states)-1] != state {
			states = append(states, state)
		}
		if textDocumentControlEpochV1(control) != oldEpoch+1 {
			t.Fatalf(
				"publication control epoch = %d, want %d",
				textDocumentControlEpochV1(control), oldEpoch+1,
			)
		}
	}
	want := []uint64{4, textDocumentReadyStateV1}
	if !reflect.DeepEqual(states, want) {
		t.Fatalf(
			"physical publication states = %v, want %v (raw=%#v)",
			states, want, observed,
		)
	}
}

func TestPrepublicationScrubFailureFailsStopWithoutCreditRelease(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("ab"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	beforeBytes := document.BytesV1()
	beforeCharge := governor.SnapshotV1().ProcessBytes
	memory.mu.Lock()
	memory.failDropCount = 1
	memory.mu.Unlock()
	document.InjectFaultV1(TextFaultBeforePublicationV1)
	after, status := document.ReplaceV1(
		1, 1, []byte("x"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	)
	if status != TextStatusCorruptV1 {
		t.Fatalf("replace with scrub failure = %s, want CORRUPT", status)
	}
	if !document.corrupt || after != before ||
		!bytes.Equal(document.BytesV1(), beforeBytes) {
		t.Fatalf("scrub fail-stop mutated publication: before=%+v after=%+v", before, after)
	}
	snapshot := governor.SnapshotV1()
	domain := snapshot.Domains[document.identity.Ordinal]
	if domain.Admission || snapshot.ProcessBytes <= beforeCharge {
		t.Fatalf(
			"scrub fail-stop admission=%t process=%d before=%d",
			domain.Admission, snapshot.ProcessBytes, beforeCharge,
		)
	}
}

func TestCorruptPublishedAggregateRejectsBeforePublication(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("ab"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	beforeBytes := document.BytesV1()
	memory.mu.Lock()
	memory.corruptBytes = TextPublishedGenerationBytesV1
	memory.corruptOffset = 328
	memory.corruptCount = 1
	memory.mu.Unlock()
	after, status := document.ReplaceV1(
		1, 1, []byte("x"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	)
	if status != TextStatusCorruptV1 {
		t.Fatalf("replace with corrupt aggregate = %s, want CORRUPT", status)
	}
	if !document.corrupt || after != before ||
		!bytes.Equal(document.BytesV1(), beforeBytes) {
		t.Fatalf("corrupt aggregate mutated publication: before=%+v after=%+v", before, after)
	}
	if governor.SnapshotV1().Domains[document.identity.Ordinal].Admission {
		t.Fatal("corrupt aggregate did not close domain admission")
	}
}

func TestCorruptStagedRopeRejectsBeforePublication(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("ab"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	beforeBytes := memory.blockV1(t, document.root.leaves[0].allocation)
	memory.mu.Lock()
	memory.corruptBytes = TextChunkBytesV1
	memory.corruptOffset = textChunkPayloadOffsetV1
	memory.corruptCount = 1
	memory.corruptSkip = 1
	memory.mu.Unlock()
	after, status := document.ReplaceV1(
		1, 1, []byte("x"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	)
	if status != TextStatusCorruptV1 {
		t.Fatalf("replace with corrupt staged rope = %s, want CORRUPT", status)
	}
	if !document.corrupt || after != before ||
		!bytes.Equal(
			memory.blockV1(t, document.root.leaves[0].allocation),
			beforeBytes,
		) {
		t.Fatalf("corrupt staged rope mutated publication: before=%+v after=%+v", before, after)
	}
	if governor.SnapshotV1().Domains[document.identity.Ordinal].Admission {
		t.Fatal("staged rope corruption did not close domain admission")
	}
}

func TestCorruptStagedHistoryRejectsBeforePublication(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("ab"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	beforeBytes := document.BytesV1()
	memory.mu.Lock()
	memory.corruptBytes = TextHistoryEntryBytesV1
	memory.corruptOffset = 184
	memory.corruptCount = 1
	memory.mu.Unlock()
	after, status := document.ReplaceV1(
		1, 1, []byte("x"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	)
	if status != TextStatusCorruptV1 {
		t.Fatalf("replace with corrupt staged history = %s, want CORRUPT", status)
	}
	if !document.corrupt || after != before ||
		!bytes.Equal(document.BytesV1(), beforeBytes) {
		t.Fatalf("corrupt staged history mutated publication: before=%+v after=%+v", before, after)
	}
	if governor.SnapshotV1().Domains[document.identity.Ordinal].Admission {
		t.Fatal("staged history corruption did not close domain admission")
	}
}

func TestSnapshotClaimValidatesPublishedAggregateBeforeSlot(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("snapshot"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	if err := document.withAllocationBytesV1(
		document.root.published,
		func(block []byte) error {
			block[328] ^= 0xff
			return nil
		},
	); err != nil {
		t.Fatalf("corrupt published aggregate: %v", err)
	}
	if _, status = document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	); status != TextStatusCorruptV1 {
		t.Fatalf("claim after aggregate corruption = %s, want CORRUPT", status)
	}
	registry := memory.blockV1(t, document.currentReaders.allocation)
	if got := textReaderStateV1(
		uint8(binary.LittleEndian.Uint64(
			registry[TextSnapshotLeaseBytesV1 : TextSnapshotLeaseBytesV1+8],
		)),
	); got != textReaderFreeV1 {
		t.Fatalf("reader slot changed before aggregate validation: %d", got)
	}
	if !document.corrupt ||
		governor.SnapshotV1().Domains[document.identity.Ordinal].Admission {
		t.Fatal("aggregate corruption did not fail-stop document")
	}
}

func TestSnapshotClaimValidatesPhysicalDocumentHeaderBeforeSlot(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("snapshot"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	if err := document.withAllocationBytesV1(
		document.header,
		func(block []byte) error {
			binary.LittleEndian.PutUint64(
				block[40:48],
				binary.LittleEndian.Uint64(block[40:48])+1,
			)
			return nil
		},
	); err != nil {
		t.Fatalf("corrupt physical document header: %v", err)
	}
	if _, status = document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	); status != TextStatusCorruptV1 {
		t.Fatalf("claim after header corruption = %s, want CORRUPT", status)
	}
	registry := memory.blockV1(t, document.currentReaders.allocation)
	if got := textReaderStateV1(
		uint8(binary.LittleEndian.Uint64(
			registry[TextSnapshotLeaseBytesV1 : TextSnapshotLeaseBytesV1+8],
		)),
	); got != textReaderFreeV1 {
		t.Fatalf("reader slot changed before header validation: %d", got)
	}
	if !document.corrupt ||
		governor.SnapshotV1().Domains[document.identity.Ordinal].Admission {
		t.Fatal("header corruption did not fail-stop document")
	}
}

func TestSnapshotReadRejectsCorruptLeafPayload(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("snapshot"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	lease, status := document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	)
	if status != TextStatusOKV1 {
		t.Fatalf("claim = %s", status)
	}
	if err := document.withAllocationBytesV1(
		document.root.leaves[0].allocation,
		func(block []byte) error {
			block[textChunkPayloadOffsetV1] ^= 0xff
			return nil
		},
	); err != nil {
		t.Fatalf("corrupt leaf payload: %v", err)
	}
	payload, readStatus := document.ReadSnapshotBytesV1(lease)
	if readStatus != TextStatusCorruptV1 || payload != nil {
		t.Fatalf(
			"read after leaf corruption status=%s payload=%x, want CORRUPT and nil",
			readStatus, payload,
		)
	}
	if !document.corrupt ||
		governor.SnapshotV1().Domains[document.identity.Ordinal].Admission {
		t.Fatal("leaf corruption did not fail-stop document")
	}
}

func TestEmptyDocumentSnapshotAndFirstInsertionRemainValid(t *testing.T) {
	document, status := NewDocumentV1(
		testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
		nil, testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new empty document = %s", status)
	}
	lease, status := document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	)
	if status != TextStatusOKV1 {
		t.Fatalf("claim empty snapshot = %s", status)
	}
	payload, status := document.ReadSnapshotBytesV1(lease)
	if status != TextStatusOKV1 || len(payload) != 0 {
		t.Fatalf("read empty snapshot status=%s payload=%x", status, payload)
	}
	if status = document.ReleaseSnapshotV1(lease); status != TextStatusOKV1 {
		t.Fatalf("release empty snapshot = %s", status)
	}
	if _, status = document.ReplaceV1(
		0, 0, []byte("x"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 || string(document.BytesV1()) != "x" {
		t.Fatalf("first insertion status=%s bytes=%q", status, document.BytesV1())
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
}

func TestTransactionResegmentsAcrossReplacementBoundary(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("ab"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	after, status := document.ReplaceV1(
		1, 1, []byte("\u0301"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("combining-mark insertion = %s", status)
	}
	if got := string(document.BytesV1()); got != "a\u0301b" {
		t.Fatalf("resegmented bytes = %q", got)
	}
	if after.Metrics.Graphemes != 2 || after.Selection.Anchor.ByteOffset != 3 ||
		after.Selection.Anchor.GraphemeOrdinal != 1 || len(document.history.undo) != 1 ||
		document.history.undo[0].StartGrapheme != 1 {
		t.Fatalf("resegmented state = %+v history=%+v", after, document.history.undo)
	}
	_, status = document.UndoV1(testTextEditContextV1(document, 3))
	if status != TextStatusOKV1 || string(document.BytesV1()) != "ab" {
		t.Fatalf("undo resegmented insertion status=%s bytes=%q", status, document.BytesV1())
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
}

func TestSelectionPublicationRollbackAndHistoryReplay(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("abc"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()

	before := document.SnapshotV1()
	wantInitial := collapsedTextSelectionV1(1, 0, 0)
	if before.Selection != wantInitial {
		t.Fatalf("initial selection = %+v, want %+v", before.Selection, wantInitial)
	}
	beforePublished := memory.blockV1(t, document.root.published)
	document.InjectFaultV1(TextFaultBeforePublicationV1)
	if _, status = document.ReplaceV1(
		1, 2, []byte("é"), TextHistoryReplaceV1, testTextEditContextV1(document, 10),
	); status == TextStatusOKV1 {
		t.Fatal("faulted replacement committed")
	}
	if afterFailure := document.SnapshotV1(); afterFailure.Selection != before.Selection {
		t.Fatalf("rollback selection = %+v, want %+v", afterFailure.Selection, before.Selection)
	}
	if got := memory.blockV1(t, document.root.published); !bytes.Equal(got, beforePublished) {
		t.Fatal("rollback changed published aggregate")
	}

	document.InjectFaultV1(TextFaultNoneV1)
	after, status := document.ReplaceV1(
		1, 2, []byte("é"), TextHistoryReplaceV1, testTextEditContextV1(document, 11),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("replacement = %s", status)
	}
	wantAfter := collapsedTextSelectionV1(2, 3, 2)
	if after.Selection != wantAfter {
		t.Fatalf("committed selection = %+v, want %+v", after.Selection, wantAfter)
	}
	published := memory.blockV1(t, document.root.published)
	if got := decodeTextSelectionRecordV1(published[48:112]); got != wantAfter {
		t.Fatalf("aggregate selection = %+v, want %+v", got, wantAfter)
	}
	storedDigest := append([]byte(nil), published[328:360]...)
	for index := 328; index < 360; index++ {
		published[index] = 0
	}
	digest := sha256.Sum256(published)
	if !bytes.Equal(storedDigest, digest[:]) {
		t.Fatalf("aggregate digest = %x, want %x", storedDigest, digest)
	}

	wantUndone := wantInitial
	wantUndone.Generation = 3
	undone, status := document.UndoV1(testTextEditContextV1(document, 2))
	if status != TextStatusOKV1 || undone.Selection != wantUndone {
		t.Fatalf("undo status=%s selection=%+v, want %+v", status, undone.Selection, wantUndone)
	}
	wantRedone := wantAfter
	wantRedone.Generation = 4
	redone, status := document.RedoV1(testTextEditContextV1(document, 3))
	if status != TextStatusOKV1 || redone.Selection != wantRedone {
		t.Fatalf("redo status=%s selection=%+v, want %+v", status, redone.Selection, wantRedone)
	}
}

func TestSetSelectionPublishesExactBoundaryAndClosesTypeCoalescing(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("a\u0301b"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	rootHandle := document.root.rootHandle
	invalid := collapsedTextSelectionV1(before.DocumentGeneration, 1, 1)
	if _, status = document.SetSelectionV1(
		invalid, testTextEditContextV1(document, 2),
	); status != TextStatusInvalidV1 {
		t.Fatalf("interior grapheme selection = %s", status)
	}
	if got := document.SnapshotV1(); got != before {
		t.Fatalf("invalid selection mutated snapshot: got=%+v want=%+v", got, before)
	}
	valid := collapsedTextSelectionV1(before.DocumentGeneration, 3, 1)
	selected, status := document.SetSelectionV1(
		valid, testTextEditContextV1(document, 3),
	)
	if status != TextStatusOKV1 || selected.DocumentGeneration != before.DocumentGeneration ||
		selected.SnapshotGeneration != before.SnapshotGeneration+1 ||
		selected.Selection != valid || selected.ContentDigest != before.ContentDigest ||
		document.root.rootHandle != rootHandle {
		t.Fatalf("selection publication status=%s snapshot=%+v", status, selected)
	}
	if document.root.semantic.requiredEventMask !=
		textSemanticEventSelectionChangedV1|textSemanticEventCaretMovedV1 {
		t.Fatalf("selection semantic mask = %#x", document.root.semantic.requiredEventMask)
	}
	if document.root.charge != document.reservations[len(document.reservations)-1].Vector {
		t.Fatalf(
			"selection root charge = %+v, reservation = %+v",
			document.root.charge, document.reservations[len(document.reservations)-1].Vector,
		)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close selection document = %s", status)
	}

	document, status = NewDocumentV1(
		testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
		[]byte("a"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new coalescing document = %s", status)
	}
	if _, status = document.ReplaceV1(
		1, 1, []byte("b"), TextHistoryTypeV1, testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("first type = %s", status)
	}
	away := collapsedTextSelectionV1(document.documentGeneration, 0, 0)
	if _, status = document.SetSelectionV1(
		away, testTextEditContextV1(document, 3),
	); status != TextStatusOKV1 {
		t.Fatalf("move away = %s", status)
	}
	back := collapsedTextSelectionV1(document.documentGeneration, 2, 2)
	if _, status = document.SetSelectionV1(
		back, testTextEditContextV1(document, 4),
	); status != TextStatusOKV1 {
		t.Fatalf("move back = %s", status)
	}
	if _, status = document.ReplaceV1(
		2, 2, []byte("c"), TextHistoryTypeV1, testTextEditContextV1(document, 5),
	); status != TextStatusOKV1 {
		t.Fatalf("second type = %s", status)
	}
	if len(document.history.undo) != 2 ||
		document.history.undo[0].GroupID == document.history.undo[1].GroupID {
		t.Fatal("caret movement did not close TYPE coalescing")
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close coalescing document = %s", status)
	}
}

func TestHistoryWholeGroupEvictionUndoRedoAndRedoScrub(t *testing.T) {
	history := newTextHistoryV1(4, 12)
	for _, entry := range []textHistoryEntryV1{
		{GroupID: 1, InsertedBytes: 3},
		{GroupID: 1, InsertedBytes: 3},
		{GroupID: 2, InsertedBytes: 4},
		{GroupID: 3, InsertedBytes: 5},
	} {
		if err := history.pushUndoV1(entry); err != nil {
			t.Fatal(err)
		}
	}
	groups := history.undoGroupIDsV1()
	if len(groups) != 2 || groups[0] != 2 || groups[1] != 3 {
		t.Fatalf("whole-group eviction retained groups %v", groups)
	}
	group, err := history.undoV1()
	if err != nil || len(group) != 1 || group[0].GroupID != 3 {
		t.Fatalf("undo = %+v, %v", group, err)
	}
	scrubbedBeforeRedoClear := history.scrubbedBytesV1()
	if err := history.pushUndoV1(textHistoryEntryV1{GroupID: 4, InsertedBytes: 1}); err != nil {
		t.Fatal(err)
	}
	if history.redoCountV1() != 0 || history.scrubbedBytesV1() != scrubbedBeforeRedoClear+5 {
		t.Fatalf(
			"redo not scrubbed: count=%d scrubbed=%d",
			history.redoCountV1(), history.scrubbedBytesV1(),
		)
	}
}

func TestHistoryPhysicalEvictionAndRedoClearScrubWholeGroups(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("a"),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	document.history.entryLimit = 2
	replace := func(value byte, monotonicNS uint64) {
		t.Helper()
		if _, replaceStatus := document.ReplaceV1(
			0, 1, []byte{value}, TextHistoryReplaceV1,
			testTextEditContextV1(document, monotonicNS),
		); replaceStatus != TextStatusOKV1 {
			t.Fatalf("replace %q = %s", value, replaceStatus)
		}
	}
	replace('b', 2)
	first := document.history.undo[0]
	replace('c', 3)
	replace('d', 4)
	if len(document.history.undo) != 2 || document.history.undo[0].GroupID == first.GroupID {
		t.Fatalf("whole-group eviction history = %+v", document.history.undoGroupIDsV1())
	}
	for _, allocation := range first.Allocations {
		if _, ok := memory.allocations[allocation.token]; ok {
			t.Fatalf("evicted history allocation %d remains live", allocation.token)
		}
	}
	if _, status = document.UndoV1(testTextEditContextV1(document, 5)); status != TextStatusOKV1 {
		t.Fatalf("undo = %s", status)
	}
	redo := document.history.redo[len(document.history.redo)-1]
	replace('e', 6)
	if len(document.history.redo) != 0 {
		t.Fatal("new edit retained redo")
	}
	for _, allocation := range redo.Allocations {
		if _, ok := memory.allocations[allocation.token]; ok {
			t.Fatalf("cleared redo allocation %d remains live", allocation.token)
		}
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 {
		t.Fatalf(
			"terminal history ownership memory=%d governor=%d",
			memory.live, governor.SnapshotV1().ProcessBytes,
		)
	}
}

func TestHistoryReplayPrivacyMismatchLeavesStateIdentical(t *testing.T) {
	document, status := NewDocumentV1(
		testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
		[]byte("a"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	if _, status = document.ReplaceV1(
		1, 1, []byte("b"), TextHistoryTypeV1,
		testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	wrong := testTextEditContextV1(document, 3)
	wrong.PrivacyDescriptorDigest[0] ^= 0xff
	before := document.SnapshotV1()
	beforeBytes := document.BytesV1()
	if _, status = document.UndoV1(wrong); status != TextStatusInvalidV1 ||
		document.SnapshotV1() != before || !bytes.Equal(document.BytesV1(), beforeBytes) {
		t.Fatalf("wrong-privacy undo status=%s snapshot=%+v", status, document.SnapshotV1())
	}
	if _, status = document.UndoV1(testTextEditContextV1(document, 4)); status != TextStatusOKV1 {
		t.Fatalf("undo = %s", status)
	}
	before = document.SnapshotV1()
	beforeBytes = document.BytesV1()
	if _, status = document.RedoV1(wrong); status != TextStatusInvalidV1 ||
		document.SnapshotV1() != before || !bytes.Equal(document.BytesV1(), beforeBytes) {
		t.Fatalf("wrong-privacy redo status=%s snapshot=%+v", status, document.SnapshotV1())
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
}

func TestAuthenticatedHistoryReplayCorruptionFailsStop(t *testing.T) {
	governor := NewTextGovernorV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, newTestTextMemoryV1(),
		[]byte("a"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	document.mu.Lock()
	after, status := document.publishHistoryReplayLockedV1(
		[]byte{0xff}, document.selection, document.history.cloneV1(),
		testTextEditContextV1(document, 2),
	)
	document.mu.Unlock()
	if status != TextStatusCorruptV1 || after != before || !document.corrupt {
		t.Fatalf(
			"corrupt history replay status=%s before=%+v after=%+v corrupt=%t",
			status, before, after, document.corrupt,
		)
	}
	if governor.SnapshotV1().Domains[document.identity.Ordinal].Admission {
		t.Fatal("corrupt history replay did not close domain admission")
	}
}

func TestHistoryCoalescingClosesAtWholeGroupPayloadCap(t *testing.T) {
	history := newTextHistoryV1(TextHistoryEntryLimitV1, TextHistoryEditorPayloadLimitV1)
	privacy := [32]byte{1}
	context := TextEditContextV1{
		EditorEpoch: 1, PrivacyDescriptorDigest: privacy, Script: TextScriptLatinV1,
		Direction: TextDirectionLTRV1, MonotonicNS: 3,
	}
	first := textHistoryEntryV1{
		GroupID: 1, Kind: TextHistoryTypeV1, Start: 0, InsertedBytes: 30_000,
		EditorEpoch: 1, PrivacyDescriptorDigest: privacy, Script: TextScriptLatinV1,
		Direction: TextDirectionLTRV1, LastEventMonotonicNS: 1,
	}
	second := textHistoryEntryV1{
		GroupID: 1, Kind: TextHistoryTypeV1, Start: 30_000, InsertedBytes: 30_000,
		EditorEpoch: 1, PrivacyDescriptorDigest: privacy, Script: TextScriptLatinV1,
		Direction: TextDirectionLTRV1, LastEventMonotonicNS: 2,
		AfterSelection: collapsedTextSelectionV1(3, 60_000, 60_000),
	}
	if err := history.pushUndoV1(first); err != nil {
		t.Fatal(err)
	}
	if err := history.pushUndoV1(second); err != nil {
		t.Fatal(err)
	}
	if history.canCoalesceTypeV1(
		60_000, nil, bytes.Repeat([]byte("x"), 6_000), TextHistoryTypeV1,
		second.AfterSelection, context,
	) {
		t.Fatal("TYPE coalescing exceeded the complete 65,536-byte group cap")
	}
}

func TestHistoryRejectedCompleteGroupLeavesStateIdentical(t *testing.T) {
	history := newTextHistoryV1(4, 5)
	if err := history.pushUndoV1(textHistoryEntryV1{GroupID: 1, InsertedBytes: 3}); err != nil {
		t.Fatal(err)
	}
	beforePayload := history.payloadBytes
	beforeNextGroup := history.nextGroupID
	beforeScrubbed := history.scrubbedBytes
	beforeUndo := append([]textHistoryEntryV1(nil), history.undo...)
	if _, err := history.pushUndoWithRemovedV1(
		textHistoryEntryV1{GroupID: 1, InsertedBytes: 3},
	); !errors.Is(err, ErrTextHistoryLimitV1) {
		t.Fatalf("oversized complete group error = %v", err)
	}
	if history.payloadBytes != beforePayload || history.nextGroupID != beforeNextGroup ||
		history.scrubbedBytes != beforeScrubbed || !reflect.DeepEqual(history.undo, beforeUndo) {
		t.Fatalf("rejected group mutated history: %+v", history)
	}
}

func TestHistoryCoalescingRejectsNoncollapsedPriorSelection(t *testing.T) {
	history := newTextHistoryV1(TextHistoryEntryLimitV1, TextHistoryEditorPayloadLimitV1)
	privacy := [32]byte{1}
	context := TextEditContextV1{
		EditorEpoch: 1, PrivacyDescriptorDigest: privacy, Script: TextScriptLatinV1,
		Direction: TextDirectionLTRV1, MonotonicNS: 2,
	}
	entry := textHistoryEntryV1{
		GroupID: 1, Kind: TextHistoryTypeV1, Start: 0, InsertedBytes: 1,
		EditorEpoch: 1, PrivacyDescriptorDigest: privacy, Script: TextScriptLatinV1,
		Direction: TextDirectionLTRV1, LastEventMonotonicNS: 1,
		AfterSelection: TextSelectionV1{
			Generation: 2,
			Anchor: TextPositionV1{
				ByteOffset: 0, GraphemeOrdinal: 0, Affinity: TextAffinityDownstreamV1,
			},
			Focus: TextPositionV1{
				ByteOffset: 1, GraphemeOrdinal: 1, Affinity: TextAffinityDownstreamV1,
			},
		},
	}
	if err := history.pushUndoV1(entry); err != nil {
		t.Fatal(err)
	}
	if history.canCoalesceTypeV1(
		1, nil, []byte("b"), TextHistoryTypeV1, entry.AfterSelection, context,
	) {
		t.Fatal("TYPE coalescing crossed a noncollapsed prior selection")
	}
}

func TestHistoryCoalescingRequiresExactEpochPrivacyScriptDirectionAndCaret(t *testing.T) {
	privacy := [32]byte{1}
	selection := collapsedTextSelectionV1(2, 1, 1)
	baseContext := TextEditContextV1{
		EditorEpoch: 7, PrivacyDescriptorDigest: privacy, Script: TextScriptLatinV1,
		Direction: TextDirectionLTRV1, MonotonicNS: 2,
	}
	newHistory := func() textHistoryV1 {
		history := newTextHistoryV1(TextHistoryEntryLimitV1, TextHistoryEditorPayloadLimitV1)
		if err := history.pushUndoV1(textHistoryEntryV1{
			GroupID: 1, Kind: TextHistoryTypeV1, Start: 0, InsertedBytes: 1,
			AfterSelection: selection, EditorEpoch: baseContext.EditorEpoch,
			PrivacyDescriptorDigest: privacy, Script: TextScriptLatinV1,
			Direction: TextDirectionLTRV1, LastEventMonotonicNS: 1,
		}); err != nil {
			t.Fatal(err)
		}
		return history
	}
	if history := newHistory(); !history.canCoalesceTypeV1(
		1, nil, []byte("b"), TextHistoryTypeV1, selection, baseContext,
	) {
		t.Fatal("exact adjacent TYPE context did not coalesce")
	}
	tests := []struct {
		name      string
		selection TextSelectionV1
		context   TextEditContextV1
		inserted  []byte
		kind      TextHistoryKindV1
	}{
		{
			name: "editor epoch", selection: selection, context: baseContext,
			inserted: []byte("b"), kind: TextHistoryTypeV1,
		},
		{
			name: "privacy", selection: selection, context: baseContext,
			inserted: []byte("b"), kind: TextHistoryTypeV1,
		},
		{
			name: "script", selection: selection, context: baseContext,
			inserted: []byte("b"), kind: TextHistoryTypeV1,
		},
		{
			name: "direction", selection: selection, context: baseContext,
			inserted: []byte("b"), kind: TextHistoryTypeV1,
		},
		{
			name: "caret", selection: collapsedTextSelectionV1(2, 0, 0), context: baseContext,
			inserted: []byte("b"), kind: TextHistoryTypeV1,
		},
		{
			name: "elapsed", selection: selection, context: baseContext,
			inserted: []byte("b"), kind: TextHistoryTypeV1,
		},
		{
			name: "newline", selection: selection, context: baseContext,
			inserted: []byte("\n"), kind: TextHistoryTypeV1,
		},
		{
			name: "paste", selection: selection, context: baseContext,
			inserted: []byte("b"), kind: TextHistoryPasteV1,
		},
	}
	tests[0].context.EditorEpoch++
	tests[1].context.PrivacyDescriptorDigest = [32]byte{2}
	tests[2].context.Script = TextScriptCyrillicV1
	tests[3].context.Direction = TextDirectionRTLV1
	tests[5].context.MonotonicNS = 1_000_000_002
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			history := newHistory()
			if history.canCoalesceTypeV1(
				1, nil, test.inserted, test.kind, test.selection, test.context,
			) {
				t.Fatal("noncanonical TYPE context coalesced")
			}
		})
	}
}

func TestSnapshotReaderIdentityStaleHandleAndDigestOnlyEvidence(t *testing.T) {
	registry := newTextReaderRegistryV1(7, sha256.Sum256([]byte("snapshot")))
	for identity := TextReaderUIV1; identity <= TextReaderEvidenceV1; identity++ {
		handle, err := registry.claimV1(identity)
		if err != nil {
			t.Fatalf("claim %s: %v", identity, err)
		}
		if identity == TextReaderEvidenceV1 && registry.plaintextAllowedV1(handle) {
			t.Fatal("evidence reader received plaintext authority")
		}
		if _, err := registry.claimV1(identity); err != ErrTextReaderBusyV1 {
			t.Fatalf("duplicate claim %s = %v", identity, err)
		}
		if err := registry.releaseV1(handle); err != nil {
			t.Fatalf("release %s: %v", identity, err)
		}
		if err := registry.releaseV1(handle); err != ErrTextStaleHandleV1 {
			t.Fatalf("double release %s = %v", identity, err)
		}
	}
}

func TestSnapshotAllFourSlotsExhaustAndRetireDeterministically(t *testing.T) {
	document, status := NewDocumentV1(
		testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
		[]byte("snapshot"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	publication := document.publicationHandle
	registry := document.currentReaders
	semantic := document.root.semantic
	leases := make([]TextSnapshotLeaseV1, 0, TextSnapshotReaderCountV1)
	for identity := TextReaderDisplayV1; identity <= TextReaderEvidenceV1; identity++ {
		lease, claimStatus := document.ClaimSnapshotV1(publication, identity)
		if claimStatus != TextStatusOKV1 {
			t.Fatalf("claim %s = %s", identity, claimStatus)
		}
		leases = append(leases, lease)
	}
	for identity := TextReaderDisplayV1; identity <= TextReaderEvidenceV1; identity++ {
		if _, claimStatus := document.ClaimSnapshotV1(
			publication, identity,
		); claimStatus != TextStatusInvalidV1 {
			t.Fatalf("exhausted duplicate %s = %s", identity, claimStatus)
		}
	}
	if _, status = document.ReplaceV1(
		0, 1, []byte("S"), TextHistoryReplaceV1, testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("publish with four retained readers = %s", status)
	}
	if got := document.RetiredGenerationCountV1(); got != 1 {
		t.Fatalf("retired generations = %d", got)
	}
	for index := len(leases) - 1; index >= 0; index-- {
		if releaseStatus := document.ReleaseSnapshotV1(leases[index]); releaseStatus != TextStatusOKV1 {
			t.Fatalf("release slot %d = %s", index, releaseStatus)
		}
	}
	if got := document.RetiredGenerationCountV1(); got != 0 {
		t.Fatalf("released generation count = %d", got)
	}
	for index, slot := range registry.slots {
		if slot.state != textReaderRetiredV1 {
			t.Fatalf("retired slot %d state = %d", index, slot.state)
		}
	}
	if semantic.state != textSemanticRetiredStateV1 || !semantic.creditsReleased {
		t.Fatalf("retired semantic reservation = %+v", semantic)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
}

func TestSnapshotAcquireReleasePublicationStressConservesOwnership(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("0"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	content := []byte("0")
	for iteration := 1; iteration <= 64; iteration++ {
		publication := document.publicationHandle
		type claimResult struct {
			lease  TextSnapshotLeaseV1
			status TextStatusV1
		}
		claimed := make(chan claimResult, TextSnapshotReaderCountV1)
		finished := make(chan TextStatusV1, TextSnapshotReaderCountV1)
		published := make(chan struct{})
		for identity := TextReaderDisplayV1; identity <= TextReaderEvidenceV1; identity++ {
			identity := identity
			go func() {
				lease, claimStatus := document.ClaimSnapshotV1(publication, identity)
				claimed <- claimResult{lease: lease, status: claimStatus}
				if claimStatus != TextStatusOKV1 {
					return
				}
				<-published
				if identity != TextReaderEvidenceV1 {
					payload, readStatus := document.ReadSnapshotBytesV1(lease)
					if readStatus != TextStatusOKV1 || !bytes.Equal(payload, content) {
						finished <- TextStatusCorruptV1
						return
					}
				}
				finished <- document.ReleaseSnapshotV1(lease)
			}()
		}
		for index := uint32(0); index < TextSnapshotReaderCountV1; index++ {
			result := <-claimed
			if result.status != TextStatusOKV1 {
				t.Fatalf("claim %d iteration %d = %s", index, iteration, result.status)
			}
		}
		next := []byte(strconv.Itoa(iteration))
		if _, status = document.ReplaceV1(
			0, uint64(len(content)), next, TextHistoryReplaceV1,
			testTextEditContextV1(document, uint64(iteration+1)),
		); status != TextStatusOKV1 {
			t.Fatalf("publish %d = %s", iteration, status)
		}
		close(published)
		for index := uint32(0); index < TextSnapshotReaderCountV1; index++ {
			if readerStatus := <-finished; readerStatus != TextStatusOKV1 {
				t.Fatalf("reader %d iteration %d = %s", index, iteration, readerStatus)
			}
		}
		content = next
		if document.RetiredGenerationCountV1() != 0 {
			t.Fatalf("iteration %d retained a released generation", iteration)
		}
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 ||
		len(document.allocationRefs) != 0 || document.semanticCredits != 0 {
		t.Fatalf(
			"terminal ownership memory=%d governor=%d refs=%d semantic=%d",
			memory.live, governor.SnapshotV1().ProcessBytes,
			len(document.allocationRefs), document.semanticCredits,
		)
	}
}

func TestTransactionEveryPhysicalAllocationFailureRollsBackExactly(t *testing.T) {
	newFixture := func() (*DocumentV1, *TextGovernorV1, *testTextMemoryV1) {
		governor := NewTextGovernorV1()
		memory := newTestTextMemoryV1()
		document, status := NewDocumentV1(
			testTextIdentityV1(), governor, memory, []byte("alpha\nbeta"),
			testTextDocumentConfigV1(),
		)
		if status != TextStatusOKV1 {
			t.Fatalf("new fixture = %s", status)
		}
		return document, governor, memory
	}
	baseline, _, baselineMemory := newFixture()
	allocationStart := baselineMemory.allocationCount
	if _, status := baseline.ReplaceV1(
		1, 2, []byte("replacement"), TextHistoryReplaceV1,
		testTextEditContextV1(baseline, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("baseline replace = %s", status)
	}
	allocationCount := baselineMemory.allocationCount - allocationStart
	if allocationCount < 8 {
		t.Fatalf("staged allocation count = %d", allocationCount)
	}
	if status := baseline.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("baseline close = %s", status)
	}
	for failure := 1; failure <= allocationCount; failure++ {
		t.Run(strconv.Itoa(failure), func(t *testing.T) {
			document, governor, memory := newFixture()
			beforeSnapshot := document.SnapshotV1()
			beforeBytes := document.BytesV1()
			beforeGovernor := governor.SnapshotV1()
			beforeMemory := memory.live
			beforeCredits := document.semanticCredits
			memory.failAllocation = memory.allocationCount + failure
			if _, status := document.ReplaceV1(
				1, 2, []byte("replacement"), TextHistoryReplaceV1,
				testTextEditContextV1(document, 2),
			); status != TextStatusProcessLimitV1 {
				t.Fatalf("failure %d status = %s", failure, status)
			}
			memory.failAllocation = 0
			if got := document.SnapshotV1(); got != beforeSnapshot ||
				!bytes.Equal(document.BytesV1(), beforeBytes) ||
				governor.SnapshotV1() != beforeGovernor || memory.live != beforeMemory ||
				document.semanticCredits != beforeCredits || len(document.history.undo) != 0 {
				t.Fatalf(
					"failure %d rollback diverged: snapshot=%+v governor=%+v memory=%d semantic=%d",
					failure, got, governor.SnapshotV1(), memory.live, document.semanticCredits,
				)
			}
			if status := document.CloseV1(); status != TextStatusOKV1 {
				t.Fatalf("failure %d close = %s", failure, status)
			}
		})
	}
}

func TestDocumentGenerationExhaustionClosesAdmissionWithoutMutation(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("a"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	document.documentGeneration = TextSourceGenerationMaximumV1
	document.selection.Generation = TextSourceGenerationMaximumV1
	document.writeHeaderV1()
	if _, status = document.ReplaceV1(
		1, 1, []byte("b"), TextHistoryTypeV1, testTextEditContextV1(document, 2),
	); status != TextStatusProcessLimitV1 {
		t.Fatalf("generation exhaustion = %s", status)
	}
	if !document.draining || document.currentReaders.admission {
		t.Fatalf(
			"generation exhaustion did not close admission: draining=%t admission=%t",
			document.draining, document.currentReaders.admission,
		)
	}
	after := document.SnapshotV1()
	if string(document.BytesV1()) != "a" || after.ContentDigest != before.ContentDigest ||
		after.SnapshotGeneration != before.SnapshotGeneration || len(document.history.undo) != 0 {
		t.Fatalf("generation exhaustion mutated state: before=%+v after=%+v", before, after)
	}
	if _, claimStatus := document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	); claimStatus != TextStatusStaleGenerationV1 {
		t.Fatalf("claim after generation exhaustion = %s", claimStatus)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close exhausted document = %s", status)
	}
	if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 {
		t.Fatalf(
			"exhausted close retained memory=%d governor=%d",
			memory.live, governor.SnapshotV1().ProcessBytes,
		)
	}
}

func TestEveryLateGenerationExhaustionRetiresAdmissionWithoutMutation(t *testing.T) {
	tests := []struct {
		name    string
		exhaust func(*DocumentV1)
	}{
		{name: "publication handle", exhaust: func(document *DocumentV1) {
			document.nextHandleSlot = math.MaxUint32
		}},
		{name: "record handle", exhaust: func(document *DocumentV1) {
			document.nextRecordSlot = math.MaxUint32
		}},
		{name: "history id", exhaust: func(document *DocumentV1) {
			document.nextHistoryID = math.MaxUint64
		}},
		{name: "history group id", exhaust: func(document *DocumentV1) {
			document.history.nextGroupID = math.MaxUint64
		}},
		{name: "control epoch", exhaust: func(document *DocumentV1) {
			document.control.Store(textDocumentControlV1(
				textDocumentReadyStateV1, textControlEpochMaximumV1,
			))
			document.writeHeaderV1()
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			governor := NewTextGovernorV1()
			memory := newTestTextMemoryV1()
			document, status := NewDocumentV1(
				testTextIdentityV1(), governor, memory, []byte("a"),
				testTextDocumentConfigV1(),
			)
			if status != TextStatusOKV1 {
				t.Fatalf("new document = %s", status)
			}
			test.exhaust(document)
			before := document.SnapshotV1()
			beforeBytes := document.BytesV1()
			beforeMemory := memory.live
			beforeProcess := governor.SnapshotV1().ProcessBytes
			if _, status = document.ReplaceV1(
				1, 1, []byte("b"), TextHistoryTypeV1,
				testTextEditContextV1(document, 2),
			); status != TextStatusProcessLimitV1 {
				t.Fatalf("generation exhaustion status = %s", status)
			}
			after := document.SnapshotV1()
			if after != before || !bytes.Equal(document.BytesV1(), beforeBytes) ||
				memory.live != beforeMemory ||
				governor.SnapshotV1().ProcessBytes != beforeProcess {
				t.Fatalf(
					"generation exhaustion changed committed state: before=%+v after=%+v "+
						"memory=%d/%d process=%d/%d",
					before, after, memory.live, beforeMemory,
					governor.SnapshotV1().ProcessBytes, beforeProcess,
				)
			}
			if !document.draining || document.currentReaders.admission {
				t.Fatalf(
					"generation exhaustion did not retire admission: draining=%t admission=%t",
					document.draining, document.currentReaders.admission,
				)
			}
			if status = document.CloseV1(); status != TextStatusOKV1 {
				t.Fatalf("close exhausted document = %s", status)
			}
			if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 {
				t.Fatalf(
					"exhausted close retained memory=%d governor=%d",
					memory.live, governor.SnapshotV1().ProcessBytes,
				)
			}
		})
	}
}

func TestMemoryPairIdentityIsRevalidatedForEveryAllocationAndDrop(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	identity := testTextIdentityV1()
	document, status := NewDocumentV1(
		identity, governor, memory, []byte("abc"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	if _, status = document.ReplaceV1(
		1, 2, []byte("longer"), TextHistoryReplaceV1, testTextEditContextV1(document, 1),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if memory.callCount < 8 {
		t.Fatalf("allocator calls = %d, want repeated validation", memory.callCount)
	}
	for index, got := range memory.identities {
		if got != identity {
			t.Fatalf("allocator identity[%d] = %+v, want %+v", index, got, identity)
		}
	}
	if memory.live != 0 || len(memory.allocations) != 0 {
		t.Fatalf(
			"memory retained after close: live=%d allocations=%d",
			memory.live, len(memory.allocations),
		)
	}
}

func TestTransactionRepeatedPublicationConservesHeaderAndHistoryCharges(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("abcdef"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	for index, replacement := range []string{"A", "BB", "CCC", "DDDD"} {
		if _, status = document.ReplaceV1(
			1, 2, []byte(replacement), TextHistoryReplaceV1,
			testTextEditContextV1(document, uint64(index+1)),
		); status != TextStatusOKV1 {
			t.Fatalf("replace %d = %s", index, status)
		}
		snapshot := governor.SnapshotV1().Domains[testTextIdentityV1().Ordinal]
		if memory.live > snapshot.DomainBytes {
			t.Fatalf("replace %d memrt=%d governor=%d", index, memory.live, snapshot.DomainBytes)
		}
		if snapshot.ClassBytes[TextChargeLiveTextV1-1] < TextDocumentHeaderBytesV1 {
			t.Fatalf("replace %d lost document-header charge: %+v", index, snapshot)
		}
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 {
		t.Fatalf("terminal totals: memrt=%d governor=%d", memory.live, governor.SnapshotV1().ProcessBytes)
	}
}

func TestTransactionRollbackDoesNotConsumePublicationHandle(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("abc"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	before := document.SnapshotV1()
	document.InjectFaultV1(TextFaultBeforePublicationV1)
	if _, status = document.ReplaceV1(
		1, 1, []byte("x"), TextHistoryTypeV1, testTextEditContextV1(document, 1),
	); status == TextStatusOKV1 {
		t.Fatal("faulted transaction committed")
	}
	document.InjectFaultV1(TextFaultNoneV1)
	after, status := document.ReplaceV1(
		1, 1, []byte("x"), TextHistoryTypeV1, testTextEditContextV1(document, 2),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("replacement = %s", status)
	}
	if after.PublicationHandle != before.PublicationHandle+1 {
		t.Fatalf(
			"publication handle = %#x, want %#x",
			after.PublicationHandle, before.PublicationHandle+1,
		)
	}
}

func TestTextCowReservationExactlyMatchesNewPhysicalMetadata(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory,
		[]byte(strings.Repeat("a", TextLeafPayloadBytesV1*2)),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	if _, status = document.ReplaceV1(
		100, 101, []byte("b"), TextHistoryReplaceV1,
		testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	var reservation TextReservationV1
	for _, candidate := range document.reservations {
		if candidate.ID == document.root.reservation {
			reservation = candidate
			break
		}
	}
	if reservation.ID == 0 {
		t.Fatal("current root reservation is missing")
	}
	var physical uint64
	for _, allocation := range document.root.newAllocations {
		if allocation.class == TextChargeRopeControlV1 {
			physical += allocation.chargeBytes
		}
	}
	reserved := reservation.Vector[TextChargeRopeControlV1-1]
	if reserved != physical {
		t.Fatalf("rope/control reservation = %d, physical = %d", reserved, physical)
	}
}

func TestRopeAndPublishedPhysicalRecordsAreInitialized(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, bytes.Repeat([]byte("a"), 9000),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	var nodes, edges, published int
	for _, allocation := range document.root.allocations {
		block := memory.blockV1(t, allocation)
		switch allocation.kind {
		case textAllocationNodeV1:
			nodes++
			if binary.LittleEndian.Uint32(block[0:4]) != 1 ||
				binary.LittleEndian.Uint32(block[4:8]) != uint32(TextRopeNodeBytesV1) ||
				binary.LittleEndian.Uint64(block[8:16]) == 0 {
				t.Fatal("uninitialized rope node record")
			}
		case textAllocationEdgeV1:
			edges++
			if binary.LittleEndian.Uint64(block[0:8]) == 0 ||
				binary.LittleEndian.Uint64(block[8:16]) == 0 {
				t.Fatal("uninitialized rope edge record")
			}
		case textAllocationPublishedV1:
			published++
			if binary.LittleEndian.Uint32(block[0:4]) != 1 ||
				binary.LittleEndian.Uint64(block[8:16]) != document.publicationHandle {
				t.Fatal("uninitialized published generation record")
			}
		}
	}
	if nodes != int(document.root.nodeCount) ||
		edges != int(document.root.edgeCount) || published != 1 {
		t.Fatalf("record counts nodes=%d edges=%d published=%d", nodes, edges, published)
	}
}

func TestRopeSubtreeMetricsCrossLeafBoundaries(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, bytes.Repeat([]byte("a"), 5_000),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	var rootRecord []byte
	for _, allocation := range document.root.allocations {
		if allocation.kind != textAllocationNodeV1 {
			continue
		}
		block := memory.blockV1(t, allocation)
		if binary.LittleEndian.Uint64(block[8:16]) == document.root.rootHandle {
			rootRecord = block
			break
		}
	}
	if rootRecord == nil {
		t.Fatal("root node record is absent")
	}
	if got := binary.LittleEndian.Uint32(rootRecord[52:56]); got != 1 {
		t.Fatalf("root subtree paragraphs = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint32(rootRecord[88:92]); got != 5_000 {
		t.Fatalf("root maximum paragraph bytes = %d, want 5000", got)
	}
	var rootEdges []textAllocationV1
	for _, allocation := range document.root.allocations {
		if allocation.kind != textAllocationEdgeV1 {
			continue
		}
		block := memory.blockV1(t, allocation)
		if binary.LittleEndian.Uint64(block[0:8]) == document.root.rootHandle {
			rootEdges = append(rootEdges, allocation)
		}
	}
	if len(rootEdges) != int(binary.LittleEndian.Uint32(rootRecord[28:32])) ||
		len(rootEdges) == 0 ||
		binary.LittleEndian.Uint32(rootRecord[32:36]) != rootEdges[0].recordSlot {
		t.Fatal("root first edge slot does not name its canonical edge sequence")
	}
	for index, edge := range rootEdges {
		if edge.recordSlot != rootEdges[0].recordSlot+uint32(index) {
			t.Fatal("root edge slots are not contiguous and ascending")
		}
	}
	grapheme := []byte("👩‍🚀")
	if got := textLeafMetricsV1(grapheme, 1).MaxGraphemeUTF8Bytes; got != uint64(len(grapheme)) {
		t.Fatalf("leaf maximum grapheme bytes = %d, want %d", got, len(grapheme))
	}
}

func TestRopeEditSharesUnaffectedOuterLeavesUntilReaderRetirement(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	paragraph := append(bytes.Repeat([]byte("a"), 3_000), '\n')
	content := bytes.Repeat(paragraph, 12)
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, content, testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	if len(document.root.leaves) < 8 {
		t.Fatalf("fixture leaves = %d", len(document.root.leaves))
	}
	oldFirst := document.root.leaves[0]
	oldLast := document.root.leaves[len(document.root.leaves)-1]
	lease, status := document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	)
	if status != TextStatusOKV1 {
		t.Fatalf("claim = %s", status)
	}
	start := uint64(5*len(paragraph) + 100)
	if _, status = document.ReplaceV1(
		start, start+1, []byte("b"), TextHistoryReplaceV1,
		testTextEditContextV1(document, 1),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	newFirst := document.root.leaves[0]
	newLast := document.root.leaves[len(document.root.leaves)-1]
	if newFirst.chunkHandle != oldFirst.chunkHandle || newFirst.nodeHandle != oldFirst.nodeHandle ||
		newLast.chunkHandle != oldLast.chunkHandle || newLast.nodeHandle != oldLast.nodeHandle {
		t.Fatal("local edit rebuilt unaffected outer leaves")
	}
	for _, token := range []uint64{oldFirst.allocation.token, oldFirst.nodeAllocation.token,
		oldLast.allocation.token, oldLast.nodeAllocation.token} {
		if document.allocationRefs[token] != 2 {
			t.Fatalf("shared allocation %d refs = %d, want 2", token, document.allocationRefs[token])
		}
	}
	if status = document.ReleaseSnapshotV1(lease); status != TextStatusOKV1 {
		t.Fatalf("release = %s", status)
	}
	for _, token := range []uint64{oldFirst.allocation.token, oldFirst.nodeAllocation.token,
		oldLast.allocation.token, oldLast.nodeAllocation.token} {
		if document.allocationRefs[token] != 1 {
			t.Fatalf("current shared allocation %d refs = %d, want 1", token, document.allocationRefs[token])
		}
	}
	if got := document.BytesV1(); got[start] != 'b' || len(got) != len(content) {
		t.Fatal("local edit content mismatch")
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if len(document.allocationRefs) != 0 || memory.live != 0 ||
		governor.SnapshotV1().ProcessBytes != 0 {
		t.Fatalf(
			"terminal shared state: refs=%d memory=%d governor=%d",
			len(document.allocationRefs), memory.live, governor.SnapshotV1().ProcessBytes,
		)
	}
}

func TestRopeEditSharesUnaffectedInternalSubtree(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	paragraph := append(bytes.Repeat([]byte("a"), 3_000), '\n')
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, bytes.Repeat(paragraph, 30),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	if document.root.tree == nil || document.root.tree.height < 2 ||
		len(document.root.tree.children) < 2 {
		t.Fatalf("fixture root height/children = %v", document.root.tree)
	}
	oldRight := document.root.tree.children[len(document.root.tree.children)-1]
	lease, status := document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	)
	if status != TextStatusOKV1 {
		t.Fatalf("claim = %s", status)
	}
	start := uint64(2*len(paragraph) + 100)
	if _, status = document.ReplaceV1(
		start, start+1, []byte("b"), TextHistoryReplaceV1,
		testTextEditContextV1(document, 1),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	newRight := document.root.tree.children[len(document.root.tree.children)-1]
	if newRight.handle != oldRight.handle || newRight.allocation.token != oldRight.allocation.token {
		t.Fatal("local edit rebuilt an unaffected internal subtree")
	}
	if document.allocationRefs[oldRight.allocation.token] != 2 {
		t.Fatalf("shared internal refs = %d, want 2", document.allocationRefs[oldRight.allocation.token])
	}
	for _, edge := range oldRight.edges {
		if document.allocationRefs[edge.token] != 2 {
			t.Fatalf("shared edge %d refs = %d, want 2", edge.token, document.allocationRefs[edge.token])
		}
	}
	if status = document.ReleaseSnapshotV1(lease); status != TextStatusOKV1 {
		t.Fatalf("release = %s", status)
	}
	if document.allocationRefs[oldRight.allocation.token] != 1 {
		t.Fatalf("current internal refs = %d, want 1", document.allocationRefs[oldRight.allocation.token])
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
}

func TestRopeBoundarySpliceRebalanceAllocationTrace(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	paragraph := append(bytes.Repeat([]byte("a"), 3_000), '\n')
	content := bytes.Repeat(paragraph, 40)
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, content, testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	assertRope := func() {
		t.Helper()
		root := document.root
		if root.tree == nil || root.tree.handle != root.rootHandle ||
			int(root.leafCount) != len(root.leaves) {
			t.Fatalf("root/tree mismatch: %+v", root)
		}
		leafHandles := make([]uint64, 0, len(root.leaves))
		var nodes, edges uint32
		var visit func(*textBuiltNodeV1, bool) uint16
		visit = func(node *textBuiltNodeV1, isRoot bool) uint16 {
			t.Helper()
			if node == nil || node.handle == 0 || node.root != isRoot {
				t.Fatalf("invalid node/root marker: %+v root=%t", node, isRoot)
			}
			nodes++
			if node.height == 0 {
				if len(node.children) != 0 || len(node.edges) != 0 || node.chunkHandle == 0 {
					t.Fatalf("invalid leaf node: %+v", node)
				}
				leafHandles = append(leafHandles, node.handle)
				return 0
			}
			if len(node.children) != len(node.edges) || len(node.children) > 16 ||
				(!isRoot && len(node.children) < 8) || (isRoot && len(node.children) < 2) {
				t.Fatalf(
					"invalid internal fanout: height=%d children=%d root=%t",
					node.height, len(node.children), isRoot,
				)
			}
			edges += uint32(len(node.edges))
			var childHeight uint16
			for index := range node.children {
				height := visit(&node.children[index], false)
				if index == 0 {
					childHeight = height
				} else if height != childHeight {
					t.Fatalf("nonuniform child heights: %d and %d", childHeight, height)
				}
			}
			expected := buildTextInternalNodeV1(node.allocation, node.handle, node.children)
			if node.height != childHeight+1 || node.height != expected.height ||
				node.metrics != expected.metrics || node.digest != expected.digest ||
				node.firstParagraphBytes != expected.firstParagraphBytes ||
				node.lastParagraphBytes != expected.lastParagraphBytes {
				t.Fatalf("internal aggregate mismatch: got=%+v expected=%+v", node, expected)
			}
			return node.height
		}
		visit(root.tree, true)
		if nodes != root.nodeCount || edges != root.edgeCount || len(leafHandles) != len(root.leaves) {
			t.Fatalf(
				"tree counts nodes=%d/%d edges=%d/%d leaves=%d/%d",
				nodes, root.nodeCount, edges, root.edgeCount,
				len(leafHandles), len(root.leaves),
			)
		}
		for index, leaf := range root.leaves {
			if leafHandles[index] != leaf.nodeHandle {
				t.Fatalf("leaf order[%d] handle=%#x want=%#x", index, leafHandles[index], leaf.nodeHandle)
			}
		}
		wantAllocations := int(root.nodeCount + root.edgeCount + root.leafCount + 3)
		if len(root.allocations) != wantAllocations || len(root.reclaimOrder) != wantAllocations {
			t.Fatalf(
				"allocation counts live=%d reclaim=%d want=%d",
				len(root.allocations), len(root.reclaimOrder), wantAllocations,
			)
		}
		seen := make(map[uint64]struct{}, len(root.allocations))
		for _, allocation := range root.allocations {
			if allocation.token == 0 || document.allocationRefs[allocation.token] == 0 {
				t.Fatalf("unowned allocation: %+v", allocation)
			}
			if _, duplicate := seen[allocation.token]; duplicate {
				t.Fatalf("duplicate allocation token %d", allocation.token)
			}
			seen[allocation.token] = struct{}{}
		}
	}
	apply := func(start, end int, replacement []byte, monotonicNS uint64) {
		t.Helper()
		before := append([]byte(nil), content...)
		lease, claimStatus := document.ClaimSnapshotV1(
			document.publicationHandle, TextReaderDisplayV1,
		)
		if claimStatus != TextStatusOKV1 {
			t.Fatalf("claim = %s", claimStatus)
		}
		next := make([]byte, 0, len(content)-(end-start)+len(replacement))
		next = append(next, content[:start]...)
		next = append(next, replacement...)
		next = append(next, content[end:]...)
		if _, replaceStatus := document.ReplaceV1(
			uint64(start), uint64(end), replacement, TextHistoryReplaceV1,
			testTextEditContextV1(document, monotonicNS),
		); replaceStatus != TextStatusOKV1 {
			t.Fatalf("replace [%d,%d) = %s", start, end, replaceStatus)
		}
		content = next
		if got := document.BytesV1(); !bytes.Equal(got, content) {
			t.Fatalf("content after [%d,%d) differs", start, end)
		}
		old, readStatus := document.ReadSnapshotBytesV1(lease)
		if readStatus != TextStatusOKV1 || !bytes.Equal(old, before) {
			t.Fatalf("retired read status=%s bytes_match=%t", readStatus, bytes.Equal(old, before))
		}
		assertRope()
		if releaseStatus := document.ReleaseSnapshotV1(lease); releaseStatus != TextStatusOKV1 {
			t.Fatalf("release = %s", releaseStatus)
		}
	}
	assertRope()
	apply(3*len(paragraph)+100, 25*len(paragraph)+200, []byte("x\n"), 1)
	apply(100, 100, bytes.Repeat(paragraph, 30), 2)
	apply(1, len(content)-1, []byte("z"), 3)
	apply(1, 1, bytes.Repeat(paragraph, 24), 4)
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 ||
		len(document.allocationRefs) != 0 {
		t.Fatalf(
			"terminal totals memory=%d governor=%d refs=%d",
			memory.live, governor.SnapshotV1().ProcessBytes, len(document.allocationRefs),
		)
	}
}

func TestHistoryReplaySharesUnaffectedInternalSubtree(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	paragraph := append(bytes.Repeat([]byte("a"), 3_000), '\n')
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, bytes.Repeat(paragraph, 30),
		testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	start := uint64(2*len(paragraph) + 100)
	if _, status = document.ReplaceV1(
		start, start+1, []byte("b"), TextHistoryReplaceV1,
		testTextEditContextV1(document, 1),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	if document.root.tree == nil || document.root.tree.height < 2 ||
		len(document.root.tree.children) < 2 {
		t.Fatalf("fixture root height/children = %v", document.root.tree)
	}
	oldRight := document.root.tree.children[len(document.root.tree.children)-1]
	lease, status := document.ClaimSnapshotV1(
		document.publicationHandle, TextReaderDisplayV1,
	)
	if status != TextStatusOKV1 {
		t.Fatalf("claim = %s", status)
	}
	if _, status = document.UndoV1(testTextEditContextV1(document, 2)); status != TextStatusOKV1 {
		t.Fatalf("undo = %s", status)
	}
	newRight := document.root.tree.children[len(document.root.tree.children)-1]
	if newRight.handle != oldRight.handle || newRight.allocation.token != oldRight.allocation.token {
		t.Fatal("history replay rebuilt an unaffected internal subtree")
	}
	if document.allocationRefs[oldRight.allocation.token] != 2 {
		t.Fatalf("shared internal refs = %d, want 2", document.allocationRefs[oldRight.allocation.token])
	}
	if status = document.ReleaseSnapshotV1(lease); status != TextStatusOKV1 {
		t.Fatalf("release = %s", status)
	}
	if document.allocationRefs[oldRight.allocation.token] != 1 {
		t.Fatalf("current internal refs = %d, want 1", document.allocationRefs[oldRight.allocation.token])
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
}

func TestHistoryPhysicalRecordAndCoalescedUndoRedo(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("a"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()
	if _, status = document.ReplaceV1(
		1, 1, []byte("b"), TextHistoryTypeV1, testTextEditContextV1(document, 1),
	); status != TextStatusOKV1 {
		t.Fatalf("first type = %s", status)
	}
	if _, status = document.ReplaceV1(
		2, 2, []byte("c"), TextHistoryTypeV1, testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("second type = %s", status)
	}
	if len(document.history.undo) != 2 ||
		document.history.undo[0].GroupID != document.history.undo[1].GroupID {
		t.Fatal("adjacent TYPE edits did not coalesce into one undo group")
	}
	for _, entry := range document.history.undo {
		block := memory.blockV1(t, entry.Allocation)
		if binary.LittleEndian.Uint32(block[0:4]) != 1 ||
			binary.LittleEndian.Uint32(block[4:8]) != uint32(TextHistoryEntryBytesV1) ||
			binary.LittleEndian.Uint64(block[8:16]) == 0 ||
			binary.LittleEndian.Uint64(block[16:24]) != entry.GroupID {
			t.Fatal("history record is not initialized")
		}
	}
	_, status = document.UndoV1(testTextEditContextV1(document, 3))
	if status != TextStatusOKV1 || string(document.BytesV1()) != "a" {
		t.Fatalf("undo status=%s bytes=%q", status, document.BytesV1())
	}
	_, status = document.RedoV1(testTextEditContextV1(document, 4))
	if status != TextStatusOKV1 || string(document.BytesV1()) != "abc" {
		t.Fatalf("redo status=%s bytes=%q", status, document.BytesV1())
	}
}

func TestHistoryPayloadUsesExactBlobChainRecords(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	deleted := bytes.Repeat([]byte("d"), 5_000)
	inserted := bytes.Repeat([]byte("i"), 5_001)
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, deleted, testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	if _, status = document.ReplaceV1(
		0, uint64(len(deleted)), inserted, TextHistoryReplaceV1,
		testTextEditContextV1(document, 1),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	if len(document.history.undo) != 1 {
		t.Fatalf("history entries = %d", len(document.history.undo))
	}
	entry := document.history.undo[0]
	if entry.Allocation.requested != TextHistoryEntryBytesV1 {
		t.Fatalf("history record bytes = %d", entry.Allocation.requested)
	}
	assertHistoryBlobPhysicalV1(t, document, memory, entry.DeletedBlob, deleted)
	assertHistoryBlobPhysicalV1(t, document, memory, entry.InsertedBlob, inserted)
	record := memory.blockV1(t, entry.Allocation)
	if len(record) != int(TextHistoryEntryBytesV1) ||
		binary.LittleEndian.Uint64(record[64:72]) != entry.DeletedBlob.Handle ||
		binary.LittleEndian.Uint64(record[72:80]) != uint64(len(deleted)) ||
		binary.LittleEndian.Uint64(record[80:88]) != entry.InsertedBlob.Handle ||
		binary.LittleEndian.Uint64(record[88:96]) != uint64(len(inserted)) {
		t.Fatal("history entry blob references mismatch")
	}
	if len(entry.Allocations) != 7 || entry.Allocations[len(entry.Allocations)-1] != entry.Allocation {
		t.Fatalf("history allocation sequence has %d records", len(entry.Allocations))
	}
	for index := 1; index < len(entry.Allocations); index++ {
		if entry.Allocations[index-1].token >= entry.Allocations[index].token {
			t.Fatal("history records were not allocated in logical order")
		}
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 {
		t.Fatalf(
			"history close retained bytes: memory=%d governor=%d",
			memory.live, governor.SnapshotV1().ProcessBytes,
		)
	}
}

func TestTextSemanticReservationPhysicalLifecycle(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("a"), TextDocumentConfigV1{
			WindowHandle: 7, SemanticID: 11, InitialMonotonicNS: 1,
		},
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	semantic := document.root.semantic
	if semantic == nil || semantic.allocation.requested != TextSemanticReservationBytesV1 ||
		semantic.state != textSemanticPublishedStateV1 || semantic.handle == 0 ||
		semantic.windowHandle != 7 || semantic.semanticID != 11 ||
		semantic.documentGeneration != 1 || semantic.reservedSlotCount != 3 {
		t.Fatalf("initial semantic reservation = %+v", semantic)
	}
	block := memory.blockV1(t, semantic.allocation)
	if len(block) != int(TextSemanticReservationBytesV1) ||
		uint8(binary.LittleEndian.Uint64(block[0:8])) != textSemanticPublishedStateV1 ||
		binary.LittleEndian.Uint64(block[8:16]) != semantic.handle ||
		binary.LittleEndian.Uint64(block[16:24]) != 7 ||
		binary.LittleEndian.Uint64(block[24:32]) != 11 ||
		binary.LittleEndian.Uint64(block[32:40]) != 1 ||
		binary.LittleEndian.Uint32(block[40:44]) != semantic.requiredEventMask ||
		binary.LittleEndian.Uint32(block[44:48]) != 3 ||
		!bytes.Equal(block[56:88], semantic.digest[:]) ||
		!bytesAllZeroV1(block[88:128]) {
		t.Fatal("semantic reservation physical record mismatch")
	}
	published := memory.blockV1(t, document.root.published)
	if binary.LittleEndian.Uint64(published[160:168]) != semantic.handle {
		t.Fatal("published generation omitted semantic reservation")
	}
	oldPublication := document.publicationHandle
	lease, status := document.ClaimSnapshotV1(oldPublication, TextReaderDisplayV1)
	if status != TextStatusOKV1 {
		t.Fatalf("claim old publication = %s", status)
	}
	if _, status = document.ReplaceV1(
		1, 1, []byte("b"), TextHistoryTypeV1, testTextEditContextV1(document, 2),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	if status = document.CompleteSemanticReservationV1(
		oldPublication, semantic.handle,
	); status != TextStatusOKV1 {
		t.Fatalf("complete semantic reservation = %s", status)
	}
	if status = document.CompleteSemanticReservationV1(
		oldPublication, semantic.handle,
	); status != TextStatusStaleGenerationV1 {
		t.Fatalf("duplicate semantic completion = %s", status)
	}
	if document.semanticCredits != document.root.semantic.reservedSlotCount {
		t.Fatalf(
			"semantic credits = %d, want current reservation %d",
			document.semanticCredits, document.root.semantic.reservedSlotCount,
		)
	}
	if status = document.ReleaseSnapshotV1(lease); status != TextStatusOKV1 {
		t.Fatalf("release old publication = %s", status)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
	if document.semanticCredits != 0 || memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 {
		t.Fatalf(
			"terminal semantic ownership credits=%d memory=%d governor=%d",
			document.semanticCredits, memory.live, governor.SnapshotV1().ProcessBytes,
		)
	}
}

func assertHistoryBlobPhysicalV1(
	t *testing.T,
	document *DocumentV1,
	memory *testTextMemoryV1,
	blob textHistoryBlobV1,
	payload []byte,
) {
	t.Helper()
	wantDigest := sha256.Sum256(payload)
	if blob.Handle == 0 || blob.TotalBytes != uint64(len(payload)) || blob.Digest != wantDigest ||
		blob.Header.requested != TextBlobHeaderBytesV1 || len(blob.Chunks) != 2 {
		t.Fatal("history blob metadata mismatch")
	}
	header := memory.blockV1(t, blob.Header)
	if len(header) != int(TextBlobHeaderBytesV1) ||
		binary.LittleEndian.Uint32(header[0:4]) != 1 ||
		binary.LittleEndian.Uint32(header[4:8]) != uint32(TextBlobHeaderBytesV1) ||
		binary.LittleEndian.Uint64(header[8:16]) != blob.Handle ||
		binary.LittleEndian.Uint64(header[16:24]) != blob.Handle>>32 ||
		binary.LittleEndian.Uint64(header[24:32]) != blob.Chunks[0].Handle ||
		binary.LittleEndian.Uint64(header[32:40]) != blob.Chunks[len(blob.Chunks)-1].Handle ||
		binary.LittleEndian.Uint64(header[40:48]) != uint64(len(payload)) ||
		binary.LittleEndian.Uint32(header[48:52]) != uint32(len(blob.Chunks)) ||
		binary.LittleEndian.Uint32(header[52:56]) != 1 ||
		!bytes.Equal(header[56:88], document.identity.PrivacyDescriptorDigest[:]) ||
		!bytes.Equal(header[88:120], wantDigest[:]) ||
		!bytes.Equal(header[120:128], make([]byte, 8)) {
		t.Fatal("history blob header mismatch")
	}
	cursor := 0
	for index, chunk := range blob.Chunks {
		block := memory.blockV1(t, chunk.Allocation)
		end := cursor + int(chunk.Used)
		var previous, next uint64
		if index > 0 {
			previous = blob.Chunks[index-1].Handle
		}
		if index+1 < len(blob.Chunks) {
			next = blob.Chunks[index+1].Handle
		}
		chunkDigest := sha256.Sum256(payload[cursor:end])
		if len(block) != int(TextChunkBytesV1) ||
			binary.LittleEndian.Uint32(block[0:4]) != 1 ||
			binary.LittleEndian.Uint32(block[4:8]) != uint32(TextChunkBytesV1) ||
			binary.LittleEndian.Uint64(block[8:16]) != chunk.Handle ||
			binary.LittleEndian.Uint64(block[16:24]) != chunk.Handle>>32 ||
			binary.LittleEndian.Uint32(block[24:28]) != chunk.Used ||
			binary.LittleEndian.Uint32(block[28:32]) != 2 ||
			binary.LittleEndian.Uint64(block[32:40]) != next ||
			binary.LittleEndian.Uint64(block[40:48]) != previous ||
			!bytes.Equal(block[48:80], document.identity.PrivacyDescriptorDigest[:]) ||
			!bytes.Equal(block[80:112], chunkDigest[:]) ||
			!bytes.Equal(block[112:128], make([]byte, 16)) ||
			!bytes.Equal(block[128:128+chunk.Used], payload[cursor:end]) ||
			!bytes.Equal(block[128+chunk.Used:], make([]byte, TextLeafPayloadBytesV1-int(chunk.Used))) {
			t.Fatalf("history chunk %d mismatch", index)
		}
		cursor = end
	}
	if cursor != len(payload) {
		t.Fatalf("history blob reconstructed %d of %d bytes", cursor, len(payload))
	}
}

func TestSnapshotReaderDelaysRetirementAndEvidenceIsDigestOnly(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("old"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	before := document.SnapshotV1()
	uiLease, status := document.ClaimSnapshotV1(before.PublicationHandle, TextReaderUIV1)
	if status != TextStatusOKV1 {
		t.Fatalf("claim UI = %s", status)
	}
	evidenceLease, status := document.ClaimSnapshotV1(
		before.PublicationHandle, TextReaderEvidenceV1,
	)
	if status != TextStatusOKV1 {
		t.Fatalf("claim evidence = %s", status)
	}
	payload, readStatus := document.ReadSnapshotBytesV1(evidenceLease)
	if readStatus == TextStatusOKV1 || payload != nil {
		t.Fatal("evidence lease received plaintext")
	}
	if _, status = document.ReplaceV1(
		0, 3, []byte("new"), TextHistoryReplaceV1, testTextEditContextV1(document, 1),
	); status != TextStatusOKV1 {
		t.Fatalf("replace = %s", status)
	}
	if got := document.RetiredGenerationCountV1(); got != 1 {
		t.Fatalf("retired generations = %d, want 1", got)
	}
	if payload, readStatus := document.ReadSnapshotBytesV1(uiLease); readStatus != TextStatusOKV1 ||
		string(payload) != "old" {
		t.Fatalf("retired UI read status=%s payload=%q", readStatus, payload)
	}
	if status = document.ReleaseSnapshotV1(uiLease); status != TextStatusOKV1 {
		t.Fatalf("release UI = %s", status)
	}
	if got := document.RetiredGenerationCountV1(); got != 1 {
		t.Fatalf("evidence lease did not retain generation: %d", got)
	}
	if status = document.ReleaseSnapshotV1(evidenceLease); status != TextStatusOKV1 {
		t.Fatalf("release evidence = %s", status)
	}
	if got := document.RetiredGenerationCountV1(); got != 0 {
		t.Fatalf("released generation was not reclaimed: %d", got)
	}
	if status = document.ReleaseSnapshotV1(uiLease); status != TextStatusStaleGenerationV1 {
		t.Fatalf("stale release = %s", status)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("close = %s", status)
	}
}

func TestSnapshotPhysicalLeaseAndReaderSlotTransitions(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("snapshot"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	defer func() { _ = document.CloseV1() }()

	registry := document.currentReaders
	block := memory.blockV1(t, registry.allocation)
	if len(block) != int(TextSnapshotLeaseBytesV1+TextSnapshotReaderCountV1*TextReaderSlotBytesV1) {
		t.Fatalf("registry bytes = %d", len(block))
	}
	if got := binary.LittleEndian.Uint64(block[0:8]); uint8(got) != textSnapshotOpenStateV1 ||
		got>>16 != document.snapshotGeneration {
		t.Fatalf("lease control = %#x", got)
	}
	if binary.LittleEndian.Uint64(block[8:16]) != document.publicationHandle ||
		binary.LittleEndian.Uint64(block[16:24]) != document.root.rootHandle ||
		binary.LittleEndian.Uint32(block[24:28]) != uint32(document.root.metrics.UTF8Bytes) ||
		binary.LittleEndian.Uint32(block[28:32]) != TextSnapshotReaderCountV1 ||
		binary.LittleEndian.Uint32(block[64:68]) != uint32(TextSnapshotLeaseBytesV1) {
		t.Fatal("snapshot lease header mismatch")
	}
	for index := uint32(0); index < TextSnapshotReaderCountV1; index++ {
		offset := int(TextSnapshotLeaseBytesV1 + uint64(index)*TextReaderSlotBytesV1)
		got := binary.LittleEndian.Uint64(block[offset : offset+8])
		if textReaderStateV1(uint8(got)) != textReaderFreeV1 ||
			binary.LittleEndian.Uint64(block[offset+8:offset+16]) != uint64(index+1) {
			t.Fatalf("reader slot %d initial record mismatch", index)
		}
	}

	lease, status := document.ClaimSnapshotV1(document.publicationHandle, TextReaderUIV1)
	if status != TextStatusOKV1 {
		t.Fatalf("claim UI = %s", status)
	}
	block = memory.blockV1(t, registry.allocation)
	if got := binary.LittleEndian.Uint64(
		block[TextSnapshotLeaseBytesV1 : TextSnapshotLeaseBytesV1+8],
	); textReaderStateV1(uint8(got)) != textReaderClaimedV1 {
		t.Fatalf("claimed slot control = %#x", got)
	}
	if status = document.ReleaseSnapshotV1(lease); status != TextStatusOKV1 {
		t.Fatalf("release UI = %s", status)
	}
	block = memory.blockV1(t, registry.allocation)
	if got := binary.LittleEndian.Uint64(
		block[TextSnapshotLeaseBytesV1 : TextSnapshotLeaseBytesV1+8],
	); textReaderStateV1(uint8(got)) != textReaderReleasedV1 {
		t.Fatalf("released slot control = %#x", got)
	}
}

func TestSnapshotPhysicalControlDivergenceFailsStop(t *testing.T) {
	t.Run("claim", func(t *testing.T) {
		document, status := NewDocumentV1(
			testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
			[]byte("snapshot"), testTextDocumentConfigV1(),
		)
		if status != TextStatusOKV1 {
			t.Fatalf("new document = %s", status)
		}
		defer func() { _ = document.CloseV1() }()
		registry := document.currentReaders
		if err := document.withAllocationBytesV1(
			registry.allocation,
			func(block []byte) error {
				binary.LittleEndian.PutUint64(
					block[TextSnapshotLeaseBytesV1:TextSnapshotLeaseBytesV1+8],
					textReaderControlV1(textReaderRetiredV1, 1),
				)
				return nil
			},
		); err != nil {
			t.Fatalf("corrupt physical reader control: %v", err)
		}
		if _, status = document.ClaimSnapshotV1(
			document.publicationHandle, TextReaderDisplayV1,
		); status != TextStatusCorruptV1 {
			t.Fatalf("claim after physical divergence = %s", status)
		}
		if !document.corrupt {
			t.Fatal("physical claim divergence did not fail-stop document")
		}
	})

	t.Run("release", func(t *testing.T) {
		document, status := NewDocumentV1(
			testTextIdentityV1(), NewTextGovernorV1(), newTestTextMemoryV1(),
			[]byte("snapshot"), testTextDocumentConfigV1(),
		)
		if status != TextStatusOKV1 {
			t.Fatalf("new document = %s", status)
		}
		defer func() { _ = document.CloseV1() }()
		registry := document.currentReaders
		lease, status := document.ClaimSnapshotV1(
			document.publicationHandle, TextReaderDisplayV1,
		)
		if status != TextStatusOKV1 {
			t.Fatalf("claim = %s", status)
		}
		if err := document.withAllocationBytesV1(
			registry.allocation,
			func(block []byte) error {
				binary.LittleEndian.PutUint64(
					block[TextSnapshotLeaseBytesV1:TextSnapshotLeaseBytesV1+8],
					textReaderControlV1(textReaderRetiredV1, 1),
				)
				return nil
			},
		); err != nil {
			t.Fatalf("corrupt physical reader control: %v", err)
		}
		if status = document.ReleaseSnapshotV1(lease); status != TextStatusCorruptV1 {
			t.Fatalf("release after physical divergence = %s", status)
		}
		if !document.corrupt {
			t.Fatal("physical release divergence did not fail-stop document")
		}
	})
}

func TestDocumentCloseDrainsClaimedSnapshotBeforeScrub(t *testing.T) {
	governor := NewTextGovernorV1()
	memory := newTestTextMemoryV1()
	document, status := NewDocumentV1(
		testTextIdentityV1(), governor, memory, []byte("secret"), testTextDocumentConfigV1(),
	)
	if status != TextStatusOKV1 {
		t.Fatalf("new document = %s", status)
	}
	lease, status := document.ClaimSnapshotV1(
		document.SnapshotV1().PublicationHandle, TextReaderUIV1,
	)
	if status != TextStatusOKV1 {
		t.Fatalf("claim = %s", status)
	}
	if status = document.CloseV1(); status != TextStatusBusyV1 {
		t.Fatalf("close with claimed reader = %s", status)
	}
	payload, readStatus := document.ReadSnapshotBytesV1(lease)
	if readStatus != TextStatusOKV1 || string(payload) != "secret" {
		t.Fatalf("draining read status=%s payload=%q", readStatus, payload)
	}
	if status = document.ReleaseSnapshotV1(lease); status != TextStatusOKV1 {
		t.Fatalf("release = %s", status)
	}
	if status = document.CloseV1(); status != TextStatusOKV1 {
		t.Fatalf("terminal close = %s", status)
	}
	if memory.live != 0 || governor.SnapshotV1().ProcessBytes != 0 {
		t.Fatalf(
			"close retained bytes: memory=%d governor=%d",
			memory.live, governor.SnapshotV1().ProcessBytes,
		)
	}
}

func (memory *testTextMemoryV1) blockV1(
	t *testing.T,
	allocation textAllocationV1,
) []byte {
	t.Helper()
	memory.mu.Lock()
	defer memory.mu.Unlock()
	stored, ok := memory.allocations[allocation.token]
	if !ok || stored.requested != allocation.requested {
		t.Fatal("test allocation is absent")
	}
	start := stored.offset
	end := start + int(stored.requested)
	return append([]byte(nil), stored.storage[start:end]...)
}

func equalLeafRangesV1(left, right []TextLeafRangeV1) bool {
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

func packGraphemeAtomsQuadraticV1(
	atoms []uint16,
	beginsDocument bool,
	endsDocument bool,
) ([]TextLeafRangeV1, error) {
	if len(atoms) == 0 {
		if beginsDocument && endsDocument {
			return []TextLeafRangeV1{{}}, nil
		}
		return nil, ErrTextRopeLimitV1
	}
	prefix := make([]uint64, len(atoms)+1)
	for index, atomBytes := range atoms {
		if atomBytes == 0 || atomBytes > TextLeafPayloadBytesV1 {
			return nil, ErrTextGraphemeLimitV1
		}
		prefix[index+1] = prefix[index] + uint64(atomBytes)
	}
	const unreachable = int(^uint(0) >> 1)
	cost := make([]int, len(atoms)+1)
	pred := make([]int, len(atoms)+1)
	for index := 1; index < len(cost); index++ {
		cost[index] = unreachable
		pred[index] = -1
	}
	for end := 1; end <= len(atoms); end++ {
		for start := 0; start < end; start++ {
			bytes := prefix[end] - prefix[start]
			legal := bytes <= TextLeafPayloadBytesV1 &&
				(bytes >= TextLeafMinimumBytesV1 || end == start+1 ||
					(beginsDocument && start == 0) ||
					(endsDocument && end == len(atoms)))
			if !legal || cost[start] == unreachable {
				continue
			}
			candidate := cost[start] + 1
			if candidate < cost[end] || candidate == cost[end] && start > pred[end] {
				cost[end] = candidate
				pred[end] = start
			}
		}
	}
	if pred[len(atoms)] < 0 || cost[len(atoms)] > TextLeafCountLimitV1 {
		return nil, ErrTextRopeLimitV1
	}
	ranges := make([]TextLeafRangeV1, cost[len(atoms)])
	end := len(atoms)
	for index := len(ranges) - 1; index >= 0; index-- {
		start := pred[end]
		ranges[index] = TextLeafRangeV1{
			StartAtom: start, EndAtom: end, Bytes: uint32(prefix[end] - prefix[start]),
		}
		end = start
	}
	return ranges, nil
}
