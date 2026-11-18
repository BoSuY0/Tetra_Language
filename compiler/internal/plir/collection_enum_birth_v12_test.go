package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const collectionEnumGuardedBirthV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Packet:
    case nested(Inner)
    case empty
func main() -> Int uses alloc, mem:
    var packets: []Packet = core.collection_new<Packet>(2)
    let inner: Inner = Inner.bytes(core.make_u8(8))
    let packet: Packet = Packet.nested(inner)
    packets[0] = packet
    return 0
`

func collectionEnumGuardedProgramV12(t *testing.T) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(collectionEnumGuardedBirthV12), "collection-enum-guarded-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestCollectionEnumGuardedBirthMutationsV12(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "missing_active", "wrong_active", "duplicate_active", "missing_payload",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := collectionEnumGuardedProgramV12(t)
			changed := mutation == "unchanged"
			for fi := range program.Funcs {
				for oi := range program.Funcs[fi].Ops {
					op := &program.Funcs[fi].Ops[oi]
					if op.CollectionEnumBirthV8 == nil ||
						op.CollectionEnumBirthV8.ActiveLeavesV12 == nil {
						continue
					}
					switch mutation {
					case "missing_active":
						empty := []string{}
						op.CollectionEnumBirthV8.ActiveLeavesV12 = &empty
					case "wrong_active":
						wrong := []string{"nested.0.missing"}
						op.CollectionEnumBirthV8.ActiveLeavesV12 = &wrong
					case "duplicate_active":
						path := (*op.CollectionEnumBirthV8.ActiveLeavesV12)[0]
						duplicate := []string{path, path}
						op.CollectionEnumBirthV8.ActiveLeavesV12 = &duplicate
					case "missing_payload":
						op.CollectionEnumBirthV8.Payloads = nil
					default:
						continue
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("nested guarded birth mutation did not run")
			}
			err := VerifyProgram(program)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("verifier = %v", err)
			}
		})
	}
}
