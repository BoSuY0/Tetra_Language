package actors

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// asyncSourceSmokeTextV3 is examples/async/async_smoke.tetra, the certified
// scalar Int root used by the P3 lane.
const asyncSourceSmokeTextV3 = `async func answer() -> Int:
    return 42

async func caller() -> Int:
    let value: Int = await answer()
    return value

func main() -> Int:
    return 42
`

func asyncSourceCertificateForTestV3(
	t *testing.T,
	root string,
) plir.AsyncNativeLifecycleCertificateV3 {
	t.Helper()
	file, err := frontend.ParseFile([]byte(asyncSourceSmokeTextV3), "async_smoke.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	source, err := semantics.BuildAsyncNativeAdmissionCertificateV3(checked, root)
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := plir.BuildAsyncNativeLifecycleCertificateV3(checked, program, source)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}

func TestAsyncSourceLeafV3ReplaysScalarIntRoot(t *testing.T) {
	certificate := asyncSourceCertificateForTestV3(t, "caller")
	leaf, err := BuildAsyncSourceLeafV3(certificate)
	if err != nil {
		t.Fatal(err)
	}
	if err := leaf.VerifyReplayV3(certificate); err != nil {
		t.Fatal(err)
	}
	object, err := leaf.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	entry := leaf.EntryV3()
	if err := actorprogram.ValidateAsyncSourceEntryV3(entry); err != nil {
		t.Fatal(err)
	}
	gate := []byte{0xb8, byte(runtimeabi.AsyncFrameNativeInvalidStateV3), 0, 0, 0, 0xc3}
	if !bytes.Equal(object.Code[:len(gate)], gate) {
		t.Fatalf("P61 entry gate = % x", object.Code[:len(gate)])
	}
	operations := entry.OperationsV3()
	if len(operations) != 1 || len(object.Symbols) != 6 {
		t.Fatalf("scalar leaf has %d operations and %d symbols",
			len(operations), len(object.Symbols))
	}
	shapes := map[string][2]int{
		entry.EntrySymbolV3().Name:  {0, 1},
		operations[0].SuspendSymbol: {11, 1},
		operations[0].ResumeSymbol:  {5, 4},
		operations[0].FailSymbol:    {4, 1},
		operations[0].CancelSymbol:  {4, 1},
		operations[0].DestroySymbol: {4, 1},
	}
	for _, symbol := range object.Symbols {
		shape, ok := shapes[symbol.Name]
		if !ok || symbol.Section != tobj.SymbolSectionCodeV1 ||
			symbol.ParamSlots != shape[0] || symbol.ReturnSlots != shape[1] {
			t.Fatalf("leaf symbol %+v is outside the scalar inventory", symbol)
		}
		delete(shapes, symbol.Name)
	}
	if symbol := entry.EntrySymbolV3(); symbol.Offset != 0 {
		t.Fatalf("P61 entry symbol is at %d, not the gate", symbol.Offset)
	}
	// A scalar Int root has no live frame payload, so it has no cleanup edge.
	counts := map[string]int{}
	for _, reloc := range object.Relocs {
		if reloc.Kind != tobj.RelocCallRel32 || reloc.At < 1 ||
			int(reloc.At)+4 > len(object.Code) || object.Code[reloc.At-1] != 0xe8 {
			t.Fatalf("leaf relocation %+v is not an exact call site", reloc)
		}
		counts[reloc.Name]++
	}
	want := map[string]int{
		runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol: 5,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol:         3,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol:        3,
	}
	if !reflect.DeepEqual(counts, want) ||
		!reflect.DeepEqual(leaf.RelocationsV3(), object.Relocs) {
		t.Fatalf("leaf relocation inventory = %v", counts)
	}
	again, err := BuildAsyncSourceLeafV3(certificate)
	if err != nil {
		t.Fatal(err)
	}
	if again.ManifestDigestV3() != leaf.ManifestDigestV3() {
		t.Fatal("scalar leaf emission is not byte-deterministic")
	}
}

func TestAsyncSourceLeafV3RefusesChangedCertificate(t *testing.T) {
	certificate := asyncSourceCertificateForTestV3(t, "caller")
	leaf, err := BuildAsyncSourceLeafV3(certificate)
	if err != nil {
		t.Fatal(err)
	}
	changed := certificate
	changed.Digest = "sha256:" + strings.Repeat("0", 64)
	if err := leaf.VerifyReplayV3(changed); err == nil {
		t.Fatal("leaf replayed against a changed P1 certificate")
	}
	var absent *AsyncSourceLeafV3
	if err := absent.VerifyReplayV3(certificate); err == nil {
		t.Fatal("absent leaf replayed")
	}
}
