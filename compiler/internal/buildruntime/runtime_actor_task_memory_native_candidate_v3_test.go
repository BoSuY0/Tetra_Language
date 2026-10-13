package buildruntime

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func actorNativeCatalogsTestV3(
	t *testing.T,
) (*runtimeabi.ActorTaskMemoryIdentityCatalogV2, *runtimeabi.MemoryActorChildBindingCatalogV2) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("actual test source path absent")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	read := func(spec runtimeabi.ActorTaskMemoryIdentitySourceSpecV2) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		tag := regexp.MustCompile(
			"<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" + regexp.QuoteMeta(
				spec.SourceEntryID,
			) + "\npayload_sha256=([0-9a-f]{64})\n-->\n",
		)
		match := tag.FindAllStringSubmatchIndex(text, -1)
		if len(match) != 1 || !strings.HasSuffix(text[:match[0][0]], "```\n") {
			t.Fatal("actual authored identity tag absent")
		}
		end := match[0][0] - 4
		start := strings.LastIndex(text[:end], "```text\n")
		if start < 0 {
			t.Fatal("actual authored body absent")
		}
		body := text[start+8 : end]
		digest := sha256.Sum256([]byte(body))
		if len(body) != spec.PreimageBytes || hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 ||
			text[match[0][2]:match[0][3]] != spec.AuthoredSHA256 {
			t.Fatal("actual authored body changed")
		}
		return body
	}
	var sources []runtimeabi.ActorTaskMemoryIdentitySourceV2
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		sources = append(
			sources,
			runtimeabi.ActorTaskMemoryIdentitySourceV2{ID: spec.ID, AuthoredPreimage: read(spec)},
		)
	}
	identity, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}
	var parents []runtimeabi.MemoryActorChildBindingSourceV2
	for _, spec := range runtimeabi.MemoryActorChildBindingParentSourcesV2() {
		parents = append(
			parents,
			runtimeabi.MemoryActorChildBindingSourceV2{Schema: spec.Schema, AuthoredPreimage: read(spec)},
		)
	}
	bindings, err := runtimeabi.BuildMemoryActorChildBindingCatalogV2(identity, parents)
	if err != nil {
		t.Fatal(err)
	}
	return identity, bindings
}

func actorNativeObjectTestV3(t *testing.T, object *tobj.Object) *tobj.Object {
	t.Helper()
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	return clone
}

func actorNativeLiteralTestV3(t *testing.T, code []byte, field uint32) uint64 {
	t.Helper()
	if field < 2 || uint64(field)+8 > uint64(len(code)) {
		t.Fatal("recorded full64 literal outside actual Code")
	}
	if (code[field-2] != 0x48 && code[field-2] != 0x49) || code[field-1] < 0xb8 ||
		code[field-1] > 0xbf {
		t.Fatal("recorded literal lacks its real MOVABS")
	}
	return binary.LittleEndian.Uint64(code[field : field+8])
}

func TestActorTaskMemoryNativeCandidateV3ActualDistinctGenerationProducers(t *testing.T) {
	identity, bindings := actorNativeCatalogsTestV3(t)
	reactor, err := execkernel.BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := execkernel.ActorReactorFDOwnerNativeCandidateSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	activation := actorNativeLiteralTestV3(
		t,
		reactor.Code,
		uint32(issuer.ActivationPublicationImmediateAt),
	)
	context := actorNativeLiteralTestV3(t, reactor.Code, uint32(issuer.ContextPublicationImmediateAt))
	if activation == 0 || context == 0 || activation == context || activation>>32 == 0 ||
		context>>32 == 0 {
		t.Fatal("real issuer conflates or truncates independent full generations")
	}
	receiver, err := memrt.BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := memrt.LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 {
		t.Fatal("real six native receiver operations absent")
	}
	for _, entry := range entries {
		for _, field := range []struct {
			fact   memrt.KernelNormalStackCloneOwnerReceiverCompareV2
			want   uint64
			offset int32
		}{{entry.Activation, activation, 8}, {entry.Context, context, 16}} {
			if field.fact.SourceSymbol != execkernel.ActorReactorFDOwnerSourceSymbolV3 ||
				field.fact.SourceAddend != 128 ||
				field.fact.SourceOffset != field.offset {
				t.Fatal("receiver compares a different native issuer field")
			}
			if actorNativeLiteralTestV3(t, receiver.Code, field.fact.LiteralFieldOffset) != field.want ||
				binary.LittleEndian.Uint64(field.fact.LiteralTemplate[2:]) != field.want {
				t.Fatalf("actual receiver%s differs from emitted issuer", entry.Name)
			}
		}
	}
	// Values come from the two genuine emitted publication sites. No duplicated
	// test seed, caller generation, model row or active-state fixture is used.
}

func TestActorTaskMemoryNativeCandidateV3ActualCaptureCommitReaderOrder(t *testing.T) {
	identity, bindings := actorNativeCatalogsTestV3(t)
	retained, err := execkernel.BuildActorRetainedMainOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateActorRetainedMainOwnerCandidateV2(
		retained,
		identity,
		bindings,
	); err != nil {
		t.Fatal(err)
	}
	retainedObject, err := retained.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	publications := retained.EntrySitesV2()
	if len(publications) != 2 {
		t.Fatal("actual retained capture/bind publication pair absent")
	}
	for _, site := range publications {
		if actorNativeLiteralTestV3(
			t,
			retainedObject.Code,
			site.PublicationValueImmediate,
		) != site.PublicationTo ||
			uint64(site.PublicationCompareExchangeOffset)+5 > uint64(len(retainedObject.Code)) ||
			!bytes.Equal(
				retainedObject.Code[site.PublicationCompareExchangeOffset:site.PublicationCompareExchangeOffset+
					5],
				[]byte{0xf0, 0x48, 0x0f, 0xb1, 0x0b},
			) {
			t.Fatal("retained publication is not the actual conditional full64 CAS")
		}
	}
	captured := publications[0].PublicationTo
	if captured == publications[1].PublicationTo {
		t.Fatal("capture and child-bound phases collapse")
	}
	reactor, err := execkernel.BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := execkernel.ActorReactorFDOwnerNativeCandidateSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	if actorNativeLiteralTestV3(
		t,
		reactor.Code,
		uint32(issuer.BindCaptureStateImmediateAt),
	) != captured {
		t.Fatal("reactor reader bind demands future retained publication")
	}
	receiver, err := memrt.BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := memrt.LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Capture.SourceSymbol != execkernel.ActorRetainedMainSourceSymbolV2 ||
			entry.Capture.SourceOffset != 0 ||
			actorNativeLiteralTestV3(t, receiver.Code, entry.Capture.LiteralFieldOffset) != captured {
			t.Fatal("Memory demands future child-bound capture before reader bind")
		}
	}
	coordinator, protocol, err := buildActorChildrenCoordinatorWithSitesNativeV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	ordered := []uint32{
		protocol.Prepare06CallDisplacementOffset,
		protocol.StartCallDisplacementOffset,
		protocol.Finalize06CallDisplacementOffset,
		protocol.CommitCallDisplacementOffset,
		protocol.CommittedPhaseInstructionOffset,
		protocol.ReaderBindCallDisplacementOffset,
	}
	for i, field := range ordered {
		if i > 0 && field <= ordered[i-1] {
			t.Fatal("actual finalize06/commit/reader ordering changed")
		}
	}
	phase := protocol.CommittedPhaseInstructionOffset
	if uint64(phase)+15 > uint64(len(coordinator.Code)) || coordinator.Code[phase] != 0xb8 ||
		coordinator.Code[phase+5] != 0xba ||
		binary.LittleEndian.Uint32(coordinator.Code[phase+6:]) != uint32(publications[1].PublicationTo) ||
		!bytes.Equal(coordinator.Code[phase+10:phase+15], []byte{0xf0, 0x48, 0x0f, 0xb1, 0x13}) {
		t.Fatal("actual committed publication does not precede reader bind")
	}
	if protocol.StartupDrainCallDisplacementOffset >= protocol.StartupJoinCallDisplacementOffset {
		t.Fatal("startup join precedes real drain")
	}
	for kind := 6; kind >= 1; kind-- {
		field := protocol.AbortCallDisplacementOffsets[kind-1]
		if field <= protocol.StartupJoinCallDisplacementOffset ||
			(kind < 6 && field <= protocol.AbortCallDisplacementOffsets[kind]) {
			t.Fatal("reverse abort can precede actual startup join or reverse order changed")
		}
	}
	// This checks actual constructor edges and publication values only. Final
	// Memory BUSY fences still prohibit reader publication and reclaim. No
	// native capture/commit/reader/join success is created by the test.
}

func TestActorTaskMemoryNativeCandidateV3CoordinatorFailureBalancedReturn(t *testing.T) {
	identity, bindings := actorNativeCatalogsTestV3(t)
	object, site, err := buildActorChildrenCoordinatorWithSitesNativeV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	status := site.FatalStatusInstructionOffset
	field := site.FatalReturnJumpDisplacementOffset
	epilogue := site.FailureReturnEpilogueOffset
	if uint64(status)+5 > uint64(len(object.Code)) || object.Code[status] != 0xb8 ||
		binary.LittleEndian.Uint32(object.Code[status+1:]) != 1 ||
		field != status+6 ||
		object.Code[field-1] != 0xe9 {
		t.Fatal("fatal source does not return exact nonzero status")
	}
	target := int64(field) + 4 + int64(int32(binary.LittleEndian.Uint32(object.Code[field:])))
	if target != int64(epilogue) || uint64(epilogue)+9 > uint64(len(object.Code)) ||
		!bytes.Equal(
			object.Code[epilogue:epilogue+9],
			[]byte{0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3},
		) {
		t.Fatal("fatal source does not preserve actual five-push CALL/RET stack")
	}
	// The paired actual entry must separately prove status JNZ reaches its
	// existing exit_group231 before bind. This source test is not group proof.
}

func TestActorTaskMemoryNativeCandidateV3MaintenanceAuthenticTransform(t *testing.T) {
	source, err := memrt.BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	if err := memrt.ValidateMaintenanceObject(source); err != nil {
		t.Fatal(err)
	}
	original, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	output := actorNativeObjectTestV3(t, source)
	rows, err := actorNativeTransformMaintenanceV3(source, output)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()) {
		t.Fatal("exact two authored root loads absent")
	}
	reversed := actorNativeObjectTestV3(t, output)
	for _, row := range rows {
		if row.TargetSymbol != runtimeabi.MemoryActorChildRootSlotV1Symbol ||
			row.DisplacementOffset != row.InstructionOffset+3 ||
			!bytes.Equal(row.SourceInstruction[:], runtimeabi.MemoryRuntimePrivateProcessRootLoadV1()) ||
			!bytes.Equal(
				output.Code[row.InstructionOffset:row.InstructionOffset+21],
				row.TransformedInstruction[:],
			) ||
			!bytes.Equal(
				row.TransformedInstruction[:10],
				[]byte{0x48, 0x8d, 0x3d, 0, 0, 0, 0, 0x48, 0x8b, 0x3f},
			) {
			t.Fatal("root-slot value semantics or exact source template changed")
		}
		for _, b := range row.TransformedInstruction[10:] {
			if b != 0x90 {
				t.Fatal("nonsemantic root tail changed")
			}
		}
		copy(reversed.Code[row.InstructionOffset:row.InstructionOffset+21], row.SourceInstruction[:])
	}
	for i, relocation := range source.Relocs {
		reversed.Relocs[i] = relocation
	}
	back, err := tobj.MarshalObject(reversed)
	if err != nil {
		t.Fatal(err)
	}
	still, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(back, original) || !bytes.Equal(still, original) {
		t.Fatal("non-root byte or predecessor source changed")
	}
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"source-byte", func(o *tobj.Object) { o.Code[rows[0].InstructionOffset+8] ^= 1 }},
		{"extra-root", func(o *tobj.Object) { o.Relocs = append(o.Relocs, o.Relocs[len(o.Relocs)-1]) }},
		{"wrong-slot", func(o *tobj.Object) {
			for i := range o.Relocs {
				if o.Relocs[i].Kind == tobj.RelocDataDisp32 {
					o.Relocs[i].Name = "__caller_root"
					break
				}
			}
		}},
		{"unchanged-byte", func(o *tobj.Object) { o.Code[0] ^= 1 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := actorNativeObjectTestV3(t, source)
			mutation.edit(changed)
			if _, err := actorNativeTransformMaintenanceV3(
				changed,
				actorNativeObjectTestV3(t, changed),
			); err == nil {
				t.Fatal("substituted source transform accepted")
			}
		})
	}
}

func TestActorTaskMemoryNativeCandidateV3CompleteReplayAndDetachedViews(t *testing.T) {
	identity, bindings := actorNativeCatalogsTestV3(t)
	candidate, err := BuildRuntimeActorTaskMemoryNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := candidate.ObjectsV3()
	if err != nil {
		t.Fatal(err)
	}
	sources, err := candidate.SourceObjectsV3()
	if err != nil {
		t.Fatal(err)
	}
	units, err := candidate.TrustedUnitsV3()
	if err != nil {
		t.Fatal(err)
	}
	sites, err := candidate.NativeOriginSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != int(actorNativeOrdinaryCountV3) || len(sources) != len(objects) ||
		len(units) != 4 ||
		len(sites) == 0 {
		t.Fatal("closed ordinary/role/source inventory incomplete")
	}
	entryCounts := make(map[uint32]int)
	for _, site := range sites {
		if site.TargetKind == NativeOriginTargetEntryContinuationV3 {
			location, name, err := actorNativeEntryCalleeIdentityV3(site.EntryContinuation)
			if err != nil {
				t.Fatal(err)
			}
			if site.Callee != location || site.CalleeSymbol != name {
				t.Fatal("actual entry continuation lost its exact constructor callee")
			}
			entryCounts[site.EntryContinuation]++
		}
	}
	for entry := NativeOriginEntryEnterV3; entry <= NativeOriginEntryBindV3; entry++ {
		if entryCounts[entry] == 0 {
			t.Fatal("actual entry CALL enum is absent")
		}
	}
	for _, test := range []struct {
		name   string
		change func(*NativeOriginSiteV3)
	}{
		{
			"missing-entry-callee",
			func(s *NativeOriginSiteV3) { s.Callee = NativeOriginLocationV3{}; s.CalleeSymbol = "" },
		},
		{"foreign-entry-callee", func(s *NativeOriginSiteV3) {
			s.Callee = NativeOriginLocationV3{2, actorNativeChildrenCoordinatorObjectV3}
		}},
		{
			"wrong-entry-symbol",
			func(s *NativeOriginSiteV3) { s.CalleeSymbol = ActorChildrenInitializeNativeSymbolV3 },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := actorNativeCopySitesV3(sites)
			found := false
			for i := range changed {
				if changed[i].TargetKind == NativeOriginTargetEntryContinuationV3 &&
					changed[i].EntryContinuation == NativeOriginEntryEnterV3 {
					test.change(&changed[i])
					found = true
					break
				}
			}
			if !found {
				t.Fatal("actual enter gate absent")
			}
			if err := actorNativeSortValidateSitesV3(changed, units, objects); err == nil {
				t.Fatal("entry return with wrong actual E8 callee accepted")
			}
		})
	}
	resource, err := BuildActorTaskMemoryRuntimeImageResourceCandidateV3(candidate)
	if err != nil {
		t.Fatal(err)
	}
	extent, err := resource.SourceExtentV3()
	if err != nil {
		t.Fatal(err)
	}
	reactorWire, err := tobj.MarshalObject(sources[actorNativeReactorObjectV3])
	if err != nil {
		t.Fatal(err)
	}
	if extent.SourceWireDigest != sha256.Sum256(reactorWire) ||
		extent.Source.Index != actorNativeReactorObjectV3 {
		t.Fatal("planned source extent points to a different constructor")
	}
	objects[actorNativeImageResourceObjectV3].RData[80] ^= 1
	sites[0].InstructionTemplate[0] ^= 1
	units[1].Object.Code[0] ^= 1
	if err := candidate.VerifyV3(); err != nil {
		t.Fatal("detached views retained aliases:", err)
	}
	changed := *candidate
	changed.sourceWires = append([][]byte(nil), candidate.sourceWires...)
	changed.sourceWires[actorNativeReactorObjectV3] = append(
		[]byte(nil),
		changed.sourceWires[actorNativeReactorObjectV3]...)
	changed.sourceWires[actorNativeReactorObjectV3][0] ^= 1
	if changed.VerifyV3() == nil {
		t.Fatal("opaque source-wire substitution accepted")
	}
	changed = *candidate
	changed.maintenanceRoots = append(
		[]ActorNativeMaintenanceRootTransformSiteV3(nil),
		candidate.maintenanceRoots...)
	changed.maintenanceRoots[0].TargetSymbol = "__caller_root"
	if changed.VerifyV3() == nil {
		t.Fatal("opaque constructor transform substitution accepted")
	}
	// Full compiler-source replay is necessary. It is not final placement,
	// role consumption, actual native execution, admission or terminal proof.
}

func TestActorTaskMemoryNativeCandidateV3PendingProviderCALLIndex(t *testing.T) {
	identity, bindings := actorNativeCatalogsTestV3(t)
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	base, err := trustedunits.BuildActorTaskMemoryNativeProviderBaseV3(full)
	if err != nil {
		t.Fatal(err)
	}
	child, err := memrt.BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := memrt.ValidateLinuxX64ActorChildNativeCandidateV2(
		identity,
		bindings,
		child,
	); err != nil {
		t.Fatal(err)
	}
	actorOwner, err := memrt.BuildLinuxX64ActorOwnerNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := memrt.ValidateLinuxX64ActorOwnerNativeCandidateV2(
		identity,
		bindings,
		actorOwner,
	); err != nil {
		t.Fatal(err)
	}
	stack, err := memrt.BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := memrt.ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
		identity,
		bindings,
		stack,
	); err != nil {
		t.Fatal(err)
	}
	provider, pending, err := actorNativeProviderV3(base, []*tobj.Object{child, actorOwner, stack})
	if err != nil {
		t.Fatal(err)
	}
	reactor, err := execkernel.BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateActorReactorFDOwnerNativeCandidateV3(reactor); err != nil {
		t.Fatal(err)
	}
	deadlineOwner, err := execkernel.BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateActorDeadlineInternalOwnerNativeCandidateV2(
		deadlineOwner,
		identity,
	); err != nil {
		t.Fatal(err)
	}
	ownerObject, err := deadlineOwner.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	ownerEntries := deadlineOwner.EntrySitesV2()
	if len(ownerEntries) != 7 ||
		ownerEntries[6].EntrySymbol != execkernel.ActorDeadlineInternalOwnerSourceGetSymbolV2 {
		t.Fatal("actual owner getter entry absent")
	}
	resource, err := BuildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		t.Fatal(err)
	}
	resourceObject, err := resource.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	resourceEntries, err := resource.EntrySitesV3()
	if err != nil || len(resourceEntries) != 1 {
		t.Fatal("actual resource getter entry absent:", err)
	}
	caller := NativeOriginLocationV3{NativeOriginLocationTrustedV3, 1}
	// This is an isolated private-index regression over genuine constructor
	// outputs. It is not a complete inventory, native image, permit or issuer.
	newIndex := func(t *testing.T) *actorNativeSymbolIndexV3 {
		t.Helper()
		index := &actorNativeSymbolIndexV3{
			objects: make(map[NativeOriginLocationV3]*tobj.Object),
			symbols: make(map[string]actorNativeOwnedSymbolV3),
			calls:   make(map[actorNativeCallKeyV3]actorNativeOwnedSymbolV3),
		}
		for _, source := range []struct {
			location NativeOriginLocationV3
			object   *tobj.Object
		}{
			{caller, provider.Object},
			{NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeReactorObjectV3}, reactor},
			{
				NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeDeadlineOwnerObjectV3},
				ownerObject,
			},
			{
				NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeImageResourceObjectV3},
				resourceObject,
			},
		} {
			object := actorNativeObjectTestV3(t, source.object)
			index.objects[source.location] = object
			for _, symbol := range object.Symbols {
				if _, duplicate := index.symbols[symbol.Name]; duplicate {
					t.Fatal("authentic source symbol duplicated")
				}
				index.symbols[symbol.Name] = actorNativeOwnedSymbolV3{source.location, symbol}
			}
		}
		return index
	}
	ownerCall, resourceCall, actualCalls := -1, -1, 0
	for i, row := range pending {
		if row.relocation.Kind != tobj.RelocCallRel32 {
			continue
		}
		actualCalls++
		if row.relocation.Name == ownerEntries[6].EntrySymbol {
			if ownerCall >= 0 {
				t.Fatal("actual owner CALL duplicated")
			}
			ownerCall = i
		}
		if row.relocation.Name == ActorRuntimeImageResourceGetterSymbolV3 {
			if resourceCall >= 0 {
				t.Fatal("actual resource CALL duplicated")
			}
			resourceCall = i
		}
	}
	if actualCalls != 4 || ownerCall < 0 || resourceCall < 0 {
		t.Fatal("actual four pending provider CALLs incomplete")
	}
	fixtures := []struct {
		name, returned, callee string
		location               NativeOriginLocationV3
		field                  uint32
		pendingIndex           int
	}{
		{
			"owner",
			ownerEntries[6].IncomingReturnSymbol,
			ownerEntries[6].EntrySymbol,
			NativeOriginLocationV3{
				NativeOriginLocationOrdinaryV3,
				actorNativeDeadlineOwnerObjectV3,
			},
			ownerEntries[6].ExpectedContinuationImmediate,
			ownerCall,
		},
		{
			"resource",
			ActorRuntimeImageResourceMemoryReturnSymbolV3,
			ActorRuntimeImageResourceGetterSymbolV3,
			NativeOriginLocationV3{
				NativeOriginLocationOrdinaryV3,
				actorNativeImageResourceObjectV3,
			},
			resourceEntries[0].ExpectedContinuationImmediateOffset,
			resourceCall,
		},
	}
	gate := func(index *actorNativeSymbolIndexV3, fixture int) (NativeOriginSiteV3, error) {
		row := fixtures[fixture]
		returned, present := index.symbols[row.returned]
		if !present || returned.location != caller || returned.symbol.HasSignature ||
			returned.symbol.Offset < 4 {
			return NativeOriginSiteV3{}, fmt.Errorf("actual provider return absent")
		}
		var sites []NativeOriginSiteV3
		err := actorNativeAddContinuationGateV3(
			&sites,
			row.location,
			index.objects[row.location],
			row.field-2,
			row.field,
			NativeOriginPatchMovAbs64V3,
			caller,
			returned.symbol.Offset-4,
			index,
			row.callee,
		)
		if err != nil {
			return NativeOriginSiteV3{}, err
		}
		if len(sites) != 1 {
			return NativeOriginSiteV3{}, fmt.Errorf("actual continuation cardinality changed")
		}
		return sites[0], nil
	}
	t.Run("genuine-owner-and-resource", func(t *testing.T) {
		index := newIndex(t)
		before, err := tobj.MarshalObject(index.objects[caller])
		if err != nil {
			t.Fatal(err)
		}
		for i := range fixtures {
			if _, err := gate(
				index,
				i,
			); err == nil ||
				!strings.Contains(err.Error(), "recorded continuation gate changed") {
				t.Fatal("original missing CALL record did not refuse")
			}
		}
		if err := actorNativeRegisterPendingProviderCallsV3(index, pending); err != nil {
			t.Fatal(err)
		}
		if len(index.calls) != actualCalls {
			t.Fatal("genuine pending CALL registration incomplete")
		}
		for i, row := range fixtures {
			call := pending[row.pendingIndex]
			returned := index.symbols[row.returned]
			if call.location != caller || call.relocation.Addend != 0 ||
				returned.symbol.Offset != call.relocation.At+4 ||
				!bytes.Equal(
					index.objects[caller].Code[call.relocation.At-1:call.relocation.At+4],
					[]byte{0xe8, 0, 0, 0, 0},
				) {
				t.Fatal("actual provider E8/return/zero-addend changed")
			}
			site, err := gate(index, i)
			if err != nil || site.TargetKind != NativeOriginTargetSourceContinuationV3 ||
				site.Target != caller ||
				site.ContinuationCallOffset != call.relocation.At ||
				site.Callee != row.location ||
				site.CalleeSymbol != row.callee {
				t.Fatal("actual callee-bound continuation absent:", err)
			}
			if !bytes.Equal(index.objects[row.location].Code[row.field:row.field+8], make([]byte, 8)) {
				t.Fatal("private-index registration wrote an origin gate")
			}
		}
		after, err := tobj.MarshalObject(index.objects[caller])
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("CALL registration changed complete provider wire:", err)
		}
	})
	for _, test := range []struct {
		name   string
		change func(*actorNativeSymbolIndexV3, *[]actorNativePendingRelocationV3)
	}{
		{"missing-opcode", func(index *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			index.objects[caller].Code[(*rows)[ownerCall].relocation.At-1] = 0
		}},
		{"wrong-opcode", func(index *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			index.objects[caller].Code[(*rows)[ownerCall].relocation.At-1] = 0xe9
		}},
		{"nonzero-rel32", func(index *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			index.objects[caller].Code[(*rows)[ownerCall].relocation.At] = 1
		}},
		{"missing-callee", func(index *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			delete(index.symbols, (*rows)[ownerCall].relocation.Name)
		}},
		{
			"wrong-named-callee",
			func(index *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
				index.symbols[(*rows)[ownerCall].relocation.Name] =
					index.symbols[(*rows)[resourceCall].relocation.Name]
			},
		},
		{
			"missing-signature",
			func(index *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
				name := (*rows)[ownerCall].relocation.Name
				callee := index.symbols[name]
				callee.symbol.HasSignature = false
				index.symbols[name] = callee
			},
		},
		{
			"non-Code-callee",
			func(index *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
				name := (*rows)[ownerCall].relocation.Name
				callee := index.symbols[name]
				callee.symbol.Section = tobj.SymbolSectionDataV1
				index.symbols[name] = callee
			},
		},
		{"nonzero-addend", func(_ *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			(*rows)[ownerCall].relocation.Addend = 1
		}},
		{"wrong-source", func(_ *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			(*rows)[ownerCall].location = fixtures[0].location
		}},
		{"duplicate-record", func(_ *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			*rows = append(*rows, (*rows)[ownerCall])
		}},
		{"unsupported-kind", func(_ *actorNativeSymbolIndexV3, rows *[]actorNativePendingRelocationV3) {
			(*rows)[ownerCall].relocation.Kind = tobj.RelocRDataDisp32
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			index := newIndex(t)
			rows := append([]actorNativePendingRelocationV3(nil), pending...)
			test.change(index, &rows)
			if err := actorNativeRegisterPendingProviderCallsV3(index, rows); err == nil {
				t.Fatal("mismatched pending CALL accepted")
			}
		})
	}
	t.Run("wrong-pending-callee-continuation", func(t *testing.T) {
		index := newIndex(t)
		rows := append([]actorNativePendingRelocationV3(nil), pending...)
		rows[ownerCall].relocation.Name = rows[resourceCall].relocation.Name
		if err := actorNativeRegisterPendingProviderCallsV3(index, rows); err != nil {
			t.Fatal(err)
		}
		// Index shape alone cannot authorize a changed source relocation. The
		// unchanged declared gate must still reject this different callee.
		if _, err := gate(
			index,
			0,
		); err == nil ||
			!strings.Contains(err.Error(), "recorded continuation gate changed") {
			t.Fatal("different authentic callee substituted for owner continuation")
		}
	})
	for i, row := range fixtures {
		t.Run("missing-"+row.name+"-record", func(t *testing.T) {
			index := newIndex(t)
			rows := make([]actorNativePendingRelocationV3, 0, len(pending)-1)
			for n, call := range pending {
				if n != row.pendingIndex {
					rows = append(rows, call)
				}
			}
			if err := actorNativeRegisterPendingProviderCallsV3(index, rows); err != nil {
				t.Fatal(err)
			}
			if _, err := gate(
				index,
				i,
			); err == nil ||
				!strings.Contains(err.Error(), "recorded continuation gate changed") {
				t.Fatal("missing exact CALL record accepted as a continuation")
			}
		})
	}
	// No test maps or runs Code, or writes runtime authority Data. These records
	// remain private host derivations; complete source replay and final native
	// placement/role/writer/lifetime proofs remain separate requirements.
}
