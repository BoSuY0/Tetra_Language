package trustedunits

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorLifecycleWitnessNativeCandidateV3ClosedSource(t *testing.T) {
	candidate, err := BuildActorLifecycleWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := candidate.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorLifecycleWitnessUnitV3(unit); err != nil {
		t.Fatal(err)
	}
	if unit.Role != RuntimeTrustedRoleCoordinatorV1 ||
		unit.Profile != RuntimeTrustedProfileKernelCombinedV1 || unit.GeneratorVersion != 3 ||
		unit.Target != RuntimeTrustedTargetLinuxX64V1 || unit.Object.BSSBytes != 0 ||
		len(unit.Object.Data) != 128+len(runtimeTrustedCoordinatorDiagnosticV1) ||
		!bytes.Equal(unit.Object.Data[:128], make([]byte, 128)) {
		t.Fatal("candidate does not own the distinct coordinator and virgin witness")
	}
	for _, at := range []uint32{
		candidate.enterImmediate,
		candidate.captureImmediate,
		candidate.bindImmediate,
		candidate.deadlineImmediate,
		candidate.attachedBindImmediate,
		candidate.attachedGlobalImmediate,
		candidate.deadlineLiveCloneImmediate,
		candidate.deadlineLiveCaptureImmediate,
	} {
		if at < 2 || int(at)+8 > len(unit.Object.Code) ||
			!bytes.Equal(unit.Object.Code[at-2:at], []byte{0x49, 0xba}) ||
			!bytes.Equal(unit.Object.Code[at:at+8], make([]byte, 8)) {
			t.Fatal("origin field is not a constructor-owned refusing movabs")
		}
	}
	if candidate.enterImmediate == candidate.captureImmediate ||
		candidate.captureImmediate == candidate.bindImmediate ||
		candidate.bindImmediate < candidate.getterOffset ||
		candidate.deadlineGetterOffset <= candidate.getterOffset ||
		candidate.deadlineImmediate < candidate.deadlineGetterOffset ||
		candidate.attachedBindGetterOffset <= candidate.getterOffset ||
		candidate.attachedBindImmediate < candidate.attachedBindGetterOffset ||
		candidate.attachedGlobalImmediate <= candidate.attachedBindImmediate ||
		candidate.deadlineGetterOffset <= candidate.attachedBindGetterOffset {
		t.Fatal("finite continuation fields are absent or overlap")
	}
	freezeCalls := 0
	getterFields := make(map[uint64]int)
	for _, site := range unit.Sites {
		if site.AccessClass == 11 {
			freezeCalls++
		}
		if site.InstructionOffset >= uint64(candidate.getterOffset) &&
			site.TargetKind == runtimeTrustedTargetLifecycleAuthorityV1 {
			wantWidth := uint32(8)
			if site.TargetOffset == 28 {
				wantWidth = 4
			}
			if site.AccessClass != runtimeTrustedAccessAuthorityFieldAtomicV1 ||
				(site.TargetOffset != 0 && site.TargetOffset != 28 && site.TargetOffset != 32 &&
					site.TargetOffset != 40) ||
				site.AccessBytes != wantWidth {
				t.Fatalf("getter has an unapproved authority access: %+v", site)
			}
			getterFields[site.TargetOffset]++
		}
		if site.AccessClass == runtimeTrustedAccessAuthorityRecordBaseV1 {
			t.Fatal("coordinator claimed the provider-only full authority base")
		}
	}
	for _, offset := range []uint64{0, 28, 32, 40} {
		if getterFields[offset] < 2 {
			t.Fatalf("getter does not perform both live field rechecks at %d", offset)
		}
	}
	for _, section := range []struct{ start, end uint32 }{
		{candidate.getterOffset, candidate.attachedBindGetterOffset},
		{candidate.attachedBindGetterOffset, candidate.deadlineGetterOffset},
		{candidate.deadlineGetterOffset, candidate.deadlineLiveGetterOffset},
		{candidate.deadlineLiveGetterOffset, candidate.deadlineLiveEndOffset},
	} {
		fields := make(map[uint64]int)
		for _, site := range unit.Sites {
			if site.InstructionOffset >= uint64(section.start) &&
				site.InstructionOffset < uint64(section.end) &&
				site.TargetKind == runtimeTrustedTargetLifecycleAuthorityV1 {
				fields[site.TargetOffset]++
			}
		}
		for _, offset := range []uint64{0, 28, 32, 40} {
			if fields[offset] < 2 {
				t.Fatal("one getter omitted a live protected tuple recheck")
			}
		}
	}
	if freezeCalls != 1 || unit.EvidenceStopSyscallOffset == 0 {
		t.Fatal("existing manifest-required refusal-tail sites were dropped")
	}
	for _, relocation := range unit.Object.Relocs {
		if relocation.Kind == tobj.RelocFuncAddrDisp32 {
			t.Fatal("private Code origin was recast as an RTM-v1 ordinary relocation")
		}
	}
	// Detached returned slices cannot change the retained constructor.
	unit.Object.Code[0] ^= 1
	unit.Object.Data[0] = 2
	unit.Sites[0].TargetOffset++
	if err := candidate.VerifyV3(); err != nil {
		t.Fatal("detached source aliases the private constructor")
	}
}

func TestActorLifecycleCoordinatorOwnerLiveWitnessGetterV3FiniteSource(t *testing.T) {
	candidate, err := BuildActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := candidate.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := candidate.CoordinatorOwnerLiveContinuationSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	entry, err := candidate.CoordinatorOwnerLiveGetterCodeOffsetV3()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || entry != candidate.source.coordinatorOwnerLiveGetterOffset ||
		entry < candidate.source.deadlineLiveEndOffset ||
		candidate.source.coordinatorOwnerLiveEndOffset <= entry {
		t.Fatal("new coordinator path replaced or overlapped the cold path")
	}
	want := actorLifecycleCoordinatorOwnerLiveReturnSymbolsV3()
	seen := make(map[uint32]bool)
	for i, row := range rows {
		at := row.ImmediateOffset
		if row.ReturnSymbol != want[i] || seen[at] || at < entry+2 ||
			at+8 >= candidate.source.coordinatorOwnerLiveEndOffset ||
			!bytes.Equal(unit.Object.Code[at-2:at], []byte{0x49, 0xba}) ||
			!bytes.Equal(unit.Object.Code[at:at+8], make([]byte, 8)) {
			t.Fatal("coordinator continuation is not exact unbound constructor Code")
		}
		seen[at] = true
		for _, old := range candidate.source.deadlineLiveContinuations {
			if old.ImmediateOffset == at || old.ReturnSymbol == row.ReturnSymbol {
				t.Fatal("cold FD-owner origin reused")
			}
		}
	}
	contract, callABI := ActorLifecycleCoordinatorOwnerLiveWitnessGetterDigestsV3()
	if fmt.Sprintf(
		"%x",
		contract,
	) != "25986a35acc3a3b98b163b3593f82c87da8a95c3abd6f92ec4b0d858171f251f" ||
		fmt.Sprintf("%x", callABI) != "35f58683a6491d4f6d16c5391472a0a076f6a8282b64755ae074067dce1a1b14" {
		t.Fatal("agreed exact source/CallABI checkpoint changed")
	}
	signed := false
	for _, symbol := range unit.Object.Symbols {
		if symbol.Name != ActorLifecycleCoordinatorOwnerLiveWitnessGetterSymbolV3 {
			continue
		}
		signed = symbol.Offset == entry &&
			symbol.HasSignature &&
			symbol.ParamSlots == 0 &&
			symbol.ReturnSlots == 1 &&
			symbol.HasContractDigest && symbol.ContractDigest == contract &&
			symbol.HasCallABIDigest &&
			symbol.CallABIDigest == callABI
	}
	if !signed {
		t.Fatal("exact separate noarg getter signature absent")
	}
	fields := make(map[uint64]int)
	firstRead := candidate.source.coordinatorOwnerLiveEndOffset
	for _, site := range unit.Sites {
		if site.InstructionOffset < uint64(entry) ||
			site.InstructionOffset >= uint64(candidate.source.coordinatorOwnerLiveEndOffset) {
			continue
		}
		width := uint32(8)
		if site.TargetOffset == 28 {
			width = 4
		}
		if site.TargetKind != runtimeTrustedTargetLifecycleAuthorityV1 ||
			site.AccessClass != runtimeTrustedAccessAuthorityFieldAtomicV1 ||
			(site.TargetOffset != 0 && site.TargetOffset != 28 && site.TargetOffset != 32 &&
				site.TargetOffset != 40) ||
			site.AccessBytes != width {
			t.Fatalf("new accessor expanded protected authority: %+v", site)
		}
		fields[site.TargetOffset]++
		if uint32(site.InstructionOffset) < firstRead {
			firstRead = uint32(site.InstructionOffset)
		}
	}
	for _, offset := range []uint64{0, 28, 32, 40} {
		if fields[offset] < 3 {
			t.Fatal("new accessor omitted repeated full live tuple")
		}
	}
	for _, row := range rows {
		if row.ImmediateOffset+8 >= firstRead {
			t.Fatal("protected read precedes complete origin inventory")
		}
	}
	// These are source-level forbidden reads, not proof of writer exclusion.
	body := unit.Object.Code[entry:candidate.source.coordinatorOwnerLiveEndOffset]
	for _, at := range []int{8, 64, 128, 256, 384, 512, 640, 768} {
		g := &runtimeTrustedGateEmitterV1{}
		x := runtimeTrustedSHA256X64EmitterV1{gate: g}
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, at)
		if bytes.Contains(body, g.code) {
			t.Fatal("new getter reads retained frame/Runtime/copied child mapping")
		}
	}
	// Detached rows and source bytes grant no binding and cannot change replay.
	rows[0].ReturnSymbol = "external"
	rows[0].ImmediateOffset++
	unit.Object.Code[entry] ^= 1
	if err := candidate.VerifyV3(); err != nil {
		t.Fatal("detached new source aliases candidate")
	}
}

func TestActorLifecycleCoordinatorOwnerLiveWitnessGetterV3RejectsSourceMutation(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3)
	}{
		{"entry", func(c *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3) {
			c.source.coordinatorOwnerLiveGetterOffset++
		}},
		{"end", func(c *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3) {
			c.source.coordinatorOwnerLiveEndOffset++
		}},
		{"origin-offset", func(c *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3) {
			c.source.coordinatorOwnerLiveContinuations[3].ImmediateOffset++
		}},
		{"origin-name", func(c *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3) {
			c.source.coordinatorOwnerLiveContinuations[3].ReturnSymbol = "caller"
		}},
		{"partial-binding", func(c *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3) {
			c.source.unit.Object.Code[c.source.coordinatorOwnerLiveContinuations[0].ImmediateOffset] = 1
		}},
		{"body", func(c *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3) {
			c.source.unit.Object.Code[c.source.coordinatorOwnerLiveEndOffset-1] ^= 1
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, err := BuildActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3()
			if err != nil {
				t.Fatal(err)
			}
			test.edit(c)
			if c.VerifyV3() == nil {
				t.Fatal("mutated coordinator source accepted")
			}
			if _, err := c.CoordinatorOwnerLiveContinuationSitesV3(); err == nil {
				t.Fatal("mutated origin rows exposed")
			}
		})
	}
}

// This independent native emitter is the complete reviewed05 construction
// body, preserved below without a variant branch or cached serialized bytes.
// It executes only host emission. It grants no final native origin or role.
func TestActorLifecycleWitnessNativeCandidateV3PreservesFixed05Emission(t *testing.T) {
	actual, err := BuildActorLifecycleWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	expected, err := buildActorLifecycleWitnessFixed05ReferenceForTestV3()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("fixed05 fields, complete native unit or finite origins changed")
	}
	actualUnit, err := actual.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	expectedUnit := cloneActorLifecycleWitnessUnitV3(expected.unit)
	actualWire, err := tobj.MarshalObject(actualUnit.Object)
	if err != nil {
		t.Fatal(err)
	}
	expectedWire, err := tobj.MarshalObject(expectedUnit.Object)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actualWire, expectedWire) || !reflect.DeepEqual(actualUnit, expectedUnit) {
		t.Fatal("fixed05 full TOBJ wire or privileged-site/closed-target source changed")
	}
	if err := ValidateActorLifecycleWitnessUnitV3(expectedUnit); err != nil {
		t.Fatal(err)
	}
}

func TestActorLifecycleWitnessNativeCandidateV3RejectsCrossVariantSource(t *testing.T) {
	fixed, err := BuildActorLifecycleWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	owner, err := BuildActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	fixedUnit, err := fixed.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	ownerUnit, err := owner.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	if fixedUnit.Object.Module != "__tetra_lifecycle_coordinator" ||
		ownerUnit.Object.Module != fixedUnit.Object.Module ||
		fixedUnit.Object.CompilerVersion != "tetra-actor-lifecycle-witness-native-candidate-v3" ||
		ownerUnit.Object.CompilerVersion != actorLifecycleCoordinatorOwnerWitnessCompilerVersionV3 ||
		fixedUnit.Object.CompilerVersion == ownerUnit.Object.CompilerVersion {
		t.Fatal("role-compatible module or distinct source identity is absent")
	}
	if err := ValidateActorLifecycleWitnessUnitV3(fixedUnit); err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorLifecycleCoordinatorOwnerWitnessUnitV3(ownerUnit); err != nil {
		t.Fatal(err)
	}
	count := func(unit RuntimeTrustedUnitV1) int {
		n := 0
		for _, symbol := range unit.Object.Symbols {
			if symbol.Name == ActorLifecycleCoordinatorOwnerLiveWitnessGetterSymbolV3 {
				n++
			}
		}
		return n
	}
	if count(fixedUnit) != 0 || count(ownerUnit) != 1 ||
		len(ownerUnit.Object.Code) <= len(fixedUnit.Object.Code) ||
		fixed.coordinatorOwnerLiveGetterOffset != 0 ||
		fixed.coordinatorOwnerLiveEndOffset != 0 ||
		fixed.coordinatorOwnerLiveContinuations !=
			// line-length: ignore-next-line
			[actorLifecycleCoordinatorOwnerLiveContinuationCountV3]ActorLifecycleCoordinatorOwnerLiveContinuationSiteV3{} {
		t.Fatal("the old API acquired coordinator-owner origins")
	}
	oldRows, err := fixed.DeadlineLiveContinuationSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	newRows, err := owner.DeadlineLiveContinuationSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(oldRows, newRows) {
		t.Fatal("cold thirteen origins were widened or moved")
	}
	for _, test := range []struct {
		name  string
		check func() bool
	}{
		{
			"new-unit-by-old-validator",
			func() bool { return ValidateActorLifecycleWitnessUnitV3(ownerUnit) != nil },
		},
		{
			"old-unit-by-new-validator",
			func() bool { return ValidateActorLifecycleCoordinatorOwnerWitnessUnitV3(fixedUnit) != nil },
		},
		{"new-candidate-as-old", func() bool { forged := owner.source; return forged.VerifyV3() != nil }},
		{"old-candidate-as-new", func() bool {
			forged := &ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3{source: *fixed}
			return forged.VerifyV3() != nil
		}},
		{"new-unit-restamped-old", func() bool {
			forged := cloneActorLifecycleWitnessUnitV3(ownerUnit)
			forged.Object.CompilerVersion = fixedUnit.Object.CompilerVersion
			return ValidateActorLifecycleWitnessUnitV3(forged) != nil
		}},
		{"old-unit-restamped-new", func() bool {
			forged := cloneActorLifecycleWitnessUnitV3(fixedUnit)
			forged.Object.CompilerVersion = ownerUnit.Object.CompilerVersion
			return ValidateActorLifecycleCoordinatorOwnerWitnessUnitV3(forged) != nil
		}},
		{
			"unknown-private-variant",
			func() bool { _, err := buildActorLifecycleWitnessSourceV3(0); return err != nil },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !test.check() {
				t.Fatal("cross-variant source accepted")
			}
		})
	}
	// Returned common and coordinator slices remain detached on the new type.
	ownerUnit.Object.Code[0] ^= 1
	ownerUnit.Object.Data[0] = 2
	ownerUnit.Sites[0].TargetOffset++
	newRows[0].ReturnSymbol = "caller"
	if err := owner.VerifyV3(); err != nil {
		t.Fatal("new detached source aliases its constructor")
	}
}

func buildActorLifecycleWitnessFixed05ReferenceForTestV3() (
	*ActorLifecycleWitnessNativeCandidateV3,
	error,
) {
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	unit := RuntimeTrustedUnitV1{
		Role: RuntimeTrustedRoleCoordinatorV1, Profile: RuntimeTrustedProfileKernelCombinedV1,
		Target: RuntimeTrustedTargetLinuxX64V1, GeneratorVersion: 3,
	}
	emitter := runtimeTrustedCoordinatorEmitterV1{
		gate: runtimeTrustedGateEmitterV1{labels: make(map[string]int)},
	}
	e := &emitter.gate
	x := runtimeTrustedSHA256X64EmitterV1{gate: e}
	var relocs []tobj.Reloc
	candidate := &ActorLifecycleWitnessNativeCandidateV3{}
	// Validate original saved RIP and the real retained frame before pushes or
	// any frame dereference. An unbound origin cannot initialize Memory.
	candidate.enterImmediate = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, "fatal")
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	e.jne("fatal")
	actorLifecycleWitnessRequireIncomingE8V3(x, 0, "fatal")
	x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 8)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RSIV1)
	e.jne("fatal")
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64RSIV1, 63, "fatal")
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R15V1)
	e.jne("fatal")
	e.code = append(e.code, 0x83, 0xff, 1) // Only real enter is available.
	e.jne("fatal")
	actorLifecycleWitnessSaveV3(x)
	e.code = append(e.code, 0xfc)
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64RSIV1)
	x.load64(runtimeTrustedX64RBPV1, runtimeTrustedX64RSPV1, 40)
	actorLifecycleWitnessOwnDataV3(x, &relocs)
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R13V1, 63, "fatal")
	for offset := 0; offset < ActorLifecycleWitnessBytesV3; offset += 8 {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, offset)
		actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, "fatal")
	}
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x.mov32Imm(runtimeTrustedX64R10V1, 1)
	appendRuntimeTrustedLockCmpxchgDispV1(x, true, runtimeTrustedX64R13V1, runtimeTrustedX64R10V1, 0)
	e.jne("fatal")
	emitter.requireProfileFieldV1(0, 1)
	emitter.requireProfileFieldV1(4, 256)
	emitter.requireProfileFieldV1(8, RuntimeTrustedProfileKernelCombinedV1)
	emitter.authorityCASV1(runtimeTrustedMemrtControlUnclaimedV1, runtimeTrustedMemrtControlClaimingV1)
	emitter.publishBootstrapIdentityV1(RuntimeTrustedProfileKernelCombinedV1)
	x.mov64(runtimeTrustedX64RSIV1, runtimeTrustedX64R12V1)
	initAt := emitter.providerCallV1(1)
	x.mov64(runtimeTrustedX64R14V1, runtimeTrustedX64RAXV1)
	emitter.verifyBootstrapHandoffV1()
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R14V1)
	e.jne("enter_failed")
	actorLifecycleWitnessObserveMainV3(x, "fatal")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, true, "fatal")
	actorLifecycleWitnessCanonicalFieldsV3(x, "fatal")
	x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64R12V1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 0)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, 0x0000000100000001)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x.store64(runtimeTrustedX64R13V1, 48, runtimeTrustedX64RAXV1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 8)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, "fatal")
	x.store64(runtimeTrustedX64R13V1, 56, runtimeTrustedX64RAXV1)
	x.store64(runtimeTrustedX64R13V1, 64, runtimeTrustedX64RBPV1)
	appendRuntimeTrustedStoreDwordImmV1(
		x,
		runtimeTrustedX64R13V1,
		28,
		RuntimeTrustedProfileKernelCombinedV1,
	)
	actorLifecycleWitnessCheckFrameV3(x, "fatal")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, false, "fatal")
	actorLifecycleWitnessRequireTailZeroV3(x, "fatal")
	x.mov32Imm(runtimeTrustedX64RAXV1, 1)
	x.mov32Imm(runtimeTrustedX64R10V1, uint32(ActorLifecycleWitnessPublishedV3))
	appendRuntimeTrustedLockCmpxchgDispV1(x, true, runtimeTrustedX64R13V1, runtimeTrustedX64R10V1, 0)
	e.jne("fatal")
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	actorLifecycleWitnessRestoreReturnV3(x)

	e.label("enter_failed")
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64R14V1)
	emitter.storeLastStatusV1()
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlClaimingV1,
		runtimeTrustedMemrtControlInitializationAbort,
	)
	x.mov32Imm(runtimeTrustedX64RAXV1, 1)
	x.mov32Imm(runtimeTrustedX64R10V1, uint32(actorLifecycleWitnessFailedV3))
	appendRuntimeTrustedLockCmpxchgDispV1(x, true, runtimeTrustedX64R13V1, runtimeTrustedX64R10V1, 0)
	e.jne("fatal")
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	actorLifecycleWitnessRestoreReturnV3(x)

	candidate.getterOffset = uint32(len(e.code))
	// Both real consumers have the same source-owned native prologue: five
	// pushes and32 bytes of scratch. At this E8, getterRSP+88 is the actual
	// retained frame. R12 must independently hold that same stack address.
	candidate.captureImmediate = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R10V1)
	e.je("getter_try_bind")
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	e.je("getter_origin_ok")
	e.label("getter_try_bind")
	candidate.bindImmediate = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, "getter_origin_refuse")
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	e.jne("getter_origin_refuse")
	e.label("getter_origin_ok")
	actorLifecycleWitnessRequireIncomingE8V3(x, int(candidate.getterOffset), "getter_origin_refuse")
	x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, actorLifecycleWitnessGetterFrameDeltaV3)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1)
	e.jne("getter_origin_refuse")
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R12V1, 63, "getter_origin_refuse")
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R15V1)
	e.jne("getter_origin_refuse")
	actorLifecycleWitnessSaveV3(x)
	actorLifecycleWitnessOwnDataV3(x, &relocs)
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R13V1, 63, "getter_refuse")
	actorLifecycleWitnessRequirePublicationV3(x, "getter_refuse")
	actorLifecycleWitnessObserveMainV3(x, "getter_refuse")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, false, "getter_refuse")
	actorLifecycleWitnessCanonicalFieldsV3(x, "getter_refuse")
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 28)
	x.mov32Imm(runtimeTrustedX64RDXV1, RuntimeTrustedProfileKernelCombinedV1)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("getter_refuse")
	actorLifecycleWitnessCheckFrameV3(x, "getter_refuse")
	// Read the entry gate's actual RX literal; a caller cannot supply an
	// expected publication continuation through RW witness Data.
	at := len(e.code)
	e.code = append(e.code, 0x48, 0x8b, 0x05)
	e.code = binary.LittleEndian.AppendUint32(e.code,
		uint32(int32(candidate.enterImmediate)-int32(at+7)))
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, "getter_refuse")
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, 64)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("getter_refuse")
	actorLifecycleWitnessRequireTailZeroV3(x, "getter_refuse")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, false, "getter_refuse")
	actorLifecycleWitnessCheckFrameV3(x, "getter_refuse")
	actorLifecycleWitnessRequirePublicationV3(x, "getter_refuse")
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1)
	actorLifecycleWitnessRestoreReturnV3(x)
	e.label("getter_refuse")
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	actorLifecycleWitnessRestoreReturnV3(x)
	e.label("getter_origin_refuse")
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	e.code = append(e.code, 0xc3)

	actorLifecycleWitnessAttachedGetterV3(&emitter, &relocs, candidate,
		actorLifecycleWitnessGetterFrameDeltaV3, "attached_bind", &candidate.attachedBindImmediate,
		&candidate.attachedBindGetterOffset, true)
	// The exact coordinator -> reactor -> owner CALL stack still derives184.
	// Its parent main is attached. It must not use the preattach R15zero rule.
	actorLifecycleWitnessAttachedGetterV3(&emitter, &relocs, candidate,
		actorLifecycleDeadlineOwnerWitnessFrameDeltaV3, "deadline_getter", &candidate.deadlineImmediate,
		&candidate.deadlineGetterOffset, false)
	actorLifecycleWitnessDeadlineLiveGetterV3(&emitter, &relocs, candidate)

	// ManifestV1 requires a real private freeze-helper CALL and the evidence
	// stop instruction. Retain both behind an unconditional refusal, as V2
	// does. Neither operation is reachable from either admitted native entry.
	e.label("unavailable_terminal")
	e.jmp("fatal")
	emitter.freezeCallV1()
	appendRuntimeEvidenceStopBlockV1(&e.code, &unit)
	e.jmp("fatal")
	e.label("fatal")
	diagnosticAt := e.appendFatalBytesV1(len(runtimeTrustedCoordinatorDiagnosticV1))
	e.label("coordinator_sha256")
	shaCode, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		return nil, err
	}
	e.code = append(e.code, shaCode...)
	if err := e.patch(); err != nil {
		return nil, err
	}
	coordinatorContract, coordinatorABI := runtimeTrustedCoordinatorEntryDigestsV1()
	providerContract, providerABI := runtimeTrustedProviderEntryDigestsV1()
	getterContract, getterABI := ActorLifecycleWitnessGetterDigestsV3()
	deadlineContract, deadlineABI := ActorLifecycleDeadlineOwnerWitnessGetterDigestsV3()
	attachedContract, attachedABI := ActorLifecycleAttachedBindWitnessGetterDigestsV3()
	liveContract, liveABI := ActorLifecycleDeadlineLiveWitnessGetterDigestsV3()
	relocs = append(
		relocs,
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: initAt, Name: "__rtm_memrt_provider_entry_v1"},
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(diagnosticAt),
			Name: actorLifecycleWitnessDiagnosticSymbolV3,
		},
	)
	unit.Object = &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_lifecycle_coordinator",
		CompilerVersion:    "tetra-actor-lifecycle-witness-native-candidate-v3",
		RequirementProfile: &profile,
		Code:               e.code,
		Data: append(
			make([]byte, ActorLifecycleWitnessBytesV3),
			[]byte(runtimeTrustedCoordinatorDiagnosticV1)...),
		Symbols: []tobj.Symbol{
			{Name: "__rtm_lifecycle_coordinator_entry_v1", Section: tobj.SymbolSectionCodeV1,
				HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: coordinatorContract,
				HasCallABIDigest: true, CallABIDigest: coordinatorABI},
			{Name: ActorLifecycleWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.getterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: getterContract,
				HasCallABIDigest: true, CallABIDigest: getterABI},
			{Name: ActorLifecycleDeadlineOwnerWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.deadlineGetterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: deadlineContract,
				HasCallABIDigest: true, CallABIDigest: deadlineABI},
			{Name: ActorLifecycleAttachedBindWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.attachedBindGetterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: attachedContract,
				HasCallABIDigest: true, CallABIDigest: attachedABI},
			{Name: ActorLifecycleDeadlineLiveWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.deadlineLiveGetterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: liveContract,
				HasCallABIDigest: true, CallABIDigest: liveABI},
			{Name: ActorLifecycleWitnessDataSymbolV3, Section: tobj.SymbolSectionDataV1},
			{Name: actorLifecycleWitnessDiagnosticSymbolV3, Section: tobj.SymbolSectionDataV1,
				Offset: ActorLifecycleWitnessBytesV3},
		},
		Relocs: relocs,
	}
	unit.ClosedTargets = []RuntimeTrustedClosedTargetV1{
		{Namespace: 1, RelocKindMask: 1 << 7, Name: ActorLifecycleWitnessDataSymbolV3, UseMask: 4},
		{Namespace: 1, RelocKindMask: 1 << 7, Name: actorLifecycleWitnessDiagnosticSymbolV3, UseMask: 4},
		{Namespace: 2, RelocKindMask: 1, Name: "__rtm_memrt_provider_entry_v1", UseMask: 1,
			ContractDigest: providerContract, CallABIDigest: providerABI},
	}
	sortRuntimeTrustedClosedTargetsV1(unit.ClosedTargets)
	unit.Sites = emitter.sites
	if _, err := tobj.MarshalObject(unit.Object); err != nil {
		return nil, fmt.Errorf("Actor lifecycle witness v3 object: %w", err)
	}
	candidate.unit = unit
	return candidate, nil
}

func TestActorLifecycleWitnessNativeCandidateV3RejectsSubstitutedSource(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ActorLifecycleWitnessNativeCandidateV3)
	}{
		{
			"origin",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Object.Code[c.enterImmediate] = 1 },
		},
		{"getter-origin", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.captureImmediate++ }},
		{"getter-entry", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.getterOffset++ }},
		{"deadline-origin", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.deadlineImmediate++ }},
		{"deadline-entry", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.deadlineGetterOffset++ }},
		{
			"deadline-zero-gate",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Object.Code[c.deadlineImmediate] = 1 },
		},
		{
			"attached-origin",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.attachedBindImmediate++ },
		},
		{
			"attached-entry",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.attachedBindGetterOffset++ },
		},
		{
			"attached-global-offset",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.attachedGlobalImmediate++ },
		},
		{
			"attached-zero-gate",
			func(
				c *ActorLifecycleWitnessNativeCandidateV3,
			) {
				c.unit.Object.Code[c.attachedBindImmediate] = 1
			},
		},
		{
			"attached-global-gate",
			func(
				c *ActorLifecycleWitnessNativeCandidateV3,
			) {
				c.unit.Object.Code[c.attachedGlobalImmediate] = 1
			},
		},
		{"live-entry", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.deadlineLiveGetterOffset++ }},
		{"live-end", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.deadlineLiveEndOffset++ }},
		{
			"live-clone-offset",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.deadlineLiveCloneImmediate++ },
		},
		{
			"live-capture-offset",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.deadlineLiveCaptureImmediate++ },
		},
		{
			"live-origin-offset",
			func(
				c *ActorLifecycleWitnessNativeCandidateV3,
			) {
				c.deadlineLiveContinuations[12].ImmediateOffset++
			},
		},
		{"live-origin-name", func(c *ActorLifecycleWitnessNativeCandidateV3) {
			c.deadlineLiveContinuations[12].ReturnSymbol = "caller"
		}},
		{"live-origin-code", func(c *ActorLifecycleWitnessNativeCandidateV3) {
			c.unit.Object.Code[c.deadlineLiveContinuations[12].ImmediateOffset] = 1
		}},
		{
			"live-clone-code",
			func(
				c *ActorLifecycleWitnessNativeCandidateV3,
			) {
				c.unit.Object.Code[c.deadlineLiveCloneImmediate] = 1
			},
		},
		{"live-capture-code", func(c *ActorLifecycleWitnessNativeCandidateV3) {
			c.unit.Object.Code[c.deadlineLiveCaptureImmediate] = 1
		}},
		{"publication", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Object.Data[0] = 2 }},
		{"generation", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Object.Data[16] = 1 }},
		{"reserved", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Object.Data[127] = 1 }},
		{
			"role",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Role = RuntimeTrustedRoleProviderV1 },
		},
		{"site", func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Sites[0].AccessClass = 12 }},
		{
			"ordinary-origin",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.Object.Relocs[0].Name = "external" },
		},
		{
			"closed-target",
			func(c *ActorLifecycleWitnessNativeCandidateV3) { c.unit.ClosedTargets[0].Name = "external" },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate, err := BuildActorLifecycleWitnessNativeCandidateV3()
			if err != nil {
				t.Fatal(err)
			}
			test.edit(candidate)
			if candidate.VerifyV3() == nil {
				t.Fatal("substituted source or gate accepted")
			}
			if _, err := candidate.SourceUnitV3(); err == nil {
				t.Fatal("substituted source was returned to a caller")
			}
			if ValidateActorLifecycleWitnessUnitV3(candidate.unit) == nil &&
				test.name != "getter-origin" &&
				test.name != "getter-entry" &&
				test.name != "deadline-origin" &&
				test.name != "deadline-entry" &&
				test.name != "attached-origin" &&
				test.name != "attached-entry" && test.name != "attached-global-offset" &&
				test.name != "live-entry" && test.name != "live-end" && test.name != "live-clone-offset" &&
				test.name != "live-capture-offset" &&
				test.name != "live-origin-offset" &&
				test.name != "live-origin-name" {
				t.Fatal("substituted complete unit accepted")
			}
		})
	}
}

func TestActorLifecycleDeadlineLiveWitnessGetterV3FiniteColdSource(t *testing.T) {
	candidate, err := BuildActorLifecycleWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := candidate.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := candidate.DeadlineLiveContinuationSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	want := actorLifecycleDeadlineLiveReturnSymbolsV3()
	if len(rows) != 13 || candidate.deadlineLiveGetterOffset <= candidate.deadlineGetterOffset ||
		candidate.deadlineLiveEndOffset <= candidate.deadlineLiveCaptureImmediate {
		t.Fatal("finite live accessor is absent")
	}
	seen := map[uint32]bool{}
	for i, row := range rows {
		at := row.ImmediateOffset
		if row.ReturnSymbol != want[i] || seen[at] || at < candidate.deadlineLiveGetterOffset ||
			at >= candidate.deadlineLiveCloneImmediate || at < 2 || int(at)+8 > len(unit.Object.Code) ||
			!bytes.Equal(unit.Object.Code[at-2:at], []byte{0x49, 0xba}) ||
			!bytes.Equal(unit.Object.Code[at:at+8], make([]byte, 8)) {
			t.Fatal("caller-supplied or nonzero continuation accepted")
		}
		seen[at] = true
	}
	rows[0].ReturnSymbol = "caller"
	rows[0].ImmediateOffset = 0
	if err := candidate.VerifyV3(); err != nil {
		t.Fatal("detached origin inventory aliases the constructor")
	}
	for _, at := range []uint32{
		candidate.deadlineLiveCloneImmediate,
		candidate.deadlineLiveCaptureImmediate,
	} {
		if !bytes.Equal(unit.Object.Code[at-2:at], []byte{0x49, 0xba}) ||
			!bytes.Equal(unit.Object.Code[at:at+8], make([]byte, 8)) {
			t.Fatal("live Data gate is not zero MOVABS")
		}
	}
	fields := map[uint64]int{}
	for _, site := range unit.Sites {
		if site.InstructionOffset < uint64(candidate.deadlineLiveGetterOffset) ||
			site.InstructionOffset >= uint64(candidate.deadlineLiveEndOffset) {
			continue
		}
		width := uint32(8)
		if site.TargetOffset == 28 {
			width = 4
		}
		if site.TargetKind != runtimeTrustedTargetLifecycleAuthorityV1 ||
			site.AccessClass != runtimeTrustedAccessAuthorityFieldAtomicV1 ||
			(site.TargetOffset != 0 && site.TargetOffset != 28 && site.TargetOffset != 32 &&
				site.TargetOffset != 40) ||
			site.AccessBytes != width {
			t.Fatalf("cold accessor expanded its role/field scope: %+v", site)
		}
		fields[site.TargetOffset]++
	}
	for offset, count := range map[uint64]int{0: 6, 28: 3, 32: 3, 40: 3} {
		if fields[offset] != count {
			t.Fatal("cold accessor omitted an exact protected recheck")
		}
	}
	firstOwn := uint32(0)
	for _, relocation := range unit.Object.Relocs {
		if relocation.At >= candidate.deadlineLiveGetterOffset &&
			relocation.At < candidate.deadlineLiveEndOffset {
			if relocation.Kind != tobj.RelocDataDisp32 ||
				relocation.Name != ActorLifecycleWitnessDataSymbolV3 {
				t.Fatal("live caller or Data gate was restamped as V1 relocation")
			}
			if firstOwn == 0 || relocation.At < firstOwn {
				firstOwn = relocation.At
			}
		}
	}
	if firstOwn <= candidate.deadlineLiveCaptureImmediate {
		t.Fatal("source is reached before all finite origin gates")
	}
	// R12 is only the bound128-byte capture header in this body. These exact
	// emitted loads would dereference forbidden frame/Runtime/child fields.
	body := unit.Object.Code[candidate.deadlineLiveGetterOffset:candidate.deadlineLiveEndOffset]
	for _, offset := range []int{-56, -48, -24, -40} {
		e := runtimeTrustedGateEmitterV1{}
		x := runtimeTrustedSHA256X64EmitterV1{gate: &e}
		x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R14V1, offset)
		if !bytes.Contains(body, e.code) {
			t.Fatal("negative issuer offset became a base-pointer comparison")
		}
	}
	for _, offset := range []int{8, 64, 128, 256, 384, 512, 640, 768} {
		for reg := 0; reg < 16; reg++ {
			e := runtimeTrustedGateEmitterV1{}
			x := runtimeTrustedSHA256X64EmitterV1{gate: &e}
			x.load64(reg, runtimeTrustedX64R12V1, offset)
			if bytes.Contains(body, e.code) {
				t.Fatalf("cold accessor contains forbidden capture load%d", offset)
			}
		}
	}
	for _, offset := range []uint32{56} {
		e := runtimeTrustedGateEmitterV1{}
		x := runtimeTrustedSHA256X64EmitterV1{gate: &e}
		actorLifecycleWitnessFSWordV3(x, offset)
		if bytes.Contains(body, e.code) {
			t.Fatal("cold accessor decoded Memory-private TLS control")
		}
	}
	entry, err := candidate.DeadlineLiveGetterCodeOffsetV3()
	if err != nil || entry != candidate.deadlineLiveGetterOffset {
		t.Fatal("live entry accessor differs")
	}
	clone, err := candidate.DeadlineLiveCloneSourceImmediateOffsetV3()
	if err != nil || clone != candidate.deadlineLiveCloneImmediate {
		t.Fatal("clone accessor differs")
	}
	capture, err := candidate.DeadlineLiveCapturedSourceImmediateOffsetV3()
	if err != nil || capture != candidate.deadlineLiveCaptureImmediate {
		t.Fatal("capture accessor differs")
	}
	contract, abi := ActorLifecycleDeadlineLiveWitnessGetterDigestsV3()
	found := false
	for _, symbol := range unit.Object.Symbols {
		if symbol.Name == ActorLifecycleDeadlineLiveWitnessGetterSymbolV3 {
			found = true
			if symbol.Offset != entry ||
				symbol.ParamSlots != 0 ||
				symbol.ReturnSlots != 1 ||
				!symbol.HasContractDigest ||
				!symbol.HasCallABIDigest || symbol.ContractDigest != contract || symbol.CallABIDigest != abi {
				t.Fatal("cold symbol contract differs")
			}
		}
	}
	if !found {
		t.Fatal("cold getter symbol absent")
	}
}

// These isolated fixtures bind artificial E8s and inject RW authority, clone
// and capture bytes. They prove local guards only. Positive parent acceptance
// proves no real private owner issuance, clone/join, Memory ACTIVE, role origin
// or immutable seal. No positive child clone/source proof is claimed here.
func TestActorLifecycleDeadlineLiveWitnessGetterV3NativeGuards(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 isolated guard fixtures")
	}
	tests := []struct {
		site     int
		mutation string
		live     bool
	}{
		{
			1,
			"live",
			true,
		},
		{1, "clone-virgin-poison", true},
		{1, "opaque-memory-control", true},
		{1, "current-root-upper", true},
		{
			6,
			"live",
			true,
		},
		{7, "clone-armed", true},
		{6, "source-claiming", true},
		{7, "source-reader", true},
		{10, "live", true},
		{11, "live", true},
		{12, "live", true},
		{13, "live", true},
		{1, "wrong-caller", false},
		{1, "wrong-e8-target", false},
		{1, "duplicate-origin", false},
		{
			1,
			"all-unbound",
			false,
		},
		{1, "global-unbound", false},
		{1, "clone-unbound", false},
		{1, "capture-unbound", false},
		{
			1,
			"entry-unbound",
			false,
		},
		{1, "clone-underflow", false},
		{1, "clone-alias-witness", false},
		{1, "capture-alias-clone", false},
		{1, "capture-phase-bound", false},
		{1, "kernel-state", false},
		{1, "authority-quiescing", false},
		{
			1,
			"root-generation-upper",
			false,
		},
		{1, "control-full-generation", false},
		{1, "publication", false},
		{1, "reserved-last", false},
		{
			1,
			"capture-authority",
			false,
		},
		{1, "capture-root", false},
		{1, "capture-witness", false},
		{1, "capture-main-local", false},
		{
			1,
			"runtime-generation-upper",
			false,
		},
		{1, "issuer-activation-upper", false},
		{1, "issuer-context-upper", false},
		{
			1,
			"issuer-capture",
			false,
		},
		{1, "issuer-row", false},
		{1, "issuer-pid", false},
		{1, "issuer-publication", false},
		{1, "tls-self", false},
		{1, "tls-id", false},
		{1, "tls-domain", false},
		{1, "tls-local", false},
		{
			1,
			"tls-allocator",
			false,
		},
		{1, "tls-route", false},
		{1, "binding-state", false},
		{1, "r15-zero", false},
		{1, "fs-zero", false},
		{
			6,
			"clone-joined",
			false,
		},
		{6, "clone-proof", false},
		{6, "clone-exit", false},
		{6, "thread-activation-upper", false},
		{
			6,
			"thread-context-upper",
			false,
		},
		{6, "thread-row", false},
		{6, "thread-tls", false},
		{6, "clone-main-tid", false},
		{
			10,
			"clone-running",
			false,
		},
		{10, "joined-child-tid", false},
		{10, "joined-bound-tid", false},
		{10, "drain-generation-upper", false},
	}
	for _, site := range []int{2, 3, 4, 5, 8, 9} {
		tests = append(tests, struct {
			site     int
			mutation string
			live     bool
		}{site, "wrong-parent-route", false})
	}
	for site := 1; site <= 13; site++ {
		tests = append(tests, struct {
			site     int
			mutation string
			live     bool
		}{1, fmt.Sprintf("unbound-%d", site), false})
	}
	for _, test := range tests {
		name := fmt.Sprintf("cold-live:%d:%s", test.site, test.mutation)
		t.Run(name, func(t *testing.T) {
			output, err := actorLifecycleWitnessRunProbeV3(
				t,
				actorLifecycleWitnessProbeELFV3(t, name, test.live),
			)
			if err != nil || !bytes.Equal(output, []byte{1}) {
				t.Fatalf("cold live guard fixture: %v, output%q", err, output)
			}
		})
	}
}

// These are isolated machine-code guard tests. The fixture supplies the
// authority and published rows; it does not construct a Memory root, issue an
// RTM role permit, prove native publication or establish an immutable seal.
// Real getpid/gettid, actual stack derivation and the emitted field/origin
// checks execute unchanged. Genuine end-to-end enter remains a separate gate.
func TestActorLifecycleWitnessNativeCandidateV3GetterGuardsNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 machine-code probe")
	}
	for _, test := range []struct {
		name string
		live bool
	}{
		{"capture-live", true}, {"bind-live", true},
		{"publication", false}, {"authority-claiming", false}, {"authority-quiescing", false},
		{"control-full-generation", false}, {"root-generation", false}, {"root-generation-upper", false},
		{"main-tid", false}, {"profile", false}, {"kernel-handle", false},
		{"retained-frame", false}, {"process-domain", false}, {"process-authority", false},
		{"entry-continuation", false}, {"reserved-first", false}, {"reserved-last", false},
		{"frame-pid", false}, {"caller-r12", false}, {"caller-frame-delta", false},
		{"capture-unbound", false}, {"bind-unbound", false}, {"all-unbound", false},
		{"wrong-caller", false}, {"wrong-e8-target", false},
		{"capture-attached-main", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			image := actorLifecycleWitnessProbeELFV3(t, test.name, test.live)
			output, err := actorLifecycleWitnessRunProbeV3(t, image)
			if err != nil || !bytes.Equal(output, []byte{1}) {
				t.Fatalf("native accessor guard %s: %v, output %q", test.name, err, output)
			}
		})
	}
}

func TestActorLifecycleWitnessNativeCandidateV3EntryRefusesUnboundAndReplayNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 machine-code probe")
	}
	for _, name := range []string{"enter-unbound", "enter-replay"} {
		t.Run(name, func(t *testing.T) {
			output, err := actorLifecycleWitnessRunProbeV3(
				t,
				actorLifecycleWitnessProbeELFV3(t, name, false),
			)
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 70 || string(output) != runtimeTrustedCoordinatorDiagnosticV1 {
				t.Fatalf("native enter did not refuse before provider work: %v, output %q", err, output)
			}
		})
	}
}

// The Deadline getter derives184 from the actual coordinator -> reactor-start
// -> private owner-create call stack. This remains an isolated fixture: bound
// immediate bytes and authority Data below do not issue a native RTM permit.
func TestActorLifecycleDeadlineOwnerWitnessGetterV3NativeGuards(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 native guard fixture")
	}
	for _, test := range []struct {
		name string
		live bool
	}{
		{"deadline-live", true}, {"deadline-existing-getters-unbound", true},
		{"deadline-unbound", false}, {"deadline-all-unbound", false},
		{"deadline-entry-unbound", false}, {"deadline-wrong-caller", false},
		{"deadline-wrong-e8-target", false}, {"deadline-caller-r12", false},
		{"deadline-caller-frame-delta", false}, {"deadline-parent-frame-delta", false},
		{"deadline-publication", false}, {"deadline-authority-quiescing", false},
		{"deadline-root-generation-upper", false}, {"deadline-main-tid", false},
		{"deadline-retained-frame", false}, {"deadline-process-domain", false},
		{"deadline-process-authority", false}, {"deadline-entry-continuation", false},
		{"deadline-reserved-last", false},
		{"deadline-preattach", false}, {"deadline-global-unbound", false},
		{"deadline-only-global-bound", false}, {"deadline-only-origin-bound", false},
		{"deadline-frame-tls", false}, {"deadline-frame-global", false},
		{
			"deadline-bootstrap-binding",
			false,
		}, {"deadline-bootstrap-local", false}, {"deadline-bootstrap-global", false},
		{"deadline-r15-zero", false}, {"deadline-r15-wrong", false}, {"deadline-fs-zero", false},
		{"deadline-tls-self", false}, {"deadline-tls-id", false}, {
			"deadline-tls-domain",
			false,
		}, {"deadline-tls-local", false},
		{"deadline-binding-state", false}, {"deadline-binding-kernel-upper", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			output, err := actorLifecycleWitnessRunProbeV3(
				t,
				actorLifecycleWitnessProbeELFV3(t, test.name, test.live),
			)
			if err != nil || !bytes.Equal(output, []byte{1}) {
				t.Fatalf("Deadline getter guard: %v, output %q", err, output)
			}
		})
	}
}

func TestActorLifecycleAttachedBindWitnessGetterV3NativeGuards(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 native guard fixture")
	}
	for _, test := range []struct {
		name string
		live bool
	}{
		{"attached-bind-live", true}, {"attached-bind-existing-getters-unbound", true},
		// Opaque Memory control is deliberately not a source of authority here.
		// This injected fixture never invokes the real Memory ACTIVE predicate.
		{"attached-bind-opaque-memory-control", true},
		{"attached-bind-unbound", false}, {"attached-bind-all-unbound", false},
		{"attached-bind-entry-unbound", false}, {"attached-bind-global-unbound", false},
		{"attached-bind-global-wrong", false},
		{"attached-bind-only-global-bound", false}, {"attached-bind-only-origin-bound", false},
		{"attached-bind-wrong-caller", false}, {"attached-bind-wrong-e8-target", false},
		{"attached-bind-caller-r12", false}, {"attached-bind-caller-frame-delta", false},
		{
			"attached-bind-preattach",
			false,
		}, {"attached-bind-r15-zero", false}, {"attached-bind-r15-wrong", false},
		{"attached-bind-fs-zero", false}, {"attached-bind-frame-tls", false}, {
			"attached-bind-frame-global",
			false,
		},
		{
			"attached-bind-bootstrap-binding",
			false,
		}, {"attached-bind-bootstrap-local", false}, {"attached-bind-bootstrap-global", false},
		{"attached-bind-tls-self", false}, {"attached-bind-tls-id", false}, {
			"attached-bind-tls-domain",
			false,
		}, {"attached-bind-tls-local", false},
		{"attached-bind-tls-allocator", false}, {"attached-bind-tls-route", false},
		{"attached-bind-kernel-state", false}, {
			"attached-bind-binding-schema",
			false,
		}, {"attached-bind-binding-bytes", false},
		{
			"attached-bind-binding-state",
			false,
		}, {"attached-bind-binding-kind", false}, {"attached-bind-binding-id", false},
		{
			"attached-bind-binding-kernel-upper",
			false,
		}, {"attached-bind-binding-tls", false}, {"attached-bind-binding-local", false},
		{"attached-bind-binding-domain", false}, {
			"attached-bind-binding-allocator",
			false,
		}, {"attached-bind-binding-route", false},
		{"attached-bind-local-self", false}, {"attached-bind-local-global", false}, {
			"attached-bind-local-binding",
			false,
		},
		{"attached-bind-local-id", false}, {
			"attached-bind-local-schema",
			false,
		}, {"attached-bind-local-bytes", false},
		{"attached-bind-local-domain", false}, {"attached-bind-local-allocator", false},
		{"attached-bind-publication", false}, {"attached-bind-authority-quiescing", false},
		{"attached-bind-root-generation-upper", false}, {"attached-bind-reserved-last", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			output, err := actorLifecycleWitnessRunProbeV3(
				t,
				actorLifecycleWitnessProbeELFV3(t, test.name, test.live),
			)
			if err != nil || !bytes.Equal(output, []byte{1}) {
				t.Fatalf("attached bind getter fixture: %v, output %q", err, output)
			}
		})
	}
}

func actorLifecycleWitnessRunProbeV3(t *testing.T, image []byte) ([]byte, error) {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source location absent")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(source), "..", "..", "..", ".."))
	cache := filepath.Join(root, ".cache", "actor-lifecycle-witness-native-v3")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.MkdirTemp(cache, "probe-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(directory); err != nil {
			t.Error(err)
		}
	})
	path := filepath.Join(directory, "witness-probe")
	if err := os.WriteFile(path, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, runErr := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native witness probe timed out: %v", ctx.Err())
	}
	return output, runErr
}

func actorLifecycleWitnessProbeELFV3(t *testing.T, mutation string, wantLive bool) []byte {
	t.Helper()
	coldLive := strings.HasPrefix(mutation, "cold-live:")
	coldSite := 1
	if coldLive {
		parts := strings.SplitN(strings.TrimPrefix(mutation, "cold-live:"), ":", 2)
		if len(parts) != 2 {
			t.Fatal("cold fixture selector absent")
		}
		var err error
		coldSite, err = strconv.Atoi(parts[0])
		if err != nil || coldSite < 1 || coldSite > 13 {
			t.Fatal("cold fixture site outside fixed inventory")
		}
		mutation = parts[1]
	}
	deadline := strings.HasPrefix(mutation, "deadline-")
	if deadline {
		mutation = strings.TrimPrefix(mutation, "deadline-")
	}
	attachedBind := strings.HasPrefix(mutation, "attached-bind-")
	if attachedBind {
		mutation = strings.TrimPrefix(mutation, "attached-bind-")
	}
	attached := (coldLive || deadline || attachedBind || mutation == "capture-attached-main") &&
		mutation != "preattach"
	const codeAddress = uint64(0x401000)
	const dataAddress = uint64(0x600000)
	const authorityAddress = dataAddress + 0x1000
	candidate, err := BuildActorLifecycleWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := candidate.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	const kernelOffset = 0x4000
	tlsOffset := (kernelOffset + runtimeabi.KernelRuntimeGlobalBytesV1 + 4095) &^ 4095
	dataBytes := 0x4000
	if attached {
		dataBytes = tlsOffset + 4096
	}
	cloneOuterOffset, captureOffset := tlsOffset+4096, tlsOffset+8192
	if coldLive {
		dataBytes = captureOffset + 4096
	}
	data := make([]byte, dataBytes)
	kernelAddress, tlsAddress := dataAddress+kernelOffset, dataAddress+uint64(tlsOffset)
	bindingOffset := kernelOffset + runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1
	localOffset := kernelOffset + runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1
	bindingAddress, localAddress := dataAddress+uint64(bindingOffset), dataAddress+uint64(localOffset)
	cloneOffset := cloneOuterOffset + 192
	cloneAddress, captureAddress := dataAddress+uint64(cloneOffset), dataAddress+uint64(captureOffset)
	copy(data, unit.Object.Data)
	put64 := func(offset int, value uint64) { binary.LittleEndian.PutUint64(data[offset:], value) }
	put64(0, 2)
	put64(8, runtimeTrustedMemrtControlActiveV1)
	put64(16, 1)
	binary.LittleEndian.PutUint32(data[28:], RuntimeTrustedProfileKernelCombinedV1)
	put64(32, 1)
	put64(48, 0x0000000100000001)
	put64(56, 0x12345678)
	put64(0x1000, runtimeTrustedMemrtControlActiveV1)
	put64(0x1000+32, 1)
	put64(0x1000+40, 1)
	data[512] = 1
	if attached {
		put32 := func(at int, value uint32) { binary.LittleEndian.PutUint32(data[at:], value) }
		put64(kernelOffset+144, 15)
		for _, field := range []struct {
			at    int
			value uint32
		}{
			{bindingOffset, 1}, {bindingOffset + 4, 192}, {bindingOffset + 8, 4}, {bindingOffset + 12, 1},
			{localOffset + 76, 1}, {localOffset + 80, 192},
		} {
			put32(field.at, field.value)
		}
		for _, field := range []struct {
			at    int
			value uint64
		}{
			{bindingOffset + 24, 1}, {bindingOffset + 32, 1}, {
				bindingOffset + 40,
				tlsAddress,
			}, {bindingOffset + 48, 0x12340001},
			{bindingOffset + 56, localAddress}, {
				bindingOffset + 64,
				0x0000000100000001,
			}, {bindingOffset + 176, 0x100000009},
			{localOffset, localAddress}, {localOffset + 8, kernelAddress}, {
				localOffset + 16,
				bindingAddress,
			}, {localOffset + 24, 1},
			{localOffset + 56, 0x12340001}, {localOffset + 88, 0x0000000100000001},
			{tlsOffset, tlsAddress}, {tlsOffset + 8, 0x12340001}, {tlsOffset + 16, 1}, {
				tlsOffset + 24,
				0x0000000100000001,
			},
			{tlsOffset + 32, localAddress}, {tlsOffset + 368, 0x100000009},
		} {
			put64(field.at, field.value)
		}
		for _, field := range []struct {
			name  string
			at    int
			value uint64
			width int
		}{
			{"tls-self", tlsOffset, tlsAddress + 8, 8}, {"tls-id", tlsOffset + 16, 2, 8},
			{
				"tls-domain",
				tlsOffset + 24,
				0x0000000100000002,
				8,
			}, {"tls-local", tlsOffset + 32, localAddress + 64, 8},
			{"tls-allocator", tlsOffset + 8, 0, 8}, {"tls-route", tlsOffset + 368, 0, 8},
			{"opaque-memory-control", tlsOffset + 56, ^uint64(0), 8}, {"kernel-state", kernelOffset, 2, 4},
			{"binding-schema", bindingOffset, 2, 4}, {"binding-bytes", bindingOffset + 4, 128, 4},
			{"binding-state", bindingOffset + 8, 3, 4}, {"binding-kind", bindingOffset + 12, 2, 4},
			{"binding-id", bindingOffset + 24, 2, 8}, {
				"binding-kernel-upper",
				bindingOffset + 32,
				1 | (1 << 32),
				8,
			},
			{"binding-tls", bindingOffset + 40, tlsAddress + 512, 8}, {
				"binding-local",
				bindingOffset + 56,
				localAddress + 64,
				8,
			},
			{
				"binding-domain",
				bindingOffset + 64,
				0x0000000100000002,
				8,
			}, {"binding-allocator", bindingOffset + 48, 0x12340002, 8},
			{
				"binding-route",
				bindingOffset + 176,
				0x10000000a,
				8,
			}, {"local-self", localOffset, localAddress + 64, 8},
			{"local-global", localOffset + 8, kernelAddress + 64, 8}, {
				"local-binding",
				localOffset + 16,
				bindingAddress + 64,
				8,
			},
			{"local-id", localOffset + 24, 2, 8}, {"local-schema", localOffset + 76, 2, 4}, {
				"local-bytes",
				localOffset + 80,
				128,
				4,
			},
			{
				"local-domain",
				localOffset + 88,
				0x0000000100000002,
				8,
			}, {"local-allocator", localOffset + 56, 0x12340002, 8},
		} {
			if mutation == field.name {
				if field.width == 4 {
					put32(field.at, uint32(field.value))
				} else {
					put64(field.at, field.value)
				}
			}
		}
	}
	if coldLive {
		const shadow = uint64(0x100000000)
		const runtimeGeneration = uint64(0x0000030000000009)
		put64(kernelOffset+48, shadow)
		put64(kernelOffset+56, 8192)
		put64(kernelOffset+64, 1)
		put64(bindingOffset+72, 1)
		for i := captureOffset + 128; i < captureOffset+896; i++ {
			data[i] = 0xa5
		}
		for _, field := range []struct {
			at    int
			value uint64
		}{
			{captureOffset, 2}, {captureOffset + 8, 1}, {captureOffset + 16, kernelAddress},
			{
				captureOffset + 24,
				bindingAddress,
			}, {captureOffset + 32, localAddress}, {captureOffset + 40, dataAddress},
			{
				captureOffset + 48,
				runtimeTrustedMemrtControlActiveV1,
			}, {captureOffset + 56, 1}, {captureOffset + 64, 1},
			{
				captureOffset + 72,
				runtimeGeneration,
			}, {captureOffset + 80, 0x100000001}, {captureOffset + 88, 0x12345678},
			{captureOffset + 96, shadow}, {captureOffset + 104, 1}, {captureOffset + 112, 1},
			{cloneOuterOffset, 1}, {cloneOuterOffset + 8, runtimeGeneration},
			{
				cloneOuterOffset + 16,
				actorLifecycleDeadlineLiveActivationV3,
			}, {cloneOuterOffset + 24, actorLifecycleDeadlineLiveContextV3},
			{cloneOuterOffset + 32, shadow + 4096}, {cloneOuterOffset + 128, 2},
			{
				cloneOuterOffset + 136,
				actorLifecycleDeadlineLiveActivationV3,
			}, {cloneOuterOffset + 144, actorLifecycleDeadlineLiveContextV3},
			{
				cloneOuterOffset + 152,
				runtimeGeneration,
			}, {cloneOuterOffset + 160, captureAddress}, {cloneOuterOffset + 168, shadow + 4096},
		} {
			put64(field.at, field.value)
		}
		if coldSite != 1 {
			put64(cloneOffset, 3)
			put64(cloneOffset+48, 2)
			put64(cloneOffset+160, uint64(64)<<32|1)
			put64(cloneOffset+168, uint64(64)<<32|2)
			put64(cloneOffset+176, actorLifecycleDeadlineLiveActivationV3)
			put64(cloneOffset+184, shadow+4096)
			put64(cloneOffset+192, actorLifecycleDeadlineLiveContextV3)
			if coldSite >= 10 {
				put64(cloneOuterOffset, 6)
				put64(cloneOffset, 5)
				put64(cloneOffset+56, 2)
				put64(cloneOuterOffset+896, 2)
				put64(cloneOuterOffset+904, runtimeGeneration)
				put64(cloneOuterOffset+912, actorLifecycleDeadlineLiveActivationV3)
				put64(cloneOuterOffset+920, actorLifecycleDeadlineLiveContextV3)
			} else if coldSite >= 8 {
				put64(cloneOuterOffset, 5)
			} else if coldSite >= 6 {
				put64(cloneOuterOffset, 2)
			}
		}
		if mutation == "clone-virgin-poison" {
			for i := cloneOffset; i < cloneOffset+512; i++ {
				data[i] = 0xa5
			}
		}
		if mutation == "current-root-upper" {
			put64(16, 0x100000009)
			put64(0x1000+40, 0x100000009)
			put64(captureOffset+56, 0x100000009)
		}
		for _, field := range []struct {
			name  string
			at    int
			value uint64
		}{
			{"capture-phase-bound", captureOffset, 4}, {
				"capture-authority",
				captureOffset + 48,
				runtimeTrustedMemrtControlActiveV1 ^ (1 << 32),
			},
			{"capture-root", captureOffset + 56, 1 | (1 << 32)}, {
				"capture-witness",
				captureOffset + 40,
				dataAddress + 64,
			},
			{"capture-main-local", captureOffset + 32, localAddress + 64}, {
				"runtime-generation-upper",
				captureOffset + 72,
				runtimeGeneration ^ (1 << 32),
			},
			{
				"issuer-activation-upper",
				cloneOuterOffset + 136,
				actorLifecycleDeadlineLiveActivationV3 ^ (1 << 32),
			},
			{
				"issuer-context-upper",
				cloneOuterOffset + 144,
				actorLifecycleDeadlineLiveContextV3 ^ (1 << 32),
			},
			{
				"issuer-capture",
				cloneOuterOffset + 160,
				captureAddress + 64,
			}, {"issuer-row", cloneOuterOffset + 168, shadow + 8192},
			{
				"issuer-publication",
				cloneOuterOffset + 128,
				1,
			}, {"clone-armed", cloneOffset, 2}, {"clone-joined", cloneOffset, 5},
			{"clone-running", cloneOffset, 3}, {
				"clone-proof",
				cloneOffset + 48,
				1,
			}, {"clone-exit", cloneOffset + 56, 2},
			{
				"thread-activation-upper",
				cloneOffset + 176,
				actorLifecycleDeadlineLiveActivationV3 ^ (1 << 32),
			},
			{"thread-context-upper", cloneOffset + 192, actorLifecycleDeadlineLiveContextV3 ^ (1 << 32)},
			{"thread-row", cloneOffset + 184, shadow + 8192}, {"thread-tls", cloneOffset + 200, tlsAddress},
			{"drain-generation-upper", cloneOuterOffset + 904, runtimeGeneration ^ (1 << 32)},
			{"source-claiming", cloneOuterOffset, 1}, {"source-reader", cloneOuterOffset, 4},
		} {
			if mutation == field.name {
				put64(field.at, field.value)
			}
		}
	}
	e := runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	x := runtimeTrustedSHA256X64EmitterV1{gate: &e}
	x.groupImm32(true, 4, runtimeTrustedX64RSPV1, ^uint32(63))
	x.sub64Imm32(runtimeTrustedX64RSPV1, 1152)
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1)
	x.xor32(runtimeTrustedX64R15V1, runtimeTrustedX64R15V1)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R13V1, dataAddress)
	x.mov32Imm(runtimeTrustedX64RAXV1, 39)
	e.code = append(e.code, 0x0f, 0x05)
	x.store64(runtimeTrustedX64R12V1, 48, runtimeTrustedX64RAXV1)
	x.store32(runtimeTrustedX64R13V1, 24, runtimeTrustedX64RAXV1)
	x.store32(runtimeTrustedX64R13V1, 0x1000+28, runtimeTrustedX64RAXV1)
	if coldLive {
		// Actual PID feeds the fixture identity. A distinct invented clone TID
		// below is byte-test input only, never a genuine clone/join receipt.
		x.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
		x.rex(true, 0, 0, runtimeTrustedX64RDXV1)
		e.code = append(e.code, 0xc1, 0xe2, 32)
		x.rex(true, runtimeTrustedX64RDXV1, 0, runtimeTrustedX64RAXV1)
		e.code = append(e.code, 0x09, 0xd0)
		x.store64(runtimeTrustedX64R13V1, captureOffset+120, runtimeTrustedX64RAXV1)
		x.store64(runtimeTrustedX64R13V1, cloneOuterOffset+176, runtimeTrustedX64RAXV1)
		if mutation == "issuer-pid" {
			x.add64Imm32(runtimeTrustedX64RAXV1, 1)
			x.store64(runtimeTrustedX64R13V1, cloneOuterOffset+176, runtimeTrustedX64RAXV1)
		}
		if coldSite != 1 {
			x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 24)
			if mutation != "clone-main-tid" {
				x.add64Imm32(runtimeTrustedX64RAXV1, 1)
			}
			x.store64(runtimeTrustedX64R13V1, cloneOffset+8, runtimeTrustedX64RAXV1)
			for _, at := range []int{16, 24, 28} {
				x.store32(runtimeTrustedX64R13V1, cloneOffset+at, runtimeTrustedX64RAXV1)
			}
			if coldSite < 10 || mutation == "joined-child-tid" {
				x.store32(runtimeTrustedX64R13V1, cloneOffset+20, runtimeTrustedX64RAXV1)
			}
			if mutation == "joined-bound-tid" {
				x.add64Imm32(runtimeTrustedX64RAXV1, 1)
				x.store32(runtimeTrustedX64R13V1, cloneOffset+24, runtimeTrustedX64RAXV1)
			}
		}
	}
	if mutation == "main-tid" {
		x.add32Imm32(runtimeTrustedX64RAXV1, 1)
		x.store32(runtimeTrustedX64R13V1, 24, runtimeTrustedX64RAXV1)
	}
	if mutation == "frame-pid" {
		x.add64Imm32(runtimeTrustedX64RAXV1, 1)
		x.store64(runtimeTrustedX64R12V1, 48, runtimeTrustedX64RAXV1)
	}
	x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64R12V1)
	if coldLive {
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, 1)
		x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64RAXV1)
	}
	if mutation == "retained-frame" {
		x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 64)
		x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64RAXV1)
	}
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, 0x0000000100000001)
	x.store64(runtimeTrustedX64R12V1, 0, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, 0x12345678)
	x.store64(runtimeTrustedX64R12V1, 8, runtimeTrustedX64RAXV1)
	if attached {
		// These TLS and Kernel rows are injected guard fixtures. Setting actual
		// FS here does not invoke Memory attach or prove its private ACTIVE state.
		for _, field := range []struct {
			at    int
			value uint64
		}{
			{40, tlsAddress}, {
				128,
				bindingAddress,
			}, {136, localAddress}, {144, kernelAddress}, {568, kernelAddress},
		} {
			value := field.value
			switch {
			case field.at == 40 && mutation == "frame-tls":
				value += 512
			case field.at == 568 && mutation == "frame-global":
				value += 64
			case field.at == 128 && mutation == "bootstrap-binding":
				value += 64
			case field.at == 136 && mutation == "bootstrap-local":
				value += 64
			case field.at == 144 && mutation == "bootstrap-global":
				value += 64
			}
			appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, value)
			x.store64(runtimeTrustedX64R12V1, field.at, runtimeTrustedX64RAXV1)
		}
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R15V1, localAddress)
		if mutation == "r15-zero" {
			x.xor32(runtimeTrustedX64R15V1, runtimeTrustedX64R15V1)
		}
		if mutation == "r15-wrong" {
			x.add64Imm32(runtimeTrustedX64R15V1, 64)
		}
		x.mov32Imm(runtimeTrustedX64RAXV1, 158)
		x.mov32Imm(runtimeTrustedX64RDIV1, 0x1002) // Isolated fixture ARCH_SET_FS.
		fsAddress := tlsAddress
		if mutation == "fs-zero" {
			fsAddress = 0
		}
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RSIV1, fsAddress)
		e.code = append(e.code, 0x0f, 0x05)
		appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
		e.jne("probe_failure")
	}
	enter := strings.HasPrefix(mutation, "enter-")
	if !enter {
		e.jmp("after_entry_edge")
	}
	x.mov32Imm(runtimeTrustedX64RDIV1, 1)
	x.mov64(runtimeTrustedX64RSIV1, runtimeTrustedX64R12V1)
	e.call("unit_entry")
	entryReturn := len(e.code)
	e.label("after_entry_edge")
	useBind := mutation == "bind-live" || mutation == "bind-unbound"
	if coldLive {
		// No retained frame authority enters the cold live accessor.
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R12V1, 1)
		e.call(fmt.Sprintf("cold_live_call_%02d", coldSite))
	} else if deadline {
		e.call("deadline_coordinator")
	} else if attachedBind {
		e.call("kernel_attached_bind")
	} else if useBind {
		e.call("kernel_bind")
	} else {
		e.call("kernel_capture")
	}
	if wantLive {
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, dataAddress)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		e.jne("probe_failure")
	} else {
		appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
		e.jne("probe_failure")
	}
	x.mov32Imm(runtimeTrustedX64RAXV1, 1)
	x.mov32Imm(runtimeTrustedX64RDIV1, 1)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RSIV1, dataAddress+512)
	x.mov32Imm(runtimeTrustedX64RDXV1, 1)
	e.code = append(e.code, 0x0f, 0x05)
	x.mov32Imm(runtimeTrustedX64RAXV1, 231)
	x.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
	e.code = append(e.code, 0x0f, 0x05, 0x0f, 0x0b)
	var captureReturn, bindReturn int
	for _, kind := range []string{"capture", "bind"} {
		e.label("kernel_" + kind)
		actorLifecycleWitnessSaveV3(x)
		scratch := 32
		if mutation == "caller-frame-delta" {
			scratch = 24
		}
		x.sub64Imm32(runtimeTrustedX64RSPV1, scratch)
		x.lea64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1, 48+scratch)
		if mutation == "caller-r12" {
			x.add64Imm32(runtimeTrustedX64R12V1, 64)
		}
		if mutation == "wrong-e8-target" {
			e.call("foreign_getter_edge")
		} else {
			e.call("unit_getter")
		}
		if kind == "capture" {
			captureReturn = len(e.code)
		} else {
			bindReturn = len(e.code)
		}
		x.add64Imm32(runtimeTrustedX64RSPV1, scratch)
		actorLifecycleWitnessRestoreReturnV3(x)
	}
	var attachedBindReturn int
	var coldReturns [actorLifecycleDeadlineLiveContinuationCountV3]int
	if coldLive {
		for site := 1; site <= 13; site++ {
			e.label(fmt.Sprintf("cold_live_call_%02d", site))
			if mutation == "wrong-e8-target" && site == coldSite {
				e.call("foreign_cold_getter_edge")
			} else {
				e.call("unit_cold_getter")
			}
			coldReturns[site-1] = len(e.code)
			e.code = append(e.code, 0xc3)
		}
		e.label("foreign_cold_getter_edge")
		e.jmp("unit_cold_getter")
	}
	if attachedBind {
		e.label("kernel_attached_bind")
		actorLifecycleWitnessSaveV3(x)
		scratch := 32
		if mutation == "caller-frame-delta" {
			scratch = 24
		}
		x.sub64Imm32(runtimeTrustedX64RSPV1, scratch)
		// R12 is preserved from the independent actual retained entry frame.
		if mutation == "caller-r12" {
			x.add64Imm32(runtimeTrustedX64R12V1, 64)
		}
		if mutation == "wrong-e8-target" {
			e.call("foreign_attached_getter_edge")
		} else {
			e.call("unit_attached_getter")
		}
		attachedBindReturn = len(e.code)
		x.add64Imm32(runtimeTrustedX64RSPV1, scratch)
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("foreign_attached_getter_edge")
		e.jmp("unit_attached_getter")
	}

	var deadlineReturn int
	if deadline {
		e.label("deadline_coordinator")
		actorLifecycleWitnessSaveV3(x)
		if mutation == "parent-frame-delta" {
			x.sub64Imm32(runtimeTrustedX64RSPV1, 8)
		}
		e.call("deadline_start")
		if mutation == "parent-frame-delta" {
			x.add64Imm32(runtimeTrustedX64RSPV1, 8)
		}
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("deadline_start")
		actorLifecycleWitnessSaveV3(x)
		e.call("deadline_owner")
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("deadline_owner")
		actorLifecycleWitnessSaveV3(x)
		ownerScratch := 32
		if mutation == "caller-frame-delta" {
			ownerScratch = 24
		}
		x.sub64Imm32(runtimeTrustedX64RSPV1, ownerScratch)
		// Preserve the actual retained R12 from _start, independently of the
		// nested stack depth. The getter derives RSP+184 and compares it.
		if mutation == "caller-r12" {
			x.add64Imm32(runtimeTrustedX64R12V1, 64)
		}
		if mutation == "wrong-e8-target" {
			e.call("foreign_deadline_getter_edge")
		} else {
			e.call("unit_deadline_getter")
		}
		deadlineReturn = len(e.code)
		x.add64Imm32(runtimeTrustedX64RSPV1, ownerScratch)
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("foreign_deadline_getter_edge")
		e.jmp("unit_deadline_getter")
	}
	e.label("foreign_getter_edge")
	e.jmp("unit_getter")
	e.label("probe_failure")
	x.mov32Imm(runtimeTrustedX64RAXV1, 231)
	x.mov32Imm(runtimeTrustedX64RDIV1, 113)
	e.code = append(e.code, 0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.code = append(e.code, 0x90)
	}
	unitOffset := len(e.code)
	e.label("unit_entry")
	e.labels["unit_getter"] = unitOffset + int(candidate.getterOffset)
	e.labels["unit_attached_getter"] = unitOffset + int(candidate.attachedBindGetterOffset)
	e.labels["unit_deadline_getter"] = unitOffset + int(candidate.deadlineGetterOffset)
	e.labels["unit_cold_getter"] = unitOffset + int(candidate.deadlineLiveGetterOffset)
	e.code = append(e.code, unit.Object.Code...)
	if err := e.patch(); err != nil {
		t.Fatal(err)
	}
	patch := func(at int, target uint64) {
		delta := int64(target) - int64(codeAddress+uint64(at+4))
		if at < 0 || at+4 > len(e.code) || delta < -1<<31 || delta > 1<<31-1 {
			t.Fatal("native witness probe rel32 out of range")
		}
		binary.LittleEndian.PutUint32(e.code[at:], uint32(int32(delta)))
	}
	for _, relocation := range unit.Object.Relocs {
		switch relocation.Name {
		case ActorLifecycleWitnessDataSymbolV3:
			patch(unitOffset+int(relocation.At), dataAddress)
		case actorLifecycleWitnessDiagnosticSymbolV3:
			patch(unitOffset+int(relocation.At), dataAddress+128)
		case "__rtm_memrt_provider_entry_v1":
			patch(unitOffset+int(relocation.At), codeAddress+uint64(e.labels["probe_failure"]))
		default:
			t.Fatalf("unexpected isolated probe ordinary target %s", relocation.Name)
		}
	}
	for _, site := range unit.Sites {
		target := uint64(0)
		switch site.TargetKind {
		case 1:
			target = dataAddress + 0x2000 + site.TargetOffset
		case 3:
			target = authorityAddress + site.TargetOffset
		case 4:
			target = dataAddress + 0x3000 + site.TargetOffset
		case 7:
			target = codeAddress + uint64(e.labels["probe_failure"])
		default:
			t.Fatalf("unexpected isolated probe privileged target %d", site.TargetKind)
		}
		patch(unitOffset+int(site.PatchOffset), target)
	}
	entryAddress := codeAddress + uint64(entryReturn)
	put64(64, entryAddress)
	binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.enterImmediate):], entryAddress)
	binary.LittleEndian.PutUint64(
		e.code[unitOffset+int(candidate.captureImmediate):],
		codeAddress+uint64(captureReturn),
	)
	binary.LittleEndian.PutUint64(
		e.code[unitOffset+int(candidate.bindImmediate):],
		codeAddress+uint64(bindReturn),
	)
	if coldLive {
		// These are isolated fixture bindings. A real plan derives its13 rows
		// from the complete authenticated owner object and Code origins.
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
		for i, row := range candidate.deadlineLiveContinuations {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(row.ImmediateOffset):],
				codeAddress+uint64(coldReturns[i]),
			)
		}
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.attachedGlobalImmediate):],
			kernelAddress,
		)
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.deadlineLiveCloneImmediate):],
			cloneAddress,
		)
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.deadlineLiveCaptureImmediate):],
			captureAddress,
		)
		clearGate := func(at uint32) { binary.LittleEndian.PutUint64(e.code[unitOffset+int(at):], 0) }
		for i, row := range candidate.deadlineLiveContinuations {
			if mutation == fmt.Sprintf("unbound-%d", i+1) || mutation == "all-unbound" {
				clearGate(row.ImmediateOffset)
			}
		}
		for _, gate := range []struct {
			name string
			at   uint32
		}{
			{"global-unbound", candidate.attachedGlobalImmediate}, {
				"clone-unbound",
				candidate.deadlineLiveCloneImmediate,
			},
			{
				"capture-unbound",
				candidate.deadlineLiveCaptureImmediate,
			}, {"entry-unbound", candidate.enterImmediate},
		} {
			if mutation == gate.name || mutation == "all-unbound" {
				clearGate(gate.at)
			}
		}
		if mutation == "wrong-caller" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveContinuations[coldSite-1].ImmediateOffset):],
				codeAddress+uint64(coldReturns[coldSite-1])+1,
			)
		}
		if mutation == "duplicate-origin" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveContinuations[1].ImmediateOffset):],
				codeAddress+uint64(coldReturns[coldSite-1]),
			)
		}
		if mutation == "clone-underflow" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.deadlineLiveCloneImmediate):], 64)
		}
		if mutation == "clone-alias-witness" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveCloneImmediate):],
				dataAddress+192,
			)
		}
		if mutation == "capture-alias-clone" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveCaptureImmediate):],
				cloneAddress,
			)
		}
	}
	if deadline || attachedBind {
		originAt, originReturn := candidate.attachedBindImmediate, attachedBindReturn
		if deadline {
			originAt, originReturn = candidate.deadlineImmediate, deadlineReturn
		}
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(originAt):], codeAddress+uint64(originReturn))
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.attachedGlobalImmediate):],
			kernelAddress,
		)
		if mutation == "unbound" || mutation == "all-unbound" || mutation == "only-global-bound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(originAt):], 0)
		}
		if mutation == "global-unbound" || mutation == "all-unbound" || mutation == "only-origin-bound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.attachedGlobalImmediate):], 0)
		}
		if mutation == "global-wrong" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.attachedGlobalImmediate):],
				kernelAddress+64,
			)
		}
		if mutation == "existing-getters-unbound" || mutation == "all-unbound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.captureImmediate):], 0)
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
		}
		if mutation == "entry-unbound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.enterImmediate):], 0)
		}
		if mutation == "wrong-caller" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(originAt):],
				codeAddress+uint64(originReturn)+1,
			)
		}
	}
	switch mutation {
	case "publication":
		put64(0, 1)
	case "authority-claiming":
		put64(0x1000, runtimeTrustedMemrtControlClaimingV1)
	case "authority-quiescing":
		put64(0x1000, runtimeTrustedMemrtControlQuiescingV1)
	case "control-full-generation":
		put64(8, runtimeTrustedMemrtControlActiveV1^(1<<48))
	case "root-generation":
		put64(16, 2)
	case "root-generation-upper":
		put64(16, 1|(1<<32))
	case "profile":
		binary.LittleEndian.PutUint32(data[28:], 1)
	case "kernel-handle":
		put64(32, 2)
	case "process-domain":
		put64(48, 0x0000000100000002)
	case "process-authority":
		put64(56, 0x12345679)
	case "entry-continuation":
		put64(64, entryAddress+1)
	case "reserved-first":
		put64(72, 1)
	case "reserved-last":
		put64(120, 1)
	case "capture-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.captureImmediate):], 0)
	case "bind-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
	case "all-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.captureImmediate):], 0)
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
	case "wrong-caller":
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.captureImmediate):],
			codeAddress+uint64(captureReturn)+1,
		)
	case "enter-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.enterImmediate):], 0)
	}
	const codeFileOffset = 0x1000
	dataFileOffset := (codeFileOffset + len(e.code) + 0xfff) &^ 0xfff
	image := make([]byte, dataFileOffset+len(data))
	copy(image[codeFileOffset:], e.code)
	copy(image[dataFileOffset:], data)
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:], 2)
	binary.LittleEndian.PutUint16(image[18:], 62)
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[24:], codeAddress)
	binary.LittleEndian.PutUint64(image[32:], 64)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[54:], 56)
	binary.LittleEndian.PutUint16(image[56:], 2)
	for index, segment := range []struct {
		offset, address, size uint64
		flags                 uint32
	}{{0, codeAddress - codeFileOffset, uint64(codeFileOffset + len(e.code)), 5},
		{uint64(dataFileOffset), dataAddress, uint64(len(data)), 6}} {
		program := image[64+56*index:]
		binary.LittleEndian.PutUint32(program[0:], 1)
		binary.LittleEndian.PutUint32(program[4:], segment.flags)
		binary.LittleEndian.PutUint64(program[8:], segment.offset)
		binary.LittleEndian.PutUint64(program[16:], segment.address)
		binary.LittleEndian.PutUint64(program[24:], segment.address)
		binary.LittleEndian.PutUint64(program[32:], segment.size)
		binary.LittleEndian.PutUint64(program[40:], segment.size)
		binary.LittleEndian.PutUint64(program[48:], 4096)
	}
	if len(e.code) >= int(dataAddress-codeAddress) {
		t.Fatal(fmt.Errorf("native witness probe Code overlaps Data"))
	}
	return image
}
