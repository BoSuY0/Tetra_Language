package linkcore

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/runtimeabi"
)

// The native P3 v5 tests run the async source leaf where the linker placed it
// in the sixteen-object C v5 final image, after the one positive async v5
// permit was used. The executable Code is the final image Text with C's private
// patches written, so the leaf bytes and their resolved call fields are the
// linker's. Each closed definer the leaf calls is interposed at its final
// entry address by a five-byte jmp to a harness stub; the leaf range itself is
// never written. The real memrt drop and owner query bodies are not run.

// The P61 entry symbol is a closed gate: it never runs the async body.
func TestAsyncAuthorityPermitV5NativeFinalImageLeafEntryGateRefuses(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV5(t, asyncAuthorityNativeGateV3)
}

// Entry suspends, a stale handle and a double resume are refused, resume
// completes with the retained authority pair, and destroy then releases the
// frame last. A claim after release is refused.
func TestAsyncAuthorityPermitV5NativeFinalImageLeafResumeCompletesThenReleases(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV5(t, asyncAuthorityNativeResumeV3)
}

// Cancel before resume finalizes and releases the frame last.
func TestAsyncAuthorityPermitV5NativeFinalImageLeafCancelBeforeResumeFinalizes(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV5(t, asyncAuthorityNativeCancelV3)
}

// Destroy of a suspended frame is refused without side effects, and cancel
// then finalizes.
func TestAsyncAuthorityPermitV5NativeFinalImageLeafDestroyBeforeResumeRefuses(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV5(t, asyncAuthorityNativeDestroyV3)
}

// Resume of the final-image leaf returns each awaited Int (0, 1, -1, 42,
// INT64_MIN, INT64_MAX) it committed to the frame result cell, and destroy
// scrubs the cell before the frame is released.
func TestAsyncAuthorityPermitV5NativeFinalImageLeafResumeReturnsAwaitedInt(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV5(t, asyncAuthorityNativeResumeValuesV3)
}

// The control proves the run reads the final-image leaf bytes: one flipped
// bit in the leaf's entry gate makes the same harness fail.
func TestAsyncAuthorityPermitV5NativeFinalImageLeafMutationControl(t *testing.T) {
	t.Parallel()
	image, leafAt, _ := asyncAuthorityNativeImageV5(t, asyncAuthorityNativeGateV3)
	image.Code[leafAt] ^= 0xff
	exit := asyncAuthorityNativeExecV5(t, image, "control")
	if exit == 0 {
		t.Fatal("mutated final-image leaf still passed the native harness")
	}
	t.Logf("mutated leaf exit=%d", exit)
}

func asyncAuthorityNativeRunV5(t *testing.T, scenario asyncAuthorityNativeScenarioV3) {
	t.Helper()
	image, _, stats := asyncAuthorityNativeImageV5(t, scenario)
	exit := asyncAuthorityNativeExecV5(t, image, fmt.Sprint(scenario))
	if exit != 0 {
		t.Fatalf("native final-image async leaf scenario %d exit=%d", scenario, exit)
	}
	t.Logf("scenario=%d exit=0 %s", scenario, stats)
}

func asyncAuthorityNativeExecV5(t *testing.T, image *elf.Image, name string) int {
	t.Helper()
	path := filepath.Join(t.TempDir(), "async-authority-native-v5-"+name)
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "ulimit -v 1600000; exec \"$1\"", "sh", path)
	output, err := command.CombinedOutput()
	if command.ProcessState == nil || ctx.Err() != nil || len(output) != 0 {
		t.Fatalf("native final-image async leaf %s: %v/%v, output %q",
			name, err, ctx.Err(), output)
	}
	return command.ProcessState.ExitCode()
}

// asyncAuthorityNativeImageV5 uses the positive async v5 permit once and lays
// out: final Text with C's patches, then the harness main, then the stubs.
func asyncAuthorityNativeImageV5(
	t *testing.T,
	scenario asyncAuthorityNativeScenarioV3,
) (*elf.Image, int, string) {
	t.Helper()
	fixture := newAsyncAuthorityFixtureV5(t)
	permit, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
	if err != nil {
		t.Fatal(err)
	}
	grant, err := permit.consumeV5(fixture.c.input, fixture.binding)
	if err != nil {
		t.Fatal(err)
	}
	final := fixture.c.input.Base.Image
	origin := fixture.origin
	object := origin.ObjectV3()
	leafAt := grant.c.LeafCodeBaseV5()
	leafEnd := leafAt + len(object.Code)
	contract, err := execkernel.BuildAsyncFrameNativeContractFromP1V3(origin.certificate, 0)
	if err != nil {
		t.Fatal(err)
	}
	frameBytes := contract.FrameBytesV3()
	allocationBytes := contract.AllocationBytesV3()
	if frameBytes == 0 || frameBytes%8 != 0 || allocationBytes%8 != 0 ||
		allocationBytes > asyncAuthorityNativeLedgerDataV3-asyncAuthorityNativeFrameDataV3 {
		t.Fatalf("scalar frame bytes %d do not fit the harness", frameBytes)
	}
	operations := origin.entry.OperationsV3()
	if len(operations) != 1 {
		t.Fatalf("scalar leaf has %d operations", len(operations))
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

	main := asyncAuthorityNativeMainV3(
		t, scenario, operations[0], origin.EntrySymbolV3(), frameBytes,
	)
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
		len(final.Text), leafAt, len(object.Code), len(grant.patches),
		len(grant.c.PatchesV5()), len(code), frameBytes,
		targets[names[0]], targets[names[1]], targets[names[2]])
	return image, leafAt, stats
}
