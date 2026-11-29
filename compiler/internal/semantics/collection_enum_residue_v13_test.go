package semantics_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func checkedCollectionEnumResidueV13(source string) (*semantics.CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "enum-residue-v13.tetra")
	if err != nil {
		return nil, err
	}
	return semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
}

func checkCollectionEnumResidueV13(source string) error {
	_, err := checkedCollectionEnumResidueV13(source)
	return err
}

const collectionEnumOptionalPayloadHeaderV13 = `enum Packet:
    case maybe([]u8?)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
`

// TestCollectionEnumOptionalPayloadAdmittedV13 is the successor of the V10
// direct_optional_payload refusal: one proved optional owner moves whole into
// an enum element, and the element collection releases it.
func TestCollectionEnumOptionalPayloadAdmittedV13(t *testing.T) {
	for _, test := range []struct{ name, body string }{
		{"direct_optional_payload", `    let payload: []u8? = core.make_u8(8)
    xs[0] = Packet.maybe(payload)
    return 0
`},
		{"optional_from_owner", `    let bytes: []u8 = core.make_u8(8)
    let payload: []u8? = bytes
    xs[0] = Packet.maybe(payload)
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkedCollectionEnumResidueV13(
				collectionEnumOptionalPayloadHeaderV13 + test.body,
			)
			if err != nil {
				t.Fatalf("check = %v, want admitted", err)
			}
			requireCollectionEnumReleasePlanV13(t, checked)
		})
	}
}

func TestCollectionEnumOptionalPayloadNearMissesV13(t *testing.T) {
	for _, test := range []struct{ name, body, diagnostic string }{
		{"payload_reused", `    let payload: []u8? = core.make_u8(8)
    xs[0] = Packet.maybe(payload)
    xs[1] = Packet.maybe(payload)
    return 0
`, "after consume"},
		{"owner_reused_after_wrap", `    let bytes: []u8 = core.make_u8(8)
    let payload: []u8? = bytes
    xs[0] = Packet.maybe(payload)
    return bytes.len
`, "after consume"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkCollectionEnumResidueV13(collectionEnumOptionalPayloadHeaderV13 + test.body)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

// requireCollectionEnumReleasePlanV13 lowers the admitted program to PLIR and
// runs the release verifier, which refuses a leak, a double release, or a use
// after release. The element collection must be the only cleanup owner: the
// moved payload is released through it, never on its own.
func requireCollectionEnumReleasePlanV13(t *testing.T, checked *semantics.CheckedProgram) {
	t.Helper()
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("plir = %v", err)
	}
	if err := plir.VerifyProgram(program); err != nil {
		t.Fatalf("plir verifier = %v", err)
	}
	for _, fn := range program.Funcs {
		if fn.Name != "main" {
			continue
		}
		owners := map[string]bool{}
		for _, action := range fn.CleanupPlan {
			owners[action.OwnerPath] = true
		}
		if len(fn.ReleaseBindings) < 2 || len(owners) != 1 || !owners["xs"] {
			t.Fatalf("release bindings=%d cleanup owners=%v, want only xs",
				len(fn.ReleaseBindings), owners)
		}
		requireCollectionEnumLeakRefusedV13(t, checked)
		return
	}
	t.Fatal("main is missing from PLIR")
}

// requireCollectionEnumLeakRefusedV13 proves the verifier above can fail:
// dropping the element collection cleanup must be refused as a leak.
func requireCollectionEnumLeakRefusedV13(t *testing.T, checked *semantics.CheckedProgram) {
	t.Helper()
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("plir = %v", err)
	}
	for index := range program.Funcs {
		if program.Funcs[index].Name == "main" {
			program.Funcs[index].CleanupPlan = nil
		}
	}
	if err := plir.VerifyProgram(program); err == nil {
		t.Fatal("plir verifier admitted main without its element collection cleanup")
	}
}
