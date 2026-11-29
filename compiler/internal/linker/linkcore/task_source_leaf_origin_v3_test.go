package linkcore

import (
	"bytes"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	_ "tetra_language/compiler/internal/backend/x64decode/xarchdecoder"
	"tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func taskSourceOriginCheckedFixtureV3(
	t *testing.T,
	length int,
) *semantics.CheckedProgram {
	t.Helper()
	source := fmt.Sprintf(
		"func worker() -> []u8\nuses alloc, mem:\n"+
			"    return core.make_u8(%d)\n"+
			"func main() -> Int:\n    return 0\n",
		length,
	)
	file, err := frontend.ParseFile(
		[]byte(source),
		"task-source-leaf-origin-v3.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files:    []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func mustTaskSourceLeafOriginV3(
	t *testing.T,
	length int,
) (*TaskSourceLeafOriginV3, *actors.TaskOwnedSourceLeafV3) {
	t.Helper()
	checked := taskSourceOriginCheckedFixtureV3(t, length)
	leaf, err := actors.BuildTaskOwnedSourceLeafV3(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	origin, err := CaptureTaskSourceLeafOriginV3(leaf, checked)
	if err != nil {
		t.Fatal(err)
	}
	return origin, leaf
}

func TestTaskSourceLeafOriginV3BindsReplayRowsAndControl(t *testing.T) {
	origin, leaf := mustTaskSourceLeafOriginV3(t, 257)
	if err := origin.VerifyReplayV3(leaf, origin.checked); err != nil {
		t.Fatal(err)
	}
	if origin.ObjectV3() == nil || origin.ObjectV3() != origin.object ||
		origin.EntrySymbolV3() == "" ||
		origin.ManifestDigestV3() == ([32]byte{}) ||
		origin.sourceDigest == ([32]byte{}) ||
		origin.plirDigest == ([32]byte{}) ||
		len(origin.rowBytes) != actorprogram.RowBytesV1 ||
		len(origin.edges) != 2 {
		t.Fatal("incomplete retained source origin")
	}
	wantControl := taskSourceControlInventoryV3{
		instructions: 12643,
		localEdges:   511,
		external:     2,
		returns:      11,
		syscalls:     1,
	}
	if origin.control != wantControl {
		t.Fatalf("control inventory = %+v, want %+v", origin.control, wantControl)
	}
	rowStart := actorprogram.HeaderBytesV1
	rowEnd := rowStart + actorprogram.RowBytesV1
	if !bytes.Equal(origin.rowBytes, origin.object.RData[rowStart:rowEnd]) {
		t.Fatal("retained P61 row differs from the placed object row")
	}

	otherChecked := taskSourceOriginCheckedFixtureV3(t, 258)
	otherLeaf, err := actors.BuildTaskOwnedSourceLeafV3(otherChecked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	other, err := CaptureTaskSourceLeafOriginV3(otherLeaf, otherChecked)
	if err != nil {
		t.Fatal(err)
	}
	if other.sourceDigest == origin.sourceDigest || other.plirDigest == origin.plirDigest ||
		bytes.Equal(other.wire, origin.wire) {
		t.Fatal("source constant substitution retained the same replay identity")
	}
	if origin.VerifyReplayV3(otherLeaf, otherChecked) == nil {
		t.Fatal("foreign stage-1 replay identity was accepted")
	}
}

func TestTaskSourceLeafOriginV3RejectsMutation(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*TaskSourceLeafOriginV3)
	}{
		{"Code", func(o *TaskSourceLeafOriginV3) { o.object.Code[0] ^= 1 }},
		{"RData", func(o *TaskSourceLeafOriginV3) { o.object.RData[len(o.object.RData)-1] ^= 1 }},
		{"relocation", func(o *TaskSourceLeafOriginV3) { o.object.Relocs[0].At++ }},
		{"symbol", func(o *TaskSourceLeafOriginV3) { o.object.Symbols[0].ReturnSlots = 0 }},
		{"wire", func(o *TaskSourceLeafOriginV3) { o.wire[len(o.wire)-1] ^= 1 }},
		{"row", func(o *TaskSourceLeafOriginV3) { o.rowBytes[0] ^= 1 }},
		{"source digest", func(o *TaskSourceLeafOriginV3) { o.sourceDigest[0] ^= 1 }},
		{"PLIR digest", func(o *TaskSourceLeafOriginV3) { o.plirDigest[0] ^= 1 }},
		{"edge", func(o *TaskSourceLeafOriginV3) { o.edges[0].At++ }},
		{"locator", func(o *TaskSourceLeafOriginV3) { o.locator.At++ }},
		{"manifest", func(o *TaskSourceLeafOriginV3) { o.manifest[0] ^= 1 }},
		{"control", func(o *TaskSourceLeafOriginV3) { o.control.localEdges++ }},
		{"seal", func(o *TaskSourceLeafOriginV3) { o.seal[0] ^= 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			origin, leaf := mustTaskSourceLeafOriginV3(t, 3)
			test.mutate(origin)
			if err := origin.VerifyReplayV3(leaf, origin.checked); err == nil {
				t.Fatal("mutated source origin was accepted")
			}
		})
	}
}

func TestTaskSourceLeafOriginV3RejectsIncompleteReplay(t *testing.T) {
	checked := taskSourceOriginCheckedFixtureV3(t, 3)
	leaf, err := actors.BuildTaskOwnedSourceLeafV3(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	var typedNil *actors.TaskOwnedSourceLeafV3
	if _, err := CaptureTaskSourceLeafOriginV3(typedNil, checked); err == nil {
		t.Fatal("typed-nil stage-1 leaf was accepted")
	}
	if _, err := CaptureTaskSourceLeafOriginV3(nil, checked); err == nil {
		t.Fatal("nil stage-1 leaf was accepted")
	}
	if _, err := CaptureTaskSourceLeafOriginV3(leaf, nil); err == nil {
		t.Fatal("nil checked source was accepted")
	}
	changed := taskSourceOriginCheckedFixtureV3(t, 4)
	if _, err := CaptureTaskSourceLeafOriginV3(leaf, changed); err == nil {
		t.Fatal("leaf replayed against changed checked source")
	}
}
