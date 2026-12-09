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
