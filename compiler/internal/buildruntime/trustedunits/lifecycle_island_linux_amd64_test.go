//go:build linux && amd64

package trustedunits

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	islandCoordinatorProbeCodeV1          = 0x401000
	islandCoordinatorProbeConfigurationV1 = 0x600000
	islandCoordinatorProbeControlV1       = 0x601000
	islandCoordinatorProbeEvidenceV1      = 0x602000
	islandCoordinatorProbeHandoffV1       = 0x603000
	islandCoordinatorProbeProfileV1       = 0x604000
	islandCoordinatorProbePlanV1          = 0x605000
	islandCoordinatorProbeOwnerV1         = 0x800000
)

// This is a coordinator probe, not a bootstrap or source-lowering proof. The
// fixture supplies a frozen Plan and owner mapping; small provider substitutes
// perform only the lifecycle handoffs. The emitted standalone coordinator runs
// unchanged, including configuration selection, sealing, proofs and real unmap.
func TestStandaloneIslandCoordinatorNative(t *testing.T) {
	for _, count := range []int{0, 1, 3, 257} {
		t.Run(fmt.Sprintf("retained-%d", count), func(t *testing.T) {
			fixture := newIslandCoordinatorProbeV1(t, count)
			output := fixture.run(t, false)
			fixture.checkEvidence(t, output, 0)
		})
	}
}

func TestStandaloneIslandCoordinatorRejectsInvalidEvidenceNative(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*islandCoordinatorProbeV1)
	}{
		{"null-handoff", func(f *islandCoordinatorProbeV1) { f.handoffAddress = 0 }},
		{"unknown-bound-mask", func(f *islandCoordinatorProbeV1) { f.put64(488, 2) }},
		{"wrong-present-mask", func(f *islandCoordinatorProbeV1) { f.put64(480, 0x1c) }},
		{"kernel-handoff-mask", func(f *islandCoordinatorProbeV1) { f.put64(0x3008, 0x0e) }},
		{"request-base", func(f *islandCoordinatorProbeV1) { f.put64(0x3018, 0x5000000) }},
		{"runtime-base", func(f *islandCoordinatorProbeV1) { f.put64(0x3048, 0x5000000) }},
		{"request-layout", func(f *islandCoordinatorProbeV1) { f.data[0x3060] = 1 }},
		{"runtime-layout", func(f *islandCoordinatorProbeV1) { f.data[0x30a0] = 1 }},
		{"unaligned-owner", func(f *islandCoordinatorProbeV1) {
			f.put64(0x3030, islandCoordinatorProbeOwnerV1+1)
		}},
		{"wrong-owner-extent", func(f *islandCoordinatorProbeV1) { f.put64(0x3038, 4096) }},
		{"wrong-owner-generation", func(f *islandCoordinatorProbeV1) { f.put64(0x3040, 2) }},
		{"zero-owner-layout", func(f *islandCoordinatorProbeV1) {
			copy(f.data[0x3080:0x30a0], make([]byte, 32))
		}},
		{"forged-owner-layout", func(f *islandCoordinatorProbeV1) { f.data[0x3080] ^= 1 }},
		{"owner-overlaps-plan", func(f *islandCoordinatorProbeV1) {
			f.put64(0x3030, islandCoordinatorProbePlanV1)
		}},
		{"receipt-digest", func(f *islandCoordinatorProbeV1) { f.data[0x2020] ^= 1 }},
		{"plan-digest", func(f *islandCoordinatorProbeV1) { f.data[0x5000+200] ^= 1 }},
		{"owner-layout", func(f *islandCoordinatorProbeV1) { f.data[0x200000+72] ^= 1 }},
		{"live-owner", func(f *islandCoordinatorProbeV1) { f.put32(0x201000, 2) }},
		{"uncleared-authority", func(f *islandCoordinatorProbeV1) { f.put64(0x201000+40, 1) }},
		{"retention-sequence", func(f *islandCoordinatorProbeV1) { f.put64(0x201000+104, 2) }},
		{"retention-capability", func(f *islandCoordinatorProbeV1) { f.put64(0x201000+16, 2) }},
		{"absent-with-handoff", func(f *islandCoordinatorProbeV1) { f.put64(488, 0) }},
		{"expired-deadline", func(f *islandCoordinatorProbeV1) {
			f.put64(0x1000+208, 1)
			f.put64(0x1000+224, 1)
		}},
		{"different-deadlines", func(f *islandCoordinatorProbeV1) { f.put64(0x1000+224, 1) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newIslandCoordinatorProbeV1(t, 1)
			test.mutate(fixture)
			fixture.run(t, true)
		})
	}
}

type islandCoordinatorProbeV1 struct {
	data           []byte
	handoffAddress uint64
	plan           *runtimeabi.MemoryTeardownPlanV5
	proofDigest    [32]byte
}

func (f *islandCoordinatorProbeV1) put32(offset int, value uint32) {
	binary.LittleEndian.PutUint32(f.data[offset:], value)
}

func (f *islandCoordinatorProbeV1) put64(offset int, value uint64) {
	binary.LittleEndian.PutUint64(f.data[offset:], value)
}

func newIslandCoordinatorProbeV1(t *testing.T, retained int) *islandCoordinatorProbeV1 {
	t.Helper()
	f := &islandCoordinatorProbeV1{
		data: make([]byte, 0x201000+retained*128), handoffAddress: islandCoordinatorProbeHandoffV1,
	}
	configuration, err := runtimeabi.BuildStandaloneMemrtTeardownConfigurationV3()
	if err != nil {
		t.Fatal(err)
	}
	copy(f.data, configuration)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementIslandBackingV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	digests := make(map[tobj.ObjectContractKindV1][32]byte)
	for _, row := range profile.Rows {
		digests[row.Kind] = row.Digest
	}
	layoutDigest := digests[tobj.ObjectContractIslandLayoutV1]
	ownerDigest := digests[tobj.ObjectContractIslandOwnerLayoutV1]
	providerDigest := runtimeabi.MemoryRuntimeIslandBackingProviderDigestV1()
	if layoutDigest == ([32]byte{}) || ownerDigest == ([32]byte{}) {
		t.Fatal("Island requirement closure omitted an owner digest")
	}
	copy(f.data[144:176], ownerDigest[:])
	copy(f.data[272:304], layoutDigest[:])
	copy(f.data[304:336], providerDigest[:])
	f.put64(472, 1<<32)
	f.put64(480, 1<<3)
	f.put64(488, 1<<2)
	configurationDigest := sha256.Sum256(f.data[:512])
	f.put64(0x1000, runtimeTrustedMemrtControlActiveV1)
	f.put32(0x1000+204, 64)
	f.put64(0x1000+208, 1<<63-1)
	f.put32(0x1000+220, 64)
	f.put64(0x1000+224, 1<<63-1)
	f.put64(0x1000+232, 1)
	f.put32(0x3000, 1)
	f.put32(0x3004, 192)
	f.put64(0x3008, 1<<2)
	f.put64(0x3010, 1<<3)
	f.put64(0x3030, islandCoordinatorProbeOwnerV1)
	f.put64(0x3038, runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	f.put64(0x3040, 1)
	copy(f.data[0x3080:0x30a0], ownerDigest[:])
	for offset, value := range map[int]uint32{
		0: 1, 4: 4096, 8: 3, 12: 128, 16: 65_536, 20: uint32(retained),
		40: uint32(retained), 64: 96,
	} {
		f.put32(0x200000+offset, value)
	}
	f.put64(0x200000+48, uint64(retained))
	f.put64(0x200000+56, 1)
	copy(f.data[0x200000+72:0x200000+104], layoutDigest[:])
	entries := make([]runtimeabi.MemrtTeardownEntryIdentityV1, 0, retained+2)
	for i := 0; i < retained; i++ {
		base := uint64(0x3000000 + i*8192)
		offset := 0x201000 + i*128
		f.put32(offset, 5)
		f.put32(offset+4, uint32(i))
		for field, value := range map[int]uint64{
			8: 1, 16: 1, 24: 1, 48: base, 56: 4097, 64: 1<<32 | 1,
			80: 1 << 63, 88: 3<<32 | 4096, 104: uint64(i + 1), 112: 8192,
		} {
			f.put64(offset+field, value)
		}
		entries = append(entries, runtimeabi.MemrtTeardownEntryIdentityV1{
			Stage: runtimeabi.MemrtTeardownStageRetainedIslandV1, Ordinal: uint32(i),
			Base: base, Length: 8192, Generation: 1,
			SourceKind:          runtimeabi.MemrtTeardownSourceRetainedIslandV1,
			ConfigurationDigest: configurationDigest, SourceContractDigest: layoutDigest,
			SourceIdentity0: uint64(i + 1), SourceIdentity1: 1<<16 | uint64(i),
		})
	}
	entries = append(entries,
		runtimeabi.MemrtTeardownEntryIdentityV1{
			Stage: runtimeabi.MemrtTeardownStageAllocatorAuthorityV1,
			Base:  0x2000000, Length: 4194304, Generation: 1,
			SourceKind:           runtimeabi.MemrtTeardownSourceAllocatorAuthorityV1,
			ConfigurationDigest:  configurationDigest,
			SourceContractDigest: runtimeabi.MemoryRuntimeAllocatorAuthorityLayoutDigest(),
		},
		runtimeabi.MemrtTeardownEntryIdentityV1{
			Stage: runtimeabi.MemrtTeardownStageRootV1, Base: 0x2400000, Length: 16384, Generation: 1,
			SourceKind: runtimeabi.MemrtTeardownSourceRootV1, ConfigurationDigest: configurationDigest,
			SourceContractDigest: runtimeabi.MemoryRuntimeProcessRootLayoutDigest(),
		},
	)
	f.plan, err = runtimeabi.BuildMemoryTeardownPlanV5(1, 1, configurationDigest, entries)
	if err != nil {
		t.Fatal(err)
	}
	wire := f.plan.BytesV1()
	copy(f.data[0x5000:], wire)
	planDigest := f.plan.DigestV1()
	f.put32(0x2000, 1)
	f.put32(0x2004, 128)
	f.put64(0x2008, 1)
	f.put64(0x2010, 1)
	f.put32(0x2018, uint32(f.plan.EntryCountV1()))
	f.put32(0x201c, uint32(f.plan.SerializedBytesV1()))
	copy(f.data[0x2020:0x2040], planDigest[:])
	copy(f.data[0x2040:0x2060], configurationDigest[:])
	f.put64(0x2060, islandCoordinatorProbePlanV1)
	f.put64(0x2068, runtimeTrustedPlanLogicalBytesV1)
	f.put64(0x2070, runtimeTrustedPlanPageExtentV1)
	f.put32(0x2078, 1)
	children := make([]runtimeabi.MemrtTerminalChildReceiptV1, retained)
	for i := range children {
		children[i].Rank = uint32(i + 1)
		copy(children[i].Bytes[:], wire[64+i*128:64+(i+1)*128])
	}
	merkle, err := runtimeabi.MemrtTerminalChildMerkleRootV1(
		runtimeabi.MemrtExternalOwnerIslandV1, children,
	)
	if err != nil {
		t.Fatal(err)
	}
	owner := make([]byte, runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	copy(owner, f.data[0x200000:])
	proof, err := (runtimeabi.MemrtExternalOwnerTerminalProofV1{
		Class: runtimeabi.MemrtExternalOwnerIslandV1, Flags: 1, LifecycleGeneration: 1,
		MappingGeneration: 1, MappingBase: islandCoordinatorProbeOwnerV1,
		MappingBytes: runtimeabi.MemoryTypedOwnerIslandMappingBytesV2,
		LayoutDigest: ownerDigest, MappingContentDigest: sha256.Sum256(owner),
		ChildReceiptMerkleRoot: merkle, SemanticContractDigest: layoutDigest,
		ChildReceiptCount: uint32(retained),
	}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	f.proofDigest = sha256.Sum256(proof)
	return f
}

func (f *islandCoordinatorProbeV1) run(t *testing.T, failure bool) []byte {
	t.Helper()
	image := f.image(t)
	path := filepath.Join(t.TempDir(), "island-coordinator-probe")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("coordinator probe timeout: %v", ctx.Err())
	}
	if failure {
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 70 || string(output) != runtimeTrustedCoordinatorDiagnosticV1 {
			t.Fatalf("invalid evidence: exit %v, output %q", err, output)
		}
	} else if err != nil {
		t.Fatalf("coordinator probe: %v, output %q", err, output)
	}
	return output
}

func (f *islandCoordinatorProbeV1) image(t *testing.T) []byte {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", tobj.ObjectRequirementUsesMemoryV1)
	if err != nil {
		t.Fatal(err)
	}
	helper, _, diagnostic, _, relocs, sites, _, err := buildRuntimeTrustedLifecycleCoordinatorV1(
		RuntimeTrustedProfileStandaloneV1, &profile, &RuntimeTrustedUnitV1{},
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.MovRaxImm64(islandCoordinatorProbeControlV1)
	e.MovRdiRax()
	e.MovEaxImm32(39)
	e.Syscall()
	e.Emit(0x89, 0x47, 28) // actual main TID
	e.MovEdiImm32(2)
	e.MovRaxImm64(f.handoffAddress)
	e.MovRsiRax()
	callAt := e.CallRel32()
	// The real coordinator must remove the complete owner mapping.
	e.SubRspImm32(16)
	e.MovEdiImm32(islandCoordinatorProbeOwnerV1)
	e.MovEsiImm32(4096)
	e.Emit(0x48, 0x89, 0xe2) // mincore result vector
	e.MovEaxImm32(27)
	e.Syscall()
	e.Emit(0x48, 0x83, 0xf8, 0xf4) // -ENOMEM
	badUnmap := e.JnzRel32()
	for _, part := range [][2]uint32{
		{islandCoordinatorProbeEvidenceV1, runtimeTrustedCoordinatorEvidenceLogicalBytesV1},
		{islandCoordinatorProbeControlV1, 256},
	} {
		e.MovEdiImm32(1)
		e.MovEsiImm32(part[0])
		e.MovEdxImm32(part[1])
		e.MovEaxImm32(1)
		e.Syscall()
	}
	e.Emit(0x31, 0xff)
	e.MovEaxImm32(231)
	e.Syscall()
	failureAt := len(e.Buf)
	e.MovEdiImm32(71)
	e.MovEaxImm32(231)
	e.Syscall()
	patchRuntimeTrustedProbeRel32V1(t, e.Buf, badUnmap, failureAt)
	providerAt := len(e.Buf)
	e.Emit(0x83, 0xff, 2)
	trimAt := e.JnzRel32()
	e.MovEdiImm32(islandCoordinatorProbeControlV1)
	e.MovRaxImm64(runtimeTrustedMemrtControlRootGoneV1)
	e.MovMem64RdiDispRax(0)
	patchRuntimeTrustedProbeRel32V1(t, e.Buf, trimAt, len(e.Buf))
	e.XorEaxEax()
	e.Ret()
	freezeAt := len(e.Buf)
	e.MovEdiImm32(islandCoordinatorProbeControlV1)
	e.MovRaxImm64(runtimeTrustedMemrtControlFreezingV1)
	e.MovMem64RdiDispRax(0)
	e.XorEaxEax()
	e.Ret()
	helperAt := len(e.Buf)
	e.Emit(helper...)
	diagnosticAt := len(e.Buf)
	e.Emit(diagnostic...)
	patchRuntimeTrustedProbeRel32V1(t, e.Buf, callAt, helperAt)
	for _, reloc := range relocs {
		target := diagnosticAt
		if reloc.Kind == tobj.RelocCallRel32 {
			target = providerAt
		}
		patchRuntimeTrustedProbeRel32V1(t, e.Buf, helperAt+int(reloc.At), target)
	}
	addresses := map[uint32]int{
		1: islandCoordinatorProbeProfileV1, 2: islandCoordinatorProbeConfigurationV1,
		3: islandCoordinatorProbeControlV1, 5: islandCoordinatorProbeEvidenceV1,
		4: islandCoordinatorProbeProfileV1 + 1024, // unused enter bootstrap capsule
		6: islandCoordinatorProbePlanV1, 7: islandCoordinatorProbeCodeV1 + freezeAt,
	}
	for _, site := range sites {
		base, ok := addresses[site.TargetKind]
		if !ok {
			t.Fatalf("unexpected coordinator site target %d", site.TargetKind)
		}
		patchRuntimeTrustedProbeRel32V1(t, e.Buf, helperAt+int(site.PatchOffset),
			base+int(site.TargetOffset)-islandCoordinatorProbeCodeV1)
	}
	return islandCoordinatorProbeELFV1(e.Buf, f.data)
}

func islandCoordinatorProbeELFV1(code, data []byte) []byte {
	dataOffset := (4096 + len(code) + 4095) &^ 4095
	image := make([]byte, dataOffset+len(data))
	copy(image[4096:], code)
	copy(image[dataOffset:], data)
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:], 2)
	binary.LittleEndian.PutUint16(image[18:], 62)
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[24:], islandCoordinatorProbeCodeV1)
	binary.LittleEndian.PutUint64(image[32:], 64)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[54:], 56)
	binary.LittleEndian.PutUint16(image[56:], 2)
	for i, segment := range [][5]uint64{
		{5, 4096, islandCoordinatorProbeCodeV1, uint64(len(code)), uint64(len(code))},
		{6, uint64(dataOffset), islandCoordinatorProbeConfigurationV1, uint64(len(data)),
			0x200000 + runtimeabi.MemoryTypedOwnerIslandMappingBytesV2},
	} {
		program := image[64+i*56 : 120+i*56]
		binary.LittleEndian.PutUint32(program, 1)
		binary.LittleEndian.PutUint32(program[4:], uint32(segment[0]))
		binary.LittleEndian.PutUint64(program[8:], segment[1])
		binary.LittleEndian.PutUint64(program[16:], segment[2])
		binary.LittleEndian.PutUint64(program[24:], segment[2])
		binary.LittleEndian.PutUint64(program[32:], segment[3])
		binary.LittleEndian.PutUint64(program[40:], segment[4])
		binary.LittleEndian.PutUint64(program[48:], 4096)
	}
	return image
}

func (f *islandCoordinatorProbeV1) checkEvidence(t *testing.T, output []byte, retries uint32) {
	t.Helper()
	if len(output) != runtimeTrustedCoordinatorEvidenceLogicalBytesV1+256 {
		t.Fatalf("probe output bytes = %d", len(output))
	}
	set := output[128:960]
	plan := output[960:1344]
	control := output[1344:]
	for offset, want := range map[int]uint64{40: 4, 48: 8} {
		if got := binary.LittleEndian.Uint64(set[offset:]); got != want {
			t.Fatalf("standalone freeze mask at %d = %x, want %x", offset, got, want)
		}
	}
	if binary.LittleEndian.Uint32(set[56:]) != 1 || binary.LittleEndian.Uint32(set[60:]) != 1 ||
		!bytes.Equal(set[192:576], make([]byte, 384)) || !bytes.Equal(set[704:], make([]byte, 128)) {
		t.Fatal("standalone freeze set claims owners other than Island")
	}
	receipt := set[576:704]
	if binary.LittleEndian.Uint32(receipt[8:]) != 4 ||
		!bytes.Equal(receipt[80:112], f.proofDigest[:]) {
		t.Fatal("standalone Island terminal proof differs from the Go model")
	}
	if binary.LittleEndian.Uint32(plan[8:]) != 1 ||
		binary.LittleEndian.Uint32(plan[64:]) != 4 || binary.LittleEndian.Uint32(plan[68:]) != 3 ||
		binary.LittleEndian.Uint64(plan[72:]) != islandCoordinatorProbeOwnerV1 ||
		!bytes.Equal(plan[128:], make([]byte, 256)) {
		t.Fatal("standalone external plan is not Island-only")
	}
	freezeDigest, externalDigest := sha256.Sum256(set), sha256.Sum256(plan)
	if !bytes.Equal(control[80:112], freezeDigest[:]) ||
		!bytes.Equal(control[112:144], externalDigest[:]) || !bytes.Equal(plan[32:64], freezeDigest[:]) {
		t.Fatal("standalone evidence digests are not bound to the sealed records")
	}
	for offset, want := range map[int]uint32{176: 1, 180: 4, 184: 0, 188: 1, 216: retries, 240: 0} {
		if got := binary.LittleEndian.Uint32(control[offset:]); got != want {
			t.Fatalf("terminal progress at %d = %d, want %d", offset, got, want)
		}
	}
	if binary.LittleEndian.Uint64(control) != runtimeTrustedMemrtControlSealedV1 ||
		binary.LittleEndian.Uint64(control[192:]) != 6+4*uint64(retries) {
		t.Fatal("standalone coordinator did not seal one complete external unmap")
	}
	progress := make([]byte, 96)
	binary.LittleEndian.PutUint32(progress, 1)
	binary.LittleEndian.PutUint32(progress[4:], 96)
	binary.LittleEndian.PutUint64(progress[8:], 1)
	copy(progress[16:48], externalDigest[:])
	copy(progress[48:64], control[176:192])
	copy(progress[64:72], control[192:200])
	copy(progress[72:76], control[28:32])
	progressDigest := sha256.Sum256(progress)
	if !bytes.Equal(control[144:176], progressDigest[:]) {
		t.Fatal("standalone terminal progress digest differs from the Go model")
	}
}

func TestStandaloneIslandCoordinatorUnmapRetryNative(t *testing.T) {
	for _, failures := range []int{1, 2, 64, 65} {
		t.Run(fmt.Sprintf("failures-%d", failures), func(t *testing.T) {
			fixture := newIslandCoordinatorProbeV1(t, 3)
			path := filepath.Join(t.TempDir(), "island-coordinator-retry")
			if err := os.WriteFile(path, fixture.image(t), 0o755); err != nil {
				t.Fatal(err)
			}
			output, exitCode, attempts := runIslandCoordinatorRetryProbeV1(t, path, failures)
			if failures <= 64 {
				if exitCode != 0 || attempts != failures+1 {
					t.Fatalf("retry exit/attempts = %d/%d", exitCode, attempts)
				}
				fixture.checkEvidence(t, output, uint32(failures))
			} else if exitCode != 70 || attempts != 65 ||
				string(output) != runtimeTrustedCoordinatorDiagnosticV1 {
				t.Fatalf("retry exhaustion exit/attempts = %d/%d, output %q", exitCode, attempts, output)
			}
		})
	}
}

func runIslandCoordinatorRetryProbeV1(t *testing.T, path string, failures int) ([]byte, int, int) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	outputPath := filepath.Join(t.TempDir(), "output")
	output, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, output, output}, Sys: &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	finished := false
	timer := time.AfterFunc(10*time.Second, func() { _ = process.Kill() })
	defer func() {
		timer.Stop()
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
		_ = process.Release()
	}()
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil || !status.Stopped() {
		t.Fatalf("retry probe initial wait: %v, status %v", err, status)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	entry, injected, attempts, exitCode := true, false, 0, -1
	seals := make(map[uint64]uint64)
	for {
		if err := syscall.PtraceSyscall(process.Pid, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatal(err)
		}
		if status.Exited() {
			exitCode, finished = status.ExitStatus(), true
			break
		}
		if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP|0x80 {
			t.Fatalf("unexpected retry probe stop %v", status)
		}
		var regs syscall.PtraceRegs
		if err := syscall.PtraceGetRegs(process.Pid, &regs); err != nil {
			t.Fatal(err)
		}
		if entry && regs.Orig_rax == syscall.SYS_MPROTECT {
			if regs.Rdx != syscall.PROT_READ || seals[regs.Rdi] != 0 {
				t.Fatalf("invalid or repeated read-only seal: %+v", regs)
			}
			seals[regs.Rdi] = regs.Rsi
		}
		if entry && regs.Orig_rax == syscall.SYS_MUNMAP && regs.Rdi == islandCoordinatorProbeOwnerV1 {
			attempts++
			if regs.Rsi != runtimeabi.MemoryTypedOwnerIslandMappingBytesV2 {
				t.Fatalf("retry unmap extent = %d", regs.Rsi)
			}
			var header [8]byte
			n, err := syscall.PtracePeekData(process.Pid, islandCoordinatorProbeOwnerV1, header[:])
			if err != nil || n != len(header) || binary.LittleEndian.Uint32(header[:]) != 1 {
				t.Fatalf("failed unmap did not retain the owner mapping: %d, %v", n, err)
			}
			injected = attempts <= failures
			if injected {
				regs.Orig_rax = ^uint64(0) // skip the real unmap
				if err := syscall.PtraceSetRegs(process.Pid, &regs); err != nil {
					t.Fatal(err)
				}
			}
		} else if !entry && injected {
			regs.Rax = ^uint64(syscall.EIO - 1)
			if err := syscall.PtraceSetRegs(process.Pid, &regs); err != nil {
				t.Fatal(err)
			}
			injected = false
		}
		entry = !entry
	}
	if seals[islandCoordinatorProbeOwnerV1] != runtimeabi.MemoryTypedOwnerIslandMappingBytesV2 ||
		seals[islandCoordinatorProbeEvidenceV1] != 4096 {
		t.Fatalf("missing owner or evidence seal: %v", seals)
	}
	if exitCode == 0 && (len(seals) != 3 || seals[islandCoordinatorProbeControlV1] != 4096) ||
		exitCode == 70 && len(seals) != 2 {
		t.Fatalf("unexpected terminal seal set for exit %d: %v", exitCode, seals)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	wire, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	return wire, exitCode, attempts
}
