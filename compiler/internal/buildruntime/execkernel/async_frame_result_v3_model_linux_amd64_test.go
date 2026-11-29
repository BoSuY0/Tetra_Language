package execkernel_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

type asyncFrameResultModelOpV3 struct {
	op execkernel.AsyncFrameResultOpV3ForTest
}

type asyncFrameResultModelDumpV3 struct {
	status     runtimeabi.AsyncFrameNativeStatusV3
	rdx, r8    uint64
	r9         uint64
	claim      []byte
	frame      []byte
	ledger     []uint64
	queryCount uint64
}

func TestAsyncFrameResultV3GoModelMatchesNative(t *testing.T) {
	generation := uint64(execkernel.AsyncFrameResultGenerationForTestV3)
	domain := uint64(execkernel.AsyncFrameResultDomainForTestV3)
	wrong := uint64(execkernel.AsyncFrameResultWrongDomainForTestV3)
	op := func(
		operation runtimeabi.AsyncFrameNativeOperationV3,
		gen, dom uint64,
		value int64,
	) asyncFrameResultModelOpV3 {
		return asyncFrameResultModelOpV3{op: execkernel.AsyncFrameResultOpV3ForTest{
			Operation: operation, Generation: gen, Domain: dom, Value: uint64(value),
		}}
	}
	suspend := asyncFrameResultModelOpV3{}
	resume := runtimeabi.AsyncFrameNativeOperationResumeV3
	fail := runtimeabi.AsyncFrameNativeOperationFailV3
	cancel := runtimeabi.AsyncFrameNativeOperationCancelV3
	destroy := runtimeabi.AsyncFrameNativeOperationDestroyV3
	sequences := []struct {
		name string
		ops  []asyncFrameResultModelOpV3
	}{
		{"refusals_then_destroy", []asyncFrameResultModelOpV3{
			suspend,
			op(resume, generation+1, domain, 5),
			op(resume, generation, wrong, 6),
			op(resume, generation, domain, 0x5eed),
			op(resume, generation, domain, 7),
			op(destroy, generation, domain, 0),
			op(resume, generation, domain, 8),
		}},
		{"cancel_then_after_release", []asyncFrameResultModelOpV3{
			suspend,
			op(cancel, generation+1, domain, 0),
			op(cancel, generation, wrong, 0),
			op(cancel, generation, domain, 0),
			op(resume, generation, domain, 9),
			op(cancel, generation, domain, 0),
		}},
		{"resume_min_then_fail", []asyncFrameResultModelOpV3{
			suspend,
			op(resume, generation, domain, math.MinInt64),
			op(fail, generation, domain, 0),
		}},
		{"running_refusals_then_destroy", []asyncFrameResultModelOpV3{
			suspend,
			op(resume, generation, domain, -1),
			op(cancel, generation, domain, 0),
			op(destroy, generation, wrong, 0),
			op(fail, generation, wrong, 0),
			op(destroy, generation, domain, 0),
		}},
		{"stale_generation_order", []asyncFrameResultModelOpV3{
			suspend,
			op(resume, generation, domain, math.MaxInt64),
			op(resume, generation+1, domain, 10),
			op(cancel, generation+1, domain, 0),
			op(destroy, generation, domain, 0),
			op(resume, generation+1, domain, 11),
		}},
		// No suspend: a virgin claim cell has a zero header, which native
		// validates before the generation, so resume and cancel are
		// InvalidArgument (not StaleLease) even with the live generation or a
		// zero generation.
		{"no_suspend_virgin", []asyncFrameResultModelOpV3{
			op(resume, generation, domain, 7),
			op(cancel, generation, domain, 0),
			op(resume, 0, domain, 8),
		}},
	}
	for _, value := range []int64{0, 1, -1, 42, math.MinInt64, math.MaxInt64} {
		sequences = append(sequences, struct {
			name string
			ops  []asyncFrameResultModelOpV3
		}{"value", []asyncFrameResultModelOpV3{
			suspend,
			op(resume, generation, domain, value),
			op(destroy, generation, domain, 0),
		}})
	}
	compared := 0
	for _, sequence := range sequences {
		t.Run(sequence.name, func(t *testing.T) {
			ops := make([]execkernel.AsyncFrameResultOpV3ForTest, len(sequence.ops))
			for index, entry := range sequence.ops {
				ops[index] = entry.op
			}
			native := execkernel.AsyncFrameResultNativeTraceForTestV3(t, ops)
			model := asyncFrameResultModelTraceV3(t, ops, native[0])
			// The frame allocation is caller memory until a suspend adopts it;
			// before that the model's claim renders the frame as zero while the
			// native harness still holds its pre-loaded caller bytes. Compare the
			// frame image only from the first suspend onward; the claim image,
			// status, ledger and returns are compared for every op.
			firstSuspend := -1
			for index := range sequence.ops {
				if sequence.ops[index].op.Operation == 0 {
					firstSuspend = index
					break
				}
			}
			for index, entry := range sequence.ops {
				got := asyncFrameResultNativeDumpV3(t, native[index])
				want := model[index]
				if !bytes.Equal(got.claim, want.claim) {
					t.Fatalf("op %d %+v: claim image differs\nnative %x\nmodel  %x",
						index, entry.op, got.claim, want.claim)
				}
				if firstSuspend >= 0 && index >= firstSuspend &&
					!bytes.Equal(got.frame, want.frame) {
					t.Fatalf("op %d %+v: frame image differs\nnative %x\nmodel  %x",
						index, entry.op, got.frame, want.frame)
				}
				if !equalUint64sV3(got.ledger, want.ledger) || got.queryCount != want.queryCount {
					t.Fatalf("op %d: ledger %v/%d, model %v/%d",
						index, got.ledger, got.queryCount, want.ledger, want.queryCount)
				}
				isResume := entry.op.Operation == resume
				if got.status != want.status {
					t.Fatalf("op %d %+v: status native %d, model %d",
						index, entry.op, got.status, want.status)
				}
				if isResume && (got.rdx != want.rdx || got.r8 != want.r8 || got.r9 != want.r9) {
					t.Fatalf("op %d: returns native %#x/%#x/%#x, model %#x/%#x/%#x", index,
						got.rdx, got.r8, got.r9, want.rdx, want.r8, want.r9)
				}
				compared++
			}
		})
	}
	t.Logf("Go model matches native: %d ops byte and return equal; a never-suspended "+
		"claim is InvalidArgument, a stale generation on a live claim is StaleLease, "+
		"both checked before the state", compared)
}

func asyncFrameResultNativeDumpV3(
	t *testing.T,
	dump execkernel.AsyncFrameResultDumpV3ForTest,
) asyncFrameResultModelDumpV3 {
	t.Helper()
	contract := execkernel.AsyncFrameResultContractForTestV3(t)
	claim := execkernel.AsyncFrameResultClaimDataForTestV3
	frame := execkernel.AsyncFrameResultFrameDataForTestV3
	ledgerAt := execkernel.AsyncFrameResultLedgerDataForTestV3
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(dump.Data[at : at+8]) }
	ledger := make([]uint64, word(ledgerAt))
	for index := range ledger {
		ledger[index] = word(ledgerAt + 8 + index*8)
	}
	return asyncFrameResultModelDumpV3{
		status: runtimeabi.AsyncFrameNativeStatusV3(dump.Status),
		rdx:    dump.RDX, r8: dump.R8, r9: dump.R9,
		claim:      dump.Data[claim : claim+runtimeabi.AsyncFrameNativeClaimBytesV3],
		frame:      dump.Data[frame : frame+int(contract.AllocationBytesV3())],
		ledger:     ledger,
		queryCount: word(execkernel.AsyncFrameResultQueryCountDataForTestV3),
	}
}

// asyncFrameResultModelTraceV3 replays ops on the Go model with the native
// harness identity, entries and stubs: cleanup logs index+1, release logs the
// drop_begin and drop_finish markers, and the verifier counts accepted queries.
func asyncFrameResultModelTraceV3(
	t *testing.T,
	ops []execkernel.AsyncFrameResultOpV3ForTest,
	first execkernel.AsyncFrameResultDumpV3ForTest,
) []asyncFrameResultModelDumpV3 {
	t.Helper()
	contract := execkernel.AsyncFrameResultContractForTestV3(t)
	claim, err := actorsrt.NewAsyncFrameClaimV3(contract)
	if err != nil {
		t.Fatal(err)
	}
	framePointer := binary.LittleEndian.Uint64(first.Data[execkernel.
		AsyncFrameResultClaimDataForTestV3+runtimeabi.AsyncFrameClaimFramePointerOffsetV3:])
	identity := actorsrt.AsyncFrameClaimIdentityV3{
		FrameGeneration:   execkernel.AsyncFrameResultGenerationForTestV3,
		FramePointer:      framePointer,
		AllocationToken:   execkernel.AsyncFrameResultTokenForTestV3,
		UsableBytes:       uint64(contract.AllocationBytesV3()),
		OwnerHandle:       execkernel.AsyncFrameResultOwnerForTestV3,
		OwnerGeneration:   execkernel.AsyncFrameResultOwnerGenForTestV3,
		TaskRow:           execkernel.AsyncFrameResultTaskRowForTestV3,
		MappingGeneration: execkernel.AsyncFrameResultMappingForTestV3,
	}
	entries := make([]actorsrt.AsyncFrameClaimEntryV3, 3)
	for index := range entries {
		entries[index] = actorsrt.AsyncFrameClaimEntryV3{
			Live: true, Value: uint64(0x600000 + index*16),
			AllocationToken: uint64(21 + index), DescriptorTag: uint64(31 + index),
		}
	}
	want := runtimeabi.MemoryDomainBindingV1{
		DomainHandle:       execkernel.AsyncFrameResultDomainForTestV3,
		AllocatorAuthority: execkernel.AsyncFrameResultAuthorityForTestV3,
	}
	var ledger []uint64
	queries := uint64(0)
	verify := func(
		got actorsrt.AsyncFrameClaimIdentityV3,
		pair runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		if got != identity || pair != want {
			return runtimeabi.AsyncFrameNativeIdentityMismatchV3
		}
		queries++
		return runtimeabi.AsyncFrameNativeOKV3
	}
	var operation runtimeabi.AsyncFrameNativeOperationV3
	cleanup := func(
		index uint32,
		got runtimeabi.AsyncFrameNativeOperationV3,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		if got != operation {
			return runtimeabi.AsyncFrameNativeCorruptV3
		}
		ledger = append(ledger, uint64(index)+1)
		return runtimeabi.AsyncFrameNativeOKV3
	}
	release := func(
		actorsrt.AsyncFrameClaimIdentityV3,
		runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		ledger = append(ledger, 100, 101)
		return runtimeabi.AsyncFrameNativeOKV3
	}
	var lease *actorsrt.AsyncFrameResumeLeaseV3
	dumps := make([]asyncFrameResultModelDumpV3, len(ops))
	for index, op := range ops {
		pair := runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       op.Domain,
			AllocatorAuthority: want.AllocatorAuthority,
		}
		operation = op.Operation
		var dump asyncFrameResultModelDumpV3
		switch op.Operation {
		case 0:
			dump.status = claim.SuspendV3(identity, entries, want, verify)
		case runtimeabi.AsyncFrameNativeOperationResumeV3:
			next, value, status := claim.ResumeResultV3(op.Generation, int64(op.Value), pair,
				verify)
			dump.status, dump.r9 = status, uint64(value)
			if status == runtimeabi.AsyncFrameNativeOKV3 {
				lease = next
				dump.rdx = pair.DomainHandle
				dump.r8 = pair.AllocatorAuthority
			}
		case runtimeabi.AsyncFrameNativeOperationFailV3:
			dump.status = claim.FailV3(lease, pair, verify, cleanup, release)
		case runtimeabi.AsyncFrameNativeOperationDestroyV3:
			dump.status = claim.DestroyV3(lease, pair, verify, cleanup, release)
		case runtimeabi.AsyncFrameNativeOperationCancelV3:
			dump.status = claim.CancelV3(op.Generation, pair, verify, cleanup, release)
		default:
			t.Fatalf("model op %d", op.Operation)
		}
		image := claim.ClaimImageV3()
		dump.claim = image[:]
		dump.frame = claim.FrameImageV3()
		dump.ledger = append([]uint64{}, ledger...)
		dump.queryCount = queries
		dumps[index] = dump
	}
	return dumps
}

func equalUint64sV3(left, right []uint64) bool {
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
