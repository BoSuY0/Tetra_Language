package memrt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64ActorChildPartialAbortCandidateV3ConstructorOriginsAndFence(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64ActorChildPartialAbortCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64ActorChildPartialAbortCandidateV3(
		identity,
		bindings,
		object,
	); err != nil {
		t.Fatal(err)
	}
	if len(object.Symbols) != 1 ||
		len(object.Data) != 0 ||
		object.Symbols[0].Name != ActorChildPartialStartupAbortSymbolV3 ||
		!object.Symbols[0].HasSignature ||
		object.Symbols[0].ParamSlots != 1 ||
		object.Symbols[0].ReturnSlots != 1 {
		t.Fatal("fixed separate token-in consumer or shared ownership differs")
	}
	for kind := 1; kind <= 6; kind++ {
		name := fmt.Sprintf("__rtm_actor_child_coordinator_partial_abort_return_%02d_v4", kind)
		found := 0
		for _, r := range object.Relocs {
			if r.Name == name && r.Kind == tobj.RelocFuncAddrDisp32 {
				found++
			}
		}
		if found != 1 {
			t.Fatal("six exact actual coordinator origins differ")
		}
	}
	code := object.Code
	// Observe the actual unconditional BUSY immediately before the real
	// admission2->CONSUMING3 CAS. This test does not execute either side.
	claim := []byte{0xb8, 2, 0, 0, 0, 0x41, 0xb8, 3, 0, 0, 0, 0xf0, 0x4c, 0x0f, 0xb1, 0x07}
	at := bytes.Index(code, claim)
	if at < 17 || code[at-7] != 0x48 || code[at-6] != 0x8b || code[at-5] != 0xbd {
		t.Fatal("actual oneuse admission claim absent")
	}
	fenceAt := at - 17
	if code[fenceAt] != 0xb8 ||
		binary.LittleEndian.Uint32(code[fenceAt+1:]) != uint32(runtimeabi.MemoryRuntimeV2StatusBusy) ||
		code[fenceAt+5] != 0xe9 {
		t.Fatal("actual mutation fence absent")
	}
	target := int64(fenceAt+10) + int64(int32(binary.LittleEndian.Uint32(code[fenceAt+6:])))
	if target <= 0 || target >= int64(fenceAt) {
		t.Fatal("BUSY bypasses the lock-releasing epilogue")
	}
	unmap := bytes.Index(code, []byte{0xb8, 11, 0, 0, 0, 0x0f, 0x05})
	inflight := []byte{
		0x48,
		0xb8,
		byte(runtimeabi.MemoryActorChildRowAbortInflightV1),
		0,
		0,
		0,
		0,
		0,
		0,
		0,
	}
	if unmap <= at || !bytes.Contains(code[at:unmap], inflight) {
		t.Fatal("irreversible claim/row state no longer precedes munmap")
	}
	if bytes.Contains(code, []byte{0x48, 0xc7, 0x87, 176, 0, 0, 0, 1, 0, 0, 0}) {
		t.Fatal("partial consumer writes complete176")
	}
}

func TestLinuxX64ActorChildPartialAbortCandidateV3RejectsSubstitution(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	original, err := BuildLinuxX64ActorChildPartialAbortCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		change func(*tobj.Object)
	}{
		{"complete-origin", func(o *tobj.Object) {
			for i := range o.Relocs {
				if o.Relocs[i].Name == "__rtm_actor_child_coordinator_partial_abort_return_06_v4" {
					o.Relocs[i].Name = "__rtm_actor_child_coordinator_abort_return_06_v3"
					return
				}
			}
			t.Fatal("origin absent")
		}},
		{"foreign-admission", func(o *tobj.Object) {
			for i := range o.Relocs {
				if o.Relocs[i].Name == KernelPartialStartupAdmissionSymbolV3 {
					o.Relocs[i].Name = KernelNormalStackCloneOwnerLedgerSymbolV2
					return
				}
			}
			t.Fatal("admission absent")
		}},
		{"shared-child-shift", func(o *tobj.Object) {
			for i := range o.Relocs {
				if o.Relocs[i].Name == ActorChildNativeLedgerSymbolV2 {
					o.Relocs[i].Addend = 128
					return
				}
			}
			t.Fatal("shared child absent")
		}},
		{"double-ledger", func(o *tobj.Object) {
			o.Data = make([]byte, 1280)
			o.Symbols = append(
				o.Symbols,
				tobj.Symbol{Name: ActorChildNativeLedgerSymbolV2, Section: tobj.SymbolSectionDataV1},
			)
		}},
		{"fake-return-slots", func(o *tobj.Object) { o.Symbols[0].ReturnSlots = 2 }},
		{"guard-bypass", func(o *tobj.Object) {
			pattern := []byte{0xb8, byte(runtimeabi.MemoryRuntimeV2StatusBusy), 0, 0, 0, 0xe9}
			at := bytes.LastIndex(o.Code, pattern)
			if at < 0 {
				t.Fatal("BUSY absent")
			}
			binary.LittleEndian.PutUint32(o.Code[at+6:], 0)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			o := actorNativeCopyObjectForTestV2(t, original)
			test.change(o)
			if err := ValidateLinuxX64ActorChildPartialAbortCandidateV3(identity, bindings, o); err == nil {
				t.Fatal("substituted cleanup authority accepted")
			}
		})
	}
	if err := ValidateLinuxX64ActorChildPartialAbortCandidateV3(identity, bindings, nil); err == nil {
		t.Fatal("absent consumer accepted")
	}
}

func partialAdmissionSerializedForTestV3(t *testing.T, remaining uint64, phase uint64) []byte {
	t.Helper()
	identity, bindings := actorNativeCatalogsForTestV2(t)
	_, descriptors, err := actorChildNativeConstructorContextV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 640)
	put := func(off int, value uint64) { binary.LittleEndian.PutUint64(raw[off:], value) }
	put(0, phase)
	put(8, 1)
	for _, off := range []int{16, 32, 80, 88, 96, 104, 112, 120} {
		put(off, 0x1000000+uint64(off)*4096)
	}
	put(24, 0x10000000001)
	put(40, 0x40000000001)
	put(48, runtimeabi.MemoryProcessRootDomainHandleV2)
	put(56, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	put(64, 0x100000003)
	put(72, 0x100000003)
	put(128, cloneStackIssuedActivationGenerationV2)
	put(136, cloneStackIssuedContextGenerationV2)
	put(144, 3)
	put(152, cloneStackIssuedActivationGenerationV2)
	put(160, 63)
	put(168, 31)
	put(184, 6)
	put(192, remaining)
	put(216, 1)
	put(224, 0x100000002)
	put(232, 1)
	var total, live, count uint64
	base := uint64(0x100000000)
	for index, d := range descriptors {
		off := 256 + index*64
		gen := (uint64(1) << 32) + uint64(index+1)
		put(off, base)
		put(off+8, d.Extent)
		put(off+16, gen)
		put(off+24, gen<<3|uint64(index+1))
		put(off+32, 0x100000003)
		put(off+40, 0x100000003)
		put(off+48, uint64(index+1)|uint64(d.GroupRank)<<32)
		put(off+56, uint64(d.EntryKind))
		total += d.Extent
		if remaining&(1<<index) != 0 {
			live += d.Extent
			count++
		}
		base += d.Extent + 4096
	}
	put(176, total)
	put(200, live)
	put(208, count)
	return raw
}

func TestKernelPartialStartupAdmissionSnapshotV3ConservationAndReplay(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	for _, remaining := range []uint64{63, 31, 15, 7, 3, 1, 0} {
		t.Run(fmt.Sprintf("reverse-mask-%d", remaining), func(t *testing.T) {
			phase := uint64(2)
			if remaining == 0 {
				phase = 4
			}
			raw := partialAdmissionSerializedForTestV3(t, remaining, phase)
			if err := ValidateKernelPartialStartupAdmissionSnapshotV3(
				identity,
				bindings,
				raw,
				phase,
			); err != nil {
				t.Fatal(err)
			}
		})
	}
	original := partialAdmissionSerializedForTestV3(t, 63, 2)
	for _, test := range []struct {
		name   string
		offset int
		value  uint64
	}{
		{"reissue-instance", 8, 2}, {
			"owner-fullgeneration-zero",
			40,
			0,
		}, {"truncated-activation", 128, 1}, {
			"activation-context-alias",
			136,
			cloneStackIssuedActivationGenerationV2,
		},
		{"wrong-lease", 152, 1}, {
			"complete-install-init",
			168,
			63,
		}, {"wrong-prefix", 232, 3}, {"reserved-word", 248, 1},
		{
			"out-of-order-subset",
			192,
			62,
		}, {"double-credit", 200, 0}, {"block-underflow", 208, 5}, {"false-consumed", 0, 4},
		{"truncated-map-generation", 272, 1}, {"foreign-kind", 304, 2}, {
			"duplicate-map-base",
			320,
			0x100000000,
		},
		{"stale-token", 280, 1}, {"wrong-extent", 264, 4096}, {"negative-class-positive-cause", 144, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := append([]byte(nil), original...)
			binary.LittleEndian.PutUint64(raw[test.offset:], test.value)
			phase := uint64(2)
			if test.offset == 0 {
				phase = test.value
			}
			if err := ValidateKernelPartialStartupAdmissionSnapshotV3(
				identity,
				bindings,
				raw,
				phase,
			); err == nil {
				t.Fatal("invalid serialized subset/conservation accepted")
			}
		})
	}
	for _, phase := range []uint64{kernelPartialConsumingV3, kernelPartialPoisonedV3} {
		raw := partialAdmissionSerializedForTestV3(t, 63, phase)
		if err := ValidateKernelPartialStartupAdmissionSnapshotV3(
			identity,
			bindings,
			raw,
			phase,
		); err != nil {
			t.Fatal(err)
		}
		if err := ValidateKernelPartialStartupAdmissionSnapshotV3(
			identity,
			bindings,
			raw,
			kernelPartialAdmittedV3,
		); err == nil {
			t.Fatal("ambiguous state can replay admitted state")
		}
	}
	// All rows here are serialized geometry fixtures only. Their addresses,
	// phases and charges do not establish a successful native cleanup.
}
