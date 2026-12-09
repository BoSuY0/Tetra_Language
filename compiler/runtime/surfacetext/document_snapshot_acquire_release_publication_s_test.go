package surfacetext

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"testing"
)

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
