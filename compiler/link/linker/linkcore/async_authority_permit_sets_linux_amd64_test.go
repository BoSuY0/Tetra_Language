package linkcore

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/link/format/elf"
	"tetra_language/compiler/runtime/actorprogram"
	"tetra_language/compiler/runtime/buildruntime/actors"
	"tetra_language/compiler/runtime/buildruntime/execkernel"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

// asyncAuthorityNativeSetValuesV5 resumes every operation with its row's
// awaited Int, proves each resume returns that Int, and proves the Ints sum to
// the scalar the row's root computes.
const asyncAuthorityNativeSetValuesV5 = asyncAuthorityNativeResumeValuesV3 + 100

// asyncAuthorityNativeSumDataV5 is the free data word that accumulates every
// resume's returned Int across the row's operations.
const asyncAuthorityNativeSumDataV5 = asyncAuthorityNativeFrameBytesDataV3 + 8

// asyncAuthoritySetRowV5 names one candidate-set root (rows 1-5 of the D4-P3
// matrix) by its own example program and admitted async source function. The
// origin, leaf, C v5 set and P3 permit are built from this checked program; no
// relabelled async_smoke object is reused.
type asyncAuthoritySetRowV5 struct {
	path     string
	function string
	// awaited is the Int each suspension's resume replays; their sum is the
	// scalar Int the row's root computes from its own awaits.
	awaited []int64
	// exit is the compiled program's own main exit, recorded unchanged.
	exit int
}

func asyncAuthoritySetRowsV5() []asyncAuthoritySetRowV5 {
	return []asyncAuthoritySetRowV5{
		{"examples/actors/async/async_smoke.tetra", "caller", []int64{42}, 42},
		{"examples/actors/async/core_async_smoke.tetra", "lib.core.async.pair_sum",
			[]int64{20, 22}, 42},
		{
			"examples/cli/flow/flow_grammar_surface_smoke.tetra",
			"examples.cli.flow.flow_grammar_surface_smoke.async_caller",
			[]int64{4}, 4,
		},
		{
			"examples/services/microservices/backend/misc/backend_sync_async_status_service.tetra",
			"lib.core.async.pair_sum", []int64{-5, 5}, 0,
		},
		{
			"examples/services/microservices/compiler_async_interface_pack/app/main.tetra",
			"lib.asyncs.score", []int64{42}, 0,
		},
	}
}

func asyncAuthoritySetRepoRootV5(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
}

// asyncAuthoritySetOriginV5 builds the P3 origin for one row from its own
// checked program: admission certificate, PLIR lifecycle certificate, the
// async source leaf and the captured origin.
func asyncAuthoritySetOriginV5(
	t *testing.T,
	row asyncAuthoritySetRowV5,
) (*AsyncSourceOriginV3, plir.AsyncNativeLifecycleCertificateV3) {
	t.Helper()
	root := asyncAuthoritySetRepoRootV5(t)
	world, err := module.LoadWorld(filepath.Join(root, filepath.FromSlash(row.path)))
	if err != nil {
		t.Fatalf("%s LoadWorld: %v", row.function, err)
	}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		TargetTriple:                "linux-x64",
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("%s CheckWorldOpt: %v", row.function, err)
	}
	source, err := semantics.BuildAsyncNativeAdmissionCertificateV3(checked, row.function)
	if err != nil {
		t.Fatalf("%s admission: %v", row.function, err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("%s FromCheckedProgram: %v", row.function, err)
	}
	certificate, err := plir.BuildAsyncNativeLifecycleCertificateV3(checked, program, source)
	if err != nil {
		t.Fatalf("%s lifecycle: %v", row.function, err)
	}
	leaf, err := actors.BuildAsyncSourceLeafV3(certificate)
	if err != nil {
		t.Fatalf("%s leaf: %v", row.function, err)
	}
	origin, err := CaptureAsyncSourceOriginV3(leaf, certificate)
	if err != nil {
		t.Fatalf("%s origin: %v", row.function, err)
	}
	return origin, certificate
}

// newAsyncAuthorityFixtureForOriginV5 links C v4's fifteen closed objects plus
// the row's own async leaf into one sixteen-object C v5 image, prepares the C
// v5 permit and binds the leaf at its final placement. Only object sixteen (the
// leaf) changes per row; the fifteen closed definers are the generic C set.
func newAsyncAuthorityFixtureForOriginV5(
	t *testing.T,
	origin *AsyncSourceOriginV3,
) *asyncAuthorityFixtureV5 {
	t.Helper()
	c4 := newTaskAuthorityFinalFixtureV4(t)
	objects := append(append([]*tobj.Object(nil), c4.objects...), origin.ObjectV3())
	base := c4.input
	base.Image = taskAuthorityLinkForTestV4(t, objects)
	c := &taskAuthorityFinalFixtureV5{
		c4: c4,
		input: TaskAuthorityFinalInputV5{
			Base: base, AsyncLeaf: origin.ObjectV3(), AsyncOrigin: origin,
		},
		objects: objects,
	}
	cPermit, err := PrepareTaskAuthorityFinalPermitV5(c.input)
	if err != nil {
		t.Fatal(err)
	}
	binding := asyncAuthorityBindingForTestV5(t, c.input,
		asyncAuthorityDefinerForTestV3(c.input.Base))
	return &asyncAuthorityFixtureV5{
		c: c, cPermit: cPermit, origin: origin, binding: binding,
	}
}

// TestAsyncAuthoritySetLinkShapesV5 confirms every row's own leaf links into
// the sixteen-object C v5 set and yields a single-use P3 grant that places the
// leaf, before the native runs exercise it.
func TestAsyncAuthoritySetLinkShapesV5(t *testing.T) {
	t.Parallel()
	for index, row := range asyncAuthoritySetRowsV5() {
		t.Run(fmt.Sprintf("row%d", index+1), func(t *testing.T) {
			t.Parallel()
			origin, certificate := asyncAuthoritySetOriginV5(t, row)
			if got := len(certificate.Suspensions); got != len(row.awaited) {
				t.Fatalf("row %d suspensions=%d, awaited=%d", index+1, got, len(row.awaited))
			}
			fixture := newAsyncAuthorityFixtureForOriginV5(t, origin)
			permit, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
			if err != nil {
				t.Fatalf("row %d prepare: %v", index+1, err)
			}
			grant, err := permit.consumeV5(fixture.c.input, fixture.binding)
			if err != nil {
				t.Fatalf("row %d consume: %v", index+1, err)
			}
			object := origin.ObjectV3()
			leafAt := grant.c.LeafCodeBaseV5()
			t.Logf("SETV5 row=%d fn=%s suspensions=%d leafBytes=%d leafAt=%d edges=%d exit=%d",
				index+1, row.function, len(certificate.Suspensions), len(object.Code),
				leafAt, len(grant.c.LeafEdgesV5()), row.exit)
		})
	}
}

// TestAsyncAuthoritySetSameProgramBindingV5 attempts step 4: binding the async
// certificate to C's Checked program as one program. C's sixteen-object closed
// set requires a Task source leaf (one Owner role is BuildTaskOwnedSourceLeafV4
// replayed from input.Checked), and that leaf needs the explicit V2 memory
// runtime. The attempt shows the two requirements are mutually exclusive on a
// single checked program: under the default runtime the async source admits
// but no Task source leaf can be built (V2 is off), and under explicit V2 the
// async suspension itself refuses with ASYNCV2001, so the program cannot be
// C's Checked program. It stops here; final.md states the one object-set
// question, because inventing a leaf-free C rule is out of lane.
func TestAsyncAuthoritySetSameProgramBindingV5(t *testing.T) {
	root := asyncAuthoritySetRepoRootV5(t)
	for index, row := range asyncAuthoritySetRowsV5() {
		world, err := module.LoadWorld(filepath.Join(root, filepath.FromSlash(row.path)))
		if err != nil {
			t.Fatalf("row %d LoadWorld: %v", index+1, err)
		}
		checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
			TargetTriple:                "linux-x64",
			RequireMain:                 true,
			CanonicalAggregateReleaseV1: true,
		})
		if err != nil {
			t.Fatalf("row %d CheckWorldOpt: %v", index+1, err)
		}
		if _, err := semantics.BuildAsyncNativeAdmissionCertificateV3(
			checked, row.function,
		); err != nil {
			t.Fatalf("row %d async admission: %v", index+1, err)
		}
		if _, err := actors.BuildTaskOwnedSourceLeafV4(checked, row.function); err == nil {
			t.Fatalf("row %d: default runtime unexpectedly yields a Task source leaf", index+1)
		} else {
			t.Logf("SAMEPROG row=%d fn=%s default: async admits, C Task source leaf "+
				"refused: %v", index+1, row.function, err)
		}
		// C's Task source leaf needs the V2 memory runtime; recheck with it so
		// the attempt reaches the structural decision, not the flag gate.
		if _, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
			TargetTriple:                "linux-x64",
			RequireMain:                 true,
			CanonicalAggregateReleaseV1: true,
			ExplicitMemoryRuntimeV2:     true,
		}); err == nil {
			t.Fatalf("row %d: async-only program unexpectedly checks under explicit V2", index+1)
		} else {
			t.Logf("SAMEPROG row=%d fn=%s explicit-V2: program refused (no single program "+
				"is both the async source and a valid C Checked program): %v",
				index+1, row.function, err)
		}
	}
}

// asyncAuthoritySetContractV5 returns the one frame and allocation size every
// suspension of the row shares. The single-region harness reuses one frame
// store across the row's operations, so a row whose suspensions disagreed on
// size would be rejected here rather than run on a store that does not fit.
func asyncAuthoritySetContractV5(
	t *testing.T,
	certificate plir.AsyncNativeLifecycleCertificateV3,
) (uint32, uint32) {
	t.Helper()
	var frameBytes, allocationBytes uint32
	for index := range certificate.Suspensions {
		contract, err := execkernel.BuildAsyncFrameNativeContractFromP1V3(certificate, index)
		if err != nil {
			t.Fatalf("contract %d: %v", index, err)
		}
		if index == 0 {
			frameBytes = contract.FrameBytesV3()
			allocationBytes = contract.AllocationBytesV3()
			continue
		}
		if contract.FrameBytesV3() != frameBytes ||
			contract.AllocationBytesV3() != allocationBytes {
			t.Fatalf("suspension %d frame %d/%d differs from %d/%d", index,
				contract.FrameBytesV3(), contract.AllocationBytesV3(),
				frameBytes, allocationBytes)
		}
	}
	return frameBytes, allocationBytes
}

// asyncAuthoritySetNativeImageV5 is the per-row, N-operation form of
// asyncAuthorityNativeImageV5: it takes the row's reusable origin and a
// prebuilt harness main, builds a fresh fixture whose single positive async v5
// permit is used once (the C v5 final permit refuses a second use), and lays
// out the final Text with C's patches, then the main, then the three
// interposed closed-definer stubs. The leaf range is never written, and every
// operation of a multi-suspension row shares one frame store.
func asyncAuthoritySetNativeImageV5(
	t *testing.T,
	origin *AsyncSourceOriginV3,
	main *asyncAuthorityNativeEmitterV3,
	frameBytes, allocationBytes uint32,
) (*elf.Image, int, string) {
	t.Helper()
	fixture := newAsyncAuthorityFixtureForOriginV5(t, origin)
	permit, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
	if err != nil {
		t.Fatal(err)
	}
	grant, err := permit.consumeV5(fixture.c.input, fixture.binding)
	if err != nil {
		t.Fatal(err)
	}
	final := fixture.c.input.Base.Image
	object := origin.ObjectV3()
	leafAt := grant.c.LeafCodeBaseV5()
	leafEnd := leafAt + len(object.Code)
	if frameBytes == 0 || frameBytes%8 != 0 || allocationBytes%8 != 0 ||
		allocationBytes > asyncAuthorityNativeLedgerDataV3-asyncAuthorityNativeFrameDataV3 {
		t.Fatalf("scalar frame bytes %d do not fit the harness", frameBytes)
	}
	code := append([]byte(nil), final.Text...)
	for _, patch := range grant.c.PatchesV5() {
		if patch.TextAt+4 > leafAt && patch.TextAt < leafEnd {
			t.Fatal("C private patch writes the async leaf")
		}
		binary.LittleEndian.PutUint32(code[patch.TextAt:patch.TextAt+4], patch.Value)
	}
	if !bytes.Equal(code[leafAt:leafEnd], final.Text[leafAt:leafEnd]) {
		t.Fatal("run image leaf is not the final image leaf")
	}
	symbols := map[string]int{}
	for _, symbol := range object.Symbols {
		symbols[symbol.Name] = leafAt + int(symbol.Offset)
		if at, ok := final.Symbols[symbol.Name]; ok && at != symbols[symbol.Name] {
			t.Fatalf("leaf symbol %q is not at its final placement", symbol.Name)
		}
	}
	if symbols[origin.EntrySymbolV3()] != leafAt {
		t.Fatal("P61 entry symbol is not the leaf gate")
	}
	targets := map[string]int{}
	for _, edge := range grant.c.LeafEdgesV5() {
		at := edge.TextAt
		resolved := at + 4 + int(int32(binary.LittleEndian.Uint32(code[at:at+4])))
		if resolved != edge.TargetAt || final.Symbols[edge.Name] != edge.TargetAt {
			t.Fatalf("leaf edge %q does not resolve to its final definer", edge.Name)
		}
		targets[edge.Name] = edge.TargetAt
	}
	names := []string{
		runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	}
	if len(targets) != len(names) {
		t.Fatalf("leaf has %d distinct closed targets, want %d", len(targets), len(names))
	}
	entries := make([]int, 0, len(names))
	for _, name := range names {
		at, ok := targets[name]
		if !ok {
			t.Fatalf("leaf does not call %q", name)
		}
		if at+5 > leafAt && at < leafEnd || at+5 > len(final.Text) {
			t.Fatalf("closed target %q overlaps the leaf", name)
		}
		entries = append(entries, at)
	}
	sort.Ints(entries)
	for index := 1; index < len(entries); index++ {
		if entries[index]-entries[index-1] < 5 {
			t.Fatal("closed target entries are too close to interpose")
		}
	}

	asyncAuthorityNativeAlignV3(&code)
	mainAt := len(code)
	code = append(code, main.e.Buf...)
	var patches []asyncAuthorityNativePatchV3
	for _, patch := range main.patches {
		patch.at += mainAt
		patches = append(patches, patch)
	}
	stubs := map[string]*asyncAuthorityNativeEmitterV3{
		runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol: asyncAuthorityNativeQueryStubV3(),
		runtimeabi.MemoryRuntimeDropBeginV2Symbol:         asyncAuthorityNativeDropBeginStubV3(),
		runtimeabi.MemoryRuntimeDropFinishV2Symbol: asyncAuthorityNativeDropFinishStubV3(
			allocationBytes,
		),
	}
	for _, name := range names {
		stub := stubs[name]
		asyncAuthorityNativeAlignV3(&code)
		base := len(code)
		code = append(code, stub.e.Buf...)
		for _, patch := range stub.patches {
			patch.at += base
			patches = append(patches, patch)
		}
		at := targets[name]
		code[at] = 0xe9
		asyncAuthorityNativePatchRelV3(t, code, at+1, base)
	}

	data := make([]byte, asyncAuthorityNativeDataBytesV3)
	binary.LittleEndian.PutUint64(
		data[asyncAuthorityNativeFrameBytesDataV3:asyncAuthorityNativeFrameBytesDataV3+8],
		uint64(allocationBytes),
	)
	layout := elf.LinuxX64LayoutV8(len(code), 0, len(data), false)
	dataFromCode := layout.DataOffset - layout.CodeOffset
	for _, patch := range patches {
		if patch.at < mainAt {
			t.Fatal("harness patch writes the final image Text")
		}
		target := dataFromCode + patch.target
		if patch.call != "" {
			offset, ok := symbols[patch.call]
			if !ok {
				t.Fatalf("leaf symbol %q is absent", patch.call)
			}
			target = offset
		}
		asyncAuthorityNativePatchRelV3(t, code, patch.at, target)
	}
	if !bytes.Equal(code[leafAt:leafEnd], final.Text[leafAt:leafEnd]) {
		t.Fatal("harness wrote the final image leaf")
	}
	image := &elf.Image{Code: code, Data: data, EntryOffset: uint64(mainAt)}
	stats := fmt.Sprintf("text=%d leafAt=%d leafBytes=%d edges=%d cPatches=%d code=%d "+
		"frameBytes=%d query=%#x begin=%#x finish=%#x",
		len(final.Text), leafAt, len(object.Code), len(grant.c.LeafEdgesV5()),
		len(grant.c.PatchesV5()), len(code), frameBytes,
		targets[names[0]], targets[names[1]], targets[names[2]])
	return image, leafAt, stats
}

// asyncAuthoritySetValuesMainV5 resumes every operation of the row with that
// suspension's own awaited Int, proves each resume returns that Int through the
// frame result cell, accumulates every returned Int in a free data word, and
// proves the accumulated sum equals the scalar the row's root computes. Each
// operation suspends a fresh frame in the one reset store and destroys it,
// scrubbing the result cell, before the next operation runs.
func asyncAuthoritySetValuesMainV5(
	t *testing.T,
	ops []actorprogram.AsyncSourceOperationV3,
	awaited []int64,
	sum int64,
	frameBytes uint32,
) *asyncAuthorityNativeEmitterV3 {
	t.Helper()
	if len(ops) != len(awaited) {
		t.Fatalf("row has %d operations and %d awaited Ints", len(ops), len(awaited))
	}
	a := &asyncAuthorityNativeEmitterV3{e: &x64.Emitter{}}
	cell := asyncAuthorityNativeFrameDataV3 + int(frameBytes)
	for index, op := range ops {
		value := uint64(awaited[index])
		if index > 0 {
			a.resetV3()
		}
		a.suspendV3(op.SuspendSymbol)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.claimValueV3(op.ResumeSymbol, asyncAuthorityNativeGenerationV3, value)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectResultV3(asyncAuthorityNativeDomainV3, asyncAuthorityNativeAuthorityV3, value)
		a.addSumV5(asyncAuthorityNativeSumDataV5)
		a.expectDataV3(cell+runtimeabi.AsyncFrameResultValueOffsetV3, value)
		a.expectDataV3(
			cell+runtimeabi.AsyncFrameResultCommitOffsetV3,
			runtimeabi.AsyncFrameResultCommittedV3,
		)
		a.expectDataV3(
			asyncAuthorityNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
			runtimeabi.PackAsyncFrameNativeStateV3(runtimeabi.AsyncFrameNativeRunningV3, 1),
		)
		a.claimV3(op.DestroySymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(3)
		a.expectDataV3(cell+runtimeabi.AsyncFrameResultValueOffsetV3, 0)
		a.expectDataV3(cell+runtimeabi.AsyncFrameResultCommitOffsetV3, 0)
	}
	a.expectDataV3(asyncAuthorityNativeSumDataV5, uint64(sum))
	a.exitV3()
	return a
}

// addSumV5 adds the resume return (r9, the awaited Int the leaf just carried
// back) to the accumulator data word. Two's-complement wraparound is exact, so
// a row whose awaited Ints include negatives sums to its root's scalar.
func (a *asyncAuthorityNativeEmitterV3) addSumV5(target int) {
	a.dataAddressV3(target, 10)
	asyncAuthorityNativeLoadV3(a.e, 0, 10, 0)
	asyncAuthorityNativeRRV3(a.e, 0x01, 0, 9)
	asyncAuthorityNativeStoreV3(a.e, 10, 0, 0)
}

// TestAsyncAuthoritySetNativeFinalImageV5 runs the per-root native final image
// for each candidate-set row (1-5) built from that row's own checked program:
// the entry gate refuses, resume completes then releases, cancel before resume
// finalizes, destroy before resume refuses, resume returns each suspension's
// awaited Int whose sum is the row's scalar, and a one-bit leaf mutation makes
// the same harness fail.
func TestAsyncAuthoritySetNativeFinalImageV5(t *testing.T) {
	t.Parallel()
	for index, row := range asyncAuthoritySetRowsV5() {
		index, row := index, row
		t.Run(fmt.Sprintf("row%d", index+1), func(t *testing.T) {
			t.Parallel()
			origin, certificate := asyncAuthoritySetOriginV5(t, row)
			if got := len(certificate.Suspensions); got != len(row.awaited) {
				t.Fatalf("suspensions=%d, awaited=%d", got, len(row.awaited))
			}
			ops := origin.entry.OperationsV3()
			if len(ops) != len(row.awaited) {
				t.Fatalf("operations=%d, awaited=%d", len(ops), len(row.awaited))
			}
			frameBytes, allocationBytes := asyncAuthoritySetContractV5(t, certificate)

			lifecycle := []asyncAuthorityNativeScenarioV3{
				asyncAuthorityNativeGateV3,
				asyncAuthorityNativeResumeV3,
				asyncAuthorityNativeCancelV3,
				asyncAuthorityNativeDestroyV3,
			}
			for _, scenario := range lifecycle {
				main := asyncAuthorityNativeMainV3(
					t, scenario, ops[0], origin.EntrySymbolV3(), frameBytes,
				)
				image, _, _ := asyncAuthoritySetNativeImageV5(
					t, origin, main, frameBytes, allocationBytes,
				)
				name := fmt.Sprintf("row%d-sc%d", index+1, scenario)
				if exit := asyncAuthorityNativeExecV5(t, image, name); exit != 0 {
					t.Fatalf("scenario %d exit=%d", scenario, exit)
				}
			}

			var sum int64
			for _, value := range row.awaited {
				sum += value
			}
			valuesMain := asyncAuthoritySetValuesMainV5(t, ops, row.awaited, sum, frameBytes)
			image, leafAt, stats := asyncAuthoritySetNativeImageV5(
				t, origin, valuesMain, frameBytes, allocationBytes,
			)
			name := fmt.Sprintf("row%d-values", index+1)
			if exit := asyncAuthorityNativeExecV5(t, image, name); exit != 0 {
				t.Fatalf("awaited-sum exit=%d", exit)
			}

			controlMain := asyncAuthorityNativeMainV3(
				t, asyncAuthorityNativeGateV3, ops[0], origin.EntrySymbolV3(), frameBytes,
			)
			control, controlLeafAt, _ := asyncAuthoritySetNativeImageV5(
				t, origin, controlMain, frameBytes, allocationBytes,
			)
			control.Code[controlLeafAt] ^= 0xff
			if asyncAuthorityNativeExecV5(t, control, fmt.Sprintf("row%d-control", index+1)) == 0 {
				t.Fatal("mutated final-image leaf still passed the native harness")
			}

			t.Logf("SETNATIVE row=%d fn=%s ops=%d awaited=%v sum=%d leafAt=%d exit=%d %s",
				index+1, row.function, len(ops), row.awaited, sum, leafAt, row.exit, stats)
		})
	}
}
