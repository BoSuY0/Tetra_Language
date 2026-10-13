package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestKernelDeadlineInternalOwnerV2AuthoredContract(t *testing.T) {
	const digestHex = "683097993cecda31e25f757122f0be34b30f0df99a7a03552fbbe6737f61a27f"
	const entryID = "cd97f724303630e937574fc13c5177d52053c321c65bb8ed825ba64c3ab87583"
	if KernelDeadlineInternalOwnerBytesV2 != 192 || KernelDeadlineInternalOwnerAlignmentV2 != 64 ||
		KernelDeadlineInternalOwnerKindV2 != 1 || KernelDeadlineInternalOwnerInstanceV2 != 1 ||
		KernelDeadlineInternalOwnerControlGenerationV2 != 1 ||
		KernelDeadlineInternalOwnerContractPreimageBytesV2 != 2018 ||
		KernelDeadlineInternalOwnerContractSHA256V2 != digestHex {
		t.Fatal("private owner geometry or authored identity changed")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path unavailable")
	}
	path := filepath.Join(
		filepath.Dir(file),
		"..",
		"..",
		"..",
		"docs",
		"architecture",
		"kernel_deadline_internal_owner_successor_v2.md",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	const opening = "```text\n"
	const closing = "```\n<!-- TETRA-AUTHORITY-DIGEST-V1\n"
	if strings.Count(doc, opening) != 1 || strings.Count(doc, closing) != 1 {
		t.Fatal("authored private identity block is missing or ambiguous")
	}
	start := strings.Index(doc, opening) + len(opening)
	end := strings.Index(doc[start:], closing)
	if end < 0 {
		t.Fatal("authored private identity block is not closed")
	}
	preimage := doc[start : start+end]
	if len(preimage) != 2018 || preimage != KernelDeadlineInternalOwnerContractPreimageV2() {
		t.Fatal("authored final-LF preimage differs from the private ABI")
	}
	digest := sha256.Sum256([]byte(preimage))
	if hex.EncodeToString(digest[:]) != digestHex ||
		digest != KernelDeadlineInternalOwnerContractDigestV2() {
		t.Fatal("authored private contract SHA-256 differs")
	}
	wantMarker := closing + "entry_id=" + entryID + "\npayload_sha256=" + digestHex + "\n-->\n"
	if !strings.HasPrefix(doc[start+end:], wantMarker) {
		t.Fatal("document authority metadata does not bind the exact authored preimage")
	}
}

func TestKernelDeadlineInternalOwnerV2FixedFullControlAndInstance(t *testing.T) {
	phases := []KernelDeadlineInternalOwnerPhaseV2{
		KernelDeadlineInternalOwnerVirginV2, KernelDeadlineInternalOwnerCreatingV2,
		KernelDeadlineInternalOwnerOpenV2, KernelDeadlineInternalOwnerQuiescingV2,
		KernelDeadlineInternalOwnerClosedV2, KernelDeadlineInternalOwnerRetiredV2,
	}
	for index, phase := range phases {
		want := uint64(0)
		if index != 0 {
			want = uint64(1)<<32 | uint64(index)
		}
		if word, ok := KernelDeadlineInternalOwnerControlV2(phase); !ok || word != want {
			t.Fatalf("phase %d: control %#x, valid %v; want %#x", phase, word, ok, want)
		}
	}
	for _, phase := range []KernelDeadlineInternalOwnerPhaseV2{6, 255} {
		if word, ok := KernelDeadlineInternalOwnerControlV2(phase); ok || word != 0 {
			t.Fatalf("invalid phase %d produced control %#x", phase, word)
		}
	}
	for _, generation := range []uint32{0, 2, ^uint32(0)} {
		t.Run(fmt.Sprintf("control-generation-%d", generation), func(t *testing.T) {
			raw := deadlinePrivateSnapshotTestV2(t, KernelDeadlineInternalOwnerOpenV2)
			binary.LittleEndian.PutUint64(raw[0:8], uint64(generation)<<32|2)
			if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
				t.Fatal("substituted or wrapping control generation accepted")
			}
		})
	}
	for _, instance := range []uint64{0, 2, (uint64(1) << 32) | 1, (uint64(1) << 63) | 1, ^uint64(0)} {
		t.Run(fmt.Sprintf("full-instance-%016x", instance), func(t *testing.T) {
			raw := deadlinePrivateSnapshotTestV2(t, KernelDeadlineInternalOwnerOpenV2)
			binary.LittleEndian.PutUint64(raw[24:32], instance)
			if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
				t.Fatal("nonvirgin, repeated, truncated or wrapping instance accepted")
			}
		})
	}
	for bit := uint(8); bit < 32; bit++ {
		t.Run(fmt.Sprintf("reserved-control-bit-%d", bit), func(t *testing.T) {
			raw := deadlinePrivateSnapshotTestV2(t, KernelDeadlineInternalOwnerOpenV2)
			binary.LittleEndian.PutUint64(raw[0:8], (uint64(1)<<32)|2|(uint64(1)<<bit))
			if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
				t.Fatal("reserved control bit accepted")
			}
		})
	}
}

func TestKernelDeadlineInternalOwnerV2SnapshotMutationRefusals(t *testing.T) {
	valid := deadlinePrivateSnapshotTestV2(t, KernelDeadlineInternalOwnerOpenV2)
	for _, raw := range [][]byte{nil, valid[:191], append(append([]byte(nil), valid...), 0)} {
		if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
			t.Fatal("serialized extent other than exactly 192 bytes accepted")
		}
	}
	for _, phase := range []KernelDeadlineInternalOwnerPhaseV2{0, 1, 3, 4, 5, 6, 255} {
		if ValidateKernelDeadlineInternalOwnerSnapshotV2(valid, phase) == nil {
			t.Fatalf("OPEN snapshot accepted as phase %d", phase)
		}
	}
	type snapshotMutation struct {
		name string
		edit func([]byte)
	}
	mutations := []snapshotMutation{
		{"token-zero", func(raw []byte) { binary.LittleEndian.PutUint64(raw[8:16], 0) }},
		{"token-public-slot", func(raw []byte) { raw[8] = 1 }},
		{"token-high-bit", func(raw []byte) { raw[15] ^= 0x80 }},
		{"kind-zero", func(raw []byte) { binary.LittleEndian.PutUint32(raw[16:20], 0) }},
		{"kind-substitution", func(raw []byte) { binary.LittleEndian.PutUint32(raw[16:20], 2) }},
		{"lifecycle-state", func(raw []byte) { raw[48] = 2 }},
		{"lifecycle-generation-zero", func(raw []byte) { binary.LittleEndian.PutUint64(raw[48:56], 3) }},
		{"pid-zero", func(raw []byte) { binary.LittleEndian.PutUint32(raw[80:84], 0) }},
		{"tid-substitution", func(raw []byte) { binary.LittleEndian.PutUint32(raw[84:88], 0x1235) }},
	}
	for _, offset := range []int{32, 40, 64, 88, 112} {
		offset := offset
		mutations = append(mutations,
			snapshotMutation{fmt.Sprintf("zero-address-%d", offset), func(raw []byte) {
				binary.LittleEndian.PutUint64(raw[offset:offset+8], 0)
			}},
			snapshotMutation{
				fmt.Sprintf("unaligned-address-%d", offset),
				func(raw []byte) { raw[offset] = 1 },
			},
		)
	}
	mutations = append(mutations, snapshotMutation{"arena-not-page-aligned", func(raw []byte) {
		binary.LittleEndian.PutUint64(raw[64:72], 0x30000040)
	}})
	for _, offset := range []int{56, 72, 96, 104} {
		offset := offset
		mutations = append(
			mutations,
			snapshotMutation{fmt.Sprintf("zero-full-generation-%d", offset), func(raw []byte) {
				binary.LittleEndian.PutUint64(raw[offset:offset+8], 0)
			}},
		)
	}
	for _, sequence := range []uint64{3, (uint64(1) << 32) | 2, ^uint64(0)} {
		sequence := sequence
		mutations = append(
			mutations,
			snapshotMutation{fmt.Sprintf("sequence-%016x", sequence), func(raw []byte) {
				binary.LittleEndian.PutUint64(raw[120:128], sequence)
			}},
		)
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			raw := append([]byte(nil), valid...)
			mutation.edit(raw)
			if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
				t.Fatal("mutated serialized owner accepted")
			}
		})
	}
	for bit := uint(0); bit < 32; bit++ {
		raw := append([]byte(nil), valid...)
		binary.LittleEndian.PutUint32(raw[20:24], uint32(1)<<bit)
		if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
			t.Fatalf("kind reserved bit %d accepted", bit)
		}
	}
	for bit := uint(8); bit < 16; bit++ {
		raw := append([]byte(nil), valid...)
		raw[48+int(bit/8)] ^= byte(1 << (bit % 8))
		if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
			t.Fatalf("lifecycle reserved bit %d accepted", bit)
		}
	}
	for offset := 160; offset < 192; offset++ {
		raw := append([]byte(nil), valid...)
		raw[offset] ^= 1
		if ValidateKernelDeadlineInternalOwnerSnapshotV2(raw, KernelDeadlineInternalOwnerOpenV2) == nil {
			t.Fatalf("contract digest mutation at byte %d accepted", offset)
		}
	}
}

func TestKernelDeadlineInternalOwnerV2SerializedStructureIsNotNativeEvidence(t *testing.T) {
	// These aligned numbers are invented test data. No native frame, issued role,
	// lifecycle, clone, FD, or one-use authority exists in this test.
	raw := deadlinePrivateSnapshotTestV2(t, KernelDeadlineInternalOwnerOpenV2)
	want := append([]byte(nil), raw...)
	for attempt := 0; attempt < 2; attempt++ {
		if err := ValidateKernelDeadlineInternalOwnerSnapshotV2(
			raw,
			KernelDeadlineInternalOwnerOpenV2,
		); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(raw, want) {
		t.Fatal("structural validation consumed or changed serialized data")
	}
	// Nonzero full64 native generations must not be reduced to their low32 bits.
	for _, offset := range []int{56, 72, 96, 104} {
		high := append([]byte(nil), raw...)
		binary.LittleEndian.PutUint64(high[offset:offset+8], uint64(1)<<63)
		if err := ValidateKernelDeadlineInternalOwnerSnapshotV2(
			high,
			KernelDeadlineInternalOwnerOpenV2,
		); err != nil {
			t.Fatalf("full64-only generation at %d was truncated: %v", offset, err)
		}
	}
	high := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint64(high[48:56], (uint64(1)<<63)|3)
	if err := ValidateKernelDeadlineInternalOwnerSnapshotV2(
		high,
		KernelDeadlineInternalOwnerOpenV2,
	); err != nil {
		t.Fatalf("full lifecycle generation was truncated: %v", err)
	}
	for _, phase := range []KernelDeadlineInternalOwnerPhaseV2{
		KernelDeadlineInternalOwnerQuiescingV2,
		KernelDeadlineInternalOwnerClosedV2,
		KernelDeadlineInternalOwnerRetiredV2,
	} {
		terminal := deadlinePrivateSnapshotTestV2(t, phase)
		if phase == KernelDeadlineInternalOwnerRetiredV2 {
			for offset := 128; offset < 160; offset += 8 {
				binary.LittleEndian.PutUint64(terminal[offset:offset+8], 0)
			}
		}
		if err := ValidateKernelDeadlineInternalOwnerSnapshotV2(terminal, phase); err != nil {
			t.Fatalf("phase %d geometry: %v", phase, err)
		}
		if ValidateKernelDeadlineInternalOwnerSnapshotV2(
			terminal,
			KernelDeadlineInternalOwnerOpenV2,
		) == nil {
			t.Fatalf("phase %d accepted as reusable OPEN", phase)
		}
		if phase != KernelDeadlineInternalOwnerRetiredV2 {
			continue
		}
		for offset := 128; offset < 160; offset += 8 {
			changed := append([]byte(nil), terminal...)
			binary.LittleEndian.PutUint64(changed[offset:offset+8], EncodeKernelHandleV1(1, 1))
			if ValidateKernelDeadlineInternalOwnerSnapshotV2(changed, phase) == nil {
				t.Fatalf("RETIRED retained a handle at %d", offset)
			}
		}
		for _, sequence := range []uint64{0, 1, 3, (uint64(1) << 32) | 2, ^uint64(0)} {
			changed := append([]byte(nil), terminal...)
			binary.LittleEndian.PutUint64(changed[120:128], sequence)
			if ValidateKernelDeadlineInternalOwnerSnapshotV2(changed, phase) == nil {
				t.Fatalf("RETIRED accepted sequence %#x", sequence)
			}
		}
	}
}

func TestKernelDeadlineInternalOwnerV2PrivateTokenRejectsPublicConsumers(t *testing.T) {
	private := uint64(KernelDeadlineInternalOwnerTokenValueV2)
	if private != 0x444c4e3200000000 || uint32(private) != 0 ||
		!IsKernelDeadlineInternalOwnerTokenV2(KernelDeadlineInternalOwnerTokenV2(private)) {
		t.Fatal("private token no longer has its exact slot-zero identity")
	}
	if _, _, ok := DecodeKernelHandleV1(private); ok {
		t.Fatal("private token decoded as a public Kernel handle")
	}
	for _, value := range []uint64{
		0,
		private | 1,
		private ^ (uint64(1) << 63),
		EncodeKernelHandleV1(1, 1),
	} {
		if IsKernelDeadlineInternalOwnerTokenV2(KernelDeadlineInternalOwnerTokenV2(value)) {
			t.Fatalf("private token accepted substitution %#x", value)
		}
	}
	public := EncodeKernelHandleV1(1, 1)
	for index, profile := range []struct {
		name   string
		source FdAdmissionSourceV1
		class  FdCapabilityClassV1
		access FdCapabilityAccessV1
		flags  FdInternalSourceFlagV1
	}{
		{
			"control",
			FdAdmissionKernelEventfdV1,
			FdCapabilityClassEventfdV1,
			FdCapabilityAccessReadWriteV1,
			FdInternalDeadlineControlV1,
		},
		{
			"timer",
			FdAdmissionKernelTimerfdV1,
			FdCapabilityClassTimerfdV1,
			FdCapabilityAccessReadV1,
			FdInternalDeadlineTimerV1,
		},
	} {
		t.Run(profile.name, func(t *testing.T) {
			identity := KernelDeadlinePrivateFDIdentityTemplateV2(index == 1)
			digest := sha256.Sum256(identity[:])
			capability, err := NewFdCapabilityV1(41, profile.class, profile.access, 1)
			if err != nil {
				t.Fatal(err)
			}
			control := capability.Record.Control.Load()
			if err := capability.BindAuthorityV1(
				private,
				digest,
				uint32(profile.flags),
			); err == nil ||
				!strings.HasPrefix(err.Error(), "FDCAP1021") {
				t.Fatalf("public authority binding did not reject the private owner: %v", err)
			}
			if capability.Record.Control.Load() != control || capability.Record.OwnerDomainHandle != 0 ||
				capability.Record.IdentityDigest != ([32]byte{}) || capability.Record.Flags != 0 {
				t.Fatal("rejected private owner mutated public capability authority")
			}
			if err := capability.BindAuthorityV1(public, digest, uint32(profile.flags)); err != nil {
				t.Fatalf("unchanged public authority baseline failed: %v", err)
			}
			admission, err := NewFdAdmissionModelV1(uint32(index), 1)
			if err != nil {
				t.Fatal(err)
			}
			free := admission.Record.Control.Load()
			if handle, err := admission.ReserveV1(
				profile.source,
				profile.class,
				profile.access,
				private,
				0,
				0,
				41,
				profile.flags,
			); err == nil || handle != 0 ||
				!strings.HasPrefix(err.Error(), "FDADM1003") {
				t.Fatalf("public admission did not reject private owner: handle %#x, error %v", handle, err)
			}
			if admission.Record.Control.Load() != free || admission.Record.RawFD != -1 ||
				admission.Record.SourceKind != 0 || admission.Record.OwnerDomainHandle != 0 {
				t.Fatal("rejected private admission changed its FREE record")
			}
			if handle, err := admission.ReserveV1(
				profile.source,
				profile.class,
				profile.access,
				public,
				0,
				0,
				41,
				profile.flags,
			); err != nil ||
				handle != EncodeKernelHandleV1(1, uint32(index)+1) {
				t.Fatalf("unchanged public admission baseline failed: handle %#x, error %v", handle, err)
			}
		})
	}
	for _, field := range []string{"domain", "capability"} {
		t.Run("Reactor-"+field, func(t *testing.T) {
			value := deadlinePrivatePublicReactorTestV2()
			if err := ValidateKernelReactorDescriptorTemplateV1(value); err != nil {
				t.Fatalf("public Reactor baseline: %v", err)
			}
			if field == "domain" {
				value.DomainHandle = private
			} else {
				value.FDCapabilityHandle = private
			}
			if ValidateKernelReactorDescriptorTemplateV1(value) == nil {
				t.Fatal("public Reactor descriptor consumed the private token")
			}
		})
		t.Run("Blocking-"+field, func(t *testing.T) {
			value := deadlinePrivatePublicBlockingTestV2()
			if err := ValidateKernelBlockingDescriptorTemplateV1(value); err != nil {
				t.Fatalf("public Blocking baseline: %v", err)
			}
			if field == "domain" {
				value.DomainHandle = private
			} else {
				value.FDCapabilityHandle = private
			}
			if ValidateKernelBlockingDescriptorTemplateV1(value) == nil {
				t.Fatal("public Blocking descriptor consumed the private token")
			}
		})
	}
}

func TestKernelDeadlineInternalOwnerV2ExactIdentityTemplates(t *testing.T) {
	// These are frozen host templates and known-answer hashes. They are not an
	// admission, an installed capability, or positive native ownership evidence.
	for _, profile := range []struct {
		name              string
		timer             bool
		parameterPreimage string
		parameterSHA      string
		identityHex       string
		identitySHA       string
	}{
		{"control", false,
			"KernelDeadlinePrivateControlParamsV2|" +
				"eventfd2_init0_flags00080800_internal1_READ40000019_public_descriptor0\n",
			"1553bd4ebef09732c42325158e4b85caa4072b977f9810b9f0d95c7909b2721f",
			"0600000001000000010000000800000000000000324e4c44030000000008080001000000000000000100000000000" +
				"000683097993cecda31e25f757122f0be34b30f0df99a7a03552fbbe6737f61a27f1553bd4ebef09732c42325158" +
				"e4b85caa4072b977f9810b9f0d95c7909b2721f",
			"9366f46d3e62e8a6711636f61ba36a4337041e19fa60d880c95c1a6ec89528a2"},
		{"timer", true,
			"KernelDeadlinePrivateTimerParamsV2|" +
				"timerfd_create_CLOCK_MONOTONIC1_flags00080800_internal2_READ40000019_public_descriptor0\n",
			"232d0eb37443d154867afc54452ce0cb6e0f0ef6107695fd2c263020b3b54f4d",
			"0200000002000000010000000600000000000000324e4c44010000000008080002000000000000000100000000000" +
				"000683097993cecda31e25f757122f0be34b30f0df99a7a03552fbbe6737f61a27f232d0eb37443d154867afc544" +
				"52ce0cb6e0f0ef6107695fd2c263020b3b54f4d",
			"17cc537224a43ec3325d73965bf318895f8899a2a88b4d256e238afc59811ea3"},
	} {
		t.Run(profile.name, func(t *testing.T) {
			params := sha256.Sum256([]byte(profile.parameterPreimage))
			actualParams := KernelDeadlineControlParameterDigestV2()
			if profile.timer {
				actualParams = KernelDeadlineTimerParameterDigestV2()
			}
			if hex.EncodeToString(params[:]) != profile.parameterSHA || actualParams != params {
				t.Fatal("class-parameter preimage or digest differs")
			}
			want, err := hex.DecodeString(profile.identityHex)
			if err != nil || len(want) != 112 {
				t.Fatalf("invalid exact 112-byte known answer: %v", err)
			}
			raw := KernelDeadlinePrivateFDIdentityTemplateV2(profile.timer)
			if !bytes.Equal(raw[:], want) {
				t.Fatal(
					"private source/site/generation/class/token/access/flags/sequence/instance/digests differ",
				)
			}
			digest := sha256.Sum256(raw[:])
			if hex.EncodeToString(digest[:]) != profile.identitySHA {
				t.Fatal("exact private identity SHA-256 differs")
			}
			raw[0] ^= 1
			fresh := KernelDeadlinePrivateFDIdentityTemplateV2(profile.timer)
			if !bytes.Equal(fresh[:], want) {
				t.Fatal("caller mutation changed the frozen identity template")
			}
		})
	}
}

func deadlinePrivateSnapshotTestV2(t *testing.T, phase KernelDeadlineInternalOwnerPhaseV2) []byte {
	t.Helper()
	control, ok := KernelDeadlineInternalOwnerControlV2(phase)
	if !ok {
		t.Fatalf("invalid fixture phase %d", phase)
	}
	raw := make([]byte, 192)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, control}, {8, 0x444c4e3200000000}, {16, 1}, {24, 1},
		{32, 0x10000000}, {40, 0x20000000}, {48, (uint64(0x123456789abc) << 16) | 3},
		{56, 0x8899aabbccddeeff}, {64, 0x30000000}, {72, 0x1020304050607080},
		{80, 0x0000123400001234}, {88, 0x40000000}, {96, 0x0000010000000001},
		{104, 0x0000020000000001}, {112, 0x50000000}, {120, 2},
		{128, 0x100000001}, {136, 0x100000001}, {144, 0x100000002}, {152, 0x100000002},
	} {
		binary.LittleEndian.PutUint64(raw[field.offset:field.offset+8], field.value)
	}
	digest := KernelDeadlineInternalOwnerContractDigestV2()
	copy(raw[160:192], digest[:])
	return raw
}

func deadlinePrivatePublicReactorTestV2() *KernelReactorDescriptorV1 {
	return &KernelReactorDescriptorV1{
		OperationKind: uint32(ReactorOperationTimerV1), DomainHandle: EncodeKernelHandleV1(1, 1),
		FD: 7, Events: 0x40000019, DeadlineNS: 1, OwnerWorkerHandle: EncodeKernelHandleV1(1, 3),
		PinnedBufferPtr: 0x2000, PinnedBufferBytes: 8, ResultPtr: 0x4000,
		ResultBytes: KernelReactorCompletionBytesV1, OperationCookie: 1, PinnedLeaseHandle: 1,
		ContractDigest:     mustExecutionKernelDigestV1(KernelReactorContractSHA256V1),
		FDCapabilityHandle: EncodeKernelHandleV1(1, 2),
	}
}

func deadlinePrivatePublicBlockingTestV2() *KernelBlockingDescriptorV1 {
	return &KernelBlockingDescriptorV1{
		OperationKind: uint32(BlockingOperationCloseV1), DomainHandle: EncodeKernelHandleV1(1, 1),
		ScopeGeneration: 1, DirFD: -1, FD: -1, ResultPtr: 0x4000,
		ResultBytes: KernelBlockingCompletionBytesV1, OwnerWorkerHandle: EncodeKernelHandleV1(1, 3),
		PinnedLeaseHandle: 1, OperationCookie: 1,
		ContractDigest:     mustExecutionKernelDigestV1(KernelBlockingContractSHA256V1),
		FDCapabilityHandle: EncodeKernelHandleV1(1, 2),
	}
}
